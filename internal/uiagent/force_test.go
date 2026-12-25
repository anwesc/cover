package uiagent

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConflictRecoveryPreservesExternalConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CODEX_HOME", dir)
	path := filepath.Join(dir, "config.toml")
	const original = "model = \"original\"\n"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	b := Binding{Agent: "codex", ID: "one", Model: "m1", Protocol: "responses", Token: "cover_local_one", Port: 8801}
	if _, err := RunBindings(dir, "apply", "codex", []Binding{b}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append([]byte{0}, []byte("external = true\nmodel_reasoning_effort = \"high\"\n")...), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := RunBindings(dir, "apply", "codex", []Binding{b}); !errors.Is(err, errConflict) {
		t.Fatalf("conflict error = %v", err)
	}
	if _, err := RunBindings(dir, "preview", "codex", []Binding{b}); err != nil {
		t.Fatalf("preview blocked: %v", err)
	}
	if _, err := RunBindingsForce(dir, "apply", "codex", []Binding{b}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "external = true") {
		t.Fatal("force apply kept external modification")
	}
	if err := os.WriteFile(path, append(data, []byte("\nexternal = 2\n")...), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := RunBindingsForce(dir, "restore", "codex", nil); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(path)
	if string(data) != original {
		t.Fatalf("restore = %q", data)
	}
	if got := ActiveBindings(dir)["codex"]; len(got) != 0 {
		t.Fatalf("bindings persisted: %v", got)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "agent-backups", "conflicts"))
	found := false
	for _, e := range entries {
		raw, _ := os.ReadFile(filepath.Join(dir, "agent-backups", "conflicts", e.Name()))
		if strings.Contains(string(raw), "external = 2") {
			found = true
		}
	}
	if !found {
		t.Fatal("current conflicting config was not preserved")
	}
}
