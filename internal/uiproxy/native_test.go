package uiproxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func response(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestNativeResponsesAccountHeaders(t *testing.T) {
	h, err := New(Options{Native: true, Protocol: "responses", URL: "https://chatgpt.com/backend-api/codex", Rules: []Rule{{Value: "private"}}})
	if err != nil {
		t.Fatal(err)
	}
	h.(*handler).client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://chatgpt.com/backend-api/codex/responses" {
			t.Fatalf("wrong account route: %s", r.URL)
		}
		if r.Header.Get("Authorization") != "Bearer account-token" || r.Header.Get("ChatGPT-Account-Id") != "account-123" || r.Header.Get("OpenAI-Beta") != "responses=experimental" || r.Header.Get("Session-Id") != "session-1" || r.Header.Get("Originator") != "codex_cli_rs" {
			t.Fatalf("missing native account headers: %v", r.Header)
		}
		if r.Header.Get("Cookie") != "" || r.Header.Get("X-Secret") != "" || strings.Contains(r.Header.Get("Authorization"), "cover_local_") {
			t.Fatal("leaked local secret header")
		}
		return response(200, `{"output_text":"private"}`), nil
	})
	r := httptest.NewRequest("POST", "/v1/responses", strings.NewReader(`{"model":"gpt-5","input":"private"}`))
	r.Header.Set("Authorization", "Bearer account-token")
	r.Header.Set("ChatGPT-Account-ID", "account-123")
	r.Header.Set("OpenAI-Beta", "responses=experimental")
	r.Header.Set("Session-Id", "session-1")
	r.Header.Set("Originator", "codex_cli_rs")
	r.Header.Set("Cookie", "do-not-forward=1")
	r.Header.Set("X-Secret", "do-not-forward")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "private") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestNativeClaudeOAuthHeadersAndTokenCount(t *testing.T) {
	h, err := New(Options{Native: true, Protocol: "messages", URL: "https://api.anthropic.com"})
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	h.(*handler).client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		seen++
		if !strings.HasSuffix(r.URL.Path, "/messages/count_tokens") {
			t.Fatalf("wrong path: %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer login-token" || r.Header.Get("Anthropic-Beta") != "oauth-2025-04-20,fine-grained-tool-streaming" || r.Header.Get("Anthropic-Version") != "2024-99-99" || r.Header.Get("X-Claude-Code-Session-Id") != "session" {
			t.Fatalf("missing Claude account headers: %v", r.Header)
		}
		return response(200, `{"input_tokens":12}`), nil
	})
	r := httptest.NewRequest("POST", "/v1/messages/count_tokens", strings.NewReader(`{"model":"claude","messages":[{"role":"user","content":"private"}]}`))
	r.Header.Set("Authorization", "Bearer login-token")
	r.Header.Set("Anthropic-Beta", "oauth-2025-04-20,fine-grained-tool-streaming")
	r.Header.Set("Anthropic-Version", "2024-99-99")
	r.Header.Set("X-Claude-Code-Session-Id", "session")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || seen != 1 {
		t.Fatal(w.Code, w.Body.String(), seen)
	}
}
