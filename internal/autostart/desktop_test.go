package autostart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktop(t *testing.T) {
	path := filepath.Join(t.TempDir(), "autostart", "cover-ui.desktop")
	check := func(want bool) {
		t.Helper()
		if got, err := desktopEnabled(path); err != nil || got != want {
			t.Fatalf("enabled=%v err=%v", got, err)
		}
	}
	check(false)
	if err := setDesktop(path, true, `/demo 我的/"$%f\cover`); err != nil {
		t.Fatal(err)
	}
	check(true)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `Exec="/demo 我的/\\"\\$%%f\\\\cover" --login`) {
		t.Fatalf("bad quoting: %s", data)
	}
	if err := os.WriteFile(path, append(data, "Hidden=true\n"...), 0600); err != nil {
		t.Fatal(err)
	}
	check(false)
	for range 2 {
		if err := setDesktop(path, false, ""); err != nil {
			t.Fatal(err)
		}
	}
	check(false)
}
