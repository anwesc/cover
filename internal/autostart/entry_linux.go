package autostart

import (
	"os"
	"path/filepath"
)

func entryPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "autostart", "cover-ui.desktop"), nil
}

func enabled() (bool, error) {
	path, err := entryPath()
	if err != nil {
		return false, err
	}
	return desktopEnabled(path)
}

func set(enable bool, exe string) error {
	path, err := entryPath()
	if err != nil {
		return err
	}
	return setDesktop(path, enable, exe)
}
