package ui

import (
	"image/color"
	"math"
	"testing"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// TestGlyphStroke strokes glyphs a Painter draws under them and over
// them, in the order it is called, around each glyph.
func TestGlyphStroke(t *testing.T) {
	black, white, red := style.RGB(0, 0, 0), style.RGB(255, 255, 255), style.RGB(255, 0, 0)
	font := Font{Size: 32}
	glyphs := Shape("HH", font)
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(100)).Draw(func(p *Painter, r Rect) {
			x, y := r.X+20, r.Y+20+font.Metrics().Ascent
			p.GlyphStroke(glyphs, x, y, black, 4, white)
			p.Glyphs(glyphs, x, y, black)
			p.GlyphStroke(glyphs, x, y, black, 2, red)
		})
	}, 300, 100)
	under, fills, whitesUnder := strokesAndFills(tt, white, black)
	// Every fill painted before every red stroke: those are over them.
	_, over, redsOver := strokesAndFills(tt, black, red)
	if len(under) != 2 || len(fills) != 2 || !whitesUnder {
		t.Fatalf("%d strokes under, %d fills, under them: %v; want 2, 2, true", len(under), len(fills), whitesUnder)
	}
	if len(over) != 2 || !redsOver {
		t.Fatalf("%d strokes over, over the fills: %v; want 2, true", len(over), redsOver)
	}
	for i, f := range fills {
		// Half the width outside the glyph, a pixel of padding beyond, as
		// TestTextStroke: where the system antialiases the glyph by
		// subpixels (ClearType), its box is a pixel wider each side than
		// the coverage the stroke follows.
		for _, k := range []struct {
			s    scene.Glyph
			half float32
		}{{under[i], 2}, {over[i], 1}} {
			s := k.s
			if s.X > f.X-k.half || s.Y > f.Y-k.half || s.X+s.W < f.X+f.W+k.half || s.Y+s.H < f.Y+f.H+k.half ||
				s.X < f.X-k.half-1 || s.Y < f.Y-k.half-1 || s.X+s.W > f.X+f.W+k.half+1 || s.Y+s.H > f.Y+f.H+k.half+1 {
				t.Errorf("stroke %d, %v wide: at %v,%v %v×%v, its glyph at %v,%v %v×%v", i, 2*k.half, s.X, s.Y, s.W, s.H, f.X, f.Y, f.W, f.H)
			}
		}
	}
}

// TestGlyphStrokeAsText strokes glyphs where an element's text strokes
// its own: the same mask, as far from the glyph, for light text with a
// dark stroke, dark text with a light one, and transparent text, whose
// stroke shows alone, at whole and fractional scales.
func TestGlyphStrokeAsText(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2} {
		for _, k := range []struct{ fill, stroke style.Color }{
			{style.RGB(255, 255, 255), style.RGB(0, 0, 64)},
			{style.RGB(0, 0, 0), style.RGB(250, 250, 255)},
			{style.Transparent, style.RGB(255, 200, 0)},
		} {
			font := Font{Size: 32}
			element := NewTester(func() {
				Text("Hg").Style(style.FontSize(32), style.TextColor(k.fill), TextStroke(2.5, k.stroke))
			}, 300, 100)
			element.SetScale(scale)
			element.Frame()
			glyphs := Shape("Hg", font)
			painter := NewTester(func() {
				Box().Style(style.Width(300), style.Height(100)).Draw(func(p *Painter, r Rect) {
					x, y := r.X+20, r.Y+20+font.Metrics().Ascent
					p.GlyphStroke(glyphs, x, y, k.fill, 2.5, k.stroke)
					p.Glyphs(glyphs, x, y, k.fill)
				})
			}, 300, 100)
			painter.SetScale(scale)
			painter.Frame()
			want, got := sceneGlyphsOf(element, k.stroke), sceneGlyphsOf(painter, k.stroke)
			wantFills, gotFills := sceneGlyphsOf(element, k.fill), sceneGlyphsOf(painter, k.fill)
			if len(want) != 2 || len(got) != 2 || len(wantFills) != len(gotFills) {
				t.Fatalf("scale %v, %v: %d and %d strokes, %d and %d fills; want 2 strokes of each, as many fills", scale, k.stroke, len(want), len(got), len(wantFills), len(gotFills))
			}
			for i := range want {
				w, g := want[i], got[i]
				if w.W != g.W || w.H != g.H || maskCoverage(element, w) != maskCoverage(painter, g) {
					t.Errorf("scale %v, %v: stroke %d %v×%v covering %d, want the element's %v×%v covering %d",
						scale, k.stroke, i, g.W, g.H, maskCoverage(painter, g), w.W, w.H, maskCoverage(element, w))
				}
				if i > 0 && (g.X-got[0].X != w.X-want[0].X || g.Y-got[0].Y != w.Y-want[0].Y) {
					t.Errorf("scale %v, %v: stroke %d at %v,%v from the first, want %v,%v", scale, k.stroke, i, g.X-got[0].X, g.Y-got[0].Y, w.X-want[0].X, w.Y-want[0].Y)
				}
				if len(gotFills) == 2 {
					wf, gf := wantFills[i], gotFills[i]
					if g.X-gf.X != w.X-wf.X || g.Y-gf.Y != w.Y-wf.Y {
						t.Errorf("scale %v, %v: stroke %d at %v,%v from its glyph, want %v,%v", scale, k.stroke, i, g.X-gf.X, g.Y-gf.Y, w.X-wf.X, w.Y-wf.Y)
					}
				}
			}
		}
	}
}

// TestGlyphStrokeFaded fades the stroke of glyphs inside a faded element.
func TestGlyphStrokeFaded(t *testing.T) {
	font := Font{Size: 60, Weight: 700}
	glyphs := Shape("I", font)
	render := func(opacity float32) color.RGBA {
		img := renderView(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Children(func() {
				Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Opacity(opacity)).Draw(func(p *Painter, r Rect) {
					p.GlyphStroke(glyphs, 10, 10+font.Metrics().Ascent, style.RGB(0, 0, 0), 8, style.RGB(255, 0, 0))
				})
			})
		}, 80, 90, 1)
		// The reddest of the stroke along a row across the I.
		var mid color.RGBA
		for x := range 80 {
			if c := img.RGBAAt(x, 50); c.G < mid.G || mid.A == 0 {
				mid = c
			}
		}
		return mid
	}
	if c, half := render(1), render(0.5); c.G > 10 || half.G < 110 || half.G > 145 {
		t.Errorf("the stroke: %v, and %v at half opacity", c, half)
	}
}

// TestGlyphStrokeOver covers the edges of a glyph with a stroke painted
// after it, which one painted before it leaves black.
func TestGlyphStrokeOver(t *testing.T) {
	font := Font{Size: 40}
	glyphs := Shape("H", font)
	black := style.RGB(0, 0, 0)
	render := func(over bool) int {
		img := renderView(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(func(p *Painter, r Rect) {
				x, y := r.X+10, r.Y+10+font.Metrics().Ascent
				if !over {
					p.GlyphStroke(glyphs, x, y, black, 4, style.RGB(255, 0, 0))
				}
				p.Glyphs(glyphs, x, y, black)
				if over {
					p.GlyphStroke(glyphs, x, y, black, 4, style.RGB(255, 0, 0))
				}
			})
		}, 80, 70, 1)
		n := 0
		for y := range 70 {
			for x := range 80 {
				if c := img.RGBAAt(x, y); c.R < 64 && c.G < 64 && c.B < 64 {
					n++
				}
			}
		}
		return n
	}
	under, over := render(false), render(true)
	if under == 0 || over >= under {
		t.Errorf("black pixels: %d with the stroke under the glyph, %d with it over; want fewer over", under, over)
	}
}

// TestGlyphStrokeFontShade strokes the glyphs of Font.Thicken and
// Font.Antialiased as they are drawn, whatever the color of the text.
func TestGlyphStrokeFontShade(t *testing.T) {
	for _, font := range []Font{{Size: 15, Antialiased: true}, {Size: 15, Thicken: true}} {
		glyphs := Shape("Hamburg", font)
		red, blue := style.RGB(255, 0, 0), style.RGB(0, 0, 255)
		tt := NewTester(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *Painter, r Rect) {
				p.GlyphStroke(glyphs, 10, 20, style.RGB(0, 0, 64), 1, red)
				p.GlyphStroke(glyphs, 10, 50, style.RGB(250, 250, 255), 1, blue)
			})
		}, 200, 80)
		darks, lights := sceneGlyphsOf(tt, red), sceneGlyphsOf(tt, blue)
		if len(darks) == 0 || len(darks) != len(lights) {
			t.Fatalf("%+v: %d strokes of dark text, %d of light", font, len(darks), len(lights))
		}
		for i := range darks {
			if a, b := maskCoverage(tt, darks[i]), maskCoverage(tt, lights[i]); a != b {
				t.Errorf("%+v: glyph %d's stroke covers %v for dark text, %v for light", font, i, a, b)
			}
		}
	}
}

// TestGlyphStrokeOffWindow paints the stroke of a glyph whose pen is
// right of what shows of the window where the stroke reaches into it,
// though Glyphs would leave the glyph out, and nothing for a stroke of no
// width.
func TestGlyphStrokeOffWindow(t *testing.T) {
	font := Font{Size: 40}
	glyphs := Shape("H", font)
	black, red := style.RGB(0, 0, 0), style.RGB(255, 0, 0)
	const width = 40
	strokes := func(windowWidth, x, w float32) []scene.Glyph {
		tt := NewTester(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *Painter, r Rect) {
				p.GlyphStroke(glyphs, x, 60, black, w, red)
			})
		}, windowWidth, 100)
		return sceneGlyphsOf(tt, red)
	}
	// Where its mask starts, from its pen, measured in a wider window
	// rather than assumed of the font: half the stroke left of the
	// glyph's own left.
	s := strokes(300, 150, width)
	if len(s) != 1 {
		t.Fatalf("%d strokes, want 1", len(s))
	}
	pen := 100 - (s[0].X - 150) - 3 // its mask starts 3 pixels inside
	if pen <= 100 {
		t.Fatalf("the stroke starts %v right of its pen", s[0].X-150)
	}
	if n := len(strokes(100, pen, width)); n != 1 {
		t.Errorf("the stroke of a glyph %v right of a window 100 wide, reaching into it: %d strokes, want 1", pen-100, n)
	}
	for _, w := range []float32{0, -1, float32(math.NaN())} {
		if n := len(strokes(300, 20, w)); n != 0 {
			t.Errorf("a stroke %v wide paints %d strokes", w, n)
		}
	}
}
