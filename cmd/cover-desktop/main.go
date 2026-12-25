package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/DavidCarliez/cover/internal/uimanager"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
	"log"
	"path/filepath"
	"sync/atomic"
	"time"
)

type desktop struct {
	bridge
	app      *application.App
	win      *application.WebviewWindow
	tray     *application.SystemTray
	quitting atomic.Bool
	notify   *notifications.NotificationService
}

func main() {
	if runUpdateHelper() {
		return
	}
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
func run() error {
	login := flag.Bool("login", false, "start at login")
	noTray := flag.Bool("no-tray", false, "disable tray")
	flag.Parse()
	dir, e := uimanager.DefaultDir()
	if e != nil {
		return e
	}
	d := &desktop{}
	d.token = rand.Text()
	var active atomic.Pointer[desktop]
	d.app = application.New(application.Options{Name: "Cover Desktop", Icon: appicon, Linux: application.LinuxOptions{ApplicationID: "com.cover.desktop", ProgramName: "cover-desktop"}, Assets: application.AssetOptions{Handler: d.assets()}, SingleInstance: &application.SingleInstanceOptions{UniqueID: "com.cover.desktop", OnSecondInstanceLaunch: func(application.SecondInstanceData) {
		if a := active.Load(); a != nil {
			a.show()
		}
	}}})
	d.bridge.quit = func() {
		d.quitting.Store(true)
		d.app.Quit()
	}
	if e = d.prefs.load(filepath.Join(dir, "desktop.json"), !*noTray && hasTray()); e != nil {
		return e
	}
	d.manager, e = uimanager.Open(dir)
	if e != nil {
		return e
	}
	defer d.manager.Close()
	cleanupDesktopUpdateArtifacts()
	v := d.prefs.get()
	opts := application.WebviewWindowOptions{Title: "Cover Desktop", Name: "cover", Width: v.Width, Height: v.Height, MinWidth: 780, MinHeight: 560, Hidden: *login && v.Hidden && v.Tray, URL: "/?desktop=1#" + d.token}
	if v.Placed && v.X >= 0 && v.Y >= 0 && v.X < 1400 && v.Y < 800 {
		opts.InitialPosition = application.WindowXY
		opts.X = v.X
		opts.Y = v.Y
	}
	d.win = d.app.Window.NewWithOptions(opts)
	active.Store(d)
	d.win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if d.quitting.Load() {
			return
		}
		d.remember()
		v := d.prefs.get()
		if v.HideOnClose && v.Tray && hasTray() {
			e.Cancel()
			d.win.Hide()
			return
		}
		d.quitting.Store(true)
		d.app.Quit()
	})
	if v.Tray {
		d.tray = d.app.SystemTray.New()
		d.tray.OnClick(d.show)
		d.menu(d.manager.TrayItems())
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d.app.OnShutdown(func() { d.quitting.Store(true); active.Store(nil); cancel() })
	ns := notifications.New()
	if ns.ServiceStartup(ctx, application.ServiceOptions{}) == nil {
		d.notify = ns
		defer ns.ServiceShutdown()
	}
	go d.watch(ctx)
	return d.app.Run()
}
func (d *desktop) remember() {
	if !d.win.IsMinimised() && !d.win.IsMaximised() && d.win.IsVisible() {
		x, y := d.win.Position()
		w, h := d.win.Size()
		d.prefs.remember(geometry{w, h, x, y, true})
	}
}
func (d *desktop) show() {
	if d.quitting.Load() {
		return
	}
	d.win.Show()
	if d.win.IsMinimised() {
		d.win.UnMinimise()
	}
	d.win.Focus()
}
func (d *desktop) emit(name string, value any) {
	data, _ := json.Marshal(value)
	d.win.ExecJS(fmt.Sprintf("window.dispatchEvent(new CustomEvent(%q,{detail:%s}))", name, data))
}
func (d *desktop) event(name string, value any) {
	d.show()
	d.emit(name, value)
}
func (d *desktop) watch(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	var previous string
	failed := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			items := d.manager.TrayItems()
			raw, _ := json.Marshal(items)
			if d.quitting.Load() {
				return
			}
			if string(raw) == previous {
				continue
			}
			previous = string(raw)
			if d.tray != nil {
				d.menu(items)
			}
			d.emit("cover-refresh", nil)
			_, n := counts(items)
			if n > 0 && !failed && d.notify != nil && d.prefs.get().Notifications {
				_ = d.notify.SendNotification(notifications.NotificationOptions{ID: "cover-failed", Title: "Cover Desktop", Body: "代理启动或监听异常，请打开控制面板检查。"})
			}
			failed = n > 0
		}
	}
}
