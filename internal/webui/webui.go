// Package webui embeds the prebuilt local UI that `ctxforge serve` serves.
package webui

import (
	"embed"
	"io/fs"
)

// dist is produced by `npm run build` in web/ (see the Makefile `web` target).
//
//go:embed all:dist
var dist embed.FS

// FS returns the UI files rooted at the build output.
func FS() (fs.FS, error) {
	return fs.Sub(dist, "dist")
}
