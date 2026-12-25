package glass

import (
	"image"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// pixelAt returns the color of img at (x, y).
func pixelAt(img *image.RGBA, x, y int) [3]int {
	p := img.RGBAAt(x, y)
	return [3]int{int(p.R), int(p.G), int(p.B)}
}

func TestGlassPaintsOverWhatIsBehind(t *testing.T) {
	g := ui.NewSignal(Glass{})
	view := func() {
		ui.Box().Style(filled(style.RGB(20, 120, 220))).Children(func() {
			ui.Row().Style(style.Width(200), style.Height(44), style.Radius(22)).
				MaterialFunc(func() ui.Material { return g.Get() }).Children(func() {
				ui.Text("On glass")
			})
		})
	}
	tt := ui.NewTester(view, 300, 100)
	tt.SetScale(2)
	if !tt.HasText("On glass") {
		t.Error("the glass's children did not paint")
	}
	// The glass lightens the blue behind it, which shows through.
	light := pixelAt(tt.Image(), 300, 70)
	if light[0] < 100 || light[2] < light[0] {
		t.Errorf("light glass over blue is %v", light)
	}
	tt.SetDark(true)
	if dark := pixelAt(tt.Image(), 300, 70); dark[2] >= light[2] || dark[0] >= light[0] {
		t.Errorf("dark glass over blue is %v, not darker than light glass's %v", dark, light)
	}
	tt.SetDark(false)
	g.Set(Glass{Style: Clear})
	tt.Frame()
	if clear := pixelAt(tt.Image(), 300, 70); clear[0] >= light[0] {
		t.Errorf("clear glass over blue is %v, not clearer than regular glass's %v", clear, light)
	}
}

func TestInteractiveGlassGrowsWhilePressed(t *testing.T) {
	view := func() {
		ui.Box().Style(filled(style.RGB(0, 0, 0))).Children(func() {
			ui.Box().Style(at(50, 50, 200, 100, 20)).Material(Glass{Interactive: true}).OnClick(func() {})
		})
	}
	tt := ui.NewTester(view, 300, 200)
	tt.SetScale(2)
	// It grows at once.
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	// The pixel left of the glass's left edge, in the middle.
	outside := func() int { return pixelAt(tt.Image(), 99, 200)[0] }
	before := outside()
	tt.Press(ui.Point{X: 150, Y: 100}, 0)
	tt.Frame()
	if grown := outside(); grown <= before+50 {
		t.Errorf("pressed, the pixel left of the glass is %d, as before (%d)", grown, before)
	}
	tt.Release(ui.Point{X: 150, Y: 100})
	tt.Frame()
	if after := outside(); after != before {
		t.Errorf("after the release, the pixel left of the glass is %d, not %d", after, before)
	}
}

func TestInteractiveGlassLightsOnHover(t *testing.T) {
	view := func() {
		ui.Box().Style(filled(style.RGB(0, 0, 0))).Children(func() {
			ui.Box().Style(at(40, 30, 240, 100, 20)).Material(Glass{Interactive: true})
		})
	}
	tt := ui.NewTester(view, 320, 160)
	tt.SetScale(2)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	rim := func() int { return pixelAt(tt.Image(), 320, 62)[0] }
	before := rim()
	// The pointer enters the glass: its top rim lights.
	tt.MoveTo(ui.Point{X: 160, Y: 80})
	tt.Frame()
	if hovered := rim(); hovered <= before {
		t.Errorf("the rim is %v while hovered, not lighter than %v", hovered, before)
	}
	// Leaving it restores the rim.
	tt.MoveTo(ui.Point{X: 10, Y: 10})
	tt.Frame()
	if after := rim(); after != before {
		t.Errorf("the rim is %v after the pointer left, not %v", after, before)
	}
}

func TestPaintInDrawing(t *testing.T) {
	view := func() {
		ui.Box().Style(filled(style.RGB(0, 0, 0))).Draw(func(p *ui.Painter, r ui.Rect) {
			Paint(p, ui.Rect{X: 20, Y: 20, W: 100, H: 60}, 20, Glass{})
		})
	}
	tt := ui.NewTester(view, 200, 120)
	// Light glass over black is mid gray.
	if g := pixelAt(tt.Image(), 70, 50); g[0] < 100 || g[0] > 180 {
		t.Errorf("light glass over black is %v", g)
	}
}

func TestString(t *testing.T) {
	if s := (Glass{Style: Clear, Tint: style.RGB(1, 2, 3), Interactive: true}).String(); s != "glass clear tint(#010203ff) interactive" {
		t.Errorf("String: %q", s)
	}
}

// With Reduce Transparency, a glass pane, a blur and a scroll edge are
// opaque: the theme's surfaces, not what is behind them.
func TestReduceTransparency(t *testing.T) {
	view := func() {
		ui.Box().Style(filled(style.RGB(20, 120, 220))).Children(func() {
			ui.Box().Style(at(50, 20, 200, 60, 12)).Material(Glass{})
			ui.Box().Style(at(50, 100, 200, 40, 8)).Material(ScrollEdge{Hard: true})
			ui.Box().Style(at(50, 160, 200, 40, 8)).Material(Blur{Radius: 8})
		})
	}
	tt := ui.NewTester(view, 320, 220)
	tt.SetScale(2)
	glassAt := func() [3]int { return pixelAt(tt.Image(), 300, 100) }
	before := glassAt()
	if before[0] > 200 && before[1] > 200 {
		t.Fatalf("glass before Reduce Transparency is already the surface: %v", before)
	}
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	tt.Frame()
	theme := ui.LightTheme()
	surface := [3]int{int(theme.Surface.R), int(theme.Surface.G), int(theme.Surface.B)}
	background := [3]int{int(theme.Background.R), int(theme.Background.G), int(theme.Background.B)}
	near := func(got, want [3]int) bool {
		for i := range got {
			if got[i] < want[i]-2 || got[i] > want[i]+2 {
				return false
			}
		}
		return true
	}
	if got := glassAt(); !near(got, surface) {
		t.Errorf("glass is %v, not the opaque surface %v", got, surface)
	}
	if got := pixelAt(tt.Image(), 300, 240); !near(got, background) {
		t.Errorf("scroll edge is %v, not the background %v", got, background)
	}
	if got := pixelAt(tt.Image(), 300, 360); !near(got, background) {
		t.Errorf("blur is %v, not the background %v", got, background)
	}
	// The desktop's setting back off restores the backdrop.
	tt.SetPreferences(ui.Preferences{})
	tt.Frame()
	if after := glassAt(); near(after, surface) {
		t.Errorf("glass stayed opaque after Reduce Transparency: %v", after)
	}
}

// High Contrast lights the glass's rim more.
func TestHighContrastGlass(t *testing.T) {
	view := func() {
		ui.Box().Style(filled(style.RGB(0, 0, 0))).Children(func() {
			ui.Box().Style(at(40, 30, 240, 100, 20)).Material(Glass{})
		})
	}
	tt := ui.NewTester(view, 320, 160)
	tt.SetScale(2)
	tt.Frame()
	normal := pixelAt(tt.Image(), 320, 62)
	tt.SetPreferences(ui.Preferences{HighContrast: true})
	tt.Frame()
	contrast := pixelAt(tt.Image(), 320, 62)
	if contrast[0] <= normal[0] {
		t.Errorf("the rim is %v with high contrast, not lighter than %v", contrast, normal)
	}
}

// Panes up to 100 DIPs, as controls, keep the measured material,
// whatever the clarity; from 200, as sidebars, theirs is the clarity's;
// between, it eases from one to the other.
func TestPaneMaterial(t *testing.T) {
	near := func(a, b float32) bool { return a-b < 1e-5 && b-a < 1e-5 }
	for _, k := range []float32{0, 0.25, 0.5, 1} {
		for _, m := range []float32{20, 44, 72, 100} {
			for _, s := range []float32{1, 2} {
				bezel := min(36, m/2)
				blur := min(max(m*0.035, 1), 10) * s
				light := paneMaterial(m, s, k, false, false)
				if light.blur != blur || light.bezel != bezel*s || light.refraction != 1.6*bezel*s || light.rim != 0.35 ||
					light.low != 0.541 || light.high != 1 {
					t.Errorf("light %v DIPs at %vx, clarity %v: %+v", m, s, k, light)
				}
				dark := paneMaterial(m, s, k, false, true)
				if dark.blur != blur || dark.rim != 0.35 || dark.low != 0.15 || dark.high != 0.51 {
					t.Errorf("dark %v DIPs at %vx, clarity %v: %+v", m, s, k, dark)
				}
			}
		}
	}
	for _, m := range []float32{200, 300, 900} {
		light, dark := paneMaterial(m, 2, 0.5, false, false), paneMaterial(m, 2, 0.5, false, true)
		if !near(light.blur, 10) || !near(light.bezel, 96) || !near(light.rim, 0.5) || !near(light.low, 0.35) || light.high != 1 {
			t.Errorf("light %v DIPs: %+v", m, light)
		}
		if !near(dark.blur, 10) || !near(dark.high, 0.6) || dark.low != 0.15 || !near(dark.rim, 0.5) {
			t.Errorf("dark %v DIPs: %+v", m, dark)
		}
	}
	// Between, every parameter lies between the two and moves one way.
	prev := paneMaterial(100, 1, 0.5, false, false)
	for m := float32(110); m <= 200; m += 10 {
		mat := paneMaterial(m, 1, 0.5, false, false)
		if mat.low > prev.low || mat.rim < prev.rim || mat.bezel < prev.bezel || mat.low < 0.35 || mat.rim > 0.5 {
			t.Errorf("%v DIPs: %+v after %+v", m, mat, prev)
		}
		prev = mat
	}
	if mid := paneMaterial(150, 1, 0.5, false, false); !near(mid.low, (0.541+0.35)/2) || !near(mid.rim, 0.425) {
		t.Errorf("150 DIPs, half way: %+v", mid)
	}
	// Clear glass's tone is the same at any size.
	if small, large := paneMaterial(60, 1, 0.5, true, false), paneMaterial(400, 1, 0.5, true, false); small.low != large.low || small.high != large.high || small.blur != large.blur {
		t.Errorf("clear: %+v and %+v", small, large)
	}
}

// A large pane's clarity runs from the measured material, at 0, through
// a clearer one at 0.5, to one nearly clear at 1, every parameter moving
// one way; out of range it is the nearest end.
func TestPaneClarity(t *testing.T) {
	near := func(a, b float32) bool { return a-b < 1e-5 && b-a < 1e-5 }
	type tone struct{ blur, light, darkLow, darkHigh, rim, bezel float32 }
	at := func(k float32) tone {
		l, d := paneMaterial(400, 1, k, false, false), paneMaterial(400, 1, k, false, true)
		if l.blur != d.blur || l.rim != d.rim || l.bezel != d.bezel {
			t.Errorf("clarity %v: light %+v and dark %+v differ", k, l, d)
		}
		return tone{l.blur, l.low, d.low, d.high, l.rim, l.bezel}
	}
	same := func(a, b tone) bool {
		return near(a.blur, b.blur) && near(a.light, b.light) && near(a.darkLow, b.darkLow) &&
			near(a.darkHigh, b.darkHigh) && near(a.rim, b.rim) && near(a.bezel, b.bezel)
	}
	for _, c := range []struct {
		k    float32
		want tone
	}{
		{0, tone{10, 0.541, 0.15, 0.51, 0.35, 36}},
		{0.25, tone{7.5, 0.4455, 0.15, 0.555, 0.425, 42}},
		{0.5, tone{5, 0.35, 0.15, 0.6, 0.5, 48}},
		{0.75, tone{3.5, 0.275, 0.125, 0.725, 0.5, 48}},
		{1, tone{2, 0.2, 0.1, 0.85, 0.5, 48}},
		{-1, tone{10, 0.541, 0.15, 0.51, 0.35, 36}},
		{2, tone{2, 0.2, 0.1, 0.85, 0.5, 48}},
	} {
		if got := at(c.k); !same(got, c.want) {
			t.Errorf("clarity %v: %+v, want %+v", c.k, got, c.want)
		}
	}
	// Clearer, it blurs less, lightens and darkens less, its rim brighter
	// and its bezel wider, or as before.
	prev := at(0)
	for k := float32(0.05); k <= 1.001; k += 0.05 {
		cur := at(k)
		if cur.blur > prev.blur || cur.light > prev.light || cur.darkLow > prev.darkLow || cur.darkHigh < prev.darkHigh ||
			cur.rim < prev.rim || cur.bezel < prev.bezel {
			t.Errorf("clarity %v: %+v after %+v", k, cur, prev)
		}
		prev = cur
	}
	// A pane between a control's size and a sidebar's eases toward it.
	for _, k := range []float32{0, 0.5, 1} {
		small, mid, large := paneMaterial(100, 1, k, false, false), paneMaterial(150, 1, k, false, false), paneMaterial(200, 1, k, false, false)
		if !near(mid.low, (small.low+large.low)/2) || !near(mid.rim, (small.rim+large.rim)/2) {
			t.Errorf("clarity %v, 150 DIPs: %+v, not half way between %+v and %+v", k, mid, small, large)
		}
	}
}

// Glass of a clarity paints a large pane clearer: black under it
// lighter in light mode the less clear, the same for small panes.
func TestClarityPaints(t *testing.T) {
	gray := func(k float32, w, h float32) int {
		view := func() {
			ui.Box().Style(filled(style.RGB(0, 0, 0))).Draw(func(p *ui.Painter, r ui.Rect) {
				Paint(p, ui.Rect{X: 10, Y: 10, W: w, H: h}, 20, Glass{Clarity: k})
			})
		}
		tt := ui.NewTester(view, 420, 320)
		return pixelAt(tt.Image(), int(10+w/2), int(10+h/2))[0]
	}
	frost, mid, clear := gray(0, 400, 300), gray(0.5, 400, 300), gray(1, 400, 300)
	if !(frost > mid && mid > clear) {
		t.Errorf("black under a large pane at clarity 0, 0.5, 1: %d, %d, %d", frost, mid, clear)
	}
	if a, b := gray(0, 100, 60), gray(1, 100, 60); a != b {
		t.Errorf("black under a small pane at clarity 0 and 1: %d and %d", a, b)
	}
}

func TestStringClarity(t *testing.T) {
	if s := (Glass{Clarity: 0.5}).String(); s != "glass clarity(0.5)" {
		t.Errorf("String: %q", s)
	}
}

// At clarity 0 every pane, of any size and style, is exactly the
// material it was before clarity: the measured one.
func TestClarityZero(t *testing.T) {
	for _, m := range []float32{1, 20, 72, 100, 150, 199, 200, 260, 900, 4000} {
		for _, s := range []float32{1, 1.5, 2} {
			bezel := min(36, m/2)
			want := material{bezel: bezel * s, refraction: 1.6 * bezel * s, rim: 0.35, rimWidth: 1, light: math.Pi / 2}
			for _, c := range []struct {
				clear, dark                        bool
				blur, low, high, curve, saturation float32
			}{
				{true, false, s, 0.125, 1.082, 1, 1},
				{true, true, s, 0.125, 1.082, 1, 1},
				{false, true, min(max(m*0.035, 1), 10) * s, 0.15, 0.51, 2, 2.2},
				{false, false, min(max(m*0.035, 1), 10) * s, 0.541, 1, 1.2, 1},
			} {
				w := want
				w.blur, w.low, w.high, w.curve, w.saturation = c.blur, c.low, c.high, c.curve, c.saturation
				if got := paneMaterial(m, s, 0, c.clear, c.dark); got != w {
					t.Errorf("%v DIPs at %vx, clear %v, dark %v: %+v, want %+v", m, s, c.clear, c.dark, got, w)
				}
			}
		}
	}
}

// On clear glass, clarity leaves the tone as it is and only lights the
// rim and curves the bezel.
func TestClarityClear(t *testing.T) {
	frost, clear := paneMaterial(400, 1, 0, true, false), paneMaterial(400, 1, 1, true, false)
	if frost.blur != clear.blur || frost.low != clear.low || frost.high != clear.high {
		t.Errorf("tone: %+v and %+v", frost, clear)
	}
	if clear.rim != 0.5 || clear.bezel != 48 {
		t.Errorf("rim and bezel: %+v", clear)
	}
}

// filled is a box filling its parent with c.
func filled(c style.Color) style.Attr {
	return style.Of(style.Width(style.Fill), style.Height(style.Fill), style.Background(c))
}

// at is a box placed at (x, y) in its parent, w×h and rounded by r.
func at(x, y, w, h, r float32) style.Attr {
	return style.Of(style.Position(style.Absolute), style.Left(x), style.Top(y), style.Width(w), style.Height(h), style.Radius(r))
}

// A glass's tint following a signal paints the glass alone: one binding
// runs, nothing is measured, and the rows around it copy what they
// painted.
func TestTintChangePaintsAlone(t *testing.T) {
	tint := ui.NewSignal(style.RGB(255, 0, 0))
	tt := ui.NewTester(func() {
		ui.Column().Style(filled(style.RGB(20, 120, 220))).Children(func() {
			for range 200 {
				ui.Text("row")
			}
			ui.Box().Style(at(20, 20, 200, 44, 22)).MaterialFunc(func() ui.Material { return Glass{Tint: tint.Get()} })
		})
	}, 300, 400)
	tt.SetScale(2)
	before := pixelAt(tt.Image(), 200, 84)
	s0 := tt.Stats()
	tint.Set(style.RGB(0, 255, 0))
	tt.Frame()
	s := tt.Stats()
	if d := s.Bindings - s0.Bindings; d != 1 {
		t.Errorf("a new tint ran %d bindings", d)
	}
	if d := s.Measured - s0.Measured; d != 0 {
		t.Errorf("a new tint measured %d nodes", d)
	}
	if d := s.Painted - s0.Painted; d > 3 {
		t.Errorf("a new tint painted %d nodes", d)
	}
	if after := pixelAt(tt.Image(), 200, 84); after[1] <= before[1] || after[0] >= before[0] {
		t.Errorf("tinted green, the glass is %v, from %v", after, before)
	}
}

// The press grows an interactive glass over 150 ms, frame by frame, and
// asks for no frame once it has.
func TestInteractiveGlassAnimates(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Box().Style(filled(style.RGB(0, 0, 0))).Children(func() {
			ui.Box().Style(at(50, 50, 200, 100, 20)).Material(Glass{Interactive: true}).OnClick(func() {})
		})
	}, 300, 200)
	tt.SetScale(2)
	outside := func() int { return pixelAt(tt.Image(), 99, 200)[0] }
	before := outside()
	tt.Press(ui.Point{X: 150, Y: 100}, 0)
	tt.Frame()
	first := outside()
	tt.Advance(48 * time.Millisecond)
	mid := outside()
	for range 10 {
		tt.Advance(16 * time.Millisecond)
	}
	end := outside()
	if !(before <= first && first < mid && mid <= end && end > before+50) {
		t.Errorf("the pixel left of the glass goes %d, %d, %d, %d as it is pressed", before, first, mid, end)
	}
	if tt.FrameRequested() {
		t.Error("grown, the glass asks for frames")
	}
}

// Only finger and pen presses light an interactive glass; a mouse press
// grows it without a light, and each press lights its own point.
func TestInteractiveGlassLightsOnlyTouchAndPen(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Box().Style(filled(style.RGB(0, 0, 0))).Children(func() {
			ui.Box().Style(at(20, 50, 360, 100, 20)).Material(Glass{Interactive: true}).Children(func() {
				ui.ButtonBase().Label("inside").Style(style.Width(style.Fill), style.Height(style.Fill)).OnClick(func() {})
			})
		})
	}, 400, 200)
	tt.SetScale(2)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	left := func() int { return pixelAt(tt.Image(), 100, 200)[0] }
	right := func() int { return pixelAt(tt.Image(), 660, 200)[0] }
	even := func(what string) {
		if d := left() - right(); d < -3 || d > 3 {
			t.Fatalf("%s: sides differ by %d, not even", what, d)
		}
	}
	even("at rest")

	// A mouse grows the glass as AppKit's does, without the touch light.
	tt.Press(ui.Point{X: 50, Y: 100}, 0)
	tt.Frame()
	even("mouse press")
	tt.Release(ui.Point{X: 50, Y: 100})
	tt.Frame()

	// A pen lights the finger-side light at the press point.
	tt.UsePointer(ui.PointerPen, 0.8)
	tt.Press(ui.Point{X: 50, Y: 100}, 0)
	tt.Frame()
	if lit := left() - right(); lit <= 5 {
		t.Errorf("pen press on the left lights it by %d, not more than the right side", lit)
	}
	tt.Release(ui.Point{X: 50, Y: 100})
	tt.Frame()
	tt.UsePointer(ui.PointerMouse, 0)

	// A finger on a child lights the glass under the press, and a later
	// press on the other side moves the light there rather than reusing
	// the first press's point.
	tt.FingerDown(ui.Point{X: 50, Y: 100})
	if lit := left() - right(); lit <= 5 {
		t.Errorf("finger press on the left lights it by %d, not more than the right side", lit)
	}
	tt.FingerUp(ui.Point{X: 50, Y: 100})
	even("finger released")
	tt.FingerDown(ui.Point{X: 330, Y: 100})
	if lit := right() - left(); lit <= 5 {
		t.Errorf("finger press on the right lights it by %d, not more than the left side", lit)
	}
	tt.FingerUp(ui.Point{X: 330, Y: 100})
}

// A finger press lights the glass quickly, then fades on release and asks
// for no frames once it has settled.
func TestInteractiveGlassTouchGlowAnimates(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Box().Style(filled(style.RGB(0, 0, 0))).Children(func() {
			ui.Box().Style(at(50, 50, 200, 54, 20)).Material(Glass{Interactive: true}).OnClick(func() {})
		})
	}, 300, 160)
	tt.SetScale(2)
	tt.Frame()
	atPress := func() int { return pixelAt(tt.Image(), 160, 154)[0] }
	far := func() int { return pixelAt(tt.Image(), 360, 154)[0] }
	before := atPress() - far()
	tt.FingerDown(ui.Point{X: 80, Y: 77})
	tt.Advance(45 * time.Millisecond)
	rising := atPress() - far()
	tt.Advance(100 * time.Millisecond)
	held := atPress() - far()
	if !(before < rising && rising < held && held > 5) {
		t.Errorf("the press light goes %d, %d, %d while held; want a quick rise above 5", before, rising, held)
	}
	tt.FingerUp(ui.Point{X: 80, Y: 77})
	tt.Advance(120 * time.Millisecond)
	fading := atPress() - far()
	if fading >= held {
		t.Errorf("the releasing light is %d, not below the held %d", fading, held)
	}
	tt.Advance(600 * time.Millisecond)
	if d := atPress() - far(); d < -3 || d > 3 {
		t.Errorf("after fading the sides differ by %d, not even", d)
	}
	if tt.FrameRequested() {
		t.Error("the faded press light asks for frames")
	}
}

// Retargeting a spring after an idle gap does not count the idle time as
// movement toward the new target.
func TestSpringRetargetAfterIdle(t *testing.T) {
	var s spring
	t0 := time.Unix(0, 0)
	s.init(0, t0)
	if v := s.at(1, 0.1, t0.Add(10*time.Millisecond), false); v != 0 {
		t.Fatalf("retargeted value = %g, want 0", v)
	}
	if v := s.at(1, 0.1, t0.Add(200*time.Millisecond), false); v < .99 {
		t.Fatalf("held value after 190 ms = %g, want near 1", v)
	}
	// Release after a long hold with no intermediate paints: the fade
	// starts at 1 instead of jumping to 0.
	if v := s.at(0, 0.5, t0.Add(3*time.Second), false); abs32(v-1) > .001 {
		t.Fatalf("release value after a long hold = %g, want 1", v)
	}
	if v := s.at(0, 0.5, t0.Add(3*time.Second+16*time.Millisecond), false); v < .95 || v > 1 {
		t.Fatalf("release value 16 ms later = %g, want between .95 and 1", v)
	}
	// A new press after a long idle starts from 0 and rises, rather than
	// counting the idle gap as part of its 0.1 s rise.
	if v := s.at(1, 0.1, t0.Add(13*time.Second), false); abs32(v) > .001 {
		t.Fatalf("new press after idle = %g, want 0", v)
	}
	if v := s.at(1, 0.1, t0.Add(13*time.Second+16*time.Millisecond), false); v < .1 || v > .5 {
		t.Fatalf("new press 16 ms later = %g, want between .1 and .5", v)
	}
}

// The press light stays inside the glass's rounded corners.
func TestInteractiveGlassTouchGlowClipped(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Box().Style(filled(style.RGB(0, 0, 0))).Children(func() {
			ui.Box().Style(at(50, 50, 100, 100, 50)).Material(Glass{Interactive: true}).OnClick(func() {})
		})
	}, 200, 200)
	tt.SetScale(2)
	tt.SetDark(true)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	outside := pixelAt(tt.Image(), 104, 104)[0]
	tt.FingerDown(ui.Point{X: 75, Y: 75})
	if got := pixelAt(tt.Image(), 150, 150)[0]; got <= 20 {
		t.Errorf("the glass at the press is %d, not lit", got)
	}
	if got := pixelAt(tt.Image(), 104, 104)[0]; got > outside+3 {
		t.Errorf("the light at the rounded corner is %d, over the background %d", got, outside)
	}
	tt.FingerUp(ui.Point{X: 75, Y: 75})
}

// After release, the finger glow spreads to four times its radius while
// fading, reaching points outside the held falloff.
func TestInteractiveGlassTouchGlowSpreads(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Box().Style(filled(style.RGB(0, 0, 0))).Children(func() {
			ui.Box().Style(at(50, 50, 250, 60, 20)).Material(Glass{Interactive: true}).OnClick(func() {})
		})
	}, 360, 160)
	tt.SetScale(2)
	tt.SetDark(true)
	tt.Frame()
	near := func() int { return pixelAt(tt.Image(), 380, 160)[0] }
	far := func() int { return pixelAt(tt.Image(), 570, 160)[0] }
	tt.FingerDown(ui.Point{X: 100, Y: 80})
	tt.Advance(150 * time.Millisecond)
	held := near() - far()
	tt.FingerUp(ui.Point{X: 100, Y: 80})
	tt.Advance(100 * time.Millisecond)
	if spread := near() - far(); spread <= held+4 {
		t.Errorf("the spreading light beyond the held falloff is %d, held was %d", spread, held)
	}
	tt.Advance(700 * time.Millisecond)
	if tt.FrameRequested() {
		t.Error("the settled press light asks for frames")
	}
}

// The touch light follows UIKit's size, appearance and release spread.
func TestPressLightParameters(t *testing.T) {
	for _, c := range []struct {
		short float32
		dark  bool
		want  float32
	}{
		{44, true, 0.75 * 0.3},
		{160, true, 0.75 * 0.2},
		{44, false, 0.40 * 0.3},
		{160, false, 0.40 * 0.2},
	} {
		if got := pressLightAlpha(c.short, c.dark); abs32(got-c.want) > 1e-6 {
			t.Errorf("pressLightAlpha(%g, dark=%v) = %g, want %g", c.short, c.dark, got, c.want)
		}
	}
	if r := pressLightRadius(54, 0); abs32(r-81) > 1e-6 {
		t.Errorf("pressLightRadius at rest = %g, want 81", r)
	}
	if r := pressLightRadius(54, 1); abs32(r-324) > 1e-6 {
		t.Errorf("pressLightRadius spread = %g, want 324", r)
	}
	if r := pressLightRadius(200, 0); r != 160 {
		t.Errorf("large pressLightRadius = %g, want the 160-point cap", r)
	}
	// Measured on iOS 27's simulator: 0.3448 on a 120-point circle.
	for _, c := range []struct{ short, want float32 }{{34, 1}, {44, 1}, {120, 0.3448}, {160, 0}, {300, 0}} {
		if got := bigGlowOpacity(c.short); abs32(got-c.want) > 1e-4 {
			t.Errorf("bigGlowOpacity(%g) = %g, want %g", c.short, got, c.want)
		}
	}
}

// A finger on a small glass lifts all of it, beyond the press light's
// reach, as UIKit's big glow does; a large glass lights only around the
// press.
func TestInteractiveGlassBigGlow(t *testing.T) {
	for _, c := range []struct {
		name    string
		w, h    float32
		lifts   bool
		farX    int
		farY    int
		pressAt ui.Point
	}{
		{"small", 300, 44, true, 2 * (20 + 290), 2 * (20 + 22), ui.Point{X: 30, Y: 42}},
		{"large", 300, 200, false, 2 * (20 + 250), 2 * (20 + 150), ui.Point{X: 30, Y: 30}},
	} {
		t.Run(c.name, func(t *testing.T) {
			tt := ui.NewTester(func() {
				ui.Box().Style(filled(style.RGB(0, 0, 0))).Children(func() {
					ui.Box().Style(at(20, 20, c.w, c.h, 16)).Material(Glass{Interactive: true}).OnClick(func() {})
				})
			}, 340, 240)
			tt.SetScale(2)
			tt.SetDark(true)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			// A mouse press grows the glass without any glow: what a
			// finger adds is measured against it.
			tt.Press(c.pressAt, 0)
			tt.Frame()
			mouse := pixelAt(tt.Image(), c.farX, c.farY)[0]
			tt.Release(c.pressAt)
			tt.Frame()
			tt.FingerDown(c.pressAt)
			finger := pixelAt(tt.Image(), c.farX, c.farY)[0]
			tt.FingerUp(c.pressAt)
			if c.lifts && finger <= mouse+2 {
				t.Errorf("far from the press the glass is %d under a finger and %d under a mouse: want it lifted", finger, mouse)
			}
			if !c.lifts && (finger-mouse > 1 || mouse-finger > 1) {
				t.Errorf("far from the press the glass is %d under a finger and %d under a mouse: want it the same", finger, mouse)
			}
		})
	}
}

// Panes close together merge into one surface; far apart, they do not.
// The glass follows the panes as they lay out anew.
func TestGroupMergesNearPanes(t *testing.T) {
	gap := ui.NewSignal(float32(8))
	width := ui.NewSignal(float32(80))
	view := func() {
		ui.Box().Style(filled(style.RGB(0, 0, 0))).Children(func() {
			g := NewGroup(Group{Radius: 22})
			g.Style(style.Dynamic(func() style.Attr { return style.Of(style.Gap(gap.Get()), style.Width(300)) })).Children(func() {
				g.Pane(ui.Box().Style(style.Dynamic(func() style.Attr {
					return style.Of(style.Width(width.Get()), style.Height(44))
				})))
				g.Pane(ui.Box().Style(style.Width(80), style.Height(44)))
			})
		})
	}
	tt := ui.NewTester(view, 320, 100)
	tt.SetScale(2)
	// The first pane ends at 80, the second starts at 88: their gap's
	// middle is 84, which the glass bridges.
	if p := pixelAt(tt.Image(), 168, 44); p[0] < 30 {
		t.Errorf("the gap between close panes is %v, not glass", p)
	}
	// Far apart, nothing bridges the gap.
	gap.Set(40)
	tt.Frame()
	if p := pixelAt(tt.Image(), 200, 44); p[0] > 10 {
		t.Errorf("the gap between far panes is %v, not the background", p)
	}
	// The first pane grows over where the gap was: the glass follows.
	width.Set(116)
	tt.Frame()
	if p := pixelAt(tt.Image(), 200, 44); p[0] < 30 {
		t.Errorf("the first pane, grown, is %v there, not glass", p)
	}
	// A negative Merge keeps close panes apart.
	tt2 := ui.NewTester(func() {
		ui.Box().Style(filled(style.RGB(0, 0, 0))).Children(func() {
			g := NewGroup(Group{Radius: 22, Merge: -1})
			g.Style(style.Gap(8)).Children(func() {
				g.Pane(ui.Box().Style(style.Width(80), style.Height(44)))
				g.Pane(ui.Box().Style(style.Width(80), style.Height(44)))
			})
		})
	}, 320, 100)
	tt2.SetScale(2)
	if p := pixelAt(tt2.Image(), 168, 44); p[0] > 10 {
		t.Errorf("the gap between unmerged panes is %v, not the background", p)
	}
}
