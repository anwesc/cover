package main

import (
	"image"
	"regexp"
	"strings"
)

var seed = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])sk[-_‐‑–—]([a-z0-9_-]*)`)
var piece = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Keep word boundaries: collapsing prose makes ordinary sentences look like keys.
func keyRegions(rows []Row) map[int]bool {
	hits := map[int]bool{}
	for i, r := range rows {
		m := seed.FindStringSubmatch(strings.TrimSpace(r.Text))
		if m == nil {
			continue
		}
		n := len(m[1])
		if n >= 16 {
			hits[i] = true
		}
		if !strings.HasSuffix(strings.TrimSpace(r.Text), m[0]) {
			continue
		}
		prev := r.Box
		chain := []int{i}
		for len(chain) < 4 {
			j := below(rows, prev, r.Box)
			if j < 0 {
				break
			}
			word := strings.TrimSpace(rows[j].Text)
			if !piece.MatchString(word) {
				break
			}
			chain = append(chain, j)
			n += len(word)
			prev = rows[j].Box
			if n >= 20 {
				for _, id := range chain {
					hits[id] = true
				}
				break
			}
		}
	}
	return hits
}
func below(rows []Row, b, origin image.Rectangle) int {
	best := -1
	for j, r := range rows {
		a := r.Box
		if a.Min.Y <= b.Min.Y+b.Dy()/2 || a.Min.Y-b.Max.Y > max(28, 2*b.Dy()) || abs(a.Min.X-origin.Min.X) > max(24, origin.Dy()) {
			continue
		}
		if best < 0 || a.Min.Y < rows[best].Box.Min.Y {
			best = j
		}
	}
	return best
}
