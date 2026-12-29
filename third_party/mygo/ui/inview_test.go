package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

func scrollTester(view *Element, in *[3]Reader[bool]) *Tester {
	return NewTester(func() {
		ScrollView().Ref(view).Style(style.Height(100)).Children(func() {
			for i := range 10 {
				el := Box().Label(fmt.Sprint("row", i)).Style(style.Height(50))
				switch i {
				case 0:
					in[0] = el.InView(InViewOptions{})
				case 4:
					in[1] = el.InView(InViewOptions{Margin: style.Pad(60)})
				case 3:
					in[2] = el.InView(InViewOptions{Amount: 0.5})
				}
			}
		})
	}, 200, 100)
}

func TestInViewFollowsScrolling(t *testing.T) {
	var view Element
	var in [3]Reader[bool]
	tt := scrollTester(&view, &in)
	tt.Frame()
	if !in[0].Peek() || in[1].Peek() || in[2].Peek() {
		t.Fatalf("at the top: %v %v %v", in[0].Peek(), in[1].Peek(), in[2].Peek())
	}
	view.ScrollTo(0, 120)
	tt.Frame()
	tt.Frame()
	// Row 3 (150 to 200) shows 70 of its 50: from 120 to 220, all of it
	// is in; row 4 (200 to 250) shows 20, but the margin reaches it.
	if in[0].Peek() || !in[1].Peek() || !in[2].Peek() {
		t.Fatalf("scrolled to 120: %v %v %v", in[0].Peek(), in[1].Peek(), in[2].Peek())
	}
	view.ScrollTo(0, 165)
	tt.Frame()
	tt.Frame()
	// Row 3 shows 35 of its 50, and row 4 all of it.
	if !in[2].Peek() {
		t.Fatal("row 3, 70% in, does not count half of it in view")
	}
	view.ScrollTo(0, 180)
	tt.Frame()
	tt.Frame()
	if in[2].Peek() {
		t.Fatal("row 3, 40% in, counts as half in view")
	}
	before := tt.Stats()
	tt.Frame()
	if d := tt.Stats(); d.Bindings != before.Bindings {
		t.Fatal("a frame that moved nothing told elements whether they show")
	}
}

func TestScrollToAnimates(t *testing.T) {
	var view Element
	var in [3]Reader[bool]
	tt := scrollTester(&view, &in)
	view.ScrollTo(0, 200, Animation{Duration: 160 * time.Millisecond, Ease: Linear})
	tt.Frame()
	tt.Advance(48 * time.Millisecond)
	y := tt.e.ext[view.node()].scroll.scrollY
	if y < 80 || y > 120 {
		t.Fatalf("halfway, scrolled to %v", y)
	}
	before := tt.Stats()
	tt.Frame()
	if d := tt.Stats(); d.Measured != before.Measured || d.Arranged != before.Arranged {
		t.Fatal("a frame of the scroll laid out")
	}
	for tt.Animating() {
		tt.Frame()
	}
	if y := tt.e.ext[view.node()].scroll.scrollY; y != 200 {
		t.Fatalf("at rest, scrolled to %v", y)
	}
	// The wheel takes over.
	view.ScrollTo(0, 0, Smooth)
	tt.Frame()
	tt.Scroll(Point{50, 50}, 0, 1)
	tt.Frame()
	if tt.Animating() {
		t.Fatal("the wheel did not take over the scroll")
	}
	tt.SetReduceMotion(true)
	view.ScrollTo(0, 50, Smooth)
	tt.Frame()
	if y := tt.e.ext[view.node()].scroll.scrollY; y != 50 || tt.Animating() {
		t.Fatalf("with less motion, it scrolls to %v, animating %v", y, tt.Animating())
	}
}

func TestScrollIntoViewAligns(t *testing.T) {
	var view, row Element
	tt := NewTester(func() {
		ScrollView().Ref(&view).Style(style.Height(100)).Children(func() {
			for i := range 10 {
				el := Box().Style(style.Height(50))
				if i == 6 {
					el.Ref(&row)
				}
			}
		})
	}, 200, 100)
	row.ScrollIntoView(ScrollIntoViewOptions{Align: style.Center})
	tt.Frame()
	if y := tt.e.ext[view.node()].scroll.scrollY; y != 275 {
		t.Fatalf("centered, row 6 scrolls to %v", y)
	}
	a := Smooth
	row.ScrollIntoView(ScrollIntoViewOptions{Align: style.Start, Animation: &a})
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("an animated scroll into view jumped")
	}
	for tt.Animating() {
		tt.Frame()
	}
	if y := tt.e.ext[view.node()].scroll.scrollY; y != 300 {
		t.Fatalf("at the start, row 6 scrolls to %v", y)
	}
}

func TestBoundsFollowPoses(t *testing.T) {
	var el Element
	open := NewSignal(false)
	tt := NewTester(func() {
		Box().Ref(&el).Label("anchor").Style(style.Width(40), style.Height(20), style.X(100))
		Popover(el, open, func(panel Element) { Text("tip") })
	}, 300, 200)
	if b := el.Bounds(); b.X != 100 {
		t.Fatalf("a posed element's Bounds are at %v", b.X)
	}
	if b := el.LayoutBounds(); b.X != 0 {
		t.Fatalf("its LayoutBounds are at %v", b.X)
	}
	open.Set(true)
	tt.Frame()
	tt.Frame()
	if r, ok := tt.Find("tip"); !ok || r.X < 80 {
		t.Fatalf("the popover is at %+v, not under the posed anchor", r)
	}
}
