package uiagent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCopilotSurgicalPreservesOtherProvidersAndModels(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "providers.json")
	t.Setenv("COPILOT_PROVIDERS_CONFIG", path)
	original := `{"providers":[{"name":"existing","baseUrl":"https://example.invalid","apiKey":"x"}],"models":[{"id":"existing-model","provider":"existing"}]}`
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	b1 := Binding{Agent: "copilot", ID: "p1", Name: "Company", Model: "deepseek-flash", Protocol: "chat", Token: "cover_local_p1", Port: 8897}
	if _, err := RunBindings(dir, "apply", "copilot", []Binding{b1}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	doc["providers"] = append(doc["providers"].([]any), map[string]any{"name": "user-added", "baseUrl": "https://user.invalid"})
	doc["models"] = append(doc["models"].([]any), map[string]any{"id": "user-model", "provider": "user-added"})
	edited, _ := json.Marshal(doc)
	if err := os.WriteFile(path, edited, 0600); err != nil {
		t.Fatal(err)
	}
	b2 := b1
	b2.ID = "p2"
	b2.Model = "model-two"
	if _, err := RunBindings(dir, "apply", "copilot", []Binding{b2}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	for _, want := range []string{"existing", "existing-model", "user-added", "user-model", "cover-p2"} {
		if !strings.Contains(string(got), want) {
			t.Fatalf("re-apply lost %q: %s", want, got)
		}
	}
	if strings.Contains(string(got), "cover-p1") {
		t.Fatalf("old Cover provider survived re-apply: %s", got)
	}
	if _, err := RunBindings(dir, "restore", "copilot", nil); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(path)
	for _, want := range []string{"existing", "existing-model", "user-added", "user-model"} {
		if !strings.Contains(string(got), want) {
			t.Fatalf("restore lost %q: %s", want, got)
		}
	}
	if strings.Contains(string(got), "cover-p") || strings.Contains(string(got), "cover_local_p") {
		t.Fatalf("Cover rows survived restore: %s", got)
	}
}

func TestCopilotRestoreDeletesFileWhenOriginallyAbsent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "providers.json")
	t.Setenv("COPILOT_PROVIDERS_CONFIG", path)
	stateDir := t.TempDir()
	b := Binding{Agent: "copilot", ID: "p1", Model: "deepseek-flash", Protocol: "chat", Token: "cover_local_p1", Port: 8897}
	if _, err := RunBindings(stateDir, "apply", "copilot", []Binding{b}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("bind did not create providers.json: %v", err)
	}
	if _, err := RunBindings(stateDir, "restore", "copilot", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("restore left providers.json that was absent before bind: %v", err)
	}
}

func TestVSCodeSurgicalPreservesOtherGroups(t *testing.T) {
	user := t.TempDir()
	t.Setenv("COVER_VSCODE_USER_DIR", user)
	path := filepath.Join(user, "chatLanguageModels.json")
	original := `[{"name":"Mine","vendor":"customendpoint","models":[{"id":"mine","name":"mine","url":"https://example.invalid/v1","toolCalling":true,"vision":false,"maxOutputTokens":1000,"maxInputTokens":10000}]}]`
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	stateDir := t.TempDir()
	b1 := Binding{Agent: "vscode-copilot", ID: "p1", Name: "Company", Model: "deepseek-flash", Protocol: "chat", Token: "cover_local_p1", Port: 8897}
	if _, err := RunBindings(stateDir, "apply", "vscode-copilot", []Binding{b1}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	var rows []any
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	rows = append(rows, map[string]any{"name": "User added", "vendor": "customendpoint", "models": []any{}})
	edited, _ := json.Marshal(rows)
	if err := os.WriteFile(path, edited, 0600); err != nil {
		t.Fatal(err)
	}
	b2 := b1
	b2.ID = "p2"
	if _, err := RunBindings(stateDir, "apply", "vscode-copilot", []Binding{b2}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	for _, want := range []string{"Mine", "User added", "Cover · Company · deepseek-flash"} {
		if !strings.Contains(string(got), want) {
			t.Fatalf("re-apply lost %q: %s", want, got)
		}
	}
	if !strings.Contains(string(got), "Cover · Company · p2") || strings.Contains(string(got), "Cover · Company · p1") {
		t.Fatalf("Cover groups not replaced: %s", got)
	}
	if _, err := RunBindings(stateDir, "restore", "vscode-copilot", nil); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(path)
	if strings.Contains(string(got), "Cover · ") {
		t.Fatalf("Cover group survived restore: %s", got)
	}
	for _, want := range []string{"Mine", "User added"} {
		if !strings.Contains(string(got), want) {
			t.Fatalf("restore lost %q: %s", want, got)
		}
	}
}
