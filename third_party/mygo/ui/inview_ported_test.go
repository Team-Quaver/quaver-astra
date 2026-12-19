package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// Tests of InView ported from before 1.0 (docs/rfc/pre-1.0-tests/motion.md).

func TestInView(t *testing.T) {
	var top, bottom Reader[bool]
	tt := NewTester(func() {
		ScrollView().Style(style.Width(100), style.Height(100)).Children(func() {
			top = Box().Style(style.Width(100), style.Height(60)).InView(InViewOptions{})
			Box().Style(style.Width(100), style.Height(200))
			bottom = Box().Style(style.Width(100), style.Height(60)).InView(InViewOptions{})
		})
	}, 200, 200)
	tt.Frame()
	if !top.Peek() || bottom.Peek() {
		t.Fatalf("at the top, the top is in view %v, the bottom %v", top.Peek(), bottom.Peek())
	}
	tt.Scroll(Point{50, 50}, 0, 1000)
	tt.Frame()
	if top.Peek() || !bottom.Peek() {
		t.Fatalf("at the bottom, the top is in view %v, the bottom %v", top.Peek(), bottom.Peek())
	}
}

// A scroll brings an element in view as the frame that scrolled ends: what
// reads it follows in the frame the window asks for next, without another
// input, and once nothing moves the window asks for none.
func TestInViewBuildsAgainAfterScroll(t *testing.T) {
	var bottom, near, half Reader[bool]
	tt := NewTester(func() {
		ScrollView().Style(style.Width(100), style.Height(100)).Children(func() {
			Box().Style(style.Width(100), style.Height(60))
			Box().Style(style.Width(100), style.Height(200))
			bottom = Box().Style(style.Width(100), style.Height(60)).InView(InViewOptions{})
			Box().Style(style.Width(100), style.Height(150))
			near = Box().Style(style.Width(100), style.Height(60)).InView(InViewOptions{Margin: style.Pad(200)})
			half = Box().Style(style.Width(100), style.Height(60)).InView(InViewOptions{Amount: 0.5})
		})
		Text(func() string {
			if bottom.Get() {
				return "bottom in"
			}
			return "bottom out"
		}).Style(style.Position(style.Absolute), style.Left(s(150)))
	}, 200, 200)
	tt.Frame()
	if bottom.Peek() || near.Peek() || half.Peek() {
		t.Fatalf("at the top, in view: bottom %v, near %v, half %v", bottom.Peek(), near.Peek(), half.Peek())
	}
	tt.Scroll(Point{50, 50}, 0, 200)
	if !bottom.Peek() || !near.Peek() || half.Peek() {
		t.Fatalf("after one scroll, in view: bottom %v, near %v, half %v", bottom.Peek(), near.Peek(), half.Peek())
	}
	if !tt.FrameRequested() {
		t.Fatal("what reads InView changed, and the window asks for no frame to show it")
	}
	tt.Frame()
	if !tt.HasText("bottom in") {
		t.Fatalf("the frame after the scroll shows %v", tt.Texts())
	}
	if tt.FrameRequested() {
		t.Error("a frame is still asked for once nothing moves")
	}
	before := tt.Stats()
	tt.Frame()
	tt.Frame()
	if d := diff(tt.Stats(), before); d.Bindings != 0 || tt.FrameRequested() {
		t.Errorf("steady frames ran %d bindings, asked for more %v", d.Bindings, tt.FrameRequested())
	}
	tt.Scroll(Point{50, 50}, 0, 1000)
	if !half.Peek() {
		t.Error("at the end, the last card is not half in view")
	}
}

// A window none of whose elements asks whether it is in view tells none
// as it scrolls: one frame, no bindings, none asked for after.
func TestInViewUnusedBuildsOnce(t *testing.T) {
	tt := NewTester(func() {
		ScrollView().Style(style.Width(100), style.Height(100)).Children(func() {
			Box().Style(style.Width(100), style.Height(60))
			Box().Style(style.Width(100), style.Height(200))
			Box().Style(style.Width(100), style.Height(60))
		})
	}, 200, 200)
	tt.Frame()
	before := tt.Stats()
	tt.Scroll(Point{50, 50}, 0, 1000)
	if d := diff(tt.Stats(), before); d.Bindings != 0 || d.Frames != 1 || tt.FrameRequested() {
		t.Errorf("one scroll ran %d bindings in %d frames, asked for more %v", d.Bindings, d.Frames, tt.FrameRequested())
	}
	if tt.e.inViews != nil {
		t.Error("a window without InView keeps the elements telling it")
	}
}

// A margin grows the window and the scroll containers, or with a negative
// one shrinks them, on the sides it names.
func TestInViewMargin(t *testing.T) {
	// A card 60 DIPs below a scroll container's edge.
	var in, near, notNear, below, above, inside, deep, sides, unused Reader[bool]
	tt := NewTester(func() {
		ScrollView().Style(style.Height(200)).Children(func() {
			Box().Style(style.Height(260))
			card := Box().Style(style.Height(100))
			Box().Style(style.Height(400))
			in = card.InView(InViewOptions{})
			near = card.InView(InViewOptions{Margin: style.Pad(80)})
			notNear = card.InView(InViewOptions{Margin: style.Pad(50)})
			below = card.InView(InViewOptions{Margin: style.Pad(0, 0, 80, 0)})
			above = card.InView(InViewOptions{Margin: style.Pad(80, 0, 0, 0)})
			inside = card.InView(InViewOptions{Margin: style.Pad(-50)})
			deep = card.InView(InViewOptions{Margin: style.Pad(-90)})
			sides = card.InView(InViewOptions{Margin: style.Pad(80, 0)})
			unused = card.InView(InViewOptions{Margin: style.Pad()})
		})
	}, 200, 400)
	tt.Frame()
	if in.Peek() || !near.Peek() || notNear.Peek() || !below.Peek() || above.Peek() || !sides.Peek() || unused.Peek() {
		t.Fatalf("60 DIPs below: in view %v, within 80 %v, within 50 %v, within 80 below %v, above %v, vertically %v, without a margin %v",
			in.Peek(), near.Peek(), notNear.Peek(), below.Peek(), above.Peek(), sides.Peek(), unused.Peek())
	}
	// Scrolled by 100, 40 DIPs of the card show, inside a margin of -50
	// no more.
	tt.Scroll(Point{50, 50}, 0, 100)
	tt.Frame()
	if !in.Peek() || !near.Peek() || inside.Peek() || deep.Peek() {
		t.Fatalf("40 DIPs in: in view %v, within 80 %v, within -50 %v, within -90 %v", in.Peek(), near.Peek(), inside.Peek(), deep.Peek())
	}
	// Scrolled by 200, the card shows from 60 to 160: within -50 (from 50
	// to 150) and -90 (from 90 to 110) too.
	tt.Scroll(Point{50, 50}, 0, 100)
	tt.Frame()
	if !in.Peek() || !inside.Peek() || !deep.Peek() {
		t.Fatalf("all in: in view %v, within -50 %v, within -90 %v", in.Peek(), inside.Peek(), deep.Peek())
	}
}

// The window is grown as the scroll containers are; other clips, the
// element's own and those that do not scroll, are not, and what is
// invisible or hidden shows nowhere.
func TestInViewMarginRoots(t *testing.T) {
	m := InViewOptions{Margin: style.Pad(40)}
	var window, clipped, invisible, hidden, shrunk Reader[bool]
	tt := NewTester(func() {
		window = Box().Style(style.Position(style.Absolute), style.Left(s(0)), style.Top(s(230)), style.Width(100), style.Height(50)).InView(m)
		Box().Style(style.Position(style.Absolute), style.Left(s(0)), style.Top(s(0)), style.Width(100), style.Height(100), style.Overflow(style.Clip)).Children(func() {
			clipped = Box().Style(style.Position(style.Absolute), style.Left(s(0)), style.Top(s(120)), style.Width(100), style.Height(50)).InView(m)
		})
		Box().Style(style.Position(style.Absolute), style.Left(s(100)), style.Top(s(0)), style.Width(100), style.Height(100)).Children(func() {
			invisible = Box().Style(style.Width(50), style.Height(50), style.Invisible(true)).InView(m)
			hidden = Box().Style(style.Width(50), style.Height(50)).Hidden(true).InView(m)
		})
		// At the window's left edge, a box is out of the window shrunk by
		// 30 at its sides.
		shrunk = Box().Style(style.Position(style.Absolute), style.Left(s(0)), style.Top(s(150)), style.Width(20), style.Height(20)).
			InView(InViewOptions{Margin: style.Pad(0, -30)})
	}, 200, 200)
	tt.Frame()
	if !window.Peek() || clipped.Peek() || invisible.Peek() || hidden.Peek() || shrunk.Peek() {
		t.Fatalf("within 40 of the window %v, of a clip %v, invisible %v, hidden %v; at the edge of a window shrunk by 30 %v",
			window.Peek(), clipped.Peek(), invisible.Peek(), hidden.Peek(), shrunk.Peek())
	}
}
