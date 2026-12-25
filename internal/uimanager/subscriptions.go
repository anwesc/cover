package uimanager

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	proxy "github.com/DavidCarliez/cover/internal/uiproxy"
)

type RuleSubscription struct {
	ID               string       `json:"id"`
	Name             string       `json:"name"`
	URL              string       `json:"url"`
	Enabled          bool         `json:"enabled"`
	IntervalHours    int          `json:"intervalHours"`
	AutoApply        bool         `json:"autoApply"`
	ETag             string       `json:"etag,omitempty"`
	LastChecked      int64        `json:"lastChecked,omitempty"`
	LastSuccess      int64        `json:"lastSuccess,omitempty"`
	LastError        string       `json:"lastError,omitempty"`
	Revision         string       `json:"revision,omitempty"`
	Rules            []proxy.Rule `json:"rules,omitempty"`
	PreviousRules    []proxy.Rule `json:"previousRules,omitempty"`
	PreviousRevision string       `json:"previousRevision,omitempty"`
	HasPending       bool         `json:"hasPending,omitempty"`
	Pending          []proxy.Rule `json:"pending,omitempty"`
	PendingRevision  string       `json:"pendingRevision,omitempty"`
}

func validateSubscription(s RuleSubscription) error {
	if !validID.MatchString(s.ID) {
		return errors.New("订阅 ID 无效")
	}
	if strings.TrimSpace(s.Name) == "" {
		return errors.New("订阅名称不能为空")
	}
	if s.IntervalHours < 0 || s.IntervalHours > 24*14 {
		return errors.New("订阅刷新间隔无效")
	}
	v, err := url.Parse(s.URL)
	if err != nil || v.Hostname() == "" || v.User != nil || v.Fragment != "" || strings.IndexFunc(s.URL, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
		return errors.New("订阅地址无效")
	}
	host := v.Hostname()
	local := strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
	if v.Scheme != "https" && !(local && v.Scheme == "http") {
		return errors.New("订阅地址必须使用 HTTPS（本机除外）")
	}
	if err := validateRules(s.Rules); err != nil {
		return fmt.Errorf("订阅规则无效: %w", err)
	}
	if err := validateRules(s.Pending); err != nil {
		return fmt.Errorf("待确认订阅规则无效: %w", err)
	}
	return nil
}

func dedupeRules(lists ...[]proxy.Rule) []proxy.Rule {
	seen := map[proxy.Rule]bool{}
	out := []proxy.Rule{}
	for _, list := range lists {
		for _, rule := range list {
			if !seen[rule] {
				seen[rule] = true
				out = append(out, rule)
			}
		}
	}
	return out
}

func (c config) effectiveRulesWith(local []proxy.Rule) []proxy.Rule {
	lists := [][]proxy.Rule{local}
	for _, sub := range c.Subscriptions {
		if sub.Enabled {
			lists = append(lists, sub.Rules)
		}
	}
	return dedupeRules(lists...)
}

func parseSubscriptionRules(body []byte) ([]proxy.Rule, string, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, "", errors.New("订阅内容为空")
	}
	var rules []proxy.Rule
	revision := ""
	switch trimmed[0] {
	case '{':
		var doc struct {
			Schema   string       `json:"schema"`
			Revision string       `json:"revision"`
			Rules    []proxy.Rule `json:"rules"`
		}
		if json.Unmarshal(trimmed, &doc) != nil || doc.Rules == nil {
			return nil, "", errors.New("订阅 JSON 格式无效")
		}
		if doc.Schema != "" && doc.Schema != "cover.rules/v1" {
			return nil, "", errors.New("不支持的订阅格式")
		}
		rules, revision = doc.Rules, doc.Revision
	case '[':
		if json.Unmarshal(trimmed, &rules) != nil {
			return nil, "", errors.New("订阅 JSON 格式无效")
		}
	default:
		for _, line := range strings.Split(string(body), "\n") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			rules = append(rules, proxy.Rule{Value: line})
		}
	}
	if len(rules) > 5000 {
		return nil, "", errors.New("订阅规则超过 5000 条")
	}
	return rules, revision, nil
}

func fetchSubscription(ctx context.Context, sub RuleSubscription) (rules []proxy.Rule, revision, etag string, notModified bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sub.URL, nil)
	if err != nil {
		return nil, "", "", false, err
	}
	if sub.ETag != "" {
		req.Header.Set("If-None-Match", sub.ETag)
	}
	req.Header.Set("User-Agent", "Cover rule subscription")
	client := &http.Client{Timeout: 25 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", "", false, errors.New("订阅同步失败，请检查地址或网络")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		return nil, "", resp.Header.Get("ETag"), true, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", "", false, fmt.Errorf("订阅服务返回 HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20+1))
	if err != nil || len(body) > 2<<20 {
		return nil, "", "", false, errors.New("订阅内容过大或读取失败")
	}
	rules, revision, err = parseSubscriptionRules(body)
	if err != nil {
		return nil, "", "", false, err
	}
	if err = validateRules(rules); err != nil {
		return nil, "", "", false, fmt.Errorf("订阅规则无效: %w", err)
	}
	if revision == "" {
		revision = resp.Header.Get("ETag")
	}
	return rules, revision, resp.Header.Get("ETag"), false, nil
}

func (m *Manager) refreshRuleHandlers() error {
	next := map[*instance]http.Handler{}
	for id, i := range m.running {
		p, _ := m.cfg.proxy(id)
		h, err := m.build(p, m.cfg.Rules, i)
		if err != nil {
			return err
		}
		next[i] = h
	}
	for i, h := range next {
		i.handler.Store(&h)
	}
	return nil
}

func (m *Manager) changeSubscription(q request) error {
	c := m.cfg
	c.Subscriptions = slices.Clone(c.Subscriptions)
	if q.Action == "deleteSubscription" {
		idx := slices.IndexFunc(c.Subscriptions, func(s RuleSubscription) bool { return s.ID == q.ID })
		if idx < 0 {
			return errors.New("找不到订阅")
		}
		c.Subscriptions = slices.Delete(c.Subscriptions, idx, idx+1)
		if err := m.save(c); err != nil {
			return err
		}
		return m.refreshRuleHandlers()
	}
	sub := q.Subscription
	if sub.ID == "" {
		sub.ID = "sub-" + secret()[:12]
	}
	idx := slices.IndexFunc(c.Subscriptions, func(s RuleSubscription) bool { return s.ID == sub.ID })
	if idx < 0 {
		if err := validateSubscription(sub); err != nil {
			return err
		}
		c.Subscriptions = append(c.Subscriptions, sub)
	} else {
		old := c.Subscriptions[idx]
		if old.URL != sub.URL {
			old.ETag, old.Revision, old.Rules = "", "", nil
			old.PreviousRules, old.PreviousRevision = nil, ""
			old.HasPending, old.Pending, old.PendingRevision = false, nil, ""
			old.LastChecked, old.LastSuccess, old.LastError = 0, 0, ""
		}
		old.Name, old.URL, old.Enabled = sub.Name, sub.URL, sub.Enabled
		old.IntervalHours, old.AutoApply = sub.IntervalHours, sub.AutoApply
		c.Subscriptions[idx] = old
	}
	if err := m.save(c); err != nil {
		return err
	}
	return m.refreshRuleHandlers()
}

func (m *Manager) applySubscription(id string) error {
	c := m.cfg
	c.Subscriptions = slices.Clone(c.Subscriptions)
	idx := slices.IndexFunc(c.Subscriptions, func(s RuleSubscription) bool { return s.ID == id })
	if idx < 0 {
		return errors.New("找不到订阅")
	}
	s := &c.Subscriptions[idx]
	if !s.HasPending {
		return errors.New("没有待确认的订阅更新")
	}
	s.PreviousRules = append([]proxy.Rule(nil), s.Rules...)
	s.PreviousRevision = s.Revision
	s.Rules = append([]proxy.Rule(nil), s.Pending...)
	s.Revision = s.PendingRevision
	s.HasPending = false
	s.Pending = nil
	s.PendingRevision = ""
	if err := m.save(c); err != nil {
		return err
	}
	return m.refreshRuleHandlers()
}

func (m *Manager) discardSubscription(id string) error {
	c := m.cfg
	c.Subscriptions = slices.Clone(c.Subscriptions)
	idx := slices.IndexFunc(c.Subscriptions, func(s RuleSubscription) bool { return s.ID == id })
	if idx < 0 {
		return errors.New("找不到订阅")
	}
	c.Subscriptions[idx].HasPending = false
	c.Subscriptions[idx].Pending = nil
	c.Subscriptions[idx].PendingRevision = ""
	return m.save(c)
}

func (m *Manager) rollbackSubscription(id string) error {
	c := m.cfg
	c.Subscriptions = slices.Clone(c.Subscriptions)
	idx := slices.IndexFunc(c.Subscriptions, func(s RuleSubscription) bool { return s.ID == id })
	if idx < 0 {
		return errors.New("找不到订阅")
	}
	s := &c.Subscriptions[idx]
	if s.PreviousRevision == "" && s.PreviousRules == nil {
		return errors.New("没有可回退的订阅版本")
	}
	s.Rules, s.PreviousRules = s.PreviousRules, s.Rules
	s.Revision, s.PreviousRevision = s.PreviousRevision, s.Revision
	if err := m.save(c); err != nil {
		return err
	}
	return m.refreshRuleHandlers()
}

func (m *Manager) syncSubscription(ctx context.Context, id string) (string, error) {
	m.mu.Lock()
	idx := slices.IndexFunc(m.cfg.Subscriptions, func(s RuleSubscription) bool { return s.ID == id })
	if idx < 0 {
		m.mu.Unlock()
		return "", errors.New("找不到订阅")
	}
	sub := m.cfg.Subscriptions[idx]
	m.mu.Unlock()
	rules, revision, etag, notModified, err := fetchSubscription(ctx, sub)
	now := time.Now().Unix()
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.cfg
	c.Subscriptions = slices.Clone(c.Subscriptions)
	idx = slices.IndexFunc(c.Subscriptions, func(s RuleSubscription) bool { return s.ID == id })
	if idx < 0 {
		return "", errors.New("订阅已被删除")
	}
	s := &c.Subscriptions[idx]
	s.LastChecked = now
	if err != nil {
		s.LastError = err.Error()
		if saveErr := m.save(c); saveErr != nil {
			return "", errors.Join(err, saveErr)
		}
		return "", err
	}
	s.LastSuccess = now
	s.LastError = ""
	if etag != "" {
		s.ETag = etag
	}
	if notModified {
		if saveErr := m.save(c); saveErr != nil {
			return "", saveErr
		}
		return "订阅未变化", nil
	}
	same := slices.Equal(s.Rules, rules)
	if !same && !s.AutoApply {
		s.Pending = append([]proxy.Rule(nil), rules...)
		s.PendingRevision = revision
		s.HasPending = true
		if saveErr := m.save(c); saveErr != nil {
			return "", saveErr
		}
		return "发现订阅更新，等待确认", nil
	}
	if !same && s.AutoApply {
		s.PreviousRules = append([]proxy.Rule(nil), s.Rules...)
		s.PreviousRevision = s.Revision
		s.Rules = append([]proxy.Rule(nil), rules...)
		s.Revision = revision
	}
	if same && revision != "" {
		s.Revision = revision
	}
	s.HasPending = false
	s.Pending = nil
	s.PendingRevision = ""
	if saveErr := m.save(c); saveErr != nil {
		return "", saveErr
	}
	if !same && s.AutoApply {
		if err = m.refreshRuleHandlers(); err != nil {
			return "", err
		}
		return "订阅已更新并应用", nil
	}
	return "订阅已是最新", nil
}

func (m *Manager) syncDueSubscriptions(ctx context.Context) error {
	m.mu.Lock()
	now := time.Now().Unix()
	var ids []string
	for _, s := range m.cfg.Subscriptions {
		if s.Enabled && s.IntervalHours > 0 && (s.LastChecked == 0 || now-s.LastChecked >= int64(s.IntervalHours)*3600) {
			ids = append(ids, s.ID)
		}
	}
	m.mu.Unlock()
	var first error
	for _, id := range ids {
		if _, err := m.syncSubscription(ctx, id); err != nil && first == nil {
			first = err
		}
	}
	return first
}
