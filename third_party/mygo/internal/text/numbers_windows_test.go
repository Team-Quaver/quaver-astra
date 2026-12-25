//go:build windows && (amd64 || arm64)

package text

import (
	"strings"
	"testing"
)

// Numbers put together are what DirectWrite shapes, in the system's fonts.
func TestDWriteNumbers(t *testing.T) {
	numbers := []string{"0", "7", "11", "1,234,567.89", "-42.5%", "+3.14", "$1,000", "1.1.1.1", "$-0.50", "%%", "--", "..", "1+1-1", "00000000000000000000000000000000", "12.345", "98765.4321"}
	styles := []Style{{Size: 11}, {Size: 13}, {Size: 13, Weight: 700}, {Size: 14, Italic: true}, {Size: 14, Family: "Consolas"}, {Size: 16, Family: "Arial"}, {Size: 15, Family: "Georgia"}, {Size: 13, Family: "Times New Roman"}, {Size: 13, Lang: "zh-Hans"}, {Size: 13, Lang: "en"}}
	s := newSystem()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.engine().(*dwrite)
	for _, style := range styles {
		for _, number := range numbers {
			text := []rune(number)
			e.resetScratch()
			lines := e.shapeASCII(text, style, nil, 0, false)
			if lines == nil {
				t.Fatalf("%q in %+v was not put together", number, style)
			}
			if !sameNumber(lines, e.shapeText(text, style, nil, 0, false, false)) {
				t.Errorf("%q in %+v put together is not what DirectWrite shapes", number, style)
			}
		}
	}
	for _, f := range e.ascii {
		if f.disagreed {
			t.Error("a font disagreed with DirectWrite")
		}
	}
}

// What is not printable ASCII, wraps, or takes more than its characters' glyphs
// is left to DirectWrite, and a font it disagrees with stays with it.
func TestDWriteNumbersLeftOut(t *testing.T) {
	s := newSystem()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.engine().(*dwrite)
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
	want := e.shapeText(text, style, nil, 0, false, false)
	wantX := want[0].runs[0].glyphs[1].X
	if e.shapeASCII(text, style, nil, 0, false) == nil {
		t.Fatal("42 was not put together")
	}
	family, custom := e.family(style.Family)
	f := e.ascii[formatKey{style.Family, family, custom, style.weight(), style.Italic, style.FontSize(), style.Lang}]
	f.pairs['4'-asciiFirst]['2'-asciiFirst].advance += 5
	e.resetScratch()
	got := e.shapeASCII(text, style, nil, 0, false)
	if !f.disagreed {
		t.Error("a number wrong by 5 did not count as a disagreement")
	}
	if x := got[0].runs[0].glyphs[1].X; x != wantX {
		t.Errorf("the second digit of a number that disagrees is at %v, DirectWrite puts it at %v", x, wantX)
	}
	e.resetScratch()
	if e.shapeASCII(text, style, nil, 0, false) != nil {
		t.Error("a font that disagreed still has numbers put together")
	}
}

// Short texts with spaces are put together too, as DirectWrite shapes them,
// but one ending with a space, which DirectWrite draws apart, is not.
func TestDWriteASCIISpaces(t *testing.T) {
	texts := []string{"Row 12", "Row 1234", "Hello world", "a b c d", " a", "a  b", "1094 requests, 3 errors", "#10200 Paid"}
	styles := []Style{{Size: 13}, {Size: 14, Weight: 700}, {Size: 14, Italic: true}, {Size: 14, Family: "Consolas"}, {Size: 16, Family: "Arial"}}
	s := newSystem()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.engine().(*dwrite)
	for _, style := range styles {
		for _, text := range texts {
			runes := []rune(text)
			e.resetScratch()
			lines := e.shapeASCII(runes, style, nil, 0, false)
			if lines == nil {
				t.Errorf("%q in %+v was not put together", text, style)
				continue
			}
			if !sameNumber(lines, e.shapeText(runes, style, nil, 0, false, false)) {
				t.Errorf("%q in %+v put together is not what DirectWrite shapes", text, style)
			}
		}
		for _, text := range []string{"a ", "Row 1 ", " "} {
			e.resetScratch()
			if e.shapeASCII([]rune(text), style, nil, 0, false) != nil {
				t.Errorf("%q in %+v ends with a space and was put together", text, style)
			}
		}
	}
	for _, f := range e.ascii {
		if f.disagreed {
			t.Error("a font disagreed with DirectWrite")
		}
	}
}

// Every character before and after a space, put together without the check
// that samples strings, is what DirectWrite shapes: the strings the check
// skips are drawn as they are put together.
func TestDWriteASCIIAroundSpaces(t *testing.T) {
	s := newSystem()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.engine().(*dwrite)
	for _, style := range []Style{{Size: 13}, {Size: 15, Family: "Calibri", Weight: 700}, {Size: 14, Family: "Georgia", Italic: true}} {
		f := &asciiFont{spaceApart: true}
		put := 0
		for c := asciiFirst + 1; c <= asciiLast; c++ {
			for d := asciiFirst + 1; d <= asciiLast; d++ {
				text := []rune{rune(c), ' ', rune(d)}
				e.resetScratch()
				one, ok := f.measure(text, style, 0, e.shapeOne)
				if !ok {
					continue
				}
				put++
				glyphs := make([]Glyph, len(text))
				f.put(text, glyphs)
				got := []shapedLine{{end: len(text), runs: []shapedRun{{font: one, end: len(text), glyphs: glyphs}}}}
				if !sameNumber(got, e.shapeText(text, style, nil, 0, false, false)) {
					t.Errorf("%q in %+v put together is not what DirectWrite shapes", string(text), style)
				}
			}
		}
		if put == 0 {
			t.Errorf("nothing with a space was put together in %+v", style)
		}
	}
}
