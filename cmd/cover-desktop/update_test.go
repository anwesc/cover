package main

import (
	"context"
	"testing"
)

func TestDevelopmentUpdateCheckIsLocal(t *testing.T) {
	oldVersion, oldRepo := version, updateRepository
	version, updateRepository = "dev", "invalid"
	defer func() { version, updateRepository = oldVersion, oldRepo }()
	b := bridge{}
	info, err := b.checkUpdate(context.Background())
	if err != nil || info.Available || info.Current != "dev" {
		t.Fatalf("development check = %+v, %v", info, err)
	}
	if err = b.installUpdate(context.Background()); err == nil {
		t.Fatal("development build tried to install an update")
	}
}
