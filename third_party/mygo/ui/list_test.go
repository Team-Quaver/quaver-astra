package ui

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// ints returns the items 0 to n-1.
func ints(n int) []int {
	s := make([]int, n)
	for i := range s {
		s[i] = i
	}
	return s
}

func self(i int) int { return i }

// varied is a height for row i: rows of different heights.
func varied(i int) float32 { return float32(20 + (i*7)%23) }

// textRow makes a row showing "Row i".
func textRow(i int, r ListRow) { Textf("Row %d", i) }

// Scrolling to the end of a list whose rows are all zero high mounts
// a bounded number of rows in the frame, not one per row above the
// target: the walk up measures past a cap with estimates instead of
// mounting. The bound is the walk cap plus the placement cap
// (4096 rows each, plus overscan slack) for that first frame.
func TestListScrollToZeroHeightRowsMountsBounded(t *testing.T) {
	const n = 16000
	made := 0
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(n), self, func(i int, r ListRow) {
			made++
			Box().Style(style.Height(0))
		}).Style(style.Padding(0), style.Gap(0))
	}, 300, 400)
	made = 0
	l.ScrollTo(n-1, style.End)
	tt.Frame()
	if made > 9000 {
		t.Errorf("ScrollTo the end of %d zero-height rows mounted %d rows in one frame, want bounded by the row cap", n, made)
	}
}

// Scrolling to the end of a mixed list (tall rows, then a bulk of
// zero-height ones) lands the tall rows in view even though the walk
// up passes its mount cap and re-aims over the next frames.
func TestListScrollToMixedHeightsLands(t *testing.T) {
	const n = 16000
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(n), self, func(i int, r ListRow) {
			h := float32(0)
			if i < 100 {
				h = 30
			}
			Box().Style(style.Height(h))
		}).Style(style.Padding(0), style.Gap(0))
	}, 300, 400)
	l.ScrollTo(n-1, style.End)
	for range 20 {
		tt.Frame()
	}
	r, ok := rowBox(l, 99)
	if !ok || r.Y < 0 || r.Y+r.H > 400 {
		t.Errorf("row 99 box=%v ok=%v, want it in the view at the end", r, ok)
	}
}

// Wheel-up into the tall rows from deep in the zero bulk lands them
// in view, re-aiming past the mount cap over frames.
func TestListWheelUpMixedHeightsLands(t *testing.T) {
	const n = 16000
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(n), self, func(i int, r ListRow) {
			h := float32(0)
			if i < 100 {
				h = 30
			}
			Box().Style(style.Height(h))
		}).Style(style.Padding(0), style.Gap(0))
	}, 300, 400)
	l.v.anchor = 12000
	tt.Scroll(Point{X: 150, Y: 200}, 0, -100)
	for range 20 {
		tt.Frame()
	}
	r, ok := rowBox(l, 99)
	if !ok || r.Y < 0 || r.Y >= 400 {
		t.Errorf("row 99 box=%v ok=%v after wheel-up, want it in the view", r, ok)
	}
}

func mixedZeroList(n int) (*ListElement[int, int], *Tester) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(n), self, func(i int, r ListRow) {
			h := float32(0)
			if i < 100 {
				h = 30
			}
			Box().Style(style.Height(h))
		}).Style(style.Padding(0), style.Gap(0))
	}, 300, 400)
	return l, tt
}

// The mixed landing at a larger scale: re-aims keep converging past
// sixteen frames until the tall rows fill the view.
func TestListScrollToMixedHeightsLandsLarge(t *testing.T) {
	l, tt := mixedZeroList(60000)
	l.ScrollTo(59999, style.End)
	for range 40 {
		tt.Frame()
	}
	r, ok := rowBox(l, 99)
	if !ok || r.Y < 0 || r.Y+r.H > 400 {
		t.Errorf("row 99 box=%v ok=%v at 60000 rows, want it in the view at the end", r, ok)
	}
}

// A user scroll during a retained want wins: the re-aim must not
// fight the wheel for frames afterward.
func TestListScrollToRetentionUserScrollWins(t *testing.T) {
	l, tt := mixedZeroList(16000)
	l.ScrollTo(15999, style.End)
	tt.Frame()
	tt.Scroll(Point{X: 150, Y: 200}, 0, -100)
	for range 20 {
		tt.Frame()
	}
	// The wheel-up landing itself, not the retained End landing.
	if l.v.anchor != 96 {
		t.Errorf("anchor=%d after a user scroll during retention, want the user's 96", l.v.anchor)
	}
}

// Wheel-up then wheel-down netting to zero returns near the start,
// residual travel included.
func TestListWheelReversalDuringRetention(t *testing.T) {
	l, tt := mixedZeroList(16000)
	l.v.anchor = 12000
	tt.Scroll(Point{X: 150, Y: 200}, 0, -100)
	tt.Frame()
	if l.v.upLeft <= 0 {
		t.Fatalf("no wheel travel retained past the cap: upLeft=%v", l.v.upLeft)
	}
	l.ScrollBy(100)
	if l.v.upLeft != 0 || l.v.off != 0 {
		t.Errorf("reversal netting: off=%v upLeft=%v, want the residual consumed", l.v.off, l.v.upLeft)
	}
}

// A tall cluster in the middle of zero rows: ScrollTo the end lands
// it in view by coverage, not by an estimate that reads the bulk as
// the cluster's height.
func TestListScrollToMidClusterLands(t *testing.T) {
	const n = 16000
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(n), self, func(i int, r ListRow) {
			h := float32(0)
			if i >= 5000 && i < 5100 {
				h = 30
			}
			Box().Style(style.Height(h))
		}).Style(style.Padding(0), style.Gap(0))
	}, 300, 400)
	l.ScrollTo(n-1, style.End)
	for range 40 {
		tt.Frame()
	}
	r, ok := rowBox(l, 5099)
	if !ok || r.Y+r.H < 390 || r.Y+r.H > 400 {
		t.Errorf("row 5099 box=%v ok=%v, want it ending at the view's bottom", r, ok)
	}
}

// Recorded heights from another epoch (a wider window left these
// rows 3 high; they are 30) are not trusted as measured: the walk
// mounts them fresh and lands the tall rows.
func TestListScrollToStaleHeightsLands(t *testing.T) {
	l, tt := mixedZeroList(16000)
	for i := range 100 {
		l.v.hs.set(i, 3)
	}
	l.ScrollTo(15999, style.End)
	for range 40 {
		tt.Frame()
	}
	r, ok := rowBox(l, 99)
	if !ok || r.Y < 0 || r.Y+r.H > 400 {
		t.Errorf("row 99 box=%v ok=%v with planted stale heights, want it in view", r, ok)
	}
}

// Rows that grew by a signal while they were not made: ScrollTo at
// the end of one measures them as they are now, not as recorded when
// they last showed, and lands it at the view's bottom.
func TestListScrollToRemeasuresRowsGrownAway(t *testing.T) {
	tall := NewSignal(false)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(500), self, func(i int, r ListRow) {
			h := float32(20)
			if tall.Get() {
				h = 40
			}
			Box().Style(style.Height(h))
		}).Style(style.Padding(0), style.Gap(0))
	}, 300, 400)
	l.ScrollTo(300, style.End)
	tt.Frame()
	l.ScrollTo(0, style.Start)
	tt.Frame()
	tall.Set(true)
	tt.Frame()
	l.ScrollTo(300, style.End)
	tt.Frame()
	if r, ok := rowBox(l, 300); !ok || r.Y+r.H != 400 {
		t.Errorf("row 300 box=%v ok=%v, want it ending at the view's bottom", r, ok)
	}
}

// placed returns the rows of a list made, in the order of their indexes,
// with their boxes in the window.
func placed[T any, K comparable](l *ListElement[T, K]) (idx []int, boxes []Rect) {
	var rows []*vrow[T, K]
	for _, r := range l.v.rows {
		rows = append(rows, r)
	}
	slices.SortFunc(rows, func(a, b *vrow[T, K]) int { return a.i - b.i })
	for _, r := range rows {
		idx = append(idx, r.i)
		boxes = append(boxes, l.c.e.absRect(r.node))
	}
	return idx, boxes
}

// checkRows checks that the rows made follow each other without a gap,
// and cover the list's view, or reach its end.
func checkRows[T any, K comparable](t *testing.T, l *ListElement[T, K]) {
	t.Helper()
	idx, boxes := placed(l)
	// Those around the view: not a row kept out of it for the focus.
	for k := 0; k < len(idx); k++ {
		if idx[k] < l.v.first-l.v.overscan || idx[k] >= l.v.last+l.v.overscan {
			idx, boxes = slices.Delete(idx, k, k+1), slices.Delete(boxes, k, k+1)
			k--
		}
	}
	if len(idx) == 0 {
		if l.v.n > 0 {
			t.Fatalf("no rows of %d", l.v.n)
		}
		return
	}
	gap := l.v.gap
	for k := 1; k < len(idx); k++ {
		if idx[k] != idx[k-1]+1 {
			t.Fatalf("rows %d and %d made, not those between", idx[k-1], idx[k])
		}
		if want := boxes[k-1].Y + boxes[k-1].H + gap; abs32(boxes[k].Y-want) > 0.01 {
			t.Fatalf("row %d at %v, want %v after row %d at %v", idx[k], boxes[k].Y, want, idx[k-1], boxes[k-1])
		}
	}
	view := l.Bounds()
	st := l.c.e.style(l.id)
	pl, pt, _, pb := st.edges()
	_ = pl
	top, bottom := view.Y+pt, view.Y+view.H-pb
	first, last := 0, len(idx)-1
	for first < last && boxes[first].Y+boxes[first].H+gap <= top {
		first++
	}
	if boxes[first].Y > top+0.01 {
		t.Fatalf("row %d, the first in view, at %v below the top %v", idx[first], boxes[first].Y, top)
	}
	if end := boxes[last].Y + boxes[last].H; end < bottom-0.01 && idx[last] != l.v.n-1 {
		t.Fatalf("row %d, the last made, ends at %v above the bottom %v", idx[last], end, bottom)
	}
}

// rowBox returns the box of the row of index i, if it is made.
func rowBox[T any, K comparable](l *ListElement[T, K], i int) (Rect, bool) {
	for _, r := range l.v.rows {
		if r.i == i {
			return l.c.e.absRect(r.node), true
		}
	}
	return Rect{}, false
}

func TestListMakesOnlyTheRowsInView(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(1_000_000), self, textRow).RowHeight(20)
	}, 300, 400) // a view of 400: 20 rows
	if n := len(l.v.rows); n != 20+virtualOverscan {
		t.Errorf("%d rows made of a million, want the 20 in view and %d below", n, virtualOverscan)
	}
	if got := tt.Texts(); got[0] != "Row 0" || len(got) != 22 {
		t.Errorf("texts %q", got)
	}
	if b := l.v.hs.measured(); b != 0 {
		t.Errorf("%d blocks of heights for rows of one height", b)
	}
	if len(tt.e.nodes) > 100 {
		t.Errorf("%d nodes for a million rows", len(tt.e.nodes))
	}
	checkRows(t, l)
}

func TestListScrollMakesOnlyTheRowsComing(t *testing.T) {
	var l *ListElement[int, int]
	made := 0
	tt := NewTester(func() {
		Column().Style(style.Height(style.Fill)).Children(func() {
			Text("Header")
			l = List(ints(1_000_000), self, func(i int, r ListRow) {
				made++
				Textf("Row %d", i)
			}).RowHeight(20)
		})
	}, 300, 400)
	tt.MoveTo(Point{100, 200})
	// Steady: the rows above made as the overscan fills.
	tt.Scroll(Point{100, 200}, 0, 100)
	for step := range 50 {
		before, madeBefore, nodes := tt.Stats(), made, len(tt.e.nodes)
		tt.Scroll(Point{100, 200}, 0, 40) // two rows
		d := diff(tt.Stats(), before)
		if made-madeBefore != 2 || d.Made != 4 {
			t.Fatalf("step %d: made %d rows, %d nodes; want 2 rows of 2 nodes", step, made-madeBefore, d.Made)
		}
		// The rows coming are laid out, and nothing else: not the column,
		// not the window.
		if d.Arranged != 2 || d.Shaped != 2 {
			t.Fatalf("step %d: arranged %d, shaped %d: want the two rows coming", step, d.Arranged, d.Shaped)
		}
		if d.Bindings != 0 {
			t.Fatalf("step %d: ran %d bindings", step, d.Bindings)
		}
		if d.Painted > 2*len(l.v.rows)+6 {
			t.Fatalf("step %d: painted %d nodes, with %d rows made", step, d.Painted, len(l.v.rows))
		}
		// Memory stays flat: the nodes of the rows gone are made again.
		if len(tt.e.nodes) > nodes+4 && step > 2 {
			t.Fatalf("step %d: %d nodes, %d before", step, len(tt.e.nodes), nodes)
		}
		checkRows(t, l)
	}
	if len(l.v.rows) > 30 {
		t.Errorf("%d rows made", len(l.v.rows))
	}
	// Nothing changes: no frame is asked for once what the scroll moved
	// is painted, and a frame does nothing.
	tt.Frame()
	if tt.e.asked {
		t.Errorf("an idle list asks for frames")
	}
	before := tt.Stats()
	tt.Frame()
	if d := diff(tt.Stats(), before); d.Measured+d.Arranged+d.Painted+d.Made+d.Bindings != 0 {
		t.Errorf("an idle frame: %+v", d)
	}
}

func TestListVariableHeights(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(10000), self, func(i int, r ListRow) {
			Box().Style(style.Height(varied(i))).Children(func() { Textf("Row %d", i) })
		}).Style(style.Padding(0))
	}, 300, 400)
	if first, last := l.Visible(); first != 0 || last < 10 {
		t.Fatalf("shows rows %d to %d", first, last)
	}
	checkRows(t, l)
	// The wheel moves the rows by as much as it scrolls.
	r5, _ := rowBox(l, 5)
	tt.Scroll(Point{100, 100}, 0, 37.5)
	if r, _ := rowBox(l, 5); r.Y != r5.Y-37.5 {
		t.Errorf("scrolled 37.5: row 5 moved from %v to %v", r5.Y, r.Y)
	}
	checkRows(t, l)
	// Far down, then back up through rows measured on the way.
	for range 200 {
		tt.Scroll(Point{100, 100}, 0, 300)
		checkRows(t, l)
	}
	for range 401 {
		tt.Scroll(Point{100, 100}, 0, -150)
		checkRows(t, l)
	}
	if first, _ := l.Visible(); first != 0 || l.v.off != 0 {
		t.Errorf("back at the top: row %d first, %v into it", first, l.v.off)
	}
	if r, _ := rowBox(l, 0); r.Y != 0 {
		t.Errorf("back at the top, row 0 is at %v", r.Y)
	}
	// Heights are kept for the rows measured only.
	if b := l.v.hs.measured(); b == 0 || b > 10000/heightBlock {
		t.Errorf("%d blocks of heights", b)
	}
}

func TestListFillsTheFirstFrame(t *testing.T) {
	// Rows far smaller than the estimate: the list makes more as it lays
	// out, and the first frame shows no gap.
	var l *ListElement[int, int]
	NewTester(func() {
		l = List(ints(1000), self, func(i int, r ListRow) {
			Box().Style(style.Height(3))
		}).Style(style.Padding(0)).RowStyle(style.Padding(0))
	}, 300, 400)
	if first, last := l.Visible(); first != 0 || last < 133 {
		t.Errorf("the first frame shows rows %d to %d of 3 DIPs in 400", first, last)
	}
	checkRows(t, l)
}

func TestListHugeScrollsByFractions(t *testing.T) {
	// 50 million rows of 20 DIPs: a billion DIPs of content, which float32
	// counts in steps of 64.
	const n = 50_000_000
	items := ints(n)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(items, self, func(i int, r ListRow) {}).RowHeight(20).Style(style.Padding(0))
	}, 300, 400)
	l.ScrollTo(n/2, style.Start)
	tt.Frame()
	if r, ok := rowBox(l, n/2); !ok || r.Y != 0 {
		t.Fatalf("scrolled to row %d: it is at %v (%v)", n/2, r.Y, ok)
	}
	if y, _, _ := l.v.bar(); y != n/2*20 {
		t.Errorf("the offset is %v", y)
	}
	for k := 1; k <= 3; k++ {
		tt.Scroll(Point{100, 100}, 0, 0.25)
		if r, _ := rowBox(l, n/2); r.Y != -0.25*float32(k) {
			t.Errorf("scrolled by %v: the row is at %v", 0.25*float32(k), r.Y)
		}
	}
	checkRows(t, l)
	l.ScrollTo(n-1, style.End)
	tt.Frame()
	if r, _ := rowBox(l, n-1); r.Y+r.H != 400 {
		t.Errorf("at the end, the last row ends at %v", r.Y+r.H)
	}
	// Past the end the wheel does nothing.
	tt.Scroll(Point{100, 100}, 0, 100)
	if r, _ := rowBox(l, n-1); r.Y+r.H != 400 {
		t.Errorf("past the end, the last row ends at %v", r.Y+r.H)
	}
}

func TestListScrollTo(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(1000), self, func(i int, r ListRow) {
			Box().Style(style.Height(varied(i)))
		}).Style(style.Padding(0))
	}, 300, 400)
	for _, c := range []struct {
		row   int
		align style.Alignment
	}{{500, style.Start}, {700, style.End}, {300, style.Center}, {999, style.Start}, {0, style.End}, {42, 0}} {
		l.ScrollTo(c.row, c.align)
		tt.Frame()
		r, ok := rowBox(l, c.row)
		if !ok {
			t.Fatalf("scrolled to row %d: not made", c.row)
		}
		switch {
		case c.align == style.Start && c.row == 999:
			if r.Y+r.H != 400 {
				t.Errorf("the last row at the top: it ends at %v, want at the bottom", r.Y+r.H)
			}
		case c.align == style.Start && r.Y != 0, c.align == style.End && c.row > 0 && r.Y+r.H != 400:
			t.Errorf("scrolled to row %d at %v: it is at %v", c.row, c.align, r)
		case c.align == style.End && c.row == 0 && r.Y != 0:
			t.Errorf("row 0 at the end: it is at %v", r)
		case c.align == style.Center && abs32(r.Y+r.H/2-200) > 0.5:
			t.Errorf("row %d in the middle: it is at %v", c.row, r)
		case c.align == 0 && (r.Y < 0 || r.Y+r.H > 400):
			t.Errorf("row %d shown: it is at %v", c.row, r)
		}
		checkRows(t, l)
	}
}

type msg struct {
	id   int
	text string
}

func TestListKeepsPlaceAsRowsComeAbove(t *testing.T) {
	ids := make([]msg, 200)
	for i := range ids {
		ids[i] = msg{1000 + i, ""}
	}
	items := NewSignalFunc(ids, nil)
	made := map[int]int{}
	var l *ListElement[msg, int]
	tt := NewTester(func() {
		l = List(items, func(m msg) int { return m.id }, func(m msg, r ListRow) {
			made[m.id]++
			Box().Style(style.Height(30)).Children(func() { Textf("Item %d", m.id) })
		})
	}, 300, 400)
	l.ScrollTo(100, style.Start)
	tt.Frame()
	before, _ := tt.Find("Item 1100")
	// Older items load above: the list keeps showing the same items, and
	// keeps their rows.
	older := make([]msg, 50)
	for i := range older {
		older[i] = msg{500 + i, ""}
	}
	ids = append(older, ids...)
	items.Set(ids)
	tt.Frame()
	if r, ok := tt.Find("Item 1100"); !ok || r != before {
		t.Errorf("50 rows added above: item 1100 moved from %v to %v (%v)", before, r, ok)
	}
	if first, _ := l.Visible(); first != 150 {
		t.Errorf("the first row in view is %d", first)
	}
	if made[1100] != 1 || made[1101] != 1 {
		t.Errorf("rows made again as their indexes changed: %v", made)
	}
	items.Set(ids[10:]) // ten rows go away above
	tt.Frame()
	if r, ok := tt.Find("Item 1100"); !ok || r != before || made[1100] != 1 {
		t.Errorf("10 rows removed above: item 1100 moved from %v to %v (%v), made %d", before, r, ok, made[1100])
	}
	// An item changed under its key: its row is made anew.
	ids = slices.Clone(ids[10:])
	i := slices.IndexFunc(ids, func(m msg) bool { return m.id == 1101 })
	ids[i].text = "new"
	items.Set(ids)
	tt.Frame()
	if made[1101] != 2 || made[1100] != 1 {
		t.Errorf("made %d and %d", made[1101], made[1100])
	}
	checkRows(t, l)
}

func TestListRowsFollowTheirIndexes(t *testing.T) {
	items := NewSignalFunc([]string{"b", "c"}, nil)
	tt := NewTester(func() {
		List(items, func(s string) string { return s }, func(s string, r ListRow) {
			Text(func() string { return fmt.Sprint(r.Index(), s) })
		})
	}, 300, 400)
	items.Set([]string{"a", "b", "c"})
	tt.Frame()
	if got := tt.Texts(); !slices.Equal(got, []string{"0a", "1b", "2c"}) {
		t.Errorf("texts %q", got)
	}
}

func TestListSelection(t *testing.T) {
	sel := NewSignal(-1)
	activated := []int{}
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(500), self, func(i int, r ListRow) {
			Box().Style(style.Height(varied(i))).Children(func() { Textf("Row %d", i) })
		}).Select(sel).OnActivate(func(i int) { activated = append(activated, i) })
	}, 300, 400)
	if err := tt.Click("Row 2"); err != nil {
		t.Fatal(err)
	}
	if sel.Peek() != 2 || tt.e.focused != l.id {
		t.Fatalf("clicked row 2: chose %d, focus %v", sel.Peek(), tt.e.focused == l.id)
	}
	view := l.Bounds()
	// Down moves the choice, and the list shows it.
	for k := 3; k < 60; k++ {
		tt.Key(0, KeyDown)
		r, ok := rowBox(l, sel.Peek())
		if sel.Peek() != k || !ok || r.Y < view.Y || r.Y+r.H > view.Y+view.H {
			t.Fatalf("Down: chose %d, which is at %v (%v)", sel.Peek(), r, ok)
		}
	}
	tt.Key(0, KeyEnd)
	if r, _ := rowBox(l, 499); sel.Peek() != 499 || r.Y+r.H != view.Y+view.H {
		t.Errorf("End chose %d, the last row ends at %v", sel.Peek(), r.Y+r.H)
	}
	tt.Key(0, KeyHome)
	if r, _ := rowBox(l, 0); sel.Peek() != 0 || r.Y != view.Y {
		t.Errorf("Home chose %d, the first row is at %v", sel.Peek(), r.Y)
	}
	tt.Key(0, KeyUp)
	if sel.Peek() != 0 {
		t.Errorf("Up at the start chose %d", sel.Peek())
	}
	tt.Key(0, KeyEnter)
	tt.Key(0, KeyDown)
	r, _ := rowBox(l, 1)
	// A double click: its first click, then its second.
	for clicks := 1; clicks <= 2; clicks++ {
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(r.X + 5), Y: float64(r.Y + 5), Clicks: clicks})
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(r.X + 5), Y: float64(r.Y + 5)})
	}
	tt.Frame()
	if !slices.Equal(activated, []int{0, 1}) {
		t.Errorf("activated %v, want Enter on row 0 and a double click on row 1", activated)
	}
	// The app chooses: the list shows it.
	sel.Set(7)
	tt.Frame()
	if b, _ := rowBox(l, 7); tt.e.n(nodeOfRow(l, 7)).state&stateChecked == 0 {
		t.Errorf("row 7 at %v not shown chosen", b)
	}
	checkRows(t, l)
	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

// nodeOfRow returns the node of the row of index i.
func nodeOfRow[T any, K comparable](l *ListElement[T, K], i int) nodeID {
	for _, r := range l.v.rows {
		if r.i == i {
			return r.node
		}
	}
	return 0
}

func TestListSelectionChangesTwoRows(t *testing.T) {
	sel := NewSignal(10)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(1_000_000), self, textRow).RowHeight(20).Select(sel)
	}, 300, 600)
	tt.Focus("Row 0")
	before := tt.Stats()
	tt.Key(0, KeyDown)
	d := diff(tt.Stats(), before)
	// The selector's effect, and the two rows' bindings.
	if d.Bindings > 3 {
		t.Errorf("moving the choice ran %d bindings", d.Bindings)
	}
	if d.Painted > 8 || d.Measured != 0 || d.Made != 0 {
		t.Errorf("moving the choice: %+v", d)
	}
	if sel.Peek() != 11 {
		t.Errorf("chose %d", sel.Peek())
	}
	_ = l
}

func TestListSelectMany(t *testing.T) {
	set := NewSet[int]()
	sel := NewSignal(-1)
	tt := NewTester(func() {
		List(ints(100), self, textRow).RowHeight(20).Select(sel).SelectMany(set)
	}, 300, 600)
	has := func(want ...int) {
		t.Helper()
		got := set.PeekKeys()
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("chosen %v, want %v", got, want)
		}
		for i := range 20 {
			if tt.Checked(fmt.Sprint("Row ", i)) {
				t.Errorf("text checked")
			}
		}
	}
	tt.Click("Row 2")
	has(2)
	clickWith(tt, "Row 5", Cmd)
	has(2, 5)
	clickWith(tt, "Row 8", Shift)
	if macKeys {
		// On macOS in place of the rows it last chose, the click on 5.
		has(2, 5, 6, 7, 8)
		clickWith(tt, "Row 2", Cmd)
	} else {
		// Elsewhere in place of all others, as Explorer and Nautilus do.
		has(5, 6, 7, 8)
		clickWith(tt, "Row 2", Cmd)
		has(2, 5, 6, 7, 8)
		clickWith(tt, "Row 2", Cmd)
	}
	has(5, 6, 7, 8)
	tt.Click("Row 3")
	has(3)
	tt.Key(Shift, KeyDown)
	tt.Key(Shift, KeyDown)
	has(3, 4, 5)
	if sel.Peek() != 5 {
		t.Errorf("the keys move from %d", sel.Peek())
	}
	tt.Key(Shift, KeyUp)
	has(3, 4)
	tt.Key(Cmd, KeyA)
	if set.PeekLen() != 100 {
		t.Errorf("Cmd+A chose %d", set.PeekLen())
	}
	tt.Key(0, KeyDown)
	has(5)
	// Rows show what is chosen.
	for i := range 10 {
		if got := tt.e.n(nodeOfRowAt(tt, i)).state&stateChecked != 0; got != (i == 5) {
			t.Errorf("row %d shown chosen %v", i, got)
		}
	}
}

// nodeOfRowAt returns the row node holding the text "Row i".
func nodeOfRowAt(tt *Tester, i int) nodeID {
	id := tt.find(fmt.Sprint("Row ", i))
	for id != 0 && tt.e.n(tt.e.n(id).parent).flags&flagVirtual == 0 {
		id = tt.e.n(id).parent
	}
	return id
}

// clickWith clicks the element showing s with mods held.
func clickWith(tt *Tester, s string, mods Modifiers) {
	r, _ := tt.Find(s)
	p := r.Center()
	m := platform.Modifiers(mods)
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(p.X), Y: float64(p.Y), Clicks: 1, Mods: m})
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(p.X), Y: float64(p.Y), Mods: m})
	tt.Frame()
}

func TestListTypeToChoose(t *testing.T) {
	names := []string{"apple", "banana", "blueberry", "cherry", "cranberry", "date"}
	sel := NewSignal("")
	tt := NewTester(func() {
		List(names, func(s string) string { return s }, func(s string, r ListRow) { Text(s) }).
			Select(sel).RowLabel(func(s string) string { return s })
	}, 300, 400)
	tt.Click("apple")
	tt.Key(0, KeyC)
	if sel.Peek() != "cherry" {
		t.Errorf("c chose %q", sel.Peek())
	}
	tt.Key(0, KeyC)
	if sel.Peek() != "cranberry" {
		t.Errorf("c again chose %q", sel.Peek())
	}
	// A second later, a new word.
	tt.Advance(1100 * time.Millisecond)
	tt.Key(0, KeyB)
	tt.Key(0, KeyL)
	if sel.Peek() != "blueberry" {
		t.Errorf("bl chose %q", sel.Peek())
	}
	// A minute with no frame, as nothing changed: the letters typed
	// after it are one word still.
	tt.now = tt.now.Add(time.Minute)
	tt.h.clock = tt.now
	tt.Key(0, KeyC)
	tt.Key(0, KeyR)
	if sel.Peek() != "cranberry" {
		t.Errorf("cr after a while chose %q", sel.Peek())
	}
}

func TestListAccessibility(t *testing.T) {
	sel := NewSignal(3)
	tt := NewTester(func() {
		List(ints(1000), self, textRow).RowHeight(20).Select(sel).Label("Rows").
			RowLabel(func(i int) string { return fmt.Sprint("Item ", i) })
	}, 300, 400)
	tree := tt.accessTree()
	var list *platform.AccessNode
	items := 0
	for k := range tree.Nodes {
		n := &tree.Nodes[k]
		switch n.Role {
		case platform.RoleList:
			list = n
		case platform.RoleListItem:
			items++
			want := fmt.Sprint("Item ", n.PosInSet-1)
			if n.Label != want || n.SetSize != 1000 {
				t.Errorf("row %q, %d of %d", n.Label, n.PosInSet, n.SetSize)
			}
			if chosen := n.States&platform.AccessSelected != 0; chosen != (n.PosInSet == 4) {
				t.Errorf("row %d selected %v", n.PosInSet, chosen)
			}
		}
	}
	if list == nil || list.Label != "Rows" || list.SetSize != 1000 {
		t.Fatalf("the list: %+v", list)
	}
	if items == 0 || items > 30 {
		t.Errorf("%d rows told", items)
	}
}

func TestListSizedByItsRows(t *testing.T) {
	items := NewSignalFunc(ints(3), nil)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(items, self, textRow).RowHeight(20).Style(style.Grow(-1), style.Padding(0))
		Text("After")
	}, 300, 400)
	if r := l.Bounds(); r.H != 60 {
		t.Errorf("a list of 3 rows of 20 is %v high", r.H)
	}
	items.Set(ints(5))
	tt.Frame()
	if r := l.Bounds(); r.H != 100 {
		t.Errorf("5 rows: %v high", r.H)
	}
	if r, _ := tt.Find("After"); r.Y != 100 {
		t.Errorf("what follows the list is at %v", r.Y)
	}
	items.Set(ints(100))
	tt.Frame()
	if r := l.Bounds(); r.H >= 400 {
		t.Errorf("100 rows: %v high in 400", r.H)
	}
}

func TestListEmpty(t *testing.T) {
	items := NewSignalFunc[[]int](nil, nil)
	sel := NewSignal(0)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(items, self, textRow).Select(sel)
	}, 300, 400)
	tt.Focus("")
	tt.e.setFocus(l.id, true)
	tt.Key(0, KeyDown)
	tt.Scroll(Point{100, 100}, 0, 50)
	if len(tt.Texts()) != 0 {
		t.Errorf("texts %q", tt.Texts())
	}
	items.Set(ints(3))
	tt.Frame()
	if got := tt.Texts(); len(got) != 3 {
		t.Errorf("texts %q", got)
	}
	items.Set(nil)
	tt.Frame()
	if len(l.v.rows) != 0 || len(tt.Texts()) != 0 {
		t.Errorf("rows %d, texts %q", len(l.v.rows), tt.Texts())
	}
}

func TestListKeepsTheFocusedRow(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(1000), self, func(i int, r ListRow) {
			Button(fmt.Sprint("Open ", i))
		}).RowHeight(30)
	}, 300, 400)
	if err := tt.Focus("Open 1"); err != nil {
		t.Fatal(err)
	}
	focused := tt.e.focused
	tt.Scroll(Point{100, 100}, 0, 3000)
	if tt.e.focused != focused || tt.find("Open 1") == 0 {
		t.Errorf("the row with the focus went as it scrolled away")
	}
	checkRows(t, l)
	// Tab goes on from it to the next row made, in view.
	tt.Key(0, KeyTab)
	if r := tt.e.absRect(tt.e.focused); tt.e.focused == focused || r.Y < 0 || r.Y+r.H > 400 {
		t.Errorf("Tab: focus on %q at %v", tt.e.x(tt.e.focused).label, r)
	}
	tt.Frame()
	if tt.find("Open 1") != 0 {
		t.Errorf("a row out of view kept after the focus left it")
	}
}

func TestListShowSwitch(t *testing.T) {
	// A list inside a Show goes with its branch, and its rows with it.
	on := NewSignal(true)
	runs := 0
	label := NewSignal("x")
	tt := NewTester(func() {
		Show(on, func() {
			List(ints(100), self, func(i int, r ListRow) {
				Text(func() string { runs++; return label.Get() })
			}).RowHeight(20)
		})
	}, 300, 400)
	on.Set(false)
	tt.Frame()
	runs = 0
	label.Set("y")
	if runs != 0 || len(tt.Texts()) != 0 {
		t.Errorf("rows of a list gone ran %d bindings, texts %q", runs, tt.Texts())
	}
}

func TestListRowsGoAway(t *testing.T) {
	items := NewSignalFunc(ints(1000), nil)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(items, self, textRow).RowHeight(20)
	}, 300, 400)
	l.ScrollTo(999, style.End)
	tt.Frame()
	items.Set(ints(5))
	tt.Frame()
	if got := tt.Texts(); !slices.Equal(got, []string{"Row 0", "Row 1", "Row 2", "Row 3", "Row 4"}) {
		t.Errorf("texts %q", got)
	}
	if first, _ := l.Visible(); first != 0 || l.v.off != 0 {
		t.Errorf("row %d first, %v into it", first, l.v.off)
	}
	checkRows(t, l)
}

func TestListKeepsPlaceAcrossResizes(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(1000), self, func(i int, r ListRow) {
			Text(fmt.Sprintf("Row %d: %s", i, "a line long enough to wrap when the list is narrow"))
		}).Style(style.Padding(0))
	}, 600, 400)
	l.ScrollTo(500, style.Start)
	tt.Frame()
	tall := box(t, tt, nodeLabel(tt, 500)).H
	tt.Resize(150, 400)
	r, ok := rowBox(l, 500)
	if !ok || r.Y != 0 || r.H <= tall {
		t.Errorf("narrowed: row 500 at %v (%v), %v high before", r, ok, tall)
	}
	checkRows(t, l)
	tt.Resize(600, 300)
	if r, _ := rowBox(l, 500); r.Y != 0 || r.W != 600 {
		t.Errorf("widened: row 500 at %v", r)
	}
	checkRows(t, l)
}

// nodeLabel returns the text of row i of TestListKeepsPlaceAcrossResizes.
func nodeLabel(tt *Tester, i int) string {
	return fmt.Sprintf("Row %d: %s", i, "a line long enough to wrap when the list is narrow")
}

func TestListInAnUnboundedParent(t *testing.T) {
	var l *ListElement[int, int]
	NewTester(func() {
		ScrollView().Children(func() {
			l = List(ints(1_000_000), self, textRow).RowHeight(20)
		})
	}, 300, 400)
	if n := len(l.v.rows); n > virtualMaxRows+2*virtualOverscan {
		t.Errorf("%d rows made", n)
	}
}

// A list lays out the children given it besides its rows as it did
// before 1.0: an absolute one over the rows, and those in the flow as its
// content while it has no rows, as a message that it is empty.
func TestListChildrenBesidesRows(t *testing.T) {
	items := NewSignalFunc[[]int](nil, nil)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(items, self, textRow).RowHeight(20).Style(style.Height(200), style.Padding(10))
		l.Children(func() {
			Text("Over").Style(style.Position(style.Absolute), style.Top(10), style.Left(20))
			Text("No rows")
			Show(func() bool { return len(items.Get()) == 0 }, func() {
				Button("Add one").OnClick(func() { items.Set(ints(5)) })
			})
		})
	}, 300, 400)
	check := func(when string, empty bool) {
		t.Helper()
		if r, ok := tt.Find("Over"); !ok || r.W == 0 || r.X != 20 || r.Y != 10 {
			t.Errorf("%s: the absolute child at %v, want at 20, 10 with a width", when, r)
		}
		r, ok := tt.Find("No rows")
		if ok != empty {
			t.Errorf("%s: the message shows: %v", when, ok)
		}
		if empty && (r.W == 0 || r.X != 10 || r.Y != 10) {
			t.Errorf("%s: the message at %v, want in the padding at 10, 10 with a width", when, r)
		}
		if b, ok := tt.Find("Add one"); empty && (!ok || b.W == 0 || b.Y < r.Y+r.H) {
			t.Errorf("%s: the button at %v, want below the message %v", when, b, r)
		}
	}
	check("empty", true)
	if err := tt.Click("Add one"); err != nil {
		t.Fatal(err)
	}
	check("with rows", false)
	if r, ok := rowBox(l, 4); !ok || r.Y != 90 {
		t.Errorf("row 4 at %v", r)
	}
	items.Set(nil)
	tt.Frame()
	check("empty again", true)
}

// Rows of a list that does nothing with a press take none, as before 1.0:
// the press goes to what is around them, as the list's own OnPointer.
// Those of a list choosing rows take it.
func TestListRowsTakePressesWhenUsed(t *testing.T) {
	for _, choose := range []bool{false, true} {
		presses := 0
		sel := NewSignal(-1)
		tt := NewTester(func() {
			l := List(ints(5), self, textRow).RowHeight(20)
			if choose {
				l.Select(sel)
			}
			l.OnPointer(func(ev PointerEvent) {
				if ev.Kind == PointerPress {
					presses++
				}
			})
		}, 300, 200)
		tt.ClickAt(Point{100, 30})
		switch {
		case !choose && presses != 1:
			t.Errorf("a list choosing no rows saw %d presses on a row, want 1", presses)
		case choose && (sel.Peek() != 1 || presses != 0):
			t.Errorf("a list choosing rows chose %d and saw %d presses, want row 1 and none", sel.Peek(), presses)
		}
	}
}

// After showing the visible rows the app can prepare the next ones for
// Tab, without having to scroll, resize, or replace the list's items.
func TestListUpdatesOverscanAfterShowing(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(100), self, textRow).RowHeight(20).Overscan(0)
	}, 300, 400)
	defer tt.Close()
	if _, ok := tt.Find("Row 20"); ok {
		t.Fatal("built the first offscreen row before it was requested")
	}
	l.ScrollTo(30, style.Start)
	tt.Frame()
	l.Overscan(2)
	tt.Frame()
	if _, ok := tt.Find("Row 28"); !ok {
		t.Fatal("no second row above the viewport")
	}
	if _, ok := tt.Find("Row 51"); !ok {
		t.Fatal("no second row beyond the viewport for keyboard navigation")
	}
	l.Overscan(0)
	tt.Frame()
	if _, ok := tt.Find("Row 29"); ok {
		t.Fatal("kept a row above the viewport")
	}
	if _, ok := tt.Find("Row 50"); ok {
		t.Fatal("kept the first offscreen row after shrinking the window")
	}
	checkRows(t, l)
}

func TestListOverscanWithoutExtraRows(t *testing.T) {
	shown := NewSignal(true)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		Show(shown, func() {
			l = List(ints(5), self, textRow).RowHeight(20).Overscan(0)
		})
	}, 300, 400)
	defer tt.Close()
	before := tt.Stats()
	l.Overscan(2)
	tt.Frame()
	if diff(tt.Stats(), before).Painted != 0 {
		t.Error("repainted a list whose rows were all visible")
	}
	shown.Set(false)
	tt.Frame()
	l.Overscan(3)
	if tt.e.needsFrame() {
		t.Error("changing overscan on a removed list woke the window")
	}
}
