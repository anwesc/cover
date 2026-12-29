package ocrbundle

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestUpgrade(t *testing.T) {
	root := t.TempDir()
	var calls atomic.Int32
	var changed atomic.Bool
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		v := r.URL.Path
		if changed.Load() && v == "/"+Asset(4) {
			v += "new"
		}
		w.Write([]byte(v))
	}))
	defer s.Close()
	var hashes []string
	for i := range files() {
		hashes = append(hashes, digest(strings.NewReader("/"+Asset(i))))
	}
	var status Status
	check := func(repair bool) error {
		p := &transfer{Status: Status{Target: "test", Busy: true}, notify: func(s Status) { status = s }}
		for i := range files() {
			p.sizes[i] = int64(len("/" + Asset(i)))
		}
		err := syncFiles(context.Background(), root, s.URL+"/", hashes, repair, p)
		p.finish(err)
		return err
	}
	if check(false) != nil || status.Stage != "outdated" || len(status.Missing) != 5 || calls.Load() != 0 {
		t.Fatal("local verification downloaded assets")
	}
	run := func() error { return check(true) }
	if run() != nil || calls.Load() != 5 || status.Current != "test" || status.Received != status.Total || status.Size != status.Total || status.Verified != 5 {
		t.Fatal("first install")
	}
	if run() != nil || calls.Load() != 5 {
		t.Fatal("unchanged assets downloaded again")
	}
	old := current(root)
	hashes[4] = digest(strings.NewReader("/" + Asset(4) + "new"))
	if run() == nil || current(root) != old || calls.Load() != 6 || status.Stage != "failed" || status.Current != "" || status.Problem == "" {
		t.Fatal("corruption rollback")
	}
	changed.Store(true)
	if run() != nil || current(root) == old || calls.Load() != 7 || status.Index != 1 || status.Stage != "ready" || !matches(filepath.Join(current(root), files()[4]), hashes[4]) {
		t.Fatal("delta")
	}
}
