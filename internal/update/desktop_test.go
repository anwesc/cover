package update

import (
	"archive/tar"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCheckUsesLatestRelease(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest" {
			http.Redirect(w, r, "/tag/v1.2.3", http.StatusFound)
			return
		}
		if r.URL.Path == "/tag/v1.2.3" {
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	tag, available, err := Check(context.Background(), server.Client(), server.URL, "1.2.2")
	if err != nil || tag != "v1.2.3" || !available {
		t.Fatalf("Check = %q, %v, %v", tag, available, err)
	}
	if _, available, err = Check(context.Background(), server.Client(), server.URL, "1.2.3"); err != nil || available {
		t.Fatalf("same version reported as update: %v, %v", available, err)
	}
}

func TestFetchDesktopVerifiesNamedArchive(t *testing.T) {
	data := archiveFixture(t, "cover-desktop", tar.TypeReg)
	sum := sha256.Sum256(data)
	asset := "cover-desktop_1.2.3_linux_amd64.tar.gz"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "checksums.txt"):
			fmt.Fprintf(w, "%x  %s\n", sum, asset)
		case strings.HasSuffix(r.URL.Path, asset):
			_, _ = w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	got, err := FetchDesktop(context.Background(), server.Client(), server.URL, "v1.2.3", "linux", "amd64")
	if err != nil || string(got) != "new" {
		t.Fatalf("FetchDesktop = %q, %v", got, err)
	}
	if _, err = FetchDesktop(context.Background(), server.Client(), server.URL, "v1.2.3", "darwin", "amd64"); err == nil {
		t.Fatal("unsupported desktop platform was accepted")
	}
}

func TestDownloadProgress(t *testing.T) {
	for _, known := range []bool{true, false} {
		t.Run(fmt.Sprintf("known=%t", known), func(t *testing.T) {
			resume := make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if known {
					w.Header().Set("Content-Length", "6")
				}
				fmt.Fprint(w, "abc")
				w.(http.Flusher).Flush()
				select {
				case <-resume:
				case <-r.Context().Done():
					return
				}
				fmt.Fprint(w, "def")
			}))
			defer srv.Close()
			client := srv.Client()
			client.Timeout = 5 * time.Second
			var last int64
			body, err := get(context.Background(), client, srv.URL, 6, func(n, total int64) {
				if n < last || (known && total != 6) || (!known && total != -1) {
					t.Errorf("unexpected progress %d/%d", n, total)
				}
				if n == 3 && last < 3 {
					close(resume)
				}
				last = n
			})
			if err != nil || last != 6 || string(body) != "abcdef" {
				t.Fatalf("download %q, %d: %v", body, last, err)
			}
		})
	}
}
