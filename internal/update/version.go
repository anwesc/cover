package update

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
)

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

// Check resolves the latest published release and compares it with current.
func Check(ctx context.Context, client *http.Client, base, current string) (string, bool, error) {
	if current == "dev" {
		return "", false, nil
	}
	tag, err := Latest(ctx, client, base)
	if err != nil {
		return "", false, err
	}
	newer, err := Newer(tag, current)
	if err != nil {
		return "", false, err
	}
	return tag, newer, nil
}
