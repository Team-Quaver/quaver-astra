package sfsymbols

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// box is an SVG square filling its view box, for a fallback that shows.
var square = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" fill="currentColor"/></svg>`))

// TestSymbolElement checks that a Symbol is named for assistive technology
// and sized as asked, at the theme's font size by default.
func TestSymbolElement(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Row().Children(func() {
			Symbol("gearshape")
			Symbol("trash").Size(32).Color(style.RGB(255, 0, 0)).Weight(Bold).Fill()
		})
	}, 200, 100)
	r, ok := tt.Find("gearshape")
	if !ok || r.W != r.H || r.W <= 0 {
		t.Errorf("gearshape: found %v at %v, want a square", ok, r)
	}
	if r, ok := tt.Find("trash"); !ok || r.W != 32 || r.H != 32 {
		t.Errorf("trash: found %v at %v, want 32 square", ok, r)
	}
}

// TestSymbolFallback checks that a name no system has draws the fallback,
// in the symbol's color.
func TestSymbolFallback(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Children(func() {
			Symbol("no.such.symbol").Size(20).Color(style.RGB(255, 0, 0)).Fallback(square)
		})
	}, 40, 40)
	tt.Frame()
	r, ok := tt.Find("no.such.symbol")
	if !ok {
		t.Fatal("no.such.symbol not found")
	}
	img := tt.Image()
	s := img.Rect.Dx() / 40
	px := img.RGBAAt(int(r.X+r.W/2)*s, int(r.Y+r.H/2)*s)
	if px.R < 200 || px.G > 60 || px.B > 60 {
		t.Errorf("the fallback's middle is %v, want red", px)
	}
}

// A symbol in a color of the theme follows it.
func TestSymbolThemeColor(t *testing.T) {
	var c0 *ui.Context
	tt := ui.NewTester(func() {
		c := ui.Current()
		c0 = c
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Symbol("no.such.symbol").Size(20).Fallback(square)
		})
	}, 40, 40)
	r, _ := tt.Find("no.such.symbol")
	mid := func() (uint8, uint8, uint8) {
		img := tt.Image()
		s := img.Rect.Dx() / 40
		p := img.RGBAAt(int(r.X+r.W/2)*s, int(r.Y+r.H/2)*s)
		return p.R, p.G, p.B
	}
	light := ui.LightTheme().Text
	if r, g, b := mid(); r != light.R || g != light.G || b != light.B {
		t.Errorf("in the light theme, %d,%d,%d, want its text's %v", r, g, b, light)
	}
	c0.SetTheme(ui.DarkTheme())
	tt.Frame()
	dark := ui.DarkTheme().Text
	if r, g, b := mid(); r != dark.R || g != dark.G || b != dark.B {
		t.Errorf("in the dark theme, %d,%d,%d, want its text's %v", r, g, b, dark)
	}
}

// TestSymbolBaseline checks that a symbol in a row aligned by baselines
// sits on the text's baseline as SwiftUI's do, the middle of its ink
// within half a DIP of halfway up the capitals, and that a row centering
// its children still centers it on the text's box.
func TestSymbolBaseline(t *testing.T) {
	red, blue := style.RGB(255, 0, 0), style.RGB(0, 0, 255)
	for _, align := range []style.Alignment{style.Baseline, style.Center} {
		tt := ui.NewTester(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255)), style.Padding(10)).Children(func() {
				ui.Row().Style(style.Align(align), style.Gap(4)).Children(func() {
					Symbol("no.such.symbol").Size(13).Color(blue).Fallback(square)
					ui.Text("HHH").Style(style.FontSize(13), style.TextColor(red))
				})
			})
		}, 100, 40)
		tt.SetScale(2)
		tt.Frame()
		sym, _ := tt.Find("no.such.symbol")
		text, _ := tt.Find("HHH")
		if align == style.Center {
			if d := (sym.Y + sym.H/2) - (text.Y + text.H/2); d > 0.01 || d < -0.01 {
				t.Errorf("in a centered row, the symbol's middle is %v DIPs below the text's", d)
			}
			continue
		}
		// The middle of the ink of a color, in DIPs: the capitals' runs
		// from the cap height down to the baseline.
		img := tt.Image()
		scale := float32(img.Rect.Dx()) / 100
		middle := func(r ui.Rect, red bool) float32 {
			top, bottom := -1, -1
			for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
				for x := int(r.X * scale); x < int((r.X+r.W)*scale); x++ {
					px := img.RGBAAt(x, y)
					if (red && px.R > 128 && px.B < 128) || (!red && px.B > 128 && px.R < 128) {
						if top < 0 {
							top = y
						}
						bottom = y + 1
						break
					}
				}
			}
			if top < 0 {
				return -1
			}
			return float32(top+bottom) / 2 / scale
		}
		capMid, symMid := middle(text, true), middle(sym, false)
		if capMid < 0 {
			t.Skip("the text engine draws no glyphs")
		}
		if d := symMid - capMid; d > 0.5 || d < -0.5 {
			t.Errorf("in a baseline row, the symbol's middle is %v DIPs below the capitals', want within 0.5", d)
		}
	}
}

// TestSymbolFollowsFontSize checks that a symbol follows the font size of
// the theme it shows in, the window's or a Themed's, and one given a Size
// or a Style keeps it.
func TestSymbolFollowsFontSize(t *testing.T) {
	sized := func(size float32) *ui.Theme {
		th := *ui.LightTheme()
		th.FontSize = size
		return &th
	}
	window, themed := ui.NewSignal(sized(13)), ui.NewSignal(sized(15))
	tt := ui.NewTester(func() {
		c := ui.Current()
		ui.Effect(func() { c.SetTheme(window.Get()) })
		ui.Column().Children(func() {
			Symbol("gearshape")
			Symbol("trash").Size(32)
			Symbol("bell").Style(style.Width(40), style.Height(40))
			ui.Themed(themed).Children(func() { Symbol("star") })
		})
	}, 200, 200)
	check := func(when string, gearshape, star float32) {
		t.Helper()
		tt.Frame()
		for name, want := range map[string]float32{"gearshape": gearshape, "trash": 32, "bell": 40, "star": star} {
			if r, ok := tt.Find(name); !ok || r.W != want || r.H != want {
				t.Errorf("%s: %s is at %v, want %v square", when, name, r, want)
			}
		}
	}
	check("made", 13, 15)
	window.Set(sized(26))
	check("the window's theme larger", 26, 15)
	themed.Set(sized(30))
	check("the Themed's larger", 26, 30)
	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("untracked reads: %v", u)
	}
}
