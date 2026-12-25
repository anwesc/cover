package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDevelopmentUpdateCheckIsLocal(t *testing.T) {
	oldVersion, oldRepo := version, updateRepository
	version, updateRepository = "dev", "invalid"
	defer func() { version, updateRepository = oldVersion, oldRepo }()
	b := bridge{}
	info, err := b.checkUpdate(context.Background())
	if err != nil || info.Available || info.Current != "dev" {
		t.Fatalf("development check = %+v, %v", info, err)
	}
	if err = b.installUpdate(context.Background()); err == nil {
		t.Fatal("development build tried to install an update")
	}
}
func TestUpdateSourceNormalization(t *testing.T) {
	cases := map[string]string{
		"anwesc/cover":                    "https://github.com/anwesc/cover/releases",
		"https://github.com/anwesc/cover": "https://github.com/anwesc/cover/releases",
		"https://mirror.example/cover":    "https://mirror.example/cover/releases",
	}
	for in, want := range cases {
		got, err := normalizeUpdateSource(in)
		if err != nil || got != want {
			t.Fatalf("normalize %q = %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "owner", "http://github.com/a/b", "https://u:p@example.com/releases", "https://example.com/releases?x=1"} {
		if _, err := normalizeUpdateSource(bad); err == nil {
			t.Fatalf("accepted bad source %q", bad)
		}
	}
}
func TestConfiguredUpdateSources(t *testing.T) {
	got, err := configuredUpdateSources(preferences{UpdateSources: []string{"anwesc/cover", "https://mirror.example/cover"}})
	if err != nil || len(got) != 2 || got[0] != "https://github.com/anwesc/cover/releases" || got[1] != "https://mirror.example/cover/releases" {
		t.Fatalf("sources = %v, %v", got, err)
	}
	base, err := configuredUpdateSources(preferences{})
	if err != nil || len(base) != 1 || base[0] != "https://github.com/"+updateRepository+"/releases" {
		t.Fatalf("default source = %v, %v", base, err)
	}
}

func TestDefaultUpdateRepository(t *testing.T) {
	if updateRepository != "anwesc/cover" {
		t.Fatalf("default update repository = %q", updateRepository)
	}
}

func TestCleanupDesktopUpdateArtifacts(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "cover-desktop.exe")
	keep := map[string]bool{
		"cover-desktop.exe": true, "unrelated.txt": true, "keep.previous.txt": true,
	}
	for _, name := range []string{"cover-desktop.exe", "unrelated.txt", "keep.previous.txt", "cover-desktop.exe.previous", ".cover-desktop-update-abc123", ".cover-desktop-updater-def456.exe"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, ".cover-desktop-update-dir"), 0700); err != nil {
		t.Fatal(err)
	}
	cleanupDesktopUpdateFiles(exe)
	for name := range keep {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("cleanup removed unrelated %s: %v", name, err)
		}
	}
	for _, name := range []string{"cover-desktop.exe.previous", ".cover-desktop-update-abc123", ".cover-desktop-updater-def456.exe"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("cleanup left %s (err=%v)", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".cover-desktop-update-dir")); err != nil {
		t.Fatalf("cleanup removed a directory: %v", err)
	}
}
