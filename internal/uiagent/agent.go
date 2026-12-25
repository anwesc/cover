// Package uiagent manages explicit, reversible CLI client bindings.
package uiagent

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/DavidCarliez/cover/internal/atomicfile"
)

type Binding struct {
	Agent, ID, Name, Model, Protocol, Token string
	Port                                    int
	Native                                  bool
	Images                                  bool
}

var lock sync.Mutex
var validToken = regexp.MustCompile(`^cover_local_[a-zA-Z0-9_-]+$`)
var validDSHProfile = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
var validModel = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_./:@+-]{0,255}$`)
var apis = map[string]string{"messages": "anthropic-messages", "responses": "openai-responses", "chat": "openai-completions"}

func (b Binding) url() string {
	url := fmt.Sprintf("http://127.0.0.1:%d", b.Port)
	if b.Protocol != "messages" {
		url += "/v1"
	}
	return url
}
func (b Binding) validate() error {
	if b.Port < 1 || b.Port > 65535 || apis[b.Protocol] == "" || b.Agent == "codex" && b.Protocol != "responses" || b.Agent == "claude" && b.Protocol != "messages" || b.Native && b.Agent != "codex" && b.Agent != "claude" {
		return errors.New("客户端、协议、端口或透传模式不匹配")
	}
	if !b.Native && !validToken.MatchString(b.Token) {
		return errors.New("缺少有效的本地令牌")
	}
	if (!b.Native || b.Model != "") && !validModel.MatchString(b.Model) {
		return errors.New("模型 ID 无效")
	}
	return nil
}

func paths(agent string) ([]string, error) { return pathsFor(agent, "") }

// pathsFor resolves a client configuration path. dshProfile overrides DSH_PROFILE
// for DSH; an empty value keeps the environment/default behaviour.
func pathsFor(agent, dshProfile string) ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	root := func(key, sub string) string {
		if p := os.Getenv(key); p != "" {
			return p
		}
		return filepath.Join(home, sub)
	}
	if profile, ok := dshAgentProfile(agent); ok {
		return []string{filepath.Join(root("DSH_HOME", ".dsh"), "profiles", profile, "cordis.patch.yml")}, nil
	}
	switch agent {
	case "codex":
		return []string{filepath.Join(root("CODEX_HOME", ".codex"), "config.toml")}, nil
	case "claude":
		return []string{filepath.Join(root("CLAUDE_CONFIG_DIR", ".claude"), "settings.json")}, nil
	case "copilot":
		return []string{root("COPILOT_PROVIDERS_CONFIG", ".copilot/providers.json")}, nil
	case "vscode-copilot":
		dir, err := vsCodeUserDir()
		if err != nil {
			return nil, err
		}
		return []string{filepath.Join(dir, "chatLanguageModels.json")}, nil
	case "dsh-env":
		return []string{filepath.Join(root("DSH_HOME", ".dsh"), ".env")}, nil
	case "dsh":
		h := root("DSH_HOME", ".dsh")
		profile := dshProfile
		if profile == "" {
			profile = os.Getenv("DSH_PROFILE")
		}
		if profile == "" {
			profile = "web"
		}
		if !validDSHProfile.MatchString(profile) {
			return nil, errors.New("DSH profile 无效")
		}
		return []string{filepath.Join(h, "profiles", profile, "cordis.patch.yml"), filepath.Join(h, ".env")}, nil
	}
	return nil, errors.New("未知客户端")
}

// dshProfileAgent is the per-profile DSH binding id. Desktop and web keep
// independent snapshots for cordis.patch.yml; the shared .env is handled by
// the internal dsh-env state instead.
func dshProfileAgent(profile string) string { return "dsh-" + profile }

func dshAgentProfile(agent string) (string, bool) {
	if agent == "dsh-env" {
		return "", false
	}
	profile, ok := strings.CutPrefix(agent, "dsh-")
	if !ok || !validDSHProfile.MatchString(profile) {
		return "", false
	}
	return profile, true
}

func agentFamily(agent string) string {
	if _, ok := dshAgentProfile(agent); ok {
		return "dsh"
	}
	return agent
}

// DSHDefaultProfile is the profile chosen when no explicit selection exists.
func DSHDefaultProfile() string {
	if profile := os.Getenv("DSH_PROFILE"); profile != "" {
		return profile
	}
	return "web"
}

// DSHProfiles lists the available profile directories under DSH_HOME.
func DSHProfiles() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	h := os.Getenv("DSH_HOME")
	if h == "" {
		h = filepath.Join(home, ".dsh")
	}
	entries, err := os.ReadDir(filepath.Join(h, "profiles"))
	if err != nil {
		return nil
	}
	var out []string
	for _, entry := range entries {
		if entry.IsDir() && validDSHProfile.MatchString(entry.Name()) {
			out = append(out, entry.Name())
		}
	}
	sort.Strings(out)
	return out
}

// DSHBoundProfile returns the profile backing the active DSH binding, or "".
func DSHBoundProfile(dir string) string {
	st, exists, err := readAgentState(statePath(dir, "dsh"))
	if err != nil || !exists {
		return ""
	}
	for _, snap := range st.Snapshots {
		if filepath.Base(snap.Path) != "cordis.patch.yml" {
			continue
		}
		profile := filepath.Base(filepath.Dir(snap.Path))
		if validDSHProfile.MatchString(profile) {
			return profile
		}
	}
	return ""
}

type snapshot struct {
	Path     string
	Original []byte
	Exists   bool
	Mode     os.FileMode
	Applied  [32]byte
}

var errConflict = errors.New("配置与备份不匹配或已被外部修改，未覆盖；请先核对备份")

func load(path string) (snapshot, error) {
	s := snapshot{Path: path, Mode: 0600}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if !info.Mode().IsRegular() || info.Size() > 16<<20 {
		return s, errors.New("仅支持普通配置文件（最大 16 MiB）")
	}
	s.Exists = true
	s.Mode = info.Mode().Perm()
	s.Original, err = os.ReadFile(path)
	return s, err
}
func put(s snapshot) error {
	if !s.Exists {
		err := os.Remove(s.Path)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0700); err != nil {
		return err
	}
	if err := atomicfile.Write(s.Path, s.Original, 0600); err != nil {
		return err
	}
	return os.Chmod(s.Path, s.Mode.Perm())
}

// Run is the single-binding compatibility entrypoint. Rebinding always
// rebuilds from the first baseline rather than layering generated config.
func Run(dir, action string, b Binding) (string, error) {
	if action == "launch" {
		lock.Lock()
		defer lock.Unlock()
		if err := b.validate(); err != nil {
			return "", err
		}
		return launch(dir, b)
	}
	if action == "restore" {
		return RunBindings(dir, action, b.Agent, nil)
	}
	return RunBindings(dir, action, b.Agent, []Binding{b})
}

// RunBindings applies one complete set of bindings for one client. It renders
// from the first baseline on every change, so switching a Codex/Claude slot
// cannot leave the previous binding behind. Copilot and DSH may hold several.
func RunBindings(dir, action, agentName string, bindings []Binding) (string, error) {
	return runBindings(dir, action, agentName, "", bindings, false)
}

// RunBindingsForce is the explicit conflict-recovery path. It preserves the
// current files under agent-backups/conflicts before rendering from the original
// baseline again, so external edits are saved but do not block recovery.
func RunBindingsForce(dir, action, agentName string, bindings []Binding) (string, error) {
	return runBindings(dir, action, agentName, "", bindings, true)
}

// RunBindingsForProfile is RunBindings with an explicit DSH profile. It lets the
// UI bind to desktop/web without changing the process environment.
func RunBindingsForProfile(dir, action, agentName, dshProfile string, bindings []Binding) (string, error) {
	return runBindings(dir, action, agentName, dshProfile, bindings, false)
}

// RunBindingsForceForProfile is the conflict-recovery variant for DSH profiles.
func RunBindingsForceForProfile(dir, action, agentName, dshProfile string, bindings []Binding) (string, error) {
	return runBindings(dir, action, agentName, dshProfile, bindings, true)
}

func runBindings(dir, action, agentName, dshProfile string, bindings []Binding, force bool) (string, error) {
	lock.Lock()
	defer lock.Unlock()
	if action != "restore" && action != "preview" && action != "apply" {
		return "", errors.New("未知操作")
	}
	targets, err := pathsFor(agentName, dshProfile)
	if err != nil {
		return "", err
	}
	for _, path := range targets {
		if !filepath.IsAbs(path) {
			return "", errors.New("客户端路径必须为绝对路径")
		}
	}
	if action == "preview" && len(bindings) == 0 {
		return "", errors.New("缺少绑定")
	}
	if action != "restore" {
		seen := map[string]bool{}
		for _, b := range bindings {
			if b.Agent != agentName {
				return "", errors.New("绑定与客户端不匹配")
			}
			if err = b.validate(); err != nil {
				return "", err
			}
			key := b.ID
			if key == "" {
				key = "default"
			}
			if len(bindings) > 1 && seen[key] {
				return "", errors.New("客户端绑定重复")
			}
			seen[key] = true
		}
		if SingleSlot(agentName) && len(bindings) > 1 {
			return "", errors.New("该客户端一次只能接入一个代理")
		}
	}
	if _, ok := dshAgentProfile(agentName); ok {
		return runDSHProfileBindings(dir, action, agentName, bindings, force)
	}
	if agentName == "dsh-env" {
		return runDSHEnvBindings(dir, action, bindings)
	}
	if agentName == "copilot" || agentName == "vscode-copilot" {
		return runJSONSurgicalBindings(dir, action, agentName, bindings)
	}

	backup := statePath(dir, agentName)
	st, exists, err := readAgentState(backup)
	if err != nil {
		return "", err
	}
	if !exists && action == "restore" {
		return "", errors.New("没有可恢复的备份")
	}
	if exists && len(st.Snapshots) != len(targets) {
		return "", errConflict
	}
	original := st.Snapshots
	current := make([]snapshot, len(targets))
	conflict := false
	if !exists {
		original = make([]snapshot, len(targets))
	}
	for i, p := range targets {
		s, e := load(p)
		if e != nil {
			return "", e
		}
		current[i] = s
		if !exists {
			original[i] = s
			continue
		}
		o := original[i]
		if o.Path != p {
			return "", errConflict
		}
		if !(s.Exists && sha256.Sum256(s.Original) == o.Applied || s.Exists == o.Exists && bytes.Equal(s.Original, o.Original)) {
			if action == "preview" {
				continue
			}
			if !force {
				return "", errConflict
			}
			conflict = true
			continue
		}
	}
	archive := ""
	if conflict {
		archive, err = saveConflictCopies(dir, agentName, current)
		if err != nil {
			return "", err
		}
	}
	restoreAll := action == "restore" || action == "apply" && len(bindings) == 0
	next := append([]snapshot(nil), original...)
	msg := "已恢复原始配置"
	if !restoreAll {
		for i, o := range original {
			data := o.Original
			for _, b := range bindings {
				data, err = b.render(i, data)
				if err != nil {
					return "", err
				}
			}
			if len(data) > 16<<20 {
				return "", errors.New("生成的配置超过 16 MiB，未写入")
			}
			original[i].Applied = sha256.Sum256(data)
			next[i] = snapshot{Path: o.Path, Exists: true, Mode: 0600, Original: data}
		}
		if len(bindings) == 1 {
			b := bindings[0]
			auth := "独立本地令牌（已隐藏）"
			if b.Native {
				auth = "沿用客户端认证"
			}
			msg = fmt.Sprintf(`%s → %s (%s)；模型 %s；%s
%s`, b.Agent, b.url(), b.Protocol, b.Model, auth, strings.Join(targets, `
`))
			if agentFamily(b.Agent) == "dsh" {
				msg += `
DeepSeek Harness 的 profile 新增 Cover 提供商；重启 DeepSeek Harness 客户端后在模型选择器选择 Cover 模型`
			}
			if b.Agent == "copilot" {
				msg += `
重启 Copilot CLI 后在 /model 的 "Local and self-hosted" 分组选择 ` + b.providerName() + `/` + b.Model + `
或直接运行：copilot --model ` + b.providerName() + `/` + b.Model
			}
			if b.Agent == "vscode-copilot" {
				msg += `
重新加载 VS Code 窗口后，在 Copilot Chat 的模型选择器中选择 ` + b.providerName() + `
`
			}
		} else {
			parts := make([]string, 0, len(bindings))
			for _, b := range bindings {
				parts = append(parts, b.url()+" ("+b.Protocol+")")
			}
			msg = fmt.Sprintf(`%s → 已接入 %d 个 Cover 代理：%s
%s`, agentName, len(bindings), strings.Join(parts, "、"), strings.Join(targets, `
`))
			if agentName == "copilot" {
				msg += `
重启 Copilot CLI 后在 /model 的 "Local and self-hosted" 分组选择对应 Cover 模型`
			}
			if agentName == "vscode-copilot" {
				msg += `
重新加载 VS Code 窗口后，在 Copilot Chat 的模型选择器中选择对应 Cover 模型`
			}
			if agentFamily(agentName) == "dsh" {
				msg += `
重启 DeepSeek Harness 客户端后在模型选择器选择对应 Cover 模型`
			}
		}
		if action == "preview" {
			return `预览（未写入）
` + msg, nil
		}
		ids := make([]string, 0, len(bindings))
		for _, b := range bindings {
			ids = append(ids, b.ID)
		}
		if err = writeAgentState(backup, agentState{Snapshots: original, Bindings: ids}); err != nil {
			return "", err
		}
		msg = "已应用；原始备份：" + backup + `
` + msg
	}
	for i, s := range next {
		if err = put(s); err != nil {
			for j := i; j >= 0; j-- {
				err = errors.Join(err, put(current[j]))
			}
			if exists {
				err = errors.Join(err, writeAgentState(backup, st))
			} else {
				_ = os.Remove(backup)
			}
			return "", err
		}
	}
	if restoreAll {
		if err = os.Remove(backup); err != nil && !os.IsNotExist(err) {
			return "", err
		}
	}
	if archive != "" {
		msg += "\n冲突前的配置已另存：" + archive
	}
	return msg, nil
}

func saveConflictCopies(dir, agentName string, current []snapshot) (string, error) {
	base := filepath.Join(dir, "agent-backups", "conflicts")
	if err := os.MkdirAll(base, 0700); err != nil {
		return "", fmt.Errorf("无法创建冲突备份目录: %w", err)
	}
	prefix := agentName + "-" + time.Now().Format("20060102-150405.000")
	saved := false
	for i, s := range current {
		if !s.Exists {
			continue
		}
		name := fmt.Sprintf("%s-%d-%s", prefix, i, filepath.Base(s.Path))
		if err := atomicfile.Write(filepath.Join(base, name), s.Original, 0600); err != nil {
			return "", fmt.Errorf("无法另存冲突配置: %w", err)
		}
		saved = true
	}
	if !saved {
		return "", nil
	}
	return base, nil
}
