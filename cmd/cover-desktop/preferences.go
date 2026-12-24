package main

import (
	"encoding/json"
	"errors"
	"github.com/DavidCarliez/cover/internal/atomicfile"
	"github.com/DavidCarliez/cover/internal/autostart"
	"os"
	"sync"
)

type preferences struct {
	Autostart     bool `json:"autostart"`
	Hidden        bool `json:"hidden"`
	HideOnClose   bool `json:"hideOnClose"`
	Notifications bool `json:"notifications"`
	Tray          bool `json:"tray"`
}
type geometry struct {
	Width, Height, X, Y int
	Placed              bool
}
type settings struct {
	preferences
	geometry
}
type store struct {
	mu      sync.Mutex
	path    string
	current settings
}

func (s *store) load(path string, tray bool) error {
	s.path = path
	v := settings{preferences: preferences{HideOnClose: true, Notifications: true}, geometry: geometry{Width: 1150, Height: 790}}
	data, e := os.ReadFile(path)
	if e == nil {
		if json.Unmarshal(data, &v) != nil {
			return errors.New("桌面设置格式错误")
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	v.Tray = tray
	v.Autostart, _ = autostart.Enabled()
	s.current = v
	return nil
}
func (s *store) get() settings { s.mu.Lock(); defer s.mu.Unlock(); return s.current }
func (s *store) persist(v settings) error {
	data, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	if e = atomicfile.Write(s.path, data, 0600); e == nil {
		s.current = v
	}
	return e
}
func (s *store) remember(g geometry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.current
	if g.Width < 780 || g.Height < 560 || v.geometry == g {
		return
	}
	v.geometry = g
	_ = s.persist(v)
}
func (s *store) save(p preferences) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.current
	p.Tray = v.Tray
	if !p.Tray {
		p.Hidden = false
		p.HideOnClose = false
	}
	if p.Autostart != v.Autostart {
		exe, e := os.Executable()
		if e != nil {
			return e
		}
		if e = autostart.Set(p.Autostart, exe); e != nil {
			return e
		}
		v.preferences = p
		if e = s.persist(v); e != nil {
			return errors.Join(e, autostart.Set(!p.Autostart, exe))
		}
		return nil
	}
	v.preferences = p
	return s.persist(v)
}
