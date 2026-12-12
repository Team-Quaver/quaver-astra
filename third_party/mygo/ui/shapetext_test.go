package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// ShapeText lays a text out as a Text of the same style does, its letter
// spacing and font features with it: an app measuring a word to place it
// found it narrower than it painted.
func TestShapeTextAsTextLaysOut(t *testing.T) {
	st := style.Of(style.FontSize(20), style.LetterSpacing(6), style.FontFeatures("tnum"))
	var c *Context
	tt := NewTester(func() {
		c = Current()
		Column().Style(style.Align(style.Start)).Children(func() {
			Text("1111 wide").Label("text").Style(st)
		})
	}, 600, 100)
	r, _ := tt.Find("text")
	if w := c.ShapeText("1111 wide", st, 0).Width; w < r.W-1 || w > r.W+1 {
		t.Errorf("Context.ShapeText %v wide, the text %v", w, r.W)
	}
	plain := ShapeText("1111 wide", style.FontSize(20), 0).Width
	if w := ShapeText("1111 wide", st, 0).Width; w < plain+6*8 {
		t.Errorf("ShapeText %v wide letter-spaced, %v not", w, plain)
	}
}

// TestShapeTextCuts: ShapeText cuts text to its style's MaxLines
// or SingleLine with "…", as a text of that style is cut (#3107).
func TestShapeTextCuts(t *testing.T) {
	const str = "A long label that cannot fit in eighty DIPs"
	// Uncut, it takes more than two lines: how many depends on the
	// platform's font (3 on macOS, 4 with Linux's).
	whole := len(ShapeText(str, style.FontSize(12), 80).Lines)
	if whole <= 2 {
		t.Fatalf("uncut: %d lines; want more than 2", whole)
	}
	for _, c := range []struct {
		name  string
		st    style.Attr
		lines int
		cut   bool
	}{
		{"none", style.FontSize(12), whole, false},
		{"MaxLines(1)", style.Of(style.FontSize(12), style.MaxLines(1)), 1, true},
		{"MaxLines(2)", style.Of(style.FontSize(12), style.MaxLines(2)), 2, true},
		{"SingleLine", style.Of(style.FontSize(12), style.SingleLine(true)), 1, true},
		{"NoWrap", style.Of(style.FontSize(12), style.NoWrap(true)), 1, false},
	} {
		l := ShapeText(str, c.st, 80)
		if len(l.Lines) != c.lines || l.Truncated != c.cut {
			t.Errorf("%s: %d lines, truncated %v; want %d, %v", c.name, len(l.Lines), l.Truncated, c.lines, c.cut)
		}
	}
	// In a window too, ending in the style's Ellipsis.
	var l *text.Layout
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(40)).Draw(func(p *Painter, r Rect) {
			l = p.ShapeText(str, style.Of(style.MaxLines(1), style.Ellipsis("~")), 80)
		})
	}, 200, 100)
	tt.Frame()
	if l == nil {
		t.Fatal("the box did not draw")
	}
	if len(l.Lines) != 1 || !l.Truncated {
		t.Errorf("Painter.ShapeText: %d lines, truncated %v", len(l.Lines), l.Truncated)
	}
}
