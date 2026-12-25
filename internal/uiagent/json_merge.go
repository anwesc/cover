package uiagent

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

func isCopilotCoverName(name string) bool {
	return name == "cover" || strings.HasPrefix(name, "cover-")
}

func decodeJSONDocument(data []byte) (object, error) {
	doc := object{}
	if len(bytes.TrimSpace(data)) == 0 {
		return doc, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if dec.Decode(&doc) != nil || doc == nil || dec.Decode(new(any)) != io.EOF {
		return nil, errMalformed
	}
	return doc, nil
}

func jsonArrayField(doc object, key string) ([]any, error) {
	raw, ok := doc[key]
	if !ok || raw == nil {
		return nil, nil
	}
	rows, ok := raw.([]any)
	if !ok {
		return nil, errMalformed
	}
	return rows, nil
}

// stripCopilotCover removes only provider and model rows owned by Cover
// (provider name cover-<id>). Other providers/models are preserved.
func stripCopilotCover(old []byte) ([]byte, bool, error) {
	doc, err := decodeJSONDocument(old)
	if err != nil {
		return nil, false, err
	}
	removedAny := false
	for _, key := range []string{"providers", "models"} {
		rows, err := jsonArrayField(doc, key)
		if err != nil {
			return nil, false, err
		}
		keep := make([]any, 0, len(rows))
		removed := false
		for _, raw := range rows {
			row, ok := raw.(object)
			if !ok {
				return nil, false, errMalformed
			}
			name, _ := row["provider"].(string)
			if key == "providers" {
				name, _ = row["name"].(string)
			}
			if isCopilotCoverName(name) {
				removed = true
				continue
			}
			keep = append(keep, row)
		}
		if removed {
			removedAny = true
			doc[key] = keep
		}
	}
	if !removedAny {
		return old, false, nil
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, false, errMalformed
	}
	return out, true, nil
}

func isVSCodeCoverGroup(raw any) bool {
	row, ok := raw.(object)
	if !ok || row["vendor"] != "customendpoint" {
		return false
	}
	name, _ := row["name"].(string)
	return strings.HasPrefix(name, "Cover · ")
}

// stripVSCodeCover removes only Cover's customendpoint groups, leaving the
// user's other chat language models unchanged.
func stripVSCodeCover(old []byte) ([]byte, bool, error) {
	rows := []any{}
	if len(bytes.TrimSpace(old)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(old))
		dec.UseNumber()
		if dec.Decode(&rows) != nil || rows == nil || dec.Decode(new(any)) != io.EOF {
			return nil, false, errMalformed
		}
	}
	keep := make([]any, 0, len(rows))
	removed := false
	for _, raw := range rows {
		if _, ok := raw.(object); !ok {
			return nil, false, errMalformed
		}
		if isVSCodeCoverGroup(raw) {
			removed = true
			continue
		}
		keep = append(keep, raw)
	}
	if !removed {
		return old, false, nil
	}
	out, err := json.MarshalIndent(keep, "", "\t")
	if err != nil {
		return nil, false, errMalformed
	}
	return out, true, nil
}

func surgicalDocumentEmpty(agentName string, data []byte) bool {
	switch agentName {
	case "vscode-copilot":
		var rows []any
		if json.Unmarshal(data, &rows) != nil {
			return false
		}
		return len(rows) == 0
	case "copilot":
		doc, err := decodeJSONDocument(data)
		if err != nil {
			return false
		}
		for key, raw := range doc {
			if key != "providers" && key != "models" {
				return false
			}
			rows, _ := raw.([]any)
			if len(rows) > 0 {
				return false
			}
		}
		return true
	}
	return false
}

func jsonSurgicalMessage(agentName string, bindings []Binding, target string) string {
	var msg string
	if len(bindings) == 1 {
		b := bindings[0]
		auth := "独立本地令牌（已隐藏）"
		if b.Native {
			auth = "沿用客户端认证"
		}
		msg = fmt.Sprintf("%s → %s (%s)；模型 %s；%s\n%s", b.Agent, b.url(), b.Protocol, b.Model, auth, target)
		if b.Agent == "copilot" {
			msg += "\n重启 Copilot CLI 后在 /model 的 \"Local and self-hosted\" 分组选择 " + b.providerName() + "/" + b.Model + "\n或直接运行：copilot --model " + b.providerName() + "/" + b.Model
		}
		if b.Agent == "vscode-copilot" {
			msg += "\n重新加载 VS Code 窗口后，在 Copilot Chat 的模型选择器中选择 " + b.providerName()
		}
		return msg
	}
	parts := make([]string, 0, len(bindings))
	for _, b := range bindings {
		parts = append(parts, b.url()+" ("+b.Protocol+")")
	}
	msg = fmt.Sprintf("%s → 已接入 %d 个 Cover 代理：%s\n%s", agentName, len(bindings), strings.Join(parts, "、"), target)
	if agentName == "copilot" {
		msg += "\n重启 Copilot CLI 后在 /model 的 \"Local and self-hosted\" 分组选择对应 Cover 模型"
	}
	if agentName == "vscode-copilot" {
		msg += "\n重新加载 VS Code 窗口后，在 Copilot Chat 的模型选择器中选择对应 Cover 模型"
	}
	return msg
}

// runJSONSurgicalBindings is the per-row path for Copilot CLI and VS Code
// Copilot Chat. Their JSON files are shared with other providers and models,
// so Cover edits the current document and removes only its own entries rather
// than restoring a whole-file baseline snapshot.
func runJSONSurgicalBindings(dir, action, agentName string, bindings []Binding) (string, error) {
	targets, err := pathsFor(agentName, "")
	if err != nil {
		return "", err
	}
	if len(targets) != 1 {
		return "", errors.New("客户端路径无效")
	}
	path := targets[0]
	backup := statePath(dir, agentName)
	st, exists, err := readAgentState(backup)
	if err != nil {
		return "", err
	}
	if action == "restore" && !exists {
		return "", errors.New("没有可恢复的备份")
	}
	cur, err := load(path)
	if err != nil {
		return "", err
	}
	strip := stripCopilotCover
	if agentName == "vscode-copilot" {
		strip = stripVSCodeCover
	}
	restoreAll := action == "restore" || action == "apply" && len(bindings) == 0
	if restoreAll {
		data, removed, err := strip(cur.Original)
		if err != nil {
			return "", err
		}
		absentBefore := exists && len(st.Snapshots) == 1 && !st.Snapshots[0].Exists
		if cur.Exists && (removed || exists) {
			if absentBefore && surgicalDocumentEmpty(agentName, data) {
				if err := put(snapshot{Path: path}); err != nil {
					return "", err
				}
			} else if removed {
				if err := put(snapshot{Path: path, Exists: true, Mode: 0600, Original: data}); err != nil {
					return "", err
				}
			}
		}
		if exists {
			if err := os.Remove(backup); err != nil && !os.IsNotExist(err) {
				return "", err
			}
		}
		return "已解除接入；只移除了 Cover 的条目，其它配置保留", nil
	}
	data, _, err := strip(cur.Original)
	if err != nil {
		return "", err
	}
	for _, b := range bindings {
		data, err = b.render(0, data)
		if err != nil {
			return "", err
		}
	}
	if len(data) > 16<<20 {
		return "", errors.New("生成的配置超过 16 MiB，未写入")
	}
	msg := jsonSurgicalMessage(agentName, bindings, path)
	if action == "preview" {
		return "预览（未写入）\n" + msg, nil
	}
	var snapshots []snapshot
	if exists && len(st.Snapshots) == 1 {
		snapshots = append([]snapshot(nil), st.Snapshots...)
	} else {
		snapshots = []snapshot{{Path: path, Exists: cur.Exists, Mode: cur.Mode, Original: cur.Original}}
	}
	snapshots[0].Applied = sha256.Sum256(data)
	ids := make([]string, 0, len(bindings))
	for _, b := range bindings {
		ids = append(ids, b.ID)
	}
	if err := writeAgentState(backup, agentState{Snapshots: snapshots, Bindings: ids}); err != nil {
		return "", err
	}
	if err := put(snapshot{Path: path, Exists: true, Mode: 0600, Original: data}); err != nil {
		if exists {
			_ = writeAgentState(backup, st)
		} else {
			_ = os.Remove(backup)
		}
		return "", err
	}
	return "已应用；原始备份：" + backup + "\n" + msg, nil
}
