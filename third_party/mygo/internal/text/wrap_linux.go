//go:build linux && !android && (amd64 || arm64)

package text

import (
	"math"
	"slices"
)

// Pango's wrapping from one line (wrap.go). Pango re-itemizes, shapes and
// breaks a paragraph from scratch at each width. A plain Latin paragraph
// wrapped across widths is shaped once into one line instead, kept while frames
// wrap it, and its lines take their glyphs from it. A line Pango could break
// otherwise leaves the paragraph to Pango.

// pangoWholeKey is a text of a style (pangoStyleKey), which its hash stands for.
type pangoWholeKey struct {
	style pangoStyleKey
	text  uint64
}

// keptWhole is a text shaped into one line, nil when it does not come out as
// one run with a glyph for each rune, kept across frames.
type keptWhole struct {
	text      []rune
	whole     *shapedWhole
	fromASCII bool
	used      uint64
}

// keptWholeFrames is how many frames a text stays kept unused.
const keptWholeFrames = 8

// wrapsFromWholePango reports whether text of a style and spans, wrapped to
// width in a direction, may be wrapped from its one line.
func wrapsFromWholePango(text []rune, style Style, spans []Span, width float32, rtl, wholeWords bool) bool {
	return width > 0 && len(text) > 0 && text[len(text)-1] != ' ' &&
		len(spans) == 0 && !rtl && !wholeWords && style.tabStop <= 0 &&
		style.LetterSpacing == 0 && style.Features == "" &&
		!keepsAnyWords(style.Lang, nil) && plainLatin(text) && !languageShapes(text, style.Lang)
}

// pangoBreaksAcross reports whether Pango surely breaks at the spaces between a
// word ending with last and one starting with next, both plain. Unicode's line
// breaking keeps an opening bracket with what follows it across spaces, and a
// quotation mark with an opening bracket after it (UAX #14, LB14 and LB15).
func pangoBreaksAcross(last, next rune) bool {
	switch last {
	case '(', '[', '{':
		return false
	case '"', '\'':
		return next != '(' && next != '[' && next != '{'
	}
	return true
}

func pangoWrapLimit(width float32) float64 {
	w := int32(min(math.Ceil(float64(width)*pangoScale), math.MaxInt32))
	return float64(w) / pangoScale
}

// wrapWhole wraps text from its one line, or returns nil for Pango to wrap it.
func (e *pangoEngine) wrapWhole(text []rune, style Style, width float32) []shapedLine {
	skey := styleKey(style)
	f := e.wrapFonts[skey]
	if f == nil {
		f = &wrapFont{}
		e.wrapFonts[skey] = f
	}
	if f.disagreed {
		return nil
	}
	key := pangoWholeKey{skey, textHash(e.textSeed, text)}
	kept := e.wholes[key]
	if kept == nil || !slices.Equal(kept.text, text) {
		whole, fromASCII := e.shapeWhole(text, style, skey)
		kept = &keptWhole{text: slices.Clone(text), whole: whole, fromASCII: fromASCII}
		e.wholes[key] = kept
	}
	kept.used = e.frame
	w := kept.whole
	if w == nil {
		return nil
	}
	if !f.spaceKnown {
		f.spaceKnown = true
		f.space, f.midSpace = -1, -1
		if w.font != nil && w.font.native != 0 {
			if id, adv := e.space(w.font.native, ' '); id != pangoGlyphEmpty {
				f.space = float32(adv) / pangoScale
			}
		}
		if run := oneRun(e.shapeOne([]rune{' '}, style)); run != nil && len(run.glyphs) == 1 {
			f.midSpace = run.glyphs[0].Advance
			if f.space < 0 {
				f.space = f.midSpace
			}
		} else if f.space >= 0 {
			f.midSpace = f.space
		}
	}
	if f.space < 0 {
		return nil
	}
	n := len(text)
	limit := pangoWrapLimit(width)
	var lines []shapedLine
	mark := len(e.shapeScratch.lines)
	for start := 0; start < n; {
		end, pen, plain := start, w.pens[start], true
		last := rune(0)
		for i := start; i < n; {
			word := i
			for i < n && text[i] != ' ' {
				i++
			}
			wordEnd := w.pens[i] - pen
			// Pango measures trailing spaces before the last one, and on a
			// kerned trailing space Pango's break_width can be up to the
			// unkerned space delta wider than wordEnd. Fall back to Pango on
			// that narrow boundary rather than guessing.
			spStart := i
			for i < n && text[i] == ' ' {
				i++
			}
			extra := 0.0
			if i > spStart && i < n {
				// Spaces before the last trailing space count toward width.
				if i-spStart > 1 {
					extra = w.pens[i-1] - w.pens[spStart]
				}
				if w.advances[i-1] != f.midSpace {
					if d := float64(f.midSpace) - float64(w.advances[i-1]); d > 0 {
						extra += d
					}
				}
			}
			fits := wordEnd+extra <= limit
			plain = plainWord(text[word:spStart])
			if !fits {
				// If wordEnd itself fit without extra, we are on Pango's
				// boundary: let Pango decide this paragraph.
				if wordEnd <= limit {
					return nil
				}
				break
			}
			if spStart > word {
				last = text[spStart-1]
			}
			end = i
		}
		if end == start || end < n && (!plain || !pangoBreaksAcross(last, text[end])) {
			return nil
		}
		glyphs := e.glyphRoom(end - start)
		x := 0.0
		for i := start; i < end; i++ {
			adv := w.advances[i]
			if end < n && i == end-1 && text[i] == ' ' {
				adv = f.space
			}
			glyphs[i-start] = Glyph{Font: w.font, ID: w.ids[i], X: float32(x), Advance: adv, Cluster: i}
			x += float64(adv)
		}
		line := shapedLine{
			start: start,
			end:   end,
			runs:  e.addRun(len(e.shapeScratch.runs), shapedRun{font: w.font, start: start, end: end, glyphs: glyphs}),
		}
		lines = e.addLine(mark, line)
		start = end
	}
	f.lines++
	if f.checked < wrapCheckedFirst || f.lines%wrapCheckedEvery == 0 {
		shaped := e.layoutLines(text, style, nil, width, false, false, nil)
		if !sameLines(lines, shaped) {
			if kept.fromASCII {
				if af := e.ascii[skey]; af != nil {
					af.disagreed = true
				}
				kept.whole = e.shapeWholePango(text, style)
				kept.fromASCII = false
				return shaped
			}
			f.disagreed = true
			return shaped
		}
		f.checked++
	}
	return lines
}

// shapeWhole shapes text into one line, using cached ASCII metrics when
// available and falling back to Pango otherwise.
func (e *pangoEngine) shapeWhole(text []rune, style Style, skey pangoStyleKey) (*shapedWhole, bool) {
	if w := e.shapeWholeASCII(text, style, skey); w != nil {
		return w, true
	}
	return e.shapeWholePango(text, style), false
}

// shapeWholePango shapes text into one line with Pango, or returns nil if it
// does not come out in one font with a glyph for each rune, from the left.
func (e *pangoEngine) shapeWholePango(text []rune, style Style) *shapedWhole {
	lines := e.layoutLines(text, style, nil, 0, false, false, nil)
	n := len(text)
	if len(lines) != 1 || len(lines[0].runs) == 0 || lines[0].runs[0].font == nil {
		return nil
	}
	font := lines[0].runs[0].font
	w := &shapedWhole{
		font:     font,
		ids:      make([]uint32, n),
		advances: make([]float32, n),
		pens:     make([]float64, n+1),
	}
	i := 0
	for _, run := range lines[0].runs {
		if run.font != font || run.start != i {
			return nil
		}
		for _, g := range run.glyphs {
			if i == n || g.Cluster != i || g.Y != 0 || g.RTL || g.Font != font {
				return nil
			}
			w.ids[i], w.advances[i], w.pens[i] = g.ID, g.Advance, float64(g.X)
			i++
		}
		if run.end != i {
			return nil
		}
	}
	if i != n {
		return nil
	}
	w.pens[n] = w.pens[n-1] + float64(w.advances[n-1])
	return w
}

// endFrame lets go of texts that stopped wrapping again.
func (e *pangoEngine) endFrame() {
	e.frame++
	for k, t := range e.wholes {
		if e.frame-t.used > keptWholeFrames {
			delete(e.wholes, k)
		}
	}
}

// releaseShaping lets go of all kept texts and layout scratch buffers, as
// windows go idle.
func (e *pangoEngine) releaseShaping() {
	clear(e.wholes)
	e.resetLayout()
	e.utf8Buf = nil
	e.idxBuf = nil
}

// measureWrappedLines counts the lines text wraps into at width from its one
// line, kept by wrapWhole, allocating nothing (heightMeasurer).
func (e *pangoEngine) measureWrappedLines(text []rune, style Style, width float32, rtl, wholeWords bool) (int, *Font, bool) {
	if !wrapsFromWholePango(text, style, nil, width, rtl, wholeWords) || mayBeASCII(text, style, nil, rtl) {
		return 0, nil, false
	}
	skey := styleKey(style)
	f := e.wrapFonts[skey]
	if f == nil || f.disagreed || f.checked < wrapCheckedFirst || !f.spaceKnown || f.space < 0 {
		return 0, nil, false
	}
	kept := e.wholes[pangoWholeKey{skey, textHash(e.textSeed, text)}]
	if kept == nil || kept.whole == nil || !slices.Equal(kept.text, text) {
		return 0, nil, false
	}
	kept.used = e.frame
	w := kept.whole
	n := len(text)
	limit := pangoWrapLimit(width)
	lines := 0
	for start := 0; start < n; {
		end, pen, plain := start, w.pens[start], true
		last := rune(0)
		for i := start; i < n; {
			word := i
			for i < n && text[i] != ' ' {
				i++
			}
			wordEnd := w.pens[i] - pen
			spStart := i
			for i < n && text[i] == ' ' {
				i++
			}
			extra := 0.0
			if i > spStart && i < n {
				if i-spStart > 1 {
					extra = w.pens[i-1] - w.pens[spStart]
				}
				if w.advances[i-1] != f.midSpace {
					if d := float64(f.midSpace) - float64(w.advances[i-1]); d > 0 {
						extra += d
					}
				}
			}
			fits := wordEnd+extra <= limit
			plain = plainWord(text[word:spStart])
			if !fits {
				if wordEnd <= limit {
					return 0, nil, false
				}
				break
			}
			if spStart > word {
				last = text[spStart-1]
			}
			end = i
		}
		if end == start || end < n && (!plain || !pangoBreaksAcross(last, text[end])) {
			return 0, nil, false
		}
		lines++
		start = end
	}
	return lines, w.font, true
}
