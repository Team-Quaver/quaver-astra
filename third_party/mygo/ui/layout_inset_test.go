package ui

import (
	"testing"

	sty "github.com/egoist/mygo/style"
)

// An element in its parent's layout moves from where the layout put it
// with its insets, as CSS's relative positioning does, and its siblings
// stay where they are.
func TestLayoutInsetChild(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(sty.Width(200), sty.Height(100)).Children(func() {
			cellBox("moved", sty.Of(sty.Width(40), sty.Height(20), sty.NoShrink(true), sty.Left(10), sty.Top(5)))
			cellBox("sibling", sty.Of(sty.Width(40), sty.Height(20), sty.NoShrink(true)))
		})
	}, 200, 100)
	checkBoxes(t, map[string]Rect{"moved": box(t, tt, "moved"), "sibling": box(t, tt, "sibling")},
		map[string]Rect{"moved": {10, 5, 40, 20}, "sibling": {0, 20, 40, 20}})

	// In a grid too, and right to left Right wins over Left.
	tt = NewTester(func() {
		Box().Style(sty.Width(200), sty.Columns(sty.Repeat(2, sty.Fr(1)))).Children(func() {
			cellBox("cell", sty.Of(sty.Height(20), sty.Left(10), sty.Right(4), sty.Bottom(sty.Percent(50))))
			cellBox("next", sty.Height(20))
		})
	}, 200, 100)
	checkBoxes(t, map[string]Rect{"cell": box(t, tt, "cell"), "next": box(t, tt, "next")},
		map[string]Rect{"cell": {10, -10, 100, 20}, "next": {100, 0, 100, 20}})
	tt.SetDirection(RightToLeft)
	checkBoxes(t, map[string]Rect{"cell": box(t, tt, "cell"), "next": box(t, tt, "next")},
		map[string]Rect{"cell": {96, -10, 100, 20}, "next": {0, 0, 100, 20}})
}
