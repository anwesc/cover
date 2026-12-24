package uimanager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// Dispatch is the in-process equivalent of the authenticated web endpoint.
func (m *Manager) Dispatch(ctx context.Context, data []byte) (any, error) {
	var q request
	if len(data) > 4<<20 || json.Unmarshal(data, &q) != nil {
		return nil, errors.New("无效的管理请求")
	}
	return m.execute(ctx, q)
}

type TrayItem struct {
	ID, Name, URL, Protocol, Model string
	Running, Failed, Native        bool
}

func (m *Manager) TrayItems() []TrayItem {
	m.mu.Lock()
	defer m.mu.Unlock()
	items := make([]TrayItem, 0, len(m.cfg.Proxies))
	for _, p := range m.cfg.Proxies {
		v, _ := m.cfg.provider(p.Provider)
		i := m.running[p.ID]
		addr := fmt.Sprintf("http://127.0.0.1:%d", p.Port)
		if v.Protocol != "messages" {
			addr += "/v1"
		}
		items = append(items, TrayItem{ID: p.ID, Name: p.Name, URL: addr, Model: p.Model, Protocol: v.Protocol, Native: v.Native, Running: i != nil && !i.down.Load(), Failed: m.failures[p.ID] != "" || i != nil && i.down.Load()})
	}
	return items
}
