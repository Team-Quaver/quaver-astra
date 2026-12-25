package text

import "math"

// Short single-line printable ASCII labels — numbers ("1,234.56", "-42.5%")
// and text ("Row 1234", "#10200", "1094 requests, 3 errors") — in one font
// are their characters side by side, each with its glyph and advance, its
// advance changed by the kerning with the next: an engine measures those
// once for each font, by having the system shape each character and each
// pair, and puts strings together from them (asciiFont). Core Text
// (numbers_darwin.go) and DirectWrite (numbers_windows.go) do.
//
// That holds while only neighbours affect each other. A pair the system
// shapes as anything but its two glyphs (such as a ligature) is left to it,
// and the first strings of a font, and one in every few hundred after them,
// are shaped by the system too: a font where the two differ is left to it
// from then on.

const (
	asciiFirst = ' '
	asciiLast  = '~'
	asciiCount = asciiLast - asciiFirst + 1
	maxASCII   = 64
	// numbersCheckedFirst is how many strings of a font are checked before
	// it is trusted, and numbersCheckedEvery how often after that.
	numbersCheckedFirst = 32
	numbersCheckedEvery = 256
	// numberTolerance is how far a position may be from the system's, which
	// may add advances up in double precision and hand them over rounded.
	numberTolerance = 1e-3
)

// numberGlyph is what is known of a character alone. usable tells that it is
// one glyph standing on the pen.
type numberGlyph struct {
	font    *Font
	id      uint32
	advance float32
	known   bool
	usable  bool
}

// numberPair is what is known of the first of two characters side by side,
// whose advance has their kerning in it. usable tells that they are their two
// glyphs alone.
type numberPair struct {
	advance float32
	known   bool
	usable  bool
}

// shapeOne has the system shape text of a style into one line, unwrapped,
// left to right: what an asciiFont measures and checks against.
type shapeOne func(text []rune, style Style) []shapedLine

type asciiFont struct {
	glyphs         [asciiCount]numberGlyph
	pairs          [asciiCount]*[asciiCount]numberPair
	lines, checked uint64
	disagreed      bool
	// spaceApart tells that the system draws a space ending a text as a run
	// of its own (DirectWrite does), so a pair ending with a space is shaped
	// before a character to be one run.
	spaceApart bool
}

func mayBeASCII(text []rune, style Style, spans []Span, rtl bool) bool {
	n := len(text)
	if n == 0 || n > maxASCII || rtl || len(spans) > 0 || style.LetterSpacing != 0 || style.Features != "" || style.tabStop > 0 {
		return false
	}
	for _, r := range text {
		if r < asciiFirst || r > asciiLast {
			return false
		}
	}
	return !languageShapes(text, style.Lang)
}

func (f *asciiFont) measure(text []rune, style Style, width float32, shape shapeOne) (*Font, bool) {
	if f.disagreed {
		return nil, false
	}
	n := len(text)
	var one *Font
	pen := 0.0
	for i, r := range text {
		a := uint8(r - asciiFirst)
		g := f.glyph(a, style, shape)
		if !g.usable || one != nil && g.font != one {
			return nil, false
		}
		one = g.font
		advance := g.advance
		if i+1 < n {
			p := f.pair(a, uint8(text[i+1]-asciiFirst), style, shape)
			if !p.usable {
				return nil, false
			}
			advance = p.advance
		}
		pen += float64(advance)
	}
	if width > 0 && pen > float64(width)+1.0/1024 {
		return nil, false
	}
	return one, true
}

func (f *asciiFont) put(text []rune, glyphs []Glyph) {
	n := len(text)
	x := 0.0
	for i, r := range text {
		a := uint8(r - asciiFirst)
		g := &f.glyphs[a]
		advance := g.advance
		if i+1 < n {
			advance = f.pairs[a][uint8(text[i+1]-asciiFirst)].advance
		}
		glyphs[i] = Glyph{Font: g.font, ID: g.id, X: float32(x), Advance: advance, Cluster: i}
		x += float64(advance)
	}
}

func (f *asciiFont) check(lines []shapedLine, shape func() []shapedLine) []shapedLine {
	f.lines++
	if f.checked >= numbersCheckedFirst && f.lines%numbersCheckedEvery != 0 {
		return nil
	}
	shaped := shape()
	if !sameNumber(lines, shaped) {
		f.disagreed = true
		return shaped
	}
	f.checked++
	return nil
}

func (f *asciiFont) glyph(a uint8, style Style, shape shapeOne) *numberGlyph {
	g := &f.glyphs[a]
	if g.known {
		return g
	}
	g.known = true
	shaped := shape([]rune{rune(asciiFirst + a)}, style)
	if run := oneRun(shaped); run != nil && len(run.glyphs) == 1 {
		if s := run.glyphs[0]; s.X == 0 && s.Y == 0 && s.Cluster == 0 && s.Font != nil {
			*g = numberGlyph{font: s.Font, id: s.ID, advance: s.Advance, known: true, usable: true}
		}
	}
	return g
}

func (f *asciiFont) pair(a, b uint8, style Style, shape shapeOne) *numberPair {
	row := f.pairs[a]
	if row == nil {
		row = new([asciiCount]numberPair)
		f.pairs[a] = row
	}
	p := &row[b]
	if p.known {
		return p
	}
	p.known = true
	first, second := f.glyph(a, style, shape), f.glyph(b, style, shape)
	if !first.usable || !second.usable {
		return p
	}
	var run *shapedRun
	if b == 0 && f.spaceApart {
		// DirectWrite draws a space ending a text as a run of its own, so
		// the pair is not one run. Shape it before a character, where it
		// is part of the run, and read the first two glyphs.
		if r := oneRun(shape([]rune{rune(asciiFirst + a), asciiFirst, '0'}, style)); r != nil && len(r.glyphs) == 3 {
			run = &shapedRun{glyphs: r.glyphs[:2]}
		}
	} else {
		run = oneRun(shape([]rune{rune(asciiFirst + a), rune(asciiFirst + b)}, style))
	}
	if run == nil || len(run.glyphs) != 2 {
		return p
	}
	x, y := run.glyphs[0], run.glyphs[1]
	if x.ID == first.id && y.ID == second.id && x.Font == first.font && y.Font == second.font && x.X == 0 && x.Y == 0 && y.Y == 0 &&
		x.Cluster == 0 && y.Cluster == 1 && math.Abs(float64(y.X-x.Advance)) <= numberTolerance {
		*p = numberPair{advance: x.Advance, known: true, usable: true}
	}
	return p
}

// oneRun returns the run of lines that are one line of one run, or nil.
func oneRun(lines []shapedLine) *shapedRun {
	if len(lines) != 1 || len(lines[0].runs) != 1 {
		return nil
	}
	return &lines[0].runs[0]
}

// sameNumber reports whether a fast-shaped line matches what the system shaped.
func sameNumber(a, b []shapedLine) bool {
	x, y := oneRun(a), oneRun(b)
	if x == nil || y == nil || x.font != y.font || x.start != y.start || x.end != y.end || len(x.glyphs) != len(y.glyphs) {
		return false
	}
	for i := range x.glyphs {
		g, h := &x.glyphs[i], &y.glyphs[i]
		if g.ID != h.ID || g.Font != h.Font || g.Cluster != h.Cluster || g.RTL != h.RTL || g.Y != h.Y ||
			math.Abs(float64(g.X-h.X)) > numberTolerance || math.Abs(float64(g.Advance-h.Advance)) > numberTolerance {
			return false
		}
	}
	return true
}
