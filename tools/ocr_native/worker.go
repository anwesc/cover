package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	ort "github.com/yalue/onnxruntime_go"
	"image"
	"image/draw"
	"image/png"
	"io"
	"os"
	"strings"
)

// Same two-phase pipe protocol as Python. Never write the image to disk.
func serve(det, rec *ort.DynamicAdvancedSession, dict []string) {
	dec := json.NewDecoder(io.LimitReader(os.Stdin, 17<<20))
	enc := json.NewEncoder(os.Stdout)
	var req []string
	check(dec.Decode(&req))
	if len(req) != 2 {
		os.Exit(2)
	}
	data, e := base64.StdEncoding.DecodeString(req[1])
	check(e)
	cfg, fmtName, e := image.DecodeConfig(bytes.NewReader(data))
	check(e)
	if req[0] != "image/"+fmtName || (fmtName != "png" && fmtName != "jpeg") || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 4200000 {
		os.Exit(2)
	}
	if fmtName == "png" && bytes.Contains(data, []byte("acTL")) || fmtName == "jpeg" && bytes.Contains(data, []byte("Exif\x00\x00")) {
		os.Exit(2)
	}
	src, _, e := image.Decode(bytes.NewReader(data))
	check(e)
	im := image.NewRGBA(src.Bounds())
	draw.Draw(im, im.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(im, im.Bounds(), src, image.Point{}, draw.Over)
	rows := scanImage(im, det, rec, dict)
	if len(rows) == 0 || len(rows) > 2048 {
		os.Exit(2)
	}
	lines := make([]string, len(rows))
	for i, r := range rows {
		if strings.TrimSpace(r.Text) == "" {
			os.Exit(2)
		}
		lines[i] = r.Text
	}
	check(enc.Encode(lines))
	var hits []bool
	check(dec.Decode(&hits))
	if len(hits) != len(rows) {
		os.Exit(2)
	}
	keys := keyRegions(rows)
	for i, r := range rows {
		// A custom rule may match the label itself. Do not expose any part of that box.
		if hits[i] || keys[i] || privateHost(r.Text) {
			draw.Draw(im, r.Box.Inset(-4), image.Black, image.Point{}, draw.Src)
		}
	}
	var buf bytes.Buffer
	check(png.Encode(&buf, im))
	check(enc.Encode(base64.StdEncoding.EncodeToString(buf.Bytes())))
}
