package uimanager

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	agent "github.com/DavidCarliez/cover/internal/uiagent"
	provider "github.com/DavidCarliez/cover/internal/uiprovider"
	proxy "github.com/DavidCarliez/cover/internal/uiproxy"
)

type request struct {
	Action, ID, Key, Text, Agent string
	Provider                     provider.Provider
	Proxy                        Proxy
	Rules                        []proxy.Rule
}
type result map[string]any

func (m *Manager) state() result {
	states := map[string]status{}
	for _, p := range m.cfg.Proxies {
		s := status{Error: m.failures[p.ID]}
		if i := m.running[p.ID]; i != nil {
			s = status{Running: !i.down.Load(), Requests: i.requests.Load(), Hits: i.hits.Load(), Errors: i.failed.Load()}
			if !s.Running {
				s.Error = "代理监听异常退出"
			}
		}
		states[p.ID] = s
	}
	providers := slices.Clone(m.cfg.Providers)
	for j, p := range providers {
		providers[j].HasKey = m.keys[p.ID] != ""
	}
	return result{"providers": providers, "proxies": m.cfg.Proxies, "rules": m.cfg.Rules, "status": states, "agents": agent.Detect()}
}

func (m *Manager) changeProvider(q request) error {
	p := q.Provider
	remove := q.Action == "deleteProvider"
	if remove {
		p.ID = q.ID
	}
	c := m.cfg
	for _, x := range c.Proxies {
		if x.Provider == p.ID && (remove || m.running[x.ID] != nil) {
			return errors.New("请先停止关联代理；删除供应商前须解除所有关联")
		}
	}
	idx := slices.IndexFunc(c.Providers, func(v provider.Provider) bool { return v.ID == p.ID })
	c.Providers = slices.Clone(c.Providers)
	c.Refs = maps.Clone(c.Refs)
	c.Proxies = slices.Clone(c.Proxies)
	c.Tokens = maps.Clone(c.Tokens)
	oldRef := c.Refs[p.ID]
	delete(c.Refs, p.ID)
	var key string
	if remove {
		if idx < 0 {
			return errors.New("找不到供应商")
		}
		c.Providers = slices.Delete(c.Providers, idx, idx+1)
	} else {
		if err := provider.Validate(p); err != nil {
			return err
		}
		var err error
		key, err = m.key(p, q.Key)
		if err != nil {
			return err
		}
		p.HasKey = key != ""
		p.Persist = p.Persist && p.HasKey
		if idx < 0 {
			c.Providers = append(c.Providers, p)
			c.addAutoProxy(p)
		} else {
			c.Providers[idx] = p
		}
		if err := c.validate(); err != nil {
			return err
		}
		if p.Persist {
			if oldRef != "" && q.Key == "" {
				c.Refs[p.ID] = oldRef
			} else {
				ref := secret()
				if err := provider.Store(ref, key); err != nil {
					return err
				}
				c.Refs[p.ID] = ref
			}
		}
	}
	if err := m.save(c); err != nil {
		if ref := c.Refs[p.ID]; ref != "" && ref != oldRef {
			_ = provider.Delete(ref)
		}
		return err
	}
	if key == "" {
		delete(m.keys, p.ID)
	} else {
		m.keys[p.ID] = key
	}
	if oldRef != "" && oldRef != c.Refs[p.ID] {
		if err := provider.Delete(oldRef); err != nil {
			return errors.New("配置已保存，但旧系统凭据未能删除")
		}
	}
	return nil
}

func (m *Manager) changeProxy(q request) error {
	p := q.Proxy
	remove := q.Action == "deleteProxy"
	if remove {
		p.ID = q.ID
	}
	if m.running[p.ID] != nil {
		return errors.New("请先停止代理")
	}
	c := m.cfg
	c.Proxies = slices.Clone(c.Proxies)
	c.Tokens = maps.Clone(c.Tokens)
	idx := slices.IndexFunc(c.Proxies, func(v Proxy) bool { return v.ID == p.ID })
	if remove {
		if idx < 0 {
			return errors.New("找不到代理")
		}
		c.Proxies = slices.Delete(c.Proxies, idx, idx+1)
		delete(c.Tokens, p.ID)
	} else if idx < 0 {
		c.Proxies = append(c.Proxies, p)
		c.Tokens[p.ID] = "cover_local_" + secret()
	} else {
		if c.Proxies[idx].Provider != p.Provider {
			c.Tokens[p.ID] = "cover_local_" + secret()
		}
		c.Proxies[idx] = p
	}
	if err := m.save(c); err != nil {
		return err
	}
	delete(m.failures, p.ID)
	return nil
}

func (m *Manager) execute(ctx context.Context, q request) (result, error) {
	if q.Action == "models" {
		m.mu.Lock()
		k, e := m.key(q.Provider, q.Key)
		m.mu.Unlock()
		if e != nil {
			return nil, e
		}
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		models, e := provider.Models(ctx, q.Provider, k)
		return result{"models": models}, e
	}
	if q.Action == "test" {
		if e := validateRules(q.Rules); e != nil {
			return nil, e
		}
		s, e := proxy.Test(q.Rules, q.Text)
		return result{"text": s}, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	switch q.Action {
	case "state":
		return m.state(), nil
	case "provider", "deleteProvider":
		return result{}, m.changeProvider(q)
	case "proxy", "deleteProxy":
		return result{}, m.changeProxy(q)
	case "rules":
		return result{}, m.updateRules(q.Rules)
	}
	p, ok := m.cfg.proxy(q.ID)
	if !ok {
		return nil, errors.New("找不到代理")
	}
	v, _ := m.cfg.provider(p.Provider)
	token := m.cfg.Tokens[p.ID]
	if v.Native {
		token = ""
	}
	switch q.Action {
	case "token":
		return result{"token": token}, nil
	case "stop":
		m.stop(q.ID)
		return result{}, nil
	case "restart":
		m.stop(q.ID)
		fallthrough
	case "start":
		err := m.start(p)
		if err != nil {
			m.failures[p.ID] = err.Error()
		}
		return result{}, err
	case "preview", "apply", "restore", "launch":
		if q.Action != "restore" {
			if (q.Agent == "codex" && v.Protocol != "responses") || (q.Agent == "claude" && v.Protocol != "messages") || (v.Native && q.Agent != "codex" && q.Agent != "claude") {
				return nil, errors.New("客户端与代理协议不匹配")
			}
			if q.Action != "preview" && (m.running[p.ID] == nil || m.running[p.ID].down.Load()) {
				return nil, errors.New("请先启动代理")
			}
		}
		msg, err := agent.Run(m.dir, q.Action, agent.Binding{ID: p.ID, Agent: q.Agent, Model: p.Model, Protocol: v.Protocol, Token: token, Port: p.Port, Native: v.Native})
		return result{"message": msg}, err
	}
	return nil, errors.New("未知操作")
}
