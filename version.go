package keewebxs

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var rawVersion string

// Version returns the embedded semantic version from the root VERSION file.
func Version() string {
	return strings.TrimSpace(rawVersion)
}
