// Package autostart manages the current user’s Cover UI login entry.
package autostart

import (
	"errors"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Enabled reports whether Cover UI is registered for login.
func Enabled() (bool, error) { return enabled() }

// Set registers exe --login or removes the entry. Disabling ignores exe.
func Set(enable bool, exe string) error {
	if enable && (!filepath.IsAbs(exe) || !utf8.ValidString(exe) || strings.IndexFunc(exe, unicode.IsControl) >= 0) {
		return errors.New("expected absolute executable path without control characters")
	}
	return set(enable, exe)
}
