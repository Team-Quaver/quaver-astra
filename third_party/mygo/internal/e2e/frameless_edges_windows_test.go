//go:build windows && (amd64 || arm64)

package e2e

import (
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	win "github.com/egoist/mygo/internal/windows"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestNativeUIFramelessEdges checks that a frameless window of native UI
// shows its content up to its edges, on the screen: on Windows 10, a white
// line went around it, between the content and the shadow, the visible
// pixel of the borders DWM draws in the non-client area, and the frame
// extended for the shadow along the top (#916). Windows 11 draws a border
// of its own over the outermost pixels, inside which the content shows.
// The content is the issue's: the root has no background, a column filling
// it has one.
func TestNativeUIFramelessEdges(t *testing.T) {
	checkContentToEdges(t, mygo.WindowOptions{Frameless: true})
}

// TestNativeUIHiddenTitleBarEdges checks the same of a window with a
// hidden title bar, in front: on Windows 10, the line DWM draws while the
// window is active went around its left, right and bottom edges (#3197).
func TestNativeUIHiddenTitleBarEdges(t *testing.T) {
	checkContentToEdges(t, mygo.WindowOptions{TitleBarStyle: mygo.TitleBarHidden})
}

// checkContentToEdges opens a window of native UI with opts, focused,
// whose content is a red column, and reads the screen at the middle of
// each of its edges.
func checkContentToEdges(t *testing.T, opts mygo.WindowOptions) {
	var frames atomic.Int32
	opts.X, opts.Y, opts.Width, opts.Height, opts.AlwaysOnTop = 80, 80, 480, 360, true
	opts.Content = ui.View(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(180, 20, 20))).Draw(countFrames(&frames))
	})
	w := newWindow(t, opts)
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	w.Focus()
	eventually(t, "the window focused", w.IsFocused)
	red := func(c [3]uint8) bool {
		near := func(v, want uint8) bool { return int(v) >= int(want)-8 && int(v) <= int(want)+8 }
		return near(c[0], 180) && near(c[1], 20) && near(c[2], 20)
	}
	eventually(t, "the content on the screen", func() bool {
		r, g, b, ok := screenColor(w, 240, 180)
		return ok && red([3]uint8{r, g, b})
	})
	var last string
	t.Cleanup(func() {
		if t.Failed() && last != "" {
			t.Logf("at the edges, %s", last)
		}
	})
	eventually(t, "the content at the window's edges", func() bool {
		var edges [4][3]uint8
		var in int32
		var ok bool
		mygo.RunOnMain(func() { edges, in, ok = win.TestWindowEdges(w.NativeHandle()) })
		if !ok {
			last = "unreadable"
			return false
		}
		last = ""
		for i, name := range []string{"left", "top", "right", "bottom"} {
			if c := edges[i]; !red(c) {
				last += fmt.Sprintf(" %s #%02x%02x%02x", name, c[0], c[1], c[2])
			}
		}
		if last != "" {
			last = fmt.Sprintf("%d pixels in:%s", in, last)
		}
		return last == ""
	})
}
