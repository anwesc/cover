// Package uiagent manages explicit, reversible CLI client bindings.
package uiagent

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/DavidCarliez/cover/internal/atomicfile"
)

type Binding struct {
	Agent, ID, Model, Protocol, Token string
	Port                              int
	Native                            bool
}

var lock sync.Mutex
var validToken = regexp.MustCompile(`^cover_local_[a-zA-Z0-9_-]+$`)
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

func paths(agent string) ([]string, error) {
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
	switch agent {
	case "codex":
		return []string{filepath.Join(root("CODEX_HOME", ".codex"), "config.toml")}, nil
	case "claude":
		return []string{filepath.Join(root("CLAUDE_CONFIG_DIR", ".claude"), "settings.json")}, nil
	case "copilot":
		return []string{root("COPILOT_PROVIDERS_CONFIG", ".copilot/providers.json")}, nil
	case "dsh":
		h := root("DSH_HOME", ".dsh")
		profile := os.Getenv("DSH_PROFILE")
		if profile == "" {
			profile = "web"
		}
		if !regexp.MustCompile(`^[a-zA-Z0-9_-]+$`).MatchString(profile) {
			return nil, errors.New("DSH profile 无效")
		}
		return []string{filepath.Join(h, "profiles", profile, "cordis.patch.yml"), filepath.Join(h, ".env")}, nil
	}
	return nil, errors.New("未知客户端")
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

// Run never returns original configuration or a token. Rebinding uses the
// first backup rather than layering new credentials over an old binding.
func Run(dir, action string, b Binding) (string, error) {
	lock.Lock()
	defer lock.Unlock()
	targets, err := paths(b.Agent)
	if err != nil {
		return "", err
	}
	if action != "restore" {
		if err = b.validate(); err != nil {
			return "", err
		}
	}
	if action == "launch" {
		return launch(dir, b)
	}
	if action != "restore" && action != "preview" && action != "apply" {
		return "", errors.New("未知操作")
	}
	for _, path := range targets {
		if !filepath.IsAbs(path) {
			return "", errors.New("客户端路径必须为绝对路径")
		}
	}
	backup := filepath.Join(dir, "agent-backups", b.Agent+".json")
	state, err := load(backup)
	if err != nil {
		return "", err
	}
	original := make([]snapshot, len(targets))
	current := make([]snapshot, len(targets))
	if state.Exists {
		if json.Unmarshal(state.Original, &original) != nil || len(original) != len(targets) {
			return "", errConflict
		}
	} else if action == "restore" {
		return "", errors.New("没有可恢复的备份")
	}
	for i, p := range targets {
		s, e := load(p)
		if e != nil {
			return "", e
		}
		current[i] = s
		if !state.Exists {
			original[i] = s
			continue
		}
		o := original[i]
		if o.Path != p || !(s.Exists && sha256.Sum256(s.Original) == o.Applied || s.Exists == o.Exists && bytes.Equal(s.Original, o.Original)) {
			return "", errConflict
		}
	}
	next := append([]snapshot(nil), original...)
	msg := "已恢复原始配置"
	if action != "restore" {
		for i, o := range original {
			data, e := b.render(i, o.Original)
			if e != nil {
				return "", e
			}
			if len(data) > 16<<20 {
				return "", errors.New("生成的配置超过 16 MiB，未写入")
			}
			original[i].Applied = sha256.Sum256(data)
			next[i] = snapshot{Path: o.Path, Exists: true, Mode: 0600, Original: data}
		}
		auth := "独立本地令牌（已隐藏）"
		if b.Native {
			auth = "沿用客户端认证"
		}
		msg = fmt.Sprintf(`%s → %s (%s)；模型 %s；%s
%s`, b.Agent, b.url(), b.Protocol, b.Model, auth, strings.Join(targets, `
`))
		if b.Agent == "dsh" {
			msg += `
目标 profile 新增 Cover 提供商；重启后手动选择 Cover 模型`
		}
		if b.Agent == "copilot" {
			msg += `
重启后选择 cover/` + b.Model
		}
		if action == "preview" {
			return `预览（未写入）
` + msg, nil
		}
		data, e := json.Marshal(original)
		if e != nil {
			return "", e
		}
		if len(data) > 16<<20 {
			return "", errors.New("备份超过 16 MiB，未写入")
		}
		if err = put(snapshot{Path: backup, Exists: true, Mode: 0600, Original: data}); err != nil {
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
			if action == "apply" {
				err = errors.Join(err, put(state))
			}
			return "", err
		}
	}
	if action == "restore" {
		if err = os.Remove(backup); err != nil {
			return "", err
		}
	}
	return msg, nil
}
