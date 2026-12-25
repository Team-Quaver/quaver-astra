package ui

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// lastRowEnd returns where the last row of a list ends, and whether it is
// made, and the bottom of the list's view.
func lastRowEnd[T any, K comparable](l *ListElement[T, K]) (end, bottom float32, ok bool) {
	r, ok := rowBox(l, l.v.n-1)
	view := l.Bounds()
	_, _, _, pb := l.c.e.style(l.id).edges()
	return r.Y + r.H, view.Y + view.H - pb, ok
}

func TestListFollowEnd(t *testing.T) {
	items := NewSignalFunc(ints(100), nil)
	var l *ListElement[int, int]
	atEnd := []bool{}
	tt := NewTester(func() {
		Column().Style(style.Height(style.Fill)).Children(func() {
			l = List(items, self, textRow).RowHeight(20).FollowEnd()
			Effect(func() { atEnd = append(atEnd, l.AtEnd()) })
		})
	}, 300, 408)
	if end, bottom, ok := lastRowEnd(l); !ok || abs32(end-bottom) > 0.01 {
		t.Fatalf("starts with the last row ending at %v (%v), want the bottom %v", end, ok, bottom)
	}
	if !l.AtEnd() || atEnd[len(atEnd)-1] != true {
		t.Fatalf("AtEnd %v, bound %v", l.AtEnd(), atEnd)
	}
	checkRows(t, l)
	// Rows added: it shows them, and makes only them.
	for k := range 10 {
		before := tt.Stats()
		items.Set(ints(101 + k))
		tt.Frame()
		if end, bottom, ok := lastRowEnd(l); !ok || abs32(end-bottom) > 0.01 {
			t.Fatalf("row %d added: the last ends at %v (%v), want %v", 100+k, end, ok, bottom)
		}
		if d := diff(tt.Stats(), before); d.Made > 2 {
			t.Fatalf("row %d added: made %d nodes, want the row's 2", 100+k, d.Made)
		}
	}
	// Scrolled up, it stays where the user left it.
	tt.MoveTo(Point{100, 200})
	tt.Scroll(Point{100, 200}, 0, -100)
	first, _ := l.Visible()
	if l.AtEnd() {
		t.Fatal("scrolled up: AtEnd")
	}
	if atEnd[len(atEnd)-1] != false {
		t.Errorf("scrolled up: bound %v", atEnd)
	}
	items.Set(ints(120))
	tt.Frame()
	if f, _ := l.Visible(); f != first || l.AtEnd() {
		t.Fatalf("rows added scrolled up: first row %d, was %d; AtEnd %v", f, first, l.AtEnd())
	}
	// Back to the end, it follows again.
	tt.Scroll(Point{100, 200}, 0, 10_000)
	if !l.AtEnd() {
		t.Fatal("scrolled back down: not AtEnd")
	}
	items.Set(ints(125))
	tt.Frame()
	if end, bottom, ok := lastRowEnd(l); !ok || abs32(end-bottom) > 0.01 {
		t.Fatalf("back at the end, rows added: the last ends at %v (%v), want %v", end, ok, bottom)
	}
	// ScrollToEnd from away follows again too.
	tt.Scroll(Point{100, 200}, 0, -300)
	l.ScrollToEnd()
	tt.Frame()
	items.Set(ints(130))
	tt.Frame()
	if end, bottom, ok := lastRowEnd(l); !ok || abs32(end-bottom) > 0.01 || !l.AtEnd() {
		t.Fatalf("after ScrollToEnd, rows added: the last ends at %v (%v), want %v", end, ok, bottom)
	}
	checkRows(t, l)
	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("untracked reads %v", u)
	}
}

func TestListFollowEndRowsGrow(t *testing.T) {
	// The last row grows, as a reply streaming in.
	lines := NewSignal(1)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(40), self, func(i int, r ListRow) {
			if i < 39 {
				Textf("Row %d", i)
				return
			}
			Box().Style(style.Dynamic(func() style.Attr { return style.Height(float32(20 * lines.Get())) }))
		}).FollowEnd()
	}, 300, 408)
	for k := 2; k < 30; k++ {
		lines.Set(k)
		tt.Frame()
		if end, bottom, ok := lastRowEnd(l); !ok || abs32(end-bottom) > 0.01 {
			t.Fatalf("%d lines: the last row ends at %v (%v), want %v", k, end, ok, bottom)
		}
	}
}

func TestListFollowAnimation(t *testing.T) {
	items := NewSignalFunc(ints(50), nil)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(items, self, textRow).RowHeight(20).FollowEnd().
			FollowAnimation(Animation{Duration: 200 * time.Millisecond, Ease: Linear})
	}, 300, 408)
	end0, bottom, _ := lastRowEnd(l)
	if abs32(end0-bottom) > 0.01 {
		t.Fatalf("starts with the last row ending at %v, want %v", end0, bottom)
	}
	// Five rows come: the view glides 100 DIPs over 200 ms. (A frame
	// moves the Tester's clock on by 16 ms.)
	items.Set(ints(55))
	tt.Frame()
	r, _ := rowBox(l, 49)
	if abs32(r.Y+r.H-bottom) > 0.01 {
		t.Fatalf("the frame the rows came: row 49 ends at %v, want still at the bottom %v", r.Y+r.H, bottom)
	}
	tt.Advance(100 * time.Millisecond)
	r, _ = rowBox(l, 49)
	if got := bottom - (r.Y + r.H); abs32(got-58) > 0.5 {
		t.Errorf("116 ms in: moved %v, want 58", got)
	}
	// More comes on the way: it goes on from where it is, 66 at 132 ms
	// (100 down less the 34 left), with 20 more to go.
	items.Set(ints(56))
	tt.Frame()
	r, _ = rowBox(l, 49)
	if got := bottom - (r.Y + r.H); abs32(got-66) > 0.5 || math.Abs(l.v.lagFrom-54) > 0.5 {
		t.Errorf("more on the way: moved %v, %v to go; want 66 and 54", got, l.v.lagFrom)
	}
	tt.Advance(time.Second)
	if end, _, ok := lastRowEnd(l); !ok || abs32(end-bottom) > 0.01 || !l.AtEnd() {
		t.Fatalf("after the glide: the last row ends at %v (%v), want %v", end, ok, bottom)
	}
	// Idle once there: no frame asked.
	before := tt.Stats()
	tt.Frame()
	if d := diff(tt.Stats(), before); d.Arranged != 0 {
		t.Errorf("idle at the end: arranged %d", d.Arranged)
	}
	// Rows loaded above, as older messages: the view keeps the rows it
	// shows, at the end, and does not glide.
	items.Set(func() []int {
		var s []int
		for i := -20; i < 56; i++ {
			s = append(s, i)
		}
		return s
	}())
	tt.Frame()
	if end, _, ok := lastRowEnd(l); !ok || abs32(end-bottom) > 0.01 || l.v.lagFrom != 0 {
		t.Fatalf("rows above: the last row ends at %v (%v), %v to go; want %v at once", end, ok, l.v.lagFrom, bottom)
	}
	// Less motion: at once.
	tt.SetPreferences(Preferences{ReduceMotion: true})
	items.Set(append(items.Peek(), 56, 57, 58, 59))
	tt.Frame()
	if end, _, ok := lastRowEnd(l); !ok || abs32(end-bottom) > 0.01 {
		t.Fatalf("less motion: the last row ends at %v (%v), want %v at once", end, ok, bottom)
	}
	// The user scrolling stops a glide.
	tt.SetPreferences(Preferences{})
	items.Set(append(items.Peek(), 60, 61, 62, 63, 64))
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	tt.MoveTo(Point{100, 200})
	tt.Scroll(Point{100, 200}, 0, -40)
	first, _ := l.Visible()
	tt.Advance(time.Second)
	if f, _ := l.Visible(); f != first || l.AtEnd() {
		t.Errorf("scrolled during a glide: first row %d, was %d; AtEnd %v", f, first, l.AtEnd())
	}
}

// chat is items with a header before every ten: "Day k", then "Msg i".
func chat(n int) []string {
	var s []string
	for i := range n {
		if i%10 == 0 {
			s = append(s, fmt.Sprintf("Day %d", i/10))
		}
		s = append(s, fmt.Sprintf("Msg %d", i))
	}
	return s
}

func isDay(s string) bool { return s[0] == 'D' }

func TestListStickyHeaders(t *testing.T) {
	sel := NewSignal("")
	var l *ListElement[string, string]
	made := 0
	tt := NewTester(func() {
		l = List(chat(1000), func(s string) string { return s }, func(s string, r ListRow) {
			made++
			Text(s)
		}).RowHeight(20).Header(isDay).Select(sel)
	}, 300, 400)
	view := l.Bounds()
	top := view.Y
	stuck := func() (string, Rect) {
		if l.v.stuck == nil {
			return "", Rect{}
		}
		return l.items[l.v.stuck.i], l.c.e.absRect(l.v.stuck.node)
	}
	if s, r := stuck(); s != "Day 0" || r.Y != top {
		t.Fatalf("at the start: stuck %q at %v, want Day 0 at %v", s, r.Y, top)
	}
	tt.MoveTo(Point{100, 200})
	// 25 rows down: row 25 ("Msg 22", in day 2 from row 22) at the top.
	tt.Scroll(Point{100, 200}, 0, 500)
	if s, r := stuck(); s != "Day 2" || r.Y != top {
		t.Errorf("in day 2: stuck %q at %v, want Day 2 at %v", s, r.Y, top)
	}
	// The header stuck paints over the rows: it is the list's last child.
	if s, _ := stuck(); s != "" && tt.e.n(l.id).last != l.v.stuck.node {
		t.Error("the stuck header is not the list's last child")
	}
	// Row 33 heads day 3: with half of row 32 at the top, day 3's header
	// pushes day 2's up by half a row.
	tt.Scroll(Point{100, 200}, 0, 150) // row 32.5 at the top
	if s, r := stuck(); s != "Day 2" || abs32(r.Y-(top-10)) > 0.01 {
		t.Errorf("day 3 coming: stuck %q at %v, want Day 2 at %v", s, r.Y, top-10)
	}
	// Scrolling makes only the rows coming, and no more for the header.
	for step := range 30 {
		before, madeBefore := tt.Stats(), made
		tt.Scroll(Point{100, 200}, 0, 40)
		d := diff(tt.Stats(), before)
		if made-madeBefore > 3 || d.Made > 6 {
			t.Fatalf("step %d: made %d rows, %d nodes", step, made-madeBefore, d.Made)
		}
	}
	// A click on the stuck header does not choose it, nor the row under.
	if _, r := stuck(); true {
		tt.ClickAt(Point{r.X + 5, r.Y + 5})
	}
	if sel.Peek() != "" {
		t.Errorf("a click on the header chose %q", sel.Peek())
	}
	// The keys go over headers.
	l.ScrollTo(0, style.Start)
	tt.Frame()
	if err := tt.Click("Msg 8"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyDown)
	if sel.Peek() != "Msg 10" {
		t.Errorf("Down twice from Msg 8 chose %q, want Msg 10 past Day 1", sel.Peek())
	}
	tt.Key(0, KeyUp)
	tt.Key(0, KeyUp)
	if sel.Peek() != "Msg 8" {
		t.Errorf("Up twice from Msg 10 chose %q, want Msg 8", sel.Peek())
	}
	tt.Key(0, KeyHome)
	if sel.Peek() != "Msg 0" {
		t.Errorf("Home chose %q, want Msg 0 after Day 0", sel.Peek())
	}
	tt.Key(0, KeyUp)
	if sel.Peek() != "Msg 0" {
		t.Errorf("Up from the first message chose %q", sel.Peek())
	}
}

// What a view shows by whether a list is at its end comes once the list
// placed its rows, rather than in the middle of placing them, and in the
// same frame.
func TestListAtEndShowsInTheSameFrame(t *testing.T) {
	var l *ListElement[int, int]
	midway := false
	tt := NewTester(func() {
		Column().Style(style.Height(style.Fill)).Children(func() {
			l = List(NewSignalFunc(ints(100), nil), self, textRow).RowHeight(20).FollowEnd().Style(style.Height(200))
			Show(func() bool {
				end := l.AtEnd()
				midway = midway || inLayout()
				return !end
			}, func() { Button("Jump") })
		})
	}, 300, 300)
	if tt.HasText("Jump") {
		t.Fatal("at the end, it shows Jump")
	}
	midway = false // as it was made
	tt.Scroll(Point{100, 100}, 0, -100)
	if r := tt.e.absRect(tt.find("Jump")); !tt.HasText("Jump") || r.H == 0 {
		t.Fatalf("scrolled up: Jump shows %v, laid out at %v", tt.HasText("Jump"), r)
	}
	if midway {
		t.Error("the list told it was not at the end as it placed its rows")
	}
}

// inLayout reports whether the engine's layout called the caller.
func inLayout() bool {
	pcs := make([]uintptr, 64)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs)])
	for {
		f, more := frames.Next()
		if strings.HasSuffix(f.Function, "ui.(*engine).layout") {
			return true
		}
		if !more {
			return false
		}
	}
}

// ScrollToEnd before the items grow, in the handler that adds them, shows
// the end they grew to and follows it on (#3382).
func TestListScrollToEndBeforeItemsGrow(t *testing.T) {
	for _, first := range []bool{true, false} {
		n := NewSignal(10)
		var l *ListElement[int, int]
		tt := NewTester(func() {
			l = List(func() []int { return ints(n.Get()) }, self, func(i int, r ListRow) {
				Textf("Row %d", i).Style(style.Height(40))
			}).Style(style.Height(200), style.Width(200))
			l.FollowEnd()
		}, 200, 200)
		tt.Frame()
		if first {
			l.ScrollToEnd()
			n.Set(11)
		} else {
			n.Set(11)
			l.ScrollToEnd()
		}
		tt.Frame()
		if f, last := l.Visible(); last != 11 || !l.AtEnd() {
			t.Fatalf("first %v: ScrollToEnd showed rows %d..%d, AtEnd %v", first, f, last, l.AtEnd())
		}
		n.Set(12)
		tt.Frame()
		if f, last := l.Visible(); last != 12 || !l.AtEnd() {
			t.Errorf("first %v: a row added after: rows %d..%d shown, AtEnd %v", first, f, last, l.AtEnd())
		}
	}
}
