package uimanager

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestMigrateWindowsConfig(t *testing.T) {
	base := t.TempDir()
	legacy := filepath.Join(base, "Roaming", "cover-ui")
	target := filepath.Join(base, "home", ".config", "cover-ui")
	if err := os.MkdirAll(filepath.Join(legacy, "agent-backups"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "manager.json"), []byte(`{"proxies":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "agent-backups", "codex.json"), []byte("backup"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := migrateWindowsConfig(legacy, target); err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]string{"manager.json": `{"proxies":[]}`, `agent-backups/codex.json`: "backup"} {
		got, err := os.ReadFile(filepath.Join(target, filepath.FromSlash(rel)))
		if err != nil || string(got) != want {
			t.Fatalf("%s: %q, %v", rel, got, err)
		}
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("old config still exists after move: %v", err)
	}
}

func TestMigrateWindowsConfigDoesNotOverwriteNewDirectory(t *testing.T) {
	base := t.TempDir()
	legacy := filepath.Join(base, "old")
	target := filepath.Join(base, "new")
	for _, dir := range []string{legacy, target} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(legacy, "marker"), []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "marker"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := migrateWindowsConfig(legacy, target); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(target, "marker"))
	if err != nil || string(got) != "new" {
		t.Fatalf("target changed: %q, %v", got, err)
	}
	if got, err = os.ReadFile(filepath.Join(legacy, "marker")); err != nil || string(got) != "old" {
		t.Fatalf("legacy changed: %q, %v", got, err)
	}
}

func TestCopyConfigTree(t *testing.T) {
	base := t.TempDir()
	src, dst := filepath.Join(base, "src"), filepath.Join(base, "dst")
	if err := os.MkdirAll(filepath.Join(src, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "one"), []byte("one"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "nested", "two"), []byte("two"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := copyConfigTree(src, dst); err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]string{"one": "one", "nested/two": "two"} {
		got, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(rel)))
		if err != nil || string(got) != want {
			t.Fatalf("%s: %q, %v", rel, got, err)
		}
	}
}

func TestDefaultDirMigratesWindowsAppData(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows-specific path")
	}
	home, appdata := t.TempDir(), t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", appdata)
	legacy := filepath.Join(appdata, "cover-ui")
	if err := os.MkdirAll(legacy, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "desktop.json"), []byte(`{"notifications":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := DefaultDir()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".config", "cover-ui")
	if !sameWindowsPath(got, want) {
		t.Fatalf("DefaultDir=%q, want %q", got, want)
	}
	if data, err := os.ReadFile(filepath.Join(got, "desktop.json")); err != nil || string(data) != `{"notifications":true}` {
		t.Fatalf("migrated data=%q, err=%v", data, err)
	}
}
