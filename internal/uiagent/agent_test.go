package uiagent

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	for _, tc := range []struct{ agent, protocol, old string }{
		{"codex", "responses", `model = "old"
[projects]
note = "existing"`},
		{"claude", "messages", `{"env":{"OTHER":"existing"}}`},
		{"copilot", "chat", `{"providers":[{"name":"existing"}]}`},
		{"dsh", "responses", `- id: existing`},
	} {
		t.Run(tc.agent, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("CODEX_HOME", dir)
			t.Setenv("CLAUDE_CONFIG_DIR", dir)
			t.Setenv("COPILOT_PROVIDERS_CONFIG", filepath.Join(dir, "providers.json"))
			t.Setenv("DSH_HOME", dir)
			t.Setenv("DSH_PROFILE", "test")
			b := Binding{Agent: tc.agent, Protocol: tc.protocol, Model: "example-1", Token: "cover_local_test", Port: 8888}
			paths, err := paths(tc.agent)
			if err != nil {
				t.Fatal(err)
			}
			path := paths[0]
			if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			write := func(data string) {
				t.Helper()
				if err := os.WriteFile(path, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			read := func() string {
				t.Helper()
				d, e := os.ReadFile(path)
				if e != nil {
					t.Fatal(e)
				}
				return string(d)
			}
			write(tc.old)
			run := func(action string) {
				t.Helper()
				msg, e := Run(dir, action, b)
				if e != nil || strings.Contains(msg, b.Token) || strings.Contains(msg, "existing") {
					t.Fatalf("%s failed or leaked: %v", action, e)
				}
			}
			run("preview")
			if read() != tc.old {
				t.Fatal("preview wrote config")
			}
			run("apply")
			b.Port++
			run("apply")
			data := read()
			if !strings.Contains(data, b.url()) || !strings.Contains(data, "existing") || !strings.Contains(data, b.Model) {
				t.Fatal(data)
			}
			write("external")
			for _, op := range []string{"apply", "restore"} {
				_, err = Run(dir, op, b)
				if tc.agent == "copilot" {
					if err == nil || read() != "external" {
						t.Fatal(op, err)
					}
				} else if !errors.Is(err, errConflict) || read() != "external" {
					t.Fatal(op, err)
				}
			}
			write(data)
			run("restore")
			if tc.agent == "copilot" {
				if !jsonEqualIgnoringEmptyArrays(read(), tc.old) {
					t.Fatal("restore changed config")
				}
			} else if read() != tc.old {
				t.Fatal("restore changed bytes")
			}
			if len(paths) > 1 {
				if _, err = os.Stat(paths[1]); !os.IsNotExist(err) {
					t.Fatal("extra file left behind")
				}
			}
		})
	}
}
func TestProtocols(t *testing.T) {
	for _, agent := range []string{"codex", "claude", "copilot", "dsh"} {
		for protocol := range apis {
			b := Binding{Agent: agent, Protocol: protocol, Port: 7777, Native: true, Token: "cover_local_test"}
			allowed := agent == "codex" && protocol == "responses" || agent == "claude" && protocol == "messages"
			if (b.validate() == nil) != allowed {
				t.Fatal(agent, protocol)
			}
			if allowed {
				data, e := b.render(0, nil)
				if e != nil || strings.Contains(string(data), b.Token) {
					t.Fatal(agent, e)
				}
			}
			if strings.HasSuffix(b.url(), "/v1") == (protocol == "messages") {
				t.Fatal(b.url())
			}
			b.Native = false
			b.Model = "fake"
			b.Token = "upstream"
			if b.validate() == nil {
				t.Fatal("accepted upstream key")
			}
		}
	}
}

func TestClaudeCustomModelSettings(t *testing.T) {
	b := Binding{Agent: "claude", ID: "company", Name: "Company", Model: "deepseek-flash", Protocol: "messages", Token: "cover_local_claude", Port: 8897}
	raw, err := b.render(0, nil)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		t.Fatalf("invalid Claude settings: %s", raw)
	}
	env, ok := doc["env"].(map[string]any)
	if !ok || env["ANTHROPIC_BASE_URL"] != b.url() || env["ANTHROPIC_AUTH_TOKEN"] != b.Token || env["ANTHROPIC_MODEL"] != b.Model || doc["model"] != b.Model {
		t.Fatalf("Claude model settings missing: %s", raw)
	}
	if _, ok := env["ANTHROPIC_API_KEY"]; ok {
		t.Fatal("Claude settings kept ANTHROPIC_API_KEY beside the local token")
	}
}

func TestCopilotProviderModelHasDisplayName(t *testing.T) {
	b := Binding{Agent: "copilot", ID: "company", Name: "litellm · Messages", Model: "deepseek-flash", Protocol: "messages", Token: "cover_local_copilot", Port: 8896}
	raw, err := b.render(0, nil)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Providers []struct{ Name, Type, BaseURL string } `json:"providers"`
		Models    []struct{ ID, Provider, Name string }  `json:"models"`
	}
	if json.Unmarshal(raw, &doc) != nil || len(doc.Providers) != 1 || len(doc.Models) != 1 {
		t.Fatalf("invalid Copilot providers: %s", raw)
	}
	p, m := doc.Providers[0], doc.Models[0]
	if p.Name != b.providerName() || p.Type != "anthropic" || p.BaseURL != b.url() || m.ID != b.Model || m.Provider != p.Name {
		t.Fatalf("bad Copilot provider/model: %s", raw)
	}
	if m.Name != "Cover · litellm · Messages · deepseek-flash" {
		t.Fatalf("Copilot display name = %q", m.Name)
	}
}

func jsonEqualIgnoringEmptyArrays(got, want string) bool {
	var g, w any
	if json.Unmarshal([]byte(got), &g) != nil || json.Unmarshal([]byte(want), &w) != nil {
		return false
	}
	return reflect.DeepEqual(normalizeEmptyArrays(g), normalizeEmptyArrays(w))
}

func normalizeEmptyArrays(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, value := range x {
			if arr, ok := value.([]any); ok && len(arr) == 0 {
				delete(x, k)
				continue
			}
			x[k] = normalizeEmptyArrays(value)
		}
	case []any:
		for i, value := range x {
			x[i] = normalizeEmptyArrays(value)
		}
	}
	return v
}
