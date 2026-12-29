package main

import (
	"encoding/json"
	"fmt"
	"github.com/DavidCarliez/cover/internal/redact/detectors"
	ort "github.com/yalue/onnxruntime_go"
	"image"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"math"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func model(p string) *ort.DynamicAdvancedSession {
	in, out, e := ort.GetInputOutputInfo(p)
	check(e)
	fmt.Fprintln(os.Stderr, in, out)
	opt, e := ort.NewSessionOptions()
	check(e)
	defer opt.Destroy()
	check(opt.SetIntraOpNumThreads(4))
	m, e := ort.NewDynamicAdvancedSession(p, []string{in[0].Name}, []string{out[0].Name}, opt)
	check(e)
	return m
}
func infer(m *ort.DynamicAdvancedSession, im image.Image, b image.Rectangle, w, h int, det bool) ([]float32, ort.Shape) {
	n := w * h
	f := make([]float32, 3*n)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, bl, _ := im.At(b.Min.X+x*b.Dx()/w, b.Min.Y+y*b.Dy()/h).RGBA()
			for c, v := range []uint32{bl, g, r} {
				a := float32(v) / 65535
				if det {
					a = (a - []float32{.485, .456, .406}[c]) / []float32{.229, .224, .225}[c]
				} else {
					a = 2*a - 1
				}
				f[c*n+y*w+x] = a
			}
		}
	}
	t, e := ort.NewTensor(ort.NewShape(1, 3, int64(h), int64(w)), f)
	check(e)
	defer t.Destroy()
	o := []ort.Value{nil}
	check(m.Run([]ort.Value{t}, o))
	defer o[0].Destroy()
	return append([]float32{}, o[0].(*ort.Tensor[float32]).GetData()...), o[0].GetShape()
}

type Row struct {
	Box        image.Rectangle
	Text       string
	Confidence float32
}

func scan(path string, det, rec *ort.DynamicAdvancedSession, dict []string) ([]Row, image.Image) {
	file, e := os.Open(path)
	check(e)
	defer file.Close()
	im, _, e := image.Decode(file)
	check(e)
	return scanImage(im, det, rec, dict), im
}
func scanImage(im image.Image, det, rec *ort.DynamicAdvancedSession, dict []string) []Row {
	b := im.Bounds()
	w, h := b.Dx(), b.Dy()
	W, H := max(32, (w+16)/32*32), max(32, (h+16)/32*32)
	a, sh := infer(det, im, b, W, H, true)
	if len(a) != W*H {
		panic(sh)
	}
	rows := []Row{}
	for i, v := range a {
		if v < .3 {
			continue
		}
		q := []int{i}
		a[i] = 0
		box := image.Rectangle{}
		for j := 0; j < len(q); j++ {
			p := q[j]
			x, y := p%W, p/W
			box = box.Union(image.Rect(x, y, x+1, y+1))
			for _, k := range []int{p - 1, p + 1, p - W, p + W} {
				if k >= 0 && k < len(a) && a[k] >= .3 && math.Abs(float64(k%W-x)) <= 1 {
					a[k] = 0
					q = append(q, k)
				}
			}
		}
		if len(q) < 12 || box.Dy() < 3 {
			continue
		}
		box = box.Inset(-max(2, box.Dy()*3/4))
		crop := image.Rect(box.Min.X*w/W, box.Min.Y*h/H, box.Max.X*w/W, box.Max.Y*h/H).Intersect(b)
		if crop.Empty() {
			continue
		}
		row := recognize(im, crop, rec, dict)
		if row.Text != "" {
			rows = append(rows, row)
		}
	}
	return rows
}
func main() {
	exe, e := os.Executable()
	check(e)
	dir := filepath.Dir(exe)
	lib := map[string]string{"windows": "onnxruntime.dll", "linux": "libonnxruntime.so", "darwin": "libonnxruntime.dylib"}[runtime.GOOS]
	ort.SetSharedLibraryPath(filepath.Join(dir, lib))
	start := time.Now()
	check(ort.InitializeEnvironment())
	defer ort.DestroyEnvironment()
	det := model(filepath.Join(dir, "det.onnx"))
	defer det.Destroy()
	rec := model(filepath.Join(dir, "rec.onnx"))
	defer rec.Destroy()
	raw, e := os.ReadFile(filepath.Join(dir, "chars.json"))
	check(e)
	var dict []string
	check(json.Unmarshal(raw, &dict))
	if len(os.Args) == 2 && os.Args[1] == "--worker" {
		serve(det, rec, dict)
		return
	}
	fmt.Fprintln(os.Stderr, "init", time.Since(start))
	check(os.MkdirAll(filepath.Join(dir, "masked"), 0700))
	for _, p := range os.Args[1:] {
		t := time.Now()
		rows, im := scan(p, det, rec, dict)
		if os.Getenv("PROBE_TEXT") == "1" {
			check(json.NewEncoder(os.Stdout).Encode(rows))
		}
		mask(im, rows, rec, dict, filepath.Join(dir, "masked", filepath.Base(p)+".png"))
		fmt.Fprintln(os.Stderr, filepath.Base(p), len(rows), time.Since(t))
	}
}

var ip = regexp.MustCompile(`\b[0-9]{1,3}(?:\.[0-9]{1,3}){3}\b`)
var key = regexp.MustCompile(`(?i)sk[-_][a-z0-9_-]{8,}`)
var continuation = regexp.MustCompile(`^[A-Za-z0-9_-]{8,}$`)

func mask(im image.Image, rows []Row, rec *ort.DynamicAdvancedSession, dict []string, path string) {
	d, e := detectors.NewRegexDetector(detectors.BuiltinCategories(), nil)
	check(e)
	b := im.Bounds()
	dst := image.NewRGBA(b)
	draw.Draw(dst, b, im, b.Min, draw.Src)

	regions := keyRegions(rows)
	for idx, r := range rows {
		s := strings.Join(strings.Fields(r.Text), "")
		hit := len(d.Detect(r.Text)) > 0
		for _, a := range ip.FindAllString(s, -1) {
			addr, e := netip.ParseAddr(a)
			if e == nil && addr.IsPrivate() {
				hit = true
			}
		}
		if regions[idx] || hit || privateHost(s) {
			draw.Draw(dst, narrow(im, r, rec, dict), image.Black, image.Point{}, draw.Src)
		}
	}
	f, e := os.Create(path)
	check(e)
	check(png.Encode(f, dst))
	check(f.Close())
}

func recognize(im image.Image, crop image.Rectangle, rec *ort.DynamicAdvancedSession, dict []string) Row {
	z, s := infer(rec, im, crop, max(16, 48*crop.Dx()/crop.Dy()), 48, false)
	n := int(s[len(s)-1])
	if n != len(dict)+1 && n != len(dict)+2 {
		panic(fmt.Sprint(s, len(dict)))
	}
	prev, count := 0, 0
	row := Row{Box: crop}
	for j := 0; j < len(z); j += n {
		k := 0
		for l := 1; l < n; l++ {
			if z[j+l] > z[j+k] {
				k = l
			}
		}
		if k > 0 && k != prev {
			if k > len(dict) {
				row.Text += " "
			} else {
				row.Text += dict[k-1]
			}
			count++
			row.Confidence += z[j+k]
		}
		prev = k
	}
	if count > 0 {
		row.Confidence /= float32(count)
	}
	return row
}
