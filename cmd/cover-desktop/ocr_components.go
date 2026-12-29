package main

import (
	"github.com/DavidCarliez/cover/internal/ocrbundle"
	"os"
	"runtime"
)

func init() {
	if version == "dev" || runtime.GOARCH != "amd64" {
		return
	}
	for _, arg := range os.Args[1:] {
		if arg != "--silent" && arg != "--no-tray" {
			return
		}
	}
	ocrbundle.Release = "ocr-1.0.0"
	ocrbundle.Sizes = [5]int64{0, 0, 9929594, 21234383, 192036}
	ocrbundle.Detection = "090f04abcd9d9a7498bc4ebf677e4cb9bdce1fe4197ddb7e529f1ef44e1ff94f"
	ocrbundle.Recognition = "6f327246b50388f3c176ae304bd95767ea6dc0c9ae92153ef8cbe210b3c14884"
	ocrbundle.Dictionary = "ee0f25c194f914938dfbbc4f2399a5f48e1091688c62cf031b7b1e670da7d0b7"
	switch runtime.GOOS {
	case "windows":
		ocrbundle.Sizes[0], ocrbundle.Sizes[1] = 3837440, 22668600
		ocrbundle.Worker = "5513c26c93730e250763ed29ebcbee4d3363ce4b9840b521862ebe95d111285a"
		ocrbundle.Runtime = "bf0927ca8efb68ad67f6cad3851641dc78e21a687a3fd959ae262d3252e9fa0a"
	case "linux":
		ocrbundle.Sizes[0], ocrbundle.Sizes[1] = 3702976, 34824680
		ocrbundle.Worker = "311c1ebc4f30c6d8e6bf4678a4d32aa352260bae10c42a30d3524f25aaa33d11"
		ocrbundle.Runtime = "6c1585d1bbf45b0712ea4a21b705c5fcb4ba04ff2e30f1fbf81a49faf658638f"
	default:
		return
	}
	ocrbundle.Start()
}
