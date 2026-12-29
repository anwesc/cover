package uiproxy

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/DavidCarliez/cover/internal/ocrbundle"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var busyOCR = make(chan struct{}, 1)
var errBadImage = errors.New("unsafe image")

func (h *handler) protectImages(parent context.Context, body []byte) ([]byte, error) {
	var root map[string]any
	d := json.NewDecoder(bytes.NewReader(body))
	d.UseNumber()
	if d.Decode(&root) != nil {
		return nil, errBadImage
	}
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	count, total := 0, 0
	var walk func(any, int) error
	walk = func(v any, depth int) error {
		if depth > 128 {
			return errBadImage
		}
		switch x := v.(type) {
		case []any:
			for _, a := range x {
				if err := walk(a, depth+1); err != nil {
					return err
				}
			}
		case string:
			if hasMedia(x) || strings.Contains(strings.ToLower(x), "data:image/") {
				return errBadImage
			}
		case map[string]any:
			typ, _ := x["type"].(string)
			if typ == "image_url" || typ == "input_image" || typ == "image" {
				count++
				if count > 8 {
					return errBadImage
				}
				target := x
				field := "image_url"
				mime, data := "", ""
				for k, val := range x {
					if k == "type" || k == "source" && typ == "image" || k == "image_url" && typ != "image" {
						continue
					}
					if k != "detail" || !validDetail(val) {
						return errBadImage
					}
				}
				switch typ {
				case "image":
					if h.o.Protocol != "messages" {
						return errBadImage
					}
					target, _ = x["source"].(map[string]any)
					if len(target) != 3 || target["type"] != "base64" {
						return errBadImage
					}
					field = "data"
					data, _ = target[field].(string)
					mime, _ = target["media_type"].(string)
				case "image_url":
					if h.o.Protocol != "chat" {
						return errBadImage
					}
					target, _ = x["image_url"].(map[string]any)
					field = "url"
					for k, val := range target {
						if k != "url" && (k != "detail" || !validDetail(val)) {
							return errBadImage
						}
					}
				case "input_image":
					if h.o.Protocol != "responses" {
						return errBadImage
					}
				}
				if typ != "image" {
					s, _ := target[field].(string)
					head, payload, ok := strings.Cut(s, ";base64,")
					if !ok || !strings.HasPrefix(head, "data:") {
						return errBadImage
					}
					mime = strings.TrimPrefix(head, "data:")
					data = payload
				}
				if (mime != "image/png" && mime != "image/jpeg") || len(data) == 0 || len(data) > 16<<20 {
					return errBadImage
				}
				result, err := h.ocr(ctx, mime, data)
				if err != nil {
					return errBadImage
				}
				total += len(result)
				if total > 64<<20 {
					return errBadImage
				}
				if typ == "image" {
					target["media_type"] = "image/png"
					target[field] = result
				} else {
					target[field] = "data:image/png;base64," + result
				}
				return nil
			}
			for k, a := range x {
				switch strings.ToLower(k) {
				case "image", "image_url", "input_image", "inline_data", "inlinedata", "file_id", "file_data", "file_url", "attachments", "video_url", "input_audio", "b64_json":
					return errBadImage
				case "type":
					if hasMedia(map[string]any{"type": a}) {
						return errBadImage
					}
				}
				if err := walk(a, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(root, 0); err != nil {
		return nil, err
	}
	if count == 0 {
		return body, nil
	}
	b, err := json.Marshal(root)
	if len(b) > 64<<20 {
		return nil, errBadImage
	}
	return b, err
}
func validDetail(v any) bool { return v == "auto" || v == "low" || v == "high" || v == "original" }

// Isolate OCR per image. Only pass pixels and match flags over pipes, never provider credentials.
func (h *handler) ocr(ctx context.Context, mime, data string) (string, error) {
	cmd, err := h.ocrCommand(ctx)
	if err != nil {
		return "", errBadImage
	}
	return h.exchange(ctx, cmd, mime, data)
}

func (h *handler) ocrCommand(ctx context.Context) (*exec.Cmd, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, errBadImage
	}
	dir := ocrbundle.Dir(exe)
	name := "cover-ocr"
	if filepath.Separator != '/' {
		name += ".exe"
	}
	cmd := exec.CommandContext(ctx, filepath.Join(dir, name), "--worker")
	cmd.Dir = dir
	return cmd, nil
}
func (h *handler) exchange(ctx context.Context, cmd *exec.Cmd, mime, data string) (string, error) {
	select {
	case busyOCR <- struct{}{}:
		defer func() { <-busyOCR }()
	case <-ctx.Done():
		return "", errBadImage
	}
	cmd.Env = []string{}
	for _, k := range []string{"SystemRoot", "WINDIR", "TEMP", "TMP", "USERPROFILE", "LOCALAPPDATA", "PATH", "HOME"} {
		if val := os.Getenv(k); val != "" {
			cmd.Env = append(cmd.Env, k+"="+val)
		}
	}
	in, e := cmd.StdinPipe()
	if e != nil {
		return "", errBadImage
	}
	defer in.Close()
	out, e := cmd.StdoutPipe()
	if e != nil {
		return "", errBadImage
	}
	defer out.Close()
	if cmd.Start() != nil {
		return "", errBadImage
	}
	defer func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	enc := json.NewEncoder(in)
	dec := json.NewDecoder(io.LimitReader(out, 18<<20))
	var lines []string
	if enc.Encode([]string{mime, data}) != nil || dec.Decode(&lines) != nil || len(lines) == 0 || len(lines) > 2048 {
		return "", errBadImage
	}
	hits := make([]bool, len(lines))
	for i, s := range lines {
		if len(s) > 8192 || ctx.Err() != nil {
			return "", errBadImage
		}
		hits[i] = len(h.detector.Detect(s)) > 0
	}
	if enc.Encode(hits) != nil {
		return "", errBadImage
	}
	in.Close()
	var result string
	if dec.Decode(&result) != nil || len(result) > 16<<20 {
		return "", errBadImage
	}
	out.Close()
	if cmd.Wait() != nil || ctx.Err() != nil {
		return "", errBadImage
	}
	raw, e := base64.StdEncoding.DecodeString(result)
	if e != nil {
		return "", errBadImage
	}
	cfg, e := png.DecodeConfig(bytes.NewReader(raw))
	if e != nil || int64(cfg.Width)*int64(cfg.Height) > 16000000 {
		return "", errBadImage
	}
	if _, e = png.Decode(bytes.NewReader(raw)); e != nil {
		return "", errBadImage
	}
	return result, nil
}
