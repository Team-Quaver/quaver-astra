package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestPainterRichTextDecorations paints spans in a Draw with what a
// RichText paints of them, as Painter.RichText did before 1.0: a padded
// background under the run, its shadow and stroke under its glyphs, its
// underline and strikethrough over them, each in the color asked.
func TestPainterRichTextDecorations(t *testing.T) {
	bg, ink, line, strike := style.RGB(0, 0, 250), style.RGB(10, 0, 0), style.RGB(250, 0, 0), style.RGB(0, 250, 0)
	shadow, stroke := style.RGB(0, 120, 0), style.RGB(0, 0, 120)
	spans := []Span{
		{Text: "chip", Style: style.Of(style.Background(bg), style.Padding(0, 4), style.Radius(4))},
		{Text: " "},
		{Text: "under", Style: style.Of(style.Underline(true), style.DecorationColor(line), style.TextColor(ink))},
		{Text: " "},
		{Text: "struck", Style: style.Of(style.Strikethrough(true), style.DecorationColor(strike))},
		{Text: " "},
		{Text: "glow", Style: style.Of(TextShadow(1, 2, 2, shadow), TextStroke(1, stroke))},
	}
	var w, h float32
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(100)).Draw(func(p *Painter, r Rect) {
			w, h = p.RichText(r.X+10, r.Y+10, 0, spans...)
		})
	}, 400, 100)
	if l := ShapeRichText(spans, style.Attr{}, 0); w != l.Width || h != l.Height || w <= 0 {
		t.Errorf("painted %v×%v, laid out %v×%v", w, h, l.Width, l.Height)
	}
	if n := len(fillsIn(tt, bg)); n != 1 {
		t.Errorf("%d backgrounds, want the chip's", n)
	} else if f := fillsIn(tt, bg)[0]; f.Radii[0] == 0 {
		t.Errorf("the chip's background is square, want rounded")
	}
	if n := len(fillsIn(tt, line)); n != 1 {
		t.Errorf("%d underlines, want 1", n)
	}
	if n := len(fillsIn(tt, strike)); n != 1 {
		t.Errorf("%d strikethroughs, want 1", n)
	}
	if n := len(glyphsIn(tt, ink)); n != 5 {
		t.Errorf("%d glyphs in the run's color, want 5", n)
	}
	if n := len(glyphsIn(tt, shadow)); n != 4 {
		t.Errorf("%d glyph shadows, want 4", n)
	}
	if n := len(glyphsIn(tt, stroke)); n != 4 {
		t.Errorf("%d glyph strokes, want 4", n)
	}
}

// TestPainterRichTextSmallerThanTheTheme: spans that all set their size
// measure as tall as their own text, whatever the theme's font size, so a
// small letter drawn with no element sits where its size puts it, not on
// the theme's baseline. A span leaving its size to the theme keeps the
// theme's line, and a faded span color draws nothing.
func TestPainterRichTextSmallerThanTheTheme(t *testing.T) {
	var small, theme, mixed, font float32
	faded := style.RGB(255, 0, 0).Alpha(0)
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(40), style.Background(style.RGB(255, 255, 255))).Draw(func(p *Painter, r Rect) {
			_, small = p.RichText(0, 0, 0, Span{Text: "T", Style: style.Of(style.FontSize(9), style.FontWeight(700), style.TextColor(faded))})
			_, theme = p.RichText(0, 0, 0, Span{Text: "T", Style: style.TextColor(faded)})
			_, mixed = p.RichText(0, 0, 0, Span{Text: "T", Style: style.Of(style.FontSize(9), style.TextColor(faded))}, Span{Text: "x", Style: style.TextColor(faded)})
			_, font = p.RichText(0, 0, 0, Span{Text: "T", Style: style.Of(style.FontSize(9), style.Font("Menlo"), style.TextColor(faded))},
				Span{Text: "x", Style: style.Of(style.FontSize(12), style.TextColor(faded))})
		})
	}, 100, 40)
	if small <= 0 || small >= theme*0.85 {
		t.Errorf("a letter of 9 measures %v high, the theme's %v", small, theme)
	}
	if mixed != theme {
		t.Errorf("with a span of the theme's size: %v high, the theme's %v", mixed, theme)
	}
	if font <= small {
		t.Errorf("a 12 span measures %v, no taller than a 9 one's %v", font, small)
	}
	img := tt.Image()
	for y := range 40 {
		for x := range 100 {
			if c := img.RGBAAt(x, y); c.R < 250 || c.G < 250 || c.B < 250 {
				t.Fatalf("at (%d, %d): %v, drawn faded to nothing", x, y, c)
			}
		}
	}
}
