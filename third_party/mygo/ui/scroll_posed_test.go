package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// TestScrollIntoViewWhileEntering: an element asked into view as the
// dialog, page or sheet holding it slides or grows in lands where it
// would with the box in place, in a scroll view and in a list.
func TestScrollIntoViewWhileEntering(t *testing.T) {
	anim := Animate(&Transition{Animation: Animation{Duration: 200 * time.Millisecond}})
	for _, tc := range []struct {
		name  string
		enter style.Attr
	}{
		{"in place", style.Attr{}},
		{"sliding", style.Of(style.Enter(style.X(50), style.Y(300)), anim)},
		{"growing", style.Of(style.Enter(style.Scale(0.5)), anim)},
	} {
		for _, list := range []bool{false, true} {
			for _, align := range []style.Alignment{0, style.Start, style.Center, style.End} {
				show := NewSignal(false)
				var items []int
				for i := range 60 {
					items = append(items, i)
				}
				var view, row Element
				tt := NewTester(func() {
					Column().Style(style.Height(style.Fill)).Children(func() {
						Show(show.Get, func() {
							Column().Style(style.Height(200), style.Width(200), style.NoShrink(true), tc.enter).Children(func() {
								if list {
									l := List(items, func(i int) int { return i }, func(i int, _ ListRow) {
										el := Box().Style(style.Height(20))
										if i == 8 {
											row = el
										}
									}).Style(style.Grow(1))
									view = l.Element
									return
								}
								view = ScrollView().Style(style.Grow(1)).Children(func() {
									for i := range items {
										el := Box().Style(style.Height(20), style.NoShrink(true))
										if i == 40 {
											row = el
										}
									}
								})
							})
						})
					})
				}, 400, 600)
				show.Set(true)
				if list {
					tt.Frame() // makes the rows
				}
				row.ScrollIntoView(ScrollIntoViewOptions{Align: align})
				tt.Frame()
				tt.Advance(time.Second)
				at := float32(40 * 20)
				if list {
					at = 8 * 20
				}
				want := max(at+20-200, 0) // the row at the bottom
				switch align {
				case style.Start:
					want = at
				case style.Center:
					want = at + 10 - 100
				}
				got := at - (row.Bounds().Y - view.Bounds().Y)
				if abs32(got-want) > 0.6 {
					t.Errorf("%s, list %v, align %v: scrolled to %v, not %v", tc.name, list, align, got, want)
				}
			}
		}
	}
}
