package ocrbundle

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

type Status struct {
	Stage    string   `json:"stage"`
	Target   string   `json:"target"`
	Current  string   `json:"current"`
	File     string   `json:"file"`
	Verified int      `json:"verified"`
	Missing  []string `json:"missing"`
	Size     int64    `json:"size"`
	Index    int      `json:"index"`
	Received int64    `json:"received"`
	Total    int64    `json:"total"`
	Speed    int64    `json:"speed"`
	Problem  string   `json:"problem"`
	Busy     bool     `json:"busy"`
}

// Sizes accompany the release pins. They are for display only, never for trust.
var Sizes [5]int64
var state atomic.Pointer[Status]
var running atomic.Bool

func Snapshot() Status {
	if s := state.Load(); s != nil {
		return *s
	}
	return Status{Stage: "unavailable"}
}

type transfer struct {
	Status
	sizes   [5]int64
	started time.Time
	notify  func(Status)
}

func (p *transfer) publish() {
	if p.notify != nil {
		p.notify(p.Status)
	}
}
func (p *transfer) Write(b []byte) (int, error) {
	if p.started.IsZero() {
		p.started = time.Now()
	}
	p.Received += int64(len(b))
	if elapsed := time.Since(p.started); elapsed >= 250*time.Millisecond {
		p.Speed = int64(float64(p.Received) / elapsed.Seconds())
	}
	p.publish()
	return len(b), nil
}

func (p *transfer) finish(err error) {
	p.Busy = false
	switch {
	case err != nil:
		p.Stage = "failed"
		var network *url.Error
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			p.Problem = "组件下载超时，请检查网络后重试"
		case errors.As(err, &network):
			p.Problem = "无法连接组件下载源，请检查网络后重试"
		case errors.Is(err, os.ErrPermission):
			p.Problem = "目录不可写或文件正在使用，请检查权限"
		case strings.HasPrefix(err.Error(), "invalid component"):
			p.Problem = "组件写入或 SHA-256 校验失败"
		default:
			p.Problem = "组件更新失败，请检查下载源、磁盘空间和目录权限"
		}
	case p.Verified == len(files()):
		p.Stage = "ready"
		p.Current = p.Target
	default:
		p.Stage = "outdated"
	}
	p.publish()
}

// Run checks the pinned release locally; only repair may initiate downloads.
func Run(repair bool) Status {
	if Release == "" || !running.CompareAndSwap(false, true) {
		return Snapshot()
	}
	p := &transfer{Status: Status{Stage: "checking", Target: strings.TrimPrefix(Release, "ocr-"), Busy: true}, sizes: Sizes, notify: func(s Status) { state.Store(&s) }}
	p.publish()
	go func() {
		defer running.Store(false)
		exe, err := os.Executable()
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			err = syncFiles(ctx, filepath.Join(filepath.Dir(exe), "ocr"), "https://github.com/"+Repository+"/releases/download/"+Release+"/", []string{Worker, Runtime, Detection, Recognition, Dictionary}, repair, p)
		}
		p.finish(err)
	}()
	return Snapshot()
}
