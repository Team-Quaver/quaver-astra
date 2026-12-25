package ui

import (
	"math"
	"testing"

	"github.com/egoist/mygo/internal/text"

	"github.com/egoist/mygo/style"
)

// TestShapedLineHeight spaces the lines of shaped text as the style's
// LineHeight says, and the caret follows them, as for a Text (#807); a
// font's metrics are its own.
func TestShapedLineHeight(t *testing.T) {
	plain := style.FontSize(20)
	tall := style.Of(style.FontSize(20), style.LineHeight(2))
	if h := ShapeRichText([]Span{{Text: "a\nb"}}, tall, 0).Height; h < 79 || h > 81 {
		t.Errorf("two lines at 2x of 20 DIPs are %v tall, want 80", h)
	}
	h := ShapeText("a\nb", tall, 0).Height
	if ph := ShapeText("a\nb", plain, 0).Height; ph >= h {
		t.Errorf("the font's own lines (%v) are not shorter than 2x (%v)", ph, h)
	}
	l := ShapeText("a\nb", tall, 0)
	_, y0, _ := l.Caret(0)
	_, y2, _ := l.Caret(2)
	if y := y2 - y0; y < 39 || y > 41 {
		t.Errorf("the second line's caret is %v below the first, want 40", y)
	}
	m := (Font{Size: 20}).Metrics()
	if m.Ascent <= 0 || m.Descent <= 0 || m.Ascent+m.Descent+m.LineGap >= 40 {
		t.Errorf("a font's metrics %+v", m)
	}
	if m.XHeight <= 0 || m.XHeight >= m.CapHeight || m.CapHeight >= m.Ascent {
		t.Errorf("a font's x-height and cap height are not 0 < x < cap < ascent: %+v", m)
	}
	// About twice as high at twice the size: optical sizes (SF Pro's,
	// Inter's) may change the font's proportions a little.
	if m2 := (Font{Size: 40}).Metrics(); math.Abs(float64(m2.CapHeight/m.CapHeight-2)) > 0.1 {
		t.Errorf("the cap height at 40 is %v, at 20 %v: want about twice", m2.CapHeight, m.CapHeight)
	}
}

// TestTextLayoutLines gives the lines of a layout, in runes, as a
// paginating reader asks where a page ends.
func TestTextLayoutLines(t *testing.T) {
	l := ShapeText("😀 one two three four five six seven\nend", style.FontSize(16), 120)
	lines := l.Lines
	if len(lines) < 3 {
		t.Fatalf("%d lines", len(lines))
	}
	// 😀 and 34 runes, a newline, then "end" from 36 to 39.
	if last := lines[len(lines)-1]; lines[0].Start != 0 || last.End != 39 || last.Start != 36 {
		t.Errorf("the lines from %d, the last %d to %d", lines[0].Start, last.Start, last.End)
	}
	for i, line := range lines {
		if i > 0 && lines[i-1].End != line.Start && lines[i-1].End+1 != line.Start {
			t.Errorf("line %d starts at %d, after one ending at %d", i, line.Start, lines[i-1].End)
		}
		if line.Baseline <= line.Y || line.Baseline >= line.Y+line.Height || line.Ascent <= 0 || line.Descent <= 0 {
			t.Errorf("line %d: %+v", i, line)
		}
		// The caret at the line's start is on it.
		if _, y, _ := l.Caret(line.Start); y != line.Y {
			t.Errorf("line %d at %v, its first caret at %v", i, line.Y, y)
		}
	}
	if last := lines[len(lines)-1]; last.Y+last.Height != l.Height {
		t.Errorf("the last line ends at %v of %v", last.Y+last.Height, l.Height)
	}
}

// TestBaselineShiftObjects raises an object with its span.
func TestBaselineShiftObjects(t *testing.T) {
	spans := []Span{{Text: "a"}, {Text: "￼", ObjectWidth: 8, ObjectHeight: 8, Style: style.BaselineShift(6)}}
	l := ShapeRichText(spans, style.FontSize(16), 0)
	line := l.Lines[0]
	var objects []float32
	for _, g := range line.Glyphs {
		if g.Object {
			objects = append(objects, g.Y)
		}
	}
	// The object stands on the baseline its span is raised to.
	if len(objects) != 1 || objects[0] != line.Baseline-6 {
		t.Errorf("objects on %v, on a baseline at %v", objects, line.Baseline)
	}
}

// objectGlyphs returns the inline objects of l: their rune, their line
// and their glyph, which stands on its baseline (Y).
func objectGlyphs(l *text.Layout) (out []struct {
	line int
	g    text.Glyph
}) {
	for i, line := range l.Lines {
		for _, g := range line.Glyphs {
			if g.Object {
				out = append(out, struct {
					line int
					g    text.Glyph
				}{i, g})
			}
		}
	}
	return out
}

// TestTextObjects lays out an inline object between words: it takes its
// width in the line, stands its height on the baseline, and lines break
// around it.
func TestTextObjects(t *testing.T) {
	font := style.FontSize(14)
	plain := ShapeRichText([]Span{{Text: "ab"}}, font, 0)
	l := ShapeRichText([]Span{{Text: "a"}, {Text: "￼", ObjectWidth: 40, ObjectHeight: 50}, {Text: "b"}}, font, 0)
	if l.Width < plain.Width+39 || l.Width > plain.Width+41 {
		t.Errorf("width %v, want %v and the object's 40", l.Width, plain.Width)
	}
	if l.Height < 50 || l.Height <= plain.Height {
		t.Errorf("height %v: the line does not hold the object", l.Height)
	}
	objects := objectGlyphs(l)
	if len(objects) != 1 || objects[0].g.Cluster != 1 {
		t.Fatalf("objects %+v", objects)
	}
	g := objects[0].g
	if g.Advance < 39 || g.Advance > 41 || g.X <= 0 || g.Y-50 < 0 {
		t.Errorf("object glyph %+v", g)
	}
	// The caret after it is past its box.
	if x, _, _ := l.Caret(2); x < g.X+g.Advance-1 {
		t.Errorf("caret after the object at %v, glyph %+v", x, g)
	}
	// Narrow, the line breaks around it rather than overflowing.
	narrow := ShapeRichText([]Span{{Text: "words words "}, {Text: "￼", ObjectWidth: 60, ObjectHeight: 20}, {Text: " more"}}, font, 90)
	if narrow.Height < 2*20 {
		t.Errorf("narrow height %v: no line broke at the object", narrow.Height)
	}
}

// TestTextObjectDescent lays out inline objects reaching below the
// baseline: the line makes room for their descent, and without one the
// layout is as before.
func TestTextObjectDescent(t *testing.T) {
	font := style.FontSize(14)
	obj := func(d float32) []Span {
		return []Span{{Text: "a"}, {Text: "￼", ObjectWidth: 30, ObjectHeight: 8, ObjectDescent: d}, {Text: "b"}}
	}
	zero := ShapeRichText(obj(0), font, 0)
	before := ShapeRichText([]Span{{Text: "a"}, {Text: "￼", ObjectWidth: 30, ObjectHeight: 8}, {Text: "b"}}, font, 0)
	if zero.Width != before.Width || zero.Height != before.Height {
		t.Errorf("zero descent %vx%v, without one %vx%v", zero.Width, zero.Height, before.Width, before.Height)
	}
	deep := ShapeRichText(obj(40), font, 0)
	if deep.Width != zero.Width || deep.Height < zero.Height+30 {
		t.Errorf("with a descent of 40: %vx%v, without %vx%v", deep.Width, deep.Height, zero.Width, zero.Height)
	}
	// The object stands on the baseline its text stands on, and its
	// descent fits in the line.
	g, line := objectGlyphs(deep)[0].g, deep.Lines[0]
	if g.Y != line.Baseline {
		t.Errorf("object on %v, the text's baseline at %v", g.Y, line.Baseline)
	}
	if g.Y-8 < 0 || g.Y+40 > deep.Height+0.01 {
		t.Errorf("object from %v to %v out of the text, %v high", g.Y-8, g.Y+40, deep.Height)
	}
	// Wrapped, the second line holds the deep object below the first.
	narrow := ShapeRichText([]Span{{Text: "words words words "}, {Text: "￼", ObjectWidth: 30, ObjectHeight: 8, ObjectDescent: 40}, {Text: " more"}}, font, 100)
	no := objectGlyphs(narrow)[0]
	if first := narrow.Lines[0]; no.line == 0 || no.g.Y-8 < first.Y+first.Height {
		t.Errorf("object on line %d at %v, the first line %+v", no.line, no.g.Y, first)
	}
	if no.g.Y+40 > narrow.Height+0.01 || narrow.Height < 48 {
		t.Errorf("object down to %v, text %v high", no.g.Y+40, narrow.Height)
	}
}
