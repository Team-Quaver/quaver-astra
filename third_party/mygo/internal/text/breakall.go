package text

import (
	"slices"
	"sort"
	"unicode"
)

// Breaking lines between any graphemes (Params.BreakAll), as CSS's
// word-break: break-all, is not a line-breaking mode the system text engines
// implement alike: Core Text breaks at clusters, Pango and DirectWrite at
// characters, each with whitespace, ligatures and script rules of its own.
// Instead, the paragraph is shaped unbroken with the engine and broken at
// UAX #29 grapheme boundaries in one shared pass across every platform.
//
// Plain single-direction text without tabs is shaped once and sliced into
// lines from its glyphs. Lines that split a multi-grapheme glyph (such as a
// ligature or a complex-script word in clusterEngine), lines in mixed BiDi
// or joining scripts, and lines whose tab stops start at a new origin are
// shaped for their own slice so contextual forms, UAX #9 L1/L2 reordering
// and tab advances stay exact.

const breakAllSlack = 1e-3

// breakAllLines breaks text, a paragraph without newlines, into lines of at
// most width DIPs, the first indent narrower, between any graphemes.
func (s *System) breakAllLines(text []rune, style Style, spans []Span, width, indent float32, rtl bool, hy *hyphens) []shapedLine {
	e := s.engine()
	b := &allBreaker{
		e:         e,
		text:      text,
		style:     style,
		spans:     spans,
		rtl:       rtl,
		hy:        hy,
		pads:      padded(spans),
		graphemes: make([]bool, len(text)+1),
	}
	var bounds Boundaries
	bounds.Reset(text)
	for _, g := range bounds.graphemes {
		b.graphemes[g] = true
	}

	lastTab := -1
	for i := len(text) - 1; i >= 0; i-- {
		if text[i] == '\t' {
			lastTab = i
			break
		}
	}
	joining := hasJoining(text)

	for pos := 0; pos < len(text); {
		lines := e.shape(text[pos:], style, spansIn(spans, pos, len(text)), 0, rtl, false)
		if len(lines) == 0 {
			break
		}
		offsetLines(lines, pos)
		nextPos, reshaping := len(text), false
		for _, whole := range lines {
			if whole.start == whole.end {
				b.out = append(b.out, whole)
				continue
			}
			mixedBiDi := b.measure(whole)
			reshapeLine := mixedBiDi || joining
			for start := whole.start; start < whole.end; {
				limit := width
				if len(b.out) == 0 && indent > 0 {
					limit = max(width-indent, 1)
				}
				// Tabs advance to stops from their line's start: only reshape
				// when a tab could fall on this line after whole's start.
				if start > whole.start && lastTab >= start {
					if rel := slices.Index(text[start:whole.end], '\t'); rel >= 0 {
						if b.pens[start+rel]-b.pens[start] <= limit+breakAllSlack {
							nextPos, reshaping = start, true
							break
						}
					}
				}
				end := b.cut(whole, start, limit, reshapeLine)
				if end <= start {
					break
				}
				// Breaking inside a multi-grapheme glyph requires reshaping
				// the remaining suffix from end so its first glyph is whole.
				if end < whole.end && !b.starts[end] {
					nextPos, reshaping = end, true
					break
				}
				start = end
			}
			if reshaping {
				break
			}
		}
		if !reshaping || nextPos <= pos {
			break
		}
		pos = nextPos
	}
	return b.out
}

// hasJoining reports whether text contains a script whose letters change
// shape contextually across adjacent graphemes (Arabic, Syriac, Indic, etc.).
func hasJoining(text []rune) bool {
	for _, r := range text {
		if r < 0x0600 {
			continue
		}
		switch {
		case r <= 0x06FF, // Arabic
			r >= 0x0700 && r <= 0x077F,   // Syriac, Arabic Supplement
			r >= 0x07C0 && r <= 0x07FF,   // NKo
			r >= 0x0840 && r <= 0x08FF,   // Mandaic, Arabic Extended
			r >= 0x0900 && r <= 0x109F,   // Indic, Thai, Lao, Tibetan, Myanmar
			r >= 0x1780 && r <= 0x18AF,   // Khmer, Mongolian
			r >= 0xFB50 && r <= 0xFDFF,   // Arabic Presentation Forms-A
			r >= 0xFE70 && r <= 0xFEFF,   // Arabic Presentation Forms-B
			r >= 0x1E900 && r <= 0x1E95F: // Adlam
			return true
		}
	}
	return false
}

// allBreaker breaks the lines of a paragraph between any graphemes.
type allBreaker struct {
	e     engine
	text  []rune
	style Style
	spans []Span
	rtl   bool
	hy    *hyphens
	pads  bool
	// graphemes tells where a grapheme starts, the text's end too, and
	// starts where a glyph (or an unrendered format rune) starts in whole.
	graphemes, starts []bool
	// pens holds the advances of the glyphs of the runes before each
	// rune, from the start of the line measured last.
	pens []float32
	// lineRTL holds whether the glyphs of the line measured last run in
	// falling cluster order.
	lineRTL bool
	// ordCluster, advPrefix and runOrd index the glyphs of the line
	// measured last, in the order the runs hold them: each glyph's
	// cluster, the advances before it, and where each run's glyphs start.
	// sliceLine binary-searches them for its slice.
	ordCluster []int32
	advPrefix  []float32
	runOrd     []int32
	// indexOK holds whether those glyphs run in one cluster order (never
	// rising and falling both), as the search needs; where they do not,
	// sliceLine scans every glyph instead.
	indexOK bool
	out     []shapedLine
}

// measure takes the advances of the glyphs of whole, a line shaped
// unbroken, rune by rune, where glyphs start, and whether whole mixes
// left-to-right and right-to-left glyphs.
func (b *allBreaker) measure(whole shapedLine) (mixedBiDi bool) {
	n := len(b.text)
	b.pens = growTo(b.pens, n+1)
	b.starts = growTo(b.starts, n+1)
	clear(b.pens[whole.start : whole.end+1])
	clear(b.starts[whole.start : whole.end+1])
	hasLTR, hasRTL := false, false
	b.ordCluster = b.ordCluster[:0]
	if cap(b.advPrefix) == 0 {
		b.advPrefix = make([]float32, 1)
	} else {
		b.advPrefix = b.advPrefix[:1]
	}
	b.advPrefix[0] = 0
	b.runOrd = b.runOrd[:0]
	up, down, first := true, true, true
	prev := 0
	ord := int32(0)
	for _, r := range whole.runs {
		b.runOrd = append(b.runOrd, ord)
		for _, g := range r.glyphs {
			if !first {
				if g.Cluster < prev {
					up = false
				}
				if g.Cluster > prev {
					down = false
				}
			}
			first, prev = false, g.Cluster
			// The index counts every glyph, in whole's range or not:
			// sliceLine's ordinals and shifts read it whole.
			b.ordCluster = append(b.ordCluster, int32(g.Cluster))
			b.advPrefix = append(b.advPrefix, b.advPrefix[len(b.advPrefix)-1]+g.Advance)
			ord++
			if g.Cluster < whole.start || g.Cluster >= whole.end {
				continue
			}
			b.starts[g.Cluster] = true
			if g.RTL {
				hasRTL = true
			} else {
				hasLTR = true
			}
			if b.hy != nil && b.text[g.Cluster] == softHyphen {
				continue // the hyphens show only where lines break
			}
			adv := g.Advance
			if sp := spanAt(b.spans, g.Cluster); sp != nil && sp.ObjectWidth > 0 {
				adv = sp.ObjectWidth
			}
			b.pens[g.Cluster+1] += adv
		}
	}
	b.runOrd = append(b.runOrd, ord)
	// Format characters and line separators that an engine gives no glyph to
	// (such as U+00AD soft hyphen or U+200B ZWSP) do not merge adjacent glyphs.
	for i := whole.start; i < whole.end; i++ {
		if b.graphemes[i] && !b.starts[i] && (unicode.Is(unicode.Cf, b.text[i]) || b.text[i] == '\u2028') {
			b.starts[i] = true
		}
	}
	b.starts[whole.end] = true
	for i := whole.start; i < whole.end; i++ {
		b.pens[i+1] += b.pens[i]
	}
	b.lineRTL = down && !up
	b.indexOK = up || down
	return hasLTR && hasRTL
}

// cut adds the line of whole from rune start that holds as many of its
// graphemes as fit limit, at least one, and returns where it ends.
func (b *allBreaker) cut(whole shapedLine, start int, limit float32, reshape bool) int {
	end, solid, prevStart := -1, start, start
	forced := false
	// trimmed is the line ending in punctuation that fits as the engine
	// draws it there, shaped on its own.
	var trimmed *shapedLine
	for i := start + 1; i <= whole.end; i++ {
		if b.text[i-1] == '\u2028' {
			end = i
			break
		}
		if !hangs(b.text[i-1]) {
			solid = i
		}
		if !b.graphemes[i] || !b.starts[i] {
			continue
		}
		w := b.pens[solid] - b.pens[start]
		if w > limit+breakAllSlack {
			// An engine may draw punctuation narrower at a line's end than
			// within the paragraph, as Core Text trims a fullwidth comma.
			if solid == i && unicode.IsPunct(b.text[i-1]) {
				if l := b.shapeSlice(start, i); b.fitWidth(l, i) <= limit+breakAllSlack {
					end, trimmed = i, &l
					break
				}
			}
			if splitEnd, splitLine, ok := b.splitMultiGlyph(start, prevStart, i, whole.end, limit, end < 0); ok {
				b.out = append(b.out, splitLine)
				return splitEnd
			}
			if end < 0 {
				// A single grapheme wider than limit stays whole, keeping any
				// immediately trailing hanging whitespace on the same line.
				end = b.consumeHanging(i, whole.end)
				forced = true
			}
			break
		}
		prevStart = i
		if b.hy != nil && i < len(b.text) && b.text[i-1] == softHyphen && w+b.hy.width(i-1) > limit+breakAllSlack {
			continue // its hyphen would not fit
		}
		end = i
	}
	if end < 0 {
		end = whole.end
	}
	if trimmed != nil {
		b.out = append(b.out, *trimmed)
		return end
	}
	l := b.lineOf(whole, start, end, reshape)
	for (b.pads || reshape) && !forced {
		if b.fitWidth(l, end) <= limit+breakAllSlack {
			break
		}
		back := end - 1
		for back > start && !b.graphemes[back] {
			back--
		}
		if back <= start {
			break // its one grapheme overflows with its padding or reshaped width
		}
		end = back
		l = b.lineOf(whole, start, end, reshape)
	}
	b.out = append(b.out, l)
	return end
}

// consumeHanging advances at over immediately following hanging whitespace
// graphemes, stopping after a single U+2028 line separator if encountered.
func (b *allBreaker) consumeHanging(at, wholeEnd int) int {
	for at < wholeEnd {
		next := at + 1
		for next < wholeEnd && !b.graphemes[next] {
			next++
		}
		allHang, hasSep := true, false
		for k := at; k < next; k++ {
			if b.text[k] == '\u2028' {
				hasSep = true
			}
			if !hangs(b.text[k]) {
				allHang = false
				break
			}
		}
		if !allHang {
			break
		}
		at = next
		if hasSep {
			break
		}
	}
	return at
}

// splitMultiGlyph handles a multi-grapheme glyph covering [prevStart, hi)
// that straddles limit (such as an "fi" ligature or a whole complex-script
// word in clusterEngine). It finds the longest grapheme prefix of [start, hi)
// that fits limit when shaped on its own, or takes the first grapheme when
// forced is true.
func (b *allBreaker) splitMultiGlyph(start, prevStart, hi, wholeEnd int, limit float32, forced bool) (int, shapedLine, bool) {
	var gs []int
	for g := prevStart + 1; g < hi; g++ {
		if b.graphemes[g] && !b.starts[g] {
			gs = append(gs, g)
		}
	}
	if len(gs) == 0 {
		return 0, shapedLine{}, false
	}
	lo, r := 0, len(gs)-1
	best := -1
	var bestLine shapedLine
	for lo <= r {
		mid := (lo + r) / 2
		g := gs[mid]
		l := b.shapeSlice(start, g)
		if b.fitWidth(l, g) <= limit+breakAllSlack {
			best, bestLine = g, l
			lo = mid + 1
		} else {
			r = mid - 1
		}
	}
	if best > 0 {
		if ext := b.consumeHanging(best, wholeEnd); ext != best {
			best = ext
			bestLine = b.shapeSlice(start, best)
		}
		return best, bestLine, true
	}
	if forced {
		g := b.consumeHanging(gs[0], wholeEnd)
		return g, b.shapeSlice(start, g), true
	}
	return 0, shapedLine{}, false
}

// lineOf returns the shaped line for runes [start, end), slicing whole when
// possible or shaping the slice directly otherwise.
func (b *allBreaker) lineOf(whole shapedLine, start, end int, reshape bool) shapedLine {
	if !reshape && b.starts[start] && b.starts[end] {
		return b.sliceLine(whole, start, end)
	}
	return b.shapeSlice(start, end)
}

// shapeSlice shapes b.text[start:end] as a single line and offsets it to
// paragraph coordinates.
func (b *allBreaker) shapeSlice(start, end int) shapedLine {
	ls := b.e.shape(b.text[start:end], b.style, spansIn(b.spans, start, end), 0, b.rtl, false)
	if len(ls) == 0 {
		return shapedLine{start: start, end: end}
	}
	offsetLines(ls, start)
	if len(ls) == 1 {
		return ls[0]
	}
	// Engines that split on U+2028 may return a trailing empty line; merge
	// runs into the line covering [start, end).
	out := shapedLine{start: start, end: end}
	for _, l := range ls {
		out.runs = append(out.runs, l.runs...)
	}
	return out
}

// fitWidth returns the width of l including span padding and any soft-hyphen
// width if l breaks at a soft hyphen, excluding unrendered soft-hyphen advances.
func (b *allBreaker) fitWidth(l shapedLine, end int) float32 {
	w, pad := paddedWidth(l, b.text, b.spans, b.rtl)
	if b.hy != nil {
		for _, r := range l.runs {
			for _, g := range r.glyphs {
				if g.Cluster >= l.start && g.Cluster < l.end && b.text[g.Cluster] == softHyphen {
					w -= g.Advance
				}
			}
		}
		if end < len(b.text) && end > l.start && b.text[end-1] == softHyphen {
			w += b.hy.width(end - 1)
		}
	}
	return w + pad
}

// sliceLine returns the line of runes start to end of whole, a line shaped
// unbroken, with the glyphs of those runes in their visual order, moved
// together from the start of the line. Where measure indexed the glyphs
// by cluster it binary-searches that index: a slice's glyphs are one
// range in cluster order (one direction, not joining, the only cases
// that slice), shifted left by the advances before the range, which is
// where the scan this replaces found its first kept glyph. Where the
// glyphs run in no one cluster order it scans instead.
func (b *allBreaker) sliceLine(whole shapedLine, start, end int) shapedLine {
	if !b.indexOK {
		return scanLine(whole, start, end)
	}
	lo, hi := b.glyphRange(start, end)
	room := make([]Glyph, 0, hi-lo)
	line := shapedLine{start: start, end: end}
	shift := b.advPrefix[lo]
	run := sort.Search(len(b.runOrd)-1, func(i int) bool { return b.runOrd[i+1] > int32(lo) })
	for ; run < len(b.runOrd)-1; run++ {
		if int(b.runOrd[run]) >= hi {
			break
		}
		rlo, rhi := max(lo, int(b.runOrd[run])), min(hi, int(b.runOrd[run+1]))
		if rlo >= rhi {
			continue
		}
		r := whole.runs[run]
		from := len(room)
		for _, g := range r.glyphs[rlo-int(b.runOrd[run]) : rhi-int(b.runOrd[run])] {
			g.X -= shift
			room = append(room, g)
		}
		line.runs = append(line.runs, shapedRun{font: r.font, start: max(r.start, start), end: min(r.end, end), glyphs: room[from:len(room):len(room)]})
	}
	return line
}

// glyphRange returns the glyph ordinals of runes [start, end) in the line
// measured last.
func (b *allBreaker) glyphRange(start, end int) (lo, hi int) {
	oc := b.ordCluster
	if b.lineRTL {
		lo = sort.Search(len(oc), func(i int) bool { return oc[i] < int32(end) })
		hi = sort.Search(len(oc), func(i int) bool { return oc[i] < int32(start) })
	} else {
		lo = sort.Search(len(oc), func(i int) bool { return oc[i] >= int32(start) })
		hi = sort.Search(len(oc), func(i int) bool { return oc[i] >= int32(end) })
	}
	return lo, hi
}

// scanLine is sliceLine by scanning every glyph, for a whole whose glyphs
// run in no one cluster order.
func scanLine(whole shapedLine, start, end int) shapedLine {
	n := 0
	for _, r := range whole.runs {
		for _, g := range r.glyphs {
			if g.Cluster >= start && g.Cluster < end {
				n++
			}
		}
	}
	room := make([]Glyph, 0, n)
	line := shapedLine{start: start, end: end}
	// pen is where the next glyph kept goes, at where it was in whole,
	// shift how far left the glyphs kept since the last left out move.
	pen, at, shift, kept := float32(0), float32(0), float32(0), false
	for _, r := range whole.runs {
		from := len(room)
		for _, g := range r.glyphs {
			in := g.Cluster >= start && g.Cluster < end
			if in {
				if !kept {
					shift = at - pen
				}
				g.X -= shift
				pen += g.Advance
				room = append(room, g)
			}
			kept = in
			at += g.Advance
		}
		if len(room) > from {
			line.runs = append(line.runs, shapedRun{font: r.font, start: max(r.start, start), end: min(r.end, end), glyphs: room[from:len(room):len(room)]})
		}
	}
	return line
}
