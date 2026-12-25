package uimanager

import (
	"context"
	"testing"

	provider "github.com/DavidCarliez/cover/internal/uiprovider"
)

func TestMultiProtocolProviderAutoProxyAndSelection(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	v := provider.Provider{ID: "multi", Name: "Multi", Protocols: []provider.Endpoint{
		{Protocol: "responses", URL: "https://api.example/v1", Models: []string{}},
		{Protocol: "chat", URL: "https://chat.example/v1", Models: []string{"chat-model"}},
	}}
	if _, err = m.execute(context.Background(), request{Action: "provider", Provider: v, Key: "key"}); err != nil {
		t.Fatal(err)
	}
	var auto Proxy
	for _, p := range m.cfg.Proxies {
		if p.Provider == v.ID {
			auto = p
		}
	}
	if auto.ID == "" || auto.Protocol != "chat" || auto.Model != "chat-model" {
		t.Fatalf("auto proxy = %+v", auto)
	}
	if ep, _, ok := m.cfg.proxyEndpoint(auto); !ok || ep.URL != "https://chat.example/v1" {
		t.Fatalf("auto proxy endpoint = %+v %v", ep, ok)
	}
	if _, err = m.execute(context.Background(), request{Action: "proxy", Proxy: Proxy{ID: "r1", Name: "R", Provider: v.ID, Protocol: "responses", Model: "response-model", Port: auto.Port + 1, Strict: true}}); err != nil {
		t.Fatal(err)
	}
	ep, _, _ := m.cfg.proxyEndpoint(Proxy{Provider: v.ID, Protocol: "responses"})
	if ep.URL != "https://api.example/v1" {
		t.Fatalf("response endpoint = %+v", ep)
	}
}
