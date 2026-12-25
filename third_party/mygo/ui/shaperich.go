package ui

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// TextLayout is text laid out by ShapeText, ShapeRichText and
// ShapeRichTextWith, which Painter.Text, TextColored and TextSpans paint:
// a control that paints its own text keeps one in a field from draw to
// draw, shaping anew only when its text, style or width changes. Its
// fields are Runes, Lines (each with its box, baseline and glyphs), the
// Width of its longest line, its Height, and Truncated, set when the
// lines were cut. Layouts are cached and shared: read one, never change
// it.
//
// Its methods (go doc github.com/egoist/mygo/internal/text.Layout tells
// more), whose rectangles have the fields X, Y, W and H:
//
//	Caret(index) (x, y, h)              the caret before rune index: its x, its line's top and height
//	CaretAt(p) (x, y, h)                the caret at a TextCaretPosition, at the edge it says
//	CaretLine(p) int                    the line the caret at p shows on
//	LineAt(index) int                   the line holding rune index
//	IndexAt(x, y) int                   the rune index of the caret nearest (x, y)
//	PositionAt(x, y) TextCaretPosition  the caret nearest (x, y), with its edge
//	MoveCaret(p, direction)             the caret a grapheme left (negative) or right of p
//	PreviousBoundary(index) int         the grapheme boundary before rune index
//	NextBoundary(index) int             the grapheme boundary after rune index
//	Selection(start, end)               the rectangles of the runes from start to end
//	SelectionOn(start, end, on)         Selection, with the newline after the text when on
//	SelectionVisual(start, end, on)     SelectionOn, a rectangle per visual run of bidi text
//	AppendSelection(dst, start, end, on) SelectionVisual, appended to dst
//	SelectionRanges(a, b) []RuneRange   the ranges a selection between two carets holds
//	EnablePaddedCarets()                for MyGo's own layouts, not those ShapeText returns
type TextLayout = text.Layout

// The geometry of text laid out by ShapeText and ShapeRichText, for a
// control with text of its own (TextInputClient): offsets count runes.

// TextAffinity chooses which of a caret's two places an offset shows at,
// where bidirectional text or a wrapped line gives it two: TextDownstream
// at the edge of the text after it, TextUpstream at that of the text
// before it.
type TextAffinity = text.Affinity

const (
	TextDownstream = text.Downstream
	TextUpstream   = text.Upstream
)

// TextCaretPosition is a caret in a layout: an offset in runes and the
// edge it shows at. A layout's CaretAt paints it, PositionAt returns the
// one under a point, MoveCaret moves it a grapheme left (negative) or
// right (positive) as it shows, and SelectionRanges returns the ranges a
// selection from one to another holds, apart in mixed-direction text.
type TextCaretPosition = text.CaretPosition

// RuneRange is a range of runes of a layout, from Start to End.
type RuneRange = text.Range

// TextShape is how ShapeRichTextWith lays text out.
type TextShape struct {
	// Width wraps lines at it, in DIPs; zero only breaks at newlines.
	Width float32
	// Align aligns the lines within Width: Start (the default), Center or
	// End.
	Align style.Alignment
	// RTL lays the text out as in an element laid out right to left:
	// lines start at the right, and paragraphs without a strongly
	// directional character, as an empty one, read right to left. The
	// others read in the direction of their first strong character
	// either way.
	RTL bool
	// Justify stretches every line Width wraps to Width, but the last of
	// each paragraph, by widening the spaces between its words and the
	// room after Han characters and kana, as printed prose sets them.
	// Align places the last lines, and those with nothing to widen, as a
	// word broken across lines. The whitespace ending a line hangs past
	// Width.
	Justify bool
	// Indent moves the first line of the text this many DIPs in from the
	// side its paragraph starts at, the left or the right, and wraps it
	// that much narrower, as CSS's text-indent: a book indents its
	// paragraphs so. The lines after a newline are not indented.
	Indent float32
	// NoBreakWords breaks lines only between words: a word wider than
	// Width overflows it instead of breaking.
	NoBreakWords bool
	// Balance and Pretty wrap lines as s.Balance and s.Pretty do.
	Balance, Pretty bool
	// BreakAll breaks lines between any two graphemes, within words too, as
	// s.BreakAll does.
	BreakAll bool

	// trim and edges trim the layout's box, from the style's
	// s.TextBoxTrim and s.TextBoxEdge.
	trim  style.TextTrim
	edges style.TextEdges
}

// ShapeRichText lays spans out as ShapeText lays a string, wrapping at
// width (0 for none), each span in the font its Style gives over st's,
// with its inline objects and its baseline shift, for a control that
// paints rich text of its own: a rich text editor's paragraphs. Paint it
// with Painter.TextSpans, with its spans' colors and decorations, or
// Painter.TextColored, with colors by rune.
func ShapeRichText(spans []Span, st style.Attr, width float32) *TextLayout {
	return ShapeRichTextWith(spans, st, TextShape{Width: width})
}

// ShapeRichTextWith lays spans out as ShapeRichText does, as shape says:
// justified, indented, aligned, as the paragraphs of a book.
//
//	l := ui.ShapeRichTextWith(spans, s.Of(s.FontSize(17), s.LineHeight(1.5)),
//		ui.TextShape{Width: column, Justify: true, Indent: 17 * 1.2})
func ShapeRichTextWith(spans []Span, st style.Attr, shape TextShape) *TextLayout {
	look := resolved(st)
	ts := text.Style{Family: look.Font, Size: look.FontSize, Weight: int(look.FontWeight), Italic: look.Italic,
		LineHeight: look.LineHeight, LetterSpacing: look.LetterSpacing, Features: look.FontFeatures}
	if ts.Size == 0 {
		ts.Size = defaultFontSize()
	}
	shape.trim, shape.edges = look.TextBoxTrim, look.TextBoxEdge
	return shapeRich(text.Shared(), spans, ts, shape)
}

// shapeRich lays spans out in sys, over the text style ts, as shape says.
func shapeRich(sys *text.System, spans []Span, ts text.Style, shape TextShape) *text.Layout {
	var b strings.Builder
	var runs []text.Span
	end := 0
	for i := range spans {
		sp := &spans[i]
		b.WriteString(sp.Text)
		end += utf8.RuneCountInString(sp.Text)
		look := resolved(sp.Style)
		run := boxRun(spans, i, sp.run(&look, end))
		if k := len(runs) - 1; k >= 0 && (!run.Slice || run.OpenStart) && sameFont(runs[k], run) {
			runs[k].End = end
		} else {
			runs = append(runs, run)
		}
	}
	if shape.Justify {
		sys.UseJustify()
	}
	if shape.Pretty {
		sys.UsePretty()
	}
	if shape.BreakAll {
		sys.UseBreakAll()
	}
	p := text.Params{Text: b.String(), Style: ts, Width: shape.Width, KeepSpaces: true, RTL: shape.RTL,
		Justify: shape.Justify, Indent: shape.Indent, NoBreakWords: shape.NoBreakWords, Balance: shape.Balance, Pretty: shape.Pretty, BreakAll: shape.BreakAll}
	if textBoxTrim(&p, shape.trim, shape.edges) {
		useTextBoxTrim(sys)
	}
	if len(runs) > 1 || len(runs) == 1 && !sameFont(runs[0], text.Span{End: runs[0].End}) {
		p.Spans = text.EncodeSpans(runs)
	}
	switch {
	case shape.Align == style.Center:
		p.Align = text.Center
	case shape.Align == style.End && shape.RTL:
		p.Align = text.Left
	case shape.Align == style.End:
		p.Align = text.End
	case shape.RTL:
		p.Align = text.Right
	}
	return sys.Layout(p)
}
