package ui

import (
	"testing"

	sty "github.com/egoist/mygo/style"
)

// A percentage of a scroll view's child is of the scroll view's content
// box, as CSS's of the containing block (CSS 2 §10.2 and §10.5: a
// scroll container's content box is its children's containing block,
// whose height is definite where the scroll container's is). The child
// at least as large as the view, larger where its content is, is
// MinWidth and MinHeight of 100%. Its own Height along the direction the
// view scrolls is its content's, as before 1.0 (TestFillInAScrollView);
// its Width across it is of the view.
func TestPercentOfAScrollViewsChild(t *testing.T) {
	big := NewSignal[float32](0)
	tt := NewTester(func() {
		Column().Style(sty.Width(sty.Fill), sty.Height(400)).Children(func() {
			ScrollView().Label("both").Style(sty.Overflow(sty.ScrollBoth), sty.Grow(1), sty.Padding(10)).Children(func() {
				Box().Label("least").Style(sty.MinWidth(sty.Percent(100)), sty.MinHeight(sty.Percent(100))).Children(func() {
					Box().Style(sty.Width(func() float32 { return big.Get() }), sty.Height(func() float32 { return big.Get() / 2 }))
				})
			})
			ScrollView().Label("down").Style(sty.Height(100)).Children(func() {
				Box().Label("half").Style(sty.Height(sty.Percent(50)), sty.Width(sty.Percent(25)))
				Box().Label("most").Style(sty.MaxHeight(sty.Percent(30)), sty.MaxWidth(sty.Percent(50))).Children(func() {
					Box().Style(sty.Height(80), sty.Width(500))
				})
			})
		})
	}, 600, 400)
	// The view is 600×300, its content box 580×280.
	wantBox(t, tt, "both", 600, 300)
	wantBox(t, tt, "least", 580, 280)
	wantBox(t, tt, "half", 150, 0)
	wantBox(t, tt, "most", 300, 30)
	st := tt.Stats()

	// Content larger than the view makes the child larger, and the view
	// scrolls over it; smaller again, the child is the view's size.
	big.Set(1000)
	tt.Frame()
	wantBox(t, tt, "least", 1000, 500)
	big.Set(100)
	tt.Frame()
	wantBox(t, tt, "least", 580, 280)

	// The view's size changes the child's in the frame it changes.
	tt.Resize(800, 400)
	wantBox(t, tt, "least", 780, 280)
	wantBox(t, tt, "half", 200, 0)
	if n := tt.Stats().Frames - st.Frames; n != 3 {
		t.Errorf("three changes took %d frames", n)
	}
	if n := tt.Stats().Made - st.Made; n != 0 {
		t.Errorf("made %d nodes", n)
	}
}

// A child that grows in a scroll view is as large as its content still:
// the room down a view that scrolls down is unbounded.
func TestGrowInAScrollViewKeepsItsContentSize(t *testing.T) {
	tt := NewTester(func() {
		ScrollView().Style(sty.Width(300), sty.Height(200)).Children(func() {
			Box().Label("grown").Style(sty.Grow(1)).Children(func() {
				Box().Style(sty.Height(500))
			})
		})
	}, 300, 200)
	wantBox(t, tt, "grown", 300, 500)
}

// So in a stack that scrolls.
func TestPercentOfAScrollingStacksChild(t *testing.T) {
	tt := NewTester(func() {
		Box().Label("stack").Style(sty.Width(300), sty.Height(200), sty.Direction(sty.Stacked), sty.Overflow(sty.ScrollBoth)).Children(func() {
			Box().Label("half").Style(sty.Width(sty.Percent(50)), sty.Height(sty.Percent(50)))
			Box().Label("least").Style(sty.MinWidth(sty.Percent(100)), sty.MinHeight(sty.Percent(100)), sty.Width(10), sty.Height(10))
		})
	}, 300, 200)
	wantBox(t, tt, "half", 0, 0)
	wantBox(t, tt, "least", 300, 200)
}

// A child that fills a scroll view (Height(Fill), Width(Fill)) is as
// large as its content along the directions the view scrolls, as before
// 1.0, and the view scrolls over all of it: the view's range counts its
// children's boxes, not what overflows them, so a child the view's size
// with its content overflowing it would not scroll.
func TestFillInAScrollView(t *testing.T) {
	down, both := NewScrollState(), NewScrollState()
	tt := NewTester(func() {
		Column().Children(func() {
			ScrollView().Style(sty.Width(300), sty.Height(200)).TrackScroll(down).Children(func() {
				Column().Label("fill").Style(sty.Height(sty.Fill)).Children(func() {
					Box().Style(sty.Height(500), sty.NoShrink(true))
				})
			})
			Box().Style(sty.Width(300), sty.Height(200), sty.Overflow(sty.ScrollBoth)).TrackScroll(both).Children(func() {
				Box().Label("filled").Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
					Box().Style(sty.Width(700), sty.Height(400), sty.NoShrink(true))
				})
			})
		})
	}, 300, 400)
	wantBox(t, tt, "fill", 300, 500)
	if down.MaxY() != 300 {
		t.Errorf("the view scrolls down to %v, want 300", down.MaxY())
	}
	wantBox(t, tt, "filled", 700, 400)
	if both.MaxX() != 400 || both.MaxY() != 200 {
		t.Errorf("the view scrolls to %v, %v, want 400, 200", both.MaxX(), both.MaxY())
	}
}

// The picture of the scroll guide: centered in the view while smaller,
// scrolling over all of it once larger, in the frame its zoom changes.
func TestAZoomedPictureCentersThenScrolls(t *testing.T) {
	zoom := NewSignal[float32](1)
	st := NewScrollState()
	tt := NewTester(func() {
		Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
			ScrollView().Style(sty.Grow(1), sty.Overflow(sty.ScrollBoth)).TrackScroll(st).Children(func() {
				Box().Style(sty.MinWidth(sty.Percent(100)), sty.MinHeight(sty.Percent(100)),
					sty.Align(sty.Center), sty.Justify(sty.Center), sty.Padding(16)).Children(func() {
					Box().Label("pic").Style(sty.Width(func() float32 { return 200 * zoom.Get() }),
						sty.Height(func() float32 { return 100 * zoom.Get() }), sty.NoShrink(true))
				})
			})
		})
	}, 600, 400)
	want := func(when string, r Rect, mx, my float32) {
		t.Helper()
		if got := box(t, tt, "pic"); got != r {
			t.Errorf("%s: the picture is %v, want %v", when, got, r)
		}
		if st.MaxX() != mx || st.MaxY() != my {
			t.Errorf("%s: it scrolls to %v, %v, want %v, %v", when, st.MaxX(), st.MaxY(), mx, my)
		}
	}
	want("first frame", Rect{200, 150, 200, 100}, 0, 0)
	zoom.Set(4)
	tt.Frame()
	want("zoomed in", Rect{16, 16, 800, 400}, 232, 32)
	zoom.Set(1)
	tt.Frame()
	want("zoomed back", Rect{200, 150, 200, 100}, 0, 0)
}
