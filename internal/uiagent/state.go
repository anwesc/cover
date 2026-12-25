// Code in this file persists the reversible client bindings.
package uiagent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/DavidCarliez/cover/internal/atomicfile"
)

const backupVersion = 1

type agentState struct {
	Version   int        `json:"version"`
	Snapshots []snapshot `json:"snapshots"`
	Bindings  []string   `json:"bindings,omitempty"`
}

func statePath(dir, agent string) string {
	return filepath.Join(dir, "agent-backups", agent+".json")
}

func readAgentState(path string) (agentState, bool, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return agentState{}, false, nil
	}
	if err != nil {
		return agentState{}, true, err
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return agentState{}, true, fmt.Errorf("客户端备份格式错误")
	}
	// Older backups were a bare snapshot array. Keep reading them and upgrade
	// the envelope on the next successful write.
	if trimmed[0] == '[' {
		var snapshots []snapshot
		if json.Unmarshal(trimmed, &snapshots) != nil {
			return agentState{}, true, fmt.Errorf("客户端备份格式错误")
		}
		return agentState{Version: backupVersion, Snapshots: snapshots}, true, nil
	}
	var st agentState
	if json.Unmarshal(trimmed, &st) != nil || st.Version != backupVersion || st.Snapshots == nil {
		return agentState{}, true, fmt.Errorf("客户端备份格式错误")
	}
	return st, true, nil
}

func writeAgentState(path string, st agentState) error {
	st.Version = backupVersion
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if len(data) > 16<<20 {
		return fmt.Errorf("备份超过 16 MiB，未写入")
	}
	return atomicfile.Write(path, data, 0600)
}

// ActiveBindings returns the proxy IDs currently rendered into each client
// configuration. A legacy backup has no recorded IDs and yields an empty list.
func ActiveBindings(dir string) map[string][]string {
	lock.Lock()
	defer lock.Unlock()
	out := map[string][]string{}
	for _, agent := range []string{"codex", "claude", "copilot", "vscode-copilot", "dsh"} {
		st, exists, err := readAgentState(statePath(dir, agent))
		if err != nil || !exists {
			continue
		}
		ids := make([]string, 0, len(st.Bindings))
		for _, id := range st.Bindings {
			if id != "" {
				ids = append(ids, id)
			}
		}
		out[agent] = ids
	}
	return out
}

// SingleSlot reports whether a client can point at only one program at once.
func SingleSlot(agent string) bool {
	return agent == "codex" || agent == "claude"
}
