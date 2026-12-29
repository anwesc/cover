package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"github.com/DavidCarliez/cover/internal/ocrbundle"
	"github.com/DavidCarliez/cover/internal/uimanager"
	"github.com/DavidCarliez/cover/web"
	"io"
	"io/fs"
	"net/http"
	"sync/atomic"
	"time"
)

// Wails delivers requests in process. No loopback management listener.
type bridge struct {
	progress atomic.Pointer[updateProgress]
	manager  *uimanager.Manager
	prefs    store
	token    string
	quit     func()
}

func (b *bridge) assets() http.Handler {
	files, _ := fs.Sub(web.FS, "dist")
	ui := http.FileServer(http.FS(files))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", `default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'`)
		if r.URL.Path != "/api" {
			ui.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Method != "POST" || b.token == "" || subtle.ConstantTimeCompare([]byte(b.token), []byte(r.Header.Get("X-Cover"))) != 1 {
			w.WriteHeader(403)
			io.WriteString(w, `{"error":"管理会话无效"}`)
			return
		}
		data, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
		var q struct {
			Action      string
			Preferences *preferences
		}
		var out any
		if e != nil || json.Unmarshal(data, &q) != nil {
			e = errors.New("无效的管理请求")
		} else {
			switch q.Action {
			case "preferences":
				out = b.prefs.get().preferences
			case "savePreferences":
				if q.Preferences == nil {
					e = errors.New("缺少设置")
				} else {
					e = b.prefs.save(*q.Preferences)
					out = b.prefs.get().preferences
				}
			case "updateCheck":
				out, e = b.checkUpdate(r.Context())
			case "updateProgress":
				out = b.progress.Load()
			case "ocrStatus":
				out = ocrbundle.Snapshot()
			case "ocrVerify", "ocrRepair":
				out = ocrbundle.Run(q.Action == "ocrRepair")
			case "installUpdate":
				e = b.installUpdate(r.Context())
				out = map[string]bool{"restarting": e == nil}
			default:
				out, e = b.manager.Dispatch(r.Context(), data)
			}
		}
		if e != nil {
			w.WriteHeader(400)
			out = map[string]string{"error": e.Error()}
		}
		_ = json.NewEncoder(w).Encode(out)
		if q.Action == "installUpdate" && e == nil && b.quit != nil {
			go func() {
				time.Sleep(250 * time.Millisecond)
				b.quit()
			}()
		}
	})
}
