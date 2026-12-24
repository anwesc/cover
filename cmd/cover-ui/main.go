// Command cover-ui starts the standalone local management console.
package main

import (
	"github.com/DavidCarliez/cover/internal/uimanager"
	"os"
)

func main() {
	cmd := uimanager.Command()
	cmd.Use = "cover-ui"
	if cmd.Execute() != nil {
		os.Exit(1)
	}
}
