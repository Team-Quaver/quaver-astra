//go:build darwin && !ios

package e2e

import (
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Control-Tab and Control-Shift-Tab reach the content's shortcuts through
// the window, which otherwise keeps them for its key-view loop (#3341).
func TestContentWindowControlTab(t *testing.T) {
	var frames, next, prev atomic.Int32
	w := newWindow(t, mygo.WindowOptions{Title: "Control-Tab", Width: 300, Height: 120, Content: ui.View(func() {
		ui.Shortcut(ui.Ctrl, ui.KeyTab, func() { next.Add(1) })
		ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyTab, func() { prev.Add(1) })
		ui.Box().Style(style.Width(100), style.Height(40)).Draw(countFrames(&frames))
	})})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	const control, shift = 1 << 18, 1 << 17
	if !pressKeyFlags(w, 48, "\t", control) { // kVK_Tab
		t.Skip("key automation unavailable")
	}
	pressKeyFlags(w, 48, "\t", control)
	pressKeyFlags(w, 48, "\x19", control|shift) // Shift-Tab types U+0019
	eventually(t, "the shortcuts", func() bool { return next.Load() == 2 && prev.Load() == 1 })
}
