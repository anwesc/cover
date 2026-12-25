package uiagent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectClientsDoesNotTreatClaudeConfigAsInstall(t *testing.T) {
	if Detect()["claude"] != "" {
		t.Skip("Claude CLI is actually installed on this machine")
	}
	dir := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := DetectClients()["claude"]; got != "" {
		t.Fatalf("Claude config alone was treated as installed: %q", got)
	}
}
