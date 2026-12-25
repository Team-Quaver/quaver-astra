package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// sceneGlyphsOf returns the scene's glyphs of color c, in the order painted.
func sceneGlyphsOf(tt *Tester, c style.Color) []scene.Glyph {
	var out []scene.Glyph
	for _, i := range glyphsIn(tt, c) {
		out = append(out, tt.scene().Glyphs[i])
	}
	return out
}

// maskCoverage returns the sum of the mask atlas's pixels under glyph g.
func maskCoverage(tt *Tester, g scene.Glyph) int {
	at := tt.e.text.MaskAtlas
	sum := 0
	for y := int(g.V); y < int(g.V)+int(g.VH); y++ {
		for x := int(g.U); x < int(g.U)+int(g.UW); x++ {
			sum += int(at.Pix[y*at.W+x])
		}
	}
	return sum
}

// TestGlyphShadow paints two shadows of glyphs a Painter draws, under
// them, each offset and blurred as asked, the last given first.
func TestGlyphShadow(t *testing.T) {
	black, red, blue := style.RGB(0, 0, 0), style.RGB(255, 0, 0), style.RGB(0, 0, 255)
	font := Font{Size: 32}
	glyphs := Shape("HH", font)
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(100)).Draw(func(p *Painter, r Rect) {
			x, y := r.X+20, r.Y+20+font.Metrics().Ascent
			// CSS's text-shadow: 5px 7px 4px red, -3px 2px blue.
			p.GlyphShadow(glyphs, x, y, black, -3, 2, 0, blue)
			p.GlyphShadow(glyphs, x, y, black, 5, 7, 4, red)
			p.Glyphs(glyphs, x, y, black)
		})
	}, 300, 100)
	reds, blues, fills := glyphsIn(tt, red), glyphsIn(tt, blue), glyphsIn(tt, black)
	if len(reds) != 2 || len(blues) != 2 || len(fills) != 2 || blues[0] > reds[0] || reds[1] > fills[0] {
		t.Fatalf("blue %v, red %v, fills %v: want 2 each, blue, red, then the fills", blues, reds, fills)
	}
	gl := tt.scene().Glyphs
	for i, fi := range fills {
		f, s := gl[fi], gl[reds[i]]
		dx, dy := s.X+s.W/2-(f.X+f.W/2), s.Y+s.H/2-(f.Y+f.H/2)
		// The blur widens it by three sigmas, of half the blur, each side.
		if dx < 4 || dx > 6 || dy < 6 || dy > 8 || s.W < f.W+10 || s.H < f.H+10 {
			t.Errorf("red shadow %d at %v,%v %v×%v, its glyph at %v,%v %v×%v", i, s.X, s.Y, s.W, s.H, f.X, f.Y, f.W, f.H)
		}
		s = gl[blues[i]]
		dx, dy = s.X+s.W/2-(f.X+f.W/2), s.Y+s.H/2-(f.Y+f.H/2)
		if dx < -4 || dx > -2 || dy < 1 || dy > 3 {
			t.Errorf("blue shadow %d at %v,%v %v×%v, its glyph at %v,%v %v×%v", i, s.X, s.Y, s.W, s.H, f.X, f.Y, f.W, f.H)
		}
	}
}

// TestGlyphShadowAsText casts the shadow of glyphs where an element's
// text casts it from its own: the same mask, as far from the glyph, for
// light text with a dark shadow, dark text with a light one, and
// transparent text, whose shadow shows alone, at whole and fractional
// scales.
func TestGlyphShadowAsText(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2} {
		for _, k := range []struct{ fill, shadow style.Color }{
			{style.RGB(255, 255, 255), style.RGB(0, 0, 64)},
			{style.RGB(0, 0, 0), style.RGB(250, 250, 255)},
			{style.Transparent, style.RGB(255, 200, 0)},
		} {
			font := Font{Size: 32}
			element := NewTester(func() {
				Text("Hg").Style(style.FontSize(32), style.TextColor(k.fill), TextShadow(5, 7, 4, k.shadow))
			}, 300, 100)
			element.SetScale(scale)
			element.Frame()
			glyphs := Shape("Hg", font)
			painter := NewTester(func() {
				Box().Style(style.Width(300), style.Height(100)).Draw(func(p *Painter, r Rect) {
					x, y := r.X+20, r.Y+20+font.Metrics().Ascent
					p.GlyphShadow(glyphs, x, y, k.fill, 5, 7, 4, k.shadow)
					p.Glyphs(glyphs, x, y, k.fill)
				})
			}, 300, 100)
			painter.SetScale(scale)
			painter.Frame()
			want, got := sceneGlyphsOf(element, k.shadow), sceneGlyphsOf(painter, k.shadow)
			if len(want) != 2 || len(got) != 2 {
				t.Fatalf("scale %v, %v: %d and %d shadows, want 2 of each", scale, k.shadow, len(want), len(got))
			}
			for i := range want {
				w, g := want[i], got[i]
				if w.W != g.W || w.H != g.H || maskCoverage(element, w) != maskCoverage(painter, g) {
					t.Errorf("scale %v, %v: shadow %d %v×%v covering %d, want the element's %v×%v covering %d",
						scale, k.shadow, i, g.W, g.H, maskCoverage(painter, g), w.W, w.H, maskCoverage(element, w))
				}
				if i > 0 && (g.X-got[0].X != w.X-want[0].X || g.Y-got[0].Y != w.Y-want[0].Y) {
					t.Errorf("scale %v, %v: shadow %d at %v,%v from the first, want %v,%v", scale, k.shadow, i, g.X-got[0].X, g.Y-got[0].Y, w.X-want[0].X, w.Y-want[0].Y)
				}
			}
		}
	}
}

// A run made transparent casts no shadow, though the text around it does.
func TestTransparentRunCastsNoShadow(t *testing.T) {
	sh := style.RGB(255, 200, 0)
	tt := NewTester(func() {
		Spans([]Span{{Text: "Hg"}, {Text: "Hg", Style: style.TextColor(style.Transparent)}}).
			Style(style.FontSize(32), style.TextColor(style.Transparent), TextShadow(2, 3, 4, sh))
	}, 300, 100)
	if n := len(glyphsIn(tt, sh)); n != 2 {
		t.Errorf("%d shadow glyphs, want the 2 of the run that is not made transparent", n)
	}
}

// TestGlyphShadowAndStrokeSettle moves the shadow and the stroke of
// glyphs a Painter draws with them, frame by frame, as a pose scales
// them: their baselines settle together (glyphSpace.settle), as an
// element's text's, shadows' and strokes' do.
func TestGlyphShadowAndStrokeSettle(t *testing.T) {
	black, red, blue := style.RGB(0, 0, 0), style.RGB(255, 0, 0), style.RGB(0, 0, 255)
	font := Font{Size: 18}
	glyphs := Shape("Word by word", font)
	grown := NewSignal(false)
	tt := newScaleTester(func() {
		Box().Style(style.Dynamic(func() style.Attr {
			p := fromCorner(1)
			if grown.Get() {
				p = fromCorner(1.6)
			}
			return style.Of(style.Position(style.Absolute), style.Left(40), style.Top(40), style.Pose(p), Animate(growAnimation))
		})).Children(func() {
			Box().Style(style.Width(200), style.Height(40)).Draw(func(p *Painter, r Rect) {
				x, y := r.X+3.3, r.Y+5.4+font.Metrics().Ascent
				p.GlyphShadow(glyphs, x, y, black, 0, 0, 0, red)
				p.GlyphStroke(glyphs, x, y, black, 2, blue)
				p.Glyphs(glyphs, x, y, black)
			})
		})
	}, 300, 140, 1)
	grown.Set(true)
	for frame, more := 0, true; more; frame++ {
		if frame > 60 {
			t.Fatal("the animation does not end")
		}
		more = step(tt)
		var shadow, stroke, fill []scene.Affine
		for _, op := range glyphOps(tt.scene()) {
			switch tt.scene().Glyphs[op.Start].Color {
			case sceneColor(red):
				shadow = append(shadow, op.Transform)
			case sceneColor(blue):
				stroke = append(stroke, op.Transform)
			case sceneColor(black):
				fill = append(fill, op.Transform)
			}
		}
		if len(shadow) != 1 || len(stroke) != 1 || len(fill) != 1 || shadow[0] != fill[0] || stroke[0] != fill[0] {
			t.Errorf("frame %d: the shadow drawn under %+v, the stroke under %+v, their glyphs under %+v", frame, shadow, stroke, fill)
		}
	}
}
