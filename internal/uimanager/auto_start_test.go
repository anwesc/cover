package uimanager

import (
	"context"
	"net"
	"testing"
)

func freeAutoStartTestPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}

func TestLegacyProxiesDefaultToAutoStartOnce(t *testing.T) {
	dir := t.TempDir()
	m, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	old := m.cfg
	old.Proxies = []Proxy{{ID: "legacy-auto", Name: "Legacy auto", Provider: "codex-account", Protocol: "responses", Port: freeAutoStartTestPort(t), Strict: true}}
	old.Tokens = map[string]string{"legacy-auto": "cover_local_legacy"}
	old.ProxiesAutoStartSeeded = false
	if err := m.save(old); err != nil {
		t.Fatal(err)
	}
	m.Close()
	m, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if !m.cfg.ProxiesAutoStartSeeded {
		t.Fatal("auto-start migration was not persisted")
	}
	p, ok := m.cfg.proxy("legacy-auto")
	if !ok || !p.Auto {
		t.Fatalf("legacy proxy was not migrated to auto-start: %+v", p)
	}
	if i := m.running[p.ID]; i == nil || i.down.Load() {
		t.Fatal("migrated proxy was not started on Open")
	}
	if _, err = m.execute(context.Background(), request{Action: "stop", ID: p.ID}); err != nil {
		t.Fatal(err)
	}
	p.Auto = false
	if _, err = m.execute(context.Background(), request{Action: "proxy", Proxy: p}); err != nil {
		t.Fatal(err)
	}
	m.Close()
	m2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	if p2, _ := m2.cfg.proxy("legacy-auto"); p2.Auto {
		t.Fatal("one-time migration overrode explicit auto=false")
	}
	if _, running := m2.running["legacy-auto"]; running {
		t.Fatal("explicit auto=false proxy started")
	}
}
