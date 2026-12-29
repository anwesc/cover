package main

import (
	"github.com/DavidCarliez/cover/internal/ocrbundle"
	"os"
)

func init() {
	for _, arg := range os.Args[1:] {
		if arg != "--silent" && arg != "--no-tray" {
			return
		}
	}
	ocrbundle.Start()
}
