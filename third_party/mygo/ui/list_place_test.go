package ui

import (
	"fmt"
	"math"
	"testing"

	"github.com/egoist/mygo/style"
)

// laVaried is the height of row i of the tests of this file, rows of
// heights from 20 to 64.
// laFlat is a style without padding, for lists and rows whose places the
// tests count.
var laFlat = style.Of(style.Padding(0), style.Align(style.Start))

func laVaried(i int) float32 { return float32(20 + i*7%45) }

// laBoxRow makes a row of the height h(i).
func laBoxRow(h func(int) float32) func(i int, r ListRow) {
	return func(i int, r ListRow) { Box().Style(style.Height(h(i))) }
}

// Rows above the view growing, as the list measures them, leave the rows
// in view where they are; scrolled back up through them, the list
// reaches its start exactly.
func TestListKeepsPlaceAsRowsAboveChange(t *testing.T) {
	grow := NewSignal[float32](0)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(1000), self, func(i int, r ListRow) {
			h := func() style.Attr { return style.Height(30) }
			if i < 40 {
				h = func() style.Attr { return style.Height(30 + grow.Get()) }
			}
			Box().Style(style.Dynamic(h)).Children(func() { Textf("Row %d", i) })
		}).Style(laFlat).RowStyle(laFlat)
	}, 300, 400)
	l.ScrollTo(45, style.Start)
	tt.Frame()
	before, _ := rowBox(l, 50)
	grow.Set(25)
	tt.Frame()
	if r, _ := rowBox(l, 50); r != before {
		t.Errorf("rows above grew: row 50 moved from %v to %v", before, r)
	}
	tt.MoveTo(Point{100, 100})
	for range 100 {
		tt.Scroll(Point{100, 100}, 0, -40)
		checkRows(t, l)
	}
	if r, _ := rowBox(l, 0); r.Y != 0 || l.v.anchor != 0 || l.v.off != 0 {
		t.Errorf("at the top: row 0 at %v, row %d first, %v into it", r.Y, l.v.anchor, l.v.off)
	}
}

// A list whose few rows leave room, justified to its end, shows them at
// its bottom, within its padding.
func TestListJustifyEnd(t *testing.T) {
	var l *ListElement[int, int]
	NewTester(func() {
		l = List(ints(3), self, laBoxRow(func(int) float32 { return 50 })).
			Style(style.Grow(1), style.Justify(style.End), style.Padding(8)).RowStyle(laFlat)
	}, 300, 400)
	for i := range 3 {
		if r, _ := rowBox(l, i); r.Y != 400-8-50*float32(3-i) {
			t.Errorf("row %d is at %v", i, r.Y)
		}
	}
}

// Rows follow each other a gap apart, inside the list's padding and
// border, through to the end, where the content is as tall as all of
// them.
func TestListGapAndPadding(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(100), self, laBoxRow(laVaried)).Style(
			style.Gap(6), style.Padding(12, 4), style.BorderWidth(1), style.BorderColor(style.RGB(0, 0, 0)),
		).RowStyle(laFlat)
	}, 300, 400)
	if r, _ := rowBox(l, 0); r.Y != 13 || r.X != 5 || r.W != 300-10 {
		t.Errorf("row 0 is at %v", r)
	}
	checkRows(t, l)
	var sum float32
	for i := range 100 {
		sum += laVaried(i)
	}
	tt.MoveTo(Point{100, 100})
	for range 1000 {
		if l.AtEnd() {
			break
		}
		tt.Scroll(Point{100, 100}, 0, 100)
		checkRows(t, l)
	}
	if want := float32(sum + 6*99); l.ContentHeight() != want {
		t.Errorf("the rows are %v high, not %v", l.ContentHeight(), want)
	}
	if r, _ := rowBox(l, 99); r.Y+r.H != 400-13 {
		t.Errorf("at the end, the last row ends at %v", r.Y+r.H)
	}
}

// Older items loading above in the frame the wheel scrolls, as while the
// user scrolls up: the rows shown move by the wheel alone.
func TestListScrollAndRowsAboveInOneFrame(t *testing.T) {
	ids := make([]int, 200)
	for i := range ids {
		ids[i] = 1000 + i
	}
	items := NewSignalFunc(ids, nil)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(items, self, func(id int, r ListRow) {
			Box().Style(style.Height(30)).Children(func() { Textf("Item %d", id) })
		})
	}, 300, 400)
	l.ScrollTo(100, style.Start)
	tt.Frame()
	tt.MoveTo(Point{100, 100})
	before, _ := tt.Find("Item 1101")
	older := make([]int, 50)
	for i := range older {
		older[i] = 500 + i
	}
	items.Set(append(older, ids...))
	tt.Scroll(Point{100, 100}, 0, 10)
	if r, ok := tt.Find("Item 1101"); !ok || r.Y != before.Y-10 {
		t.Errorf("50 rows above and 10 DIPs down: item 1101 went from %v to %v (%v)", before, r, ok)
	}
}

// End, and a ScrollState scrolled past the end, show the last row at the
// bottom, though the last rows are taller than the heights known
// estimate them.
func TestListEndShowsTheEnd(t *testing.T) {
	sc := NewScrollState()
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(2000), self, laBoxRow(func(i int) float32 {
			if i >= 1000 {
				return 100
			}
			return 20
		})).Style(laFlat).RowStyle(laFlat)
		l.TrackScroll(sc)
	}, 300, 400)
	tt.MoveTo(Point{100, 100})
	tt.Key(0, KeyEnd)
	if r, _ := rowBox(l, 1999); !l.AtEnd() || r.Y+r.H != 400 {
		t.Errorf("End: at the end %v, the last row ends at %v", l.AtEnd(), r.Y+r.H)
	}
	tt.Key(0, KeyHome)
	if first, _ := l.Visible(); first != 0 {
		t.Fatalf("Home: row %d first", first)
	}
	sc.ScrollTo(0, math.MaxFloat32)
	tt.Frame()
	if r, _ := rowBox(l, 1999); !l.AtEnd() || r.Y+r.H != 400 {
		t.Errorf("ScrollState at the end: at the end %v, the last row ends at %v", l.AtEnd(), r.Y+r.H)
	}
}

// A chat read upward from its end, through rows never measured, every
// fifth ten times as tall as the others: the wheel moves the rows by as
// much as it scrolls, and Page Up by a page less a line.
func TestListScrollsByTheStepIntoRowsNotMeasured(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(5000), self, laBoxRow(func(i int) float32 {
			if i%5 == 0 {
				return 240
			}
			return 24
		})).Style(laFlat).RowStyle(laFlat).FollowEnd()
	}, 300, 400)
	tt.MoveTo(Point{100, 100})
	for k, step := range []float32{-120, -200, -120, -37, -200, -120, -200, -5, -300, -120} {
		first, _ := l.Visible()
		before, _ := rowBox(l, first)
		tt.Scroll(Point{100, 100}, 0, step)
		if r, _ := rowBox(l, first); r.Y != before.Y-step {
			t.Fatalf("step %d, %v DIPs: row %d moved from %v to %v", k, step, first, before.Y, r.Y)
		}
		checkRows(t, l)
	}
	for range 5 {
		first, _ := l.Visible()
		before, _ := rowBox(l, first)
		tt.Key(0, KeyPageUp)
		if r, _ := rowBox(l, first); r.Y != before.Y+360 {
			t.Fatalf("Page Up: row %d moved from %v to %v", first, before.Y, r.Y)
		}
	}
}

// A ScrollState scrolled before the list shows starts it there.
func TestListTrackScrollBeforeTheFirstFrame(t *testing.T) {
	sc := NewScrollState()
	sc.ScrollTo(0, 10000)
	tt := NewTester(func() {
		List(ints(1000), self, textRow).RowHeight(20).Style(laFlat).RowStyle(laFlat).TrackScroll(sc)
	}, 300, 400)
	if r, ok := tt.Find("Row 500"); !ok || r.Y != 0 || sc.Y() != 10000 {
		t.Errorf("set to 10000 before the list showed: row 500 at %v (%v), the state %v", r.Y, ok, sc.Y())
	}
}

// The focus, kept in a row scrolled far out of view, comes into view in
// one frame without a gap among the rows.
func TestListRevealsAFarRowWithoutAGap(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(1000), self, func(i int, r ListRow) {
			Row().Style(style.Height(float32(40 + i%3*10))).Children(func() { Button(fmt.Sprint("Button ", i)) })
		}).Style(laFlat).RowStyle(laFlat)
	}, 300, 400)
	if err := tt.Click("Button 3"); err != nil {
		t.Fatal(err)
	}
	focus := tt.e.focused
	l.ScrollTo(250, style.Start)
	tt.Frame()
	if first, _ := l.Visible(); first < 200 {
		t.Fatalf("scrolled to row %d", first)
	}
	tt.e.reveal(focus)
	tt.Frame()
	checkRows(t, l)
	if f := tt.e.absRect(focus); tt.e.focused != focus || f.Y < -0.01 || f.Y+f.H > 400.01 {
		t.Errorf("the focus is at %+v", f)
	}
}

// Tab through the rows' buttons scrolls each into view.
func TestListTabRevealsRows(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(1000), self, func(i int, r ListRow) {
			Row().Style(style.Height(float32(44 + i%3*10))).Children(func() { Button(fmt.Sprint("Button ", i)) })
		}).Style(laFlat).RowStyle(laFlat)
	}, 300, 400)
	for k := range 60 {
		tt.Key(0, KeyTab)
		f := tt.e.absRect(tt.e.focused)
		if tt.e.focused == 0 || f.Y < 0 || f.Y+f.H > 400 {
			t.Fatalf("Tab %d: the focus is at %+v", k, f)
		}
		checkRows(t, l)
	}
	if first, _ := l.Visible(); first < 40 {
		t.Errorf("tabbed through 60 rows, the list shows row %d first", first)
	}
}

// laThumb returns the middle of the list's vertical thumb.
func laThumb(tt *Tester, l Element) (Point, scrollGeometry) {
	g := tt.e.barGeometry(l.node(), tt.e.absRect(l.node()))
	return Point{g.v.X + g.v.W/2, g.v.Y + g.v.H/2}, g
}

// A drag of the thumb to the bottom of its track shows the last row at
// the list's bottom, through rows of varied heights.
func TestListScrollBarDragReachesTheEnd(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(5000), self, laBoxRow(laVaried)).Style(laFlat).RowStyle(laFlat)
	}, 300, 400)
	tt.MoveTo(Point{150, 200})
	at, g := laThumb(tt, l.Element)
	if !g.vertical {
		t.Fatal("no bar")
	}
	tt.MoveTo(at)
	tt.Press(at, 0)
	for k := 1; k <= 40; k++ {
		tt.MoveTo(Point{at.X, at.Y + float32(k)*10})
		checkRows(t, l)
	}
	tt.Release(Point{at.X, at.Y + 400})
	if r, _ := rowBox(l, 4999); !l.AtEnd() || r.Y+r.H != 400 {
		t.Errorf("dragged to the end: at the end %v, the last row ends at %v", l.AtEnd(), r.Y+r.H)
	}
}

// A drag of the thumb moves through the rows as far as the pointer moves
// along the track, though the rows measured meanwhile turn out much
// shorter than estimated from the tall rows at the top.
func TestListScrollBarDragFollowsThePointerAsEstimatesChange(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(5000), self, laBoxRow(func(i int) float32 {
			if i < 8 {
				return 300
			}
			return 20
		})).Style(laFlat).RowStyle(laFlat)
	}, 300, 400)
	tt.MoveTo(Point{150, 200})
	at, g := laThumb(tt, l.Element)
	travel := g.vTrack.H - g.v.H - 4
	tt.MoveTo(at)
	tt.Press(at, 0)
	last := -1
	for k := 1; float32(k)*8 < travel; k++ {
		tt.MoveTo(Point{at.X, at.Y + float32(k)*8})
		first, _ := l.Visible()
		if first <= last || l.AtEnd() {
			t.Fatalf("%.0f%% along the track: the first row in view is %d after %d, at the end %v", 100*float32(k)*8/travel, first, last, l.AtEnd())
		}
		last = first
		checkRows(t, l)
		// The thumb shows as far along the track as the offset is
		// through the content.
		along := float32(k) * 8 / travel
		off, content, view := l.v.bar()
		if through := float32(off / (content - view)); abs32(along-through) > 0.02 {
			t.Errorf("%.0f%% along the track, the offset is %.0f%% through the content", 100*along, 100*through)
		}
	}
	tt.MoveTo(Point{at.X, at.Y + travel})
	tt.Release(Point{at.X, at.Y + travel})
	if r, _ := rowBox(l, 4999); !l.AtEnd() || r.Y+r.H != 400 {
		t.Errorf("dragged to the end: the last row ends at %v", r.Y+r.H)
	}
}

// A list made again, as a page shown again, keeps its place in a
// ScrollState; one made without a state, or with a new one, starts at its
// start.
func TestListKeepsPlaceWhenBuiltAnew(t *testing.T) {
	sc := NewScrollState()
	show := NewSignal(true)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		Show(show, func() {
			l = List(ints(1000), self, laBoxRow(laVaried)).Style(laFlat).RowStyle(laFlat)
			l.TrackScroll(sc)
		}, func() { Text("Another page") })
	}, 300, 400)
	l.ScrollTo(500, style.Start)
	tt.Frame()
	before, _ := rowBox(l, 500)
	show.Set(false)
	tt.Frame()
	show.Set(true)
	tt.Frame()
	if r, ok := rowBox(l, 500); !ok || r != before {
		t.Errorf("shown again: row 500 moved from %v to %v (%v)", before, r, ok)
	}
	checkRows(t, l)
}

// A list made anew with a new ScrollState, as an app shows other rows,
// starts at its start, though the list before it was scrolled.
func TestListNewStateStartsAtTheStart(t *testing.T) {
	page := NewSignal(0)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		Dynamic(func() {
			page.Get()
			l = List(ints(1000), self, laBoxRow(laVaried)).Style(laFlat).RowStyle(laFlat)
			l.TrackScroll(NewScrollState())
		})
	}, 300, 400)
	l.ScrollTo(500, style.Start)
	tt.Frame()
	if first, _ := l.Visible(); first < 400 {
		t.Fatalf("scrolled to row %d", first)
	}
	page.Set(1)
	tt.Frame()
	if first, _ := l.Visible(); first != 0 {
		t.Errorf("a new ScrollState shows row %d first", first)
	}
	checkRows(t, l)
}

// One list showing the place of each page, a ScrollState a page.
func TestListOfManyStates(t *testing.T) {
	pages := [2]*ScrollState{NewScrollState(), NewScrollState()}
	page := NewSignal(0)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		Dynamic(func() {
			p := page.Get()
			l = List(ints(1000), self, func(i int, r ListRow) {
				Textf("Page %d row %d", p, i)
			}).RowHeight(20).Style(laFlat).RowStyle(laFlat)
			l.TrackScroll(pages[p])
		})
	}, 300, 400)
	l.ScrollTo(500, style.Start)
	tt.Frame()
	page.Set(1)
	tt.Frame()
	if r, ok := tt.Find("Page 1 row 0"); !ok || r.Y != 0 {
		t.Errorf("page 1 shows from %v (%v)", r.Y, ok)
	}
	page.Set(0)
	tt.Frame()
	if r, ok := tt.Find("Page 0 row 500"); !ok || r.Y != 0 {
		t.Errorf("back on page 0: row 500 at %v (%v)", r.Y, ok)
	}
}

// A list moved to another window, as a tab torn off into its own, keeps
// its place through its ScrollState.
func TestListStateMovesToAnotherWindow(t *testing.T) {
	sc := NewScrollState()
	list := func() {
		List(ints(1000), self, textRow).RowHeight(20).Style(laFlat).RowStyle(laFlat).TrackScroll(sc)
	}
	first := NewTester(list, 200, 200)
	sc.ScrollTo(0, 200*20)
	first.Frame()
	if r, ok := first.Find("Row 200"); !ok || r.Y != 0 {
		t.Fatalf("scrolled to row 200: at %v (%v)", r.Y, ok)
	}
	second := NewTester(list, 200, 200)
	if r, ok := second.Find("Row 200"); !ok || r.Y != 0 {
		t.Errorf("the moved list shows row 200 at %v (%v)", r.Y, ok)
	}
}

// The heights kept by blocks against heights kept row by row.
func TestListHeights(t *testing.T) {
	const n = 1000
	hs := rowHeights{def: 32}
	hs.resize(n)
	want := make([]float64, n)
	known := make([]bool, n)
	model := func(i int) float64 {
		if known[i] {
			return want[i]
		}
		sum, count := 0.0, 0
		for j := range n {
			if known[j] {
				sum += want[j]
				count++
			}
		}
		if count == 0 {
			return 32
		}
		return sum / float64(count)
	}
	check := func(step string) {
		t.Helper()
		for i := 0; i <= hs.n; i += 37 {
			top := 0.0
			for j := range i {
				top += model(j) + 2
			}
			if d := hs.top(i, 2) - top; d > 1e-6 || d < -1e-6 {
				t.Fatalf("%s: row %d starts at %v, not %v", step, i, hs.top(i, 2), top)
			}
			if i < hs.n {
				if r := hs.rowAt(top+model(i)/2, 2); r != i {
					t.Fatalf("%s: the middle of row %d is row %d", step, i, r)
				}
			}
		}
	}
	check("unmeasured")
	for k := range 300 {
		i := k * 7919 % n
		h := float32(10 + k%13)
		hs.set(i, h)
		want[i], known[i] = float64(h), true
	}
	check("measured")
	hs.resize(500)
	for i := 500; i < n; i++ {
		known[i] = false
	}
	if hs.top(1000, 0) != hs.top(500, 0) {
		t.Error("resized: rows past the end")
	}
	check("resized")
	hs.clear()
	if hs.estimate() != 32 || hs.top(10, 0) != 320 {
		t.Errorf("cleared: estimate %v", hs.estimate())
	}
}

// A list following its end starts there, among rows of varied heights.
func TestListFollowEndStartsAtTheEnd(t *testing.T) {
	var l *ListElement[int, int]
	NewTester(func() {
		l = List(ints(1000), self, laBoxRow(laVaried)).Style(laFlat).RowStyle(laFlat).FollowEnd()
	}, 300, 400)
	if r, _ := rowBox(l, 999); r.Y+r.H != 400 || !l.AtEnd() {
		t.Errorf("the first frame: the last row ends at %v, at the end %v", r.Y+r.H, l.AtEnd())
	}
	checkRows(t, l)
}

// A list grown taller, as a banner above it closes and the window
// grows, shows rows to its end without telling EndReached, which only
// the user's scrolling calls; nor does a list whose rows fit it from the
// start.
func TestListEndReachedNotByResizing(t *testing.T) {
	banner := NewSignal(true)
	var reached []int
	var l *ListElement[int, int]
	tt := NewTester(func() {
		Column().Style(style.Height(style.Fill)).Children(func() {
			Show(banner, func() { Box().Style(style.Height(300), style.NoShrink(true)) })
			l = List(ints(100), self, textRow).RowHeight(20).Style(style.Grow(1), style.Padding(0)).RowStyle(laFlat).
				EndReached(func(last int) { reached = append(reached, last) })
		})
	}, 300, 400)
	tt.MoveTo(Point{100, 350})
	for range 6 {
		tt.Scroll(Point{100, 350}, 0, 100)
	}
	if _, last := l.Visible(); last >= 90 {
		t.Fatalf("rows to %d in view", last)
	}
	banner.Set(false)
	tt.Frame()
	tt.Resize(300, 2400)
	tt.Frame()
	if _, last := l.Visible(); last != 100 || len(reached) != 0 {
		t.Fatalf("the list grew taller, rows to %d in view: called with %v", last, reached)
	}
	var short []int
	NewTester(func() {
		List(ints(5), self, textRow).RowHeight(20).EndReached(func(last int) { short = append(short, last) })
	}, 300, 400)
	if len(short) != 0 {
		t.Errorf("five rows: called with %v", short)
	}
}
