package uimanager

import (
	"context"
	"slices"
	"testing"

	provider "github.com/DavidCarliez/cover/internal/uiprovider"
)

func TestNewProviderCreatesProxyForEveryUsableProtocol(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	before := len(m.cfg.Proxies)
	v := provider.Provider{ID: "multi-all", Name: "Multi All", Protocols: []provider.Endpoint{
		{Protocol: "responses", URL: "https://api.example/v1", Models: []string{"r-model"}},
		{Protocol: "chat", URL: "https://api.example/v1", Models: []string{"c-model"}},
		{Protocol: "messages", URL: "https://api.example", Models: []string{}},
	}}
	do := func(q request) {
		t.Helper()
		if _, err := m.execute(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	do(request{Action: "provider", Provider: v, Key: "ephemeral-test"})
	found := func() []Proxy {
		var out []Proxy
		for _, p := range m.cfg.Proxies {
			if p.Provider == v.ID {
				out = append(out, p)
			}
		}
		return out
	}
	got := found()
	if len(got) != 2 || len(m.cfg.Proxies) != before+2 {
		t.Fatalf("auto proxies = %+v", got)
	}
	if got[0].Protocol != "responses" || got[0].Model != "r-model" || got[1].Protocol != "chat" || got[1].Model != "c-model" {
		t.Fatalf("protocol proxies = %+v", got)
	}
	if got[0].Port == got[1].Port || got[0].Name == got[1].Name {
		t.Fatalf("proxies not distinguishable: %+v", got)
	}
	// Saving the same provider again must not add duplicates.
	do(request{Action: "provider", Provider: v})
	if len(found()) != 2 {
		t.Fatalf("duplicate auto proxies: %+v", found())
	}
	v.Protocols[2].Models = []string{"m-model"}
	do(request{Action: "provider", Provider: v})
	got = found()
	var protocols []string
	for _, p := range got {
		protocols = append(protocols, p.Protocol)
	}
	if len(got) != 3 || !slices.Contains(protocols, "messages") {
		t.Fatalf("added protocol did not get a proxy: %+v", got)
	}
	for i := range got {
		for j := i + 1; j < len(got); j++ {
			if got[i].Port == got[j].Port {
				t.Fatalf("duplicate port in %+v", got)
			}
		}
	}
}
