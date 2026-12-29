package text

import "testing"

// Digits, marks, and characters inside directional isolates have no strong
// paragraph direction of their own (UAX #9 rules P2 and P3).
func TestDirection(t *testing.T) {
	// Cases whose strong character decides the direction regardless of neutral.
	fixed := []struct {
		text string
		want bool
	}{
		{"٣ abc", false},
		{"✧٩(•́⌄•́๑)", false}, // ٩ is AN; ๑ (Thai digit one) is strong L
		{"۳ abc", false},
		{"\u064b abc", false},
		{"\u0591 abc", false},
		{"٣ كتب", true},
		{"۳ سلام", true},
		{"\u064b كتب", true},
		{"\u0591 שלום", true},
		{"كتب", true},
		{"(ﻭ", true},
		{"\u200eكتب", false},
		{"\u200f(abc", true},
		{"\u061c abc", true},
		{"ˈكتب", true}, // U+02C8 is a modifier letter (Lm) with bidi class ON
		{"\u2066abc\u2069 كتب", true},
		{"\u2067كتب\u2069 abc", false},
		{"\u2068كتب\u2069 abc", false},
		{"\u2066a \u2067ب\u2069 c\u2069 كتب", true},
		{"\u2069 كتب", true},
		{"\U0001E900", true}, // Adlam capital letter alif
		{"é كتب", false},
		{"Ω كتب", false},
		{"Я كتب", false},
		{"中 كتب", false},
	}
	for _, tc := range fixed {
		for _, neutral := range []bool{false, true} {
			if got := isRTL([]rune(tc.text), neutral); got != tc.want {
				t.Errorf("isRTL(%q, %v) = %v, want %v", tc.text, neutral, got, tc.want)
			}
		}
	}

	// Neutral paragraphs (no strong character outside isolates) inherit neutral.
	neutrals := []string{
		"",
		"123",
		"٩(•‿•)۶",
		"٣",
		"۳۴۵",
		"\u064b",
		"\u0591",
		"\u2067كتب",
		"\u2066abc",
	}
	for _, s := range neutrals {
		for _, neutral := range []bool{false, true} {
			if got := isRTL([]rune(s), neutral); got != neutral {
				t.Errorf("isRTL(%q, %v) = %v, want %v", s, neutral, got, neutral)
			}
		}
	}
}

func TestLayoutDirectionOfArabicDigits(t *testing.T) {
	s := newSystem()

	for _, tc := range []struct {
		text    string
		wantRTL bool
	}{
		{"٩(•‿•)۶", false},
		{"✧٩(•́⌄•́๑)", false},
		{"٣ abc", false},
		{"٣ كتب", true},
	} {
		l := s.Layout(Params{Text: tc.text, Style: Style{Size: 14}})
		if len(l.Lines) == 0 {
			t.Fatalf("%q: no lines", tc.text)
		}
		line := l.Lines[0]
		if line.RTL != tc.wantRTL {
			t.Errorf("%q: line.RTL = %v, want %v", tc.text, line.RTL, tc.wantRTL)
		}
		if !tc.wantRTL && len(line.Glyphs) >= 2 {
			var firstX, lastX float32
			var haveFirst, haveLast bool
			lastCluster := len(l.Runes) - 1
			for _, g := range line.Glyphs {
				if g.Cluster == 0 && !haveFirst {
					firstX, haveFirst = g.X, true
				}
				if g.Cluster == lastCluster && !haveLast {
					lastX, haveLast = g.X, true
				}
			}
			if haveFirst && haveLast && firstX >= lastX {
				t.Errorf("%q: first rune X=%v >= last rune X=%v (drawn in reverse order)", tc.text, firstX, lastX)
			}
		}
	}
}
