package autostart

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

type fakeRun map[string]string

func (k fakeRun) GetStringValue(name string) (string, uint32, error) {
	v, ok := k[name]
	if !ok {
		return "", 0, registry.ErrNotExist
	}
	return v, registry.SZ, nil
}
func (k fakeRun) SetStringValue(name, value string) error { k[name] = value; return nil }
func (k fakeRun) DeleteValue(name string) error {
	if _, ok := k[name]; !ok {
		return registry.ErrNotExist
	}
	delete(k, name)
	return nil
}

func TestRun(t *testing.T) {
	k := fakeRun{"other": "keep"}
	if err := setRun(k, true, `C:\A & B\cover-ui.exe`); err != nil {
		t.Fatal(err)
	}
	if k[runName] != `"C:\A & B\cover-ui.exe" --login` {
		t.Fatal(k)
	}
	if on, err := runEnabled(k); err != nil || !on {
		t.Fatal(on, err)
	}
	for range 2 {
		if err := setRun(k, false, ""); err != nil {
			t.Fatal(err)
		}
	}
	if on, err := runEnabled(k); err != nil || on || k["other"] != "keep" {
		t.Fatal(k, on, err)
	}
}
