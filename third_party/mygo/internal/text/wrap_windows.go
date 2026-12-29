//go:build windows && (amd64 || arm64)

package text

import (
	"math"
	"slices"
	"unsafe"
)

// DirectWrite's wrapping from one line (wrap.go). DirectWrite lays a text out
// again at each width, a text layout of its own with its runs analyzed and
// shaped anew. Left-to-right text wrapped across widths is shaped once into
// one unwrapped line instead, with DirectWrite's cluster metrics and unwrapped
// run boundaries kept while frames wrap it, and its lines take their glyphs
// from it without calling DirectWrite again. Any text DirectWrite could lay out
// differently (RTL runs, soft hyphens, newlines, zero-glyph clusters, or
// non-monotonic cluster maps) stays with DirectWrite.

// wholeKey is a text of a text format (formatKey), which its hash stands for.
type wholeKey struct {
	format formatKey
	text   uint64
}

// dwGlyphExtra holds per-glyph overrides for dwWhole when any glyph differs
// from its run's font or has a non-zero Y or advance offset.
type dwGlyphExtra struct {
	font   *Font
	y      float32
	advOff float32
}

// dwWhole is a left-to-right text shaped into one unwrapped line by
// DirectWrite, along with DirectWrite's cluster break/whitespace flags and
// unwrapped run boundaries.
//
// When oneToOne is true (every cluster is one BMP rune and one glyph whose
// advance equals the cluster width, with no vertical/advance offsets and every
// glyph in its run's font), starts, glyphs, widths, and extras are nil and
// cluster i is rune i, glyph i, with width advances[i].
type dwWhole struct {
	runFonts   []*Font
	runEnds    []uint32 // exclusive cluster end of each unwrapped run
	singleFont *Font    // non-nil when all runs share the same (Ascent, Descent)
	ids        []uint32
	advances   []float32
	flags      []uint8 // clusterCanWrapLineAfter | clusterIsWhitespace
	oneToOne   bool
	// Populated when !oneToOne:
	starts []uint32       // len(flags)+1: starting rune of each cluster
	glyphs []uint32       // len(flags)+1: starting glyph index of each cluster
	widths []float32      // len(flags): DWRITE_CLUSTER_METRICS.width
	extras []dwGlyphExtra // nil unless any glyph has y!=0, advOff!=0, or font!=runFont
}

// keptWhole is a text shaped into one line, nil when DirectWrite's layout
// cannot be wrapped from one line, kept across frames.
type keptWhole struct {
	text  []rune
	whole *dwWhole
	used  uint64
}

// keptWholeFrames is how many frames a text stays kept unused: windows take
// turns, so a text wrapping again in each frame of its window may wait for
// the others'.
const keptWholeFrames = 8

// wrapsFromWhole reports whether text of a style and spans, wrapped to width
// in a direction, may be wrapped from its one line.
func wrapsFromWhole(text []rune, style Style, spans []Span, width float32, rtl, wholeWords bool) bool {
	if width <= 0 || len(text) == 0 || len(spans) > 0 || rtl || wholeWords ||
		style.tabStop > 0 || style.LetterSpacing != 0 || style.Features != "" ||
		keepsAnyWords(style.Lang, nil) {
		return false
	}
	for _, r := range text {
		if r < 0x20 || r >= 0x7F && r <= 0x9F {
			return false
		}
	}
	return true
}

// wrapWhole wraps text from its one line, or returns nil for DirectWrite to
// wrap it.
func (e *dwrite) wrapWhole(text []rune, style Style, width float32) []shapedLine {
	family, custom := e.family(style.Family)
	format := formatKey{style.Family, family, custom, style.weight(), style.Italic, style.FontSize(), style.Lang}
	f := e.wrapFonts[format]
	if f == nil {
		f = &wrapFont{}
		e.wrapFonts[format] = f
	}
	if f.disagreed {
		return nil
	}
	key := wholeKey{format, textHash(e.textSeed, text)}
	kept := e.wholes[key]
	// Texts of one hash are rare: one takes the other's place.
	if kept == nil || !slices.Equal(kept.text, text) {
		// A long Latin paragraph starting with a long non-plain word, as
		// compact JSON, is rarely resized; skip the speculative single-line
		// layout without losing reuse on a cache hit.
		if float32(len(text))*style.FontSize() > 4*width && plainLatin(text) {
			i := 0
			for i < len(text) && text[i] != ' ' {
				i++
			}
			if float32(i)*style.FontSize() >= width && !plainWord(text[:i]) {
				return nil
			}
		}
		kept = &keptWhole{text: slices.Clone(text), whole: e.shapeWhole(text, style)}
		e.wholes[key] = kept
	}
	kept.used = e.frame
	w := kept.whole
	if w == nil {
		return nil
	}
	n := len(w.flags)
	// As shapeText wraps.
	limit := width + 1e-3
	var lines []shapedLine
	mark := len(e.shapeScratch.lines)
	runIdx := 0
	for start := 0; start < n; {
		end := w.nextBreak(start, limit)
		// DirectWrite shapes the whole text before breaking it into lines,
		// whose glyphs keep their advances, and draws the whitespace ending
		// a line as runs of its own.
		wsStart := end
		for wsStart > start && w.flags[wsStart-1]&clusterIsWhitespace != 0 {
			wsStart--
		}
		var runs []shapedRun
		runMark := len(e.shapeScratch.runs)
		linePen := float32(0)
		if wsStart > start {
			runs = e.emitWholeRuns(w, runMark, &runIdx, &linePen, start, wsStart)
		}
		if wsStart < end {
			runs = e.emitWholeRuns(w, runMark, &runIdx, &linePen, wsStart, end)
		}
		lineStart, lineEnd := start, end
		if !w.oneToOne {
			lineStart, lineEnd = int(w.starts[start]), int(w.starts[end])
		}
		lines = e.addLine(mark, shapedLine{start: lineStart, end: lineEnd, runs: runs})
		start = end
	}
	f.lines++
	if f.checked < wrapCheckedFirst || f.lines%wrapCheckedEvery == 0 {
		shaped := e.shapeText(text, style, nil, width, false, false)
		if !sameLines(lines, shaped) {
			f.disagreed = true
			return shaped
		}
		f.checked++
	}
	return lines
}

// emitWholeRuns appends the shaped runs covering clusters [a, b) of w to
// e.shapeScratch.runs starting at runMark, advancing *runIdx and *linePen.
func (e *dwrite) emitWholeRuns(w *dwWhole, runMark int, runIdx *int, linePen *float32, a, b int) []shapedRun {
	var runs []shapedRun
	ri, pen := *runIdx, *linePen
	ids, adv, extras := w.ids, w.advances, w.extras
	for i := a; i < b; {
		for int(w.runEnds[ri]) <= i {
			ri++
		}
		j := min(b, int(w.runEnds[ri]))
		rf := w.runFonts[ri]
		if w.oneToOne {
			gs := e.glyphRoom(j - i)
			for ci := i; ci < j; ci++ {
				a := adv[ci]
				gs[ci-i] = Glyph{Font: rf, ID: ids[ci], X: pen, Advance: a, Cluster: ci}
				pen += a
			}
			runs = e.addRun(runMark, shapedRun{font: rf, start: i, end: j, glyphs: gs})
		} else {
			gStart, gEnd := int(w.glyphs[i]), int(w.glyphs[j])
			gs := e.glyphRoom(gEnd - gStart)
			k := 0
			for ci := i; ci < j; ci++ {
				rStart := int(w.starts[ci])
				cg0, cg1 := int(w.glyphs[ci]), int(w.glyphs[ci+1])
				for gi := cg0; gi < cg1; gi++ {
					g := Glyph{Font: rf, ID: ids[gi], X: pen, Advance: adv[gi], Cluster: rStart}
					if extras != nil {
						ex := extras[gi]
						g.Font, g.X, g.Y = ex.font, pen+ex.advOff, ex.y
					}
					pen += g.Advance
					gs[k] = g
					k++
				}
			}
			runs = e.addRun(runMark, shapedRun{font: rf, start: int(w.starts[i]), end: int(w.starts[j]), glyphs: gs})
		}
		i = j
	}
	*runIdx, *linePen = ri, pen
	return runs
}

// nextBreak returns the exclusive cluster end of the line starting at start
// within limit (width + 1e-3), matching DirectWrite's float32 line accumulation
// and hanging-whitespace rules.
func (w *dwWhole) nextBreak(start int, limit float32) int {
	flags := w.flags
	widths := w.advances
	if !w.oneToOne {
		widths = w.widths
	}
	n := len(flags)
	var lineW float32
	lastBreak := -1
	for k := start; k < n; k++ {
		fl := flags[k]
		cw := widths[k]
		if k > start && fl&clusterIsWhitespace == 0 && lineW+cw > limit {
			if lastBreak > start {
				return lastBreak
			}
			end := k
			for end < n && flags[end]&clusterIsWhitespace != 0 {
				end++
			}
			return end
		}
		lineW += cw
		if fl&clusterCanWrapLineAfter != 0 {
			lastBreak = k + 1
		}
	}
	return n
}

// shapeWhole shapes text into one unwrapped DirectWrite layout and extracts
// its cluster metrics, unwrapped runs, and glyphs. It returns nil if the
// layout cannot be wrapped purely from one line (e.g., RTL runs, soft hyphens,
// newlines, zero-glyph clusters, or non-monotonic cluster maps).
func (e *dwrite) shapeWhole(text []rune, style Style) *dwWhole {
	format := e.format(style)
	if format == 0 || len(text) == 0 {
		return nil
	}
	e.u16, e.index = appendUTF16(e.u16[:0], e.index[:0], text)
	u16, index := e.u16, e.index
	var objects layoutObjects
	defer objects.unpin()
	var layout uintptr
	hr := method[func(this uintptr, text *uint16, n uint32, format uintptr, width, height float32, out *uintptr) uintptr](e.factory, factoryCreateTextLayout)(
		e.factory, &u16[0], uint32(len(u16)), format, 0, maxLayoutHeight, &layout)
	if failed(hr) {
		return nil
	}
	defer release(layout)
	call(layout, formatSetWordWrapping, wordWrappingNoWrap)
	e.typeset(&objects, layout, style, nil, text)

	e.hit.count = 0
	dclusters := growTo(e.clusters, len(u16))
	e.clusters = dclusters
	hr = call(layout, layoutGetClusterMetrics, uintptr(unsafe.Pointer(&dclusters[0])), uintptr(len(dclusters)), uintptr(unsafe.Pointer(&e.hit.count)))
	if uint32(hr) == errNotSufficientBuffer && e.hit.count > 0 {
		dclusters = growTo(e.clusters, int(e.hit.count))
		e.clusters = dclusters
		hr = call(layout, layoutGetClusterMetrics, uintptr(unsafe.Pointer(&dclusters[0])), uintptr(len(dclusters)), uintptr(unsafe.Pointer(&e.hit.count)))
	}
	if failed(hr) || e.hit.count == 0 {
		return nil
	}
	dclusters = dclusters[:e.hit.count]
	for _, dc := range dclusters {
		if dc.flags&(clusterIsNewline|clusterIsSoftHyphen|clusterIsRightToLeft) != 0 || dc.length == 0 {
			return nil
		}
	}

	runs := e.drawLayoutRuns(layout)
	if len(runs) == 0 {
		return nil
	}
	totalGlyphs := 0
	uPos := 0
	for _, r := range runs {
		if r.rtl || r.n == 0 || len(r.glyphs) == 0 || int(r.pos) != uPos || len(r.clusters) != int(r.n) {
			return nil
		}
		totalGlyphs += len(r.glyphs)
		uPos += int(r.n)
	}
	if uPos != len(u16) || totalGlyphs == 0 {
		return nil
	}

	nClusters := len(dclusters)
	fast := nClusters == len(text) && totalGlyphs == len(text) && len(u16) == len(text)
	w := &dwWhole{
		runFonts: make([]*Font, len(runs)),
		runEnds:  make([]uint32, len(runs)),
		ids:      make([]uint32, totalGlyphs),
		advances: make([]float32, totalGlyphs),
		flags:    make([]uint8, nClusters),
		oneToOne: fast,
	}
	if !fast {
		w.starts = make([]uint32, nClusters+1)
		w.glyphs = make([]uint32, nClusters+1)
		w.widths = make([]float32, nClusters)
	}
	dropFast := func(filledClusters int) {
		if !w.oneToOne {
			return
		}
		w.oneToOne = false
		w.starts = make([]uint32, nClusters+1)
		w.glyphs = make([]uint32, nClusters+1)
		w.widths = make([]float32, nClusters)
		for k := range filledClusters {
			w.starts[k] = uint32(k)
			w.glyphs[k] = uint32(k)
			w.widths[k] = w.advances[k]
		}
	}
	ensureExtras := func(curRid, filledGlyphs int) {
		if w.extras != nil {
			return
		}
		w.extras = make([]dwGlyphExtra, totalGlyphs)
		ri := 0
		for k := range filledGlyphs {
			for ri < curRid && int(w.glyphs[w.runEnds[ri]]) <= k {
				ri++
			}
			w.extras[k].font = w.runFonts[ri]
		}
	}

	clIdx := 0
	gOut := 0
	glyphMark := len(e.shapeScratch.glyphs)
	restoreScratch := func() {
		if glyphMark <= len(e.shapeScratch.glyphs) {
			e.shapeScratch.glyphs = e.shapeScratch.glyphs[:glyphMark]
		} else {
			e.shapeScratch.glyphs = e.shapeScratch.glyphs[:0]
		}
	}
	var singleFont *Font
	sameMetrics := true
	checkCircle := slices.ContainsFunc(text, isMark)
	for rid, r := range runs {
		sr, _ := e.run(layout, u16, r, 0, index)
		f := sr.font
		if f == nil {
			restoreScratch()
			return nil
		}
		var runCircle uint32
		if checkCircle && f.native != 0 {
			runCircle = uint32(e.circleGlyph(f.native))
		}
		w.runFonts[rid] = f
		if rid == 0 {
			singleFont = f
		} else if sameMetrics && f != singleFont && (f.Ascent != singleFont.Ascent || f.Descent != singleFont.Descent) {
			sameMetrics = false
		}
		runU0, runU1 := int(r.pos), int(r.pos+r.n)
		u := runU0
		prevG1 := 0
		for clIdx < nClusters && u < runU1 {
			dc := dclusters[clIdx]
			clEndU := u + int(dc.length)
			if clEndU > runU1 {
				restoreScratch()
				return nil
			}
			g0 := int(r.clusters[u-runU0])
			g1 := len(sr.glyphs)
			if clEndU < runU1 {
				g1 = int(r.clusters[clEndU-runU0])
			}
			// Reject non-monotonic cluster maps or zero-glyph clusters.
			if g0 != prevG1 || g1 <= g0 || g1 > len(sr.glyphs) {
				restoreScratch()
				return nil
			}
			for ku := u + 1; ku < clEndU; ku++ {
				if int(r.clusters[ku-runU0]) != g0 {
					restoreScratch()
					return nil
				}
			}
			prevG1 = g1
			rStart := index[u]
			clGStart := gOut
			if w.oneToOne && (dc.length != 1 || g1-g0 != 1 || rStart != clIdx || gOut != clIdx) {
				dropFast(clIdx)
			}
			if !w.oneToOne {
				w.starts[clIdx] = uint32(rStart)
				w.glyphs[clIdx] = uint32(clGStart)
				w.widths[clIdx] = dc.width
			}
			var advSum float32
			for gi := g0; gi < g1; gi++ {
				g := sr.glyphs[gi]
				if g.RTL || g.Cluster != rStart {
					restoreScratch()
					return nil
				}
				if checkCircle && isMark(text[rStart]) {
					cid := runCircle
					if g.Font != f {
						if g.Font != nil && g.Font.native != 0 {
							cid = uint32(e.circleGlyph(g.Font.native))
						} else {
							cid = 0
						}
					}
					if cid != 0 && g.ID == cid {
						restoreScratch()
						return nil
					}
				}
				var ao float32
				if r.offsets != nil {
					ao = r.offsets[gi].advanceOffset
				}
				if g.Y != 0 || ao != 0 || g.Font != f {
					if w.oneToOne {
						dropFast(clIdx)
						w.starts[clIdx] = uint32(rStart)
						w.glyphs[clIdx] = uint32(clGStart)
						w.widths[clIdx] = dc.width
					}
					ensureExtras(rid, gOut)
				}
				w.ids[gOut] = g.ID
				w.advances[gOut] = g.Advance
				if w.extras != nil {
					w.extras[gOut] = dwGlyphExtra{font: g.Font, y: g.Y, advOff: ao}
				}
				advSum += g.Advance
				gOut++
			}
			if math.Abs(float64(advSum-dc.width)) > wrapTolerance {
				restoreScratch()
				return nil
			}
			if w.oneToOne && advSum != dc.width {
				dropFast(clIdx)
				w.starts[clIdx] = uint32(rStart)
				w.glyphs[clIdx] = uint32(clGStart)
				w.widths[clIdx] = dc.width
			}
			w.flags[clIdx] = uint8(dc.flags & (clusterCanWrapLineAfter | clusterIsWhitespace))
			u = clEndU
			clIdx++
		}
		// Reuse scratch glyph room across runs while populating w.
		restoreScratch()
		if u != runU1 || prevG1 != len(sr.glyphs) {
			return nil
		}
		w.runEnds[rid] = uint32(clIdx)
	}
	if clIdx != nClusters || gOut != totalGlyphs {
		return nil
	}
	if !w.oneToOne {
		w.starts[nClusters] = uint32(len(text))
		w.glyphs[nClusters] = uint32(totalGlyphs)
	}
	if sameMetrics {
		w.singleFont = singleFont
	}
	return w
}

// endFrame lets go of the texts that stopped wrapping again.
func (e *dwrite) endFrame() {
	e.frame++
	for k, t := range e.wholes {
		if e.frame-t.used > keptWholeFrames {
			delete(e.wholes, k)
		}
	}
	e.dropShapingBufs(false)
}

// releaseShaping lets go of all texts kept, as windows go idle.
func (e *dwrite) releaseShaping() {
	clear(e.wholes)
	e.dropShapingBufs(false)
}

// measureWrappedLines counts the lines text wraps into at width from its
// one line, kept by wrapWhole, allocating nothing (heightMeasurer). It
// reports false where shape would not wrap the text from that line, as
// before the font's first wrappings were checked against DirectWrite's, or
// when lines of a multi-font paragraph have differing ascent/descent metrics.
func (e *dwrite) measureWrappedLines(text []rune, style Style, width float32, rtl, wholeWords bool) (int, *Font, bool) {
	// As shape tries them: short ASCII (including numbers) is put together
	// otherwise.
	if !wrapsFromWhole(text, style, nil, width, rtl, wholeWords) || mayBeASCII(text, style, nil, rtl) {
		return 0, nil, false
	}
	family, custom := e.family(style.Family)
	format := formatKey{style.Family, family, custom, style.weight(), style.Italic, style.FontSize(), style.Lang}
	f := e.wrapFonts[format]
	if f == nil || f.disagreed || f.checked < wrapCheckedFirst {
		return 0, nil, false
	}
	kept := e.wholes[wholeKey{format, textHash(e.textSeed, text)}]
	if kept == nil || kept.whole == nil || !slices.Equal(kept.text, text) {
		return 0, nil, false
	}
	kept.used = e.frame
	w := kept.whole
	n := len(w.flags)
	limit := width + 1e-3
	if w.singleFont != nil || (style.ExactLineHeight && style.LineHeight > 0) {
		lines := 0
		for start := 0; start < n; {
			start = w.nextBreak(start, limit)
			lines++
		}
		return lines, w.singleFont, true
	}
	// Multi-font paragraph without exact line height: MeasureHeight assumes
	// every line has the same height (max(m, runFont)). Succeed only if every
	// wrapped line resolves to the exact same (ascent, descent) represented by
	// a single font (or the base style font alone).
	m := metricsOf(e.font(style), style)
	lines := 0
	runIdx := 0
	var wantA, wantD float32
	var wantFont *Font
	for start := 0; start < n; {
		end := w.nextBreak(start, limit)
		la, ld := m.ascent, m.descent
		for int(w.runEnds[runIdx]) <= start {
			runIdx++
		}
		rStart := runIdx
		for ri := runIdx; ri < len(w.runEnds); ri++ {
			rf := w.runFonts[ri]
			la = max(la, rf.Ascent)
			ld = max(ld, rf.Descent)
			if int(w.runEnds[ri]) >= end {
				runIdx = ri
				break
			}
		}
		if lines == 0 {
			wantA, wantD = la, ld
			if la != m.ascent || ld != m.descent {
				for ri := rStart; ri <= runIdx; ri++ {
					rf := w.runFonts[ri]
					if max(m.ascent, rf.Ascent) == la && max(m.descent, rf.Descent) == ld {
						wantFont = rf
						break
					}
				}
				if wantFont == nil {
					return 0, nil, false
				}
			}
		} else if la != wantA || ld != wantD {
			return 0, nil, false
		}
		lines++
		start = end
	}
	return lines, wantFont, true
}
