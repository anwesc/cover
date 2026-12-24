package uiagent

import (
	"errors"
	"os"
	"path/filepath"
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
				if _, err = Run(dir, op, b); !errors.Is(err, errConflict) || read() != "external" {
					t.Fatal(op, err)
				}
			}
			write(data)
			run("restore")
			if read() != tc.old {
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
