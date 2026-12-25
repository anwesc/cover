package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// githubReleaseAPI is a variable so tests can point it at a local server.
var githubReleaseAPI = "https://api.github.com"

var releaseVersion = regexp.MustCompile(`^v?([0-9]+)\.([0-9]+)\.([0-9]+)(?:[-+].*)?$`)

func parseReleaseVersion(value string) ([3]int, error) {
	var out [3]int
	m := releaseVersion.FindStringSubmatch(value)
	if m == nil {
		return out, fmt.Errorf("invalid release version %q", value)
	}
	for i := range out {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return out, fmt.Errorf("invalid release version %q", value)
		}
		out[i] = n
	}
	return out, nil
}

// Newer reports whether latest is a newer release than current. Development
// builds never report an update, so local builds can never overwrite themselves.
func Newer(latest, current string) (bool, error) {
	if current == "dev" {
		return false, nil
	}
	a, err := parseReleaseVersion(latest)
	if err != nil {
		return false, err
	}
	b, err := parseReleaseVersion(current)
	if err != nil {
		return false, err
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i], nil
		}
	}
	return false, nil
}

// LatestPrerelease asks GitHub for the newest non-draft release, including a
// prerelease. Only GitHub release pages can use the prerelease channel.
func LatestPrerelease(ctx context.Context, client *http.Client, base string) (string, error) {
	u, err := url.Parse(base)
	if err != nil || u.Hostname() != "github.com" {
		return "", fmt.Errorf("pre-release channel requires a GitHub release source")
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", fmt.Errorf("invalid GitHub release source")
	}
	api := githubReleaseAPI + "/repos/" + parts[0] + "/" + parts[1] + "/releases?per_page=20"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, api, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("release channel lookup returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20+1))
	if err != nil || len(data) > 1<<20 {
		return "", fmt.Errorf("invalid release channel response")
	}
	var releases []struct {
		TagName string `json:"tag_name"`
		Draft   bool   `json:"draft"`
	}
	if json.Unmarshal(data, &releases) != nil {
		return "", fmt.Errorf("invalid release channel response")
	}
	for _, release := range releases {
		if !release.Draft && tagPattern.MatchString(release.TagName) {
			return release.TagName, nil
		}
	}
	return "", fmt.Errorf("no published release found")
}

// Check resolves the latest published release and compares it with current.
func Check(ctx context.Context, client *http.Client, base, current string) (string, bool, error) {
	return CheckChannel(ctx, client, base, current, "stable")
}

// CheckChannel is Check with the optional prerelease channel. Channel values
// other than "stable" and "prerelease" are rejected.
func CheckChannel(ctx context.Context, client *http.Client, base, current, channel string) (string, bool, error) {
	if current == "dev" {
		return "", false, nil
	}
	var tag string
	var err error
	switch channel {
	case "", "stable":
		tag, err = Latest(ctx, client, base)
	case "prerelease":
		tag, err = LatestPrerelease(ctx, client, base)
	default:
		return "", false, fmt.Errorf("unknown update channel %q", channel)
	}
	if err != nil {
		return "", false, err
	}
	newer, err := Newer(tag, current)
	if err != nil {
		return "", false, err
	}
	return tag, newer, nil
}
