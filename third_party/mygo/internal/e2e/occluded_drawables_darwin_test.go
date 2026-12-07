//go:build darwin && !ios

package e2e

import (
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/darwin"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestOccludedWindowGivesBackDrawables minimizes a window of native UI
// drawn with Metal, whose drawables, as large as the window, it gives back
// out of sight (#2040), and changes what it shows meanwhile: restored, it
// draws a frame at its size again, with the change.
func TestOccludedWindowGivesBackDrawables(t *testing.T) {
	var paintedBlue atomic.Bool
	var self atomic.Pointer[mygo.Window]
	var root ui.Element // main thread only
	blue := ui.NewSignal(false)
	w := newWindow(t, mygo.WindowOptions{Title: "Drawables out of sight", Width: 320, Height: 240, Content: ui.View(func() {
		root = ui.Box().Style(style.Dynamic(func() style.Attr {
			color := style.RGB(255, 0, 0)
			if blue.Get() {
				color = style.RGB(0, 0, 255)
			}
			return style.Of(style.Width(style.Fill), style.Height(style.Fill), style.Background(color))
		})).Draw(func(*ui.Painter, ui.Rect) {
			if w := self.Load(); w != nil && blue.Peek() {
				paintedBlue.Store(!w.IsMinimized())
			}
		})
		// A frame painting it blue while minimized noted it out of sight:
		// it paints again as the window shows, as the view ran again then
		// before 1.0.
		hidden := ui.Current().WindowHidden()
		ui.Effect(func() {
			if !hidden.Get() {
				root.Repaint()
			}
		})
	})})
	self.Store(w)
	waitOnScreen(w)
	size := func() (width, height float64, ok bool) {
		mygo.RunOnMain(func() { width, height, ok = darwin.TestMetalDrawableSize(w.NativeHandle()) })
		return width, height, ok
	}
	// The first frame made the renderer, before the window showed.
	if _, _, ok := size(); !ok {
		t.Skip("the window draws without Metal")
	}
	full := func() bool {
		width, height, _ := size()
		return width > 1 && height > 1
	}
	eventually(t, "drawables at the window's size", func() bool {
		w.Update(func() { root.Repaint() }) // a frame, in case the idle window gave them back already
		return full()
	})

	w.Minimize()
	eventually(t, "the window minimized", w.IsMinimized)
	eventually(t, "the drawables given back out of sight", func() bool {
		width, height, _ := size()
		return width == 1 && height == 1
	})
	mygo.RunOnMain(func() { blue.Set(true) })

	w.Restore()
	eventually(t, "a frame at the window's size, with the change, as it shows", func() bool { return paintedBlue.Load() && full() })
}
