package uimanager

import (
	"context"
	"encoding/json"
	"fmt"
	provider "github.com/DavidCarliez/cover/internal/uiprovider"
	proxy "github.com/DavidCarliez/cover/internal/uiproxy"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestManagementAccess(t *testing.T) {
	m, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer m.Close()
	h := m.handler("localhost", "secret")
	for _, c := range []struct {
		token, origin, host string
		code                int
	}{{"", "", "localhost", 403}, {"secret", "https://other.test", "localhost", 403}, {"secret", "", "other.test", 403}, {"secret", "http://localhost", "localhost", 200}} {
		r := httptest.NewRequest("POST", "http://"+c.host+"/api", strings.NewReader(`{"action":"state"}`))
		r.Header.Set("X-Cover", c.token)
		r.Header.Set("Origin", c.origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.code {
			t.Errorf("unexpected status %d", w.Code)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost/", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "<script") {
		t.Fatal("missing embedded frontend")
	}
}

func TestParallelProxies(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		var req struct{ Model, Input string }
		if json.Unmarshal(data, &req) != nil || r.Header.Get("Authorization") != "Bearer ephemeral-test" {
			t.Error("bad upstream request")
		}
		if strings.Contains(req.Input, "CommonWord") || strings.Contains(req.Input, "Local"+req.Model) || strings.Contains(req.Input, "NewWord") {
			t.Error("unmasked words")
		}
		if !strings.Contains(req.Input, "OtherWord") {
			t.Error("wrong policy")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(data)
	}))
	defer up.Close()
	dir := t.TempDir()
	m, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer m.Close()
	do := func(q request) {
		t.Helper()
		if _, e := m.execute(context.Background(), q); e != nil {
			t.Fatal(e)
		}
	}
	v := provider.Provider{ID: "company", Name: "company", Protocol: "responses", URL: up.URL + "/v1"}
	do(request{Action: "provider", Provider: v, Key: "ephemeral-test"})
	v.URL += "/new"
	if _, e = m.key(v, ""); e == nil {
		t.Fatal("key reused after URL change")
	}
	do(request{Action: "rules", Rules: []proxy.Rule{{Value: "CommonWord"}}})
	created := map[string]Proxy{}
	for _, id := range []string{"alpha", "beta", "gamma"} {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := ln.Addr().(*net.TCPAddr).Port
		ln.Close()
		p := Proxy{ID: id, Name: id, Model: id, Port: port, Auto: true, Provider: v.ID, Rules: []proxy.Rule{{Value: "Local" + id}}}
		do(request{Action: "proxy", Proxy: p})
		created[id] = p
		do(request{Action: "start", ID: id})
	}
	send := func(p Proxy, token, word string, code int) {
		text := word + " Local" + p.ID + " OtherWord"
		req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/v1/responses", p.Port), strings.NewReader(`{"input":"`+text+`"}`))
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Error(err)
			return
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		if res.StatusCode != code || code == 200 && !strings.Contains(string(body), text) {
			t.Errorf("status %d or restore failed: %s", res.StatusCode, body)
		}
	}
	send(created["alpha"], m.cfg.Tokens["beta"], "CommonWord", 401)
	var wg sync.WaitGroup
	for _, p := range created {
		wg.Go(func() { send(p, m.cfg.Tokens[p.ID], "CommonWord", 200) })
	}
	wg.Wait()
	do(request{Action: "rules", Rules: []proxy.Rule{{Value: "NewWord"}}})
	if m.updateRules([]proxy.Rule{{Regex: true, Value: "["}}) == nil {
		t.Fatal("accepted invalid rules")
	}
	send(created["alpha"], m.cfg.Tokens["alpha"], "NewWord", 200)
	m.Close()
	data, e := os.ReadFile(filepath.Join(dir, "manager.json"))
	if e != nil || strings.Contains(string(data), "ephemeral-test") {
		t.Fatal("unsafe persistence")
	}
	again, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer again.Close()
	if len(again.failures) != 3 {
		t.Fatalf("missing credentials should fail three custom proxies, got %v", again.failures)
	}
	for _, id := range []string{"alpha", "beta", "gamma"} {
		if again.running[id] != nil || again.failures[id] == "" {
			t.Fatalf("missing credentials did not stop autostart for %s", id)
		}
	}
}

func TestSeedsAccountProvidersOnce(t *testing.T) {
	dir := t.TempDir()
	m, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.cfg.Providers) != 2 {
		t.Fatalf("want two built-in account providers, got %d", len(m.cfg.Providers))
	}
	for _, id := range []string{"codex-account", "claude-account"} {
		p, ok := m.cfg.provider(id)
		wantURL := map[string]string{"codex-account": "https://chatgpt.com/backend-api/codex", "claude-account": "https://api.anthropic.com"}[id]
		if !ok || !p.Native || p.HasKey || p.Persist || p.URL != wantURL {
			t.Fatalf("bad preset %q: %+v", id, p)
		}
		q := proxyForTest(t, m, id)
		if q.Name != p.Name+" 代理" || q.Model != "" || !q.Auto || !q.Strict || q.Provider != id {
			t.Fatalf("bad preset proxy for %q: %+v", id, q)
		}
	}
	codexProxy := proxyForTest(t, m, "codex-account")
	if _, err = m.execute(context.Background(), request{Action: "deleteProvider", ID: "codex-account"}); err == nil {
		t.Fatal("deleted a provider with a linked proxy")
	}
	if _, err = m.execute(context.Background(), request{Action: "stop", ID: codexProxy.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err = m.execute(context.Background(), request{Action: "deleteProxy", ID: codexProxy.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err = m.execute(context.Background(), request{Action: "deleteProvider", ID: "codex-account"}); err != nil {
		t.Fatal(err)
	}
	m.Close()
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if _, exists := reopened.cfg.provider("codex-account"); exists {
		t.Fatal("deleted default provider was re-added")
	}
	if _, exists := reopened.cfg.provider("claude-account"); !exists {
		t.Fatal("missing Claude account provider")
	}
	if len(reopened.cfg.Proxies) != 1 || reopened.cfg.Proxies[0].Provider != "claude-account" {
		t.Fatalf("deleted default proxy was re-added: %+v", reopened.cfg.Proxies)
	}
}

func TestSeedsOldConfigWithoutOverwritingCollision(t *testing.T) {
	dir := t.TempDir()
	old := config{
		Providers: []provider.Provider{{ID: "codex-account", Name: "我的自定义路由", URL: "https://example.invalid/v1", Protocol: "responses"}},
		Proxies:   []Proxy{}, Rules: []proxy.Rule{}, Refs: map[string]string{}, Tokens: map[string]string{},
	}
	data, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "manager.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	m, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	p, _ := m.cfg.provider("codex-account")
	if p.Name != "我的自定义路由" || p.Native {
		t.Fatalf("overwrote user provider: %+v", p)
	}
	if len(m.cfg.Providers) != 2 {
		t.Fatalf("want original provider plus Claude, got %+v", m.cfg.Providers)
	}
	if !m.cfg.DefaultsSeeded {
		t.Fatal("migration was not persisted")
	}
	if len(m.cfg.Proxies) != 1 || m.cfg.Proxies[0].Provider != "claude-account" {
		t.Fatalf("collision provider should not receive an incomplete proxy: %+v", m.cfg.Proxies)
	}
	if !m.cfg.DefaultProxiesSeeded {
		t.Fatal("default proxy backfill was not persisted")
	}
	m.Close()
	m2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	if len(m2.cfg.Providers) != 2 {
		t.Fatal("default migration repeated")
	}
	if len(m2.cfg.Proxies) != 1 {
		t.Fatal("default proxy migration repeated")
	}
}

func proxyForTest(t *testing.T, m *Manager, providerID string) Proxy {
	t.Helper()
	var found []Proxy
	for _, p := range m.cfg.Proxies {
		if p.Provider == providerID {
			found = append(found, p)
		}
	}
	if len(found) != 1 {
		t.Fatalf("want one proxy for %q, got %+v", providerID, found)
	}
	return found[0]
}
