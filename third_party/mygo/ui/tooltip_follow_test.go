package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// TestTooltipFollowsPointer: the tip of a wide row following the pointer
// shows above the pointer, centered on it, and moves as the pointer
// does; it stays in the window by its edge; a tip shown for the keyboard
// focus goes above the middle of the element.
func TestTooltipFollowsPointer(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Padding(80, 0), style.Gap(20)).Children(func() {
			Button("A row as wide as the window").Style(style.Width(style.Fill)).
				Tooltip("Follows").TooltipFollowsPointer()
		})
	}, 400, 300)
	row := box(t, tt, "A row as wide as the window")
	var last Rect
	for i, x := range []float32{row.X + 60, row.X + 200} {
		at := Point{x, row.Y + row.H/2}
		if i == 0 {
			tt.MoveTo(at)
			tt.Advance(time.Second)
		} else {
			// Shown already: it moves with the pointer, at once.
			tt.MoveTo(at)
			tt.Advance(16 * time.Millisecond)
		}
		r := tipBox(t, tt, "Follows", 8, 4)
		if absf(r.X+r.W/2-at.X) > 0.5 || absf(r.Y+r.H+6-at.Y) > 0.5 {
			t.Errorf("with the pointer at %v, the tip is at %v, not above it, centered", at, r)
		}
		if i > 0 && r.X == last.X {
			t.Errorf("the tip stayed at %v as the pointer moved", r)
		}
		last = r
	}
	// By the window's right edge, it stays in the window.
	tt.MoveTo(Point{row.X + row.W - 2, row.Y + row.H/2})
	tt.Advance(16 * time.Millisecond)
	if r := tipBox(t, tt, "Follows", 8, 4); r.X+r.W > 400 {
		t.Errorf("by the window's edge, the tip is at %v, past it", r)
	}
	// For the keyboard focus, above the middle of the row.
	tt.MoveTo(Point{390, 290})
	tt.Advance(time.Second)
	tt.Key(0, KeyTab)
	r := tipBox(t, tt, "Follows", 8, 4)
	if r.Y+r.H > row.Y || absf(r.X+r.W/2-(row.X+row.W/2)) > 0.5 {
		t.Errorf("the tip of the focus is at %v, not above the middle of %v", r, row)
	}
}

// TestTooltipFollowsPointerAlong: a tip following the pointer along x
// alone shows beside the element, as TooltipPlacement places it, at the
// pointer's x; TooltipBase's follows it too.
func TestTooltipFollowsPointerAlong(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Padding(80, 0), style.Gap(40)).Children(func() {
			Button("Along x").Style(style.Width(style.Fill), style.Height(60)).
				Tooltip("Across").TooltipFollowsPointer(style.Horizontal).
				TooltipPlacement(Placement{Side: SideBottom, Align: style.Start, Offset: 4})
			b := Button("Base").Style(style.Width(style.Fill))
			TooltipBase(b, "Base tip", func(tip Element) {
				tip.Style(style.Padding(4))
				Text("Base tip")
			})
			b.TooltipFollowsPointer()
		})
	}, 400, 300)
	a := box(t, tt, "Along x")
	at := Point{a.X + 120, a.Y + 10}
	tt.MoveTo(at)
	tt.Advance(time.Second)
	r := tipBox(t, tt, "Across", 8, 4)
	if absf(r.X-at.X) > 0.5 || absf(r.Y-(a.Y+a.H+4)) > 0.5 {
		t.Errorf("with the pointer at %v, the tip is at %v, not below %v starting at the pointer", at, r, a)
	}
	at.Y += 30
	tt.MoveTo(at)
	tt.Advance(16 * time.Millisecond)
	if r2 := tipBox(t, tt, "Across", 8, 4); r2 != r {
		t.Errorf("the tip moved from %v to %v as the pointer moved down, following x alone", r, r2)
	}
	b := box(t, tt, "Base")
	at = Point{b.X + 300, b.Y + b.H/2}
	tt.MoveTo(at)
	tt.Advance(time.Second)
	if r := tipBox(t, tt, "Base tip", 4, 4); absf(r.X+r.W/2-at.X) > 0.5 || r.Y+r.H > at.Y {
		t.Errorf("with the pointer at %v, TooltipBase's tip is at %v, not above it", at, r)
	}
}

// TestTooltipAtPointer: the tip of a wide row at the pointer shows
// above the pointer where it is as the tip shows, and stays there while
// the pointer moves on the row; shown again, after the pointer left, it
// shows where the pointer is then; on another row, shown at once as the
// pointer comes from the first, by the pointer there; for the keyboard
// focus, above the middle of the row.
func TestTooltipAtPointer(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Padding(80, 0)).Children(func() {
			Button("First row").Style(style.Width(style.Fill)).Tooltip("First").TooltipAtPointer()
			Button("Second row").Style(style.Width(style.Fill)).Tooltip("Second").TooltipAtPointer()
		})
	}, 400, 300)
	above := func(text string, at Point) Rect {
		t.Helper()
		r := tipBox(t, tt, text, 8, 4)
		if absf(r.X+r.W/2-at.X) > 0.5 || absf(r.Y+r.H+6-at.Y) > 0.5 {
			t.Errorf("the tip %q is at %v, not above %v, centered", text, r, at)
		}
		return r
	}
	first := box(t, tt, "First row")
	at := Point{first.X + 100, first.Y + first.H/2}
	tt.MoveTo(at)
	tt.Advance(time.Second)
	r := above("First", at)
	for _, dx := range []float32{40, 160} {
		tt.MoveTo(Point{at.X + dx, at.Y + 2})
		tt.Advance(16 * time.Millisecond)
		if r2 := tipBox(t, tt, "First", 8, 4); r2 != r {
			t.Errorf("the tip moved from %v to %v as the pointer moved on the row", r, r2)
		}
	}
	// Away and back, at another x: where the pointer is now.
	tt.MoveTo(Point{390, 290})
	tt.Advance(time.Second)
	at = Point{first.X + 250, first.Y + first.H/2}
	tt.MoveTo(at)
	tt.Advance(time.Second)
	above("First", at)
	// On to the next row, its tip shown at once: by the pointer there.
	second := box(t, tt, "Second row")
	at = Point{second.X + 60, second.Y + second.H/2}
	tt.MoveTo(at)
	tt.Advance(16 * time.Millisecond)
	r = above("Second", at)
	tt.MoveTo(Point{at.X + 120, at.Y})
	tt.Advance(16 * time.Millisecond)
	if r2 := tipBox(t, tt, "Second", 8, 4); r2 != r {
		t.Errorf("the second row's tip moved from %v to %v as the pointer moved on it", r, r2)
	}
	// For the keyboard focus, above the middle of the row.
	tt.MoveTo(Point{390, 290})
	tt.Advance(time.Second)
	tt.Key(0, KeyTab)
	r = tipBox(t, tt, "First", 8, 4)
	if r.Y+r.H > first.Y || absf(r.X+r.W/2-(first.X+first.W/2)) > 0.5 {
		t.Errorf("the tip of the focus is at %v, not above the middle of %v", r, first)
	}
}

// TestTooltipAtPointerAlong: a tip at the pointer along x alone shows
// beside the element, as TooltipPlacement places it, at the pointer's x
// as it showed; TooltipAtPointer after TooltipFollowsPointer has the tip
// stay, and the other way round follow.
func TestTooltipAtPointerAlong(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Padding(80, 0), style.Gap(40)).Children(func() {
			Button("Along x").Style(style.Width(style.Fill), style.Height(60)).
				Tooltip("Across").TooltipFollowsPointer().TooltipAtPointer(style.Horizontal).
				TooltipPlacement(Placement{Side: SideBottom, Align: style.Start, Offset: 4})
			Button("Follows").Style(style.Width(style.Fill)).
				Tooltip("Follows tip").TooltipAtPointer().TooltipFollowsPointer()
		})
	}, 400, 300)
	a := box(t, tt, "Along x")
	at := Point{a.X + 120, a.Y + 10}
	tt.MoveTo(at)
	tt.Advance(time.Second)
	r := tipBox(t, tt, "Across", 8, 4)
	if absf(r.X-at.X) > 0.5 || absf(r.Y-(a.Y+a.H+4)) > 0.5 {
		t.Errorf("with the pointer at %v, the tip is at %v, not below %v starting at the pointer", at, r, a)
	}
	tt.MoveTo(Point{at.X + 80, at.Y + 30})
	tt.Advance(16 * time.Millisecond)
	if r2 := tipBox(t, tt, "Across", 8, 4); r2 != r {
		t.Errorf("the tip moved from %v to %v as the pointer moved on the element", r, r2)
	}
	tt.MoveTo(Point{390, 290})
	tt.Advance(time.Second)
	f := box(t, tt, "Follows")
	at = Point{f.X + 100, f.Y + f.H/2}
	tt.MoveTo(at)
	tt.Advance(time.Second)
	r = tipBox(t, tt, "Follows tip", 8, 4)
	tt.MoveTo(Point{at.X + 100, at.Y})
	tt.Advance(16 * time.Millisecond)
	if r2 := tipBox(t, tt, "Follows tip", 8, 4); absf(r2.X-r.X-100) > 0.5 {
		t.Errorf("the tip moved from %v to %v as the pointer moved 100 DIPs, not with it", r, r2)
	}
}

// TestTooltipPlacement: TooltipPlacement places the tip on the side and
// with the alignment it says, flipping where there is no room.
func TestTooltipPlacement(t *testing.T) {
	tt := NewTester(func() {
		Button("At the top").Style(style.Width(style.Fill)).Tooltip("Flipped").TooltipFollowsPointer()
		Column().Style(style.Padding(100, 40), style.Align(style.Start)).Children(func() {
			Button("Placed").Tooltip("Right of it").TooltipPlacement(Placement{Side: SideRight, Align: style.Start, Offset: 8})
		})
	}, 400, 300)
	tt.Hover("Placed")
	tt.Advance(time.Second)
	b, r := box(t, tt, "Placed"), tipBox(t, tt, "Right of it", 8, 4)
	if absf(r.X-(b.X+b.W+8)) > 0.5 || absf(r.Y-b.Y) > 0.5 {
		t.Errorf("the tip is at %v, not right of %v, at its top", r, b)
	}
	// Following the pointer by the window's top: below the pointer.
	tt.MoveTo(Point{390, 290})
	tt.Advance(time.Second)
	top := box(t, tt, "At the top")
	at := Point{top.X + 100, top.Y + 4}
	tt.MoveTo(at)
	tt.Advance(time.Second)
	if r := tipBox(t, tt, "Flipped", 8, 4); absf(r.Y-(at.Y+6)) > 0.5 {
		t.Errorf("with the pointer at %v by the window's top, the tip is at %v, not below it", at, r)
	}
}

// tipBox returns the box of the tip around text, padded px and py.
func tipBox(t *testing.T, tt *Tester, text string, px, py float32) Rect {
	t.Helper()
	r := box(t, tt, text)
	return Rect{r.X - px, r.Y - py, r.W + 2*px, r.H + 2*py}
}
