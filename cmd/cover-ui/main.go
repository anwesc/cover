// Command cover-ui starts the standalone local management console.
package main

import (
	"github.com/DavidCarliez/cover/internal/uimanager"
	"os"
)

var version = "dev"

func main() {
	cmd := uimanager.Command()
	cmd.Use = "cover-ui"
	cmd.Version = version
	cmd.SetVersionTemplate("cover-ui {{.Version}}\n")
	if cmd.Execute() != nil {
		os.Exit(1)
	}
}
