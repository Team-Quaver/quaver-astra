//go:build windows && (amd64 || arm64)

package e2e

import (
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestTransparentNativeUIWindowEdges reads the screen at the edges of a
// frameless, transparent, shadowless window of native UI whose content
// leaves a margin unpainted: the window behind it shows there, up to the
// window's outermost pixels, with no line of DWM's frame over it (#3010).
func TestTransparentNativeUIWindowEdges(t *testing.T) {
	// The window behind is larger, so that each edge of the front one
	// is over its blue, not over its own border.
	back := newWindow(t, mygo.WindowOptions{
		X: 10, Y: 10, Width: 460, Height: 360, Frameless: true,
		Content: ui.View(func() { setBackground(style.RGB(0, 0, 255)) }),
	})
	blue := func(r, g, b uint8) bool { return b > 200 && r < 60 && g < 60 }
	eventually(t, "the blue window on the screen", func() bool {
		r, g, b, ok := screenColor(back, 200, 150)
		return ok && blue(r, g, b)
	})

	var frames atomic.Int32
	front := newWindow(t, mygo.WindowOptions{
		X: 40, Y: 40, Width: 400, Height: 300,
		Frameless: true, Transparent: true, DisableShadow: true, AlwaysOnTop: true,
		Content: ui.View(func() {
			clearBackground()
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(8)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(24), style.Background(style.RGB(20, 160, 60))).
					Draw(countFrames(&frames))
			})
		}),
	})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	eventually(t, "the panel on the screen", func() bool {
		r, g, b, ok := screenColor(front, 200, 150)
		return ok && g > 120 && r < 60 && b < 100
	})
	var last string
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("at the edges:%s", last)
		}
	})
	eventually(t, "the blue window through the margin, up to the edges", func() bool {
		last = ""
		for _, p := range [][2]float64{{200, 0}, {200, 1}, {0, 150}, {399, 150}, {200, 299}} {
			r, g, b, ok := screenColor(front, p[0], p[1])
			if !ok || !blue(r, g, b) {
				last += fmt.Sprintf(" (%v, %v) #%02x%02x%02x", p[0], p[1], r, g, b)
			}
		}
		return last == ""
	})
}
