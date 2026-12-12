//go:build !js

package e2e

import (
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestWindowHiddenBuildsAsItHides checks the promise of
// Context.WindowHidden: a view following it runs as its window hides, out
// of sight, and again as it shows. A frame waiting for the display would
// never come: a minimized or hidden window's display link stops on macOS,
// and Windows sends a minimized or hidden window no WM_PAINT. Linux tells
// only that a window is minimized, and Xvfb has no window manager to
// minimize one.
func TestWindowHiddenBuildsAsItHides(t *testing.T) {
	type state struct {
		name string
		// do hides the window, and returns what shows it again.
		do func(w *mygo.Window) (undo func())
	}
	var states []state
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		states = append(states, state{"hidden", func(w *mygo.Window) func() {
			w.Hide()
			return w.Show
		}})
	}
	if runtime.GOOS != "linux" {
		states = append(states, state{"minimized", func(w *mygo.Window) func() {
			w.Minimize()
			return w.Restore
		}})
	}
	if len(states) == 0 {
		t.Skip("no window manager to minimize windows")
	}
	for _, s := range states {
		t.Run(s.name, func(t *testing.T) {
			var builtHidden, builtShown, lastHidden atomic.Bool
			w := newWindow(t, mygo.WindowOptions{Title: "WindowHidden", Width: 320, Height: 240, Content: ui.View(func() {
				hidden := ui.Current().WindowHidden()
				ui.Effect(func() {
					h := hidden.Get()
					lastHidden.Store(h)
					if h {
						builtHidden.Store(true)
					} else {
						builtShown.Store(true)
					}
				})
				ui.Text("WindowHidden")
			})})
			// In front, the window shows: one behind a full screen app's
			// would be out of sight from the start, and one may be out of
			// sight a moment before it first shows.
			w.Focus()
			eventually(t, "the window focused", w.IsFocused)
			eventually(t, "the view sees the window shown", func() bool { return builtShown.Load() && !lastHidden.Load() })
			builtHidden.Store(false)
			undo := s.do(w)
			eventually(t, "the view told as the window hides", builtHidden.Load)
			builtShown.Store(false)
			undo()
			eventually(t, "the view told as the window shows again", builtShown.Load)
		})
	}
}
