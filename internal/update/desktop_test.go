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
