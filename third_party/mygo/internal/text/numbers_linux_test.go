//go:build linux && !android && (amd64 || arm64 || loong64)

package text

import (
	"strings"
	"testing"
)

// Numbers and short ASCII strings put together match what Pango shapes.
func TestPangoNumbers(t *testing.T) {
	numbers := []string{"0", "7", "11", "1,234,567.89", "-42.5%", "+3.14", "$1,000", "1.1.1.1", "$-0.50", "%%", "--", "..", "1+1-1", "00000000000000000000000000000000", "12.345", "98765.4321", "Olivia Schmidt", "#10200", "08:00"}
	styles := []Style{{Size: 11}, {Size: 13}, {Size: 13, Weight: 700}, {Size: 14, Italic: true}, {Size: 14, Family: "monospace"}, {Size: 16, Family: "sans-serif"}, {Size: 15, Family: "serif"}, {Size: 13, Lang: "zh-Hans"}, {Size: 13, Lang: "en"}}
	s := newSystem()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.engine().(*pangoEngine)
	put := 0
	for _, style := range styles {
		for _, number := range numbers {
			text := []rune(number)
			e.resetScratch()
			lines := e.shapeASCII(text, style, nil, 0, false)
			if lines == nil {
				continue // fonts with GPOS xOffset on a pair (e.g. "11" in Inter) are left to Pango
			}
			put++
			if !sameNumber(lines, e.layoutLines(text, style, nil, 0, false, false, nil)) {
				t.Errorf("%q in %+v put together is not what Pango shapes", number, style)
			}
		}
	}
	if put < len(styles)*len(numbers)*3/4 {
		t.Errorf("only %d of %d strings put together by shapeASCII", put, len(styles)*len(numbers))
	}
	for k, f := range e.ascii {
		if f.disagreed && k.family != "monospace" {
			// Programming monospace fonts (e.g. JetBrains Mono) may substitute
			// contextual alternates such as centered ':' between digits ("08:00").
			t.Errorf("font %+v disagreed with Pango", k)
		}
	}
}

// What is not printable ASCII, wraps, or takes more than its characters' glyphs
// is left to Pango, and a font it disagrees with stays with it.
func TestPangoNumbersLeftOut(t *testing.T) {
	s := newSystem()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.engine().(*pangoEngine)
	style := Style{Size: 13}
	for _, c := range []struct {
		text  string
		style Style
		spans []Span
		width float32
		rtl   bool
	}{
		{text: "café", style: style},
		{text: "12\t30", style: style},
		{text: "١٢٣", style: style},
		{text: "123", style: style, rtl: true},
		{text: "123", style: style, spans: []Span{{End: 1, Weight: 700}}},
		{text: "123", style: Style{Size: 13, LetterSpacing: 1}},
		{text: "123", style: Style{Size: 13, Features: "tnum"}},
		{text: "123", style: Style{Size: 13, Lang: "tr"}},
		{text: "123456", style: style, width: 5},
		{text: strings.Repeat("1", maxASCII+1), style: style},
	} {
		e.resetScratch()
		if e.shapeASCII([]rune(c.text), c.style, c.spans, c.width, c.rtl) != nil {
			t.Errorf("%q in %+v (width %v, RTL %v) was put together", c.text, c.style, c.width, c.rtl)
		}
	}

	text := []rune("42")
	e.resetScratch()
	want := e.layoutLines(text, style, nil, 0, false, false, nil)
	wantX := want[0].runs[0].glyphs[1].X
	if e.shapeASCII(text, style, nil, 0, false) == nil {
		t.Fatal("42 was not put together")
	}
	f := e.ascii[styleKey(style)]
	f.pairs['4'-asciiFirst]['2'-asciiFirst].advance += 5
	e.resetScratch()
	got := e.shapeASCII(text, style, nil, 0, false)
	if !f.disagreed {
		t.Error("a number wrong by 5 did not count as a disagreement")
	}
	if x := got[0].runs[0].glyphs[1].X; x != wantX {
		t.Errorf("the second digit of a number that disagrees is at %v, Pango puts it at %v", x, wantX)
	}
	e.resetScratch()
	if e.shapeASCII(text, style, nil, 0, false) != nil {
		t.Error("a font that disagreed still has numbers put together")
	}
}
