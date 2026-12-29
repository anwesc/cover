package main

import (
	"crypto/sha256"
	"fmt"
	"github.com/DavidCarliez/cover/internal/ocrbundle"
	"os"
	"path/filepath"
)

func main() {
	if len(os.Args) < 4 || len(os.Args) > 5 {
		panic("pack source assetdir tag")
	}
	base := "github.com/DavidCarliez/cover/internal/ocrbundle."
	flags := "-X " + base + "Release=" + os.Args[3]
	names := ocrbundle.Names()
	platform := ""
	if len(os.Args) == 5 {
		platform = os.Args[4]
		switch platform {
		case "windows":
			names[0] = "cover-ocr.exe"
			names[1] = "onnxruntime.dll"
		case "linux":
			names[0] = "cover-ocr"
			names[1] = "libonnxruntime.so"
		default:
			panic("unsupported target")
		}
	}
	for i, name := range names {
		b, e := os.ReadFile(filepath.Join(os.Args[1], name))
		if e != nil || len(b) == 0 {
			panic(name)
		}
		h := fmt.Sprintf("%x", sha256.Sum256(b))
		asset := ocrbundle.Asset(i)
		if platform != "" && i < 2 {
			asset = "ocr-" + platform + "-amd64-" + name
		}
		if e = os.WriteFile(filepath.Join(os.Args[2], asset), b, 0644); e != nil {
			panic(e)
		}
		flags += " -X " + base + []string{"Worker", "Runtime", "Detection", "Recognition", "Dictionary"}[i] + "=" + h
		fmt.Fprintln(os.Stderr, h+"  "+asset)
	}
	fmt.Println(flags)
}
