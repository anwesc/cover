package autostart

import (
	"os"
	"strings"

	"github.com/DavidCarliez/cover/internal/atomicfile"
)

func desktopEnabled(path string) (bool, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var entry, login bool
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			entry = line == "[Desktop Entry]"
			continue
		}
		if !entry {
			continue
		}
		key, value, _ := strings.Cut(line, "=")
		switch strings.TrimSpace(key) {
		case "Hidden":
			if strings.TrimSpace(value) == "true" {
				return false, nil
			}
		case "X-GNOME-Autostart-enabled":
			if strings.TrimSpace(value) == "false" {
				return false, nil
			}
		case "Exec":
			login = strings.HasSuffix(value, " --login")
		}
	}
	return login, nil
}

func setDesktop(path string, enable bool, exe string) error {
	if !enable {
		err := os.Remove(path)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	// Exec quoting is decoded after Desktop Entry string escapes. Escape
	// literal percent signs too, so they cannot become field codes.
	arg := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`, `%`, `%%`).Replace(exe)
	arg = strings.ReplaceAll(arg, `\`, `\\`)
	data := "[Desktop Entry]\nType=Application\nName=Cover UI\nExec=\"" + arg + "\" --login\nTerminal=false\n"
	return atomicfile.Write(path, []byte(data), 0o600)
}
