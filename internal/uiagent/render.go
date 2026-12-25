package uiagent

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

var errMalformed = errors.New("无法安全合并已有客户端配置，请检查格式或同名 Cover 条目")

type object = map[string]any

func (b Binding) providerName() string {
	if b.ID == "" {
		return "cover"
	}
	return "cover-" + b.ID
}

func (b Binding) nodeID() string {
	if b.ID == "" {
		return "llm-pi-ai-cover"
	}
	return "llm-pi-ai-cover-" + b.ID
}

func (b Binding) envName() string {
	if b.ID == "" {
		return "COVER_DSH_LOCAL_KEY"
	}
	return "COVER_DSH_LOCAL_KEY_" + strings.ToUpper(strings.ReplaceAll(b.ID, "-", "_"))
}

func (b Binding) render(i int, old []byte) ([]byte, error) {
	switch agentFamily(b.Agent) {
	case "codex":
		return b.toml(old)
	case "vscode-copilot":
		return b.vscodeChat(old)
	case "dsh":
		if i == 1 {
			return b.dshEnv(old)
		}
		if bytes.Contains(old, []byte(b.nodeID())) {
			return nil, errMalformed
		}
		var rows []yaml.Node
		if len(bytes.TrimSpace(old)) > 0 {
			d := yaml.NewDecoder(bytes.NewReader(old))
			if d.Decode(&rows) != nil || d.Decode(new(any)) != io.EOF {
				return nil, errMalformed
			}
		}
		name := "Cover"
		if b.Name != "" {
			name += " · " + b.Name
		}
		model := object{"id": b.Model}
		if b.Images {
			model["input"] = []string{"text", "image"}
		}
		entry := object{"insert": []object{{"id": b.nodeID(), "name": "@deepseek-ai/dsh-llm-pi-ai/provider", "config": object{"provider": b.providerName(), "displayName": name, "apiKeyEnv": b.envName(), "api": apis[b.Protocol], "baseURL": b.url(), "models": []object{model}}}}}
		var node yaml.Node
		if node.Encode(entry) != nil {
			return nil, errMalformed
		}
		return yaml.Marshal(append(rows, node))
	}
	if b.Agent == "dsh-env" {
		return b.dshEnv(old)
	}
	doc := object{}
	if len(bytes.TrimSpace(old)) > 0 {
		decoder := json.NewDecoder(bytes.NewReader(old))
		decoder.UseNumber()
		if decoder.Decode(&doc) != nil || doc == nil || decoder.Decode(new(any)) != io.EOF {
			return nil, errMalformed
		}
	}
	if b.Agent == "claude" {
		env, ok := doc["env"].(object)
		if !ok {
			if doc["env"] != nil {
				return nil, errMalformed
			}
			env = object{}
			doc["env"] = env
		}
		env["ANTHROPIC_BASE_URL"] = b.url()
		if !b.Native {
			delete(env, "ANTHROPIC_API_KEY")
			env["ANTHROPIC_AUTH_TOKEN"] = b.Token
		}
		if b.Model != "" {
			env["ANTHROPIC_MODEL"] = b.Model
			doc["model"] = b.Model
		}
	} else {
		providerName := b.providerName()
		provider := object{"name": providerName, "baseUrl": b.url(), "apiKey": b.Token, "type": "openai"}
		switch b.Protocol {
		case "messages":
			provider["type"] = "anthropic"
		case "responses":
			provider["wireApi"] = "responses"
		case "chat":
			provider["wireApi"] = "completions"
		}
		label := "Cover"
		if b.Name != "" {
			label += " · " + b.Name
		}
		label += " · " + b.Model
		for key, value := range map[string]object{"providers": provider, "models": {"id": b.Model, "provider": providerName, "name": label}} {
			rows, ok := doc[key].([]any)
			if !ok && doc[key] != nil {
				return nil, errMalformed
			}
			for _, row := range rows {
				m, ok := row.(object)
				if !ok || m["name"] == providerName || m["provider"] == providerName {
					return nil, errMalformed
				}
			}
			doc[key] = append(rows, value)
		}
	}
	return json.MarshalIndent(doc, "", "  ")
}

// Codex root keys must precede the first table. Refuse ambiguous multiline
// TOML instead of editing a key inside a string or a nested table.
func (b Binding) toml(old []byte) ([]byte, error) {
	text := string(old)
	if strings.Contains(text, `"""`) || strings.Contains(text, "'''") || strings.Contains(text, "model_providers.cover") {
		return nil, errMalformed
	}
	var out strings.Builder
	if b.Model != "" {
		fmt.Fprintf(&out, `model = %q
`, b.Model)
	}
	// Both modes use a local provider without WebSockets. Native mode uses the
	// client's existing account login; it must never receive a local token.
	out.WriteString(`model_provider = 'cover'
`)
	root := true
	for _, line := range strings.Split(text, `
`) {
		s := strings.TrimSpace(line)
		if strings.HasPrefix(s, "[") {
			root = false
		}
		if root {
			key, _, ok := strings.Cut(s, "=")
			key = strings.Trim(strings.TrimSpace(key), `"'`)
			if ok && (key == "model_provider" || key == "openai_base_url" || key == "model" && b.Model != "") {
				continue
			}
		}
		out.WriteString(line + `
`)
	}
	if b.Native {
		fmt.Fprintf(&out, `
[model_providers.cover]
name = 'Cover'
base_url = %q
wire_api = 'responses'
requires_openai_auth = true
supports_websockets = false
`, b.url())
	} else {
		fmt.Fprintf(&out, `
[model_providers.cover]
name = 'Cover'
base_url = %q
wire_api = 'responses'
experimental_bearer_token = %q
supports_websockets = false
`, b.url(), b.Token)
	}
	plain, err := disableRequestCompression(out.String())
	if err != nil {
		return nil, err
	}
	return []byte(plain), nil
}

var (
	featuresHeader = regexp.MustCompile(`^\s*\[\s*features\s*\]\s*(?:#.*)?$`)
	featuresKey    = regexp.MustCompile(`^\s*features\s*\.\s*enable_request_compression\s*=`)
	compressionKey = regexp.MustCompile(`^\s*enable_request_compression\s*=`)
)

// Cover only inspects uncompressed JSON. Codex enables zstd request
// compression by default, so merge this feature override without discarding
// the user's other feature settings or replacing an existing table.
func disableRequestCompression(text string) (string, error) {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if featuresKey.MatchString(line) {
			lines[i] = "features.enable_request_compression = false"
			return strings.Join(lines, "\n"), nil
		}
		if strings.HasPrefix(trimmed, "[") {
			break
		}
		if strings.HasPrefix(trimmed, "features") && strings.Contains(trimmed, "=") {
			return "", errMalformed
		}
	}
	header := -1
	for i, line := range lines {
		if featuresHeader.MatchString(line) {
			if header >= 0 {
				return "", errMalformed
			}
			header = i
		}
	}
	if header < 0 {
		return text + "\n[features]\nenable_request_compression = false\n", nil
	}
	replaced := false
	for i := header + 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if strings.HasPrefix(trimmed, "[") {
			break
		}
		if compressionKey.MatchString(lines[i]) {
			lines[i] = "enable_request_compression = false"
			replaced = true
		}
	}
	if !replaced {
		lines = append(lines[:header+1], append([]string{"enable_request_compression = false"}, lines[header+1:]...)...)
	}
	return strings.Join(lines, "\n"), nil
}

func (b Binding) dshEnv(old []byte) ([]byte, error) {
	env := b.envName()
	if bytes.Contains(old, []byte(env+"=")) {
		return nil, errMalformed
	}
	return []byte(string(old) + env + "=" + b.Token + "\n"), nil
}
