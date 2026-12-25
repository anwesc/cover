package uiagent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDSHProfileSurgicalEditPreservesOtherPlugins(t *testing.T) {
	home := filepath.Join(t.TempDir(), "dsh-home")
	profileDir := filepath.Join(home, "profiles", "desktop")
	if err := os.MkdirAll(profileDir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DSH_HOME", home)
	path := filepath.Join(profileDir, "cordis.patch.yml")
	original := "- id: desktop-existing\n  name: '@user/plugin'\n  config:\n    enabled: true\n"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	stateDir := t.TempDir()
	b1 := Binding{Agent: "dsh-desktop", ID: "p1", Name: "Company", Model: "deepseek-flash", Protocol: "messages", Token: "cover_local_surgical", Port: 8897}
	if _, err := RunBindings(stateDir, "apply", "dsh-desktop", []Binding{b1}); err != nil {
		t.Fatal(err)
	}
	// A user edits another plugin while Cover is bound.
	data, _ := os.ReadFile(path)
	edited := string(data) + "- id: user-added\n  name: '@user/another'\n  config:\n    foo: bar\n"
	if err := os.WriteFile(path, []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := RunBindings(stateDir, "apply", "dsh-desktop", []Binding{b1}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if !strings.Contains(string(got), "user-added") || !strings.Contains(string(got), "desktop-existing") {
		t.Fatalf("other plugin edits lost on re-apply: %s", got)
	}
	if strings.Count(string(got), "llm-pi-ai-cover-p1") != 1 {
		t.Fatalf("Cover rows not rebuilt exactly once: %s", got)
	}
	// Another unrelated edit, then restore.
	got = append(got, []byte("- id: after-unbind\n  name: '@user/after'\n")...)
	if err := os.WriteFile(path, got, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := RunBindings(stateDir, "restore", "dsh-desktop", nil); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(path)
	if strings.Contains(string(got), "llm-pi-ai-cover") {
		t.Fatalf("Cover row survived restore: %s", got)
	}
	for _, row := range []string{"desktop-existing", "user-added", "after-unbind"} {
		if !strings.Contains(string(got), row) {
			t.Fatalf("restore lost other plugin %q: %s", row, got)
		}
	}
}

func TestDSHEnvSurgicalEditPreservesOtherVariables(t *testing.T) {
	home := t.TempDir()
	t.Setenv("DSH_HOME", home)
	envPath := filepath.Join(home, ".env")
	if err := os.WriteFile(envPath, []byte("KEEP=one\n"), 0600); err != nil {
		t.Fatal(err)
	}
	stateDir := t.TempDir()
	b := Binding{Agent: "dsh-env", ID: "p1", Model: "deepseek-flash", Protocol: "messages", Token: "cover_local_surgical", Port: 8897}
	if _, err := RunBindings(stateDir, "apply", "dsh-env", []Binding{b}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(envPath)
	if err := os.WriteFile(envPath, append(data, []byte("USER_VAR=two\n")...), 0600); err != nil {
		t.Fatal(err)
	}
	b2 := b
	b2.ID = "p2"
	if _, err := RunBindings(stateDir, "apply", "dsh-env", []Binding{b2}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(envPath)
	if !strings.Contains(string(got), "KEEP=one") || !strings.Contains(string(got), "USER_VAR=two") {
		t.Fatalf("other env variables lost: %s", got)
	}
	if strings.Contains(string(got), "COVER_DSH_LOCAL_KEY_P1") || !strings.Contains(string(got), "COVER_DSH_LOCAL_KEY_P2") {
		t.Fatalf("Cover env lines not replaced: %s", got)
	}
	if _, err := RunBindings(stateDir, "restore", "dsh-env", nil); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(envPath)
	if strings.Contains(string(got), "COVER_DSH_LOCAL_KEY") {
		t.Fatalf("Cover env line survived restore: %s", got)
	}
	if !strings.Contains(string(got), "KEEP=one") || !strings.Contains(string(got), "USER_VAR=two") {
		t.Fatalf("restore lost other env variables: %s", got)
	}
}

func TestDSHRestoreDeletesOwnFileWhenOriginalAbsent(t *testing.T) {
	home := filepath.Join(t.TempDir(), "dsh-home")
	profileDir := filepath.Join(home, "profiles", "web")
	if err := os.MkdirAll(profileDir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DSH_HOME", home)
	path := filepath.Join(profileDir, "cordis.patch.yml")
	stateDir := t.TempDir()
	b := Binding{Agent: "dsh-web", ID: "p1", Model: "deepseek-flash", Protocol: "messages", Token: "cover_local_surgical", Port: 8897}
	if _, err := RunBindings(stateDir, "apply", "dsh-web", []Binding{b}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("bind did not create cordis file: %v", err)
	}
	if _, err := RunBindings(stateDir, "restore", "dsh-web", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("restore left file that was absent before bind: %v", err)
	}
}
