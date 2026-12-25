package uiagent

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDSHExplicitProfileOverride(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "dsh-home")
	for _, name := range []string{"desktop", "web"} {
		if err := os.MkdirAll(filepath.Join(home, "profiles", name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(home, "profiles", ".hidden"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "profiles", "not-a-profile"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DSH_HOME", home)
	t.Setenv("DSH_PROFILE", "web")
	if got := DSHProfiles(); !slices.Equal(got, []string{"desktop", "web"}) {
		t.Fatalf("profiles = %v", got)
	}
	desktop := filepath.Join(home, "profiles", "desktop", "cordis.patch.yml")
	web := filepath.Join(home, "profiles", "web", "cordis.patch.yml")
	originalDesktop, originalWeb := "- id: desktop-existing\n", "- id: web-existing\n"
	for path, data := range map[string]string{desktop: originalDesktop, web: originalWeb} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	b := Binding{Agent: "dsh", ID: "dsh-profile-test", Name: "Cover test", Model: "deepseek-flash", Protocol: "messages", Token: "cover_local_dsh_profile_test", Port: 8899}
	if _, err := RunBindingsForProfile(dir, "apply", "dsh", "desktop", []Binding{b}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(desktop)
	if err != nil || !strings.Contains(string(data), b.url()) || !strings.Contains(string(data), b.Model) {
		t.Fatalf("desktop profile was not bound: %v %s", err, data)
	}
	if got := DSHBoundProfile(dir); got != "desktop" {
		t.Fatalf("bound profile = %q", got)
	}
	if got, _ := os.ReadFile(web); string(got) != originalWeb {
		t.Fatalf("explicit profile wrote another profile: %s", got)
	}
	env, err := os.ReadFile(filepath.Join(home, ".env"))
	if err != nil || !strings.Contains(string(env), "COVER_DSH_LOCAL_KEY_DSH_PROFILE_TEST=") {
		t.Fatalf("missing env entry: %v %s", err, env)
	}
	if _, err := RunBindingsForProfile(dir, "restore", "dsh", "desktop", nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(desktop); string(got) != originalDesktop {
		t.Fatalf("desktop restore = %s", got)
	}
	if DSHBoundProfile(dir) != "" {
		t.Fatal("bound profile survived restore")
	}
}

func TestDSHImageInput(t *testing.T) {
	b := Binding{Agent: "dsh", ID: "img", Name: "Cover image", Model: "deepseek-flash", Protocol: "messages", Token: "cover_local_image", Port: 8898}
	plain, err := b.render(0, nil)
	if err != nil || strings.Contains(string(plain), "input:") {
		t.Fatalf("default text-only model has image input: %v %s", err, plain)
	}
	b.Images = true
	data, err := b.render(0, nil)
	if err != nil || !strings.Contains(string(data), "input:") || !strings.Contains(string(data), "- image") {
		t.Fatalf("image model input missing: %v %s", err, data)
	}
}

func TestDSHProfileSuccessMentionsRestart(t *testing.T) {
	t.Setenv("DSH_HOME", filepath.Join(t.TempDir(), "dsh"))
	b := Binding{Agent: "dsh-desktop", ID: "restart-hint", Name: "Cover", Model: "deepseek-flash", Protocol: "messages", Token: "cover_local_restart", Port: 8897}
	msg, err := RunBindings(t.TempDir(), "apply", "dsh-desktop", []Binding{b})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "重启 DeepSeek Harness 客户端后") {
		t.Fatalf("missing DSH restart hint: %q", msg)
	}
}
