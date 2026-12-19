//go:build windows && (amd64 || arm64)

package e2e

import (
	"testing"

	"github.com/egoist/mygo"
)

// SetBounds takes a maximized window out of maximized, as macOS does, and
// applies its normal size without showing a hidden one: hiding a window
// keeps it zoomed, and SetWindowPos alone would move its frame while its
// client area kept the maximized geometry.
func TestSetBoundsMaximizedWindow(t *testing.T) {
	want := mygo.Rectangle{X: 150, Y: 160, Width: 420, Height: 320}
	fits := func(t *testing.T, w *mygo.Window) {
		t.Helper()
		if w.IsMaximized() {
			t.Error("the window is still maximized")
		}
		if b := w.Bounds(); b != want {
			t.Errorf("bounds = %+v, want %+v", b, want)
		}
		b, c := w.Bounds(), w.ContentBounds()
		if c.X < b.X || c.Y < b.Y || c.X+c.Width > b.X+b.Width || c.Y+c.Height > b.Y+b.Height {
			t.Errorf("content bounds %+v outside window bounds %+v", c, b)
		}
	}
	for _, tc := range []struct {
		name string
		// maximize leaves the window maximized and hidden, or shown if
		// shown is set.
		maximize func(t *testing.T, w *mygo.Window)
		shown    bool
	}{
		{"hidden", func(t *testing.T, w *mygo.Window) {
			w.Maximize()
			eventually(t, "the window maximized", w.IsMaximized)
			w.Hide()
		}, false},
		{"maximized while hidden", func(t *testing.T, w *mygo.Window) {
			w.Hide()
			w.Maximize()
		}, false},
		{"shown", func(t *testing.T, w *mygo.Window) {
			w.Maximize()
			eventually(t, "the window maximized", w.IsMaximized)
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWindow(t, mygo.WindowOptions{X: 100, Y: 120, Width: 500, Height: 400})
			tc.maximize(t, w)
			if !w.IsMaximized() {
				t.Fatal("the window is not maximized")
			}
			if w.IsVisible() != tc.shown {
				t.Fatalf("visible = %v, want %v", w.IsVisible(), tc.shown)
			}
			w.SetBounds(want)
			if w.IsVisible() != tc.shown {
				t.Errorf("SetBounds: visible = %v, want %v", w.IsVisible(), tc.shown)
			}
			fits(t, w)
			if !tc.shown {
				w.Show()
				eventually(t, "the window shown", w.IsVisible)
				fits(t, w)
			}
		})
	}
}
