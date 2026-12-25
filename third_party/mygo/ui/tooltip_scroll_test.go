package ui

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// tipRows is a list 200 DIPs wide that scrolls, of rows 150 wide and 30
// high, each with a tip of its own, and tip the number of the one showing, -1 for none.
func tipRows(t *testing.T) (tt *Tester, tip func() int) {
	t.Helper()
	tt = NewTester(func() {
		Column().Style(style.Width(200), style.Height(200), style.Overflow(style.Scroll)).Children(func() {
			for i := range 40 {
				Button(fmt.Sprint("row ", i)).Style(style.Width(150), style.Height(30), style.Shrink(0)).Tooltip(fmt.Sprint("tip ", i))
			}
		})
	}, 400, 300)
	tt.Frame()
	return tt, func() int {
		for i := range 40 {
			if slices.Contains(tt.Texts(), fmt.Sprint("tip ", i)) {
				return i
			}
		}
		return -1
	}
}

// A tip belongs to what the pointer rests on, so scrolling hides it, and
// it stays hidden until the pointer moves: then it waits as a first one
// does.
func TestTooltipGoesAsTheWheelScrolls(t *testing.T) {
	for _, precise := range []bool{true, false} {
		tt, tip := tipRows(t)
		p := Point{20, 5}
		tt.MoveTo(p)
		tt.Advance(time.Second)
		if got := tip(); got != 0 {
			t.Fatalf("precise %v: tip %d shows, want 0", precise, got)
		}
		tt.SendScroll(p, ScrollEvent{DY: 10, Precise: precise})
		if got := tip(); got != -1 {
			t.Errorf("precise %v: tip %d stayed as the wheel scrolled", precise, got)
		}
		tt.Advance(2 * time.Second)
		if got := tip(); got != -1 {
			t.Errorf("precise %v: tip %d came back with the pointer still", precise, got)
		}
		tt.MoveTo(Point{25, 5})
		tt.Advance(500 * time.Millisecond)
		if got := tip(); got != -1 {
			t.Errorf("precise %v: tip %d came back before the delay", precise, got)
		}
		tt.Advance(200 * time.Millisecond)
		if got := tip(); got != 0 {
			t.Errorf("precise %v: tip %d shows once the pointer moved and rested, want 0", precise, got)
		}
	}
}

// The row an app's own scroll brings under a pointer at rest shows its
// tip, though the row whose tip showed went with the scroll: at once
// after that one, or once its delay is over with no TooltipWarm.
func TestTooltipOfTheRowAnAppScrollsTo(t *testing.T) {
	rows := make([]int, 200)
	for i := range rows {
		rows[i] = i
	}
	for _, warm := range []time.Duration{0, -1} {
		var l *ListElement[int, int]
		tt := NewTester(func() {
			c := cur()
			Themed(func() *Theme {
				th := *c.Theme()
				th.TooltipWarm = warm
				return &th
			}).Children(func() {
				l = List(rows, func(i int) int { return i }, func(i int, _ ListRow) {
					Button(fmt.Sprint("row ", i)).Style(style.Height(20)).Tooltip(fmt.Sprint("tip ", i))
				})
				l.Style(style.Width(200), style.Height(200))
			})
		}, 400, 300)
		tt.Frame()
		tt.MoveTo(Point{50, 50})
		tt.Advance(time.Second)
		if !tt.HasText("tip 2") {
			t.Fatalf("warm %v: no tip on row 2", warm)
		}
		l.ScrollTo(50, style.Start)
		tt.Frame()
		tt.Advance(time.Second)
		if !tt.HasText("tip 52") || tt.HasText("tip 2") {
			t.Errorf("warm %v: texts %q, want the tip of row 52", warm, tt.Texts())
		}
	}
}

// The tips of the rows scrolling by under the pointer do not flash, and
// the one it stops on shows once the scrolling is over.
func TestTooltipsDoNotFlashAsRowsScrollBy(t *testing.T) {
	for _, precise := range []bool{true, false} {
		tt, tip := tipRows(t)
		p := Point{20, 5}
		tt.MoveTo(p)
		tt.Advance(time.Second)
		for i := range 60 {
			tt.SendScroll(p, ScrollEvent{DY: 10, Precise: precise})
			if got := tip(); got != -1 {
				t.Fatalf("precise %v: tip %d shows after %d scrolls", precise, got, i+1)
			}
			tt.Advance(16 * time.Millisecond)
		}
		tt.Advance(time.Second)
		if got := tip(); got != 20 {
			t.Errorf("precise %v: tip %d shows once the scrolling stopped, want 20", precise, got)
		}
	}
}

// A wheel an element takes itself, as a chart zooming, or that scrolls
// nothing, moves nothing away, and leaves the tip.
func TestTooltipStaysWhereNothingScrolls(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(100)).Tooltip("a value").
			OnScroll(func(ScrollEvent) bool { return true })
		Button("Open").Tooltip("Opens a file")
	}, 400, 300)
	tt.Frame()
	open := box(t, tt, "Open")
	for tip, p := range map[string]Point{"a value": {20, 20}, "Opens a file": {open.X + 5, open.Y + 5}} {
		tt.MoveTo(p)
		tt.Advance(time.Second)
		tt.Scroll(p, 0, 10)
		if !tt.HasText(tip) {
			t.Errorf("%q went though nothing scrolled: %q", tip, tt.Texts())
		}
	}
}

// The tip of the focused element goes too as it scrolls, and does not
// come back as the pointer moves elsewhere.
func TestFocusTooltipGoesAsTheWheelScrolls(t *testing.T) {
	tt, tip := tipRows(t)
	tt.Key(0, KeyTab)
	if got := tip(); got != 0 {
		t.Fatalf("tip %d shows for the focus, want 0", got)
	}
	tt.Scroll(Point{190, 100}, 0, 5) // beside the rows
	if got := tip(); got != -1 {
		t.Errorf("tip %d stayed as the wheel scrolled", got)
	}
	tt.MoveTo(Point{390, 290})
	tt.Advance(time.Second)
	if got := tip(); got != -1 {
		t.Errorf("tip %d came back as the pointer moved elsewhere", got)
	}
	tt.Key(0, KeyTab)
	if got := tip(); got != 1 {
		t.Errorf("tip %d shows for the next focus, want 1", got)
	}
}
