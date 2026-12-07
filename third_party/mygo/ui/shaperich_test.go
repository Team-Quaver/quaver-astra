package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// ShapeRichTextWith justifies the lines Width wraps, but the last,
// indents the first, and keeps whole words with NoBreakWords.
func TestTextShapeParagraph(t *testing.T) {
	spans := []Span{{Text: "Call me Ishmael. Some years ago, never mind how long precisely, having little or no money in my purse."}}
	l := ShapeRichTextWith(spans, style.FontSize(16), TextShape{Width: 240, Justify: true, Indent: 32})
	lines := l.Lines
	if len(lines) < 3 || lines[0].X != 32 {
		t.Fatalf("%d lines, the first at %v", len(lines), lines[0].X)
	}
	for i, line := range lines[:len(lines)-1] {
		// Spaces ending a line hang past the width, as the layout keeps them.
		if right := line.X + line.Width; right < 239.99 {
			t.Errorf("line %d ends at %v", i, right)
		}
	}
	if last := lines[len(lines)-1]; last.X != 0 || last.Width >= 239 {
		t.Errorf("the last line %v wide at %v", last.Width, last.X)
	}
	long := []Span{{Text: "Supercalifragilistic word"}}
	if l := ShapeRichTextWith(long, style.FontSize(16), TextShape{Width: 40, NoBreakWords: true}); len(l.Lines) != 2 {
		t.Errorf("whole words in %d lines", len(l.Lines))
	}
	// Centered, and right to left at the right.
	short := []Span{{Text: "short"}}
	c := ShapeRichTextWith(short, style.FontSize(16), TextShape{Width: 240, Align: style.Center})
	r := ShapeRichTextWith(short, style.FontSize(16), TextShape{Width: 240, RTL: true})
	w := c.Lines[0].Width
	if x := c.Lines[0].X; x < (240-w)/2-1 || x > (240-w)/2+1 {
		t.Errorf("centered at %v, %v wide", x, w)
	}
	if x := r.Lines[0].X; x < 240-w-1 {
		t.Errorf("right to left at %v, %v wide", x, w)
	}
}

// Spans shape in their own fonts, and a span's object stands raised by
// its BaselineShift.
func TestShapeRichTextSpans(t *testing.T) {
	plain := ShapeRichText([]Span{{Text: "ab"}}, style.FontSize(16), 0)
	big := ShapeRichText([]Span{{Text: "a"}, {Text: "b", Style: style.FontSize(32)}}, style.FontSize(16), 0)
	if big.Lines[0].Height <= plain.Lines[0].Height || big.Width <= plain.Width {
		t.Errorf("a span of 32 DIPs: %v×%v, plain %v×%v", big.Width, big.Lines[0].Height, plain.Width, plain.Lines[0].Height)
	}
	l := ShapeRichText([]Span{{Text: "a"}, {Text: "￼", ObjectWidth: 8, ObjectHeight: 8, Style: style.BaselineShift(6)}}, style.FontSize(16), 0)
	line := l.Lines[0]
	found := false
	for _, g := range line.Glyphs {
		if g.Object {
			found = true
			if g.X < 0 || line.Baseline-g.Y != 6 {
				t.Errorf("the object at %v, %v, the baseline at %v", g.X, g.Y, line.Baseline)
			}
		}
	}
	if !found {
		t.Error("no inline object")
	}
}

// A caret moves a grapheme at a time as the text shows, and a selection
// across mixed-direction text holds the ranges between its ends.
func TestTextCaretHelpers(t *testing.T) {
	l := ShapeRichText([]Span{{Text: "abc"}}, style.FontSize(16), 0)
	p := TextCaretPosition{Index: 0, Affinity: TextDownstream}
	p = l.MoveCaret(p, 1)
	p = l.MoveCaret(p, 1)
	if p.Index != 2 {
		t.Fatalf("two to the right, the caret is at %d", p.Index)
	}
	x0, _, _ := l.CaretAt(TextCaretPosition{})
	x2, _, h := l.CaretAt(p)
	if x2 <= x0 || h <= 0 {
		t.Errorf("caret at %v (from %v), %v high", x2, x0, h)
	}
	if q := l.PositionAt(x2, h/2); q.Index != 2 {
		t.Errorf("at the caret's x, the position is %+v", q)
	}
	ranges := l.SelectionRanges(TextCaretPosition{}, p)
	if len(ranges) != 1 || ranges[0] != (RuneRange{Start: 0, End: 2}) {
		t.Errorf("selection ranges %v", ranges)
	}
	bidi := ShapeRichText([]Span{{Text: "ab אבג cd"}}, style.FontSize(16), 0)
	a := bidi.PositionAt(0, 4)
	b := bidi.MoveCaret(bidi.MoveCaret(bidi.MoveCaret(bidi.MoveCaret(a, 1), 1), 1), 1)
	if got := bidi.SelectionRanges(a, b); len(got) < 2 {
		t.Errorf("into right-to-left text, the selection holds %v", got)
	}
}
