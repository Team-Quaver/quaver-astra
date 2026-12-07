package ui

import (
	"strconv"
	"testing"

	"github.com/egoist/mygo/style"
)

// TestPaintCullsScrolledRows scrolls a long column of rows in a scroll
// view, and moves one by a pose in a clip: the rows are painted only
// where they show, the others left out by their ink (the area what they
// paint covers), though the column around them clips nothing.
func TestPaintCullsScrolledRows(t *testing.T) {
	rows := func() {
		for i := range 200 {
			Row().Style(style.Height(28), style.Gap(8)).Children(func() {
				Text("Row " + strconv.Itoa(i))
				Spacer()
				Text(strconv.Itoa(i * 7 % 100))
			})
		}
	}
	// What painted the frame: anew, copied or moved.
	visited := func(tt *Tester, before Stats) int {
		s := tt.Stats()
		return s.Painted + s.Reused + s.Moved - before.Painted - before.Reused - before.Moved
	}
	t.Run("scroll view", func(t *testing.T) {
		var sv Element
		tt := NewTester(func() {
			sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Column().Children(rows)
			})
		}, 400, 300)
		for _, y := range []float32{0, 1000, 4000} {
			sv.ScrollTo(0, y)
			before := tt.Stats()
			tt.e.markAll(dirtyPaint)
			tt.Frame()
			// 11 rows show at most, of 4 nodes each.
			if n := visited(tt, before); n > 60 {
				t.Errorf("scrolled to %v, %d nodes painted", y, n)
			}
		}
	})
	t.Run("pose", func(t *testing.T) {
		dy := NewSignal(float32(0))
		tt := NewTester(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip)).Children(func() {
				Column().Style(style.Dynamic(func() style.Attr { return style.Y(dy.Get()) })).Children(rows)
			})
		}, 400, 300)
		for _, d := range []float32{0, -1000, -4000} {
			dy.Set(d)
			before := tt.Stats()
			tt.Frame()
			if n := visited(tt, before); n > 60 {
				t.Errorf("moved by %v, %d nodes painted", d, n)
			}
		}
	})
}
