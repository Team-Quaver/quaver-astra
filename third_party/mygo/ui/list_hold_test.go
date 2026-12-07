package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// A list holding a row keeps it where it is as rows above it grow, the
// rows above moving up; scrolled to the top, the top stays.
func TestListHoldRow(t *testing.T) {
	grow := NewSignal[float32](20)
	hold := 8
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(100), self, func(i int, r ListRow) {
			h := func() style.Attr { return style.Height(20) }
			if i == 5 {
				h = func() style.Attr { return style.Height(grow.Get()) }
			}
			Box().Style(style.Dynamic(h)).Children(func() { Textf("Row %d", i) })
		}).Style(style.Padding(0)).HoldRow(func() (int, float32, bool) { return hold, 5, hold >= 0 })
	}, 300, 400)
	r8, _ := rowBox(l, 8)
	r2, _ := rowBox(l, 2)
	grow.Set(60)
	tt.Frame()
	if r, _ := rowBox(l, 8); r.Y != r8.Y+40 {
		t.Fatalf("at the top, row 8 went from %v to %v, want 40 down", r8.Y, r.Y)
	}
	if r, _ := rowBox(l, 2); r.Y != r2.Y {
		t.Fatalf("at the top, row 2 moved from %v to %v", r2.Y, r.Y)
	}
	l.ScrollBy(30)
	tt.Frame()
	r8, _ = rowBox(l, 8)
	r6, _ := rowBox(l, 6)
	grow.Set(100)
	tt.Frame()
	if r, _ := rowBox(l, 8); r.Y != r8.Y {
		t.Fatalf("row 8, held, went from %v to %v", r8.Y, r.Y)
	}
	if r, _ := rowBox(l, 6); r.Y != r6.Y {
		t.Fatalf("row 6, between, went from %v to %v", r6.Y, r.Y)
	}
	// Holding none, the first row in view stays.
	hold = -1
	tt.Frame()
	first, _ := l.Visible()
	rf, _ := rowBox(l, first)
	grow.Set(60)
	tt.Frame()
	if r, _ := rowBox(l, first); r.Y != rf.Y {
		t.Fatalf("holding none, row %d went from %v to %v", first, rf.Y, r.Y)
	}
}

// laFold is a chat of n messages of 30 DIPs following its end, whose
// last message opens a fold 300 DIPs tall when clicked: clicked runs as
// it is clicked, and the fold opens then, or in a frame after with later.
type laFold struct {
	l       *ListElement[int, int]
	n       *Signal[int]
	open    *Signal[bool]
	later   bool
	clicked func(l *ListElement[int, int])
	tt      *Tester
}

func laNewFold(n int, later bool, anim *Animation, clicked func(l *ListElement[int, int])) *laFold {
	f := &laFold{n: NewSignal(n), open: NewSignal(false), later: later, clicked: clicked}
	f.tt = NewTester(func() {
		f.l = List(func() []int { return ints(f.n.Get()) }, self, func(i int, r ListRow) {
			h := func() style.Attr { return style.Height(30) }
			if i == n-1 {
				h = func() style.Attr {
					if f.open.Get() {
						return style.Height(300)
					}
					return style.Height(30)
				}
			}
			Box().Style(style.Dynamic(h)).Children(func() { Text(fmt.Sprint("Message ", i)) })
			if i == n-1 {
				r.Element().OnClick(func() {
					open := func() {
						if f.clicked != nil {
							f.clicked(f.l)
						}
						f.open.Set(true)
					}
					if f.later {
						Current().After(0, open)
						return
					}
					open()
				})
			}
		}).Style(laFlat).RowStyle(laFlat).FollowEnd()
		if anim != nil {
			f.l.FollowAnimation(*anim)
		}
	}, 300, 400)
	return f
}

// Issue 1389: a list following its end held in place as the click on its
// last message opens a fold in it, in the click's frame or a later one,
// keeps the line clicked where it was, rather than following the end as
// the row grows.
func TestListFollowEndOffInTheClicksFrame(t *testing.T) {
	for _, later := range []bool{false, true} {
		f := laNewFold(40, later, nil, (*ListElement[int, int]).HoldPlace)
		before, _ := rowBox(f.l, 39)
		if !f.l.AtEnd() || before.Y+before.H != 400 {
			t.Fatalf("at the start: at the end %v, the last row %v", f.l.AtEnd(), before)
		}
		if err := f.tt.Click("Message 39"); err != nil {
			t.Fatal(err)
		}
		f.tt.Advance(100 * time.Millisecond)
		r, _ := rowBox(f.l, 39)
		if !f.open.Peek() || r.Y != before.Y || r.H != 300 {
			t.Errorf("later %v: the fold opened (%v): the last row went from %v to %v", later, f.open.Peek(), before, r)
		}
		if f.l.AtEnd() {
			t.Errorf("later %v: the end shows below the fold", later)
		}
	}
}

// Held with no frame laid out after it, the next layout, as a row grows,
// keeps the place.
func TestListFollowEndOffBetweenLayouts(t *testing.T) {
	f := laNewFold(40, false, nil, nil)
	before, _ := rowBox(f.l, 39)
	f.l.HoldPlace()
	f.open.Set(true)
	f.tt.Frame()
	if r, _ := rowBox(f.l, 39); r.Y != before.Y {
		t.Errorf("the last row grew: its top moved from %v to %v", before.Y, r.Y)
	}
}

// HoldPlace keeps a list following its end where it is as the last row
// grows, gliding or not: scrolling back to the end follows it again; held
// in a frame where nothing changes, it follows on.
func TestListHoldPlace(t *testing.T) {
	for _, anim := range []*Animation{nil, &Smooth} {
		f := laNewFold(40, false, anim, (*ListElement[int, int]).HoldPlace)
		before, _ := rowBox(f.l, 39)
		if err := f.tt.Click("Message 39"); err != nil {
			t.Fatal(err)
		}
		f.tt.Advance(2 * time.Second)
		r, _ := rowBox(f.l, 39)
		if !f.open.Peek() || r.Y != before.Y || r.H != 300 {
			t.Errorf("animation %v: the fold opened (%v): the last row went from %v to %v", anim != nil, f.open.Peek(), before, r)
		}
		if f.l.AtEnd() {
			t.Errorf("animation %v: at the end", anim != nil)
		}
		f.l.ScrollToEnd()
		f.tt.Frame()
		f.n.Set(41)
		f.tt.Advance(2 * time.Second)
		if r, _ := rowBox(f.l, 40); r.Y+r.H != 400 || !f.l.AtEnd() {
			t.Errorf("animation %v: back at the end, a row came: it ends at %v", anim != nil, r.Y+r.H)
		}
	}
	f := laNewFold(40, false, nil, nil)
	f.l.HoldPlace()
	f.tt.Frame()
	f.n.Set(41)
	f.tt.Frame()
	if r, _ := rowBox(f.l, 40); r.Y+r.H != 400 || !f.l.AtEnd() {
		t.Errorf("held in a frame where nothing changed, then a row came: it ends at %v", r.Y+r.H)
	}
}
