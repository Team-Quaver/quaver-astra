package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// An inset less than 0 places the element past its parent's edge, as
// before 1.0 (Top(-6) moved a badge up): given as a number, from a
// function, and by -1 and -2, which are not 0 and Auto.
func TestNegativeInsets(t *testing.T) {
	left := NewSignal(float32(-20))
	var parent Element
	els := make([]Element, 5)
	tt := NewTester(func() {
		parent = Box().Style(style.Margin(50), style.Width(100), style.Height(100)).Children(func() {
			abs := style.Of(style.Position(style.Absolute), style.Width(10), style.Height(10))
			els[0] = Box().Style(abs, style.Top(-6), style.Left(-3))
			els[1] = Box().Style(abs, style.Top(-1), style.Left(-2))
			els[2] = Box().Style(abs, style.Bottom(-8), style.Right(-4.5))
			els[3] = Box().Style(abs, style.Top(0), style.Left(left))
			els[4] = Box().Style(abs, style.Top(style.Offset(-7)), style.InsetStart(-9))
		})
	}, 300, 300)
	p := parent.LayoutBounds()
	want := []Point{{-3, -6}, {-2, -1}, {100 + 4.5 - 10, 100 + 8 - 10}, {-20, 0}, {-9, -7}}
	for i, w := range want {
		b := els[i].LayoutBounds()
		if got := (Point{b.X - p.X, b.Y - p.Y}); got != w {
			t.Errorf("box %d at %v from its parent, want %v", i, got, w)
		}
	}
	left.Set(-30)
	tt.Frame()
	if b := els[3].LayoutBounds(); b.X-p.X != -30 {
		t.Errorf("a bound inset of -30 places it at %v", b.X-p.X)
	}
}
