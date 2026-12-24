package autostart

import (
	"os"
	"path/filepath"
	"testing"
)

func TestXDG(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)
	if err := Set(true, "/example\nHidden=true"); err == nil {
		t.Fatal("accepted newline")
	}
	if err := Set(true, "/example"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "autostart", "cover-ui.desktop")); err != nil {
		t.Fatal(err)
	}
	if on, err := Enabled(); err != nil || !on {
		t.Fatal(on, err)
	}
	if err := Set(false, ""); err != nil {
		t.Fatal(err)
	}
	if on, err := Enabled(); err != nil || on {
		t.Fatal(on, err)
	}
}
