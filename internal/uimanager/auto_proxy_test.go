package uimanager

import (
	"context"
	"strings"
	"testing"

	provider "github.com/DavidCarliez/cover/internal/uiprovider"
)

func TestNewProviderCreatesProxyOnce(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	before := len(m.cfg.Proxies)
	v := provider.Provider{ID: "company", Name: "Company", Protocol: "responses", URL: "https://example.invalid/v1", Models: []string{"model-a", "model-b"}}
	if _, err = m.execute(context.Background(), request{Action: "provider", Provider: v, Key: "ephemeral-test"}); err != nil {
		t.Fatal(err)
	}
	if len(m.cfg.Proxies) != before+1 {
		t.Fatalf("want one automatic proxy, got %d", len(m.cfg.Proxies))
	}
	q := proxyForTest(t, m, v.ID)
	if q.Name != "Company 代理" || q.Model != "model-a" || !q.Auto || !q.Strict || q.Rules == nil {
		t.Fatalf("unexpected automatic proxy: %+v", q)
	}
	if !strings.HasPrefix(m.cfg.Tokens[q.ID], "cover_local_") {
		t.Fatalf("automatic proxy has no local token: %+v", m.cfg.Tokens)
	}
	for _, existing := range m.cfg.Proxies {
		if existing.ID != q.ID && existing.Port == q.Port {
			t.Fatalf("automatic proxy reused port %d", q.Port)
		}
	}
	v.Name = "Company Renamed"
	if _, err = m.execute(context.Background(), request{Action: "provider", Provider: v, Key: "ephemeral-test"}); err != nil {
		t.Fatal(err)
	}
	if len(m.cfg.Proxies) != before+1 {
		t.Fatalf("editing a provider created another proxy: %d", len(m.cfg.Proxies))
	}

	withoutModel := provider.Provider{ID: "company-two", Name: "No Model", Protocol: "responses", URL: "https://example.invalid/v1"}
	if _, err = m.execute(context.Background(), request{Action: "provider", Provider: withoutModel, Key: "ephemeral-test"}); err != nil {
		t.Fatal(err)
	}
	if len(m.cfg.Proxies) != before+1 {
		t.Fatal("created an unusable proxy without a model")
	}
}

func TestBackfillsDefaultProviderProxiesOnce(t *testing.T) {
	dir := t.TempDir()
	m, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	old := m.cfg
	old.Proxies = []Proxy{}
	old.Tokens = map[string]string{}
	old.DefaultProxiesSeeded = false
	if err = m.save(old); err != nil {
		t.Fatal(err)
	}
	m.Close()
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(reopened.cfg.Proxies) != 2 {
		t.Fatalf("want default provider proxies backfilled, got %+v", reopened.cfg.Proxies)
	}
	codex := proxyForTest(t, reopened, "codex-account")
	claude := proxyForTest(t, reopened, "claude-account")
	if codex.Port == claude.Port || !codex.Auto || !claude.Auto {
		t.Fatalf("invalid backfilled proxies: %+v %+v", codex, claude)
	}
	if _, err = reopened.execute(context.Background(), request{Action: "stop", ID: codex.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err = reopened.execute(context.Background(), request{Action: "deleteProxy", ID: codex.ID}); err != nil {
		t.Fatal(err)
	}
	reopened.Close()
	finally, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer finally.Close()
	if len(finally.cfg.Proxies) != 1 || finally.cfg.Proxies[0].Provider != "claude-account" {
		t.Fatalf("deleted default proxy was re-added: %+v", finally.cfg.Proxies)
	}
}
