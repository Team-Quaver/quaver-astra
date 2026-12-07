package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestSafeArea: Context.SafeArea reads the window's insets as a signal,
// and a scroll container ending at the bottom of what they leave goes on
// under the inset there, its content scrolling as far again, while what
// what it holds lays out as before; it stays so as the view lays out
// anew, and the pointer reaches it under the inset.
func TestSafeArea(t *testing.T) {
	var safe Insets
	more := NewSignal(false)
	taps := 0
	tt := NewTester(func() {
		c := Current()
		Effect(func() { safe = c.SafeArea().Get() })
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Label("still").Style(style.Height(40), style.NoShrink(true))
			ScrollView().Label("list").Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
				Box().Style(style.Height(1000), style.NoShrink(true))
				Show(more, func() { Text("More") })
				Box().Label("last").Style(style.Height(40), style.NoShrink(true)).OnClick(func() { taps++ })
			})
		})
	}, 300, 600)
	tt.SetInsets(20, 0, 34, 0)
	tt.Frame()
	if safe != (Insets{20, 0, 34, 0}) {
		t.Errorf("SafeArea reads %+v", safe)
	}
	list := box(t, tt, "list")
	if end := list.Y + list.H; end != 600 {
		t.Errorf("the list ends at %v, not the window's bottom", end)
	}
	id := tt.find("list")
	x := tt.e.ext[id]
	if want := float32(1040 + 34); x.contentH != want {
		t.Errorf("the list scrolls over %v, want %v", x.contentH, want)
	}
	more.Set(true)
	tt.Frame()
	if list := box(t, tt, "list"); list.Y+list.H != 600 {
		t.Errorf("laid out anew, the list ends at %v", list.Y+list.H)
	}
	// Scrolled to its end, its last row comes out from under the inset.
	x.scrollY = x.contentH - tt.e.n(id).h
	tt.e.mark(id, dirtyPaint)
	tt.Frame()
	if r := box(t, tt, "last"); r.Y+r.H > 600-34+0.5 {
		t.Errorf("at the end, the last row ends at %v, under the inset", r.Y+r.H)
	}
	x.scrollY = x.contentH - tt.e.n(id).h - 34
	tt.e.mark(id, dirtyPaint)
	tt.Frame()
	tt.ClickAt(Point{X: 150, Y: 590})
	if taps != 1 {
		t.Errorf("a click under the inset tapped the last row there %d times", taps)
	}
	tt.SetInsets(20, 0, 0, 0)
	tt.Frame()
	if safe.Bottom != 0 {
		t.Errorf("SafeArea did not follow: %+v", safe)
	}
}
