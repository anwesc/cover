package uiagent

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMultipleBindingsRebuiltFromBaseline(t *testing.T) {
	for _, agentName := range []string{"copilot", "dsh"} {
		t.Run(agentName, func(t *testing.T) {
			dir := t.TempDir()
			var pathsToCheck []string
			original := map[string]string{}
			if agentName == "copilot" {
				path := filepath.Join(dir, "providers.json")
				t.Setenv("COPILOT_PROVIDERS_CONFIG", path)
				pathsToCheck = []string{path}
				original[path] = `{"providers":[{"name":"existing"}]}`
			} else {
				prof := filepath.Join(dir, "profiles", "test")
				if err := os.MkdirAll(prof, 0700); err != nil {
					t.Fatal(err)
				}
				yamlPath, envPath := filepath.Join(prof, "cordis.patch.yml"), filepath.Join(dir, ".env")
				t.Setenv("DSH_HOME", dir)
				t.Setenv("DSH_PROFILE", "test")
				pathsToCheck = []string{yamlPath, envPath}
				original[yamlPath] = "- id: existing\n"
				original[envPath] = "EXISTING=1\n"
			}
			for p, v := range original {
				if err := os.WriteFile(p, []byte(v), 0600); err != nil {
					t.Fatal(err)
				}
			}
			b1 := Binding{Agent: agentName, ID: "one", Name: "Alpha", Model: "model-one", Protocol: "chat", Token: "cover_local_one", Port: 8801}
			b2 := Binding{Agent: agentName, ID: "two", Name: "Beta", Model: "model-two", Protocol: "responses", Token: "cover_local_two", Port: 8802}
			if _, err := RunBindings(dir, "apply", agentName, []Binding{b1, b2}); err != nil {
				t.Fatal(err)
			}
			if got := ActiveBindings(dir)[agentName]; !slices.Equal(got, []string{"one", "two"}) {
				t.Fatalf("active=%v", got)
			}
			data, _ := os.ReadFile(pathsToCheck[0])
			if !strings.Contains(string(data), b1.url()) || !strings.Contains(string(data), b2.url()) {
				t.Fatalf("missing bindings: %s", data)
			}
			if _, err := RunBindings(dir, "apply", agentName, []Binding{b2}); err != nil {
				t.Fatal(err)
			}
			data, _ = os.ReadFile(pathsToCheck[0])
			if strings.Contains(string(data), b1.url()) || !strings.Contains(string(data), b2.url()) {
				t.Fatalf("removed binding remains: %s", data)
			}
			if _, err := RunBindings(dir, "restore", agentName, nil); err != nil {
				t.Fatal(err)
			}
			for p, want := range original {
				got, _ := os.ReadFile(p)
				if agentName == "copilot" {
					if !jsonEqualIgnoringEmptyArrays(string(got), want) {
						t.Fatalf("restore %s = %q", p, got)
					}
				} else if string(got) != want {
					t.Fatalf("restore %s = %q", p, got)
				}
			}
			if got := ActiveBindings(dir)[agentName]; len(got) != 0 {
				t.Fatalf("active after restore=%v", got)
			}
		})
	}
}

func TestSingleSlotRejectsMultipleBindings(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CODEX_HOME", dir)
	bindings := []Binding{
		{Agent: "codex", ID: "one", Model: "m1", Protocol: "responses", Token: "cover_local_one", Port: 8801},
		{Agent: "codex", ID: "two", Model: "m2", Protocol: "responses", Token: "cover_local_two", Port: 8802},
	}
	if _, err := RunBindings(dir, "apply", "codex", bindings); err == nil {
		t.Fatal("accepted two bindings for a single-slot client")
	}
}
