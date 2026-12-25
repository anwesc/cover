package uimanager

import (
	"context"
	"maps"
	"testing"

	provider "github.com/DavidCarliez/cover/internal/uiprovider"
)

func TestBackfillAllProtocolProxiesOnce(t *testing.T) {
	dir := t.TempDir()
	m, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	v := provider.Provider{ID: "legacy", Name: "Legacy", Protocols: []provider.Endpoint{
		{Protocol: "responses", URL: "https://api.example/v1", Models: []string{"r"}},
		{Protocol: "chat", URL: "https://api.example/v1", Models: []string{"c"}},
	}}
	old := m.cfg
	old.Providers = append(append([]provider.Provider{}, old.Providers...), v)
	old.Proxies = append(append([]Proxy{}, old.Proxies...), Proxy{ID: "legacy-r", Name: "Legacy R", Provider: v.ID, Protocol: "responses", Model: "r", Port: 20001, Strict: true})
	old.Tokens = maps.Clone(old.Tokens)
	old.Tokens["legacy-r"] = "cover_local_legacy"
	old.ProtocolProxiesSeeded = false
	if err := m.save(old); err != nil {
		t.Fatal(err)
	}
	m.Close()
	m, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	var legacy []Proxy
	for _, p := range m.cfg.Proxies {
		if p.Provider == "legacy" {
			legacy = append(legacy, p)
		}
	}
	if len(legacy) != 2 {
		t.Fatalf("missing protocol proxies after migration: %+v", legacy)
	}
	var chatID string
	for _, p := range legacy {
		if p.Protocol == "chat" {
			chatID = p.ID
		}
	}
	if chatID == "" {
		t.Fatal("chat proxy not created")
	}
	if _, err := m.execute(context.Background(), request{Action: "stop", ID: chatID}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.execute(context.Background(), request{Action: "deleteProxy", ID: chatID}); err != nil {
		t.Fatal(err)
	}
	m.Close()
	m, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	legacy = legacy[:0]
	for _, p := range m.cfg.Proxies {
		if p.Provider == "legacy" {
			legacy = append(legacy, p)
		}
	}
	if len(legacy) != 1 {
		t.Fatalf("deleted proxy was re-added: %+v", legacy)
	}
}
