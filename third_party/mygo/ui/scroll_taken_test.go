package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestScrollTakenReachesSurface checks that the backends hear whether a
// scroll moved something: on macOS a sideways swipe nothing took goes
// back, and in a browser the page scrolls on.
func TestScrollTakenReachesSurface(t *testing.T) {
	handled := 0
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ScrollView().Style(style.Width(200), style.Height(100)).Children(func() {
				Box().Style(style.Width(200), style.Height(400))
			})
			Box().Style(style.Width(200), style.Height(50)).OnScroll(func(ScrollEvent) bool { handled++; return true })
			Box().Style(style.Width(200), style.Height(50))
		})
	}, 300, 300)
	scroll := func(x, y, dx, dy float32) bool {
		tt.pev(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(x), Y: float64(y)})
		return tt.send(platform.SurfaceEvent{Kind: platform.PointerScroll, X: float64(x), Y: float64(y), DX: float64(dx), DY: float64(dy), Precise: true})
	}
	if !scroll(100, 50, 0, 30) {
		t.Error("a scroll that moved the scroll view was not taken")
	}
	if scroll(100, 50, -40, 0) {
		t.Error("a sideways scroll of a view that scrolls only down was taken")
	}
	if scroll(100, 50, 0, -100) == false {
		t.Error("a scroll back to the top was not taken")
	}
	if scroll(100, 50, 0, -10) {
		t.Error("a scroll up at the top was taken")
	}
	if !scroll(100, 125, 0, 10) || handled != 1 {
		t.Errorf("a scroll an OnScroll took: handled %d", handled)
	}
	if scroll(100, 175, 0, 10) {
		t.Error("a scroll over nothing that scrolls was taken")
	}
}
