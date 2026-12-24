// Package web embeds the production management console.
package web

import "embed"

//go:embed dist
var FS embed.FS
