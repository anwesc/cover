package uimanager

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const configDirectoryName = "cover-ui"

// DefaultDir returns the shared management-data directory. On Windows it uses
// ~/.config/cover-ui to match Unix; existing %APPDATA%/cover-ui data is moved
// once. Non-Windows keeps the platform config directory (XDG on Linux).
func DefaultDir() (string, error) {
	if runtime.GOOS != "windows" {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(base, configDirectoryName), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	target := filepath.Join(home, ".config", configDirectoryName)
	legacyBase, err := os.UserConfigDir()
	if err != nil {
		return target, nil
	}
	legacy := filepath.Join(legacyBase, configDirectoryName)
	if !sameWindowsPath(legacy, target) {
		if err := migrateWindowsConfig(legacy, target); err != nil {
			return "", fmt.Errorf("迁移旧 Windows 配置失败: %w", err)
		}
	}
	return target, nil
}

func sameWindowsPath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// migrateWindowsConfig moves only when the new directory is absent. If a
// target already exists it is never merged with or overwritten by old data.
func migrateWindowsConfig(legacy, target string) error {
	info, err := os.Lstat(legacy)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("旧配置路径不是目录")
	}
	if _, err := os.Lstat(target); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return err
	}
	// A same-volume rename is atomic and preferred.
	if err := os.Rename(legacy, target); err == nil {
		return nil
	} else if _, statErr := os.Lstat(target); statErr == nil {
		return nil // another instance won the migration race
	}
	// Some environments cannot rename an open directory. Copy into a sibling
	// temporary directory, publish it, then remove the old copy.
	temp, err := os.MkdirTemp(filepath.Dir(target), ".cover-ui-migrating-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	if err := copyConfigTree(legacy, temp); err != nil {
		return err
	}
	if err := os.Rename(temp, target); err != nil {
		if _, statErr := os.Lstat(target); statErr == nil {
			return nil
		}
		return err
	}
	// The copy is now live. A stale old copy is harmless and must not block startup.
	_ = os.RemoveAll(legacy)
	return nil
}

func copyConfigTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		out := filepath.Join(dst, rel)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.MkdirAll(out, info.Mode().Perm())
		}
		if entry.Type()&os.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, out)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("不支持的配置项类型: %s", rel)
		}
		return copyConfigFile(path, out, info)
	})
}

func copyConfigFile(src, dst string, info os.FileInfo) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chtimes(dst, info.ModTime(), info.ModTime())
}
