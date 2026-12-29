package ui

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// trackTester shows a scroll container 100 high of 20 rows 50 high,
// whose scrolling s keeps.
func trackTester(s *ScrollState, view *Element, also ...func()) *Tester {
	return NewTester(func() {
		for _, fn := range also {
			fn()
		}
		ScrollView().Ref(view).TrackScroll(s).Style(style.Height(100)).Children(func() {
			for range 20 {
				Box().Style(style.Height(50))
			}
		})
	}, 200, 100)
}

func TestTrackScrollReads(t *testing.T) {
	s := NewScrollState()
	var view Element
	var seen []float32
	tt := trackTester(s, &view, func() { Effect(func() { seen = append(seen, s.Y()) }) })
	tt.Frame()
	if s.Y() != 0 || s.MaxY() != 900 || s.MaxX() != 0 {
		t.Fatalf("at the start: y %v of %v, x of %v", s.Y(), s.MaxY(), s.MaxX())
	}
	tt.Scroll(Point{50, 50}, 0, 120)
	tt.Frame()
	if y := tt.e.ext[view.node()].scroll.scrollY; s.Y() != y || y == 0 {
		t.Fatalf("scrolled to %v: the state says %v", y, s.Y())
	}
	if seen[len(seen)-1] != s.Y() {
		t.Fatalf("an effect reading Y saw %v, not %v", seen, s.Y())
	}
	s.ScrollTo(0, math.MaxFloat32)
	tt.Frame()
	if y := tt.e.ext[view.node()].scroll.scrollY; y != 900 || s.Y() != 900 {
		t.Fatalf("to the end: scrolled to %v, the state says %v", y, s.Y())
	}
	s.ScrollTo(0, -40)
	tt.Frame()
	if s.Y() != 0 {
		t.Fatalf("to before the start: %v", s.Y())
	}
}

func TestTrackScrollAnimates(t *testing.T) {
	s := NewScrollState()
	var view Element
	tt := trackTester(s, &view)
	tt.Frame()
	s.ScrollTo(0, 400, Animation{Duration: 160 * time.Millisecond, Ease: Linear})
	tt.Frame()
	tt.Advance(48 * time.Millisecond)
	if !s.Scrolling() || s.Y() <= 0 || s.Y() >= 400 {
		t.Fatalf("on its way: y %v, scrolling %v", s.Y(), s.Scrolling())
	}
	for tt.Animating() {
		tt.Frame()
	}
	if s.Scrolling() || s.Y() != 400 {
		t.Fatalf("at rest: y %v, scrolling %v", s.Y(), s.Scrolling())
	}
}

// A state bound to another container, as a page shown again, scrolls it
// to where the last was.
func TestTrackScrollRestores(t *testing.T) {
	pages := [2]*ScrollState{NewScrollState(), NewScrollState()}
	page := NewSignal(0)
	var view Element
	tt := NewTester(func() {
		Dynamic(func() {
			p := page.Get()
			ScrollView().Ref(&view).TrackScroll(pages[p]).Style(style.Height(100)).Children(func() {
				for range 20 {
					Box().Style(style.Height(50), style.Background(style.RGB(uint8(p*200), 0, 0)))
				}
			})
		})
	}, 200, 100)
	tt.Frame()
	tt.Scroll(Point{50, 50}, 0, 300)
	tt.Frame()
	at := pages[0].Y()
	if at == 0 {
		t.Fatal("did not scroll")
	}
	page.Set(1)
	tt.Frame()
	if y := tt.e.ext[view.node()].scroll.scrollY; y != 0 || pages[1].Y() != 0 {
		t.Fatalf("the other page starts at %v", y)
	}
	page.Set(0)
	tt.Frame()
	if y := tt.e.ext[view.node()].scroll.scrollY; y != at || pages[0].Y() != at {
		t.Fatalf("the page shown again at %v (state %v), want %v", y, pages[0].Y(), at)
	}
}

// Right to left, X is how far the content is scrolled from its start at
// the right.
func TestTrackScrollRightToLeft(t *testing.T) {
	s := NewScrollState()
	var view Element
	tt := NewTester(func() {
		Row().Ref(&view).TrackScroll(s).Style(style.Width(200), style.Height(50), style.Overflow(style.ScrollX)).Children(func() {
			for range 10 {
				Box().Style(style.Width(60), style.Height(50), style.NoShrink(true))
			}
		})
	}, 200, 50)
	tt.SetDirection(RightToLeft)
	tt.Frame()
	xe := tt.e.ext[view.node()]
	if s.X() != 0 || s.MaxX() != 400 || xe.scroll.scrollX != 400 {
		t.Fatalf("at the start: x %v of %v, offset %v", s.X(), s.MaxX(), xe.scroll.scrollX)
	}
	s.ScrollTo(100, 0)
	tt.Frame()
	if s.X() != 100 || xe.scroll.scrollX != 300 {
		t.Fatalf("100 from the start: x %v, offset %v", s.X(), xe.scroll.scrollX)
	}
}

// Right to left, a container that narrows or widens keeps as far from its
// start at the right, as one that narrows left to right keeps its left.
func TestResizeKeepsScrollRightToLeft(t *testing.T) {
	for _, c := range []struct{ from, to, at, want float32 }{
		{200, 150, 0, 0},
		{200, 150, 100, 100},
		{150, 200, 0, 0},
		{150, 200, 100, 100},
		{150, 200, 450, 400}, // At its end, there is less to scroll.
		{700, 200, 0, 0},     // All of it showed.
		{200, 700, 100, 0},
	} {
		s := NewScrollState()
		tt := NewTester(func() {
			Row().TrackScroll(s).Style(style.Height(50), style.Overflow(style.ScrollX)).Children(func() {
				for range 10 {
					Box().Style(style.Width(60), style.Height(50), style.NoShrink(true))
				}
			})
		}, c.from, 50)
		tt.SetDirection(RightToLeft)
		tt.Frame()
		s.ScrollTo(c.at, 0)
		tt.Frame()
		if s.X() != c.at {
			t.Fatalf("%v wide: scrolled to %v, want %v", c.from, s.X(), c.at)
		}
		tt.Resize(c.to, 50)
		tt.Frame()
		if s.X() != c.want {
			t.Errorf("from %v wide to %v, scrolled by %v: at %v, want %v", c.from, c.to, c.at, s.X(), c.want)
		}
		tt.Close()
	}
}

// A List scrolls smoothly, with a ScrollState or to a row, and lands its
// row in place.
func TestListScrollAnimates(t *testing.T) {
	s := NewScrollState()
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(1000), self, func(i int, r ListRow) {
			Box().Style(style.Height(varied(i)))
		}).Style(style.Padding(0))
		l.TrackScroll(s)
	}, 300, 400)
	tt.Frame()
	if s.Y() != 0 || s.MaxY() <= 0 {
		t.Fatalf("at the start: %v of %v", s.Y(), s.MaxY())
	}
	l.ScrollBy(100)
	tt.Frame()
	if s.Y() != 100 {
		t.Fatalf("scrolled by 100: %v", s.Y())
	}
	a := Animation{Duration: 160 * time.Millisecond, Ease: Linear}
	l.ScrollTo(300, style.Start, a)
	tt.Frame()
	tt.Advance(48 * time.Millisecond)
	if r, ok := rowBox(l, 300); ok && r.Y == 0 {
		t.Fatal("row 300 at the top at once")
	}
	if !s.Scrolling() || s.Y() <= 100 {
		t.Fatalf("on its way: %v, scrolling %v", s.Y(), s.Scrolling())
	}
	for tt.Animating() {
		tt.Frame()
	}
	tt.Frame()
	if r, ok := rowBox(l, 300); !ok || r.Y != 0 {
		t.Fatalf("landed: row 300 at %v (%v)", r, ok)
	}
	checkRows(t, l)
	// The wheel takes over from a glide on its way.
	l.ScrollTo(0, style.Start, a)
	tt.Frame()
	tt.Advance(48 * time.Millisecond)
	tt.Scroll(Point{50, 50}, 0, 10)
	tt.Frame()
	if tt.Animating() {
		t.Fatal("the wheel did not take over")
	}
	if r, ok := rowBox(l, 0); ok && r.Y == 0 {
		t.Fatal("stopped on its way, the list landed at its row")
	}
	// The state scrolls it smoothly too.
	s.ScrollTo(0, 2000, a)
	tt.Frame()
	tt.Advance(48 * time.Millisecond)
	if y := s.Y(); y == 2000 || !s.Scrolling() {
		t.Fatalf("the state's glide arrived at once: %v", y)
	}
	for tt.Animating() {
		tt.Frame()
	}
	// Where the heights known put it: rows measured as they came in view
	// move it by what their estimates missed.
	if y := s.Y(); y < 2000-45 || y > 2000+45 {
		t.Fatalf("the state's glide ended at %v", y)
	}
	checkRows(t, l)
}

// While the desktop asks for less motion, a List scrolls at once.
func TestListScrollReducedMotion(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(1000), self, func(i int, r ListRow) {
			Box().Style(style.Height(20))
		}).Style(style.Padding(0))
	}, 300, 400)
	tt.SetReduceMotion(true)
	tt.Frame()
	l.ScrollTo(500, style.Start, Smooth)
	tt.Frame()
	if r, ok := rowBox(l, 500); !ok || r.Y != 0 || tt.Animating() {
		t.Fatalf("row 500 at %v (%v), animating %v", r, ok, tt.Animating())
	}
}

// A List's ScrollTo on its way follows the rows that come above, as the
// list keeps its top item, and lands on the item it was sent to.
func TestListGlideFollowsItsItem(t *testing.T) {
	from := func(lo, hi int) []int {
		var s []int
		for i := lo; i < hi; i++ {
			s = append(s, i)
		}
		return s
	}
	for _, fixed := range []bool{true, false} {
		items := NewSignalFunc(from(1000, 2000), slices.Equal[[]int])
		var l *ListElement[int, int]
		tt := NewTester(func() {
			l = List(items, self, func(int, ListRow) { Box().Style(style.Height(20)) }).Style(style.Padding(0), style.Grow(1))
			if fixed {
				l.RowHeight(20)
			}
		}, 400, 300)
		tt.Frame()
		l.ScrollTo(500, style.Start, Animation{Duration: 400 * time.Millisecond, Ease: Linear}) // item 1500
		tt.Advance(150 * time.Millisecond)
		before, _ := l.Visible()
		items.Set(append(from(900, 950), items.Peek()...)) // 50 rows above
		tt.Frame()
		first, _ := l.Visible()
		if got := items.Peek()[first]; got < items.Peek()[before+50] {
			// The item at the top goes on toward 1500, not back.
			t.Errorf("fixed %v: rows came above: the top went back from item %d to %d", fixed, items.Peek()[before+50], got)
		}
		last := first
		for tt.Animating() {
			tt.Frame()
			if f, _ := l.Visible(); f < last {
				t.Fatalf("fixed %v: on its way, the top went back from row %d to %d", fixed, last, f)
			} else {
				last = f
			}
			tt.Advance(16 * time.Millisecond)
		}
		tt.Frame()
		if first, _ := l.Visible(); items.Peek()[first] != 1500 {
			t.Errorf("fixed %v: landed on item %d, not 1500", fixed, items.Peek()[first])
		}
	}
}

// The app scrolling a List at once stops a ScrollTo on its way, as the
// wheel does.
func TestListInstantScrollStopsAGlide(t *testing.T) {
	for _, c := range []struct {
		name string
		do   func(l *ListElement[int, int])
	}{
		{"ScrollTo", func(l *ListElement[int, int]) { l.ScrollTo(10, style.Start) }},
		{"ScrollToEnd", func(l *ListElement[int, int]) { l.ScrollToEnd() }},
		{"Reveal", func(l *ListElement[int, int]) { l.Reveal(10, 0, 20) }},
		{"ScrollBy", func(l *ListElement[int, int]) { l.ScrollBy(-20) }},
	} {
		var l *ListElement[int, int]
		tt := NewTester(func() {
			l = List(ints(1000), self, func(int, ListRow) { Text("row") }).RowHeight(20).Style(style.Grow(1))
		}, 400, 300)
		tt.Frame()
		l.ScrollTo(500, style.Start, Animation{Duration: 400 * time.Millisecond})
		tt.Advance(100 * time.Millisecond)
		c.do(l)
		tt.Frame()
		at, _ := l.Visible()
		tt.Advance(time.Second)
		if first, _ := l.Visible(); first != at || first == 500 {
			t.Errorf("%s on the way: the list went on from row %d to %d", c.name, at, first)
		}
	}
}

// A layout that extends an ongoing scroll queues the new target between
// frames. User input in that gap must also cancel the queued retarget.
func TestTrackScrollWheelInterruptsRetarget(t *testing.T) {
	for _, precise := range []bool{true, false} {
		s := NewScrollState()
		var view Element
		tt := trackTester(s, &view)
		a := Animation{Duration: 160 * time.Millisecond, Ease: Linear}
		s.ScrollTo(0, 400, a)
		tt.Frame()
		tt.Advance(64 * time.Millisecond)
		before := s.Y()
		if !s.Scrolling() || before < 40 {
			t.Fatalf("not scrolling, at %g", before)
		}
		s.ScrollTo(0, 600, a)
		tt.Wheel(Point{50, 50}, 0, -40, precise, 0)
		tt.Advance(time.Second)
		if got := s.Y(); got != before-40 || s.Scrolling() {
			t.Errorf("precise %v: retarget took the scroll back, got %g, want %g", precise, got, before-40)
		}
		tt.Close()
	}
}

// A wheel event can arrive before the first layout that consumes ScrollTo.
func TestTrackScrollWheelBeforeLayout(t *testing.T) {
	for _, precise := range []bool{true, false} {
		s := NewScrollState()
		var view Element
		tt := trackTester(s, &view)
		tt.Frame()
		s.ScrollTo(0, 600, Animation{Duration: 160 * time.Millisecond, Ease: Linear})
		tt.Wheel(Point{50, 50}, 0, 40, precise, 0)
		tt.Advance(time.Second)
		if s.Y() != 40 || s.Scrolling() {
			t.Errorf("precise %v: wheel stopped at %g, want 40", precise, s.Y())
		}
		tt.Close()
	}
}

func TestTrackScrollThumbInterruptsRetarget(t *testing.T) {
	s := NewScrollState()
	var view Element
	tt := trackTester(s, &view)
	defer tt.Close()
	tt.Frame()
	a := Animation{Duration: 160 * time.Millisecond, Ease: Linear}
	s.ScrollTo(0, 400, a)
	tt.Frame()
	tt.Advance(64 * time.Millisecond)
	tt.MoveTo(Point{50, 50})
	id := view.node()
	thumb := tt.e.barGeometry(id, tt.e.absRect(id)).v
	s.ScrollTo(0, 600, a)
	tt.Press(Point{thumb.X + thumb.W/2, thumb.Y + thumb.H/2}, 0)
	if tt.e.barDrag.id != id {
		t.Fatal("missed the thumb")
	}
	held := s.Y()
	tt.Advance(time.Second)
	if s.Y() != held || s.Scrolling() {
		t.Errorf("held thumb moved from %g to %g", held, s.Y())
	}
}

func TestTrackScrollWheelKeepsOtherRequests(t *testing.T) {
	first, second := NewScrollState(), NewScrollState()
	tt := NewTester(func() {
		for _, s := range []*ScrollState{first, second} {
			ScrollView().TrackScroll(s).Style(style.Height(100)).Children(func() {
				Box().Style(style.Height(1000))
			})
		}
	}, 200, 200)
	defer tt.Close()
	tt.Frame()
	first.ScrollTo(0, 300)
	second.ScrollTo(0, 500, Animation{Duration: 160 * time.Millisecond, Ease: Linear})
	tt.Wheel(Point{50, 50}, 0, 40, true, 0)
	tt.Advance(time.Second)
	if first.Y() != 300 || second.Y() != 500 {
		t.Errorf("got %g, %g, want 300, 500", first.Y(), second.Y())
	}
}

func TestListWheelInterruptsQueuedScroll(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(func() {
		l := List(ints(1000), self, func(int, ListRow) { Box().Style(style.Height(20)) }).RowHeight(20).Style(style.Grow(1))
		l.TrackScroll(s)
	}, 200, 100)
	defer tt.Close()
	tt.Frame()
	tt.Wheel(Point{50, 50}, 0, 40, false, 0)
	tt.Advance(32 * time.Millisecond)
	s.ScrollTo(0, 600, Animation{Duration: 160 * time.Millisecond, Ease: Linear})
	tt.Wheel(Point{50, 50}, 0, 40, false, 0)
	tt.Advance(time.Second)
	if !near(s.Y(), 80) || s.Scrolling() {
		t.Errorf("wheel stopped at %g, want 80", s.Y())
	}
}

// An element that scrolls no more, as a row of tabs that wraps or shows
// whole in a wide window, shows what it holds from its start, where clicks
// find it.
func TestStopsScrolling(t *testing.T) {
	for _, dir := range []Direction{LeftToRight, RightToLeft} {
		for _, c := range []struct {
			name     string
			from, to style.OverflowMode
		}{
			{"sideways to visible", style.ScrollX, style.Visible},
			{"sideways to clip", style.ScrollX, style.Clip},
			{"sideways to down", style.ScrollX, style.Scroll},
			{"down to visible", style.Scroll, style.Visible},
			{"down to clip", style.Scroll, style.Clip},
			{"down to sideways", style.Scroll, style.ScrollX},
			{"both to down", style.ScrollBoth, style.Scroll},
			{"both to sideways", style.ScrollBoth, style.ScrollX},
			{"both to visible", style.ScrollBoth, style.Visible},
		} {
			t.Run(dir.String()+" "+c.name, func(t *testing.T) {
				mode := NewSignal(c.from)
				s := NewScrollState()
				clicked := -1
				tt := NewTester(func() {
					Column().TrackScroll(s).Style(style.Width(200), style.Height(100),
						style.Dynamic(func() style.Attr { return style.Overflow(mode.Get()) })).Children(func() {
						for i := range 10 {
							Box().Style(style.Width(600), style.Height(40), style.NoShrink(true)).OnClick(func() { clicked = i })
						}
					})
				}, 200, 100)
				defer tt.Close()
				tt.SetDirection(dir)
				tt.Frame()
				var to Point
				if c.from != style.Scroll {
					to.X = 120
				}
				if c.from != style.ScrollX {
					to.Y = 80
				}
				s.ScrollTo(to.X, to.Y)
				tt.Frame()
				if s.X() != to.X || s.Y() != to.Y {
					t.Fatalf("scrolled to %v, %v, want %v", s.X(), s.Y(), to)
				}
				mode.Set(c.to)
				tt.Frame()
				if c.to != style.ScrollX {
					to.X = 0
				}
				if c.to != style.Scroll {
					to.Y = 0
				}
				if s.X() != to.X || s.Y() != to.Y {
					t.Errorf("at %v, %v, want %v", s.X(), s.Y(), to)
				}
				tt.ClickAt(Point{X: 100, Y: 10})
				if want := int(to.Y) / 40; clicked != want {
					t.Errorf("a click on row %d reached %d", want, clicked)
				}
			})
		}
	}
}
