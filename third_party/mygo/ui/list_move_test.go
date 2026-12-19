package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// laMoveList is a list of rows 40 high, of the items ids, in a view 400
// high, with a MoveAnimation of a linear 200 ms.
type laMoveList struct {
	t   *testing.T
	ids *Signal[[]int]
	l   *ListElement[int, int]
	tt  *Tester
}

func laNewMoveList(t *testing.T, n int, header func(id int) bool) *laMoveList {
	m := &laMoveList{t: t, ids: NewSignalFunc(ints(n), nil)}
	m.tt = NewTester(func() {
		m.l = List(m.ids, self, func(id int, r ListRow) {
			Box().Style(style.Height(40)).Children(func() { Textf("Item %d", id) })
		}).Style(laFlat).RowStyle(laFlat).MoveAnimation(Animation{Duration: 200 * time.Millisecond, Ease: Linear})
		if header != nil {
			m.l.Header(header)
		}
	}, 300, 400)
	return m
}

// set changes the items and lays them out.
func (m *laMoveList) set(ids []int) {
	m.ids.Set(ids)
	m.tt.Frame()
}

// at returns where the row of item id shows, from the list's top.
func (m *laMoveList) at(id int) float32 {
	m.t.Helper()
	for _, r := range m.l.v.rows {
		if r.key == id {
			return m.tt.e.shownBox(r.node).Y
		}
	}
	m.t.Fatalf("item %d is not shown", id)
	return 0
}

// covered reports whether the rows shown reach the list's top and its
// bottom.
func (m *laMoveList) covered() (top, bottom bool) {
	lo, hi := float32(400), float32(0)
	for _, r := range m.l.v.rows {
		b := m.tt.e.shownBox(r.node)
		lo, hi = min(lo, b.Y), max(hi, b.Y+b.H)
	}
	return lo <= 0, hi >= 400
}

// The rows of a list with a MoveAnimation glide from where they showed as
// rows above them go or come, close the gap of rows that went and open
// that of rows that came; scrolling, and a desktop asking for less
// motion, move them at once.
func TestListMoveAnimation(t *testing.T) {
	m := laNewMoveList(t, 50, nil)
	// The first three rows go: the rows below show where they were, and
	// come up over the gap.
	m.set(m.ids.Peek()[3:])
	if y := m.at(3); y <= 100 || y > 120 {
		t.Fatalf("the rows went: item 3 shows at %v, not where it was", y)
	}
	m.tt.Advance(50 * time.Millisecond)
	if y := m.at(3); !(y > 0 && y < 120) {
		t.Errorf("on the way, item 3 shows at %v", y)
	}
	if _, bottom := m.covered(); !bottom {
		t.Error("on the way, the rows leave a gap at the bottom")
	}
	m.tt.Advance(time.Second)
	if y := m.at(3); y != 0 {
		t.Errorf("done, item 3 shows at %v", y)
	}

	// Two rows come below item 5: the rows below them show where they
	// were and go down; the rows above stay.
	ids := m.ids.Peek()
	k := slices.Index(ids, 5) + 1
	m.set(slices.Insert(slices.Clone(ids), k, 100, 101))
	if a, b := m.at(5), m.at(6); a != 80 || b < 100 || b > 120 {
		t.Fatalf("rows came: item 5 at %v, item 6 at %v", a, b)
	}
	m.tt.Advance(time.Second)
	if a, b, c := m.at(5), m.at(100), m.at(6); a != 80 || b != 120 || c != 200 {
		t.Errorf("done: item 5 at %v, item 100 at %v, item 6 at %v", a, b, c)
	}

	// Rows come above the top, and the app scrolls to them: the rows
	// shown slide down, the new ones coming in from above.
	m.ids.Set(append([]int{200, 201, 202}, m.ids.Peek()...))
	m.l.ScrollTo(0, style.Start)
	m.tt.Frame()
	if a, b := m.at(3), m.at(200); a > 20 || b > -100 {
		t.Fatalf("rows came above: item 3 at %v, item 200 at %v", a, b)
	}
	if top, bottom := m.covered(); !top || !bottom {
		t.Errorf("rows came above: the rows reach the top %v, the bottom %v", top, bottom)
	}
	m.tt.Advance(time.Second)
	if a, b := m.at(3), m.at(200); a != 120 || b != 0 {
		t.Errorf("done: item 3 at %v, item 200 at %v", a, b)
	}

	// Scrolling moves the rows at once.
	m.tt.MoveTo(Point{100, 100})
	m.tt.Scroll(Point{100, 100}, 0, 80)
	if y := m.at(3); y != 40 {
		t.Errorf("scrolled: item 3 at %v", y)
	}

	// Without motion, rows go to their places at once.
	m.tt.SetPreferences(Preferences{ReduceMotion: true})
	m.l.ScrollTo(0, style.Start)
	m.tt.Frame()
	m.set(m.ids.Peek()[2:])
	if y := m.at(202); y != 0 {
		t.Errorf("reduced motion: item 202 at %v", y)
	}
}

// A list with a MoveAnimation whose rows are laid out again unchanged
// leaves them in place, and asks for no frames.
func TestListMoveAnimationKeepsRowsInPlace(t *testing.T) {
	m := laNewMoveList(t, 30, nil)
	m.set(slices.Clone(m.ids.Peek()))
	for _, id := range []int{0, 5, 9} {
		if y, want := m.at(id), float32(40*id); y != want {
			t.Errorf("item %d at %v, want %v", id, y, want)
		}
	}
	if m.tt.Animating() || m.tt.FrameRequested() {
		t.Error("rows in place still ask for frames")
	}
}

// A list showing its end keeps it in place as a row in view goes: the
// rows above it glide down over its gap, those below stay.
func TestListMoveAnimationAtTheEnd(t *testing.T) {
	m := laNewMoveList(t, 50, nil)
	m.l.ScrollToEnd()
	m.tt.Frame()
	if a, b := m.at(44), m.at(46); a != 160 || b != 240 {
		t.Fatalf("at the end: item 44 at %v, item 46 at %v", a, b)
	}
	m.set(slices.DeleteFunc(slices.Clone(m.ids.Peek()), func(id int) bool { return id == 45 }))
	if a, b := m.at(44), m.at(46); a > 170 || b != 240 {
		t.Fatalf("a row went: item 44 at %v, item 46 at %v", a, b)
	}
	m.tt.Advance(50 * time.Millisecond)
	if a := m.at(44); !(a > 160 && a < 200) {
		t.Errorf("on the way, item 44 at %v", a)
	}
	m.tt.Advance(time.Second)
	if a, b := m.at(44), m.at(46); a != 200 || b != 240 {
		t.Errorf("done: item 44 at %v, item 46 at %v", a, b)
	}
}

// Rows going in the frame the user scrolls glide from where the scroll
// alone would show them: the rows the change leaves in place scroll as
// the others.
func TestListMoveAnimationWhileScrolling(t *testing.T) {
	m := laNewMoveList(t, 50, nil)
	m.ids.Set(slices.DeleteFunc(slices.Clone(m.ids.Peek()), func(id int) bool { return id == 2 }))
	m.tt.MoveTo(Point{100, 100})
	m.tt.Scroll(Point{100, 100}, 0, 40)
	// Item 1 stays, scrolled up by 40; item 3, which closes the gap of
	// item 2, shows where the scroll alone would have it.
	if a, b := m.at(1), m.at(3); a != 0 || b < 60 || b > 80 {
		t.Fatalf("scrolled as a row went: item 1 at %v, item 3 at %v", a, b)
	}
	m.tt.Advance(time.Second)
	if a, b := m.at(1), m.at(3); a != 0 || b != 40 {
		t.Errorf("done: item 1 at %v, item 3 at %v", a, b)
	}
}

// Moving through the rows without rows coming or going scrolls at once,
// as without a MoveAnimation.
func TestListMoveAnimationRevealsAtOnce(t *testing.T) {
	m := laNewMoveList(t, 50, nil)
	m.l.ScrollTo(5, style.Start)
	m.tt.Frame()
	if y := m.at(5); y != 0 {
		t.Errorf("scrolled to item 5: it shows at %v", y)
	}
	if m.tt.Animating() {
		t.Error("scrolled to item 5: the list still animates")
	}
}

// The header pinned at the top of a list with a MoveAnimation stays
// there as the rows under it glide.
func TestListMoveAnimationKeepsTheHeaderPinned(t *testing.T) {
	m := laNewMoveList(t, 60, func(id int) bool { return id%10 == 0 })
	m.l.ScrollTo(11, style.Start)
	m.tt.Frame()
	if y := m.at(10); y != 0 {
		t.Fatalf("scrolled: the header of item 10 at %v", y)
	}
	// Rows above the view go: the rows in view stay with their items, and
	// the header with them.
	m.set(slices.DeleteFunc(slices.Clone(m.ids.Peek()), func(id int) bool { return id >= 1 && id <= 3 }))
	if y := m.at(10); y != 0 {
		t.Errorf("rows went above: the header of item 10 at %v", y)
	}
	// Rows in view go: the rows below glide up under the header.
	m.set(slices.DeleteFunc(slices.Clone(m.ids.Peek()), func(id int) bool { return id == 12 || id == 13 }))
	if m.at(14) == 80 {
		t.Fatal("the rows did not glide")
	}
	if y := m.at(10); y != 0 {
		t.Errorf("rows gliding: the header of item 10 at %v", y)
	}
	m.tt.Advance(time.Second)
	if y, z := m.at(10), m.at(14); y != 0 || z != 80 {
		t.Errorf("done: the header of item 10 at %v, item 14 at %v", y, z)
	}
}
