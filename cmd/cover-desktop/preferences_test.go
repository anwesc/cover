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
func TestUpdatePreferencesPersistAndValidate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "desktop.json")
	s := store{enabled: func() (bool, error) { return false, nil }}
	if err := s.load(path, true); err != nil {
		t.Fatal(err)
	}
	if s.current.UpdateChannel != "stable" {
		t.Fatalf("default channel = %q", s.current.UpdateChannel)
	}
	p := s.current.preferences
	p.UpdateChannel = "prerelease"
	p.UpdateSources = []string{"anwesc/cover", "https://mirror.example/cover/releases"}
	if err := s.save(p); err != nil {
		t.Fatal(err)
	}
	again := store{enabled: func() (bool, error) { return false, nil }}
	if err := again.load(path, true); err != nil {
		t.Fatal(err)
	}
	got := again.current.preferences
	if got.UpdateChannel != "prerelease" || len(got.UpdateSources) != 2 || got.UpdateSources[0] != "https://github.com/anwesc/cover/releases" {
		t.Fatalf("persisted update prefs = %+v", got)
	}
	bad := p
	bad.UpdateSources = []string{"http://insecure.example/rules"}
	if err := s.save(bad); err == nil {
		t.Fatal("accepted insecure update source")
	}
	bad = p
	bad.UpdateChannel = "nightly"
	if err := s.save(bad); err == nil {
		t.Fatal("accepted unknown update channel")
	}
}
