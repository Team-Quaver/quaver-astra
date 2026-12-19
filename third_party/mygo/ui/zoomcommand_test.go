package ui

import (
	"runtime"
	"testing"
)

// The View menu's Zoom In, Zoom Out and Actual Size, which native UI has
// no page for, go to the shortcuts of their keys, Cmd+=, Cmd+− and Cmd+0,
// as a timeline zooms with them: on macOS the menu takes the keys before
// the window sees them.
func TestZoomCommandsRunShortcuts(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("elsewhere the window sees the keys first")
	}
	var in, out, reset int
	tt := NewTester(func() {
		Shortcut(Cmd, KeyEqual, func() { in++ })
		Shortcut(Cmd, KeyMinus, func() { out++ })
		Shortcut(Cmd, Key0, func() { reset++ })
		Text("timeline")
	}, 200, 100)
	if !commandEnabled(tt, "zoomIn") {
		t.Error("View › Zoom In disabled though a shortcut takes it")
	}
	tt.Command("zoomIn")
	tt.Command("zoomIn")
	tt.Command("zoomOut")
	tt.Command("resetZoom")
	if in != 2 || out != 1 || reset != 1 {
		t.Errorf("zoom in %d, out %d, reset %d; want 2, 1, 1", in, out, reset)
	}
}
