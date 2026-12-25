// Package uiprovider validates UI provider settings and discovers available models.
package uiprovider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Provider contains public settings only. Credentials are kept separately.
type Provider struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	URL          string     `json:"url"`
	Protocol     string     `json:"protocol"`
	Native       bool       `json:"native"`
	Models       []string   `json:"models"`
	Protocols    []Endpoint `json:"protocols,omitempty"`
	SharedURL    bool       `json:"sharedUrl,omitempty"`
	SharedModels *bool      `json:"sharedModels,omitempty"`
	HasKey       bool       `json:"hasKey"`
	Persist      bool       `json:"persist"`
}

var validID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

func Validate(p Provider) error {
	if !validID.MatchString(p.ID) {
		return errors.New("供应商 ID 无效")
	}
	if strings.TrimSpace(p.Name) == "" || strings.IndexFunc(p.Name, unicode.IsControl) >= 0 {
		return errors.New("供应商名称无效")
	}
	endpoints := p.Endpoints()
	if len(endpoints) == 0 {
		return errors.New("供应商至少需要配置一种协议")
	}
	seen := map[string]bool{}
	hasNative, hasCustom := false, false
	for _, ep := range endpoints {
		if seen[ep.Protocol] {
			return errors.New("供应商协议重复")
		}
		seen[ep.Protocol] = true
		if ep.Native {
			hasNative = true
		} else {
			hasCustom = true
		}
		for _, id := range ep.Models {
			if !validModel(id) {
				return errors.New("模型 ID 无效")
			}
		}
		if err := validateEndpoint(ep); err != nil {
			return err
		}
	}
	if hasNative && (hasCustom || len(endpoints) > 1) {
		return errors.New("账号登录透传仅支持单一官方协议")
	}
	if p.SharedURL && len(endpoints) > 1 {
		for _, ep := range endpoints[1:] {
			if ep.URL != endpoints[0].URL {
				return errors.New("已勾选统一 API 地址，但各协议地址不一致")
			}
		}
	}
	sharedModels := p.SharedModels != nil && *p.SharedModels
	if p.SharedModels == nil && p.SharedURL && len(endpoints) > 1 {
		sharedModels = true
		for _, ep := range endpoints[1:] {
			if !slices.Equal(ep.Models, endpoints[0].Models) {
				sharedModels = false
				break
			}
		}
	}
	if sharedModels {
		if !p.SharedURL {
			return errors.New("共用模型列表需要先勾选统一 API 地址")
		}
		for _, ep := range endpoints[1:] {
			if len(ep.Models) != len(endpoints[0].Models) {
				return errors.New("已勾选共用模型列表，但各协议模型不一致")
			}
			for i, id := range ep.Models {
				if id != endpoints[0].Models[i] {
					return errors.New("已勾选共用模型列表，但各协议模型不一致")
				}
			}
		}
	}
	return nil
}

func validModel(id string) bool {
	return id != "" && len(id) <= 512 && strings.TrimSpace(id) == id && strings.IndexFunc(id, unicode.IsControl) < 0
}

func validateEndpoint(p Endpoint) error {
	switch p.Protocol {
	case "responses", "chat", "messages":
	default:
		return errors.New("不支持的供应商协议")
	}
	u, err := url.Parse(p.URL)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(p.URL, "?#\\") || strings.IndexFunc(u.Path, unicode.IsControl) >= 0 {
		return errors.New("供应商地址无效，请填写不含凭据、查询参数或片段的 API 地址")
	}
	host := u.Hostname()
	local := strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
	if u.Scheme != "https" && !(local && u.Scheme == "http") {
		return errors.New("仅本机地址允许使用 HTTP，其余地址必须使用 HTTPS")
	}
	if p.Native {
		// Never forward a client credential to a custom host, port or API path.
		base := strings.TrimRight(p.URL, "/")
		openAI := base == "https://api.openai.com/v1" || base == "https://chatgpt.com/backend-api/codex"
		if !(p.Protocol == "responses" && openAI || p.Protocol == "messages" && base == "https://api.anthropic.com") {
			return errors.New("官方透传仅支持 OpenAI / ChatGPT 账号或 Anthropic 官方地址")
		}
	}
	return nil
}

// Models also works on a draft before its name and ID have been assigned.
func Models(ctx context.Context, p Provider, key string) ([]string, error) {
	endpoints := p.Endpoints()
	if len(endpoints) == 0 {
		return nil, errors.New("不支持的供应商协议")
	}
	ep := endpoints[0]
	if p.Protocol != "" {
		found, ok := p.EndpointFor(p.Protocol)
		if !ok {
			return nil, errors.New("不支持的供应商协议")
		}
		ep = found
	}
	if err := validateEndpoint(ep); err != nil {
		return nil, err
	}
	base := strings.TrimRight(ep.URL, "/")
	if ep.Protocol == "messages" && !strings.HasSuffix(base, "/v1") {
		base += "/v1"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
	if err != nil {
		return nil, errors.New("无法创建模型列表请求")
	}
	req.Header.Set("Accept", "application/json")
	if ep.Protocol == "messages" {
		req.Header.Set("anthropic-version", "2023-06-01")
		if key != "" {
			req.Header.Set("x-api-key", key)
		}
	} else if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	client := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("获取模型列表失败，请检查网络和供应商地址")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("获取模型列表失败 (HTTP %d)", resp.StatusCode)
	}
	const maxBytes = 4 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	var result struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err != nil || len(body) > maxBytes || json.Unmarshal(body, &result) != nil || result.Data == nil {
		return nil, errors.New("模型列表响应无效或过大")
	}
	ids := make([]string, 0, len(result.Data))
	seen := make(map[string]bool)
	for _, m := range result.Data {
		if !validModel(m.ID) || seen[m.ID] || key != "" && strings.Contains(m.ID, key) {
			continue
		}
		seen[m.ID] = true
		ids = append(ids, m.ID)
	}
	return ids, nil
}
