package ui

import (
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// RichText paints spans as a RichText shows them, with its top-left
// corner at (x, y), wrapping lines at width DIPs (none for 0), and returns
// the size they take. What the spans leave unset takes the theme's Font,
// FontSize and the Text color:
//
//	l := ui.ShapeRichText(label, nil, 0)
//	p.RichText(r.X+(r.W-l.Width)/2, r.Y, 0, label...)
func (p *Painter) RichText(x, y, width float32, spans ...Span) (w, h float32) {
	var st style.Attr
	if t := p.Theme(); t.Font != "" {
		st = style.Of(style.Font(t.Font), style.FontSize(t.FontSize))
	} else if t.FontSize > 0 {
		st = style.FontSize(t.FontSize)
	}
	l := ShapeRichText(spans, st, width)
	p.TextSpans(l, spans, x, y, style.Palette.Text)
	return l.Width, l.Height
}

// TextSpans paints l, laid out from spans by ShapeRichText or
// ShapeRichTextWith, at (x, y), each span as a RichText paints its runs:
// its background, padded and rounded as its Style says, the shadows and
// strokes of its glyphs, the glyphs in its TextColor, or in c where it
// sets none, and its underline and strikethrough, wavy or dotted, in its
// DecorationColor.
func (p *Painter) TextSpans(l *text.Layout, spans []Span, x, y float32, c style.Color) {
	tn, _ := p.e.spanPaint.(*textNode)
	if tn == nil {
		tn = &textNode{e: p.e, hover: -1, press: -1, fl: -1}
		p.e.spanPaint = tn
	}
	tn.looks = tn.looks[:0]
	for i := range spans {
		tn.looks = append(tn.looks, cstyle{})
		p.e.styles.decodeConst(&tn.looks[i], spans[i].Style)
	}
	tn.spans = spans
	tn.shadows, tn.strokes = tn.runLooks()
	ts := textStyle{color: c}
	tn.paintAll(p, l, x, y, &ts)
	// Nothing of the app's is kept past the call.
	clear(tn.looks)
	tn.spans = nil
}
