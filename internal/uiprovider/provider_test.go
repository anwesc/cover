package uiprovider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestEndpoints(t *testing.T) {
	for _, tc := range []struct {
		base, proto string
		native, ok  bool
	}{
		{"https://api.openai.com/v1/", "responses", true, true},
		{"https://chatgpt.com/backend-api/codex/", "responses", true, true},
		{"https://chatgpt.com/backend-api/codex/other", "responses", true, false},
		{"https://chatgpt.com/backend-api/codex", "messages", true, false},
		{"https://api.anthropic.com", "messages", true, true},
		{"https://api.openai.com/v1", "chat", true, false},
		{"https://api.openai.com.example/v1", "responses", true, false},
		{"https://api.anthropic.com/proxy", "messages", true, false},
		{"http://remote.example", "chat", false, false},
		{"http://localhost.example", "chat", false, false},
		{"http://localhost:8080/v1", "chat", false, true},
		{"http://[::1]:9000", "messages", false, true},
		{"https://secret@remote.example", "chat", false, false},
		{"https://remote.example?key=secret", "chat", false, false},
		{"https://remote.example#secret", "chat", false, false},
		{"https://remote.example", "invalid", false, false},
	} {
		err := Validate(Provider{ID: "test", Name: "Test", URL: tc.base, Protocol: tc.proto, Native: tc.native})
		if (err == nil) != tc.ok || err != nil && strings.Contains(err.Error(), "secret") {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}

func TestModels(t *testing.T) {
	for _, tc := range []struct{ protocol, base, path string }{
		{"messages", "/api/", "/api/v1/models"}, {"messages", "/v1", "/v1/models"}, {"chat", "/api/v1/", "/api/v1/models"}, {"responses", "/v1", "/v1/models"},
	} {
		t.Run(tc.protocol, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != tc.path {
					t.Errorf("wrong request %s %s", r.Method, r.URL.Path)
				}
				auth, api := r.Header.Get("Authorization"), r.Header.Get("x-api-key")
				if tc.protocol == "messages" {
					if api != "fake-key" || auth != "" || r.Header.Get("anthropic-version") != "2023-06-01" {
						t.Error("wrong messages authentication")
					}
				} else if api != "" || auth != "Bearer fake-key" {
					t.Error("wrong OpenAI authentication")
				}
				fmt.Fprint(w, `{"data":[{"id":"b"},{"id":"b"},{"id":"a"},{"id":"echo-fake-key"},{}]}`)
			}))
			defer srv.Close()
			got, err := Models(context.Background(), Provider{Protocol: tc.protocol, URL: srv.URL + tc.base}, "fake-key")
			if err != nil || !slices.Equal(got, []string{"b", "a"}) {
				t.Fatal(got, err)
			}
		})
	}
}

func TestNoRedirectOrErrorLeak(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect/models":
			http.Redirect(w, r, "/fake-key", http.StatusFound)
		case "/error/models":
			http.Error(w, "fake-key", http.StatusForbidden)
		case "/invalid/models":
			fmt.Fprint(w, "fake-key")
		default:
			t.Error("followed redirect")
		}
	}))
	defer srv.Close()
	for _, path := range []string{"/redirect", "/error", "/invalid"} {
		_, err := Models(context.Background(), Provider{Protocol: "chat", URL: srv.URL + path}, "fake-key")
		if err == nil || strings.Contains(err.Error(), "fake-key") {
			t.Fatal(err)
		}
	}
}

func TestInvalidCredentialsRejectedBeforeStorage(t *testing.T) {
	if Store("../x", "fake") == nil || Store("test", "") == nil || Delete("") == nil {
		t.Fatal("invalid input accepted")
	}
	if _, err := Load("--"); err == nil {
		t.Fatal("invalid ID accepted")
	}
}
