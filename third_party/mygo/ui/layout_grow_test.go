package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// The lines of a wrapping row grow into the room each leaves, a child
// growing no wider than its MaxWidth, and right to left they are mirrored:
// the layout grows and clamps a line's children in one walk of them.
func TestWrappedLinesGrowAndClamp(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Align(style.Start)).Children(func() {
			Row().Style(style.Width(200), style.Wrap(true)).Children(func() {
				Box().Label("a").Style(style.Width(80), style.Height(20), style.Grow(1))
				Box().Label("b").Style(style.Width(80), style.Height(30), style.Grow(1), style.MaxWidth(90))
				Box().Label("c").Style(style.Width(80), style.Height(20), style.Grow(1))
				Box().Label("d").Style(style.Width(40), style.Height(20))
			})
		})
	}, 300, 200)
	want := map[string]Rect{
		// Growing from none, half the line to each: b stops at 90 and a
		// takes the rest, as in CSS. The row centers a in the line's
		// height.
		"a": {0, 5, 110, 20},
		"b": {110, 0, 90, 30},
		// The second leaves 80, all to c.
		"c": {0, 30, 160, 20},
		"d": {160, 30, 40, 20},
	}
	for s, w := range want {
		if r := box(t, tt, s); r != w {
			t.Errorf("%s at %v, want %v", s, r, w)
		}
	}
	tt.SetDirection(RightToLeft)
	// The column puts the row at its right, from 100.
	for s, w := range want {
		w.X = 100 + 200 - w.X - w.W
		if r := box(t, tt, s); r != w {
			t.Errorf("right to left, %s at %v, want %v", s, r, w)
		}
	}
}
