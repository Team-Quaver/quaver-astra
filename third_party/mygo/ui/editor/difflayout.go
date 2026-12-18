package editor

import (
	"math"
	"math/bits"
	"slices"
	"sort"
	"strings"

	"github.com/egoist/mygo/internal/rope"
)

// diffPrepared is what the blocks and hidden lines were made of.
type diffPrepared struct {
	version  uint64
	expandV  int
	layout   DiffLayout
	context  int
	anns     uint64 // the annotations' sides, lines and heights, hashed
	wrapsA   uint64
	wrapsB   uint64
	lh       float32
	wrap     bool
	expAll   bool
	inline   DiffInline
	nOld     int
	nNew     int
	editable bool // which shows the line after a final newline (shownLines)
	// unaligned lays the sides out each as high as its own lines.
	unaligned bool
}

// diffGap is a run of unchanged lines between hunks, from the old line
// a and the new line b, n lines; hidden says which of them collapse.
type diffGap struct {
	a, b, n      int
	hideA, hideB int // where the hidden lines start in the old and new text
	hidden       int
	before       bool // before the first hunk
	after        bool // after the last
}

const diffSeparatorHeight = 32

// prepare makes the hidden lines and the blocks of each side, again only
// when what they come of changed.
func (d *DiffState) prepare() {
	d.model.update()
	d.markEnds()
	unified := d.Layout == DiffUnified
	edA, edB := &d.eds[0], &d.eds[1]
	viewA := &edA.view
	if unified {
		viewA = &d.oldView
	}
	viewB := &edB.view
	key := diffPrepared{version: d.model.version, expandV: d.expandV, layout: d.Layout, context: d.context(), anns: annotationsKey(d.Annotations),
		wrapsA: viewA.heights.wraps.version, wrapsB: viewB.heights.wraps.version, lh: viewB.lineHeight, wrap: d.Wrap,
		expAll: d.ExpandUnchanged, inline: d.Inline, nOld: viewA.text.LineCount(), nNew: viewB.text.LineCount(), editable: d.Editable,
		unaligned: d.unaligned()}
	if d.prepared == key {
		return
	}
	// Measure the wraps of the lines of the hunks, which spacers align.
	if !d.Wrap {
		d.wrapBounds = [2]diffWrapBounds{}
	} else {
		// Store only changed lines, in hunk order. A new model version
		// can move the hunks even when this side of the diff is unchanged.
		var na, nb int
		for _, h := range d.model.hunks {
			na += h.A1 - h.A0
			nb += h.B1 - h.B0
		}
		a := d.wrapBounds[0].scratch(viewA, na, d.model.version)
		b := d.wrapBounds[1].scratch(viewB, nb, d.model.version)
		for _, h := range d.model.hunks {
			for i := h.A0; i < h.A1; i++ {
				viewA.wrapLineNow(i, &a)
			}
			for i := h.B0; i < h.B1; i++ {
				viewB.wrapLineNow(i, &b)
			}
		}
		key.wrapsA, key.wrapsB = viewA.heights.wraps.version, viewB.heights.wraps.version
	}
	d.prepared = key
	nA, nB := d.shownLines(viewA.text, true), d.shownLines(viewB.text, false)
	gaps := d.gaps(nA, nB)
	d.gapList = gaps
	lh := viewB.lineHeight
	var hideA, hideB []lineSpan
	var blkA, blkB []block
	// Blocks below a line that go after its annotations, as the separator
	// of the lines after the last change.
	var lateA, lateB []block
	for gi, g := range gaps {
		if g.hidden <= 0 {
			continue
		}
		hideA = append(hideA, lineSpan{g.hideA, g.hideA + g.hidden - 1})
		hideB = append(hideB, lineSpan{g.hideB, g.hideB + g.hidden - 1})
		sep := func(n, from, total int) block {
			b := block{kind: blockSeparator, height: diffSeparatorHeight, from: from, to: from + g.hidden, hunk: gi, id: g.a}
			if from+g.hidden < total {
				b.line = from + g.hidden
			} else {
				b.line, b.below = max(0, from-1), true
			}
			return b
		}
		for _, side := range []struct {
			blks, late *[]block
			from, n    int
		}{{&blkA, &lateA, g.hideA, nA}, {&blkB, &lateB, g.hideB, nB}} {
			b := sep(gi, side.from, side.n)
			if b.below {
				*side.late = append(*side.late, b)
			} else {
				*side.blks = append(*side.blks, b)
			}
		}
	}
	// With connectors, the side of a file added or deleted keeps its one
	// empty line, unnumbered: the line across it marks where the other
	// side's lines would go, as the lines across any change a side lacks.
	if !(d.unaligned() && nA == 0 && len(d.model.hunks) > 0) {
		hideA = hideEnd(hideA, nA, viewA.text.LineCount())
	}
	if !(d.unaligned() && nB == 0 && len(d.model.hunks) > 0) {
		hideB = hideEnd(hideB, nB, viewB.text.LineCount())
	}
	// A patch's hunks under their headers: above their first line, or,
	// for a hunk with no lines left on a side, below its last line, after
	// what the hunk before puts there (late).
	if pt := d.partial; pt != nil {
		header := func(blks, late *[]block, start, n, k int, h string) {
			b := block{kind: blockHeader, height: diffSeparatorHeight, line: start, hunk: k, id: h}
			if start >= n {
				b.line, b.below = max(0, n-1), true
				*late = append(*late, b)
				return
			}
			*blks = append(*blks, b)
		}
		for k, h := range pt.headers {
			header(&blkA, &lateA, pt.oldStarts[k], viewA.text.LineCount(), k, h)
			header(&blkB, &lateB, pt.newStarts[k], viewB.text.LineCount(), k, h)
		}
	}
	anns := [2]map[int]float32{{}, {}}
	for _, a := range d.Annotations {
		anns[a.Side][a.Line] += a.Height
	}
	rowsOf := func(v *view, line int) float32 { return float32(v.heights.wraps.rows(line)) * lh }
	if unified {
		// The tops of the deleted lines, which painting them starts at the
		// first in view with, rather than at the first of a run as long as
		// a file deleted.
		d.deletedTops = slices.Grow(d.deletedTops[:0], len(d.model.hunks))[:len(d.model.hunks)]
		for hi, h := range d.model.hunks {
			tops := d.deletedTops[hi][:0]
			if h.A1 > h.A0 {
				var height float32
				var top float64
				for i := h.A0; i < h.A1; i++ {
					tops = append(tops, top)
					dy := rowsOf(viewA, i) + anns[DiffOld][i]
					height += dy
					top += float64(dy)
				}
				tops = append(tops, top)
				b := block{kind: blockDeleted, height: height, from: h.A0, to: h.A1, hunk: hi}
				b.line, b.below = deletedAt(h.B0, nB)
				blkB = append(blkB, b)
			}
			d.deletedTops[hi] = tops
		}
		// The old text's annotations on unchanged lines go under the same
		// lines of the new text, as only those show.
		for line, height := range anns[DiffOld] {
			if nl, ok := d.model.newLineOf(line); ok {
				anns[DiffNew][nl] += height
			}
		}
		for line, height := range anns[DiffNew] {
			blkB = append(blkB, block{kind: blockAnnotation, line: line, below: true, height: height, id: line})
		}
		d.setSide(1, hideB, sticky(append(blkB, lateB...)))
		return
	}
	// Side by side: walk the rows of each hunk, the shorter side's lines
	// pushed down by the offset pairing them best, each row as high as
	// the higher side's line and annotations there, fillers where a side
	// has no line.
	type side struct {
		v     *view
		blks  *[]block
		ann   map[int]float32
		n     int
		shown int
	}
	sides := [2]side{{viewA, &blkA, anns[DiffOld], viewA.text.LineCount(), nA}, {viewB, &blkB, anns[DiffNew], viewB.text.LineCount(), nB}}
	emitAnn := func(s side, line int, extra float32) {
		if extra > 0 && line >= 0 {
			*s.blks = append(*s.blks, block{kind: blockSpacer, line: line, below: true, height: extra})
		}
	}
	// Sides as wide as each other wrap an identical unchanged line alike;
	// sides the line between them made unlike (SplitPercent), or unchanged
	// lines differing in whitespace (IgnoreWhitespace), can wrap to
	// different numbers of rows, and the side with fewer leaves the room
	// of the others under it, as under an annotation. Collapsed lines take
	// no room on either side.
	alignRows := d.Wrap && (viewA.wrapWidth != viewB.wrapWidth || d.model.ignoreWhitespace)
	hidden := func(line int) bool {
		i := sort.Search(len(hideA), func(i int) bool { return hideA[i].to >= line })
		return i < len(hideA) && hideA[i].from <= line
	}
	prevA, prevB := 0, 0
	unchanged := func(a0, b0, n int) {
		// Annotations on unchanged lines leave room on the other side,
		// those of collapsed lines none: they go with their lines.
		for i := range n {
			ha, hb := sides[0].ann[a0+i], sides[1].ann[b0+i]
			var ra, rb float32
			if alignRows && !hidden(a0+i) {
				ra, rb = rowsOf(viewA, a0+i), rowsOf(viewB, b0+i)
			}
			if ha == 0 && hb == 0 && ra == rb || hidden(a0+i) {
				continue
			}
			hmax := max(ra+ha, rb+hb)
			if ha > 0 {
				*sides[0].blks = append(*sides[0].blks, block{kind: blockAnnotation, line: a0 + i, below: true, height: ha, id: a0 + i})
			}
			if hb > 0 {
				*sides[1].blks = append(*sides[1].blks, block{kind: blockAnnotation, line: b0 + i, below: true, height: hb, id: b0 + i})
			}
			emitAnn(sides[0], a0+i, hmax-ra-ha)
			emitAnn(sides[1], b0+i, hmax-rb-hb)
		}
	}
	for hi, h := range d.model.hunks {
		unchanged(prevA, prevB, h.A0-prevA)
		prevA, prevB = h.A1, h.B1
		nA, nB := h.A1-h.A0, h.B1-h.B0
		if d.unaligned() {
			// Each side keeps its own lines and the room of their
			// annotations, with no filler across from the other's: the
			// band between the sides joins them (paintBridge).
			for s, n0 := range [2]int{h.A0, h.B0} {
				for i := range [2]int{nA, nB}[s] {
					if a := sides[s].ann[n0+i]; a > 0 {
						*sides[s].blks = append(*sides[s].blks, block{kind: blockAnnotation, line: n0 + i, below: true, height: a, id: n0 + i})
					}
				}
			}
			continue
		}
		off := 0
		if nA > 0 && nB > 0 && nA != nB {
			off = d.model.wordsOf(hi, d.Inline).offset
		}
		rows := max(nA, nB)
		lineOf := func(s int, r int) int {
			n0, n := h.A0, nA
			if s == 1 {
				n0, n = h.B0, nB
			}
			k := r
			if n < rows {
				k = r - off
			}
			if k < 0 || k >= n {
				return -1
			}
			return n0 + k
		}
		var filler [2]float32
		var lastLine [2]int
		lastLine[0], lastLine[1] = -1, -1

		// A pure insertion or deletion without annotations needs just one
		// spacer on the empty side. Sum in row order to preserve rounding.
		if d.Wrap && (nA == 0 || nB == 0) && len(d.Annotations) == 0 {
			side, first := 0, h.A0
			if nA == 0 {
				side, first = 1, h.B0
			}
			for i := range rows {
				filler[1-side] += rowsOf(sides[side].v, first+i)
			}
			rows = 0
		}
		for r := range rows {
			var hs [2]float32
			var ls [2]int
			for s := range 2 {
				ls[s] = lineOf(s, r)
				if ls[s] >= 0 {
					hs[s] = rowsOf(sides[s].v, ls[s]) + sides[s].ann[ls[s]]
				}
			}
			hmax := max(hs[0], hs[1])
			for s := range 2 {
				sd := sides[s]
				if ls[s] < 0 {
					filler[s] += hmax
					continue
				}
				if filler[s] > 0 {
					*sd.blks = append(*sd.blks, block{kind: blockSpacer, line: ls[s], height: filler[s], from: 1, hunk: hi})
					filler[s] = 0
				}
				if a := sd.ann[ls[s]]; a > 0 {
					*sd.blks = append(*sd.blks, block{kind: blockAnnotation, line: ls[s], below: true, height: a, id: ls[s]})
				}
				emitAnn(sd, ls[s], hmax-hs[s])
				lastLine[s] = ls[s]
			}
		}
		for s := range 2 {
			if filler[s] <= 0 {
				continue
			}
			sd := sides[s]
			b := block{kind: blockSpacer, height: filler[s], from: 1, hunk: hi}
			pos := h.A0
			if s == 1 {
				pos = h.B0
			}
			switch {
			case lastLine[s] >= 0:
				b.line, b.below = lastLine[s], true
			case sd.shown == 0:
				// An empty text, which shows no line: above its hidden
				// one, so that the side ends where the other does.
				b.line = 0
			case pos < sd.n && !(s == 0 && nA == 0 && pos == sd.n-1 && d.noLines(sides[0].v.text, true)):
				b.line = pos
			default:
				b.line, b.below = max(0, sd.n-1), true
			}
			*sd.blks = append(*sd.blks, b)
		}
	}
	unchanged(prevA, prevB, min(sides[0].n-prevA, sides[1].n-prevB))
	d.setSide(0, hideA, sticky(append(blkA, lateA...)))
	d.setSide(1, hideB, sticky(append(blkB, lateB...)))
}

// sticky keeps the blocks that stand for lines, as separators, deleted
// lines and fillers, where their line is hidden, as with no context
// lines; annotations go with the line they are under.
func sticky(blks []block) []block {
	for i := range blks {
		if blks[i].kind != blockAnnotation {
			blks[i].sticky = true
		}
	}
	return blks
}

// setSide gives side i its hidden lines and blocks, keeping those it has
// when they are the same, as typing within a line leaves them: the
// heights take them without work, and the view, whose separators and
// buttons stand on them, is not built again (blocksV). The hidden lines
// keep a version of theirs (hideV), for what follows only them, as the
// diff's find does.
func (d *DiffState) setSide(i int, hide []lineSpan, blks []block) {
	// Canonicalize once per preparation, so heights can compare values
	// without sorting again. Preserve same-place separators, annotations
	// and late blocks in their original order.
	slices.SortStableFunc(blks, compareBlockPosition)
	s := &d.sides[i]
	if !slices.Equal(s.hide, hide) {
		s.hide, s.hideV = hide, s.hideV+1
	}
	if !slices.Equal(s.blks, blks) {
		s.blks = blks
		d.blocksV++
	}
}

type diffWrapBounds struct {
	version uint64
	text    rope.Text
	tab     int
	faces   [tokenKinds]uint8
	hlGen   int
	lines   []wrapHint
}

// A bit at i means a row may break before byte i. Zero size means
// unknown; a measured line stores its displayed length plus one.
type wrapHint struct {
	breaks        [2]uint64
	size, leading uint8
	// plain is set for a line without faces, which wrapBreaks keeps
	// whole when its cells multiplied out fit the width.
	plain bool
}

func (c *diffWrapBounds) scratch(v *view, n int, version uint64) wrapScratch {
	cell := v.widths.mono
	if n < 128 || n > 16384 || cell <= 0 || v.tabSize < 1 || len(v.inlays)+len(v.repls) != 0 || len(v.faceTable) > 256 {
		*c = diffWrapBounds{}
		return wrapScratch{}
	}
	// Require exact advances even when syntax highlighting changes faces.
	for i := 0; i < max(1, len(v.faceTable)); i++ {
		for _, w := range v.widthsOf(uint8(i)).ascii[32:127] {
			if w != cell {
				*c = diffWrapBounds{}
				return wrapScratch{}
			}
		}
	}
	if c.version != version || len(c.lines) != n || c.tab != v.tabSize || c.faces != v.faces || c.hlGen != v.hlGen || !c.text.Same(v.text) {
		c.version = version
		c.tab, c.text = v.tabSize, v.text
		c.faces, c.hlGen = v.faces, v.hlGen
		if cap(c.lines) < n || cap(c.lines) > 2*n {
			c.lines = make([]wrapHint, n)
		} else {
			c.lines = c.lines[:n]
			clear(c.lines)
		}
	}
	return wrapScratch{hints: c.lines, first: v.diffColumns(0)}
}

// Compute candidate breaks once from displayed text, after tab expansion.
func (h *wrapHint) init(s string, plain bool) {
	if len(s) > 128 {
		return
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 32 || s[i] > 126 {
			return
		}
		if i > 0 && canBreak(rune(s[i-1]), rune(s[i])) {
			h.breaks[i/64] |= 1 << (i % 64)
		}
	}
	h.size = uint8(len(s) + 1)
	h.leading = uint8(len(s) - len(strings.TrimLeft(s, " ")))
	h.plain = plain
}

// Match rowEnd rounding, including when a single glyph exceeds the width.
func (v *view) diffColumns(x float32) int {
	n := 0
	for n < 128 && (n == 0 || x+v.widths.mono <= v.wrapWidth) {
		x += v.widths.mono
		n++
	}
	return n
}

func (h *wrapHint) rows(v *view, first int) int {
	n := int(h.size) - 1
	cell := v.widths.mono
	if n <= first || h.plain && float32(n)*cell <= v.wrapWidth {
		return 1
	}
	indent := float32(0)
	if v.wrapIndentMode != WrapIndentNone {
		indent = float32(h.leading) * cell
		if v.wrapIndentMode == WrapIndentDeeper {
			indent += float32(v.tabSize) * cell
		}
		indent = min(indent, v.wrapWidth/2)
	}
	start, rows := 0, 1
	next := first
	if indent > 0 {
		next = v.diffColumns(indent)
	}
	for end := first; end < n; end = start + next {
		last := bits.Len64(h.breaks[0]&((uint64(1)<<(end+1))-1)) - 1
		if end >= 64 {
			if b := bits.Len64(h.breaks[1] & ((uint64(1) << (end - 63)) - 1)); b > 0 {
				last = 63 + b
			}
		}
		if last > start {
			end = last
		}
		start = end
		rows++
	}
	return rows
}

type wrapScratch struct {
	next  int
	first int
	hints []wrapHint
	toks  []Token
	segs  []dispSeg
	faces []faceRun
}

// wrapLineNow measures the wraps of a line, if not yet, as laying it out
// would, with its faces, but without shaping it (wrapBreaks without fit,
// which laying it out may find a row more than): a diff measures the lines
// of all its changes at each width the window is resized through, most of
// them out of view, and shaping them took most of the time. A line laid
// out already keeps its rows.
func (v *view) wrapLineNow(i int, scratch *wrapScratch) {
	// Advance even when a visible line has already been laid out.
	slot := scratch.next
	scratch.next++
	w := &v.heights.wraps
	if !w.on || i < 0 || i >= len(w.extra) || w.extra[i] != wrapUnknown {
		return
	}
	if l, ok := v.lines.m[i]; ok {
		w.set(i, len(l.rows))
		return
	}
	if slot < len(scratch.hints) && scratch.hints[slot].size > 0 && v.wrapWidth > 0 {
		w.set(i, scratch.hints[slot].rows(v, scratch.first))
		return
	}
	l := &lineLayout{n: i, start: v.text.LineStart(i)}
	l.text = v.text.Slice(l.start, v.text.LineEnd(i))
	l.toks, l.exact = v.tokens(i, l.text, scratch.toks)
	scratch.toks = l.toks[:0]
	l.segs = scratch.segs
	v.display(l)
	if l.segs != nil {
		scratch.segs = l.segs[:0]
	}
	if v.styled || len(l.reps) > 0 {
		l.faces = v.facesOf(l, scratch.faces)
		scratch.faces = l.faces[:0]
	}
	if l.exact && slot < len(scratch.hints) {
		scratch.hints[slot].init(l.disp, len(l.faces) == 0)
	}
	w.set(i, len(v.wrapBreaks(l.disp, l.faces, false))+1)
}

// shownLines returns how many lines of a side's text the diff shows. A
// diff that cannot be edited ends at the text's final newline, as git
// diff does, leaving out the empty line the editor starts after it,
// which its lines, compared with their line feeds, do not count, and
// shows none of a text with no lines (noLines), as of a file added or
// deleted, whose editor keeps that one line. An editable one shows it, as
// there is where typing adds a line.
func (d *DiffState) shownLines(text rope.Text, old bool) int {
	n := text.LineCount()
	switch {
	case d.Editable:
		return n
	case d.noLines(text, old):
		return 0
	case n < 2 || text.LineStart(n-1) != text.Len():
		return n
	}
	return n - 1
}

// noLines reports whether the text of the old side or the new has no
// lines: it is empty, and not a patch's text of one empty line. Texts
// edited since SetPatch, which compares them anew, count as any.
func (d *DiffState) noLines(text rope.Text, old bool) bool {
	pt := d.partial
	switch {
	case text.Len() > 0:
		return false
	case pt == nil || pt.old.Version() != pt.oldVer || pt.new.Version() != pt.newVer:
		return true
	case old:
		return !pt.oldBlank
	}
	return !pt.newBlank
}

// deletedAt returns where a unified view puts a change's deleted lines,
// whose first new line is b0, in a new text showing n lines: above b0.
// Lines deleted after the last line shown, as from the end of a text with
// a final newline, whose empty line after it is hidden, go under that
// last line; those of a file deleted, whose empty text shows none, above
// its hidden line.
func deletedAt(b0, n int) (line int, below bool) {
	switch {
	case b0 < n:
		return b0, false
	case n == 0:
		return 0, false
	}
	return n - 1, true
}

// markEnds marks the last line of each side whose text does not end
// with a newline, after its text and muted, as git diff's "\ No newline
// at end of file" does, where the diff is not editable.
func (d *DiffState) markEnds() {
	d.eds[0].view.markEnd(d.noNewlineAtEnd(d.eds[0].view.text, true), d.endMark)
	d.oldView.markEnd(d.noNewlineAtEnd(d.oldView.text, true), d.endMark)
	d.eds[1].view.markEnd(d.noNewlineAtEnd(d.eds[1].view.text, false), d.endMark)
}

// noNewlineAtEnd reports whether the text of a side ends without a
// newline, which a diff that is not editable marks: a patch's own texts
// by its "\ No newline at end of file" lines, as they end without one
// either way. An empty text has no line to mark.
func (d *DiffState) noNewlineAtEnd(text rope.Text, old bool) bool {
	switch {
	case d.Editable || text.Len() == 0:
		return false
	case d.partial != nil && old:
		return d.partial.oldNoEOL
	case d.partial != nil:
		return d.partial.newNoEOL
	}
	return text.LineStart(text.LineCount()-1) != text.Len()
}

// markEnd shows mark at the end of the text, or takes it away.
func (v *view) markEnd(on bool, mark string) {
	i := slices.IndexFunc(v.inlays, func(in inlay) bool { return in.kind == inlayNoNewline })
	if i >= 0 && on && v.inlays[i].at == v.text.Len() && v.inlays[i].text == mark || i < 0 && !on {
		return
	}
	old := v.keepInlays()
	if i >= 0 {
		v.inlays = slices.Delete(v.inlays, i, i+1)
	}
	if on {
		v.inlays = append(v.inlays, inlay{at: v.text.Len(), text: mark, kind: inlayNoNewline})
		sortInlays(v.inlays)
	}
	v.inlaysChanged(old)
	v.lines.m = nil
}

// hideEnd hides the lines of a side from shown to its last, total - 1,
// joining the hidden lines that end right before them.
func hideEnd(hide []lineSpan, shown, total int) []lineSpan {
	if shown >= total {
		return hide
	}
	if k := len(hide) - 1; k >= 0 && hide[k].to == shown-1 {
		hide[k].to = total - 1
		return hide
	}
	return append(hide, lineSpan{shown, total - 1})
}

// gaps returns the runs of unchanged lines and which of them collapse.
func (d *DiffState) gaps(nOld, nNew int) []diffGap {
	hunks := d.model.hunks
	if len(hunks) == 0 || d.partial != nil {
		return nil
	}
	ctx := d.context()
	var out []diffGap
	pa, pb := 0, 0
	for i := 0; i <= len(hunks); i++ {
		na, nb := nOld, nNew
		if i < len(hunks) {
			na, nb = hunks[i].A0, hunks[i].B0
		}
		n := nb - pb
		if na-pa != n {
			n = min(n, na-pa)
		}
		g := diffGap{a: pa, b: pb, n: n, before: i == 0, after: i == len(hunks)}
		if !d.ExpandUnchanged && n > 0 {
			top, bottom := ctx, ctx
			if g.before {
				top = 0
			}
			if g.after {
				bottom = 0
			}
			// And the lines expanded at either edge.
			if top < n {
				if end := d.revealedAt(pa + top); end >= 0 {
					top = min(n, end+1-pa)
				}
			}
			if bottom < n {
				if first := d.revealedBefore(pa + n - 1 - bottom); first >= 0 {
					bottom = min(n, pa+n-first)
				}
			}
			hidden := n - top - bottom
			// One line alone shows rather than collapsing.
			if hidden > 1 {
				g.hidden = hidden
				g.hideA, g.hideB = pa+top, pb+top
			}
		}
		out = append(out, g)
		if i < len(hunks) {
			pa, pb = hunks[i].A1, hunks[i].B1
		}
	}
	return out
}

func (d *DiffState) annotationHeight(side DiffSide, line int) float32 {
	var h float32
	for _, a := range d.Annotations {
		if a.Side == side && a.Line == line {
			h += a.Height
		}
	}
	return h
}

// annotationsKey hashes what of the annotations places the blocks: their
// sides, lines and heights (FNV-1a).
func annotationsKey(anns []DiffAnnotation) uint64 {
	h := uint64(14695981039346656037)
	mix := func(v uint64) {
		for range 8 {
			h ^= v & 0xff
			h *= 1099511628211
			v >>= 8
		}
	}
	mix(uint64(len(anns)))
	for _, a := range anns {
		mix(uint64(a.Side))
		mix(uint64(a.Line))
		mix(uint64(math.Float32bits(a.Height)))
	}
	return h
}

// A single row that still fits has the same shaped text at the new width.
// Keep only exact lines without width-dependent inline decorations.
func (v *view) resizeDiffWrap(width float32) {
	previous := v.lines.m
	old := v.wrapWidth
	v.setWrap(true, width)
	if old == v.wrapWidth || v.wrapWidth <= 0 || len(v.inlays) != 0 || len(v.repls) != 0 {
		return
	}
	for i, l := range previous {
		if !l.exact || len(l.rows) != 1 || len(l.disp) > 128 || !v.summed(l.disp, l.faces, 0, len(l.disp)) || len(v.wrapBreaks(l.disp, l.faces, true)) != 0 {
			delete(previous, i)
			continue
		}
		v.heights.wraps.set(i, 1)
		v.measured.set(i, l.width)
	}
	v.lines.m = previous
}
