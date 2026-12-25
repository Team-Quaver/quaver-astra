package text

import "encoding/binary"

// Edge is a metric of a line's fonts that Params.TrimStart and TrimEnd
// trim the layout's box to, as CSS's text-box-edge keywords. 0 is
// EdgeText.
type Edge uint8

const (
	// EdgeText is the ascent of the style's font above the baseline, or
	// its descent below.
	EdgeText Edge = iota + 1
	// EdgeCap and EdgeEx are the cap height and the x-height of the
	// style's font (System.Heights): over edges, EdgeText as under ones.
	EdgeCap
	EdgeEx
	// EdgeAlphabetic is the baseline: an under edge, EdgeText as an over
	// one.
	EdgeAlphabetic
	// EdgeIdeographic is the top or the bottom of the ideographic em box
	// of the font setting the first Han character, kana or hangul of the
	// line, whichever font it fell back to, or of the style's font in a
	// line without one (ideographicBox).
	EdgeIdeographic
)

// trimBox trims the top of l's first line to its over edge, and the
// bottom of its last to its under edge, as p asks: the lines move up by
// what the first loses, and the layout's height is less by both.
func (s *System) trimBox(l *Layout, p Params, m lineMetrics) {
	var top, bottom float32
	if p.TrimStart {
		first := &l.Lines[0]
		top = first.Baseline - first.Y - s.edgeOver(first, l.Runes, p, m)
	}
	if p.TrimEnd {
		last := &l.Lines[len(l.Lines)-1]
		bottom = last.Y + last.Height - last.Baseline - s.edgeUnder(last, l.Runes, p, m)
	}
	if top != 0 {
		for i := range l.Lines {
			line := &l.Lines[i]
			line.Y -= top
			line.Baseline -= top
			for j := range line.Glyphs {
				line.Glyphs[j].Y -= top
			}
		}
	}
	l.Height -= top + bottom
}

// edgeOver returns how far above line's baseline its Over edge is.
func (s *System) edgeOver(line *Line, runes []rune, p Params, m lineMetrics) float32 {
	switch p.Over {
	case EdgeCap, EdgeEx:
		capHeight, xHeight := fontHeights(s.font(p.Style), p.Style)
		if p.Over == EdgeEx {
			return xHeight
		}
		return capHeight
	case EdgeIdeographic:
		top, _ := s.ideographicBox(line, runes, p.Style)
		return top
	}
	return m.ascent
}

// edgeUnder returns how far below line's baseline its Under edge is.
func (s *System) edgeUnder(line *Line, runes []rune, p Params, m lineMetrics) float32 {
	switch p.Under {
	case EdgeAlphabetic:
		return 0
	case EdgeIdeographic:
		_, bottom := s.ideographicBox(line, runes, p.Style)
		return -bottom
	}
	return m.descent
}

// ideographicBox returns the top and the bottom of the ideographic em
// box of line above its baseline, in DIPs: that of the font setting its
// first Han character, kana or hangul, as a fallback font sets them under
// a Latin one, or else of the style's font. First in the text: the glyphs
// are in visual order, which a right-to-left run reverses.
func (s *System) ideographicBox(line *Line, runes []rune, style Style) (top, bottom float32) {
	f := s.font(style)
	first := len(runes)
	for _, g := range line.Glyphs {
		if g.Font != nil && g.Runes > 0 && g.Cluster >= 0 && g.Cluster < first && setsIdeographic(runes[g.Cluster]) {
			f, first = g.Font, g.Cluster
		}
	}
	if f == nil {
		size := style.FontSize()
		return size * 0.88, -size * 0.12
	}
	if !f.ideoKnown {
		f.ideoTop, f.ideoBottom = s.ideographicOf(f)
		f.ideoKnown = true
	}
	return f.ideoTop, f.ideoBottom
}

// setsIdeographic reports whether r is set in an ideographic em box: a
// Han character, CJK punctuation or a full-width form, kana or hangul.
func setsIdeographic(r rune) bool {
	switch {
	case r >= 0x1100 && r <= 0x11FF, r >= 0x3040 && r <= 0x30FF, r >= 0x3130 && r <= 0x318F,
		r >= 0x31F0 && r <= 0x31FF, r >= 0xAC00 && r <= 0xD7AF:
		return true
	}
	return isCJK(r)
}

// tableReader is a text engine that reads the OpenType tables of its
// fonts: Core Text, DirectWrite and Pango.
type tableReader interface {
	// fontTable returns a copy of the table of f tagged tag, nil if it
	// has none.
	fontTable(f *Font, tag uint32) []byte
}

// ideographicOf returns the top and the bottom of f's ideographic em box
// above the baseline, in DIPs: from its BASE table's ideographic
// baselines; or else from its OS/2 table's typographic ascender and
// descender where they span an em, as CJK fonts set their em box; or else
// an em placed as the font's ascent and descent are.
func (s *System) ideographicOf(f *Font) (top, bottom float32) {
	size := f.Size
	if tr, ok := s.engine().(tableReader); ok {
		if upem := unitsPerEm(tr.fontTable(f, tableTag("head"))); upem > 0 {
			scale := size / float32(upem)
			if t, b, ok := baseIdeographic(tr.fontTable(f, tableTag("BASE")), upem); ok {
				return float32(t) * scale, float32(b) * scale
			}
			if t, b, ok := typoEm(tr.fontTable(f, tableTag("OS/2")), upem); ok {
				return float32(t) * scale, float32(b) * scale
			}
		}
	}
	if f.Ascent+f.Descent > 0 {
		bottom = -size * f.Descent / (f.Ascent + f.Descent)
		return bottom + size, bottom
	}
	return size * 0.88, -size * 0.12
}

// tableTag is an OpenType table's or baseline's tag as a number.
func tableTag(s string) uint32 { return binary.BigEndian.Uint32([]byte(s)) }

// unitsPerEm returns the units per em of a font's head table, 0 if it
// can't be read.
func unitsPerEm(head []byte) int {
	if len(head) < 20 {
		return 0
	}
	return int(binary.BigEndian.Uint16(head[18:]))
}

// typoEm returns the typographic ascender and descender of a font's OS/2
// table where they span its em, as CJK fonts set them to their
// ideographic em box.
func typoEm(os2 []byte, upem int) (top, bottom int, ok bool) {
	if len(os2) < 72 {
		return 0, 0, false
	}
	asc, desc := int(int16(binary.BigEndian.Uint16(os2[68:]))), int(int16(binary.BigEndian.Uint16(os2[70:])))
	if asc-desc != upem || asc <= 0 {
		return 0, 0, false
	}
	return asc, desc, true
}

// baseIdeographic returns the ideographic em box's top (idtp) and bottom
// (ideo) of the horizontal axis of a BASE table, in font units, for the
// script of Han characters, or else kana, hangul or the default script:
// one from the other an em away where the font gives only one.
func baseIdeographic(base []byte, upem int) (top, bottom int, ok bool) {
	u16 := func(off int) (int, bool) {
		if off < 0 || off+2 > len(base) {
			return 0, false
		}
		return int(binary.BigEndian.Uint16(base[off:])), true
	}
	axis, ok := u16(4)
	if !ok || axis == 0 {
		return 0, 0, false
	}
	tagList, ok1 := u16(axis)
	scriptList, ok2 := u16(axis + 2)
	if !ok1 || !ok2 || tagList == 0 || scriptList == 0 {
		return 0, 0, false
	}
	tagList += axis
	scriptList += axis
	tags, _ := u16(tagList)
	idtp, ideo := -1, -1
	for i := range tags {
		off := tagList + 2 + 4*i
		if off+4 > len(base) {
			return 0, 0, false
		}
		switch binary.BigEndian.Uint32(base[off:]) {
		case tableTag("idtp"):
			idtp = i
		case tableTag("ideo"):
			ideo = i
		}
	}
	if idtp < 0 && ideo < 0 {
		return 0, 0, false
	}
	// The script's base values, by preference.
	scripts, _ := u16(scriptList)
	values, rank := -1, 5
	for i := range scripts {
		off := scriptList + 2 + 6*i
		if off+6 > len(base) {
			return 0, 0, false
		}
		r := 5
		switch binary.BigEndian.Uint32(base[off:]) {
		case tableTag("hani"):
			r = 0
		case tableTag("kana"):
			r = 1
		case tableTag("hang"):
			r = 2
		case tableTag("DFLT"):
			r = 3
		}
		if r < rank {
			script, _ := u16(off + 4)
			v, ok := u16(scriptList + script)
			if ok && v != 0 {
				values, rank = scriptList+script+v, r
			}
		}
	}
	if values < 0 {
		return 0, 0, false
	}
	coord := func(i int) (int, bool) {
		n, ok := u16(values + 2)
		if !ok || i < 0 || i >= n {
			return 0, false
		}
		c, ok := u16(values + 4 + 2*i)
		if !ok {
			return 0, false
		}
		v, ok := u16(values + c + 2) // BaseCoord: its format, then its coordinate
		return int(int16(v)), ok
	}
	t, okT := coord(idtp)
	b, okB := coord(ideo)
	switch {
	case okT && okB:
		return t, b, t > b
	case okT:
		return t, t - upem, true
	case okB:
		return b + upem, b, true
	}
	return 0, 0, false
}
