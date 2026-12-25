package e2e

import (
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// fill is the style of an element taking all of its parent's room.
var fill = style.Of(style.Width(style.Fill), style.Height(style.Fill))

// setBackground has the view fill the window with col, in both
// appearances, in place of the theme's background.
func setBackground(col style.Color) {
	c := ui.Current()
	light, dark := ui.LightTheme(), ui.DarkTheme()
	light.Background, dark.Background = col, col
	c.SetThemes(light, dark)
}

// clearBackground leaves the window's background unpainted by the view, so
// that what is under its content shows: a transparent window's desktop, a
// material, or a web view placed under the surface.
func clearBackground() { setBackground(style.Transparent) }

// clearView is a view that paints nothing.
func clearView() *ui.Content { return ui.View(clearBackground) }

// whiteFill is fill, painted white.
var whiteFill = style.Of(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255)))

// countFrames returns a Draw function counting the frames that paint its
// element: put on the view's outer element, it tells the first frame.
func countFrames(n *atomic.Int32) func(*ui.Painter, ui.Rect) {
	return func(*ui.Painter, ui.Rect) { n.Add(1) }
}

// onMain reads a value on the main thread, where signals are read.
func onMain[T any](fn func() T) (v T) {
	mygo.RunOnMain(func() { v = fn() })
	return v
}

// setOnMain sets a signal on the main thread, where signals change: set
// from a test's goroutine, its effects would run there, racing the
// window's frames.
func setOnMain[T any](s *ui.Signal[T], v T) {
	mygo.RunOnMain(func() { s.Set(v) })
}

// webViewSlot shows the web view v holds, styled st, once it holds one:
// a window makes its web views after it opens.
func webViewSlot(v *ui.Signal[*mygo.WebView], st style.Attr) {
	ui.Dynamic(func() {
		if wv := v.Get(); wv != nil {
			ui.WebView(wv).Style(st)
		}
	})
}
