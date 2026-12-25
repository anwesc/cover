package uiprovider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestProviderKeepsMultipleProtocols(t *testing.T) {
	p := Provider{ID: "multi", Name: "Multi", Protocols: []Endpoint{
		{Protocol: "responses", URL: "https://api.example/v1", Models: []string{"r-model"}},
		{Protocol: "chat", URL: "https://api.example/v1", Models: []string{"c-model"}},
		{Protocol: "messages", URL: "https://api.example/v1", Models: []string{"m-model"}},
	}}
	if err := Validate(p); err != nil {
		t.Fatal(err)
	}
	if got := len(p.Endpoints()); got != 3 {
		t.Fatalf("endpoints = %d", got)
	}
	dup := p
	dup.Protocols = append([]Endpoint{{Protocol: "responses", URL: "https://api.example/v1"}}, p.Protocols[0:2]...)
	if Validate(dup) == nil {
		t.Fatal("duplicate protocol accepted")
	}
	mixed := p
	mixed.Protocols = append([]Endpoint{}, p.Protocols...)
	mixed.Protocols[0] = Endpoint{Protocol: "responses", URL: "https://api.openai.com/v1", Native: true}
	if Validate(mixed) == nil {
		t.Fatal("native account pass-through accepted alongside custom protocols")
	}
}

func TestModelsUsesSelectedEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		label := "unknown"
		if r.Header.Get("x-api-key") == "key" {
			label = "m"
		} else if r.Header.Get("Authorization") == "Bearer key" {
			label = "c"
		}
		fmt.Fprintf(w, `{"data":[{"id":"%s-model"}]}`, label)
	}))
	defer server.Close()
	p := Provider{ID: "multi", Name: "Multi", Protocols: []Endpoint{
		{Protocol: "messages", URL: server.URL, Models: []string{"m"}},
		{Protocol: "chat", URL: server.URL + "/v1", Models: []string{"c"}},
	}}
	p.Protocol = "messages"
	got, err := Models(context.Background(), p, "key")
	if err != nil || !slices.Equal(got, []string{"m-model"}) {
		t.Fatalf("messages selection = %v, %v", got, err)
	}
	p.Protocol = "chat"
	got, err = Models(context.Background(), p, "key")
	if err != nil || !slices.Equal(got, []string{"c-model"}) {
		t.Fatalf("chat selection = %v, %v", got, err)
	}
}

func TestSharedURLValidation(t *testing.T) {
	shared := Provider{ID: "shared", Name: "Shared", SharedURL: true, Protocols: []Endpoint{
		{Protocol: "responses", URL: "https://api.example/v1", Models: []string{"r"}},
		{Protocol: "chat", URL: "https://api.example/v1", Models: []string{"c"}},
	}}
	if err := Validate(shared); err != nil {
		t.Fatal(err)
	}
	shared.Protocols[1].URL = "https://other.example/v1"
	if Validate(shared) == nil {
		t.Fatal("mixed URLs accepted with shared URL enabled")
	}
	shared.SharedURL = false
	if err := Validate(shared); err != nil {
		t.Fatalf("per-protocol URLs rejected after unchecking shared URL: %v", err)
	}
}

func TestSharedModelsValidation(t *testing.T) {
	shared := Provider{ID: "shared-models", Name: "Shared Models", SharedURL: true, Protocols: []Endpoint{
		{Protocol: "responses", URL: "https://api.example/v1", Models: []string{"r", "both"}},
		{Protocol: "chat", URL: "https://api.example/v1", Models: []string{"r", "both"}},
	}}
	if err := Validate(shared); err != nil {
		t.Fatalf("default shared models should be valid for matching lists: %v", err)
	}
	disabled := false
	shared.SharedModels = &disabled
	shared.Protocols[1].Models = []string{"r"}
	if err := Validate(shared); err != nil {
		t.Fatalf("explicitly unshared models rejected: %v", err)
	}
	enabled := true
	shared.SharedModels = &enabled
	if Validate(shared) == nil {
		t.Fatal("different model lists accepted with shared models enabled")
	}
	shared.Protocols[1].Models = []string{"r", "both"}
	shared.SharedURL = false
	if Validate(shared) == nil {
		t.Fatal("shared models accepted without a shared API URL")
	}
}
