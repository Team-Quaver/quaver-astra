package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// pane makes a split's pane filling it, labeled s.
func pane(s string) func() {
	return func() { Box().Label(s).Style(style.Width(style.Fill), style.Height(style.Fill)) }
}

// splitTester shows the split make makes, filling the window, w×h, right
// to left when rtl, applying opts to it.
func splitTester(make func(*Signal[float32], func(), func()) *SplitElement, size *Signal[float32], first, second string, rtl bool, w, h float32, opts ...func(*SplitElement)) *Tester {
	tt := NewTester(func() {
		dir := LeftToRight
		if rtl {
			dir = RightToLeft
		}
		Box().Direction(dir).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			sp := make(size, pane(first), pane(second))
			sp.Style(style.Width(style.Fill), style.Height(style.Fill))
			for _, o := range opts {
				o(sp)
			}
		})
	}, w, h)
	// The divider's handle goes where its first painting put it.
	tt.Frame()
	return tt
}

// TestSplitPercent: a split by percentage keeps its share as the room
// changes, without changing the percentage; a drag and the arrows change
// it; each pane keeps 40 DIPs.
func TestSplitPercent(t *testing.T) {
	first := NewSignal[float32](75)
	tt := splitTester(SplitVerticalPercent, first, "top", "bottom", false, 300, 401)
	if r := box(t, tt, "bottom"); r.Y != 301 {
		t.Fatalf("three quarters of 400: the second pane starts at %v, want 301", r.Y)
	}
	tt.Resize(300, 201)
	tt.Frame()
	if r := box(t, tt, "bottom"); r.Y != 151 {
		t.Errorf("three quarters of 200: the second pane starts at %v, want 151", r.Y)
	}
	if first.Peek() != 75 {
		t.Errorf("resizing the window changed the first pane's percentage to %v", first.Peek())
	}
	tt.Drag(Point{100, 150.5}, Point{100, 100.5})
	if first.Peek() != 50 {
		t.Errorf("dragged to the middle, the first pane takes %v%%, want 50", first.Peek())
	}
	tt.Key(0, KeyUp)
	if first.Peek() != 45 {
		t.Errorf("Up from the middle: %v, want 45", first.Peek())
	}
	// Each pane keeps 40 DIPs.
	first.Set(100)
	tt.Frame()
	if r := box(t, tt, "bottom"); r.Y != 201-40 {
		t.Errorf("100%%: the second pane starts at %v, want %v", r.Y, 201-40)
	}
	// And as the room changes.
	tt.Resize(300, 401)
	tt.Frame()
	if r := box(t, tt, "bottom"); r.Y != 401-40 {
		t.Errorf("100%% in a window 401 high: the second pane starts at %v, want %v", r.Y, 401-40)
	}
	first.Set(0)
	tt.Frame()
	if r := box(t, tt, "bottom"); r.Y != 41 {
		t.Errorf("0%%: the second pane starts at %v, want 41", r.Y)
	}
	tt.Resize(300, 201)
	tt.Frame()
	if r := box(t, tt, "bottom"); r.Y != 41 || first.Peek() != 0 {
		t.Errorf("0%% in a window 201 high: the second pane starts at %v, the percentage %v", r.Y, first.Peek())
	}
}

// TestSplitPercentResetOnDoubleClick: a double click on a split by
// percentage's divider puts it back at the percentage Reset gives.
func TestSplitPercentResetOnDoubleClick(t *testing.T) {
	first := NewSignal[float32](75)
	tt := splitTester(SplitVerticalPercent, first, "top", "bottom", false, 300, 401, func(sp *SplitElement) { sp.Reset(50) })
	tt.Drag(Point{100, 300.5}, Point{100, 100.5})
	if first.Peek() != 25 {
		t.Fatalf("dragged to a quarter, the first pane takes %v%%", first.Peek())
	}
	tt.ClickCount(Point{100, 100.5}, 2)
	tt.Frame()
	if first.Peek() != 50 {
		t.Errorf("double click on the divider: first pane takes %v%%, want 50", first.Peek())
	}
	if r := box(t, tt, "bottom"); r.Y != 201 {
		t.Errorf("the second pane starts at %v after the reset, want 201", r.Y)
	}
}

// TestSplitPercentSideways: a split by percentage side by side, either
// way, takes its share from its start, and a drag toward the second pane
// widens the first.
func TestSplitPercentSideways(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		first := NewSignal[float32](25)
		tt := splitTester(SplitPercent, first, "first", "second", rtl, 401, 200)
		// The divider at 100 from the start.
		x := float32(100.5)
		if rtl {
			x = 401 - 100.5
		}
		if r := box(t, tt, "second"); !rtl && r.X != 101 || rtl && r.X != 0 {
			t.Errorf("rtl %v: a quarter of 400: the second pane is at %v", rtl, r.X)
		}
		to := x + 100
		if rtl {
			to = x - 100
		}
		tt.Drag(Point{x, 100}, Point{to, 100})
		if first.Peek() != 50 {
			t.Errorf("rtl %v: dragged 100 DIPs, the first pane takes %v%%, want 50", rtl, first.Peek())
		}
	}
}

// TestSplitShrinks: with less room the first pane gives way, the size
// kept for when there is room again; assistive technology hears the size
// that shows, and a drag and the arrows start from it.
func TestSplitShrinks(t *testing.T) {
	size := NewSignal[float32](450)
	tt := splitTester(SplitVertical, size, "top", "bottom", false, 300, 600)
	tt.UseScreenReader()
	tt.Resize(300, 300)
	tt.Frame()
	if r := box(t, tt, "bottom"); r.Y != 300-40 {
		t.Fatalf("in a window 300 high, the second pane starts at %v, want %v", r.Y, 300-40)
	}
	if size.Peek() != 450 {
		t.Errorf("shrinking the window changed the size to %v", size.Peek())
	}
	dividers := 0
	for _, n := range tt.accessTree().Nodes {
		if n.Role == platform.RoleSplitter {
			dividers++
			if n.Now != 259 || n.Max != 259 {
				t.Errorf("the divider says %v of at most %v, want 259 of 259", n.Now, n.Max)
			}
		}
	}
	if dividers != 1 {
		t.Errorf("assistive technology sees %d dividers", dividers)
	}
	tt.Resize(300, 600)
	tt.Frame()
	if r := box(t, tt, "bottom"); r.Y != 451 {
		t.Errorf("made high again, the second pane starts at %v, want 451", r.Y)
	}
	tt.Resize(300, 300)
	tt.Frame()
	// The divider shows at 259.
	tt.Drag(Point{100, 259.5}, Point{100, 219.5})
	if size.Peek() != 219 {
		t.Errorf("dragged 40 DIPs up from where it shows, the first pane is %v high, want 219", size.Peek())
	}
	size.Set(450)
	tt.Frame()
	tt.Key(0, KeyUp)
	if size.Peek() != 249 {
		t.Errorf("Up from where it shows: %v, want 249", size.Peek())
	}
}

// TestSplitShrinksSideways: side by side, either way, the first pane
// gives way to the room, and a drag starts from where the divider shows.
func TestSplitShrinksSideways(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		size := NewSignal[float32](350)
		tt := splitTester(Split, size, "first", "second", rtl, 400, 200)
		tt.Resize(200, 200)
		tt.Frame()
		r := box(t, tt, "second")
		if want := float32(200 - 40); !rtl && r.X != want || rtl && r.X != 0 {
			t.Errorf("rtl %v: in a window 200 wide, the second pane is at %v", rtl, r.X)
		}
		// The divider shows 159 from the start.
		x := float32(159.5)
		if rtl {
			x = 200 - 159.5
		}
		to := x - 20
		if rtl {
			to = x + 20
		}
		tt.Drag(Point{x, 100}, Point{to, 100})
		if size.Peek() != 139 {
			t.Errorf("rtl %v: dragged 20 DIPs from where the divider shows, the first pane is %v, want 139", rtl, size.Peek())
		}
	}
}

// TestSplitVertical: a vertical split puts the second pane below the
// divider, and a drag down grows the first.
func TestSplitVertical(t *testing.T) {
	size := NewSignal[float32](60)
	tt := splitTester(SplitVertical, size, "top", "bottom", false, 300, 200)
	if r := box(t, tt, "bottom"); r.Y != 61 || r.Y+r.H != 200 {
		t.Fatalf("the second pane is at %v", r)
	}
	tt.Press(Point{100, 60.5}, 0)
	tt.MoveTo(Point{100, 100.5})
	tt.Release(Point{100, 100.5})
	if size.Peek() != 100 {
		t.Errorf("dragged 40 DIPs down, the first pane is %v high", size.Peek())
	}
}

// TestSplitDragKeepsOvershoot: a drag past a pane's least keeps the
// divider there until the pointer comes back over it, and the next drag
// starts afresh.
func TestSplitDragKeepsOvershoot(t *testing.T) {
	size := NewSignal[float32](120)
	tt := splitTester(Split, size, "left", "right", false, 400, 200)
	x, y := float32(120.5), float32(100)
	tt.Press(Point{x, y}, 0)
	// 80 DIPs to the first pane's least, 40, and 200 past it.
	tt.MoveTo(Point{x - 280, y})
	if size.Peek() != 40 {
		t.Fatalf("dragged past the least, the first pane is %v wide", size.Peek())
	}
	tt.MoveTo(Point{x - 130, y})
	if size.Peek() != 40 {
		t.Errorf("150 DIPs back, still 50 past the divider, the first pane is %v wide", size.Peek())
	}
	tt.MoveTo(Point{x - 30, y})
	if size.Peek() != 90 {
		t.Errorf("100 more back, 50 over the divider, the first pane is %v wide", size.Peek())
	}
	tt.Release(Point{x - 30, y})
	// The next drag starts afresh.
	tt.Drag(Point{90.5, y}, Point{110.5, y})
	if size.Peek() != 110 {
		t.Errorf("a new drag of 20 DIPs right, the first pane is %v wide", size.Peek())
	}
}

// TestSplitResetOnDoubleClick: a double click on the divider puts the
// pane back at Reset's size; a single click does not.
func TestSplitResetOnDoubleClick(t *testing.T) {
	size := NewSignal[float32](120)
	tt := splitTester(Split, size, "left", "right", false, 400, 200, func(sp *SplitElement) { sp.Reset(220) })
	tt.Drag(Point{120.5, 100}, Point{170.5, 100})
	if size.Peek() != 170 {
		t.Fatalf("dragged to 170, the first pane is %v", size.Peek())
	}
	tt.ClickAt(Point{170.5, 100})
	if size.Peek() != 170 {
		t.Errorf("a click reset the first pane to %v", size.Peek())
	}
	tt.ClickCount(Point{170.5, 100}, 2)
	tt.Frame()
	if size.Peek() != 220 {
		t.Errorf("double click on the divider: first pane %v, want 220", size.Peek())
	}
	if r := box(t, tt, "right"); r.X != 221 {
		t.Errorf("the second pane starts at %v after the reset, want 221", r.X)
	}
}

// TestSplitResetKeepsSizeForLater: Reset's size, more than the room
// allows, shows as much as there is, kept for when there is more.
func TestSplitResetKeepsSizeForLater(t *testing.T) {
	size := NewSignal[float32](120)
	tt := splitTester(Split, size, "left", "right", false, 200, 200, func(sp *SplitElement) { sp.Reset(220) })
	tt.ClickCount(Point{120.5, 100}, 2)
	tt.Frame()
	if size.Peek() != 220 {
		t.Fatalf("double click in a window 200 wide: first pane %v, want 220", size.Peek())
	}
	if r := box(t, tt, "right"); r.X != 160 {
		t.Errorf("the second pane starts at %v in a window 200 wide, want 160", r.X)
	}
	tt.Resize(400, 200)
	tt.Frame()
	if r := box(t, tt, "right"); r.X != 221 {
		t.Errorf("made wide again, the second pane starts at %v, want 221", r.X)
	}
}

// TestSplitWithoutResetKeepsSizeOnDoubleClick: without Reset, a double
// click on the divider changes nothing.
func TestSplitWithoutResetKeepsSizeOnDoubleClick(t *testing.T) {
	size := NewSignal[float32](120)
	tt := splitTester(Split, size, "left", "right", false, 400, 200)
	tt.Drag(Point{120.5, 100}, Point{170.5, 100})
	tt.ClickCount(Point{170.5, 100}, 2)
	tt.Frame()
	if size.Peek() != 170 {
		t.Errorf("a double click without Reset changed the first pane to %v", size.Peek())
	}
}

// TestSplitSizeSetByCodeInFixedParent checks that a split inside a box of
// a size of its own, a column or a dialog's panel, follows its size set
// from code, as one filling the window does (#3083).
func TestSplitSizeSetByCodeInFixedParent(t *testing.T) {
	panes := func(size *Signal[float32]) {
		Split(size,
			func() { Box().Label("first").Style(style.Width(style.Fill), style.Height(style.Fill)) },
			func() { Box().Label("second").Style(style.Width(style.Fill), style.Height(style.Fill)) },
		).Style(style.Width(style.Fill), style.Height(style.Fill))
	}
	for _, tc := range []struct {
		name string
		view func(size *Signal[float32]) func()
	}{
		{"column", func(size *Signal[float32]) func() {
			return func() {
				Column().Style(style.Width(500), style.Height(400)).Children(func() { panes(size) })
			}
		}},
		{"dialog", func(size *Signal[float32]) func() {
			open := NewSignal(true)
			return func() {
				Dialog(open, func(panel Element) {
					panel.Style(style.Width(500), style.Height(400))
					panes(size)
				})
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			size := NewSignal(float32(100))
			tt := NewTester(tc.view(size), 800, 600)
			tt.Frame()
			if r := box(t, tt, "first"); r.W != 100 {
				t.Fatalf("first is %v wide to begin with", r.W)
			}
			size.Set(250)
			tt.Frame()
			if r := box(t, tt, "first"); r.W != 250 {
				t.Errorf("first is %v wide once the size is 250", r.W)
			}
		})
	}
}
