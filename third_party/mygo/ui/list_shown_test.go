package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// A list as high as its rows in a ScrollView makes the rows MadeWhileShown
// marks only while they show, or are within a screen of it, and the
// others as it did; as the ScrollView scrolls, the rows coming into what
// it shows are made, and the rows that showed move with it.
func TestListMadeWhileShown(t *testing.T) {
	const n = 400
	made := map[int]int{}
	scroll := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(scroll).Style(style.Height(200), style.Width(style.Fill)).Children(func() {
			List(ints(n), self, func(i int, r ListRow) {
				made[i]++
				Box().Style(style.Height(30)).Label(fmt.Sprint("Row ", i))
			}).MadeWhileShown(func(i int) bool { return i%2 == 1 }).
				Style(style.Attr{})
		})
	}, 300, 200)
	tt.Frame()
	odd := func() int {
		c := 0
		for i := range made {
			if i%2 == 1 {
				if _, ok := tt.Find(fmt.Sprint("Row ", i)); ok {
					c++
				}
			}
		}
		return c
	}
	if got := odd(); got == 0 || got > 12 {
		t.Fatalf("%d odd rows are made, those within a screen of 200 DIPs are about 8", got)
	}
	// The rows are higher than their boxes, by the rows' padding.
	r0, _ := tt.Find("Row 0")
	r2, _ := tt.Find("Row 2")
	pitch := (r2.Y - r0.Y) / 2
	for range 20 {
		r5, _ := tt.Find("Row 0")
		y0 := Untrack(scroll.Y)
		tt.Scroll(Point{X: 150, Y: 100}, 0, 150)
		tt.Advance(time.Second)
		dy := Untrack(scroll.Y) - y0
		if r, ok := tt.Find("Row 0"); ok && r5.H > 0 && r.Y != r5.Y-dy {
			t.Fatalf("row 0 went from %v to %v, scrolled %v", r5.Y, r.Y, dy)
		}
		top := int(Untrack(scroll.Y)/pitch) | 1
		if _, ok := tt.Find(fmt.Sprint("Row ", top)); !ok {
			t.Fatalf("scrolled to %v, row %d that shows isn't made", Untrack(scroll.Y), top)
		}
		if got := odd(); got > 18 {
			t.Fatalf("scrolled to %v, %d odd rows are made", Untrack(scroll.Y), got)
		}
	}
}
