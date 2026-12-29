package uiproxy

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestImagePolicyDenied(t *testing.T) {
	var n atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{}`))
	}))
	defer s.Close()
	h, e := New(Options{Protocol: "responses", URL: s.URL, Token: "local", Model: "m", RedactImages: true})
	if e != nil {
		t.Fatal(e)
	}
	for _, input := range []string{`{"type":"input_image","image_url":"https://example.com/a"}`, `{"type":"input_image","image_url":"data:image/png;base64,AAAA"}`, `{"type":"input_image","file_id":"abc"}`, `{"type":"input_file"}`, `{"type":"input_text","text":"hi"}`} {
		req := httptest.NewRequest("POST", "/v1/responses", strings.NewReader(`{"input":[`+input+`]}`))
		req.Header.Set("Authorization", "Bearer local")
		rw := httptest.NewRecorder()
		h.ServeHTTP(rw, req)
		if strings.Contains(input, "input_text") {
			if n.Load() != 1 || rw.Code != 200 {
				t.Fatal(rw.Code, n.Load())
			}
		} else if n.Load() != 0 || rw.Code != 403 {
			t.Fatal(rw.Code, n.Load())
		}
	}
}
func TestLocalOCRForward(t *testing.T) {
	path := os.Getenv("COVER_TEST_IMAGE")
	if path == "" {
		t.Skip("set COVER_TEST_IMAGE to synthetic code-24 fixture")
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	data := base64.StdEncoding.EncodeToString(raw)
	url := "data:image/png;base64," + data
	for _, tc := range []struct{ protocol, path, body string }{
		{"responses", "/v1/responses", `{"input":[{"type":"input_image","image_url":"` + url + `"}]}`},
		{"chat", "/v1/chat/completions", `{"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"` + url + `"}}]}]}`},
		{"messages", "/v1/messages", `{"messages":[{"role":"user","content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + data + `"}}]}]}`},
	} {
		t.Run(tc.protocol, func(t *testing.T) {
			var ok atomic.Bool
			var calls atomic.Int32
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				var body json.RawMessage
				if json.NewDecoder(r.Body).Decode(&body) != nil || bytes.Contains(body, []byte(data)) {
					t.Error("unmodified")
					return
				}
				for _, v := range strings.Split(string(body), `"`) {
					buf, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(v, "data:image/png;base64,"))
					if err != nil {
						continue
					}
					im, err := png.Decode(bytes.NewReader(buf))
					if err != nil {
						continue
					}
					red, g, b, _ := im.At(65, 191).RGBA()
					ok.Store(red|g|b == 0)
				}
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`{}`))
			}))
			defer s.Close()
			h, e := New(Options{Protocol: tc.protocol, URL: s.URL, Token: "local", Model: "m", RedactImages: true, Rules: []Rule{{Value: "ready"}}})
			if e != nil {
				t.Fatal(e)
			}
			req := httptest.NewRequest("POST", tc.path, strings.NewReader(tc.body))
			req.Header.Set("Authorization", "Bearer local")
			rw := httptest.NewRecorder()
			h.ServeHTTP(rw, req)
			if !ok.Load() || rw.Code != 200 {
				t.Fatal(rw.Code, rw.Body.String())
			}
			if tc.protocol == "responses" {
				ok.Store(false)
				req = httptest.NewRequest("POST", tc.path, strings.NewReader(strings.TrimSuffix(tc.body, `]}`)+`,{"type":"input_image","image_url":"data:image/png;base64,AAAA"}]}`))
				req.Header.Set("Authorization", "Bearer local")
				rw = httptest.NewRecorder()
				h.ServeHTTP(rw, req)
				if rw.Code != 403 || ok.Load() || calls.Load() != 1 {
					t.Fatal("invalid second image not blocked")
				}
			}
		})
	}
}
