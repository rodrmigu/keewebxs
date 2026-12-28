//go:build !embed_dist

package keewebxs

import "io/fs"

// EmbeddedDistFS returns nil in non-embedded builds so static files are served from disk.
func EmbeddedDistFS() fs.FS {
	return nil
}
