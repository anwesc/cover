package uimanager

import (
	"fmt"
	"os"
	"strconv"
	"testing"
)

func TestMain(m *testing.M) {
	if raw := os.Getenv("COVER_TEST_AUTO_PROXY_PORT"); raw != "" {
		port, err := strconv.Atoi(raw)
		if err != nil || port < 1024 || port > 65535 {
			fmt.Fprintln(os.Stderr, "invalid COVER_TEST_AUTO_PROXY_PORT")
			os.Exit(2)
		}
		autoProxyStartPort = port
	}
	os.Exit(m.Run())
}
