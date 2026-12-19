package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestPopoverLastPressDecides: of presses that come between two frames,
// as a page's presses reach the window, the last decides whether the
// popover is open: one elsewhere and then on its anchor leaves it open,
// one on the anchor and then elsewhere closes it.
func TestPopoverLastPressDecides(t *testing.T) {
	open, behind := NewSignal(false), 0
	tt := NewTester(func() {
		Row().Style(style.Padding(10), style.Gap(100), style.Align(style.Start)).Children(func() {
			more := ButtonBase().Label("more").Style(style.Width(60), style.Height(20)).OnClick(func() { open.Set(true) })
			ButtonBase().Label("behind").Style(style.Width(60), style.Height(20)).OnClick(func() { behind++ })
			PopoverBase(more, open, func(Element) {
				ButtonBase().Label("item").Style(style.Width(80), style.Height(20))
			})
		})
	}, 400, 300)
	press := func(r Rect) {
		x, y := float64(r.X+r.W/2), float64(r.Y+r.H/2)
		tt.send(platform.SurfaceEvent{Kind: platform.PointerMove, X: x, Y: y})
		tt.send(platform.SurfaceEvent{Kind: platform.PointerDown, X: x, Y: y, Clicks: 1})
		tt.send(platform.SurfaceEvent{Kind: platform.PointerUp, X: x, Y: y})
	}
	more, _ := tt.Find("more")
	elsewhere, _ := tt.Find("behind")
	press(elsewhere)
	press(more)
	tt.Frame()
	tt.Frame()
	if !open.Peek() || behind != 1 {
		t.Fatalf("a press elsewhere then on the anchor: open %v, behind clicked %d times", open.Peek(), behind)
	}
	// Then a press elsewhere closes it.
	press(more)
	press(elsewhere)
	tt.Frame()
	tt.Frame()
	if open.Peek() {
		t.Error("a press on the anchor then elsewhere left the popover open")
	}
}

// TestWebViewOpacity: a web view in an element at half opacity punches a
// hole of half the white under it, which blends the page with it, the page
// itself staying opaque, or it would fade twice; over nothing painted, the
// page itself fades.
func TestWebViewOpacity(t *testing.T) {
	page := newTestWebView()
	opacity := func(tt *Tester) (float64, int) {
		p, ok := webPlaced(tt, page)
		if !ok {
			return -1, len(tt.h.plat.placed)
		}
		return p.Opacity, len(tt.h.plat.placed)
	}
	opaque := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Children(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Opacity(0.5)).Children(func() {
				WebView(page).Style(style.Grow(1))
			})
		})
	}, 200, 140)
	img := opaque.Image()
	o := img.PixOffset(100, 70)
	if c := img.Pix[o : o+4]; c[3] < 126 || c[3] > 129 {
		t.Errorf("the hole of a web view at half opacity is %v: want half the white under it", c)
	}
	if op, n := opacity(opaque); n != 1 || op != 1 {
		t.Errorf("placed %d web views at %v over an opaque background: want one at 1, the hole fading for it", n, op)
	}
	clear := NewTester(func() {
		cur().Root().Style(style.Background(style.Transparent))
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Opacity(0.5)).Children(func() {
			WebView(page).Style(style.Grow(1))
		})
	}, 200, 140)
	if op, n := opacity(clear); n != 1 || op != 0.5 {
		t.Errorf("placed %d web views at %v: want one at 0.5 over nothing painted", n, op)
	}
	// Over a panel painted through, as a flyout's fading over a live
	// parent window, the hole blends the page with the panel as it does
	// with an opaque one: fading the page too would fade it twice, and
	// leave the white of the panel hazing through.
	through := NewTester(func() {
		cur().Root().Style(style.Background(style.Transparent))
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGBA(255, 255, 255, 128)), style.Padding(20), style.Opacity(0.5)).Children(func() {
			WebView(page).Style(style.Grow(1))
		})
	}, 200, 140)
	if op, n := opacity(through); n != 1 || op != 1 {
		t.Errorf("placed %d web views at %v: want one at 1 over the panel painted under it", n, op)
	}
	// One the content faded out nothing of shows: its place carries an
	// opacity of none, for the host to fade the page away by.
	none := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Children(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Opacity(0)).Children(func() {
				WebView(page).Style(style.Grow(1))
			})
		})
	}, 200, 140)
	if op, n := opacity(none); n != 1 || op != 0 {
		t.Errorf("placed %d web views at %v: want one faded out", n, op)
	}
	// Faded out after it showed, and back.
	fade := NewSignal(float32(1))
	fading := NewTester(func() {
		cur().Root().Style(style.Background(style.Transparent))
		Box().Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Opacity(fade.Get()))
		})).Children(func() {
			WebView(page).Style(style.Grow(1))
		})
	}, 200, 140)
	for _, f := range []float32{1, 0.5, 0, 1} {
		fade.Set(f)
		fading.Frame()
		if op, n := opacity(fading); n != 1 || op != float64(f) {
			t.Errorf("faded to %v: placed %d web views at %v", f, n, op)
		}
	}
}

// TestWebViewScaledRounded: a rounded web view in a panel scaling to half
// its size about its center lays its page out at its own size, with the
// hole's corners, shows it where the pose puts it at each frame of the
// animation, and takes the pointer only inside its rounded corners and
// where the button over it does not cover it.
func TestWebViewScaledRounded(t *testing.T) {
	page := newTestWebView()
	scale := NewSignal(float32(1))
	tt := NewTester(func() {
		Box().Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Position(style.Absolute), style.Left(40), style.Top(40), style.Width(320), style.Height(200),
				style.Scale(scale.Get()), Animate(&Transition{Pose: true, Animation: Animation{Duration: 400 * time.Millisecond, Ease: Linear}}))
		})).Children(func() {
			WebView(page).Style(style.Grow(1), style.Radius(24)).Children(func() {
				ButtonBase().Label("button").Style(style.Position(style.Absolute), style.Top(10), style.Right(10), style.Width(20), style.Height(20))
			})
		})
	}, 400, 280)
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-3 }
	check := func(s float64) platform.WebViewPlacement {
		t.Helper()
		p, ok := webPlaced(tt, page)
		if !ok {
			t.Fatalf("scaled %v: the web view does not show", s)
		}
		if p.Width != 320 || p.Height != 200 {
			t.Errorf("scaled %v: the page lays out at %v by %v: want 320 by 200, as unscaled", s, p.Width, p.Height)
		}
		if p.Radii != [4]float64{24, 24, 24, 24} {
			t.Errorf("scaled %v: the page's corners %v: want the hole's, 24", s, p.Radii)
		}
		// On whole pixels, as the hole is.
		want := platform.RectF{X: 200 - 160*s, Y: 140 - 100*s, W: 320 * s, H: 200 * s}
		if f := p.Frame; math.Abs(f.X-want.X) > 1 || math.Abs(f.Y-want.Y) > 1 || math.Abs(f.W-want.W) > 1 || math.Abs(f.H-want.H) > 1 {
			t.Errorf("scaled %v: the page shows at %+v: want %+v", s, f, want)
		}
		if sx, sy := p.Scale(); !near(sx, p.Frame.W/320) || !near(sy, p.Frame.H/200) {
			t.Errorf("scaled %v: the placement scales the page by %v, %v", s, sx, sy)
		}
		return p
	}
	at := func(x, y float64) bool { return webViewAt(tt, Point{float32(x), float32(y)}) == page.n }

	p := check(1)
	if !at(200, 140) || at(p.Frame.X+3, p.Frame.Y+3) || at(p.Frame.X+p.Frame.W-3, p.Frame.Y+p.Frame.H-3) || !at(p.Frame.X+3, 140) {
		t.Error("unscaled, the page takes the pointer outside its rounded corners, or not inside them")
	}

	scale.Set(0.5)
	tt.Frame()
	// The page follows the panel at each frame as it scales.
	last := 320.0
	for range 3 {
		tt.Advance(100 * time.Millisecond)
		p, _ := webPlaced(tt, page)
		if p.Frame.W >= last-1 {
			t.Fatalf("scaling: the page shows %v wide, as a frame before", p.Frame.W)
		}
		last = p.Frame.W
		check(p.Frame.W / 320)
	}
	for tt.Animating() {
		tt.Frame()
	}
	p = check(0.5)
	if !at(200, 140) || at(p.Frame.X+2, p.Frame.Y+2) || at(p.Frame.X+p.Frame.W-2, p.Frame.Y+2) || !at(p.Frame.X+2, 140) {
		t.Error("scaled, the page takes the pointer outside its rounded corners, or not inside them")
	}
	// The button: 20 by 20, 10 from the top-right corner, scaled by half
	// around the panel's center.
	if at(270, 100) || !at(250, 100) {
		t.Error("the button over the scaled page does not cover it where it shows")
	}
	if tt.WebViewAt(Point{float32(p.Frame.X + 1), float32(p.Frame.Y + 1)}) != nil {
		t.Error("a corner cut off takes the pointer to the page")
	}
}
