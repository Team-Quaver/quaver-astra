package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// What the wheel scrolls and a right-click opens the menu of (deepHit)
// is what shows at the pointer: not the part of an element its
// ClipInset hides, nor of one collapsed, but what is under it.
func TestDeepHitWhatShows(t *testing.T) {
	tt := NewTester(func() {
		Box().Label("under").Style(style.Width(200), style.Height(100)).Children(func() {
			Box().Label("clipped").Style(style.Position(style.Absolute), style.Width(100), style.Height(100),
				style.ClipInset(style.Inset{Left: 50, Percent: true})).Children(func() {
				sized(100, 100, style.Attr{}).Label("inside")
			})
			Box().Label("collapsed").Style(style.Position(style.Absolute), style.Left(100), style.Width(100), style.Height(100),
				style.Collapse(true))
		})
	}, 300, 200)
	under := tt.find("under")
	for _, c := range []struct {
		at   Point
		want nodeID
		what string
	}{
		{Point{20, 50}, under, "the part a ClipInset hides"},
		{Point{80, 50}, tt.find("inside"), "the part a ClipInset shows"},
		{Point{150, 50}, under, "a collapsed element"},
	} {
		if got := tt.e.deepHit(c.at); got != c.want {
			t.Errorf("%s: hit %d, want %d", c.what, got, c.want)
		}
	}
	// An inert element (a page sliding out) takes nothing; the inspector
	// picks it still.
	inside := tt.find("inside")
	tt.e.inertRoots = append(tt.e.inertRoots, inside)
	if got := tt.e.deepHit(Point{80, 50}); got == inside || got == 0 {
		t.Errorf("an inert element: hit %d", got)
	}
	if got := tt.e.hitAny(tt.e.root, Point{80, 50}, 0, 0, true); got != inside {
		t.Errorf("an inert element, as the inspector picks: hit %d, want %d", got, inside)
	}
}
