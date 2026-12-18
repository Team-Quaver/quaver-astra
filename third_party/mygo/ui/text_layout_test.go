package ui_test

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestTextLayoutAlias checks that callers outside package ui can name the
// layout type returned by ShapeText and ShapeRichText and pass a retained
// value back to Painter.
func TestTextLayoutAlias(t *testing.T) {
	type cache struct {
		plain *ui.TextLayout
		rich  *ui.TextLayout
		with  *ui.TextLayout
	}
	st := style.FontSize(14)
	spans := []ui.Span{{Text: "hello"}}
	c := cache{
		plain: ui.ShapeText("hello", st, 0),
		rich:  ui.ShapeRichText(spans, st, 0),
		with:  ui.ShapeRichTextWith(spans, st, ui.TextShape{Width: 120}),
	}
	if c.plain == nil || c.rich == nil || c.with == nil {
		t.Fatal("shaped layouts should not be nil")
	}
	if c.plain.Width <= 0 || c.rich.Width <= 0 || c.with.Width <= 0 {
		t.Errorf("unexpected layout widths: plain=%v rich=%v with=%v", c.plain.Width, c.rich.Width, c.with.Width)
	}
	_ = func(p *ui.Painter) {
		p.Text(c.plain, 0, 0, style.RGB(0, 0, 0))
		p.TextColored(c.rich, 0, 0, style.RGB(0, 0, 0), nil)
		p.TextSpans(c.with, spans, 0, 0, style.RGB(0, 0, 0))
	}
}
