package ui

import (
	"testing"
	"time"

	sty "github.com/egoist/mygo/style"
)

// A cell growing as the pointer is over it paints over the cell after it,
// and takes the pointer there.
func TestZIndexHoverGrows(t *testing.T) {
	var clicks [2]int
	tt := NewTester(func() {
		Row().Children(func() {
			for i, col := range []sty.Color{zRed, zBlue} {
				ButtonBase().Style(sty.Width(40), sty.Height(40), sty.NoShrink(true), sty.Background(col),
					sty.Hover(sty.Scale(1.5), sty.ZIndex(1))).OnClick(func() { clicks[i]++ })
			}
		})
	}, 100, 60)
	tt.MoveTo(Point{10, 20})
	tt.Frame()
	if c := tt.Image().RGBAAt(45, 20); !isColor(c, zRed) {
		t.Errorf("the hovered cell grown over its neighbour paints %v there", c)
	}
	tt.ClickAt(Point{45, 20})
	if clicks != [2]int{1, 0} {
		t.Errorf("clicks on the grown cell over its neighbour: %v", clicks)
	}
}

// Raising elements costs a frame no allocations.
func TestZIndexAllocs(t *testing.T) {
	if testing.Short() || raceEnabled {
		t.Skip("measures")
	}
	build := func(z bool) (*Tester, *Signal[sty.Color]) {
		color := NewSignal(zRed)
		return NewTester(func() {
			Row().Children(func() {
				for i := range 20 {
					var zi int
					if z {
						zi = int(20 - i)
					}
					Box().Style(sty.Dynamic(func() sty.Attr {
						return sty.Of(sty.Width(20), sty.Height(20), sty.NoShrink(true), sty.Margin(0, 0, 0, -5), sty.Background(color.Get()), sty.ZIndex(zi))
					}))
					Box().Style(sty.Width(5), sty.Height(5), sty.Position(sty.Absolute), sty.Top(0), sty.Left(float32(i)))
				}
			})
		}, 300, 40), color
	}
	plain, pc := build(false)
	raised, rc := build(true)
	frame := func(tt *Tester, c *Signal[sty.Color]) func() {
		return func() {
			if c.Peek() == zRed {
				c.Set(zBlue)
			} else {
				c.Set(zRed)
			}
			tt.Frame()
		}
	}
	for range 3 {
		frame(plain, pc)()
		frame(raised, rc)()
	}
	a, b := testing.AllocsPerRun(50, frame(plain, pc)), testing.AllocsPerRun(50, frame(raised, rc))
	if b > a {
		t.Errorf("a frame allocates %.0f times with z-indexes, %.0f without", b, a)
	}
}

// An element leaving paints in its z-order while it fades out.
func TestZIndexExit(t *testing.T) {
	cases := []struct {
		name     string
		z, blueZ int
		flow     bool // the element was in its parent's flow
		over     bool // it fades over blue, rather than under it
	}{
		{"raised over its sibling", 1, 0, false, true},
		{"raised over its sibling, from the flow", 1, 0, true, true},
		{"raised over a sibling lowered", 1, -1, false, true},
		{"at 0 over a sibling lowered", 0, -1, false, true},
		// Siblings of the same z-index paint in the tree's order, in
		// the flow or not (TestZIndexOrder): it stays over blue.
		{"over its sibling of the same z-index", 2, 2, false, true},
		{"under its sibling raised higher", 1, 2, false, false},
		{"lowered under its sibling", -1, 0, false, false},
		{"at 0 over its sibling, from the flow", 0, 0, true, true},
	}
	for _, tc := range cases {
		show := NewSignal(true)
		tt := NewTester(func() {
			Box().Style(sty.Width(100), sty.Height(100), sty.Background(sty.RGB(255, 255, 255))).Children(func() {
				Box().Style(sty.Position(sty.Absolute), sty.Left(0), sty.Top(0), sty.Width(50), sty.Height(100), sty.Background(zBlue), sty.ZIndex(tc.blueZ))
				Show(show, func() {
					st := sty.Of(sty.Width(100), sty.Height(100), sty.Background(zRed), sty.ZIndex(tc.z),
						sty.Exit(sty.Opacity(0)),
						Animate(&Transition{Opacity: true, Animation: Animation{Duration: time.Second, Ease: Linear}}))
					if !tc.flow {
						st = sty.Of(st, sty.Position(sty.Absolute), sty.Left(0), sty.Top(0))
					}
					Box().Style(st)
				})
			})
		}, 100, 100)
		show.Set(false)
		tt.Frame()
		tt.Advance(500 * time.Millisecond)
		img := tt.Image()
		if c := img.RGBAAt(75, 50); c.R != 255 || c.G < 100 || c.G > 155 {
			t.Errorf("%s: half faded over white, it paints %v", tc.name, c)
		}
		c := img.RGBAAt(25, 50)
		if over := c.R > 100 && c.R < 155 && c.B > 100 && c.B < 155; over != tc.over {
			t.Errorf("%s: over blue, half faded it paints %v, want it over blue: %v", tc.name, c, tc.over)
		}
		if !tc.over && !isColor(c, zBlue) {
			t.Errorf("%s: blue over it paints %v", tc.name, c)
		}
	}
}

// A z-index raises an element among its siblings, never over an overlay.
func TestZIndexUnderOverlays(t *testing.T) {
	var clicks [2]int
	tt := NewTester(func() {
		ButtonBase().Style(sty.Width(40), sty.Height(40), sty.Background(zRed), sty.ZIndex(100)).OnClick(func() { clicks[0]++ })
		Overlay(func() {
			ButtonBase().Style(sty.Width(40), sty.Height(40), sty.Background(zBlue)).OnClick(func() { clicks[1]++ })
		})
	}, 60, 60)
	img := tt.Image()
	// Both are at the window's top left, the root centering neither.
	var at Point
	for y := range 60 {
		for x := range 60 {
			if c := img.RGBAAt(x, y); isColor(c, zBlue) || isColor(c, zRed) {
				at = Point{float32(x) + 5, float32(y) + 5}
				goto found
			}
		}
	}
found:
	if c := img.RGBAAt(int(at.X), int(at.Y)); !isColor(c, zBlue) {
		t.Errorf("the content raised paints over the overlay: %v", c)
	}
	tt.ClickAt(at)
	if clicks != [2]int{0, 1} {
		t.Errorf("clicks: %v, want the overlay's", clicks)
	}
}

// What is raised over a web view takes the pointer from it there, and a
// web view raised over its siblings takes it everywhere it shows.
func TestZIndexWebView(t *testing.T) {
	page := newTestWebView()
	raiseView := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill), sty.Align(sty.Start)).Children(func() {
			Box().Style(sty.Width(100), sty.Height(100)).Children(func() {
				ButtonBase().Label("badge").Style(sty.Dynamic(func() sty.Attr {
					s := sty.Of(sty.Width(40), sty.Height(40), sty.Margin(0, 0, -40, 0))
					if !raiseView.Get() {
						s = sty.Of(s, sty.ZIndex(1))
					}
					return s
				}))
				WebView(page).Style(sty.Dynamic(func() sty.Attr {
					s := sty.Of(sty.Width(100), sty.Height(100))
					if raiseView.Get() {
						s = sty.Of(s, sty.ZIndex(1))
					}
					return s
				}))
				ButtonBase().Label("corner").Style(sty.Width(30), sty.Height(30), sty.Position(sty.Absolute), sty.Top(60), sty.Left(60))
			})
		})
	}, 100, 100)
	for _, c := range []struct {
		at   Point
		page bool
	}{{Point{20, 20}, false}, {Point{70, 70}, false}, {Point{50, 50}, true}} {
		if got := webViewAt(tt, c.at) != nil; got != c.page {
			t.Errorf("at %v the pointer goes to the web view: %v, want %v", c.at, got, c.page)
		}
	}
	raiseView.Set(true)
	tt.Frame()
	if webViewAt(tt, Point{20, 20}) != page.n || webViewAt(tt, Point{70, 70}) != page.n {
		t.Error("the pointer misses the web view raised over the badge and the corner")
	}
}
