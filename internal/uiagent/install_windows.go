//go:build windows

package uiagent

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const appxPackagesKey = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\Repository\Packages`

func addInstalledClientEvidence(found map[string]string) {
	if found["codex"] == "" {
		if name := codexAppxPackage(); name != "" {
			found["codex"] = "Appx: " + name
		}
	}
	if found["dsh"] == "" {
		if exe := deepSeekHarnessExecutable(); exe != "" {
			found["dsh"] = exe
		}
	}
}

func codexAppxPackage() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, appxPackagesKey, registry.READ)
	if err != nil {
		return ""
	}
	defer k.Close()
	names, err := k.ReadSubKeyNames(-1)
	if err != nil {
		return ""
	}
	for _, name := range names {
		if strings.HasPrefix(name, "OpenAI.Codex_") {
			return name
		}
	}
	return ""
}

// deepSeekHarnessExecutable only accepts an installed exe, not a stale config
// directory. The installer records its location in the uninstall registry.
func deepSeekHarnessExecutable() string {
	roots := []struct {
		hive registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.LOCAL_MACHINE, `Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall`},
	}
	for _, root := range roots {
		k, err := registry.OpenKey(root.hive, root.path, registry.READ)
		if err != nil {
			continue
		}
		names, err := k.ReadSubKeyNames(-1)
		_ = k.Close()
		if err != nil {
			continue
		}
		for _, name := range names {
			sub, err := registry.OpenKey(root.hive, root.path+`\`+name, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			display, _, _ := sub.GetStringValue("DisplayName")
			if !strings.Contains(strings.ToLower(display), "deepseek harness") {
				_ = sub.Close()
				continue
			}
			loc, _, _ := sub.GetStringValue("InstallLocation")
			icon, _, _ := sub.GetStringValue("DisplayIcon")
			_ = sub.Close()
			if exe := dshExecutable(loc, icon); exe != "" {
				return exe
			}
		}
	}
	return ""
}

func dshExecutable(installLocation, displayIcon string) string {
	candidates := []string{}
	if loc := strings.TrimSpace(installLocation); loc != "" {
		candidates = append(candidates, filepath.Join(loc, "DeepSeek Harness.exe"))
	}
	if icon := strings.TrimSpace(displayIcon); icon != "" {
		if i := strings.LastIndex(icon, ","); i >= 0 {
			icon = icon[:i]
		}
		icon = strings.Trim(strings.TrimSpace(icon), `"`)
		if icon != "" {
			candidates = append(candidates, icon)
		}
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}
