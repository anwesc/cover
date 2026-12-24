package uiprovider

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

func secretTool(action, id, key string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	args := []string{action}
	if action == "store" {
		args = append(args, "--label=Cover provider")
	}
	args = append(args, "application", "cover-uiprovider", "id", id)
	cmd := exec.CommandContext(ctx, "secret-tool", args...)
	if action == "store" {
		cmd.Stdin = strings.NewReader(key)
	}
	out, err := cmd.Output()
	if err != nil {
		return "", errCredential
	}
	return strings.TrimSuffix(string(out), string(rune(10))), nil
}

func store(id, key string) error {
	_, err := secretTool("store", id, key)
	return err
}

func load(id string) (string, error) {
	key, err := secretTool("lookup", id, "")
	if err != nil || key == "" {
		return "", errCredential
	}
	return key, nil
}

func deleteCredential(id string) error {
	_, err := secretTool("clear", id, "")
	return err
}
