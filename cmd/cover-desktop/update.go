package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	updater "github.com/DavidCarliez/cover/internal/update"
)

const (
	updateHelperArg = "--cover-apply-update"
	updateErrorFile = "cover-update-error.log"
)

var (
	version          = "dev"
	commit           = "none"
	date             = "unknown"
	updateRepository = "DavidCarliez/cover"
)

type updateInfo struct {
	Current   string `json:"current"`
	Commit    string `json:"commit,omitempty"`
	Date      string `json:"date,omitempty"`
	Latest    string `json:"latest,omitempty"`
	Available bool   `json:"available"`
}

func releaseBase() (string, error) {
	repo := strings.TrimSpace(updateRepository)
	parts := strings.Split(repo, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", errors.New("更新仓库配置无效")
	}
	return "https://github.com/" + repo + "/releases", nil
}

func updateHTTPClient() *http.Client {
	return &http.Client{Timeout: 90 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" {
			return errors.New("release redirect must use HTTPS")
		}
		if len(via) >= 10 {
			return errors.New("too many release redirects")
		}
		return nil
	}}
}

func (b *bridge) checkUpdate(ctx context.Context) (updateInfo, error) {
	info := updateInfo{Current: version, Commit: commit, Date: date}
	if version == "dev" {
		return info, nil
	}
	base, err := releaseBase()
	if err != nil {
		return info, err
	}
	tag, available, err := updater.Check(ctx, updateHTTPClient(), base, version)
	if err != nil {
		return info, err
	}
	info.Latest, info.Available = tag, available
	return info, nil
}

func (b *bridge) installUpdate(ctx context.Context) error {
	if version == "dev" {
		return errors.New("开发版本不提供自动更新")
	}
	base, err := releaseBase()
	if err != nil {
		return err
	}
	tag, available, err := updater.Check(ctx, updateHTTPClient(), base, version)
	if err != nil {
		return err
	}
	if !available {
		return fmt.Errorf("当前已是最新版本 (%s)", version)
	}
	candidate, err := updater.FetchDesktop(ctx, updateHTTPClient(), base, tag, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return fmt.Errorf("下载更新失败: %w", err)
	}
	return stageDesktopUpdate(candidate)
}

func stageDesktopUpdate(candidate []byte) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, resolveErr := filepath.EvalSymlinks(exe); resolveErr == nil {
		exe = resolved
	}
	dir := filepath.Dir(exe)
	stagedFile, err := os.CreateTemp(dir, ".cover-desktop-update-*")
	if err != nil {
		return fmt.Errorf("无法在安装目录创建临时文件: %w", err)
	}
	staged := stagedFile.Name()
	keepStaged := false
	defer func() {
		if !keepStaged {
			_ = os.Remove(staged)
		}
	}()
	if _, err = stagedFile.Write(candidate); err != nil {
		stagedFile.Close()
		return err
	}
	if err = stagedFile.Chmod(0755); err != nil {
		stagedFile.Close()
		return err
	}
	if err = stagedFile.Sync(); err != nil {
		stagedFile.Close()
		return err
	}
	if err = stagedFile.Close(); err != nil {
		return err
	}

	helperFile, err := os.CreateTemp(dir, ".cover-desktop-updater-*.exe")
	if err != nil {
		return fmt.Errorf("无法创建更新辅助程序: %w", err)
	}
	helper := helperFile.Name()
	keepHelper := false
	defer func() {
		if !keepHelper {
			_ = os.Remove(helper)
		}
	}()
	source, err := os.Open(exe)
	if err != nil {
		helperFile.Close()
		return err
	}
	_, copyErr := io.Copy(helperFile, source)
	source.Close()
	if copyErr != nil {
		helperFile.Close()
		return copyErr
	}
	if err = helperFile.Chmod(0755); err != nil {
		helperFile.Close()
		return err
	}
	if err = helperFile.Sync(); err != nil {
		helperFile.Close()
		return err
	}
	if err = helperFile.Close(); err != nil {
		return err
	}

	args, err := json.Marshal(os.Args[1:])
	if err != nil {
		return err
	}
	cmd := exec.Command(helper, updateHelperArg, staged, exe, strconv.Itoa(os.Getpid()))
	cmd.Env = append(os.Environ(), "COVER_UPDATE_ARGS="+string(args))
	if err = cmd.Start(); err != nil {
		return fmt.Errorf("无法启动更新辅助程序: %w", err)
	}
	keepStaged, keepHelper = true, true
	return nil
}

func runUpdateHelper() bool {
	if len(os.Args) < 2 || os.Args[1] != updateHelperArg {
		return false
	}
	if err := applyDesktopUpdate(os.Args[2:]); err != nil {
		_ = os.WriteFile(filepath.Join(os.TempDir(), updateErrorFile), []byte(err.Error()+"\n"), 0600)
		os.Exit(1)
	}
	_ = os.Remove(os.Args[0])
	return true
}

func applyDesktopUpdate(args []string) error {
	if len(args) != 3 {
		return errors.New("更新辅助程序参数无效")
	}
	pid, err := strconv.Atoi(args[2])
	if err != nil || pid <= 0 {
		return errors.New("更新辅助程序进程号无效")
	}
	return applyDesktopUpdateFiles(args[0], args[1], pid)
}

func applyDesktopUpdateFiles(staged, target string, parentPID int) error {
	deadline := time.Now().Add(60 * time.Second)
	for processAlive(parentPID) {
		if time.Now().After(deadline) {
			return errors.New("等待 Cover 退出超时")
		}
		time.Sleep(100 * time.Millisecond)
	}
	var args []string
	if raw := os.Getenv("COVER_UPDATE_ARGS"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &args); err != nil {
			return fmt.Errorf("无法解析重启参数: %w", err)
		}
	}
	backup := target + ".previous"
	_ = os.Remove(backup)
	if err := os.Rename(target, backup); err != nil {
		return fmt.Errorf("无法备份旧版本: %w", err)
	}
	if err := os.Rename(staged, target); err != nil {
		_ = os.Rename(backup, target)
		return fmt.Errorf("无法安装新版本: %w", err)
	}
	if err := exec.Command(target, args...).Start(); err != nil {
		_ = os.Remove(target)
		if restoreErr := os.Rename(backup, target); restoreErr == nil {
			_ = exec.Command(target, args...).Start()
		}
		return fmt.Errorf("无法启动新版本: %w", err)
	}
	return nil
}
