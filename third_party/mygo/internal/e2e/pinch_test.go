//go:build !js

package e2e

import (
	"math"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A touchpad's pinch over an element of native UI comes to it (OnPinch),
// with the scale and where the pointer is over the element, and not to
// the element around it.
func TestPinchZooms(t *testing.T) {
	type zoom struct{ x, y, scale float32 }
	var got atomic.Pointer[zoom]
	var drawn atomic.Bool
	var missed atomic.Pointer[zoom] // a pinch outside the element
	view := func() {
		ui.Box().Style(fill).OnPinch(func(p ui.Pinch) {
			missed.Store(&zoom{p.X, p.Y, p.Scale})
		}).Children(func() {
			ui.Box().Style(style.Position(style.Absolute), style.Left(40), style.Top(30), style.Width(200), style.Height(120)).OnPinch(func(p ui.Pinch) {
				z := zoom{p.X, p.Y, p.Scale}
				if last := got.Load(); last != nil {
					z.scale *= last.scale
				}
				got.Store(&z)
			}).Draw(func(*ui.Painter, ui.Rect) { drawn.Store(true) })
		})
	}
	w := newWindow(t, mygo.WindowOptions{Title: "Pinch", Width: 320, Height: 220, Content: ui.View(view)})
	eventually(t, "the first frame", drawn.Load)
	want, ok := pinch(w, 100, 90, 1.5)
	if !ok {
		t.Skip("pinch automation unavailable")
	}
	eventually(t, "the pinch", func() bool {
		if m := missed.Load(); m != nil {
			t.Fatalf("the pinch zoomed by %v at (%v, %v) of the window, outside the element", m.scale, m.x, m.y)
		}
		return got.Load() != nil
	})
	z := got.Load()
	if math.Abs(float64(z.scale)-want) > 1e-3 || math.Abs(float64(z.x-60)) > 1 || math.Abs(float64(z.y-60)) > 1 {
		t.Fatalf("the pinch zoomed by %v at (%v, %v), want %v at (60, 60)", z.scale, z.x, z.y, want)
	}
}
