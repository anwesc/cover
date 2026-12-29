// Package ocrbundle stages immutable, release-pinned OCR generations.
package ocrbundle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Set by release builds. Each digest independently versions one raw asset.
var Repository = "anwesc/cover"
var Release, Worker, Runtime, Detection, Recognition, Dictionary string

func files() []string {
	if runtime.GOOS == "windows" {
		return []string{"cover-ocr.exe", "onnxruntime.dll", "det.onnx", "rec.onnx", "chars.json"}
	}
	return []string{"cover-ocr", "libonnxruntime.so", "det.onnx", "rec.onnx", "chars.json"}
}
func Asset(i int) string {
	prefix := "ocr-"
	if i < 2 {
		prefix += runtime.GOOS + "-" + runtime.GOARCH + "-"
	}
	return prefix + files()[i]
}
func Names() []string { return files() }
func digest(r io.Reader) string {
	h := sha256.New()
	if _, e := io.Copy(h, r); e != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}
func matches(p, want string) bool {
	f, e := os.Open(p)
	if e != nil {
		return false
	}
	defer f.Close()
	st, e := f.Stat()
	return e == nil && st.Mode().IsRegular() && st.Size() > 0 && st.Size() <= 128<<20 && digest(f) == want
}
func valid(s string) bool { _, e := hex.DecodeString(s); return e == nil && len(s) == 64 }
func current(root string) string {
	b, e := os.ReadFile(filepath.Join(root, "current"))
	if e == nil && valid(string(b)) {
		return filepath.Join(root, string(b))
	}
	return filepath.Join(root, "native")
}
func Dir(exe string) string { root := filepath.Join(filepath.Dir(exe), "ocr"); return current(root) }
func Start() {
	Run(true)
}
func syncFiles(ctx context.Context, root, url string, hashes []string, repair bool, p *transfer) error {
	if len(hashes) != 5 {
		return errors.New("invalid manifest")
	}
	for _, s := range hashes {
		if !valid(s) {
			return errors.New("invalid digest")
		}
	}
	old := current(root)
	names := files()
	reuse := make([]bool, len(names))
	for i, name := range names {
		p.File = name
		p.publish()
		path := filepath.Join(old, name)
		if st, err := os.Stat(path); err == nil && st.Mode().IsRegular() {
			p.Size += st.Size()
		}
		reuse[i] = matches(path, hashes[i])
		if reuse[i] {
			p.Verified++
		} else {
			p.Missing = append(p.Missing, name)
			p.Total += p.sizes[i]
		}
	}
	p.File = ""
	if p.Verified == len(names) || !repair {
		return nil
	}
	if err := os.MkdirAll(root, 0755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(root, ".pending-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for i, name := range names {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		dst := filepath.Join(tmp, name)
		src := filepath.Join(old, name)
		var in io.ReadCloser
		p.File = name
		if reuse[i] {
			p.Stage = "staging"
			p.publish()
			in, err = os.Open(src)
		} else {
			p.Stage = "downloading"
			p.Index++
			p.publish()
			req, e := http.NewRequestWithContext(ctx, "GET", url+Asset(i), nil)
			if e != nil {
				return e
			}
			res, e := http.DefaultClient.Do(req)
			if e != nil {
				return e
			}
			if res.StatusCode != 200 {
				res.Body.Close()
				return fmt.Errorf("%s: %d", name, res.StatusCode)
			}
			in = res.Body
		}
		if err != nil {
			return err
		}
		mode := os.FileMode(0644)
		if i == 0 {
			mode = 0755
		}
		f, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if e != nil {
			in.Close()
			return e
		}
		reader := io.LimitReader(in, (128<<20)+1)
		if !reuse[i] {
			reader = io.TeeReader(reader, p)
		}
		_, e = io.Copy(f, reader)
		in.Close()
		ce := f.Close()
		p.Stage = "verifying"
		p.publish()
		if e != nil || ce != nil || !matches(dst, hashes[i]) {
			return fmt.Errorf("invalid component %s", name)
		}
	}
	p.Stage = "activating"
	p.File = ""
	p.publish()
	id := digest(strings.NewReader(strings.Join(hashes, "") + filepath.Base(tmp)))
	dir := filepath.Join(root, id)
	if err = os.Rename(tmp, dir); err != nil {
		return err
	}
	pointer, err := os.CreateTemp(root, ".active-")
	if err != nil {
		return err
	}
	defer os.Remove(pointer.Name())
	_, err = pointer.WriteString(id)
	ce := pointer.Close()
	if err != nil {
		return err
	}
	if ce != nil {
		return ce
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := os.Rename(pointer.Name(), filepath.Join(root, "current")); err != nil {
		return err
	}
	p.Verified = len(names)
	p.Missing = nil
	p.Size = 0
	for _, name := range names {
		if st, e := os.Stat(filepath.Join(dir, name)); e == nil {
			p.Size += st.Size()
		}
	}
	return nil
}
