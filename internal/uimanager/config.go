// Package uimanager owns the local UI state and its loopback proxy listeners.
package uimanager

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/DavidCarliez/cover/internal/atomicfile"
	provider "github.com/DavidCarliez/cover/internal/uiprovider"
	proxy "github.com/DavidCarliez/cover/internal/uiproxy"
)

type Proxy struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	Provider string       `json:"provider"`
	Model    string       `json:"model"`
	Port     int          `json:"port"`
	Rules    []proxy.Rule `json:"rules"`
	Auto     bool         `json:"auto"`
	Strict   bool         `json:"strict"`
}

type config struct {
	Providers []provider.Provider `json:"providers"`
	Proxies   []Proxy             `json:"proxies"`
	Rules     []proxy.Rule        `json:"rules"`
	// Random credential references, never upstream API keys.
	Refs   map[string]string `json:"refs"`
	Tokens map[string]string `json:"tokens"`
	// DefaultsSeeded records the one-time introduction of built-in account providers.
	// Deleting them later must not make them reappear on every launch.
	DefaultsSeeded bool `json:"defaultsSeeded,omitempty"`
	// DefaultProxiesSeeded records the one-time backfill of proxies for the built-in
	// account providers. It is separate so existing installs receive them once too.
	DefaultProxiesSeeded bool `json:"defaultProxiesSeeded,omitempty"`
}

type Manager struct {
	mu       sync.Mutex
	dir      string
	cfg      config
	keys     map[string]string
	running  map[string]*instance
	failures map[string]string
}

var validID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

func secret() string { var b [32]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }

func (c config) provider(id string) (provider.Provider, bool) {
	for _, p := range c.Providers {
		if p.ID == id {
			return p, true
		}
	}
	return provider.Provider{}, false
}
func (c config) proxy(id string) (Proxy, bool) {
	for _, p := range c.Proxies {
		if p.ID == id {
			return p, true
		}
	}
	return Proxy{}, false
}

// addAutoProxy appends a default, stopped proxy for a provider once. Custom
// providers need a known model; account-login providers can pass the model through.
func (c *config) addAutoProxy(p provider.Provider) (Proxy, bool) {
	if !p.Native && len(p.Models) == 0 {
		return Proxy{}, false
	}
	for _, q := range c.Proxies {
		if q.Provider == p.ID {
			return Proxy{}, false
		}
	}
	used := map[int]bool{}
	for _, q := range c.Proxies {
		used[q.Port] = true
	}
	port := 0
	for candidate := 8787; candidate <= 65535; candidate++ {
		if !used[candidate] {
			port = candidate
			break
		}
	}
	if port == 0 {
		return Proxy{}, false
	}
	id := ""
	for {
		id = "auto-" + secret()[:12]
		if _, exists := c.proxy(id); !exists {
			break
		}
	}
	q := Proxy{ID: id, Name: p.Name + " 代理", Provider: p.ID, Port: port, Rules: []proxy.Rule{}, Strict: true}
	if !p.Native {
		q.Model = p.Models[0]
	}
	c.Proxies = append(c.Proxies, q)
	c.Tokens[id] = "cover_local_" + secret()
	return q, true
}

func validateRules(r []proxy.Rule) error {
	if len(r) > 5000 {
		return errors.New("每条链路最多 5000 条规则")
	}
	for _, v := range r {
		if strings.TrimSpace(v.Value) == "" || len(v.Value) > 4096 {
			return errors.New("敏感词为空或过长")
		}
	}
	_, err := proxy.Test(r, "")
	return err
}

func (c config) validate() error {
	if err := validateRules(c.Rules); err != nil {
		return err
	}
	ids := map[string]bool{}
	for _, p := range c.Providers {
		if !validID.MatchString(p.ID) || ids[p.ID] {
			return errors.New("供应商 ID 无效或重复")
		}
		ids[p.ID] = true
		if err := provider.Validate(p); err != nil {
			return err
		}
		if ref := c.Refs[p.ID]; ref != "" {
			if _, err := hex.DecodeString(ref); err != nil || len(ref) != 64 {
				return errors.New("无效凭据引用")
			}
		}
	}
	ports := map[int]bool{}
	ids = map[string]bool{}
	for _, p := range c.Proxies {
		if !validID.MatchString(p.ID) || ids[p.ID] || strings.TrimSpace(p.Name) == "" || c.Tokens[p.ID] == "" {
			return errors.New("代理名称、ID 或令牌无效")
		}
		ids[p.ID] = true
		if ports[p.Port] || p.Port < 1024 || p.Port > 65535 {
			return errors.New("代理端口重复或不在 1024–65535 范围")
		}
		ports[p.Port] = true
		v, ok := c.provider(p.Provider)
		if !ok {
			return errors.New("代理引用了不存在的供应商")
		}
		if !v.Native && strings.TrimSpace(p.Model) == "" {
			return errors.New("自定义代理需要模型 ID")
		}
		if err := validateRules(slices.Concat(c.Rules, p.Rules)); err != nil {
			return err
		}
	}
	return nil
}

// accountProviders are public endpoints only; the user signs in inside the
// client and Cover forwards that account credential without storing it.
func accountProviders() []provider.Provider {
	return []provider.Provider{
		{ID: "codex-account", Name: "Codex · 账号登录", URL: "https://chatgpt.com/backend-api/codex", Protocol: "responses", Native: true, Models: []string{}},
		{ID: "claude-account", Name: "Claude Code · 账号登录", URL: "https://api.anthropic.com", Protocol: "messages", Native: true, Models: []string{}},
	}
}

func Open(dir string) (*Manager, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	m := &Manager{dir: dir, keys: map[string]string{}, running: map[string]*instance{}, failures: map[string]string{}}
	c := config{Providers: []provider.Provider{}, Proxies: []Proxy{}, Rules: []proxy.Rule{}, Refs: map[string]string{}, Tokens: map[string]string{}}
	data, err := os.ReadFile(filepath.Join(dir, "manager.json"))
	if err == nil {
		if json.Unmarshal(data, &c) != nil || c.Refs == nil || c.Tokens == nil {
			return nil, errors.New("管理配置损坏，拒绝覆盖")
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if err := c.validate(); err != nil {
		return nil, err
	}
	changed := false
	if !c.DefaultsSeeded {
		c.DefaultsSeeded = true
		for _, preset := range accountProviders() {
			if _, exists := c.provider(preset.ID); !exists {
				c.Providers = append(c.Providers, preset)
			}
		}
		changed = true
	}
	if !c.DefaultProxiesSeeded {
		for _, preset := range accountProviders() {
			if p, exists := c.provider(preset.ID); exists {
				c.addAutoProxy(p)
			}
		}
		c.DefaultProxiesSeeded = true
		changed = true
	}
	if changed {
		if err := m.save(c); err != nil {
			return nil, err
		}
	}
	m.cfg = c
	for _, p := range c.Providers {
		if ref := c.Refs[p.ID]; ref != "" {
			if k, e := provider.Load(ref); e == nil {
				m.keys[p.ID] = k
			}
		}
	}
	for _, p := range c.Proxies {
		if p.Auto {
			if err := m.start(p); err != nil {
				m.failures[p.ID] = err.Error()
			}
		}
	}
	return m, nil
}

func (m *Manager) save(c config) error {
	if err := c.validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err = atomicfile.Write(filepath.Join(m.dir, "manager.json"), data, 0600); err != nil {
		return fmt.Errorf("保存管理配置: %w", err)
	}
	m.cfg = c
	return nil
}

// Credentials can only be reused within the exact same provider and endpoint.
func (m *Manager) key(p provider.Provider, key string) (string, error) {
	if p.Native {
		return "", nil
	}
	if key != "" {
		return key, nil
	}
	old, ok := m.cfg.provider(p.ID)
	if !ok {
		return "", nil
	}
	if old.URL != p.URL || old.Protocol != p.Protocol || old.Native != p.Native {
		if old.HasKey {
			return "", errors.New("端点或协议改变，请重新输入 API Key")
		}
		return "", nil
	}
	if old.HasKey && m.keys[p.ID] == "" {
		return "", errors.New("会话密钥缺失或系统凭据不可用，请重新输入 API Key")
	}
	return m.keys[p.ID], nil
}
