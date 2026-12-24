package autostart

import (
	"errors"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const runPath = `Software\Microsoft\Windows\CurrentVersion\Run`
const runName = "Cover UI"

type runKey interface {
	GetStringValue(string) (string, uint32, error)
	SetStringValue(string, string) error
	DeleteValue(string) error
}

func enabled() (bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, runPath, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer k.Close()
	return runEnabled(k)
}

func runEnabled(k runKey) (bool, error) {
	cmd, _, err := k.GetStringValue(runName)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	return err == nil && strings.HasSuffix(cmd, " --login"), err
}

func set(enable bool, exe string) error {
	var k registry.Key
	var err error
	if enable {
		k, _, err = registry.CreateKey(registry.CURRENT_USER, runPath, registry.SET_VALUE)
	} else {
		k, err = registry.OpenKey(registry.CURRENT_USER, runPath, registry.SET_VALUE)
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
	}
	if err != nil {
		return err
	}
	defer k.Close()
	return setRun(k, enable, exe)
}

func setRun(k runKey, enable bool, exe string) error {
	if enable {
		if strings.Contains(exe, `"`) {
			return errors.New("invalid Windows executable path")
		}
		return k.SetStringValue(runName, `"`+exe+`" --login`)
	}
	err := k.DeleteValue(runName)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}
