package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A collapsed split hides the pane its size measures and the divider, the
// other pane taking all the room, and keeps the size and what the hidden
// pane holds for when it shows again.
func TestSplitCollapsed(t *testing.T) {
	size := NewSignal[float32](120)
	hidden := NewSignal(true)
	built := 0
	tt := NewTester(func() {
		Split(size, func() {
			built++
			pane("first")()
		}, pane("second")).Collapsed(hidden).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 400, 300)
	tt.Frame()
	if _, ok := tt.Find("first"); ok {
		t.Error("the first pane shows, collapsed")
	}
	if _, ok := tt.Find("Divider"); ok {
		t.Error("the divider shows, collapsed")
	}
	if r := box(t, tt, "second"); r != (Rect{0, 0, 400, 300}) {
		t.Errorf("the second pane of a collapsed split is at %v, want all of it", r)
	}
	// Nothing to Tab to: the divider is out of the focus order.
	tt.Key(0, KeyTab)
	if tt.Focused("Divider") {
		t.Error("Tab reaches the hidden divider")
	}

	hidden.Set(false)
	tt.Frame()
	if r := box(t, tt, "first"); r != (Rect{0, 0, 120, 300}) {
		t.Errorf("shown again, the first pane is at %v, want its 120 DIPs", r)
	}
	box(t, tt, "Divider")
	if r := box(t, tt, "second"); r != (Rect{121, 0, 279, 300}) {
		t.Errorf("shown again, the second pane is at %v", r)
	}
	if built != 1 {
		t.Errorf("the first pane was built %d times, want once", built)
	}

	// The focus on the divider moves out as it hides.
	tt.Focus("Divider")
	hidden.Set(true)
	tt.Frame()
	if tt.Focused("Divider") {
		t.Error("the hidden divider keeps the focus")
	}
	if size.Peek() != 120 {
		t.Errorf("collapsing changed the size to %v", size.Peek())
	}
}

// With Second, the second pane collapses, whichever order the methods
// come in, and the first takes the room; vertically too.
func TestSplitCollapsedSecond(t *testing.T) {
	for _, before := range []bool{false, true} {
		size := NewSignal[float32](80)
		hidden := NewSignal(true)
		tt := NewTester(func() {
			sp := SplitVertical(size, pane("top"), pane("bottom"))
			if before {
				sp.Collapsed(hidden).Second()
			} else {
				sp.Second().Collapsed(hidden)
			}
			sp.Style(style.Width(style.Fill), style.Height(style.Fill))
		}, 300, 400)
		tt.Frame()
		if _, ok := tt.Find("bottom"); ok {
			t.Errorf("collapsed before Second %v: the second pane shows", before)
		}
		if r := box(t, tt, "top"); r != (Rect{0, 0, 300, 400}) {
			t.Errorf("collapsed before Second %v: the first pane is at %v", before, r)
		}
		hidden.Set(false)
		tt.Frame()
		if r := box(t, tt, "bottom"); r != (Rect{0, 320, 300, 80}) {
			t.Errorf("collapsed before Second %v, shown again: the second pane is at %v", before, r)
		}
	}
}

// The pane shown takes all the room past its maximum, in a split by
// percentage too.
func TestSplitCollapsedPastLimits(t *testing.T) {
	share := NewSignal[float32](30)
	tt := splitTester(SplitPercent, share, "first", "second", false, 400, 300, func(sp *SplitElement) {
		sp.Limits(SplitLimits{SecondMax: 100}).Collapsed(true)
	})
	if r := box(t, tt, "second"); r != (Rect{0, 0, 400, 300}) {
		t.Errorf("the second pane is at %v, want all of it", r)
	}
	if share.Peek() != 30 {
		t.Errorf("the share is %v, want 30", share.Peek())
	}
}

// Right to left, the first pane collapsed, the second takes the room.
func TestSplitCollapsedSideways(t *testing.T) {
	tt := splitTester(Split, NewSignal[float32](100), "first", "second", true, 400, 300, func(sp *SplitElement) {
		sp.Collapsed(true)
	})
	if r := box(t, tt, "second"); r != (Rect{0, 0, 400, 300}) {
		t.Errorf("the second pane is at %v, want all of it", r)
	}
}
