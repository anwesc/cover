package uiagent

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

// VS Code Copilot Chat stores custom endpoints in the user-level
// chatLanguageModels.json. A profile can keep its own file, so an explicit
// override is supported for non-default user data directories and tests.
func vsCodeUserDir() (string, error) {
	if dir := os.Getenv("COVER_VSCODE_USER_DIR"); dir != "" {
		return dir, nil
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(config, "Code", "User"), nil
}

func positiveJSONNumber(v any) bool {
	n, ok := v.(json.Number)
	if !ok {
		return false
	}
	f, err := strconv.ParseFloat(string(n), 64)
	return err == nil && f > 0
}

// matchingVSCODETokenLimits reuses limits the user already configured for this
// model instead of guessing them. Unknown models get conservative defaults.
func matchingVSCODETokenLimits(rows []any, id string) object {
	for _, row := range rows {
		group, ok := row.(object)
		if !ok {
			continue
		}
		models, ok := group["models"].([]any)
		if !ok {
			continue
		}
		for _, item := range models {
			m, ok := item.(object)
			if ok && m["id"] == id {
				return m
			}
		}
	}
	return nil
}

// vscodeChat adds one customendpoint provider group per Cover proxy. The local
// token goes in an X-Cover-Token request header because Copilot Chat's apiKey
// field expects a VS Code SecretStorage reference, while requestHeaders are
// passed through verbatim unless they are on VS Code's reserved-header list.
func (b Binding) vscodeChat(old []byte) ([]byte, error) {
	rows := []any{}
	if len(bytes.TrimSpace(old)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(old))
		dec.UseNumber()
		var decoded []any
		if dec.Decode(&decoded) != nil || decoded == nil || dec.Decode(new(any)) != io.EOF {
			return nil, errMalformed
		}
		rows = decoded
	}
	groupName := "Cover · "
	if b.Name != "" {
		groupName += b.Name + " · "
	}
	groupName += b.ID
	for _, row := range rows {
		m, ok := row.(object)
		if !ok || m["name"] == groupName {
			return nil, errMalformed
		}
	}
	apiType := map[string]string{"messages": "messages", "responses": "responses", "chat": "chat-completions"}[b.Protocol]
	if apiType == "" {
		return nil, errMalformed
	}
	label := "Cover"
	if b.Name != "" {
		label += " · " + b.Name
	}
	label += " · " + b.Model
	model := object{
		"id":              b.Model,
		"name":            label,
		"url":             b.url(),
		"apiType":         apiType,
		"toolCalling":     true,
		"vision":          b.Images,
		"maxInputTokens":  128000,
		"maxOutputTokens": 16000,
		"streaming":       true,
		"requestHeaders":  map[string]string{"X-Cover-Token": b.Token},
	}
	if b.Protocol == "responses" {
		// Cover does not retain Responses state. Sending the full history on
		// every turn works with OpenAI-compatible and stateless endpoints.
		model["statefulResponses"] = false
	}
	if previous := matchingVSCODETokenLimits(rows, b.Model); previous != nil {
		if positiveJSONNumber(previous["maxOutputTokens"]) {
			model["maxOutputTokens"] = previous["maxOutputTokens"]
		}
		if positiveJSONNumber(previous["contextWindow"]) {
			model["contextWindow"] = previous["contextWindow"]
			delete(model, "maxInputTokens")
		} else if positiveJSONNumber(previous["maxInputTokens"]) {
			model["maxInputTokens"] = previous["maxInputTokens"]
		}
	}
	rows = append(rows, object{"name": groupName, "vendor": "customendpoint", "apiType": apiType, "models": []any{model}})
	return json.MarshalIndent(rows, "", "	")
}
