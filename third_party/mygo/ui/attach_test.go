package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestAttachEdgeMargin: a panel attached to an element near the window's
// edge moves along it into the window, EdgeMargin from the edge: 4 by
// default, none for a negative one; one that scrolls is no taller than
// the room below its anchor, less the margin.
func TestAttachEdgeMargin(t *testing.T) {
	edge := NewSignal[float32](0)
	tall := NewSignal(false)
	tt := NewTester(func() {
		b := ButtonBase().Label("anchor").Style(style.Position(style.Absolute), style.Left(2), style.Top(10), style.Width(40), style.Height(20))
		Dynamic(func() {
			pl := Placement{EdgeMargin: edge.Get()}
			st := style.Of(style.Width(288), style.Height(30))
			if tall.Get() {
				st = style.Of(style.Width(288), style.Overflow(style.Scroll))
			}
			AttachTo(b, pl, func(panel Element) {
				panel.Label("panel").Style(st)
				if tall.Get() {
					Box().Style(style.Height(400), style.NoShrink(true))
				}
			})
		})
	}, 320, 300)
	if r := box(t, tt, "panel"); r.X != 4 || r.Y != 30 {
		t.Errorf("default: at %v,%v, want 4,30", r.X, r.Y)
	}
	edge.Set(12)
	tt.Frame()
	if r := box(t, tt, "panel"); r.X != 12 {
		t.Errorf("edge margin 12: x %v, want 12", r.X)
	}
	edge.Set(-1)
	tt.Frame()
	if r := box(t, tt, "panel"); r.X != 2 {
		t.Errorf("no edge margin: x %v, want 2, on the anchor", r.X)
	}
	edge.Set(12)
	tall.Set(true)
	tt.Frame()
	if r := box(t, tt, "panel"); r.H != 300-30-12 {
		t.Errorf("a panel that scrolls: h %v, want %v", r.H, 300-30-12)
	}
}

// TestAttachedPlacement: AttachedPlacement tells the side a panel went
// to, the view after the frame that laid it out, Draw in that frame; and
// a panel scaled grows from its anchor.
func TestAttachedPlacement(t *testing.T) {
	top := NewSignal[float32](100)
	left := NewSignal[float32](100)
	var viewSide, drawSide Side
	var panel Element
	tt := NewTester(func() {
		b := ButtonBase().Label("anchor").Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Position(style.Absolute), style.Left(left.Get()), style.Top(top.Get()), style.Width(40), style.Height(20))
		}))
		AttachTo(b, Placement{}, func(p Element) {
			panel = p
			p.Label("panel").Style(style.Width(60), style.Height(30), style.Scale(0.5)).
				Draw(func(*Painter, Rect) { drawSide = p.AttachedPlacement().Side })
			Effect(func() { viewSide = p.AttachedPlacement().Side })
		})
	}, 400, 300)
	if viewSide != SideBottom || drawSide != SideBottom {
		t.Errorf("below: view %v, drawn %v", viewSide, drawSide)
	}
	origin := func(wantX, wantY float32) {
		t.Helper()
		r := tt.e.absRect(panel.id)
		fx, fy, ok := tt.e.attachedOrigin(panel.id, r)
		if !ok || fx != wantX || fy != wantY {
			t.Errorf("origin %v,%v (%v), want %v,%v", fx, fy, ok, wantX, wantY)
		}
	}
	// The anchor's middle, 20 into the panel's 60, on its top edge.
	origin(1.0/3, 0)
	// Without room below, it goes above: drawn so in this frame, read by
	// the view after it.
	top.Set(260)
	tt.Frame()
	if drawSide != SideTop {
		t.Errorf("above, drawn %v", drawSide)
	}
	tt.Frame()
	if viewSide != SideTop {
		t.Errorf("above, the view reads %v", viewSide)
	}
	origin(1.0/3, 1)
	// Scaled, the panel keeps its point at the anchor where it is.
	m, _ := tt.e.matrixOf(panel.id, tt.e.absRect(panel.id))
	r := tt.e.absRect(panel.id)
	x, y := m.Point(r.X+r.W/3, r.Y+r.H)
	if x != r.X+r.W/3 || y != r.Y+r.H {
		t.Errorf("the anchor's point of the panel moves to %v,%v from %v,%v", x, y, r.X+r.W/3, r.Y+r.H)
	}
}

// TestAttachAnchorHiddenFirst: a panel attached to an element hidden
// before the panel was ever laid out waits for it without asking for
// frames, and shows by it once it shows.
func TestAttachAnchorHiddenFirst(t *testing.T) {
	hidden := NewSignal(true)
	tt := NewTester(func() {
		b := ButtonBase().Label("anchor").Hidden(hidden.Get).Style(style.Position(style.Absolute), style.Left(20), style.Top(10), style.Width(40), style.Height(20))
		AttachTo(b, Placement{}, func(panel Element) {
			panel.Label("panel").Style(style.Width(100), style.Height(30))
		})
	}, 320, 300)
	tt.Frame()
	if tt.e.needsFrame() {
		t.Error("waiting for its anchor, the panel asks for frames")
	}
	hidden.Set(false)
	tt.Frame()
	if r := box(t, tt, "panel"); r.Y != 30 || r.W != 100 {
		t.Errorf("the anchor shown, the panel is at %v", r)
	}
	if tt.e.needsFrame() {
		t.Error("laid out, the panel asks for frames")
	}
}
