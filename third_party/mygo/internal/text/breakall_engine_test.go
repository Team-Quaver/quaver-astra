//go:build !js

package text

import (
	"slices"
	"strings"
	"testing"
	"unicode"
)

// TestBreakAllEngine breaks text of many scripts between any graphemes
// with the platform's own engine (Core Text, DirectWrite, Pango) at every
// width from one DIP to the whole line, and checks what holds whatever
// the fonts: lines follow each other, each ends between graphemes, holds
// what fits its width but a grapheme wider than it alone, and takes as
// much as fits; the caret stops at every grapheme of a line, inside its
// box, and hit testing there finds it again, at the end of a line too.
func TestBreakAllEngine(t *testing.T) {
	s := newSystem()
	s.UseBreakAll()
	samples := []struct {
		name, text string
		// greedy checks that a line takes as much as fits, where the
		// letters do not change their shapes with their neighbors.
		greedy bool
	}{
		{"latin", "ab cdef ghijklmnop qrstuvwxyz", true},
		{"json", `{"id":"0f8c2b1e-9a7d-4c3e","path":"/usr/local/lib/libfoo.so"}`, true},
		{"cjk", "中文排版测试，标点符号。日本語のテキストです。한국어 텍스트", true},
		{"emoji", "👩‍👩‍👧👨‍💻🏳️‍🌈x🇯🇵👍🏽éạ̈ 1️⃣", false},
		{"ligatures", "office affirm efficient fluffy", false},
		{"arabic", "مرحبا بالعالم هذا نص عربي", false},
		{"devanagari", "नमस्ते दुनिया क्षत्रिय", false},
		{"bidi", "abc שלום def עולם ghi", false},
		{"tabs", "a\tbcdef\tghij klm", false},
	}
	for _, sample := range samples {
		t.Run(sample.name, func(t *testing.T) {
			runes := []rune(sample.text)
			var b Boundaries
			b.Reset(runes)
			bounds := b.GraphemeOffsets()
			style := Style{Size: 16}
			if sample.name == "ligatures" {
				style.Family = "serif"
			}
			whole := s.Layout(Params{Text: sample.text, Style: style})
			full := whole.Width
			for w := float32(1); w <= full+8; w += 3 {
				l := s.Layout(Params{Text: sample.text, Style: style, Width: w, BreakAll: true})
				checkBreakAll(t, s, l, runes, bounds, style, w, sample.greedy)
				if t.Failed() {
					t.Fatalf("at width %v: lines %q", w, layoutLines(l))
				}
				// Lines wrapped at words keep their carets as well, but
				// for right-to-left words the engine breaks itself, which
				// keep the advances of their joined shapes.
				if sample.name == "arabic" || sample.name == "bidi" {
					continue
				}
				words := s.Layout(Params{Text: sample.text, Style: style, Width: w})
				for li := range words.Lines {
					checkCarets(t, words, li, func(i int) bool { _, ok := slices.BinarySearch(bounds, i); return ok })
				}
				if t.Failed() {
					t.Fatalf("wrapped at words at width %v: lines %q", w, layoutLines(words))
				}
			}
		})
	}
}

func layoutLines(l *Layout) []string {
	var out []string
	for _, line := range l.Lines {
		out = append(out, string(l.Runes[line.Start:line.End]))
	}
	return out
}

func checkBreakAll(t *testing.T, s *System, l *Layout, runes []rune, bounds []int, style Style, width float32, greedy bool) {
	t.Helper()
	isBound := func(i int) bool { _, ok := slices.BinarySearch(bounds, i); return ok }
	if len(l.Lines) == 0 || l.Lines[0].Start != 0 || l.Lines[len(l.Lines)-1].End != len(runes) {
		t.Errorf("lines do not cover the text")
		return
	}
	for i, line := range l.Lines {
		if i > 0 && line.Start != l.Lines[i-1].End {
			t.Errorf("line %d starts at %d, the one before ends at %d", i, line.Start, l.Lines[i-1].End)
		}
		if !isBound(line.End) {
			t.Errorf("line %d ends at %d, inside a grapheme", i, line.End)
		}
		solid := line.End
		for solid > line.Start && hangs(runes[solid-1]) {
			solid--
		}
		graphemes := 0
		for g := line.Start; g < solid; g = b(bounds, g) {
			graphemes++
		}
		if line.Width > width+0.01 && graphemes > 1 {
			t.Errorf("line %d (%q) is %v wide, over %v", i, string(runes[line.Start:line.End]), line.Width, width)
		}
		if greedy && i+1 < len(l.Lines) && !slices.Contains(runes[line.Start:line.End], '\t') {
			next := b(bounds, line.End)
			more := s.Layout(Params{Text: string(runes[line.Start:next]), Style: style})
			if more.Width <= width-1 {
				t.Errorf("line %d (%q) leaves room: with the next grapheme it is %v wide, under %v", i, string(runes[line.Start:line.End]), more.Width, width)
			}
		}
		checkCarets(t, l, i, isBound)
	}
}

// b returns the grapheme boundary after i.
func b(bounds []int, i int) int {
	k, found := slices.BinarySearch(bounds, i)
	if found {
		k++
	}
	return bounds[min(k, len(bounds)-1)]
}

// checkCarets checks the carets of line li: at each grapheme boundary of
// the line, inside the line's box, and found again by hit testing there.
func checkCarets(t *testing.T, l *Layout, li int, isBound func(int) bool) {
	t.Helper()
	line := l.Lines[li]
	ltr := true
	for _, g := range line.Glyphs {
		if g.RTL {
			ltr = false
		}
	}
	prevX := float32(-1e9)
	for i := line.Start; i <= line.End; i++ {
		if !isBound(i) {
			continue
		}
		p := CaretPosition{Index: i}
		if i == line.End && li+1 < len(l.Lines) {
			p.Affinity = Upstream
		}
		if got := l.CaretLine(p); got != li {
			t.Errorf("caret %v is on line %d, want %d", p, got, li)
			continue
		}
		x, y, h := l.CaretAt(p)
		if y != line.Y || h != line.Height {
			t.Errorf("caret %v at y %v h %v, line %d at %v h %v", p, y, h, li, line.Y, line.Height)
		}
		// Hanging whitespace may run past the line's width.
		trailing := i > line.Start && unicode.IsSpace(l.Runes[i-1])
		if x < line.X-0.5 || !trailing && x > line.X+line.Width+0.5 {
			t.Errorf("caret %v at x %v, outside line %d (%v..%v)", p, x, li, line.X, line.X+line.Width)
		}
		if ltr {
			if x < prevX-0.01 {
				t.Errorf("caret %v at x %v left of the caret before it (%v)", p, x, prevX)
			}
			prevX = x
		}
		hit := l.PositionAt(x, y+h/2)
		if hx, hy, _ := l.CaretAt(hit); hy != y || abs(hx-x) > 0.01 {
			t.Errorf("hit testing caret %v at %v found %v at %v,%v", p, x, hit, hx, hy)
		}
		if hit.Index < line.Start || hit.Index > line.End {
			t.Errorf("hit testing caret %v found %d, outside line %d (%d..%d)", p, hit.Index, li, line.Start, line.End)
		}
	}
	// Every rune of the line hit in the middle of its glyphs is found on
	// the line, at a grapheme boundary.
	for _, g := range line.Glyphs {
		if g.Runes == 0 {
			continue
		}
		hit := l.PositionAt(g.X+g.Advance/2, line.Y+line.Height/2)
		if hit.Index < line.Start || hit.Index > line.End || !isBound(hit.Index) {
			t.Errorf("hit testing glyph of rune %d (%q) on line %d found %d", g.Cluster, strings.TrimSpace(string(l.Runes[g.Cluster:g.Cluster+g.Runes])), li, hit.Index)
		}
	}
}
