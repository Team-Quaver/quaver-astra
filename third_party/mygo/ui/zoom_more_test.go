package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// Pre-1.0's tests of pinching and scrolling over elements that zoom
// (ui/zoom_test.go at 53e31139c), whose HandleInput's InputZoom and
// InputScroll are OnPinch and OnScroll.

// A chart in a scroll container zooms with a mouse wheel and pinches, and
// pans with a touchpad's scrolling, with where the pointer is over it:
// the container scrolls with neither.
func TestChartZoomsAndPans(t *testing.T) {
	page := NewScrollState()
	scale, panX := float32(1), float32(0)
	var at [2]float32
	tt := NewTester(func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).TrackScroll(page).Children(func() {
			Box().Style(style.Height(100), style.NoShrink(true))
			Box().Style(style.Width(200), style.Height(100), style.NoShrink(true)).OnScroll(func(ev ScrollEvent) bool {
				switch {
				case !ev.Precise && ev.DY < 0:
					scale *= 1.25
				case !ev.Precise && ev.DY > 0:
					scale *= 0.8
				case ev.Precise:
					panX += ev.DX
				}
				at = [2]float32{ev.X, ev.Y}
				return true
			}).OnPinch(func(p Pinch) {
				scale *= p.Scale
				at = [2]float32{p.X, p.Y}
			})
			Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 200, 200)

	tt.Wheel(Point{50, 130}, 0, -40, false, 0)
	tt.Advance(wheelDuration)
	if scale != 1.25 || page.Y() != 0 {
		t.Errorf("a notch up zoomed to %v and scrolled the page to %v, want 1.25 and 0", scale, page.Y())
	}
	if at != [2]float32{50, 30} {
		t.Errorf("the wheel was at %v of the chart, want [50 30]", at)
	}
	tt.Pinch(Point{150, 160}, 2)
	if scale != 2.5 || at != [2]float32{150, 60} {
		t.Errorf("a pinch zoomed to %v at %v, want 2.5 at [150 60]", scale, at)
	}
	tt.Scroll(Point{60, 150}, 30, 5)
	if panX != 30 || page.Y() != 0 {
		t.Errorf("the touchpad panned %v and scrolled the page to %v, want 30 and 0", panX, page.Y())
	}

	// Over the rest of the page, the touchpad scrolls the page, and a
	// pinch zooms nothing.
	tt.Scroll(Point{50, 50}, 0, 40)
	tt.Pinch(Point{50, 20}, 3)
	tt.Frame()
	if page.Y() != 40 || scale != 2.5 {
		t.Errorf("over the page: scrolled to %v, zoomed to %v; want 40 and 2.5", page.Y(), scale)
	}
}

// An element that leaves scrolling to the scroll container still hears
// the pinches, and a pinch that zooms and turns by nothing comes to no
// element.
func TestZoomLeftToContainer(t *testing.T) {
	page := NewScrollState()
	var zooms []float32
	tt := NewTester(func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).TrackScroll(page).Children(func() {
			Box().Style(style.Width(200), style.Height(100), style.NoShrink(true)).OnPinch(func(p Pinch) {
				zooms = append(zooms, p.Scale)
			})
			Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 200, 200)
	tt.Scroll(Point{50, 50}, 0, 30)
	tt.Pinch(Point{50, 20}, 0.5)
	tt.Pinch(Point{50, 20}, 1) // no zoom
	tt.Frame()
	if page.Y() != 30 || len(zooms) != 1 || zooms[0] != 0.5 {
		t.Errorf("page scrolled to %v, zooms %v; want 30 and [0.5]", page.Y(), zooms)
	}
}

// Scrolling over an element whose handler leaves it goes on to the
// handler around it, as it would without the inner one: an editor
// scrolls under the boxes it shows over its text, and a scroll container
// around both scrolls only when neither takes it.
func TestScrollPassesToOuterHandler(t *testing.T) {
	page := NewScrollState()
	var outer float32
	take := true
	tt := NewTester(func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).TrackScroll(page).Children(func() {
			Box().Style(style.Width(200), style.Height(150), style.NoShrink(true)).OnScroll(func(ev ScrollEvent) bool {
				if !take {
					return false
				}
				outer += ev.DY
				return true
			}).Children(func() {
				Box().Style(style.Width(100), style.Height(50)).OnScroll(func(ScrollEvent) bool { return false })
			})
			Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 200, 200)

	tt.Scroll(Point{20, 20}, 0, 30)
	tt.Frame()
	if outer != 30 || page.Y() != 0 {
		t.Fatalf("over the inner box: outer handler scrolled %v, page %v; want 30, 0", outer, page.Y())
	}
	take = false
	tt.Scroll(Point{20, 20}, 0, 30)
	tt.Frame()
	if outer != 30 || page.Y() != 30 {
		t.Fatalf("neither handler taking it: outer %v, page %v; want 30, 30", outer, page.Y())
	}
}

// A handler around a scroll container hears the wheel before the
// container scrolls, as a canvas that zooms with Ctrl and the wheel
// does, and the container scrolls when the handler leaves it.
func TestScrollHandlerAroundContainer(t *testing.T) {
	inner := NewScrollState()
	var zoomed float32
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).OnScroll(func(ev ScrollEvent) bool {
			if ev.Mods&Ctrl == 0 {
				return false
			}
			zoomed += ev.DY
			return true
		}).Children(func() {
			ScrollView().Style(style.Width(200), style.Height(200)).TrackScroll(inner).Children(func() {
				Box().Style(style.Height(1000), style.NoShrink(true))
			})
		})
	}, 200, 200)

	tt.send(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 20, Y: 20, DY: 30, Precise: true, Mods: platform.Modifiers(Ctrl)})
	tt.Frame()
	if zoomed != 30 || inner.Y() != 0 {
		t.Fatalf("Ctrl and the wheel: handler took %v, container scrolled %v; want 30, 0", zoomed, inner.Y())
	}
	tt.Scroll(Point{20, 20}, 0, 30)
	tt.Frame()
	if zoomed != 30 || inner.Y() != 30 {
		t.Fatalf("the wheel alone: handler took %v, container scrolled %v; want 30, 30", zoomed, inner.Y())
	}
}

// A pinch over a disabled subtree reaches no handler inside it, and
// goes to the one around it, as scrolls do (a map zooms under a
// disabled button over it).
func TestZoomDisabledAncestor(t *testing.T) {
	outer, inner := 0, 0
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(300)).OnPinch(func(Pinch) { outer++ }).Children(func() {
			Box().Style(style.Width(200), style.Height(200)).Disabled(true).Children(func() {
				Box().Style(style.Width(100), style.Height(100)).OnPinch(func(Pinch) { inner++ })
			})
		})
	}, 300, 300)
	tt.Pinch(Point{50, 50}, 1.5)
	tt.Frame()
	if outer != 1 || inner != 0 {
		t.Errorf("a pinch over a disabled subtree: outer heard %d, inner %d; want 1, 0", outer, inner)
	}
}

// Pinching over an element that hears no pinches goes on to the one
// around it, as scrolling does; one that hears them takes them. (Before
// 1.0 a handler could leave a pinch it heard; OnPinch takes them all.)
func TestZoomPassesToOuterHandler(t *testing.T) {
	var outer, inner float32 = 1, 1
	hears := NewSignal(false)
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(150)).OnPinch(func(p Pinch) { outer *= p.Scale }).Children(func() {
			Show(hears, func() {
				Box().Style(style.Width(100), style.Height(50)).OnPinch(func(p Pinch) { inner *= p.Scale })
			}, func() {
				Box().Style(style.Width(100), style.Height(50))
			})
		})
	}, 200, 200)

	tt.Pinch(Point{20, 20}, 2)
	tt.Frame()
	if outer != 2 || inner != 1 {
		t.Fatalf("over the inner box: outer %v, inner %v; want 2, 1", outer, inner)
	}
	hears.Set(true)
	tt.Frame()
	tt.Pinch(Point{20, 20}, 3)
	tt.Frame()
	if outer != 2 || inner != 3 {
		t.Fatalf("the inner box hearing it: outer %v, inner %v; want 2, 3", outer, inner)
	}
}
