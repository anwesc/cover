package uimanager

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	provider "github.com/DavidCarliez/cover/internal/uiprovider"
)

func TestDSHProfileSelectionRoutesBinding(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "dsh-home")
	for _, name := range []string{"desktop", "web"} {
		if err := os.MkdirAll(filepath.Join(home, "profiles", name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	desktop := filepath.Join(home, "profiles", "desktop", "cordis.patch.yml")
	web := filepath.Join(home, "profiles", "web", "cordis.patch.yml")
	originalDesktop, originalWeb := "- id: desktop-existing\n", "- id: web-existing\n"
	for path, data := range map[string]string{desktop: originalDesktop, web: originalWeb} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("DSH_HOME", home)
	t.Setenv("DSH_PROFILE", "")
	m, err := Open(filepath.Join(dir, "manager"))
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	s := m.state()
	if s["dshProfile"] != "web" || s["dshBoundProfile"] != "" || !slices.Equal(s["dshProfiles"].([]string), []string{"desktop", "web"}) {
		t.Fatalf("initial profile state = %#v / %#v / %#v", s["dshProfile"], s["dshBoundProfile"], s["dshProfiles"])
	}
	do := func(q request) {
		t.Helper()
		if _, err := m.execute(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	do(request{Action: "dshProfile", Profile: "desktop"})
	if s = m.state(); s["dshProfile"] != "desktop" {
		t.Fatalf("selected profile = %#v", s["dshProfile"])
	}
	v := provider.Provider{ID: "company", Name: "Company", Protocol: "responses", URL: "https://example.invalid/v1", Models: []string{"model-one"}}
	do(request{Action: "provider", Provider: v, Key: "ephemeral-test"})
	p := proxyForTest(t, m, v.ID)
	do(request{Action: "start", ID: p.ID})
	do(request{Action: "apply", ID: p.ID, Agent: "dsh"})
	data, _ := os.ReadFile(desktop)
	if !strings.Contains(string(data), "127.0.0.1:") || !strings.Contains(string(data), p.Model) {
		t.Fatalf("desktop profile not bound: %s", data)
	}
	if got, _ := os.ReadFile(web); string(got) != originalWeb {
		t.Fatalf("web profile changed with desktop selected: %s", got)
	}
	if s = m.state(); s["dshBoundProfile"] != "desktop" {
		t.Fatalf("bound profile = %#v", s["dshBoundProfile"])
	}
	if _, err := m.execute(context.Background(), request{Action: "dshProfile", Profile: "web"}); err == nil || !strings.Contains(err.Error(), "解除") {
		t.Fatalf("switch while bound = %v", err)
	}
	do(request{Action: "unbind", ID: p.ID, Agent: "dsh"})
	if got, _ := os.ReadFile(desktop); string(got) != originalDesktop {
		t.Fatalf("desktop restore = %s", got)
	}
	if s = m.state(); s["dshBoundProfile"] != "" {
		t.Fatalf("bound profile after unbind = %#v", s["dshBoundProfile"])
	}
	do(request{Action: "dshProfile", Profile: "web"})
	if s = m.state(); s["dshProfile"] != "web" {
		t.Fatalf("profile after unbind = %#v", s["dshProfile"])
	}
}

func TestDSHBindingImageInputFollowsStrict(t *testing.T) {
	manager := &Manager{}
	v := provider.Provider{ID: "company", Name: "Company", Protocol: "messages", URL: "https://example.invalid", Models: []string{"vision"}}
	p := Proxy{ID: "vision", Name: "Vision", Provider: v.ID, Protocol: "messages", Model: "vision", Port: 8898, Strict: true}
	b, err := manager.bindingFor("dsh", p, v)
	if err != nil || b.Images {
		t.Fatalf("strict proxy should not declare images: %v %#v", err, b)
	}
	p.Strict = false
	b, err = manager.bindingFor("dsh", p, v)
	if err != nil || !b.Images {
		t.Fatalf("media-allowed proxy did not map to DSH image input: %v %#v", err, b)
	}
}

func TestDSHProfilesBindIndependently(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "dsh-home")
	desktop := filepath.Join(home, "profiles", "desktop", "cordis.patch.yml")
	web := filepath.Join(home, "profiles", "web", "cordis.patch.yml")
	for _, name := range []string{"desktop", "web"} {
		if err := os.MkdirAll(filepath.Join(home, "profiles", name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	originalDesktop, originalWeb := "- id: desktop-existing\n", "- id: web-existing\n"
	for path, data := range map[string]string{desktop: originalDesktop, web: originalWeb} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	envPath := filepath.Join(home, ".env")
	originalEnv := "KEEP=1\n"
	if err := os.WriteFile(envPath, []byte(originalEnv), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DSH_HOME", home)
	t.Setenv("DSH_PROFILE", "")
	m, err := Open(filepath.Join(root, "manager"))
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	do := func(q request) {
		t.Helper()
		if _, err := m.execute(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	v := provider.Provider{ID: "company", Name: "Company", Protocol: "messages", URL: "https://example.invalid", Models: []string{"model-one"}}
	do(request{Action: "provider", Provider: v, Key: "ephemeral-test"})
	p := proxyForTest(t, m, v.ID)
	do(request{Action: "start", ID: p.ID})
	do(request{Action: "apply", ID: p.ID, Agent: "dsh-desktop"})
	if data, _ := os.ReadFile(desktop); !strings.Contains(string(data), p.Model) {
		t.Fatal("desktop profile was not bound")
	}
	if data, _ := os.ReadFile(web); string(data) != originalWeb {
		t.Fatal("desktop binding changed web profile")
	}
	do(request{Action: "apply", ID: p.ID, Agent: "dsh-web"})
	if data, _ := os.ReadFile(web); !strings.Contains(string(data), p.Model) {
		t.Fatal("web profile was not bound")
	}
	env, _ := os.ReadFile(envPath)
	if strings.Count(string(env), "COVER_DSH_LOCAL_KEY_") != 1 {
		t.Fatalf("shared env token count = %s", env)
	}
	clients := m.state()["clients"].(map[string][]string)
	if !slices.Equal(clients["dsh-desktop"], []string{p.ID}) || !slices.Equal(clients["dsh-web"], []string{p.ID}) {
		t.Fatalf("independent active clients = %v", clients)
	}
	do(request{Action: "unbind", ID: p.ID, Agent: "dsh-desktop"})
	if data, _ := os.ReadFile(desktop); string(data) != originalDesktop {
		t.Fatalf("desktop profile was not restored: %q vs %q", data, originalDesktop)
	}
	if data, _ := os.ReadFile(web); !strings.Contains(string(data), p.Model) {
		t.Fatal("unbinding desktop wiped web binding")
	}
	if data, _ := os.ReadFile(envPath); !strings.Contains(string(data), "COVER_DSH_LOCAL_KEY_") {
		t.Fatal("unbinding desktop wiped shared DSH token")
	}
	do(request{Action: "unbind", ID: p.ID, Agent: "dsh-web"})
	if data, _ := os.ReadFile(web); string(data) != originalWeb {
		t.Fatal("web profile was not restored")
	}
	if data, _ := os.ReadFile(envPath); string(data) != originalEnv {
		t.Fatalf("original DSH .env was not restored: %s", data)
	}
}

func TestDSHExternalPluginEditDoesNotBlockUnbind(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "dsh-home")
	desktop := filepath.Join(home, "profiles", "desktop", "cordis.patch.yml")
	if err := os.MkdirAll(filepath.Dir(desktop), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(desktop, []byte("- id: desktop-existing\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DSH_HOME", home)
	t.Setenv("DSH_PROFILE", "")
	m, err := Open(filepath.Join(root, "manager"))
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	do := func(q request) {
		t.Helper()
		if _, err := m.execute(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	v := provider.Provider{ID: "company", Name: "Company", Protocol: "messages", URL: "https://example.invalid", Models: []string{"model-one"}}
	do(request{Action: "provider", Provider: v, Key: "ephemeral-test"})
	p := proxyForTest(t, m, v.ID)
	do(request{Action: "start", ID: p.ID})
	do(request{Action: "apply", ID: p.ID, Agent: "dsh-desktop"})
	data, _ := os.ReadFile(desktop)
	if err := os.WriteFile(desktop, append(data, []byte("- id: my-plugin\n  name: '@user/plugin'\n  config:\n    enabled: true\n")...), 0600); err != nil {
		t.Fatal(err)
	}
	do(request{Action: "unbind", ID: p.ID, Agent: "dsh-desktop"})
	got, _ := os.ReadFile(desktop)
	if strings.Contains(string(got), "llm-pi-ai-cover") {
		t.Fatalf("Cover rows remain after unbind: %s", got)
	}
	if !strings.Contains(string(got), "my-plugin") || !strings.Contains(string(got), "desktop-existing") {
		t.Fatalf("external plugin edit or baseline lost after unbind: %s", got)
	}
}
