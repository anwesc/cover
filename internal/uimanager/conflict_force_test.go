package uimanager

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agent "github.com/DavidCarliez/cover/internal/uiagent"
	provider "github.com/DavidCarliez/cover/internal/uiprovider"
	proxy "github.com/DavidCarliez/cover/internal/uiproxy"
)

func TestManagerConflictForceApply(t *testing.T) {
	dir := t.TempDir()
	codex := filepath.Join(dir, "codex")
	t.Setenv("CODEX_HOME", codex)
	m, err := Open(dir)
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
	v := provider.Provider{ID: "conflict", Name: "Conflict", Protocol: "responses", URL: "https://example.invalid/v1", Models: []string{"m"}}
	do(request{Action: "provider", Provider: v, Key: "ephemeral"})
	port := func() int {
		l, _ := net.Listen("tcp4", "127.0.0.1:0")
		p := l.Addr().(*net.TCPAddr).Port
		_ = l.Close()
		return p
	}
	p1 := Proxy{ID: "p1", Name: "P1", Provider: v.ID, Protocol: "responses", Model: "m", Port: port(), Strict: true, Rules: []proxy.Rule{}}
	p2 := Proxy{ID: "p2", Name: "P2", Provider: v.ID, Protocol: "responses", Model: "m", Port: port(), Strict: true, Rules: []proxy.Rule{}}
	do(request{Action: "proxy", Proxy: p1})
	do(request{Action: "proxy", Proxy: p2})
	do(request{Action: "start", ID: "p1"})
	do(request{Action: "start", ID: "p2"})
	do(request{Action: "apply", ID: "p1", Agent: "codex"})
	cf := filepath.Join(codex, "config.toml")
	raw, _ := os.ReadFile(cf)
	if err := os.WriteFile(cf, append(raw, []byte("\n# Codex rewritten\nmodel_reasoning_effort = \"high\"\n")...), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.execute(context.Background(), request{Action: "apply", ID: "p2", Agent: "codex"}); err == nil {
		t.Fatal("ordinary apply ignored external modification")
	}
	do(request{Action: "apply", ID: "p2", Agent: "codex", Force: true})
	if got := agent.ActiveBindings(dir)["codex"]; len(got) != 1 || got[0] != "p2" {
		t.Fatalf("bindings=%v", got)
	}
	raw, _ = os.ReadFile(cf)
	if strings.Contains(string(raw), "Codex rewritten") {
		t.Fatal("force apply did not rebuild from baseline")
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "agent-backups", "conflicts"))
	if len(entries) == 0 {
		t.Fatal("conflicting config was not archived")
	}
}
