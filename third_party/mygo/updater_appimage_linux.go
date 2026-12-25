//go:build linux

package mygo

import (
	"os"
	"path/filepath"
	"strings"
)

// appImage returns the AppImage the app runs from, which its runtime sets
// APPIMAGE to, or "". The runtime sets it for every process the app
// starts too, so it counts only when the app's executable is in APPDIR,
// where the runtime mounted the AppImage: an app installed otherwise and
// started by an AppImage, as a terminal, must not take that AppImage for
// its own.
func appImage() string {
	p, dir := os.Getenv("APPIMAGE"), os.Getenv("APPDIR")
	if !filepath.IsAbs(p) || !filepath.IsAbs(dir) {
		return ""
	}
	if st, err := os.Stat(p); err != nil || !st.Mode().IsRegular() {
		return ""
	}
	exe := startExe
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	rel, err := filepath.Rel(dir, exe)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	return p
}
