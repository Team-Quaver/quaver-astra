package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// fixedTester is a Tester laying text out without fonts (text.NewFixed):
// its font 20 DIPs high has an ascent of 16 and a descent of 4, an
// estimated cap height of 14, and in lines 30 high, its baseline 21 below
// a line's top.
func fixedTester(view func()) *Tester {
	return newTesterWith(func(h *testHost) { h.text = text.NewFixed() }, view, 400, 300)
}

var trimText = style.Of(style.FontSize(20), style.FixedLineHeight(30))

// TestTextBoxTrim trims a text's box to the top of its capitals and its
// baseline, so that its padding is the room around them: its element is
// that much shorter, and its glyphs stay where its baseline is.
func TestTextBoxTrim(t *testing.T) {
	var plain, trimmed, inherited, parentTrim, edgeOnly Element
	tt := fixedTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			plain = Text("Hi").Style(trimText)
			trimmed = Text("Hi").Style(trimText, style.TextBoxTrim(style.TrimBoth), style.TextBoxEdge(style.EdgeCap, style.EdgeAlphabetic))
			// TextBoxEdge is inherited.
			Box().Style(style.TextBoxEdge(style.EdgeCap, style.EdgeAlphabetic)).Children(func() {
				inherited = Text("Hi").Style(trimText, style.TextBoxTrim(style.TrimBoth))
			})
			// TextBoxTrim isn't.
			Box().Style(style.TextBoxTrim(style.TrimBoth), style.TextBoxEdge(style.EdgeCap, style.EdgeAlphabetic)).Children(func() {
				parentTrim = Text("Hi").Style(trimText)
			})
			// Edges without a trim trim nothing.
			edgeOnly = Text("Hi").Style(trimText, style.TextBoxEdge(style.EdgeCap, style.EdgeAlphabetic))
		})
	})
	tt.Frame()
	for _, tc := range []struct {
		name string
		el   Element
		h    float32
	}{{"plain", plain, 30}, {"trimmed", trimmed, 14}, {"inherited edges", inherited, 14}, {"a parent's trim", parentTrim, 30}, {"edges alone", edgeOnly, 30}} {
		if h := tc.el.Bounds().H; h != tc.h {
			t.Errorf("%s: %v high, want %v", tc.name, h, tc.h)
		}
	}
}

// TestTextBoxTrimBaseline lines a trimmed text up with an untrimmed one
// by their baselines, as s.Baseline aligns them: the trimmed one's box
// starts 7 DIPs lower, as the top of its capitals.
func TestTextBoxTrimBaseline(t *testing.T) {
	var plain, trimmed Element
	tt := fixedTester(func() {
		Row().Style(style.Align(style.Baseline)).Children(func() {
			plain = Text("Hi").Style(trimText)
			trimmed = Text("Hi").Style(trimText, style.TextBoxTrim(style.TrimBoth), style.TextBoxEdge(style.EdgeCap, style.EdgeAlphabetic))
		})
	})
	tt.Frame()
	if p, q := plain.Bounds(), trimmed.Bounds(); q.Y-p.Y != 7 {
		t.Errorf("the trimmed text at %v, the plain one at %v: want 7 lower", q.Y, p.Y)
	}
}

// TestTextBoxTrimChanges lays a text out again as its trim changes.
func TestTextBoxTrimChanges(t *testing.T) {
	var el Element
	trim := NewSignal(style.TrimNone)
	tt := fixedTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			el = Text("Hi").Style(trimText, style.TextBoxTrim(trim), style.TextBoxEdge(style.EdgeCap, style.EdgeAlphabetic))
		})
	})
	tt.Frame()
	for _, tc := range []struct {
		trim style.TextTrim
		h    float32
	}{{style.TrimNone, 30}, {style.TrimStart, 23}, {style.TrimEnd, 21}, {style.TrimBoth, 14}, {style.TrimNone, 30}} {
		trim.Set(tc.trim)
		tt.Frame()
		if h := el.Bounds().H; h != tc.h {
			t.Errorf("trimmed %v: %v high, want %v", tc.trim, h, tc.h)
		}
	}
}

// TestShapeTextTrim trims the box of text shaped to paint as a text of
// its style is.
func TestShapeTextTrim(t *testing.T) {
	trim := style.Of(style.TextBoxTrim(style.TrimBoth), style.TextBoxEdge(style.EdgeText))
	plain := ShapeText("Hi", style.Of(style.FontSize(20), style.FixedLineHeight(40)), 0)
	l := ShapeText("Hi", style.Of(style.FontSize(20), style.FixedLineHeight(40), trim), 0)
	if plain.Height != 40 || l.Height != plain.Lines[0].Ascent+plain.Lines[0].Descent {
		t.Errorf("shaped %v high untrimmed, %v trimmed to its font's ascent and descent %v and %v",
			plain.Height, l.Height, plain.Lines[0].Ascent, plain.Lines[0].Descent)
	}
	rich := ShapeRichText([]Span{{Text: "Hi"}}, style.Of(style.FontSize(20), style.LineHeight(2), trim), 0)
	if rich.Height != l.Height {
		t.Errorf("rich text shaped %v high trimmed, want %v", rich.Height, l.Height)
	}
}
