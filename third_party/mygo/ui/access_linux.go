//go:build linux && !android && (amd64 || arm64 || loong64)

package ui

import "github.com/egoist/mygo/internal/linux"

// GTK's surfaces reach assistive technology through a bridge of the
// backend's (internal/linux/surface_access.go) that only apps drawing
// native UI link.
func init() { enableAccessibility = linux.EnableAccessibility }
