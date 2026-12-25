package update

import "testing"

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
