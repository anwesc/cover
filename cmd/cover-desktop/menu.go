package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/DavidCarliez/cover/internal/uimanager"
	"github.com/wailsapp/wails/v3/pkg/application"
	"image"
	"image/color"
	"image/png"
	"strings"
)

func shield(state int) []byte {
	c := []color.RGBA{{111, 126, 145, 255}, {10, 175, 125, 255}, {241, 166, 25, 255}, {226, 65, 70, 255}}[state]
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 1; y < 31; y++ {
		for x := 3; x < 29; x++ {
			dx := max(x-16, 16-x)
			if y < 1+dx/3 || y > 30-dx*dx/13 {
				continue
			}
			img.Set(x, y, c)
			if x >= 8 && x <= 23 && abs(y-19+abs(x-13)) <= 2 {
				img.Set(x, y, color.White)
			}
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}
func abs(i int) int { return max(i, -i) }
func counts(items []uimanager.TrayItem) (running, failed int) {
	for _, p := range items {
		if p.Running {
			running++
		}
		if p.Failed {
			failed++
		}
	}
	return
}
func add(m *application.Menu, label string, fn func()) {
	m.Add(label).OnClick(func(*application.Context) { fn() })
}
func (d *desktop) dispatch(id, action, agent string) error {
	data, err := json.Marshal(map[string]string{"id": id, "action": action, "agent": agent})
	if err != nil {
		return err
	}
	_, err = d.manager.Dispatch(context.Background(), data)
	return err
}
func (d *desktop) action(id, action, agent string) {
	if err := d.dispatch(id, action, agent); err != nil {
		d.event("cover-error", err.Error())
	}
	d.emit("cover-refresh", nil)
}
func (d *desktop) bulkAction(items []uimanager.TrayItem, action string) {
	go func() {
		var failures []string
		for _, p := range items {
			if err := d.dispatch(p.ID, action, ""); err != nil {
				failures = append(failures, fmt.Sprintf("%s: %v", p.Name, err))
			}
		}
		if len(failures) > 0 {
			d.event("cover-error", strings.Join(failures, "; "))
		}
		d.emit("cover-refresh", nil)
	}()
}
func (d *desktop) menu(items []uimanager.TrayItem) {
	running, failed := counts(items)
	state := 0
	if running > 0 {
		state = 1
	}
	if failed > 0 {
		state = 2
		if running == 0 {
			state = 3
		}
	}
	m := d.app.NewMenu()
	title := fmt.Sprintf("Cover · %d 运行 / %d 异常", running, failed)
	m.Add(title).SetEnabled(false)
	add(m, "打开控制面板", d.show)
	m.AddSeparator()
	for _, p := range items {
		mark := "○ "
		if p.Running {
			mark = "● "
		} else if p.Failed {
			mark = "! "
		}
		sub := m.AddSubmenu(mark + strings.ReplaceAll(p.Name, "&", "&&"))
		sub.Add(p.URL + "  " + p.Model).SetEnabled(false)
		if p.Running {
			add(sub, "停止", func() { d.action(p.ID, "stop", "") })
			add(sub, "重启", func() { d.action(p.ID, "restart", "") })
			for _, a := range []string{"codex", "claude", "dsh", "copilot"} {
				if a == "codex" && p.Protocol != "responses" || a == "claude" && p.Protocol != "messages" || p.Native && (a == "dsh" || a == "copilot") {
					continue
				}
				add(sub, "启动 "+a, func() { d.action(p.ID, "launch", a) })
			}
		} else {
			add(sub, "启动", func() { d.action(p.ID, "start", "") })
		}
		add(sub, "复制 Base URL", func() { d.app.Clipboard.SetText(p.URL) })
		add(sub, "管理模型与供应商…", func() { d.event("cover-page", 0) })
	}
	if len(items) > 0 {
		m.AddSeparator()
		for i, action := range []string{"start", "stop", "restart"} {
			add(m, []string{"全部启动", "全部停止", "全部重启"}[i], func() {
				d.bulkAction(items, action)
			})
		}
	}
	m.AddSeparator()
	add(m, "敏感词管理", func() { d.event("cover-page", 2) })
	add(m, "桌面设置", func() { d.event("cover-page", 3) })
	m.AddSeparator()
	add(m, "退出并停止所有代理", func() { d.remember(); d.quitting.Store(true); d.app.Quit() })
	d.tray.SetIcon(shield(state))
	d.tray.SetTooltip(title)
	d.tray.SetMenu(m)
}
