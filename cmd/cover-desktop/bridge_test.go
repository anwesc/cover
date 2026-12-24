package main

import (
	"github.com/DavidCarliez/cover/internal/uimanager"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktop(t *testing.T) {
	dir := t.TempDir()
	m, err := uimanager.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	b := bridge{manager: m, token: "test"}
	b.prefs.path = filepath.Join(dir, "prefs.json")
	h := b.assets()
	call := func(token, body string, code int) string {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api", strings.NewReader(body))
		req.Header.Set("X-Cover", token)
		h.ServeHTTP(w, req)
		if w.Code != code {
			t.Fatal(w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	call("bad", `{"action":"state"}`, 403)
	call("test", `{"action":"state"}`, 200)
	call("test", `{"action":"savePreferences","preferences":{"hidden":true,"tray":true,"hideOnClose":true,"notifications":true}}`, 200)
	p := b.prefs.get()
	if p.Hidden || p.HideOnClose || p.Tray || !p.Notifications {
		t.Fatal(p)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/?desktop=1", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "<script") {
		t.Fatal("assets missing")
	}
	if a, f := counts([]uimanager.TrayItem{{Running: true}, {Failed: true}, {}}); a != 1 || f != 1 {
		t.Fatal(a, f)
	}
}
