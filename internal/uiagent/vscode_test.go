package uiagent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestVSCodeCopilotBindings(t *testing.T) {
	dir := t.TempDir()
	user := filepath.Join(dir, "Code", "User")
	if err := os.MkdirAll(user, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COVER_VSCODE_USER_DIR", user)
	path := filepath.Join(user, "chatLanguageModels.json")
	if got, err := pathsFor("vscode-copilot", ""); err != nil || len(got) != 1 || got[0] != path {
		t.Fatalf("vscode path = %v, %v", got, err)
	}
	original := []byte(`[{"name":"Mine","vendor":"customendpoint","models":[{"id":"deepseek-flash","name":"deepseek-flash","url":"https://example.com/v1","toolCalling":true,"vision":false,"contextWindow":1000000,"maxOutputTokens":393216}]}]`)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	b1 := Binding{Agent: "vscode-copilot", ID: "p1", Name: "Provider one", Model: "deepseek-flash", Protocol: "chat", Token: "cover_local_one", Port: 8790, Images: true}
	b2 := Binding{Agent: "vscode-copilot", ID: "p2", Name: "Provider two", Model: "gpt-x", Protocol: "messages", Token: "cover_local_two", Port: 8791}
	if _, err := RunBindings(dir, "apply", "vscode-copilot", []Binding{b1, b2}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rows []object
	if json.Unmarshal(raw, &rows) != nil || len(rows) != 3 {
		t.Fatalf("VS Code model groups = %s", raw)
	}
	if rows[0]["name"] != "Mine" {
		t.Fatal("user provider was lost")
	}
	first, second := rows[1], rows[2]
	if first["name"] != "Cover · Provider one · p1" || first["vendor"] != "customendpoint" || first["apiType"] != "chat-completions" || second["apiType"] != "messages" {
		t.Fatalf("provider groups = %#v %#v", first, second)
	}
	models := first["models"].([]any)
	m := models[0].(object)
	if m["id"] != "deepseek-flash" || m["name"] != "Cover · Provider one · deepseek-flash" || m["url"] != "http://127.0.0.1:8790/v1" || m["vision"] != true || m["toolCalling"] != true || m["contextWindow"] != float64(1000000) || m["maxOutputTokens"] != float64(393216) {
		t.Fatalf("model = %#v", m)
	}
	if _, ok := first["apiKey"]; ok {
		t.Fatal("VS Code group unexpectedly has an unusable apiKey reference")
	}
	headers := m["requestHeaders"].(object)
	if headers["X-Cover-Token"] != "cover_local_one" {
		t.Fatalf("headers = %#v", headers)
	}
	other := second["models"].([]any)[0].(object)
	if other["maxInputTokens"] != float64(128000) || other["maxOutputTokens"] != float64(16000) || other["url"] != "http://127.0.0.1:8791" {
		t.Fatalf("default limits/model = %#v", other)
	}
	if _, ok := other["contextWindow"]; ok {
		t.Fatal("unexpected contextWindow on messages model")
	}
	if got := ActiveBindings(dir)["vscode-copilot"]; !slices.Equal(got, []string{"p1", "p2"}) {
		t.Fatalf("active = %v", got)
	}
	if _, err := RunBindings(dir, "restore", "vscode-copilot", nil); err != nil {
		t.Fatal(err)
	}
	restored, _ := os.ReadFile(path)
	if !jsonEqualIgnoringEmptyArrays(string(restored), string(original)) {
		t.Fatalf("restore = %s", restored)
	}
	if len(ActiveBindings(dir)["vscode-copilot"]) != 0 {
		t.Fatal("binding state remained after restore")
	}
}

func TestVSCodeCopilotRejectsUnsafeInput(t *testing.T) {
	b := Binding{Agent: "vscode-copilot", ID: "p1", Name: "P", Model: "m", Protocol: "chat", Token: "cover_local_test", Port: 8790}
	if _, err := b.vscodeChat([]byte(`{"not":"an array"}`)); err == nil {
		t.Fatal("accepted non-array configuration")
	}
	if _, err := b.vscodeChat([]byte(`[{"name":"Cover · P · p1","vendor":"customendpoint","models":[]}]`)); err == nil {
		t.Fatal("accepted duplicate Cover group")
	}
}
