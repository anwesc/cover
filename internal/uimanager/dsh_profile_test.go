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
