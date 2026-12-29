package uimanager

import (
	"context"
	"encoding/json"
	provider "github.com/DavidCarliez/cover/internal/uiprovider"
	proxy "github.com/DavidCarliez/cover/internal/uiproxy"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLiveEditDoesNotInterruptOldRequest(t *testing.T) {
	entered, release := make(chan struct{}, 1), make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Text map[string]string `json:"text"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			http.Error(w, "invalid", 400)
			return
		}
		phase := "after"
		if body.Text["verbosity"] != "" {
			phase = "before"
			entered <- struct{}{}
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"phase": phase})
	}))
	defer upstream.Close()
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	do := func(q request) {
		t.Helper()
		if _, err := m.execute(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	v := provider.Provider{ID: "localtest", Name: "Local", Protocol: "responses", URL: upstream.URL}
	do(request{Action: "provider", Provider: v, Key: "test-key"})
	p := Proxy{ID: "hot", Provider: v.ID, Name: "hot", Protocol: v.Protocol, Model: "before", Port: freeAutoStartTestPort(t), Strict: true}
	do(request{Action: "proxy", Proxy: p})
	do(request{Action: "start", ID: p.ID})
	url, token := bindingURL(p)+"/responses", m.cfg.Tokens[p.ID]
	send := func() string {
		req, _ := http.NewRequest("POST", url, strings.NewReader(`{"input":"hi","text":{"verbosity":"low"}}`))
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := (&http.Client{Timeout: 6 * time.Second}).Do(req)
		if err != nil {
			return err.Error()
		}
		defer resp.Body.Close()
		var got map[string]string
		if json.NewDecoder(resp.Body).Decode(&got) != nil {
			return resp.Status
		}
		return got["phase"]
	}
	done := make(chan string, 1)
	go func() { done <- send() }()
	select {
	case <-entered:
	case msg := <-done:
		t.Fatal(msg)
	case <-time.After(5 * time.Second):
		t.Fatal("upstream timeout")
	}
	changed := p
	changed.Model = "after"
	if _, err = m.execute(context.Background(), request{Action: "proxy", Proxy: changed}); err == nil {
		t.Fatal("changed model while running")
	}
	p.DropVerbosity = true
	do(request{Action: "proxy", Proxy: p})
	if got := send(); got != "after" {
		t.Fatalf("new request: %s", got)
	}
	close(release)
	if got := <-done; got != "before" {
		t.Fatalf("in flight: %s", got)
	}
	p.Rules = []proxy.Rule{{Regex: true, Value: "["}}
	if _, err = m.execute(context.Background(), request{Action: "proxy", Proxy: p}); err == nil {
		t.Fatal("invalid rule accepted")
	}
	if got := send(); got != "after" {
		t.Fatalf("rollback: %s", got)
	}
	do(request{Action: "stop", ID: p.ID})
	do(request{Action: "proxy", Proxy: changed})
	if saved, _ := m.cfg.proxy(p.ID); saved.Model != changed.Model {
		t.Fatal("stopped proxy did not save model")
	}
}
