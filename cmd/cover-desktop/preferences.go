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
	Autostart         bool     `json:"autostart"`
	AutostartPrompted bool     `json:"autostartPrompted,omitempty"`
	Hidden            bool     `json:"hidden"`
	HideOnClose       bool     `json:"hideOnClose"`
	Notifications     bool     `json:"notifications"`
	Tray              bool     `json:"tray"`
	UpdateChannel     string   `json:"updateChannel,omitempty"`
	UpdateSources     []string `json:"updateSources,omitempty"`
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
	// Optional test seams; nil uses the real OS login integration.
	enabled func() (bool, error)
	apply   func(bool, string) error
}

func (s *store) autostartEnabled() (bool, error) {
	if s.enabled != nil {
		return s.enabled()
	}
	return autostart.Enabled()
}

func (s *store) setAutostart(enable bool, exe string) error {
	if s.apply != nil {
		return s.apply(enable, exe)
	}
	return autostart.Set(enable, exe)
}

func (s *store) load(path string, tray bool) error {
	s.path = path
	v := settings{preferences: preferences{HideOnClose: true, Notifications: true, UpdateChannel: "stable"}, geometry: geometry{Width: 1150, Height: 790}}
	data, e := os.ReadFile(path)
	if e == nil {
		if json.Unmarshal(data, &v) != nil {
			return errors.New("桌面设置格式错误")
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	v.Tray = tray
	v.Autostart, _ = s.autostartEnabled()
	// An existing OS login entry already reflects the user's choice. Otherwise
	// leave the prompt pending so the first desktop run can ask explicitly.
	if v.Autostart {
		v.AutostartPrompted = true
	}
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
	if v.AutostartPrompted {
		p.AutostartPrompted = true
	}
	if !p.Tray {
		p.Hidden = false
		p.HideOnClose = false
	}
	if p.UpdateChannel == "" {
		p.UpdateChannel = "stable"
	}
	if p.UpdateChannel != "stable" && p.UpdateChannel != "prerelease" {
		return errors.New("更新通道无效")
	}
	if len(p.UpdateSources) > 8 {
		return errors.New("更新源最多 8 个")
	}
	for i, raw := range p.UpdateSources {
		source, sourceErr := normalizeUpdateSource(raw)
		if sourceErr != nil {
			return sourceErr
		}
		p.UpdateSources[i] = source
	}
	if p.Autostart != v.Autostart {
		exe, e := os.Executable()
		if e != nil {
			return e
		}
		if e = s.setAutostart(p.Autostart, exe); e != nil {
			return e
		}
		v.preferences = p
		if e = s.persist(v); e != nil {
			return errors.Join(e, s.setAutostart(!p.Autostart, exe))
		}
		return nil
	}
	v.preferences = p
	return s.persist(v)
}
