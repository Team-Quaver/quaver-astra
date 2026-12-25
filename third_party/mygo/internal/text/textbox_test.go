package text

import (
	"encoding/binary"
	"testing"
)

// trimSystem is a NewFixed system that trims, its font 20 DIPs high
// with an ascent of 16 and a descent of 4 (and so an estimated cap height
// of 14 and x-height of 10), in lines 30 high: a line's baseline is 21
// below its top.
func trimSystem() (*System, Style) {
	s := NewFixed()
	s.UseTextBoxTrim()
	return s, Style{Size: 20, LineHeight: 1.5, ExactLineHeight: true}
}

// TestTrimBox trims the first line's top and the last line's bottom to
// the edges asked for, moving the lines, their baselines and glyphs up
// with the first, as CSS's text-box-trim.
func TestTrimBox(t *testing.T) {
	s, st := trimSystem()
	for _, tc := range []struct {
		name               string
		start, end         bool
		over, under        Edge
		height, firstY, b0 float32
	}{
		{"none", false, false, 0, 0, 60, 0, 21},
		{"cap and alphabetic", true, true, EdgeCap, EdgeAlphabetic, 44, -7, 14},
		{"text, the default", true, true, 0, 0, 50, -5, 16},
		{"text", true, true, EdgeText, EdgeText, 50, -5, 16},
		{"ex at the start", true, false, EdgeEx, EdgeAlphabetic, 49, -11, 10},
		{"alphabetic at the end", false, true, EdgeCap, EdgeAlphabetic, 51, 0, 21},
		// The fixed font has no tables: its em box sits as its ascent
		// and descent, as EdgeText.
		{"ideographic", true, true, EdgeIdeographic, EdgeIdeographic, 50, -5, 16},
		// Edges that are not of their side are EdgeText.
		{"cap under, alphabetic over", true, true, EdgeAlphabetic, EdgeCap, 50, -5, 16},
	} {
		l := s.Layout(Params{Text: "Hi\nHo", Style: st, TrimStart: tc.start, TrimEnd: tc.end, Over: tc.over, Under: tc.under})
		if len(l.Lines) != 2 {
			t.Fatalf("%s: %d lines", tc.name, len(l.Lines))
		}
		first, last := l.Lines[0], l.Lines[1]
		if l.Height != tc.height || first.Y != tc.firstY || first.Baseline != tc.b0 {
			t.Errorf("%s: height %v, first line at %v, its baseline %v; want %v, %v, %v",
				tc.name, l.Height, first.Y, first.Baseline, tc.height, tc.firstY, tc.b0)
		}
		// The lines keep their height and the room between them.
		if first.Height != 30 || last.Y != first.Y+30 || last.Baseline != first.Baseline+30 {
			t.Errorf("%s: lines %+v and %+v moved apart", tc.name, first, last)
		}
		for _, line := range l.Lines {
			for _, g := range line.Glyphs {
				if g.Y != line.Baseline {
					t.Errorf("%s: a glyph at %v, its line's baseline at %v", tc.name, g.Y, line.Baseline)
				}
			}
		}
		// Carets and hit-testing follow the lines.
		if _, y, h := l.Caret(0); y != first.Y || h != first.Height {
			t.Errorf("%s: the first caret at %v, %v high; its line at %v", tc.name, y, h, first.Y)
		}
		if i := l.IndexAt(1, last.Baseline-1); i < 3 {
			t.Errorf("%s: the last line's baseline hits rune %d", tc.name, i)
		}
	}
}

// TestTrimBoxNeedsUse trims nothing before System.UseTextBoxTrim, and
// lays out text alike apart from its trim apart, as MeasureHeight does
// not measure it.
func TestTrimBoxNeedsUse(t *testing.T) {
	st := Style{Size: 20, LineHeight: 1.5, ExactLineHeight: true}
	p := Params{Text: "Hi", Style: st, TrimStart: true, TrimEnd: true, Over: EdgeCap, Under: EdgeAlphabetic}
	if h := NewFixed().Layout(p).Height; h != 30 {
		t.Errorf("trimmed %v high without UseTextBoxTrim, want 30", h)
	}
	s, _ := trimSystem()
	plain := p
	plain.TrimStart, plain.TrimEnd = false, false
	if a, b := s.Layout(plain).Height, s.Layout(p).Height; a != 30 || b != 14 {
		t.Errorf("the same text untrimmed %v high and trimmed %v, want 30 and 14", a, b)
	}
	p.Width, p.Text = 100, "Hi Ho"
	if _, ok := s.MeasureHeight(s.Layout(Params{Text: "Hi Ho", Style: st}), p); ok {
		t.Error("MeasureHeight measured a trimmed text")
	}
	// Laid out at another width from a layout of it at one, as a box
	// growing does, it keeps its trim.
	q := p
	q.Width = 200
	if a, b := s.LayoutFrom(s.Layout(p), q).Height, s.Layout(p).Height; a != b || a != 14 {
		t.Errorf("trimmed %v high at 200 from 100, %v at 100", a, b)
	}
}

// TestIdeographicBoxFont takes the ideographic edges of a line from the
// font of its first Han character, kana or hangul, as one falling back
// under a Latin font, and from the style's font without one.
func TestIdeographicBoxFont(t *testing.T) {
	s, st := trimSystem()
	cjk := &Font{Size: 20, Ascent: 23, Descent: 6, ideoTop: 17.6, ideoBottom: -2.4, ideoKnown: true}
	latin := s.font(st)
	line := &Line{Glyphs: []Glyph{{Font: latin, Cluster: 0, Runes: 1}, {Font: cjk, Cluster: 1, Runes: 1}}}
	for _, tc := range []struct {
		text        string
		top, bottom float32
	}{{"a中", 17.6, -2.4}, {"aか", 17.6, -2.4}, {"a한", 17.6, -2.4}, {"ab", 16, -4}} {
		top, bottom := s.ideographicBox(line, []rune(tc.text), st)
		if top != tc.top || bottom != tc.bottom {
			t.Errorf("%q: ideographic box %v to %v, want %v to %v", tc.text, top, bottom, tc.top, tc.bottom)
		}
	}
	// Right to left, the glyphs from the left: the text's first Han
	// character is the last glyph, in a font of its own.
	zh := &Font{Size: 20, Ascent: 23, Descent: 6, ideoTop: 17, ideoBottom: -3, ideoKnown: true}
	rtl := &Line{RTL: true, Glyphs: []Glyph{
		{Font: cjk, Cluster: 2, Runes: 1, RTL: true}, {Font: latin, Cluster: 1, Runes: 1, RTL: true}, {Font: zh, Cluster: 0, Runes: 1, RTL: true},
	}}
	if top, bottom := s.ideographicBox(rtl, []rune("中b日"), st); top != 17 || bottom != -3 {
		t.Errorf("right to left: ideographic box %v to %v, want the first Han character's, 17 to -3", top, bottom)
	}
}

// baseTable writes a BASE table of the baselines tags, with the
// coordinates of each script for them in order.
func baseTable(tags []string, scripts []string, coords [][]int16) []byte {
	be := binary.BigEndian
	var b []byte
	u16 := func(v int) { b = be.AppendUint16(b, uint16(v)) }
	u16(1)
	u16(0)
	u16(8) // the horizontal axis
	u16(0)
	u16(4) // its tags
	tagList := 4 + 2 + 4*len(tags)
	u16(tagList) // its scripts
	u16(len(tags))
	for _, tag := range tags {
		b = append(b, tag...)
	}
	scriptList := len(b)
	u16(len(scripts))
	recs := len(b)
	for _, tag := range scripts {
		b = append(b, tag...)
		u16(0) // filled below
	}
	for i := range scripts {
		script := len(b)
		be.PutUint16(b[recs+6*i+4:], uint16(script-scriptList))
		u16(6) // its values, after its three fields
		u16(0)
		u16(0)
		values := len(b)
		u16(0)
		u16(len(coords[i]))
		at := len(b)
		for range coords[i] {
			u16(0)
		}
		for j, c := range coords[i] {
			be.PutUint16(b[at+2*j:], uint16(len(b)-values))
			u16(1)
			u16(int(c))
		}
	}
	return b
}

// TestBaseIdeographic reads the ideographic em box of a BASE table: for
// the script of Han characters before the others, one edge from the other
// an em away where it gives only one.
func TestBaseIdeographic(t *testing.T) {
	for _, tc := range []struct {
		name        string
		base        []byte
		top, bottom int
		ok          bool
	}{
		{"both", baseTable([]string{"ideo", "idtp", "romn"}, []string{"hani"}, [][]int16{{-120, 880, 0}}), 880, -120, true},
		{"Han's first", baseTable([]string{"ideo", "idtp"}, []string{"DFLT", "latn", "hani"},
			[][]int16{{-100, 900}, {-50, 950}, {-120, 880}}), 880, -120, true},
		{"the default's", baseTable([]string{"ideo", "idtp"}, []string{"latn", "DFLT"}, [][]int16{{-50, 950}, {-100, 900}}), 900, -100, true},
		{"ideo alone", baseTable([]string{"romn", "ideo"}, []string{"hani"}, [][]int16{{0, -140}}), 860, -140, true},
		{"idtp alone", baseTable([]string{"idtp"}, []string{"hani"}, [][]int16{{860}}), 860, -140, true},
		{"none", baseTable([]string{"romn", "hang"}, []string{"hani"}, [][]int16{{0, 0}}), 0, 0, false},
		{"empty", nil, 0, 0, false},
		{"cut", baseTable([]string{"ideo", "idtp"}, []string{"hani"}, [][]int16{{-120, 880}})[:30], 0, 0, false},
	} {
		top, bottom, ok := baseIdeographic(tc.base, 1000)
		if top != tc.top || bottom != tc.bottom || ok != tc.ok {
			t.Errorf("%s: %v, %v, %v; want %v, %v, %v", tc.name, top, bottom, ok, tc.top, tc.bottom, tc.ok)
		}
	}
}

// TestTypoEm takes an OS/2 table's typographic ascender and descender as
// the ideographic em box only where they span an em.
func TestTypoEm(t *testing.T) {
	os2 := func(asc, desc int16) []byte {
		b := make([]byte, 78)
		binary.BigEndian.PutUint16(b[68:], uint16(asc))
		binary.BigEndian.PutUint16(b[70:], uint16(desc))
		return b
	}
	if top, bottom, ok := typoEm(os2(880, -120), 1000); !ok || top != 880 || bottom != -120 {
		t.Errorf("an em's ascender and descender: %v, %v, %v", top, bottom, ok)
	}
	if _, _, ok := typoEm(os2(1491, -431), 2048); ok {
		t.Error("a Latin font's ascender and descender made an em box")
	}
	if _, _, ok := typoEm(os2(880, -120)[:70], 1000); ok {
		t.Error("a cut OS/2 table made an em box")
	}
}
