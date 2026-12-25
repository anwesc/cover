package uimanager

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	agent "github.com/DavidCarliez/cover/internal/uiagent"
	provider "github.com/DavidCarliez/cover/internal/uiprovider"
	proxy "github.com/DavidCarliez/cover/internal/uiproxy"
)

func TestClientBindingsSharedAndSingleSlot(t *testing.T) {
	dir := t.TempDir()
	codexHome := filepath.Join(dir, "codex")
	copilotConfig := filepath.Join(dir, "copilot", "providers.json")
	dshHome := filepath.Join(dir, "dsh")
	t.Setenv("CODEX_HOME", codexHome)
	t.Setenv("COPILOT_PROVIDERS_CONFIG", copilotConfig)
	t.Setenv("DSH_HOME", dshHome)
	t.Setenv("DSH_PROFILE", "test")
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
	v := provider.Provider{ID: "company", Name: "Company", Protocol: "responses", URL: "https://example.invalid/v1", Models: []string{"model-one"}}
	do(request{Action: "provider", Provider: v, Key: "ephemeral-test"})
	free := func() int {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := ln.Addr().(*net.TCPAddr).Port
		_ = ln.Close()
		return port
	}
	p1 := Proxy{ID: "p1", Name: "One", Provider: v.ID, Protocol: "responses", Model: "model-one", Port: free(), Strict: true, Rules: []proxy.Rule{}}
	p2 := Proxy{ID: "p2", Name: "Two", Provider: v.ID, Protocol: "responses", Model: "model-one", Port: free(), Strict: true, Rules: []proxy.Rule{}}
	do(request{Action: "proxy", Proxy: p1})
	do(request{Action: "proxy", Proxy: p2})
	do(request{Action: "start", ID: "p1"})
	do(request{Action: "start", ID: "p2"})
	do(request{Action: "apply", ID: "p1", Agent: "codex"})
	if got := agent.ActiveBindings(m.dir)["codex"]; !slices.Equal(got, []string{"p1"}) {
		t.Fatalf("codex binding = %v", got)
	}
	do(request{Action: "apply", ID: "p2", Agent: "codex"})
	if got := agent.ActiveBindings(m.dir)["codex"]; !slices.Equal(got, []string{"p2"}) {
		t.Fatalf("codex did not switch: %v", got)
	}
	codexData, err := os.ReadFile(filepath.Join(codexHome, "config.toml"))
	if err != nil || strings.Contains(string(codexData), bindingURL(p1)) || !strings.Contains(string(codexData), bindingURL(p2)) {
		t.Fatalf("codex config = %s, %v", codexData, err)
	}
	do(request{Action: "apply", ID: "p1", Agent: "copilot"})
	do(request{Action: "apply", ID: "p2", Agent: "copilot"})
	do(request{Action: "apply", ID: "p1", Agent: "dsh"})
	active := agent.ActiveBindings(m.dir)
	if !slices.Equal(active["copilot"], []string{"p1", "p2"}) || !slices.Equal(active["dsh"], []string{"p1"}) {
		t.Fatalf("multi bindings = %v", active)
	}
	copilotData, err := os.ReadFile(copilotConfig)
	if err != nil || !strings.Contains(string(copilotData), bindingURL(p1)) || !strings.Contains(string(copilotData), bindingURL(p2)) {
		t.Fatalf("copilot config = %s, %v", copilotData, err)
	}
	if _, err = m.execute(context.Background(), request{Action: "proxy", Proxy: p1}); err == nil {
		t.Fatal("edited a proxy with active client bindings")
	}
	do(request{Action: "unbind", ID: "p1", Agent: "copilot"})
	if got := agent.ActiveBindings(m.dir)["copilot"]; !slices.Equal(got, []string{"p2"}) {
		t.Fatalf("after unbind = %v", got)
	}
	copilotData, _ = os.ReadFile(copilotConfig)
	if strings.Contains(string(copilotData), bindingURL(p1)) || !strings.Contains(string(copilotData), bindingURL(p2)) {
		t.Fatalf("unbound proxy remained: %s", copilotData)
	}
	do(request{Action: "restore", ID: "p2", Agent: "copilot"})
	if _, err := os.Stat(copilotConfig); !os.IsNotExist(err) {
		t.Fatalf("copilot original absence not restored: %v", err)
	}
	do(request{Action: "restore", ID: "p1", Agent: "dsh"})
	if len(agent.ActiveBindings(m.dir)["dsh"]) != 0 {
		t.Fatal("dsh binding remained after restore")
	}
}

func bindingURL(p Proxy) string {
	return fmt.Sprintf("http://127.0.0.1:%d/v1", p.Port)
}

func TestDeleteProxyUnbindsClients(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("COPILOT_PROVIDERS_CONFIG", filepath.Join(dir, "copilot", "providers.json"))
	t.Setenv("DSH_HOME", filepath.Join(dir, "dsh"))
	t.Setenv("DSH_PROFILE", "test")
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
	v := provider.Provider{ID: "company", Name: "Company", Protocol: "responses", URL: "https://example.invalid/v1", Models: []string{"model-one"}}
	do(request{Action: "provider", Provider: v, Key: "ephemeral-test"})
	p := proxyForTest(t, m, v.ID)
	do(request{Action: "start", ID: p.ID})
	do(request{Action: "apply", ID: p.ID, Agent: "copilot"})
	do(request{Action: "apply", ID: p.ID, Agent: "dsh"})
	if got := agent.ActiveBindings(m.dir); !slices.Contains(got["copilot"], p.ID) || !slices.Contains(got["dsh"], p.ID) {
		t.Fatalf("bindings were not created: %v", got)
	}
	do(request{Action: "stop", ID: p.ID})
	do(request{Action: "deleteProxy", ID: p.ID})
	if _, ok := m.cfg.proxy(p.ID); ok {
		t.Fatal("bound proxy was not deleted")
	}
	if got := agent.ActiveBindings(m.dir); slices.Contains(got["copilot"], p.ID) || slices.Contains(got["dsh"], p.ID) {
		t.Fatalf("bindings survived deletion: %v", got)
	}
}
