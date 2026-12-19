package ui

import (
	"math"
	"testing"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// shapedWidth returns the width the text system lays element el's text
// out at, on one line, with nothing to wrap at.
func shapedWidth(tt *Tester, el Element) float32 {
	id := el.node()
	p, _ := tt.e.textParams(id, inf)
	return tt.e.text.Layout(p).Width
}

// A text is as wide as its shaped layout, to the fraction of a DIP, as
// the platform's own text measures it: not rounded up to a whole DIP.
// What follows it in a row starts where it ends.
func TestTextIsAsWideAsShaped(t *testing.T) {
	var texts, after []Element
	add := func(el Element) {
		texts = append(texts, el)
		after = append(after, Text("|"))
	}
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Row().Children(func() { add(Text("Hello world")) })
			Row().Children(func() { add(Text("Settings").Style(style.FontWeight(style.Bold))) })
			Row().Children(func() { add(Text("Item 1").Style(style.LetterSpacing(0.37))) })
			Row().Children(func() { add(Text("Medium").Style(style.FontSize(13.3))) })
			Row().Children(func() { add(Text("Apple").Style(style.Padding(3.3))) })
		})
	}, 400, 300)
	tt.Frame()
	fractional := false
	for i, el := range texts {
		want := shapedWidth(tt, el)
		if want != float32(math.Trunc(float64(want))) {
			fractional = true
		}
		b := el.LayoutBounds()
		pad := float32(0)
		if i == len(texts)-1 {
			pad = 2 * 3.3
		}
		if got := b.W - pad; math.Abs(float64(got-want)) > 1e-4 {
			t.Errorf("text %d is %v wide, shaped %v", i, got, want)
		}
		if next := after[i].LayoutBounds(); math.Abs(float64(next.X-(b.X+b.W))) > 1e-4 {
			t.Errorf("what follows text %d starts at %v, the text ends at %v", i, next.X, b.X+b.W)
		}
	}
	if !fractional {
		t.Log("every text shaped to a whole width: the test shows nothing in this font")
	}
}

// A text a row shrinks stops at its widest word, as wide as that word
// shapes, not rounded up to a whole DIP.
func TestTextShrinksToShapedWidestWord(t *testing.T) {
	var prose Element
	tt := NewTester(func() {
		Row().Style(style.Width(s(10)), style.Align(style.Start)).Children(func() {
			prose = Text("Unbreakable words")
		})
	}, 400, 300)
	tt.Frame()
	p, _ := tt.e.textParams(prose.node(), 0.01)
	p.NoBreakWords = true
	want := tt.e.text.Layout(p).Width
	if got := prose.LayoutBounds().W; math.Abs(float64(got-want)) > 1e-4 {
		t.Errorf("the text shrank to %v, its widest word shapes %v wide", got, want)
	}
}

func TestWidestPlainASCIIMatchesEngine(t *testing.T) {
	samples := []string{
		"Open",
		"Row 0",
		"Row 2999",
		"Unbreakable words",
		"1094 requests, 3 errors",
		"Hello, World!",
		"don't stop (now)",
		"AVATAR Type To",
	}
	styles := []text.Style{
		{Size: 13},
		{Size: 14, Weight: 600},
		{Size: 12, Italic: true},
		{Size: 14, Family: "Menlo"},
	}
	tt := NewTester(func() { Text("") }, 200, 100)
	for _, st := range styles {
		for _, sample := range samples {
			l := tt.e.text.Layout(text.Params{Text: sample, Style: st})
			got, ok := widestPlainASCII(l)
			if !ok {
				continue
			}
			want := tt.e.text.Layout(text.Params{Text: sample, Style: st, Width: 0.01, NoBreakWords: true}).Width
			if math.Abs(float64(got-want)) > 1e-3 {
				t.Errorf("%q in %+v: widestPlainASCII=%v, engine=%v", sample, st, got, want)
			}
		}
	}
}

