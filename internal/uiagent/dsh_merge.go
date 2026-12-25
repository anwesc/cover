package uiagent

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// dshCoverNodeID reports whether a cordis row was inserted by Cover. The id
// prefix is reserved for Cover's provider rows.
func dshCoverNodeID(id string) bool {
	return id == "llm-pi-ai-cover" || strings.HasPrefix(id, "llm-pi-ai-cover-")
}

// nodeOwnsCoverID reports whether any mapping inside a row has a Cover id.
// Cover inserts its provider rows inside an `insert:` patch list, so the id is
// nested rather than always at the top level.
func nodeOwnsCoverID(node *yaml.Node) bool {
	if node.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(node.Content); i += 2 {
			if node.Content[i].Value == "id" && dshCoverNodeID(node.Content[i+1].Value) {
				return true
			}
		}
	}
	for _, child := range node.Content {
		if nodeOwnsCoverID(child) {
			return true
		}
	}
	return false
}

// stripDSHCoverRows removes only rows inserted by Cover. Other plugin rows -
// including edits made while Cover was bound - are preserved.
func stripDSHCoverRows(old []byte) ([]byte, bool, error) {
	if len(bytes.TrimSpace(old)) == 0 {
		return old, false, nil
	}
	var rows []yaml.Node
	dec := yaml.NewDecoder(bytes.NewReader(old))
	if dec.Decode(&rows) != nil || dec.Decode(new(any)) != io.EOF {
		return nil, false, errMalformed
	}
	keep := make([]yaml.Node, 0, len(rows))
	removed := false
	for i := range rows {
		if nodeOwnsCoverID(&rows[i]) {
			removed = true
			continue
		}
		keep = append(keep, rows[i])
	}
	if !removed {
		return old, false, nil
	}
	out, err := yaml.Marshal(keep)
	if err != nil {
		return nil, false, errMalformed
	}
	return out, true, nil
}

func dshListEmpty(data []byte) bool {
	return bytes.Equal(bytes.TrimSpace(data), []byte("[]"))
}

func isDSHEnvCoverLine(line string) bool {
	name, _, ok := strings.Cut(strings.TrimSpace(line), "=")
	if !ok {
		return false
	}
	return name == "COVER_DSH_LOCAL_KEY" || strings.HasPrefix(name, "COVER_DSH_LOCAL_KEY_")
}

// stripDSHEnvCoverLines removes only Cover's local key lines from the shared
// DSH .env. Other environment variables are left untouched.
func stripDSHEnvCoverLines(old []byte) ([]byte, bool) {
	if len(old) == 0 {
		return old, false
	}
	lines := strings.Split(string(old), "\n")
	keep := make([]string, 0, len(lines))
	removed := false
	for _, line := range lines {
		if isDSHEnvCoverLine(line) {
			removed = true
			continue
		}
		keep = append(keep, line)
	}
	if !removed {
		return old, false
	}
	return []byte(strings.Join(keep, "\n")), true
}

func dshApplyMessage(agentName string, bindings []Binding, target string) string {
	var msg string
	if len(bindings) == 1 {
		b := bindings[0]
		msg = fmt.Sprintf("%s → %s (%s)；模型 %s；独立本地令牌（已隐藏）\n%s", b.Agent, b.url(), b.Protocol, b.Model, target)
		msg += "\nDeepSeek Harness 的 profile 新增 Cover 提供商；重启 DeepSeek Harness 客户端后在模型选择器选择 Cover 模型"
		return msg
	}
	parts := make([]string, 0, len(bindings))
	for _, b := range bindings {
		parts = append(parts, b.url()+" ("+b.Protocol+")")
	}
	msg = fmt.Sprintf("%s → 已接入 %d 个 Cover 代理：%s\n%s", agentName, len(bindings), strings.Join(parts, "、"), target)
	msg += "\n重启 DeepSeek Harness 客户端后在模型选择器选择对应 Cover 模型"
	return msg
}

// runDSHProfileBindings is the DSH-specific path: it edits the current
// cordis.patch.yml in place by removing only Cover's own rows and adding the
// requested bindings. DSH's cordis file holds all plugin configuration, so a
// whole-file restore from the first baseline would discard unrelated edits
// made while Cover was bound.
func runDSHProfileBindings(dir, action, agentName string, bindings []Binding, force bool) (string, error) {
	targets, err := pathsFor(agentName, "")
	if err != nil {
		return "", err
	}
	if len(targets) != 1 {
		return "", errors.New("DSH profile 路径无效")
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
	restoreAll := action == "restore" || action == "apply" && len(bindings) == 0
	if restoreAll {
		data, removed, err := stripDSHCoverRows(cur.Original)
		if err != nil {
			return "", err
		}
		absentBefore := exists && len(st.Snapshots) == 1 && !st.Snapshots[0].Exists
		if cur.Exists {
			if absentBefore && (len(bytes.TrimSpace(data)) == 0 || dshListEmpty(data)) {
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
		return "已解除 DeepSeek Harness 接入；只移除了 Cover 的条目，其它插件配置保留", nil
	}
	data, _, err := stripDSHCoverRows(cur.Original)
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
	msg := dshApplyMessage(agentName, bindings, path)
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

// runDSHEnvBindings edits the shared DSH .env in place: only Cover's
// COVER_DSH_LOCAL_KEY* lines are replaced, so other environment settings are
// preserved across DSH profile bind/unbind actions.
func runDSHEnvBindings(dir, action string, bindings []Binding) (string, error) {
	targets, err := pathsFor("dsh-env", "")
	if err != nil {
		return "", err
	}
	if len(targets) != 1 {
		return "", errors.New("DSH .env 路径无效")
	}
	path := targets[0]
	backup := statePath(dir, "dsh-env")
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
	restoreAll := action == "restore" || action == "apply" && len(bindings) == 0
	if restoreAll {
		data, removed := stripDSHEnvCoverLines(cur.Original)
		absentBefore := exists && len(st.Snapshots) == 1 && !st.Snapshots[0].Exists
		if cur.Exists && removed {
			if absentBefore && len(bytes.TrimSpace(data)) == 0 {
				if err := put(snapshot{Path: path}); err != nil {
					return "", err
				}
			} else if err := put(snapshot{Path: path, Exists: true, Mode: 0600, Original: data}); err != nil {
				return "", err
			}
		}
		if exists {
			if err := os.Remove(backup); err != nil && !os.IsNotExist(err) {
				return "", err
			}
		}
		return "已移除 Cover 在 DSH 共享 .env 中的本地令牌", nil
	}
	data, _ := stripDSHEnvCoverLines(cur.Original)
	for _, b := range bindings {
		if len(data) > 0 && data[len(data)-1] != '\n' {
			data = append(data, '\n')
		}
		data = append(data, []byte(b.envName()+"="+b.Token+"\n")...)
	}
	if len(data) > 16<<20 {
		return "", errors.New("生成的配置超过 16 MiB，未写入")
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
	return "已更新 DSH 共享 .env", nil
}
