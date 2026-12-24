package uimanager

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/DavidCarliez/cover/web"
	"github.com/spf13/cobra"
)

func (m *Manager) handler(addr, token string) http.Handler {
	assets, _ := fs.Sub(web.FS, "dist")
	files := http.FileServer(http.FS(assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", `default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'`)
		if r.Host != addr || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if r.URL.Path != "/api" {
			files.ServeHTTP(w, r)
			return
		}
		origin := r.Header.Get("Origin")
		if r.Method != "POST" || (origin != "" && origin != "http://"+addr) || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Cover")), []byte(token)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		enc := json.NewEncoder(w)
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
		var q request
		if dec.Decode(&q) != nil || dec.Decode(new(any)) != io.EOF {
			w.WriteHeader(http.StatusBadRequest)
			_ = enc.Encode(result{"error": "请求格式有误或超过 4 MiB"})
			return
		}
		data, err := m.execute(r.Context(), q)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			data = result{"error": err.Error()}
		}
		_ = enc.Encode(data)
	})
}

func Command() *cobra.Command {
	var port int
	var dir string
	var noBrowser bool
	cmd := &cobra.Command{Use: "ui", Short: "启动本地 Cover 管理界面", Args: cobra.NoArgs, SilenceUsage: true, RunE: func(cmd *cobra.Command, args []string) error {
		if dir == "" {
			var err error
			dir, err = DefaultDir()
			if err != nil {
				return err
			}
		}
		ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			return err
		}
		defer ln.Close()
		m, err := Open(dir)
		if err != nil {
			return err
		}
		defer m.Close()
		addr, token := ln.Addr().String(), secret()
		srv := &http.Server{Handler: m.handler(addr, token), ReadTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
		ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		done := make(chan error, 1)
		go func() { done <- srv.Serve(ln) }()
		url := "http://" + addr + "/#" + token
		fmt.Fprintf(cmd.OutOrStdout(), "Cover UI（本机管理链接，请勿分享）: %s\nCtrl+C 停止服务\n", url)
		if !noBrowser {
			openBrowser(url)
		}
		select {
		case err := <-done:
			if !errors.Is(err, http.ErrServerClosed) {
				return err
			}
			return nil
		case <-ctx.Done():
			timeout, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			return srv.Shutdown(timeout)
		}
	}}
	cmd.Flags().IntVar(&port, "port", 18080, "管理端口（0 自动分配）")
	cmd.Flags().StringVar(&dir, "data-dir", "", "独立管理数据目录")
	cmd.Flags().BoolVar(&noBrowser, "no-browser", false, "仅打印本机管理链接")
	return cmd
}

func openBrowser(url string) {
	cmd := exec.Command("xdg-open", url)
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	}
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}
