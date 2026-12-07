package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/style"
)

var wideGreen = style.Oklch(0.85, 0.3, 145)

// wideOf returns the wide colors of an op or a glyph whose Wide is i.
func wideOf(t *testing.T, s *scene.Scene, i uint16) scene.WideColors {
	t.Helper()
	if i == 0 {
		return scene.WideColors{}
	}
	if int(i) > len(s.Wide) {
		t.Fatalf("Wide %d of %d", i, len(s.Wide))
	}
	return s.Wide[i-1]
}

// A background of a color outside sRGB draws its nearest sRGB color on
// the CPU.
func TestBackgroundDrawsNearestSRGB(t *testing.T) {
	tt := NewTester(func() { sized(20, 20, style.Background(wideGreen)) }, 20, 20)
	want, got := wideGreen, tt.Image().RGBAAt(10, 10)
	d := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
	if d(got.R, want.R) > 1 || d(got.G, want.G) > 1 || d(got.B, want.B) > 1 {
		t.Errorf("drew %v, want %v", got, want)
	}
}

// Shadows, stripes, gradients, borders and text of colors outside sRGB
// hold their wide colors in the scene, and copied as they paint the same.
func TestWideShadowStripesGradientAndText(t *testing.T) {
	w := wideGreen
	wa, _ := wideRGBA(w)
	other := NewSignal(0)
	tt := NewTester(func() {
		Column().Style(style.Gap(10), style.Padding(20), style.Align(style.Start)).Children(func() {
			sized(40, 20, style.Of(style.Background(gWhite), style.Shadow(style.BoxShadow{Y: 4, Blur: 8, Color: style.RGB(0, 0, 0)}, style.BoxShadow{Y: 4, Blur: 8, Color: w})))
			sized(40, 20, style.Of(style.Background(gWhite), GradientFill(Stripes{Color: w, Width: 4, Gap: 4})))
			sized(40, 20, GradientFill(LinearGradient{From: w, To: style.RGB(0, 0, 0), Angle: 90}))
			sized(40, 20, style.Of(style.BorderWidth(2), style.BorderColor(w)))
			Text("wide").Style(style.TextColor(w))
			Text("plain")
			Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Width(float32(10+other.Get())), style.Height(4), style.Background(gBlue))
			}))
		})
	}, 200, 250)
	check := func(what string) {
		t.Helper()
		s := tt.h.last
		var shadows, stripes, gradients, borders int
		for _, op := range s.Ops {
			ow := wideOf(t, s, op.Wide)
			switch {
			case op.Kind == scene.OpShadow && ow.Set&scene.WideColor != 0:
				shadows++
				if ow.Color != wa {
					t.Errorf("%s: shadow wide color = %v, want %v", what, ow.Color, wa)
				}
			case op.Kind == scene.OpShadow:
				if op.Wide != 0 {
					t.Errorf("%s: plain shadow has wide colors: %+v", what, ow)
				}
			case op.Paint == scene.PaintStripes && ow.Set == scene.WideColor:
				stripes++
				if ow.Color != wa || op.Color != sceneColor(w) {
					t.Errorf("%s: stripes: wide %v, color %v", what, ow.Color, op.Color)
				}
			case op.Paint == scene.PaintLinear && ow.Set == scene.WideColor:
				gradients++
			case op.Kind == scene.OpFill && ow.Set == scene.WideBorder:
				borders++
			}
		}
		if shadows != 1 || stripes != 1 || gradients != 1 || borders != 1 {
			t.Errorf("%s: wide shadows %d, stripes %d, gradients %d, borders %d, want 1 each", what, shadows, stripes, gradients, borders)
		}
		var wideGlyphs, plainGlyphs int
		for _, g := range s.Glyphs {
			if g.Wide == 0 {
				plainGlyphs++
				continue
			}
			wideGlyphs++
			if gw := wideOf(t, s, g.Wide); gw.Color != wa {
				t.Fatalf("%s: glyph wide color = %v, want %v", what, gw.Color, wa)
			}
			if g.Color != sceneColor(w) {
				t.Errorf("%s: glyph fallback color = %v", what, g.Color)
			}
		}
		if wideGlyphs != 4 || plainGlyphs != 5 {
			t.Errorf("%s: wide glyphs %d, plain glyphs %d, want 4 and 5", what, wideGlyphs, plainGlyphs)
		}
		// Glyphs of one color share their wide colors.
		if len(s.Wide) > 6 {
			t.Errorf("%s: %d wide colors", what, len(s.Wide))
		}
	}
	check("painted")
	before := tt.Stats()
	other.Set(20)
	tt.Frame()
	if d := diff(tt.Stats(), before); d.Reused < 6 {
		t.Errorf("the wide boxes were painted again: %d reused", d.Reused)
	}
	check("copied")
}

// Colors outside sRGB that show nothing add no wide colors.
func TestWideOnlyWhereItShows(t *testing.T) {
	cases := map[string]func(){
		"an sRGB text color over a wide one": func() {
			Column().Style(style.TextColor(wideGreen)).Children(func() {
				Text("plain").Style(style.TextColor(style.RGB(10, 20, 30)))
			})
		},
		"a border color without a border": func() { sized(20, 20, style.Of(style.Background(gWhite), style.BorderColor(wideGreen))) },
		"a transparent wide color": func() {
			sized(20, 20, style.Of(style.Background(wideGreen.Alpha(0)), style.BorderWidth(1), style.BorderColor(style.RGB(0, 0, 0))))
		},
	}
	for name, view := range cases {
		if tt := NewTester(view, 100, 40); len(tt.h.last.Wide) != 0 {
			t.Errorf("%s: wide colors %+v", name, tt.h.last.Wide)
		}
	}
}

// An effect's color outside the sRGB gamut comes in extended sRGB, and has
// the frame draw in a wide gamut.
func TestEffectColor(t *testing.T) {
	var srgb, wide [4]float32
	var plain bool
	tt := NewTester(func() {
		Box().Style(style.Width(10), style.Height(10)).Draw(func(p *Painter, r Rect) {
			_, w := p.EffectColor(style.RGB(255, 0, 0))
			plain = w == [4]float32{1, 0, 0, 1} && len(p.s.Wide) == 0
			srgb, wide = p.EffectColor(wideGreen.Alpha(0.5))
		})
	}, 20, 20)
	wa, _ := wideRGBA(wideGreen.Alpha(0.5))
	if !plain || wide != wa || srgb[1] != float32(wideGreen.G)/255 || srgb[3] != float32(128)/255 {
		t.Errorf("EffectColor: %v and %v, plain %v", srgb, wide, plain)
	}
	if len(tt.h.last.Wide) != 1 {
		t.Errorf("%d wide colors", len(tt.h.last.Wide))
	}
}

// wideGPU is a GPU renderer that draws wide colors, as Metal's does.
type wideGPU struct {
	can, wide bool
	set       []bool
}

func (g *wideGPU) Render(*scene.Scene) error { return nil }
func (g *wideGPU) Release()                  {}
func (g *wideGPU) SetWide(on bool) bool {
	g.set = append(g.set, on)
	g.wide = on && g.can
	return g.wide
}

// wideSurface is a surface on a screen that may show a wide gamut.
type wideSurface struct {
	platform.Surface
	wide bool
}

func (s *wideSurface) WideGamut() bool { return s.wide }

// Frames with wide colors draw in a wide gamut, only on a screen showing
// one, and for a while after the last.
func TestWideFramesOnGPU(t *testing.T) {
	for _, c := range []struct {
		name        string
		screen, can bool
	}{{"a wide screen", true, true}, {"an sRGB screen", false, true}, {"a renderer that cannot", true, false}} {
		t.Run(c.name, func(t *testing.T) {
			g := &wideGPU{can: c.can}
			h := &windowHost{gpu: g, conn: &surface.Conn{Surface: &wideSurface{wide: c.screen}}}
			wide := c.screen && c.can
			now := time.Unix(1000, 0)
			plain, colored := &scene.Scene{}, &scene.Scene{Wide: []scene.WideColors{{Set: scene.WideColor}}}
			step := func(what string, s *scene.Scene, inWide bool) {
				t.Helper()
				if got := useWide(h, s, now); got != inWide || g.wide != inWide {
					t.Fatalf("%s: wide %v, renderer %v, want %v", what, got, g.wide, inWide)
				}
			}
			step("no wide color", plain, false)
			step("a wide color", colored, wide)
			// A caret blinks: the frames go on in a wide gamut.
			now = now.Add(500 * time.Millisecond)
			step("the caret off", plain, wide)
			now = now.Add(500 * time.Millisecond)
			step("the caret on", colored, wide)
			now = now.Add(wideHold / 2)
			step("the caret off again", plain, wide)
			// Long after the last, the frames are sRGB again.
			now = now.Add(wideHold)
			step("long after", plain, false)
			switch {
			case !c.screen && len(g.set) != 0:
				t.Errorf("SetWide on an sRGB screen: %v", g.set)
			case wide && len(g.set) != 2:
				t.Errorf("SetWide %v, want once on and once off", g.set)
			}
		})
	}
}

// An underline, a run's background and dividers of a color outside sRGB
// draw it wide.
func TestWideDecorationsDividersAndTextBackground(t *testing.T) {
	wa, _ := wideRGBA(wideGreen)
	tt := NewTester(func() {
		RichText(func() {
			Text("marked").Style(style.Underline(true), style.DecorationColor(wideGreen))
			Text("bg").Style(style.Background(wideGreen))
		})
		Column().Dividers(style.Rule{Width: 1, Color: wideGreen}).Children(func() {
			Box().Style(style.Width(20), style.Height(10))
			Box().Style(style.Width(20), style.Height(10))
		})
	}, 200, 80)
	s := tt.scene()
	var wide int
	for _, op := range s.Ops {
		if ow := wideOf(t, s, op.Wide); op.Kind == scene.OpFill && ow.Set&scene.WideColor != 0 {
			wide++
			if ow.Color != wa {
				t.Errorf("wide color = %v, want %v", ow.Color, wa)
			}
		}
	}
	if wide < 3 {
		t.Errorf("wide fills = %d, want at least 3 (underline, background, divider)", wide)
	}
}

// A theme's Accent keeps a color outside sRGB.
func TestThemeAccentTakesOklch(t *testing.T) {
	th := *LightTheme()
	th.Accent = wideGreen
	if _, ok := wideRGBA(th.Accent); !ok {
		t.Error("Theme.Accent lost the wide color")
	}
}

// A picture whose currentColor changes outside sRGB alone, which draws
// the same on the CPU, is not drawn again.
func TestPictureOfAWideColor(t *testing.T) {
	logo := MustParseSVG([]byte(logoSrc))
	col := NewSignal(style.Oklch(0.85, 0.31, 145))
	tt := NewTester(func() {
		Image(logo).Style(style.Dynamic(func() style.Attr { return style.TextColor(col.Get()) }))
	}, 100, 100)
	var version uint64
	for _, p := range tt.e.pictures {
		version = p.img.Version()
	}
	col.Set(style.Oklch(0.85, 0.35, 145)) // the same nearest sRGB color
	tt.Frame()
	for _, p := range tt.e.pictures {
		if p.img.Version() != version {
			t.Error("the picture was drawn again")
		}
	}
}
