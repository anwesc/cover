//go:build !windows && !linux

package autostart

import "errors"

func enabled() (bool, error) { return false, errors.ErrUnsupported }
func set(bool, string) error { return errors.ErrUnsupported }
