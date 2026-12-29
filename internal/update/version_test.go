package update

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v0.4.0", "0.3.0", true},
		{"v0.3.1", "0.3.0", true},
		{"v1.0.0", "0.99.99", true},
		{"v0.3.0", "0.3.0", false},
		{"v0.2.9", "0.3.0", false},
		{"v0.3.1", "dev", false},
		{"v0.4.14-rc.3", "0.4.14-rc.2", true},
		{"v0.4.14-rc.10", "v0.4.14-rc.9", true},
		{"v0.4.14-rc.2", "0.4.14-rc.3", false},
		{"v0.4.14", "0.4.14-rc.3", true},
		{"v0.4.14-rc.3", "0.4.14", false},
		{"v0.4.14-rc.3+build2", "0.4.14-rc.3+build1", false},
	}
	for _, c := range cases {
		got, err := Newer(c.latest, c.current)
		if err != nil || got != c.want {
			t.Fatalf("Newer(%q, %q) = %v, %v; want %v", c.latest, c.current, got, err, c.want)
		}
	}
	for _, bad := range []string{"latest", "v1.2", "v1.2.3.4"} {
		if _, err := Newer(bad, "0.3.0"); err == nil {
			t.Fatalf("accepted invalid version %q", bad)
		}
	}
}
func TestCheckChannelPrerelease(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/acme/cover/releases" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		fmt.Fprint(w, `[{"tag_name":"v9.9.9","draft":true},{"tag_name":"ocr-1.0.0"},{"tag_name":"v0.5.0-beta.1","draft":false}]`)
	}))
	defer server.Close()
	old := githubReleaseAPI
	githubReleaseAPI = server.URL
	defer func() { githubReleaseAPI = old }()
	if _, ok, err := CheckChannel(context.Background(), server.Client(), "https://github.com/acme/cover/releases", "0.5.0-beta.0", "prerelease"); err != nil || !ok {
		t.Fatalf("same-base prerelease not detected: %v", err)
	}
	tag, available, err := CheckChannel(context.Background(), server.Client(), "https://github.com/acme/cover/releases", "0.4.0", "prerelease")
	if err != nil || tag != "v0.5.0-beta.1" || !available {
		t.Fatalf("CheckChannel = %q, %v, %v", tag, available, err)
	}
	if _, _, err = CheckChannel(context.Background(), server.Client(), "https://github.com/acme/cover/releases", "0.4.0", "nightly"); err == nil {
		t.Fatal("unknown channel accepted")
	}
}
