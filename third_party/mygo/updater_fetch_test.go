//go:build !js

package mygo

import "github.com/egoist/mygo/internal/updatehttp"

// Tests fetch updates as the builds with updates do (updater_start.go).
func init() { httpGet = updatehttp.Get }
