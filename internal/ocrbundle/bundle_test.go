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
	run := func() error { return syncFiles(context.Background(), root, s.URL+"/", hashes) }
	if run() != nil || calls.Load() != 5 {
		t.Fatal("first install")
	}
	if run() != nil || calls.Load() != 5 {
		t.Fatal("unchanged assets downloaded again")
	}
	old := current(root)
	hashes[4] = digest(strings.NewReader("/" + Asset(4) + "new"))
	if run() == nil || current(root) != old || calls.Load() != 6 {
		t.Fatal("corruption rollback")
	}
	changed.Store(true)
	if run() != nil || current(root) == old || calls.Load() != 7 || !matches(filepath.Join(current(root), files()[4]), hashes[4]) {
		t.Fatal("delta")
	}
}
