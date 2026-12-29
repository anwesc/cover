package uimanager

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	agent "github.com/DavidCarliez/cover/internal/uiagent"
	provider "github.com/DavidCarliez/cover/internal/uiprovider"
	proxy "github.com/DavidCarliez/cover/internal/uiproxy"
)

type request struct {
	Action, ID, Key, Text, Agent, Protocol string
	Profile                                string
	Subscription                           RuleSubscription
	Force                                  bool
	DropVerbosity                          bool
	Provider                               provider.Provider
	Proxy                                  Proxy
	Rules                                  []proxy.Rule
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
		if len(providers[j].Protocols) == 0 {
			providers[j].Protocols = p.Endpoints()
		}
	}
	dshProfile := m.dshProfile()
	dshProfiles := agent.DSHProfiles()
	if !slices.Contains(dshProfiles, dshProfile) {
		dshProfiles = append(dshProfiles, dshProfile)
	}
	return result{"providers": providers, "proxies": m.cfg.Proxies, "rules": m.cfg.Rules, "status": states, "agents": agent.DetectClients(), "clients": agent.ActiveBindings(m.dir), "subscriptions": m.cfg.Subscriptions, "dshProfile": dshProfile, "dshProfiles": dshProfiles, "dshBoundProfile": agent.DSHBoundProfile(m.dir)}
}

// bindingFor turns a configured proxy into the reversible client binding passed
// to uiagent. Multiple bindings share this shape and remain independent.
func (m *Manager) bindingFor(agentName string, p Proxy, v provider.Provider) (agent.Binding, error) {
	protocol := p.Protocol
	if protocol == "" {
		protocol = v.Protocol
	}
	ep, ok := v.EndpointFor(protocol)
	if !ok {
		return agent.Binding{}, errors.New("代理协议未在供应商中配置")
	}
	token := m.cfg.Tokens[p.ID]
	if ep.Native {
		token = ""
	}
	if (agentName == "codex" && protocol != "responses") || (agentName == "claude" && protocol != "messages") || (ep.Native && agentName != "codex" && agentName != "claude") {
		return agent.Binding{}, errors.New("客户端与代理协议不匹配")
	}
	return agent.Binding{Agent: agentName, ID: p.ID, Name: p.Name, Model: p.Model, Protocol: protocol, Token: token, Port: p.Port, Native: ep.Native, Images: !p.Strict}, nil
}

func (m *Manager) bindingsFor(agentName string, ids []string) ([]agent.Binding, error) {
	out := make([]agent.Binding, 0, len(ids))
	for _, id := range ids {
		p, ok := m.cfg.proxy(id)
		if !ok {
			return nil, errors.New("绑定引用了不存在的代理")
		}
		v, _ := m.cfg.provider(p.Provider)
		b, err := m.bindingFor(agentName, p, v)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

func (m *Manager) runAgentBindings(action, agentName string, bindings []agent.Binding, force bool) (string, error) {
	if agentName == "dsh" {
		if force {
			return agent.RunBindingsForceForProfile(m.dir, action, agentName, m.dshProfile(), bindings)
		}
		return agent.RunBindingsForProfile(m.dir, action, agentName, m.dshProfile(), bindings)
	}
	if dshProfileAgent(agentName) && len(agent.ActiveBindings(m.dir)["dsh"]) > 0 {
		return "", errors.New("还有旧版共享 profile 的 DeepSeek Harness 接入；请先解除旧版接入，再按 Desktop/Web 分别接入")
	}
	var msg string
	var err error
	if force {
		msg, err = agent.RunBindingsForce(m.dir, action, agentName, bindings)
	} else {
		msg, err = agent.RunBindings(m.dir, action, agentName, bindings)
	}
	if err != nil || action == "preview" || !dshProfileAgent(agentName) {
		return msg, err
	}
	if err := m.syncDSHEnv(force); err != nil {
		return msg, fmt.Errorf("DSH profile 已写入，但共享 .env 更新失败: %w", err)
	}
	return msg, nil
}

func dshProfileAgent(agentName string) bool {
	return strings.HasPrefix(agentName, "dsh-") && agentName != "dsh-env"
}

// syncDSHEnv rebuilds the shared DSH .env from its pre-Cover baseline using
// every active per-profile DSH binding. Per-profile cordis snapshots therefore
// stay independent without one unbind wiping another profile's token.
func (m *Manager) syncDSHEnv(force bool) error {
	active := agent.ActiveBindings(m.dir)
	seen := map[string]bool{}
	ids := []string{}
	for name, list := range active {
		if !dshProfileAgent(name) {
			continue
		}
		for _, id := range list {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 {
		if !agent.HasAgentState(m.dir, "dsh-env") {
			return nil
		}
		_, err := agent.RunBindings(m.dir, "restore", "dsh-env", nil)
		return err
	}
	bindings, err := m.bindingsFor("dsh-env", ids)
	if err != nil {
		return err
	}
	if force {
		_, err = agent.RunBindingsForce(m.dir, "apply", "dsh-env", bindings)
	} else {
		_, err = agent.RunBindings(m.dir, "apply", "dsh-env", bindings)
	}
	return err
}

func (m *Manager) dshProfile() string {
	if m.cfg.DSHProfile != "" {
		return m.cfg.DSHProfile
	}
	return agent.DSHDefaultProfile()
}

func (m *Manager) setDSHProfile(profile string) error {
	if !slices.Contains(agent.DSHProfiles(), profile) {
		return errors.New("找不到该 DSH profile")
	}
	if len(agent.ActiveBindings(m.dir)["dsh"]) > 0 {
		return errors.New("请先解除 DSH 接入再切换 profile")
	}
	c := m.cfg
	c.DSHProfile = profile
	return m.save(c)
}

func (m *Manager) unbind(agentName, proxyID string, force bool) (string, error) {
	ids := append([]string(nil), agent.ActiveBindings(m.dir)[agentName]...)
	kept := make([]string, 0, len(ids))
	for _, id := range ids {
		if id != proxyID {
			kept = append(kept, id)
		}
	}
	if len(kept) == len(ids) {
		return "", errors.New("该代理没有接入此客户端")
	}
	if len(kept) == 0 {
		return m.runAgentBindings("restore", agentName, nil, force)
	}
	bs, err := m.bindingsFor(agentName, kept)
	if err != nil {
		return "", err
	}
	return m.runAgentBindings("apply", agentName, bs, force)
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
	if !remove {
		for _, ids := range agent.ActiveBindings(m.dir) {
			for _, x := range c.Proxies {
				if x.Provider == p.ID && slices.Contains(ids, x.ID) {
					return errors.New("请先解除关联代理的客户端接入")
				}
			}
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
		if len(p.Protocols) > 0 {
			first := p.Protocols[0]
			p.Protocol, p.URL, p.Native, p.Models = first.Protocol, first.URL, first.Native, first.Models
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
		} else {
			c.Providers[idx] = p
		}
		c.addAutoProxies(p)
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
	active := m.running[p.ID]
	if remove && active != nil && !active.down.Load() {
		return errors.New("请先停止代理")
	}
	old, exists := m.cfg.proxy(p.ID)
	if exists && !remove {
		if active != nil && !active.down.Load() && old.Model != p.Model {
			return errors.New("请先停止代理再修改模型")
		}
		before, _, _ := m.cfg.proxyEndpoint(old)
		after, _, _ := m.cfg.proxyEndpoint(p)
		if old.Port != p.Port || old.Provider != p.Provider || before.Protocol != after.Protocol {
			for _, ids := range agent.ActiveBindings(m.dir) {
				if slices.Contains(ids, p.ID) {
					return errors.New("修改端口、供应商或协议前，请先解除该代理的所有客户端接入")
				}
			}
		}
	}

	c := m.cfg
	c.Proxies = slices.Clone(c.Proxies)
	c.Tokens = maps.Clone(c.Tokens)
	idx := slices.IndexFunc(c.Proxies, func(v Proxy) bool { return v.ID == p.ID })
	if remove {
		if idx < 0 {
			return errors.New("找不到代理")
		}
		for agentName, ids := range agent.ActiveBindings(m.dir) {
			if !slices.Contains(ids, p.ID) {
				continue
			}
			if _, err := m.unbind(agentName, p.ID, q.Force); err != nil {
				return fmt.Errorf("解除 %s 接入失败: %w", agentName, err)
			}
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
	if exists && !remove && active != nil && !active.down.Load() {
		return m.replaceRunning(c, old, p, active)
	}
	if err := m.save(c); err != nil {
		return err
	}
	if active != nil {
		m.stop(p.ID)
	}
	delete(m.failures, p.ID)
	return nil
}

func (m *Manager) execute(ctx context.Context, q request) (result, error) {
	if q.Action == "syncSubscription" {
		msg, e := m.syncSubscription(ctx, q.ID)
		return result{"message": msg}, e
	}
	if q.Action == "syncSubscriptions" {
		return result{}, m.syncDueSubscriptions(ctx)
	}
	if q.Action == "models" {
		p := q.Provider
		if q.Protocol != "" {
			p.Protocol = q.Protocol
		}
		m.mu.Lock()
		k, e := m.key(p, q.Key)
		m.mu.Unlock()
		if e != nil {
			return nil, e
		}
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		models, e := provider.Models(ctx, p, k)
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
	case "dshProfile":
		return result{}, m.setDSHProfile(q.Profile)
	case "rules":
		return result{}, m.updateRules(q.Rules)
	case "dropVerbosity":
		return result{}, m.setDropVerbosity(q.ID, q.DropVerbosity)
	case "subscription", "deleteSubscription":
		return result{}, m.changeSubscription(q)
	case "applySubscription":
		return result{}, m.applySubscription(q.ID)
	case "discardSubscription":
		return result{}, m.discardSubscription(q.ID)
	case "rollbackSubscription":
		return result{}, m.rollbackSubscription(q.ID)
	}
	if q.Action == "unbind" {
		msg, err := m.unbind(q.Agent, q.ID, q.Force)
		return result{"message": msg}, err
	}
	p, ok := m.cfg.proxy(q.ID)
	if !ok {
		return nil, errors.New("找不到代理")
	}
	v, _ := m.cfg.provider(p.Provider)
	ep, _, ok := m.cfg.proxyEndpoint(p)
	token := m.cfg.Tokens[p.ID]
	if ok && ep.Native {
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
	case "restore":
		msg, err := m.runAgentBindings("restore", q.Agent, nil, q.Force)
		return result{"message": msg}, err
	case "preview", "apply":
		if _, err := m.bindingFor(q.Agent, p, v); err != nil {
			return nil, err
		}
		if q.Action != "preview" && (m.running[p.ID] == nil || m.running[p.ID].down.Load()) {
			return nil, errors.New("请先启动代理")
		}
		ids := append([]string(nil), agent.ActiveBindings(m.dir)[q.Agent]...)
		if agent.SingleSlot(q.Agent) {
			ids = []string{q.ID}
		} else if !slices.Contains(ids, q.ID) {
			ids = append(ids, q.ID)
		}
		bindings, err := m.bindingsFor(q.Agent, ids)
		if err != nil {
			return nil, err
		}
		msg, err := m.runAgentBindings(q.Action, q.Agent, bindings, q.Force)
		return result{"message": msg}, err
	case "launch":
		b, err := m.bindingFor(q.Agent, p, v)
		if err != nil {
			return nil, err
		}
		msg, err := agent.Run(m.dir, "launch", b)
		return result{"message": msg}, err
	}
	return nil, errors.New("未知操作")
}

func (m *Manager) setDropVerbosity(id string, drop bool) error {
	c := m.cfg
	c.Proxies = slices.Clone(c.Proxies)
	idx := slices.IndexFunc(c.Proxies, func(p Proxy) bool { return p.ID == id })
	if idx < 0 {
		return errors.New("找不到代理")
	}
	if c.Proxies[idx].DropVerbosity == drop {
		return nil
	}
	if drop && c.Proxies[idx].Protocol != "responses" {
		return errors.New("仅 Responses 代理兼容 text.verbosity")
	}
	c.Proxies[idx].DropVerbosity = drop
	if err := m.save(c); err != nil {
		return err
	}
	return m.refreshRuleHandlers()
}
