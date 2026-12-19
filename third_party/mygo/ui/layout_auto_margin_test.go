package ui

import (
	"testing"

	sty "github.com/egoist/mygo/style"
)

// An item with an automatic margin along the main axis takes the room
// that is left, and the items around it are placed as they are: the
// layout counts the automatic margins of a line to give them that room.
// (Main's #2712, on 1.0's layout.)
func TestAutoMarginTakesTheRoomLeft(t *testing.T) {
	b, _ := boxesOf(t, func() {
		Row().Style(sty.Width(100), sty.Height(20)).Children(func() {
			cellBox("first", sty.Of(sty.Width(20), sty.Height(10)))
			cellBox("second", sty.Of(sty.Width(20), sty.Height(10), sty.Margin(sty.AutoMargin)))
		})
	}, 100, 100, "first", "second")
	// The row leaves 60 for the margins, 30 at each end of the second
	// item, which is at 20 + 30; across, 5 above and below it, where
	// the row centers the first too.
	checkBoxes(t, b, map[string]Rect{
		"first":  {0, 5, 20, 10},
		"second": {50, 5, 20, 10},
	})
}

// A column's items with an automatic margin along the main axis take the
// room that is left the same way.
func TestAutoMarginInAColumn(t *testing.T) {
	b, _ := boxesOf(t, func() {
		Column().Style(sty.Width(100), sty.Height(100)).Children(func() {
			cellBox("first", sty.Of(sty.Width(20), sty.Height(20)))
			cellBox("second", sty.Of(sty.Width(20), sty.Height(20), sty.Margin(sty.AutoMargin)))
		})
	}, 100, 100, "first", "second")
	// The column leaves 60 for the margins, 30 above and below the
	// second item, which is at 20 + 30; across, 40 at each side.
	checkBoxes(t, b, map[string]Rect{
		"first":  {0, 0, 20, 20},
		"second": {40, 50, 20, 20},
	})
}
