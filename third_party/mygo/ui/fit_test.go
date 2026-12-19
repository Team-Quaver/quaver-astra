package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// fitTester tests view in a window that takes its content's size, between
// the widths lo and hi: told holds the sizes the content told, and the
// window takes each, as a flyout does (fitContent).
func fitTester(view func(), lo, hi float64) (*Tester, *[][2]float64) {
	told := &[][2]float64{}
	none := [2]float32{-1, -1}
	var f *fitter
	tt := NewTester(func() {
		// As the window's host sets it up, before the first frame.
		f = &fitter{e: cur().e, widths: func() (float64, float64) { return lo, hi }, tell: func(w, h float64) {
			*told = append(*told, [2]float64{w, h})
		}, told: none, before: none, moved: ^uint32(0)}
		cur().e.afterFrame(f.measure)
		view()
	}, 300, 200)
	tt.Frame()
	return tt, told
}

// take resizes the window to the size its content last told, and draws a
// frame at that size.
func take(tt *Tester, told [][2]float64) {
	s := told[len(told)-1]
	tt.Resize(float32(s[0]), float32(s[1]))
}

func TestFitContentMeasures(t *testing.T) {
	rows, wide := NewSignal(2), NewSignal(false)
	tt, told := fitTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10), style.Gap(5)).Children(func() {
			Dynamic(func() {
				for range rows.Get() {
					Box().Style(style.Dynamic(func() style.Attr {
						if wide.Get() {
							return style.Of(style.Width(150), style.Height(20))
						}
						return style.Of(style.Width(100), style.Height(20))
					}))
				}
			})
			// What is placed absolutely takes none of the size.
			Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(500), style.Height(500))
		})
	}, 0, 0)
	want := func(what string, w, h float64, n int) {
		t.Helper()
		if len(*told) != n || n > 0 && (*told)[n-1] != [2]float64{w, h} {
			t.Fatalf("%s: told %v, want %d sizes, the last %vx%v", what, *told, n, w, h)
		}
	}
	want("the first frame", 120, 65, 1)
	take(tt, *told)
	want("the frame at that size", 120, 65, 1)
	tt.Frame()
	want("the next", 120, 65, 1)
	rows.Set(4)
	tt.Frame()
	want("more rows", 120, 115, 2)
	take(tt, *told)
	wide.Set(true)
	tt.Frame()
	want("wider rows", 170, 115, 3)
	// The window took another size, as Resize gives: it holds while the
	// content measures the same.
	tt.Resize(250, 250)
	want("another size", 170, 115, 3)
	// Zoomed, the content tells the window's DIPs.
	tt.SetZoom(2)
	want("zoomed", 340, 230, 4)
}

// Text wraps at the most width, and its height is that of its lines at
// that width; below the least width, the content takes it.
func TestFitContentBounds(t *testing.T) {
	long := strings.Repeat("A line of text that wraps. ", 20)
	_, told := fitTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { Text(long) })
	}, 80, 200)
	if len(*told) != 1 {
		t.Fatalf("told %v", *told)
	}
	s := (*told)[0]
	if s[0] != 200 {
		t.Errorf("long text: width %v, want the most, 200", s[0])
	}
	oneLine := NewTester(func() { Column().Children(func() { Text("A").Label("A") }) }, 300, 200)
	line := float64(box(t, oneLine, "A").H)
	if s[1] < 3*line {
		t.Errorf("long text: height %v, a line %v: not wrapped at 200", s[1], line)
	}
	_, told = fitTester(func() { Box().Style(style.Width(10), style.Height(10)) }, 80, 200)
	if got := *told; len(got) != 1 || got[0] != [2]float64{80, 10} {
		t.Errorf("narrow content: told %v, want 80x10", got)
	}
}

// A view that makes its content after the window's size, which would
// have the window resize back and forth, holds once it measures again the
// size it told before.
func TestFitContentHoldsAViewFollowingItsSize(t *testing.T) {
	tt, told := fitTester(func() {
		size := Current().Size()
		Box().Style(style.Dynamic(func() style.Attr {
			if size.Get().Width > 200 {
				return style.Of(style.Width(150), style.Height(40))
			}
			return style.Of(style.Width(250), style.Height(40))
		}))
	}, 0, 0)
	take(tt, *told) // at 150, it measures 250
	take(tt, *told) // at 250, 150 again
	if got := *told; len(got) != 2 || got[0] != [2]float64{150, 40} || got[1] != [2]float64{250, 40} {
		t.Errorf("told %v, want 150x40 then 250x40", got)
	}
}

// A scroll container in content taller than the window may be scrolls,
// and what follows it shows: as a flyout's MaxHeight bounds it.
func TestFitContentScrollsBeyondTheMost(t *testing.T) {
	tt, told := fitTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12), style.Gap(8)).Children(func() {
			Text("Nodes")
			ScrollView().Style(style.Grow(1)).Children(func() {
				for range 40 {
					Box().Style(style.Width(100), style.Height(20))
				}
			})
			Text("an error")
		})
	}, 0, 0)
	if got := *told; len(got) != 1 || got[0][0] != 124 || got[0][1] < 40*20 {
		t.Fatalf("told %v, want 124 wide and the height of all the rows", got)
	}
	tt.Resize(124, 300)
	if r, ok := tt.Find("an error"); !ok || r.Y+r.H > 300-12 {
		t.Errorf("the error line at %+v, %v, in a window 300 high", r, ok)
	}
}
