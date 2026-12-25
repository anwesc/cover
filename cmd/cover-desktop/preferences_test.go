package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAutostartPromptChoicePersistsOnce(t *testing.T) {
	for _, enable := range []bool{true, false} {
		name := "declined"
		if enable {
			name = "enabled"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			calls := []bool{}
			s := store{enabled: func() (bool, error) { return false, nil }, apply: func(v bool, _ string) error { calls = append(calls, v); return nil }}
			s.load(filepath.Join(dir, "desktop.json"), true)
			if s.current.AutostartPrompted || s.current.Autostart {
				t.Fatalf("first run must prompt with autostart still off: %+v", s.current.preferences)
			}
			p := s.current.preferences
			p.Autostart = enable
			p.AutostartPrompted = true
			if err := s.save(p); err != nil {
				t.Fatal(err)
			}
			if enable != (len(calls) == 1 && calls[0]) || !enable && len(calls) != 0 {
				t.Fatalf("unexpected OS autostart calls for enable=%v: %v", enable, calls)
			}
			again := store{enabled: func() (bool, error) { return enable, nil }, apply: s.apply}
			if err := again.load(filepath.Join(dir, "desktop.json"), true); err != nil {
				t.Fatal(err)
			}
			if !again.current.AutostartPrompted {
				t.Fatal("answered prompt became pending again")
			}
			if enable != again.current.Autostart {
				t.Fatalf("autostart was not restored: %+v", again.current.preferences)
			}
		})
	}
}

func TestExistingAutostartDoesNotPrompt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "desktop.json")
	if err := os.WriteFile(path, []byte(`{"autostart":false,"notifications":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := store{enabled: func() (bool, error) { return true, nil }}
	if err := s.load(path, true); err != nil {
		t.Fatal(err)
	}
	if !s.current.AutostartPrompted || !s.current.Autostart {
		t.Fatalf("enabled OS login entry should count as already confirmed: %+v", s.current.preferences)
	}
}
