package uimanager

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"slices"
	"sync/atomic"
	"time"

	proxy "github.com/DavidCarliez/cover/internal/uiproxy"
)

type instance struct {
	server                 *http.Server
	handler                atomic.Pointer[http.Handler]
	requests, hits, failed atomic.Uint64
	down                   atomic.Bool
}

type status struct {
	Running  bool   `json:"running"`
	Requests uint64 `json:"requests"`
	Hits     uint64 `json:"hits"`
	Errors   uint64 `json:"errors"`
	Error    string `json:"error"`
}

type response struct {
	http.ResponseWriter
	instance *instance
	wrote    bool
}

func (w *response) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *response) WriteHeader(code int) {
	if !w.wrote && code >= 200 {
		w.wrote = true
		if code >= 400 {
			w.instance.failed.Add(1)
		}
	}
	w.ResponseWriter.WriteHeader(code)
}
func (w *response) Write(b []byte) (int, error) { w.wrote = true; return w.ResponseWriter.Write(b) }
func (w *response) Flush()                      { w.wrote = true; _ = http.NewResponseController(w.ResponseWriter).Flush() }

func (i *instance) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	i.requests.Add(1)
	out := &response{ResponseWriter: w, instance: i}
	if r.Host != i.server.Addr || r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		http.Error(out, "local clients only", http.StatusForbidden)
		return
	}
	(*i.handler.Load()).ServeHTTP(out, r)
}

func (m *Manager) build(p Proxy, rules []proxy.Rule, i *instance) (http.Handler, error) {
	return m.buildFor(m.cfg, p, rules, i)
}

func (m *Manager) buildFor(c config, p Proxy, rules []proxy.Rule, i *instance) (http.Handler, error) {
	ep, v, ok := c.proxyEndpoint(p)
	if !ok {
		return nil, errors.New("代理协议未在供应商中配置")
	}
	key, err := m.key(v, "")
	if err != nil {
		return nil, err
	}
	effective := c.effectiveRulesWith(rules)
	return proxy.New(proxy.Options{URL: ep.URL, Protocol: ep.Protocol, Model: p.Model, Key: key, Token: c.Tokens[p.ID], Native: ep.Native, Strict: p.Strict, RedactImages: p.RedactImages, DropVerbosity: p.DropVerbosity, Rules: slices.Concat(effective, p.Rules), Hit: func() { i.hits.Add(1) }})
}

// Reserve the replacement port before saving; never stop the old proxy on a failed edit.
func (m *Manager) replaceRunning(c config, old, p Proxy, active *instance) error {
	if err := c.validate(); err != nil {
		return err
	}
	next := active
	if old.Port != p.Port {
		next = new(instance)
	}
	h, err := m.buildFor(c, p, c.Rules, next)
	if err != nil {
		return err
	}
	var ln net.Listener
	if next != active {
		ln, err = listenProxy(p.Port)
		if err != nil {
			return err
		}
	}
	if err = m.save(c); err != nil {
		if ln != nil {
			ln.Close()
		}
		return err
	}
	next.handler.Store(&h)
	if ln != nil {
		m.serve(p.ID, next, ln)
		m.stopInstance(active)
	}
	delete(m.failures, p.ID)
	return nil
}

func (m *Manager) start(p Proxy) error {
	if i := m.running[p.ID]; i != nil && !i.down.Load() {
		return nil
	}
	i := new(instance)
	h, err := m.build(p, m.cfg.Rules, i)
	if err != nil {
		return err
	}
	i.handler.Store(&h)
	ln, err := listenProxy(p.Port)
	if err != nil {
		return err
	}
	m.serve(p.ID, i, ln)
	return nil
}
func listenProxy(port int) (net.Listener, error) {
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		return nil, fmt.Errorf("无法监听 %s: %w", addr, err)
	}
	return ln, nil
}
func (m *Manager) serve(id string, i *instance, ln net.Listener) {
	addr := ln.Addr().String()
	i.server = &http.Server{Addr: addr, Handler: i, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second, ErrorLog: log.New(io.Discard, "", 0)}
	m.running[id] = i
	delete(m.failures, id)
	go func() {
		if e := i.server.Serve(ln); e != nil && !errors.Is(e, http.ErrServerClosed) {
			i.down.Store(true)
		}
	}()
}

func (m *Manager) stopInstance(i *instance) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if i.server.Shutdown(ctx) != nil {
		_ = i.server.Close()
	}
}
func (m *Manager) stop(id string) {
	if i := m.running[id]; i != nil {
		m.stopInstance(i)
		delete(m.running, id)
	}
	delete(m.failures, id)
}
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id := range m.running {
		m.stop(id)
	}
}

// Prepare every handler before committing. In-flight streams retain their old mapping.
func (m *Manager) updateRules(rules []proxy.Rule) error {
	if err := validateRules(rules); err != nil {
		return err
	}
	next := map[*instance]http.Handler{}
	for id, i := range m.running {
		p, _ := m.cfg.proxy(id)
		h, err := m.build(p, rules, i)
		if err != nil {
			return err
		}
		next[i] = h
	}
	c := m.cfg
	c.Rules = rules
	if err := m.save(c); err != nil {
		return err
	}
	for i, h := range next {
		i.handler.Store(&h)
	}
	return nil
}
