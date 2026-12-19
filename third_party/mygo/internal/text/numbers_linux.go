//go:build linux && !android && (amd64 || arm64 || loong64)

package text

// Pango's short printable ASCII strings (including numbers), put together from
// their characters (ascii.go).

// pangoStyleKey identifies the font and shaping parameters Pango uses for a
// style without letter spacing, features or tabs.
type pangoStyleKey struct {
	family string
	size   float32
	weight int
	italic bool
	lang   string
}

func styleKey(style Style) pangoStyleKey {
	return pangoStyleKey{style.Family, style.FontSize(), style.weight(), style.Italic, style.Lang}
}

func (e *pangoEngine) asciiOf(key pangoStyleKey) *asciiFont {
	f := e.ascii[key]
	if f == nil {
		f = &asciiFont{}
		e.ascii[key] = f
	}
	return f
}

// shapeASCII puts a short printable ASCII string together from cached character
// and pair metrics, or returns nil for Pango to shape it.
func (e *pangoEngine) shapeASCII(text []rune, style Style, spans []Span, width float32, rtl bool) []shapedLine {
	if !mayBeASCII(text, style, spans, rtl) {
		return nil
	}
	f := e.asciiOf(styleKey(style))
	one, ok := f.measure(text, style, width, e.shapeOne)
	if !ok {
		return nil
	}
	n := len(text)
	glyphs := e.glyphRoom(n)
	f.put(text, glyphs)
	line := shapedLine{end: n, runs: e.addRun(len(e.shapeScratch.runs), shapedRun{font: one, end: n, glyphs: glyphs})}
	lines := e.addLine(len(e.shapeScratch.lines), line)
	if shaped := f.check(lines, func() []shapedLine {
		return e.layoutLines(text, style, nil, width, false, false, nil)
	}); shaped != nil {
		return shaped
	}
	return lines
}

// shapeOne has Pango shape text into one line, unwrapped, left to right.
func (e *pangoEngine) shapeOne(text []rune, style Style) []shapedLine {
	return e.layoutLines(text, style, nil, 0, false, false, nil)
}

func isPrintableASCII(text []rune) bool {
	for _, r := range text {
		if r < asciiFirst || r > asciiLast {
			return false
		}
	}
	return true
}

// shapeWholeASCII builds a shapedWhole for printable ASCII text of any length
// from cached character and pair metrics, returning nil if Pango must shape it.
func (e *pangoEngine) shapeWholeASCII(text []rune, style Style, key pangoStyleKey) *shapedWhole {
	if len(text) == 0 || !isPrintableASCII(text) {
		return nil
	}
	f := e.asciiOf(key)
	one, ok := f.measure(text, style, 0, e.shapeOne)
	if !ok {
		return nil
	}
	n := len(text)
	w := &shapedWhole{
		font:     one,
		ids:      make([]uint32, n),
		advances: make([]float32, n),
		pens:     make([]float64, n+1),
	}
	x := 0.0
	for i, r := range text {
		a := uint8(r - asciiFirst)
		g := &f.glyphs[a]
		advance := g.advance
		if i+1 < n {
			advance = f.pairs[a][uint8(text[i+1]-asciiFirst)].advance
		}
		w.ids[i] = g.id
		w.advances[i] = advance
		w.pens[i] = x
		x += float64(advance)
	}
	w.pens[n] = x
	return w
}
