package uimanager

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	provider "github.com/DavidCarliez/cover/internal/uiprovider"
)

func TestDropVerbosityHotToggle(t *testing.T) {
	requests := make(chan []byte, 4)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests <- body
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()
	m, err := Open(t.TempDir())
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
	v := provider.Provider{ID: "v", Name: "V", Protocol: "responses", URL: upstream.URL + "/v1", Models: []string{"m"}}
	do(request{Action: "provider", Provider: v, Key: "ephemeral"})
	var p Proxy
	for _, candidate := range m.cfg.Proxies {
		if candidate.Provider == v.ID {
			p = candidate
		}
	}
	if p.ID == "" {
		t.Fatal("auto proxy missing")
	}
	do(request{Action: "start", ID: p.ID})
	send := func() map[string]any {
		body := `{"input":"hi","text":{"verbosity":"medium"}}`
		req, _ := http.NewRequest("POST", "http://127.0.0.1:"+itoa(p.Port)+"/v1/responses", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+m.cfg.Tokens[p.ID])
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		upstreamBody := <-requests
		var got map[string]any
		_ = json.Unmarshal(upstreamBody, &got)
		return got
	}
	before := send()
	if _, present := before["text"].(map[string]any)["verbosity"]; !present {
		t.Fatal("baseline request had no verbosity")
	}
	if err := m.setDropVerbosity(p.ID, true); err != nil {
		t.Fatal(err)
	}
	after := send()
	if _, present := after["text"]; present {
		t.Fatal("text object still present after dropping its only field")
	}
	has := false
	for _, q := range m.cfg.Proxies {
		if q.ID == p.ID && q.DropVerbosity {
			has = true
		}
	}
	if !has {
		t.Fatal("flag not persisted in memory")
	}
}

func itoa(n int) string {
	var b [20]byte
	i := len(b)
	for {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
		if n == 0 {
			break
		}
	}
	return string(b[i:])
}
