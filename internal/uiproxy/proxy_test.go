package uiproxy

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func request(h http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Cookie", "local=cookie")
	r.Header.Set("X-Forwarded-For", "local")
	r.Header.Set("X-Secret", "private")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestPreview(t *testing.T) {
	got, err := Test([]Rule{{Value: "a.b", IgnoreCase: true}, {Value: `XYZ[0-9]+`, Regex: true}}, "A.B axb XYZ123 bob@example.org")
	if err != nil || !strings.Contains(got, "axb") || strings.Contains(got, "A.B") || strings.Contains(got, "XYZ123") || strings.Contains(got, "bob@example.org") {
		t.Fatalf("preview %q: %v", got, err)
	}
	if _, err := Test([]Rule{{Value: "[private", Regex: true}}, ""); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("invalid regex must fail privately")
	}
}

func TestRoutes(t *testing.T) {
	for _, tc := range []struct{ protocol, path, base string }{
		{"chat", "/v1/chat/completions", "/v1"}, {"responses", "/v1/responses", "/v1"}, {"messages", "/v1/messages", ""}, {"messages", "/v1/messages", "/v1"},
	} {
		t.Run(tc.protocol, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tc.path || r.Method != "POST" {
					t.Error("wrong route")
				}
				a, k := r.Header.Get("Authorization"), r.Header.Get("X-Api-Key")
				if tc.protocol == "messages" {
					if a != "" || k != "upstream" {
						t.Error("bad messages auth")
					}
				} else if a != "Bearer upstream" || k != "" {
					t.Error("bad OpenAI auth")
				}
				for _, key := range []string{"Cookie", "X-Forwarded-For", "X-Secret"} {
					if r.Header.Get(key) != "" {
						t.Error("forwarded", key)
					}
				}
				raw, _ := io.ReadAll(r.Body)
				var data map[string]string
				if json.Unmarshal(raw, &data) != nil || data["model"] != "fixed" || data["input"] == "" || strings.Contains(string(raw), "sensitive") {
					t.Error("model or privacy failure")
				}
				w.Header().Set("Set-Cookie", "upstream=true")
				if tc.protocol == "responses" {
					w.Header()["Content-Type"] = nil // compatible upstream omits SSE media type
					fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", raw)
				} else {
					_, _ = w.Write(raw)
				}
			}))
			defer s.Close()
			hits := 0
			h, err := New(Options{URL: s.URL + tc.base + "/", Protocol: tc.protocol, Model: "fixed", Token: "local", Key: "upstream", Rules: []Rule{{Value: "sensitive"}}, Hit: func() { hits++ }})
			if err != nil {
				t.Fatal(err)
			}
			w := request(h, "POST", tc.path, `{"input":"sensitive","model":"other"}`, "local")
			if hits != 1 || w.Code != 200 || !strings.Contains(w.Body.String(), "sensitive") || w.Header().Get("Set-Cookie") != "" {
				t.Fatalf("unexpected response %d %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestLocalOnly(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/responses" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected forward")
		}
		http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
	}))
	defer s.Close()
	hits := 0
	h, err := New(Options{URL: s.URL, Protocol: "responses", Model: "fixed", Token: "local", Strict: true, Hit: func() { hits++ }})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path, body, token string
		code                      int
	}{
		{"GET", "/v1/models", "", "local", 200}, {"GET", "/v1/models", "", "wrong", 401},
		{"POST", "/v1/messages", "{}", "local", 404}, {"POST", "/v1/responses?key=foo", "{}", "local", 404},
		{"POST", "/v1/responses", "{}", "wrong", 401}, {"POST", "/v1/responses", "{}{}", "local", 400},
		{"POST", "/v1/responses", `{"input":[{"type":"input_image"}]}`, "local", 403},
		{"POST", "/v1/responses", `{"input":[{"type":"document"}]}`, "local", 403},
		{"POST", "/v1/responses", `{"input":[{"type":"input_audio"}]}`, "local", 403},
	} {
		if w := request(h, tc.method, tc.path, tc.body, tc.token); w.Code != tc.code || hits != 0 {
			t.Errorf("%+v: %d", tc, w.Code)
		}
	}
	if w := request(h, "POST", "/v1/responses", "{}", "local"); w.Code != 502 || hits != 0 || w.Header().Get("Location") != "" {
		t.Fatal("redirect not blocked")
	}
}

func TestNative(t *testing.T) {
	for _, o := range []Options{{Protocol: "chat", URL: "https://api.openai.com/v1"}, {Protocol: "responses", URL: "https://example.org/v1"}, {Protocol: "messages", URL: "http://api.anthropic.com"}} {
		o.Native = true
		if _, err := New(o); err == nil {
			t.Error("allowed non-official native target")
		}
	}
	h, err := New(Options{Native: true, Protocol: "messages", URL: "https://api.anthropic.com/"})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/v1/messages", nil)
	r.Header.Set("X-Api-Key", "cover_local_test")
	out := make(http.Header)
	if h.(*handler).authorize(r, out) {
		t.Fatal("local token passed through")
	}
	r.Header.Set("X-Api-Key", "native")
	if !h.(*handler).authorize(r, out) || out.Get("X-Api-Key") != "native" {
		t.Fatal("native key rejected")
	}
}

func TestDropVerbosityOption(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{false: "off", true: "on"}[enabled], func(t *testing.T) {
			got := make(chan map[string]any, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				if json.NewDecoder(r.Body).Decode(&body) != nil {
					t.Error("invalid request body")
				}
				got <- body
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"ok":true}`))
			}))
			h, err := New(Options{URL: server.URL, Protocol: "responses", Model: "fixed", Token: "local", Key: "upstream", DropVerbosity: enabled})
			if err != nil {
				server.Close()
				t.Fatal(err)
			}
			w := request(h, "POST", "/v1/responses", `{"input":"hi","text":{"verbosity":"medium","format":{"type":"json_schema"}}}`, "local")
			server.Close()
			if w.Code != 200 {
				t.Fatalf("status %d", w.Code)
			}
			body := <-got
			text, ok := body["text"].(map[string]any)
			if !ok || text["format"] == nil {
				t.Fatalf("text.format was not preserved: %+v", body)
			}
			_, has := text["verbosity"]
			if has != !enabled {
				t.Fatalf("verbosity present = %v, enabled = %v", has, enabled)
			}
		})
	}
}

func TestForwardsClientUserAgent(t *testing.T) {
	for _, tc := range []struct{ protocol, path, base string }{
		{"chat", "/v1/chat/completions", "/v1"},
		{"responses", "/v1/responses", "/v1"},
		{"messages", "/v1/messages", ""},
	} {
		t.Run(tc.protocol, func(t *testing.T) {
			want := "deepseek-harness/0.3.0 (+https://github.com/deepseek-ai/deepseek-harness) dsh-profile/desktop"
			var got []string
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = append([]string(nil), r.Header.Values("User-Agent")...)
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"ok":true}`))
			}))
			defer s.Close()
			h, err := New(Options{URL: s.URL + tc.base + "/", Protocol: tc.protocol, Model: "fixed", Token: "local", Key: "upstream"})
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest("POST", tc.path, strings.NewReader(`{"input":"hi"}`))
			r.Header.Set("Authorization", "Bearer local")
			r.Header.Set("User-Agent", want)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != 200 {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
			if len(got) != 1 || got[0] != want {
				t.Fatalf("upstream User-Agent = %q, want %q", got, want)
			}
		})
	}
}

func TestCoverTokenHeader(t *testing.T) {
	for _, protocol := range []string{"chat", "responses", "messages"} {
		h, err := New(Options{URL: "https://example.org", Protocol: protocol, Model: "m", Token: "cover_local_test", Key: "upstream"})
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("POST", "/", nil)
		r.Header.Set("X-Cover-Token", "cover_local_test")
		out := make(http.Header)
		if !h.(*handler).authorize(r, out) {
			t.Fatalf("%s rejected X-Cover-Token", protocol)
		}
		if out.Get("X-Cover-Token") != "" {
			t.Fatalf("%s leaked Cover token upstream", protocol)
		}
		r.Header.Set("X-Api-Key", "")
		if !h.(*handler).authorize(r, make(http.Header)) {
			t.Fatalf("%s rejected with the blank VS Code API-key header", protocol)
		}
		r.Header.Set("Authorization", "Bearer ")
		if !h.(*handler).authorize(r, make(http.Header)) {
			t.Fatalf("%s rejected with a blank Bearer header", protocol)
		}
		r.Header.Del("X-Api-Key")
		r.Header.Del("Authorization")
		if protocol == "messages" {
			if out.Get("X-Api-Key") != "upstream" {
				t.Fatal("messages did not receive the upstream key")
			}
		} else if out.Get("Authorization") != "Bearer upstream" {
			t.Fatal("request did not receive the upstream bearer")
		}
		r.Header.Set("X-Cover-Token", "wrong")
		if h.(*handler).authorize(r, make(http.Header)) {
			t.Fatal("wrong Cover token accepted")
		}
		r.Header.Set("X-Cover-Token", "cover_local_test")
		r.Header.Set("Authorization", "Bearer cover_local_test")
		if h.(*handler).authorize(r, make(http.Header)) {
			t.Fatal("multiple credential headers accepted")
		}
	}
}
