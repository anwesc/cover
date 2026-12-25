package uiagent

import (
	"errors"
	"github.com/DavidCarliez/cover/internal/atomicfile"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Detect checks PATH and VS Code's user directory; it does not run clients or read credentials.
func Detect() map[string]string {
	found := map[string]string{}
	for _, name := range []string{"codex", "claude", "copilot", "dsh"} {
		if path, err := exec.LookPath(name); err == nil && filepath.IsAbs(path) {
			found[name] = path
		}
	}
	if dir, err := vsCodeUserDir(); err == nil {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			found["vscode-copilot"] = filepath.Join(dir, "chatLanguageModels.json")
		}
	}
	return found
}

// DetectClients augments PATH executables with actual installation evidence on
// Windows (Appx package registration / uninstall registry). Configuration
// directories alone are not installation evidence.
func DetectClients() map[string]string {
	found := Detect()
	addInstalledClientEvidence(found)
	return found
}

func launch(dir string, b Binding) (string, error) {
	path := Detect()[b.Agent]
	if path == "" {
		return "", errors.New("未在 PATH 找到客户端 CLI")
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".bat", ".cmd", ".ps1":
		return "", errors.New("不直接执行脚本启动器，请安装可执行版 CLI")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(dir, "session-")
	if err != nil {
		return "", err
	}
	started := false
	defer func() {
		if !started {
			os.RemoveAll(tmp)
		}
	}()
	var args []string
	env := map[string]string{}
	switch b.Agent {
	case "codex":
		env["CODEX_HOME"] = tmp
	case "claude":
		env["CLAUDE_CONFIG_DIR"] = tmp
		env["ANTHROPIC_BASE_URL"] = b.url()
		if !b.Native {
			env["ANTHROPIC_AUTH_TOKEN"] = b.Token
		}
		args = []string{"--setting-sources", "user"}
	case "dsh":
		env["DSH_HOME"] = tmp
		env[b.envName()] = b.Token
		args = []string{"web"}
	case "copilot":
		env["COPILOT_PROVIDERS_CONFIG"] = filepath.Join(tmp, "providers.json")
		args = []string{"--model", b.providerName() + "/" + b.Model}
	}
	data, err := b.render(0, nil)
	if err != nil {
		return "", err
	}
	name := map[string]string{"codex": "config.toml", "claude": "settings.json", "copilot": "providers.json", "dsh": "cordis.patch.yml"}[b.Agent]
	if err = atomicfile.Write(filepath.Join(tmp, name), data, 0600); err != nil {
		return "", err
	}
	cmd := exec.Command(path, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	for _, item := range os.Environ() {
		key, _, _ := strings.Cut(item, "=")
		key = strings.ToUpper(key)
		if _, ok := env[key]; ok {
			continue
		}
		if key == "OPENAI_BASE_URL" || !b.Native && (strings.HasPrefix(key, "ANTHROPIC_") || strings.HasPrefix(key, "OPENAI_") || strings.HasPrefix(key, "COPILOT_PROVIDER_") || key == "CLAUDE_CODE_OAUTH_TOKEN") {
			continue
		}
		cmd.Env = append(cmd.Env, item)
	}
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	if err = cmd.Start(); err != nil {
		return "", err
	}
	started = true
	go func() { _ = cmd.Wait(); _ = os.RemoveAll(tmp) }()
	msg := "已启动独立客户端进程；请在终端查看，临时配置将在进程退出后清理"
	if b.Native {
		msg += "；独立配置可能需要重新登录"
	}
	if b.Agent == "dsh" {
		msg += "；请在新 Web 实例选择 Cover 模型"
	}
	return msg, nil
}
