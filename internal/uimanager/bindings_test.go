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
	original := m.running[p1.ID]
	token := m.cfg.Tokens[p1.ID]
	prev := original.handler.Load()
	p1.RedactImages = true
	p1.Strict = false
	changedModel := p1
	changedModel.Model = "updated"
	if _, err = m.execute(context.Background(), request{Action: "proxy", Proxy: changedModel}); err == nil {
		t.Fatal("changed model while running and bound")
	}
	p1.Rules = []proxy.Rule{{Value: "private-demo"}}
	do(request{Action: "proxy", Proxy: p1})
	if m.running[p1.ID] != original || prev == original.handler.Load() || m.cfg.Tokens[p1.ID] != token {
		t.Fatal("incorrect handler switch")
	}
	locked := p1
	locked.Port = free()
	if _, err = m.execute(context.Background(), request{Action: "proxy", Proxy: locked}); err == nil {
		t.Fatal("changed bound port")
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
	blocked, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer blocked.Close()
	moved := p1
	moved.Port = blocked.Addr().(*net.TCPAddr).Port
	last := original.handler.Load()
	if err = m.changeProxy(request{Action: "proxy", Proxy: moved}); err == nil {
		t.Fatal("occupied port accepted")
	}
	if saved, _ := m.cfg.proxy(p1.ID); saved.Port != p1.Port || m.running[p1.ID] != original || original.handler.Load() != last {
		t.Fatal("failed edit changed proxy")
	}
	moved.Port = free()
	do(request{Action: "proxy", Proxy: moved})
	if m.running[p1.ID] == original {
		t.Fatal("listener not switched")
	}
	conn, err := net.Dial("tcp4", m.running[p1.ID].server.Addr)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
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
