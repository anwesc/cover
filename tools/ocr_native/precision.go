package main

import (
	ort "github.com/yalue/onnxruntime_go"
	"image"
	"net/netip"
	"regexp"
	"strings"
	"unicode"
)

var address = regexp.MustCompile(`(?:^|[^0-9.])((?:[0-9]{1,3}\.){3}[0-9]{1,3})(?:$|[^0-9.])`)
var hostHint = regexp.MustCompile(`(?i)(?:host|server|服务器|内网|地址|ip)[:=]?[0-9olI|]{1,3}[.,][0-9olI|.,]{4,}`)

func canonical(s string) string {
	return strings.Map(func(c rune) rune {
		if unicode.IsSpace(c) {
			return -1
		}
		if c >= '！' && c <= '～' {
			return c - 0xfee0
		}
		if c == '。' || c == '·' {
			return '.'
		}
		return unicode.ToLower(c)
	}, s)
}
func privateHost(s string) bool {
	s = canonical(s)
	for _, m := range address.FindAllStringSubmatch(s, -1) {
		if a, e := netip.ParseAddr(m[1]); e == nil && a.IsPrivate() {
			return true
		}
	}
	// If punctuation or digits are damaged, prefer masking a labelled host to leaking it.
	return hostHint.MatchString(s) && !address.MatchString(s)
}

var field = regexp.MustCompile(`^([a-z_\p{Han}]{2,24}[:=])(.{5,})$`)

func units(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r > 127 {
			n++
		}
	}
	return n
}
func narrow(im image.Image, r Row, rec *ort.DynamicAdvancedSession, dict []string) image.Rectangle {
	b := r.Box.Inset(-4).Intersect(im.Bounds())
	s := canonical(r.Text)
	parts := field.FindStringSubmatch(s)
	if parts == nil || !(key.MatchString(parts[2]) || strings.Contains(parts[2], "@") || privateHost(parts[2])) {
		return b
	}
	// Estimate a gap, then independently recognize the proposed public prefix.
	bg, _, _, _ := im.At(b.Min.X, b.Min.Y).RGBA()
	cols := []int{}
	for x := b.Min.X; x < b.Max.X; x++ {
		for y := b.Min.Y; y < b.Max.Y; y++ {
			v, _, _, _ := im.At(x, y).RGBA()
			if abs(int(v)-int(bg)) > 42*257 {
				cols = append(cols, x)
				break
			}
		}
	}
	if len(cols) < 2 {
		return b
	}
	guess := cols[0] + (cols[len(cols)-1]-cols[0])*units(parts[1])/units(s)
	best, cut := b.Dy()*4/5, 0
	for i, x := range cols[1:] {
		mid := (x + cols[i]) / 2
		if x-cols[i] >= 5 && abs(mid-guess) < best {
			best = abs(mid - guess)
			cut = mid
		}
	}
	if cut <= b.Min.X {
		return b
	}
	prefix := b
	prefix.Max.X = cut
	read := recognize(im, prefix, rec, dict)
	if read.Confidence >= .90 && canonical(read.Text) == parts[1] {
		b.Min.X = cut
	}
	return b
}
func abs(i int) int {
	if i < 0 {
		return -i
	}
	return i
}
