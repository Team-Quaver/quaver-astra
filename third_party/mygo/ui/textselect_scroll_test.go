package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

func scrollRow(i int) string { return fmt.Sprintf("Row %02d", i) }

func scrollList(h float32) *ListElement[int, int] {
	items := make([]int, 30)
	for i := range items {
		items[i] = i
	}
	return List(items, self, func(i int, _ ListRow) { Text(scrollRow(i)) }).
		RowHeight(20).Style(style.Height(h), style.NoShrink(true))
}

func listAt(tt *Tester) float64 {
	off, _, _ := tt.e.x(tt.find("list")).scroll.virt.bar()
	return off
}

func scrollPast(t *testing.T, tt *Tester, s string, past Point, n int) Point {
	t.Helper()
	tt.PressButton(textAt(t, tt, s, 2), 0, 1)
	tt.MoveTo(past)
	for range n {
		tt.Advance(16 * time.Millisecond)
	}
	return past
}

func TestSelectableScrollsListInside(t *testing.T) {
	tt := NewTester(func() {
		Column().Selectable().Children(func() { scrollList(100) })
	}, 300, 200)
	r, ok := tt.Find(scrollRow(1))
	if !ok {
		t.Fatalf("no %q", scrollRow(1))
	}
	tt.PressButton(Point{X: r.X + 1, Y: r.Y + 10}, 0, 1)
	below := Point{X: 290, Y: 120}
	tt.MoveTo(below)
	for range 60 {
		tt.Advance(16 * time.Millisecond)
	}
	tt.ReleaseButton(below, 0)
	if got := copied(tt); !strings.Contains(got, scrollRow(29)) {
		t.Errorf("copied %q, want it to %s", got, scrollRow(29))
	}
}

func TestSelectableScrollsListInsideUp(t *testing.T) {
	var list *ListElement[int, int]
	tt := NewTester(func() {
		Column().Selectable().Style(style.PaddingTop(50)).Children(func() {
			list = scrollList(100)
		})
	}, 300, 200)
	tt.Scroll(Point{X: 50, Y: 100}, 0, 10000)
	tt.Advance(time.Second)
	r, ok := tt.Find(scrollRow(28))
	start := Point{X: r.X + 1, Y: r.Y + 10}
	if !ok || !list.Bounds().Contains(start) {
		t.Fatalf("%s not in view: %v", scrollRow(28), r)
	}
	tt.PressButton(start, 0, 1)
	above := Point{X: 0, Y: 10}
	tt.MoveTo(above)
	for range 60 {
		tt.Advance(16 * time.Millisecond)
	}
	if off, _, _ := list.v.bar(); off != 0 {
		t.Fatalf("held above the list, it stopped at %v", off)
	}
	tt.ReleaseButton(above, 0)
	var want strings.Builder
	for i := range 28 {
		fmt.Fprintf(&want, "%s\n", scrollRow(i))
	}
	if got := copied(tt); got != want.String() {
		t.Errorf("copied %q, want %q", got, want.String())
	}
}

func TestSelectableScrollsScrollViewInside(t *testing.T) {
	scroll := NewScrollState()
	tt := NewTester(func() {
		Column().Selectable().Children(func() {
			ScrollView().TrackScroll(scroll).Style(style.Height(100)).Children(func() {
				for i := range 30 {
					Text(fmt.Sprintf("Line %02d", i))
				}
			})
		})
	}, 300, 200)
	past := scrollPast(t, tt, "Line 00", Point{X: 50, Y: 120}, 60)
	tt.ReleaseButton(past, 0)
	if scroll.Y() <= 0 {
		t.Fatalf("past the bottom, the scroll view stayed at %v", scroll.Y())
	}
	if got := copied(tt); !strings.Contains(got, "Line 29") {
		t.Errorf("copied %q, want it to Line 29", got)
	}
}

func TestSelectableListInsideScrollsThenPage(t *testing.T) {
	page := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(page).Children(func() {
			Column().Selectable().Children(func() {
				Box().Style(style.Height(100))
				scrollList(100).Label("list")
				Text("After the list")
			})
		})
	}, 300, 200)
	past := Point{X: 50, Y: 190}
	tt.PressButton(textAt(t, tt, scrollRow(1), 2), 0, 1)
	tt.MoveTo(past)
	for range 12 {
		tt.Advance(16 * time.Millisecond)
	}
	if off := listAt(tt); off <= 0 {
		t.Fatalf("the list did not scroll: %v", off)
	}
	if page.Y() != 0 {
		t.Fatalf("the list not at its end, the page scrolled to %v", page.Y())
	}
	for range 100 {
		tt.Advance(16 * time.Millisecond)
	}
	if off, content, view := tt.e.x(tt.find("list")).scroll.virt.bar(); off+view < content-0.5 {
		t.Fatalf("the list stopped at %v of %v", off, content-view)
	}
	if page.Y() <= 0 {
		t.Fatalf("the list at its end, the page did not scroll on")
	}
	tt.ReleaseButton(past, 0)
	if got := copied(tt); !strings.Contains(got, scrollRow(29)) || !strings.Contains(got, "After") {
		t.Errorf("copied %q, want it to %s and past the list", got, scrollRow(29))
	}
}

func TestSelectableTallListInsideScrollsPageFirst(t *testing.T) {
	page := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(page).Children(func() {
			Column().Selectable().Children(func() {
				scrollList(400).Label("list")
				for i := range 10 {
					Text(fmt.Sprintf("After %02d", i))
				}
			})
		})
	}, 300, 200)
	past := scrollPast(t, tt, scrollRow(1), Point{X: 50, Y: 190}, 3)
	if page.Y() <= 0 {
		t.Fatalf("the page did not scroll: %v", page.Y())
	}
	if off := listAt(tt); off != 0 {
		t.Fatalf("the pointer not near the list's edge, it scrolled to %v", off)
	}
	for range 300 {
		tt.Advance(16 * time.Millisecond)
	}
	if off := listAt(tt); off <= 0 {
		t.Fatalf("the list's edge in view, it did not scroll: %v", off)
	}
	tt.ReleaseButton(past, 0)
	if got := copied(tt); !strings.Contains(got, "Row 15") {
		t.Errorf("copied %q, want it across the list's rows", got)
	}
}

func TestSelectableWideInsideScrollsAxesApart(t *testing.T) {
	page, side := NewScrollState(), NewScrollState()
	code := strings.Repeat("wide code ", 40)
	tt := NewTester(func() {
		ScrollView().TrackScroll(page).Children(func() {
			Column().Selectable().Children(func() {
				Text("Above the code")
				Box().TrackScroll(side).Style(style.Width(300), style.Height(60), style.Overflow(style.ScrollX)).Children(func() {
					Text(code).Style(style.NoShrink(true))
				})
				Box().Style(style.Height(300))
			})
		})
	}, 300, 200)
	scrollPast(t, tt, code, Point{X: 150, Y: 190}, 5)
	if page.Y() <= 0 {
		t.Fatalf("below the page, it did not scroll: %v", page.Y())
	}
	if side.X() != 0 {
		t.Fatalf("the middle of the code block, it scrolled sideways to %v", side.X())
	}
	pageBefore := page.Y()
	corner := Point{X: 290, Y: 190}
	tt.MoveTo(corner)
	for range 10 {
		tt.Advance(16 * time.Millisecond)
	}
	if side.X() <= 0 {
		t.Fatalf("past the bottom-right corner, the code block did not scroll sideways")
	}
	if page.Y() <= pageBefore {
		t.Fatalf("past the bottom-right corner, the page did not keep scrolling down: %v -> %v", pageBefore, page.Y())
	}
	tt.ReleaseButton(corner, 0)
	if got := copied(tt); !strings.Contains(got, "code") {
		t.Errorf("copied %q", got)
	}
}

func TestSelectableAboveListDoesNotScrollIt(t *testing.T) {
	page := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(page).Children(func() {
			Column().Selectable().Children(func() {
				Text("Above the list")
				scrollList(100).Label("list")
				Box().Style(style.Height(300))
			})
		})
	}, 300, 200)
	past := scrollPast(t, tt, "Above the list", Point{X: 50, Y: 190}, 30)
	if off := listAt(tt); off != 0 {
		t.Fatalf("one end outside it, the list scrolled to %v", off)
	}
	if page.Y() <= 0 {
		t.Fatalf("the page around did not scroll: %v", page.Y())
	}
	tt.ReleaseButton(past, 0)
	if got := copied(tt); !strings.Contains(got, "the list") || !strings.Contains(got, "Row 0") {
		t.Errorf("copied %q, want it from the text above into the rows", got)
	}
}

func TestSelectableListStopsAtOwnEndNotPage(t *testing.T) {
	page := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(page).Children(func() {
			Box().Style(style.Height(100))
			scrollList(100).Selectable().Label("list")
			Box().Style(style.Height(300))
		})
	}, 300, 200)
	past := scrollPast(t, tt, scrollRow(1), Point{X: 50, Y: 190}, 100)
	if off, content, view := tt.e.x(tt.find("list")).scroll.virt.bar(); off+view < content-0.5 {
		t.Fatalf("the list stopped at %v of %v", off, content-view)
	}
	if page.Y() != 0 {
		t.Fatalf("the list at its end, the page scrolled to %v", page.Y())
	}
	tt.ReleaseButton(past, 0)
	if got := copied(tt); !strings.Contains(got, scrollRow(29)) {
		t.Errorf("copied %q, want it to %s", got, scrollRow(29))
	}
}
