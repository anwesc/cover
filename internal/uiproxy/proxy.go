// Package uiproxy binds one local inference route to one configured API.
package uiproxy

import (
	"bufio"
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/DavidCarliez/cover/internal/proxy"
	"github.com/DavidCarliez/cover/internal/redact"
	"github.com/DavidCarliez/cover/internal/redact/detectors"
)

type Options struct {
	URL, Protocol, Model, Key, Token string
	Native, Strict                   bool
	RedactImages                     bool
	DropVerbosity                    bool
	Rules                            []Rule
	Hit                              func()
}

type handler struct {
	o                         Options
	path, target, countTarget string
	detector                  *detectors.RegexDetector
	client                    *http.Client
}

func New(o Options) (http.Handler, error) {
	var path, suffix, official string
	switch o.Protocol {
	case "responses":
		path, suffix, official = "/v1/responses", "/responses", "https://api.openai.com/v1"
		// ChatGPT account auth uses a different official origin than API keys.
		if base := strings.TrimRight(o.URL, "/"); base == "https://chatgpt.com/backend-api/codex" {
			official = base
		}
	case "chat":
		path, suffix = "/v1/chat/completions", "/chat/completions"
	case "messages":
		path, suffix, official = "/v1/messages", "/v1/messages", "https://api.anthropic.com"
	default:
		return nil, errors.New("不支持的协议")
	}
	base := strings.TrimRight(o.URL, "/")
	if o.Protocol == "messages" && strings.HasSuffix(base, "/v1") {
		suffix = "/messages"
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || strings.ContainsAny(base, "?#") {
		return nil, errors.New("无效的供应商 API 地址")
	}
	if o.Native {
		if base != official || official == "" {
			return nil, errors.New("透传仅支持官方接口")
		}
	} else if strings.TrimSpace(o.Token) == "" || strings.TrimSpace(o.Model) == "" || o.Key == o.Token || strings.HasPrefix(strings.TrimSpace(o.Key), "cover_local_") {
		return nil, errors.New("请检查本地令牌、上游密钥和模型配置")
	}
	d, err := compile(o.Rules)
	if err != nil {
		return nil, err
	}
	countTarget := ""
	if o.Protocol == "messages" {
		countTarget = strings.TrimSuffix(base+suffix, "/messages") + "/messages/count_tokens"
	}
	o.Rules = nil
	return &handler{o: o, path: path, target: base + suffix, countTarget: countTarget, detector: d, client: &http.Client{
		Timeout:       30 * time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (h *handler) authorize(r *http.Request, out http.Header) bool {
	auth, keys, covers := r.Header.Values("Authorization"), r.Header.Values("X-Api-Key"), r.Header.Values("X-Cover-Token")
	// VS Code sends a blank credential when apiKey is unset (x-api-key: "" for
	// Messages, or Authorization: Bearer with no value otherwise). Those empty
	// placeholders carry no credential and must not mask X-Cover-Token.
	cleanAuth := auth[:0]
	for _, value := range auth {
		trimmed := strings.TrimSpace(value)
		_, token, hasValue := strings.Cut(trimmed, " ")
		if !strings.EqualFold(trimmed, "Bearer") && (!hasValue || strings.TrimSpace(token) != "") {
			cleanAuth = append(cleanAuth, value)
		}
	}
	auth = cleanAuth
	cleanKeys := keys[:0]
	for _, value := range keys {
		if strings.TrimSpace(value) != "" {
			cleanKeys = append(cleanKeys, value)
		}
	}
	keys = cleanKeys
	cleanCovers := covers[:0]
	for _, value := range covers {
		if strings.TrimSpace(value) != "" {
			cleanCovers = append(cleanCovers, value)
		}
	}
	covers = cleanCovers
	if len(auth)+len(keys)+len(covers) != 1 {
		return false
	}
	var token string
	if len(covers) == 1 {
		// VS Code Copilot Chat has no usable apiKey secret for this local
		// token, so Cover accepts the token in a model request header instead.
		// Native account pass-through never accepts a Cover token.
		if h.o.Native {
			return false
		}
		token = covers[0]
	} else if len(keys) == 1 {
		if h.o.Protocol != "messages" {
			return false
		}
		token = keys[0]
	} else {
		scheme, value, ok := strings.Cut(auth[0], " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") {
			return false
		}
		token = value
	}
	if token == "" || strings.ContainsAny(token, " \t\r\n") {
		return false
	}
	local := subtle.ConstantTimeCompare([]byte(token), []byte(h.o.Token)) == 1
	if h.o.Native {
		if local || strings.HasPrefix(token, "cover_local_") {
			return false
		}
		if len(keys) == 1 {
			out.Set("X-Api-Key", token)
		} else {
			out.Set("Authorization", "Bearer "+token)
		}
		copyNativeHeaders(r.Header, out, h.o.Protocol)
	} else {
		if !local {
			return false
		}
		if h.o.Key == "" {
			return true
		}
		if h.o.Protocol == "messages" {
			out.Set("X-Api-Key", h.o.Key)
		} else {
			out.Set("Authorization", "Bearer "+h.o.Key)
		}
	}
	return true
}

// Native account login needs a few non-secret protocol headers in addition
// to the credential. Only forward them to the fixed official destination.
func copyNativeHeaders(in, out http.Header, protocol string) {
	names := []string{"User-Agent"}
	if protocol == "responses" {
		names = append(names, "OpenAI-Beta", "ChatGPT-Account-Id", "Originator", "Session-Id", "Thread-Id", "Version", "OpenAI-Organization", "OpenAI-Project")
	}
	if protocol == "messages" {
		for name, values := range in {
			if strings.HasPrefix(strings.ToLower(name), "x-claude-code-") {
				for _, v := range values {
					out.Add(name, v)
				}
			}
		}
	}
	for _, name := range names {
		for _, v := range in.Values(name) {
			out.Add(name, v)
		}
	}
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	models := r.Method == http.MethodGet && r.URL.Path == "/v1/models"
	countTokens := h.o.Protocol == "messages" && r.Method == http.MethodPost && r.URL.Path == "/v1/messages/count_tokens"
	if r.URL.RawPath != "" || (!models && !countTokens && (r.Method != http.MethodPost || r.URL.Path != h.path)) || (r.URL.RawQuery != "" && !(h.o.Protocol == "messages" && r.URL.RawQuery == "beta=true")) {
		http.NotFound(w, r)
		return
	}
	header := make(http.Header)
	if !h.authorize(r, header) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !h.o.Native {
		// Preserve the calling agent's identity (for example DSH's deepseek-harness
		// User-Agent with its profile suffix). Without this Go's Transport would
		// add its generic Go-http-client/1.1 header to the upstream request.
		for _, ua := range r.Header.Values("User-Agent") {
			if ua = strings.TrimSpace(ua); ua != "" {
				header.Add("User-Agent", ua)
			}
		}
	}
	if models {
		data := []map[string]string{}
		if h.o.Model != "" {
			data = append(data, map[string]string{"id": h.o.Model, "object": "model", "type": "model", "display_name": h.o.Model, "owned_by": "cover"})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": data, "has_more": false})
		return
	}
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if (r.Header.Get("Content-Type") != "" && ct != "application/json") || (r.Header.Get("Content-Encoding") != "" && r.Header.Get("Content-Encoding") != "identity") {
		http.Error(w, "expected uncompressed JSON", http.StatusUnsupportedMediaType)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<20))
	if err != nil {
		http.Error(w, "cannot read request", http.StatusRequestEntityTooLarge)
		return
	}
	// Normalize duplicate keys before inspection so downstream parsers cannot
	// interpret a different value than the one that was inspected.
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var obj map[string]any
	if !json.Valid(body) || dec.Decode(&obj) != nil || obj == nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	policy := "allow"
	if h.o.Strict {
		if hasMedia(obj) {
			http.Error(w, "media blocked", http.StatusForbidden)
			return
		}
		policy = "block"
	}
	if h.o.DropVerbosity && h.o.Protocol == "responses" {
		if text, ok := obj["text"].(map[string]any); ok {
			delete(text, "verbosity")
			if len(text) == 0 {
				delete(obj, "text")
			}
		}
	}
	model, _ := obj["model"].(string)
	if h.o.Model != "" {
		model = h.o.Model
	}
	if strings.TrimSpace(model) == "" {
		http.Error(w, "missing model", http.StatusBadRequest)
		return
	}
	delete(obj, "model")
	body, err = json.Marshal(obj)
	if err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	red := newRedactor(h.detector)
	result, err := red.Transform(body, "request", false, policy)
	if err != nil {
		http.Error(w, "cannot inspect request", http.StatusUnprocessableEntity)
		return
	}
	if result.Blocked {
		http.Error(w, "request blocked", http.StatusForbidden)
		return
	}
	if h.o.RedactImages && !h.o.Strict {
		result.Body, err = h.protectImages(r.Context(), result.Body)
		if err != nil {
			http.Error(w, "image inspection failed or unsupported media", http.StatusForbidden)
			return
		}
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(result.Body, &fields) != nil || fields == nil {
		http.Error(w, "cannot bind model", http.StatusUnprocessableEntity)
		return
	}
	fields["model"], _ = json.Marshal(model)
	body, err = json.Marshal(fields)
	if err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	target := h.target
	if countTokens {
		target = h.countTarget
	}
	if h.o.Protocol == "messages" {
		version := "2023-06-01"
		if h.o.Native && r.Header.Get("Anthropic-Version") != "" {
			version = r.Header.Get("Anthropic-Version")
		}
		header.Set("Anthropic-Version", version)
		if beta := r.Header.Get("Anthropic-Beta"); beta != "" {
			header.Set("Anthropic-Beta", beta)
		}
		if r.URL.RawQuery == "beta=true" {
			target += "?beta=true"
		}
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		http.Error(w, "invalid upstream", http.StatusBadGateway)
		return
	}
	req.Header = header
	req.Header.Set("Content-Type", "application/json")
	if strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		req.Header.Set("Accept", "text/event-stream")
	}
	if h.o.Hit != nil && result.Transformed > 0 {
		h.o.Hit()
	}
	resp, err := h.client.Do(req)
	if err != nil {
		http.Error(w, "upstream request failed", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	respond(w, resp, red)
}

func respond(w http.ResponseWriter, resp *http.Response, red *redact.Redactor) {
	if resp.StatusCode < 200 || (resp.StatusCode >= 300 && resp.StatusCode < 400) || resp.Header.Get("Content-Encoding") != "" {
		http.Error(w, "unexpected upstream response", http.StatusBadGateway)
		return
	}
	const limit = 32 << 20
	ct, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	body := &io.LimitedReader{R: resp.Body, N: limit + 1}
	var source io.Reader = body
	if ct == "" || ct == "text/plain" {
		buffered := bufio.NewReader(body)
		source = buffered
		// Do not wait for a full event before selecting the streaming writer.
		prefix, _ := buffered.Peek(1)
		if string(prefix) == ":" {
			ct = "text/event-stream"
		} else if string(prefix) == "d" || string(prefix) == "e" {
			prefix, _ = buffered.Peek(5)
			if string(prefix) == "data:" || string(prefix) == "event" {
				ct = "text/event-stream"
			}
		}
	}
	if ct == "text/event-stream" {
		w.Header().Set("Content-Type", ct)
		w.WriteHeader(resp.StatusCode)
		stream := proxy.NewSSERestoringWriterWithLimits(w, red, "request", 4<<20, limit)
		if _, err := io.Copy(stream, source); err != nil || body.N == 0 || stream.Close() != nil {
			panic(http.ErrAbortHandler)
		}
		return
	}
	data, err := io.ReadAll(source)
	if err != nil || body.N == 0 {
		http.Error(w, "cannot read upstream response", http.StatusBadGateway)
		return
	}
	if json.Valid(data) {
		ct = "application/json"
	} else {
		ct = "text/plain; charset=utf-8"
	}
	w.Header().Set("Content-Type", ct)
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(red.RestoreResponseForSession(data, ct, "request"))
}
