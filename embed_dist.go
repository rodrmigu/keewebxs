//go:build embed_dist

package keewebxs

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var rawDistFS embed.FS

// EmbeddedDistFS returns the built Vite frontend embedded inside the Go binary.
func EmbeddedDistFS() fs.FS {
	sub, err := fs.Sub(rawDistFS, "dist")
	if err != nil {
		return nil
	}
	return sub
}
