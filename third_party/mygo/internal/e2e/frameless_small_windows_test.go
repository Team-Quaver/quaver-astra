//go:build windows

package e2e

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestFramelessWindowSmallerThanCaption opens frameless windows without a
// shadow, a panel and not, smaller than the caption Windows keeps an
// overlapped window large enough for, 136 by 39 at 100%: they take the
// size they ask for, and the size they are given after. A shadow gives
// the window its caption back, and the size it keeps for it.
func TestFramelessWindowSmallerThanCaption(t *testing.T) {
	for _, panel := range []bool{false, true} {
		w := newWindow(t, mygo.WindowOptions{Panel: panel, Frameless: true, Transparent: true, DisableShadow: true, DisableResize: true,
			X: 100, Y: 100, Width: 32, Height: 32, UseContentSize: true, Content: ui.View(func() {
				clearBackground()
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(16), style.Background(style.RGB(220, 40, 40)))
			})})
		eventually(t, "the window shown", w.IsVisible)
		eventually(t, "a window of 32 by 32", func() bool { b := w.Bounds(); return b.Width == 32 && b.Height == 32 })
		w.SetSize(24, 20)
		eventually(t, "a window of 24 by 20", func() bool { b := w.Bounds(); return b.Width == 24 && b.Height == 20 })
		if !panel {
			w.SetHasShadow(true)
			w.SetSize(30, 30)
			eventually(t, "the caption's size back", func() bool { b := w.Bounds(); return b.Width > 30 && b.Height > 30 })
		}
		w.Destroy()
	}
}

// TestFramelessWindowSmallerThanCaptionLimits checks that such a popup,
// which DefWindowProc holds within no size limits, keeps its MinWidth,
// MinHeight, MaxWidth and MaxHeight.
func TestFramelessWindowSmallerThanCaptionLimits(t *testing.T) {
	w := newWindow(t, mygo.WindowOptions{Frameless: true, Transparent: true, DisableShadow: true, DisableResize: true,
		X: 100, Y: 100, Width: 32, Height: 32, MinWidth: 28, MinHeight: 26, MaxWidth: 40, MaxHeight: 36, UseContentSize: true, Content: redFill()})
	eventually(t, "the window shown", w.IsVisible)
	w.SetSize(20, 20)
	eventually(t, "the minimum size, 28 by 26", func() bool { b := w.Bounds(); return b.Width == 28 && b.Height == 26 })
	w.SetSize(50, 50)
	eventually(t, "the maximum size, 40 by 36", func() bool { b := w.Bounds(); return b.Width == 40 && b.Height == 36 })
	w.Destroy()
}

// TestFramelessWindowShadowTakenInFullScreen checks that a frameless
// window whose shadow is taken in full screen becomes a popup, of any
// size, once it leaves.
func TestFramelessWindowShadowTakenInFullScreen(t *testing.T) {
	w := newWindow(t, mygo.WindowOptions{Frameless: true, DisableResize: true, X: 100, Y: 100, Width: 200, Height: 200, Content: redFill()})
	eventually(t, "the window shown", w.IsVisible)
	w.SetFullScreen(true)
	eventually(t, "full screen", w.IsFullScreen)
	w.SetHasShadow(false)
	w.SetFullScreen(false)
	eventually(t, "out of full screen", func() bool { return !w.IsFullScreen() })
	w.SetSize(24, 20)
	eventually(t, "a window of 24 by 20", func() bool { b := w.Bounds(); return b.Width == 24 && b.Height == 20 })
	w.Destroy()
}

// redFill is native UI filling its window in red, on a clear root.
func redFill() *ui.Content {
	return ui.View(func() {
		clearBackground()
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(220, 40, 40)))
	})
}
