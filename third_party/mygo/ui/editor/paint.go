package editor

import (
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// frame is what painting a frame of an editor works out once: the
// lines in view and what highlights them.
type frame struct {
	first, last int
	matches     []diffRange
	current     diffRange
	// texts are the app's text backgrounds in the lines in view.
	texts       []TextBackground
	occurrence  string
	brackets    [2]Range
	bracketsOK  bool
	caretsOn    bool
	activeLines map[int]bool
	primaryLine int
	activeGuide struct{ level, from, to int }
	colors      runColors
	rects       []ui.Rect
	selRects    []ui.Rect
}

// layout sets the view's geometry for a frame of size w by h, before
// painting, from the last frame's scale.
func (ed *editor) layout(w, h, scale float32) {
	v := &ed.view
	v.setStyle(ed.o.font, ed.o.lineHeight, scale, ed.tabSize())
	ed.gutterW = ed.gutterWidth()
	pad := max(ed.o.gutterPad, 0)
	if ed.o.gutterPad == 0 {
		pad = 4
		if ed.gutterW == 0 {
			pad = 8
		}
	}
	ed.textX = ed.gutterW + pad
	if ed.o.signs {
		ed.textX += 2 * v.charWidth
	}
	ed.viewH, ed.laidW = h, w
	wrap := ed.o.wrap != ed.toggledWrap
	v.setWrapIndent(ed.o.wrapIndent)

	if _, ok := ed.o.decor.(*diffSide); ok && wrap && v.wrap {
		v.resizeDiffWrap(ed.textWidth())
	} else {
		v.setWrap(wrap, ed.textWidth())
	}
	v.setAlign(ed.o.textAlign, ed.textWidth())
	if wrap {
		// Wrapped lines fit: nothing is sideways.
		ed.scrollX, ed.unclampedX = 0, 0
	}
	v.refreshLineHeights()
	v.heights.setLines(v.text.LineCount())
	var blocks []block
	if ds, ok := ed.o.decor.(*diffSide); ok {
		blocks = ds.blocks()
	} else {
		blocks = ed.blockRows()
	}
	v.heights.setHidden(ed.hiddenLines())
	v.heights.setBlocks(blocks)
}

// textWidth is the effective width of text layout and app blocks. Compute
// it even without wrapping: view.wrapWidth is not updated in that mode.
func (ed *editor) textWidth() float32 {
	v := &ed.view
	w := ed.laidW - ed.textX - ed.trackWidth() - 4
	if ed.o.wrapColumn > 0 {
		w = min(w, float32(ed.o.wrapColumn)*v.charWidth)
	}
	return float32(math.Floor(float64(max(w, v.charWidth*8))))
}

func spansSorted(spans []lineSpan) bool {
	for i := 1; i < len(spans); i++ {
		if spans[i].from < spans[i-1].from {
			return false
		}
	}
	return true
}

func spansMerged(spans []lineSpan) bool {
	for i := 1; i < len(spans); i++ {
		if spans[i].from <= spans[i-1].to+1 {
			return false
		}
	}
	return true
}

func mergeSpans(spans []lineSpan) []lineSpan {
	if !spansSorted(spans) {
		slices.SortFunc(spans, func(a, b lineSpan) int { return a.from - b.from })
	}
	out := spans[:0]
	for _, s := range spans {
		if n := len(out); n > 0 && s.from <= out[n-1].to+1 {
			out[n-1].to = max(out[n-1].to, s.to)
			continue
		}
		out = append(out, s)
	}
	return out
}

// paintBackground paints the editor's own element, under its lines:
// its background, and the gutter's past the last line.
func (ed *editor) paintBackground(p *ui.Painter, r ui.Rect) {
	ed.followTheme(p)
	if ed.theme.Background.A > 0 && !ed.theme.Transparent {
		p.Fill(r, ed.theme.Background, 0)
	}
}

// followTheme follows the window's theme and scale, which change
// without the editor's options.
func (ed *editor) followTheme(p *ui.Painter) {
	if t := p.Theme(); t != ed.uiTheme && t != nil {
		ed.uiTheme = t
		ed.theme = ed.o.theme.resolve(t)
		ed.view.setTheme(ed.theme)
		ed.lookGen++
		// The completions and the hover open take its colors as the editor
		// is placed (syncParts).
		ed.root.Relayout()
	}
	if s := p.Scale(); s != ed.view.scale && s > 0 {
		ed.view.scale = s
		ed.update()
	}
}

// paintRow paints the row of a line: its gutter and text, in box, which
// starts at the line's top, blocks above it included.
func (ed *editor) paintRow(p *ui.Painter, box ui.Rect, line int) {
	ed.followTheme(p)
	v := &ed.view
	h := &v.heights
	if line >= h.n {
		return
	}
	g := h.geometry(line)
	// The editor's box as paintLine takes it: where the content's top
	// would be, scrolled, so that the line's rows land in box.
	r := ui.Rect{X: box.X, Y: box.Y - float32(g.top-ed.scrollY), W: box.W, H: ed.r.H}
	f := &ed.frame
	ed.rowX = box.X
	ed.paintingLine = line
	// The blocks above and below the line: a diff's.
	if ed.o.decor != nil && len(h.blocks) > 0 {
		ed.eachBlock(line, line, func(b *block, top float64) { ed.paintBlock(p, r, b, top) })
	}
	if g.hidden {
		// A block standing in for the line shows the selections over it.
		if rep, ok := ed.standIn(line); ok {
			ed.paintStandIn(p, r, rep)
		}
		return
	}
	text := ui.Rect{X: box.X + ed.gutterW, Y: box.Y, W: box.W - ed.gutterW, H: box.H}
	p.Clip(text, 0, func() {
		if line == 0 && ed.view.text.Len() == 0 && ed.o.placeholder != "" {
			y := box.Y + float32(g.rows-g.top)
			l := v.shaped.get(ed.o.placeholder, v.style)
			row := rowLayout{pieces: []rowPiece{{to: len(ed.o.placeholder), l: l, ascii: isASCII(ed.o.placeholder), width: l.Width}}, to: len(ed.o.placeholder), width: l.Width}
			cl := &lineLayout{disp: ed.o.placeholder}
			row.indent, _ = v.alignedIndent(cl, &row)
			var cc runColors
			muted := ed.theme.LineNumber
			ed.paintText(p, cl, &row, box.X+ed.textX-ed.scrollX, y, &cc, func(int, style.Color) style.Color { return muted })
		}
		ed.paintLine(p, r, f, line, g)
	})
	ed.paintGutterLine(p, r, f, line, g)
}

// paintEdges paints a line's lines across (lineLook's edges) in the part
// of a row from x, w wide, at y, h high: inside the row, which paints
// alone.
func paintEdges(p *ui.Painter, st *lineLook, x, w, y, h float32, first, last bool) {
	if first && st.edgeTop.A > 0 {
		p.Fill(ui.Rect{X: x, Y: y, W: w, H: 2}, st.edgeTop, 0)
	}
	if last && st.edgeBottom.A > 0 {
		p.Fill(ui.Rect{X: x, Y: y + h - 2, W: w, H: 2}, st.edgeBottom, 0)
	}
}

// paintStandIn paints what shows of the selections on a block standing
// in for lines: as selected behind it when a selection covers it. r is
// the editor's box as paintLine takes it.
func (ed *editor) paintStandIn(p *ui.Painter, r ui.Rect, rep Replacement) {
	ct := ed.theme
	selColor := ct.Selection
	if !ed.focused {
		selColor = ct.InactiveSelection
	}
	top, bottom := ed.standInBox(rep)
	y := r.Y + float32(top-ed.scrollY)
	h := float32(bottom - top)
	for _, s := range ed.sels {
		if !s.empty() && s.start() <= rep.Start && s.end() >= rep.End {
			p.Fill(ui.Rect{X: r.X + ed.gutterW, Y: y, W: r.W - ed.gutterW, H: h}, selColor, 0)
		}
	}
}

// paintText paints a row's glyphs, leaving out its pieces outside the
// text's width: by what the editor shows, not by what the window does,
// so that a row moved paints the same.
func (ed *editor) paintText(p *ui.Painter, l *lineLayout, row *rowLayout, x, y float32, cc *runColors, override func(d int, c style.Color) style.Color) {
	ed.view.paintRow(p, l, row, x, y, ed.rowX+ed.gutterW, ed.rowX+ed.r.W, cc, override)
}

// paintGutterBorder draws the separator under the lines so marks stay visible
// even when a narrow gutter and its separator share a device pixel.
func (ed *editor) paintGutterBorder(p *ui.Painter, r ui.Rect) {
	if ed.hasGutterBorder() {
		x, width := ed.gutterBorder(r.X, p.Scale())
		p.Fill(ui.Rect{X: x, Y: r.Y, W: width, H: r.H}, ed.theme.GutterBorder, 0)
	}
}

// gutterBorder sizes the separator in pixels inside the snapped text clip.
func (ed *editor) gutterBorder(boxX, scale float32) (x, width float32) {
	edge := float32(math.Floor(float64((boxX+ed.gutterW)*scale) + 0.5))
	pixels := max(1, float32(math.Round(float64(scale))))
	return (edge - pixels) / scale, pixels / scale
}

// fillGutter fills a gutter background up to the separator.
func (ed *editor) fillGutter(p *ui.Painter, r ui.Rect, color style.Color) {
	if ed.hasGutterBorder() {
		x, _ := ed.gutterBorder(r.X, p.Scale())
		r.W = x - r.X
	}
	if r.W > 0 {
		p.Fill(r, color, 0)
	}
}

// paintOverlay paints the carets and the scroll bars with their marks.
func (ed *editor) paintOverlay(p *ui.Painter, r ui.Rect) {
	ed.followTheme(p)
	if !ed.o.smoothCaret || !ed.focused || !ed.caretsOn || ed.o.cursorShape == CursorNone {
		ed.caretGlide = nil
	}
	if ed.caretsOn && ed.focused || ed.o.cursorShape == CursorBlock && !ed.focused {
		text := ui.Rect{X: r.X + ed.gutterW, Y: r.Y, W: r.W - ed.gutterW, H: r.H}
		p.Clip(text, 0, func() { ed.paintCarets(p, r, text) })
	}
	ed.paintSticky(p, r)
	ed.paintScrollbars(p, r)
}

// paintCarets paints the carets in view, r the editor's box.
func (ed *editor) paintCarets(p *ui.Painter, r, clip ui.Rect) {
	if ed.o.cursorShape == CursorNone {
		return
	}
	glide := ed.beginCaretGlide(p, clip)
	v := &ed.view
	for _, s := range selectionHeadsIn(ed.sels, v.text.LineStart(ed.shown[0]), v.text.LineEnd(ed.shown[1])) {
		line := v.text.LineOf(s.head)
		if line < ed.shown[0] || line > ed.shown[1] {
			continue
		}
		if v.heights.isHidden(line) {
			if rep, ok := ed.standIn(line); ok && s.head == rep.Start {
				cr := ed.standInCaretRect(rep)
				cr.X += r.X + ed.textX - ed.scrollX
				cr.Y = r.Y + float32(float64(cr.Y)-ed.scrollY)
				ed.paintCaret(p, cr)
			}
			continue
		}
		l := v.line(line)
		d := l.toDisp(s.head-l.start, true)
		ri := l.rowOf(d, s.head > s.anchor)
		row := &l.rows[ri]
		ox := r.X + ed.textX - ed.scrollX
		g := v.heights.geometry(line)
		y := r.Y + ed.lineY(g) + float32(g.rows-g.top) + float32(ri)*l.rowHeight
		x := ox + v.xOf(l, row, d)
		cr := ui.Rect{X: x - 1, Y: y, W: 2, H: l.rowHeight}
		if ed.o.cursorShape == CursorBlock || ed.o.cursorShape == CursorUnderline {
			cr.X, cr.W = x, ed.caretWidth(l, row, s.head, x-ox)
		}
		if glide != nil {
			cr = glide.position(s, cr)
		}
		ed.paintCaret(p, cr)
	}
	if glide != nil {
		glide.end(p)
	}
}

// prepare works out what highlights the lines in view.
func (ed *editor) prepare(f *frame) {
	v := &ed.view
	t := &v.text
	a, z := t.LineStart(f.first), t.LineEnd(f.last)
	if ed.find.open {
		ed.find.search(ed)
		m := ed.find.matches
		i := sort.Search(len(m), func(i int) bool { return m[i].end >= a })
		j := sort.Search(len(m), func(i int) bool { return m[i].start > z })
		f.matches = m[i:j]
		if ed.find.current < len(m) && ed.find.ownsCurrent() {
			f.current = m[ed.find.current]
		}
	}
	for _, b := range ed.o.textBgs {
		if b.Start < b.End && b.End > a && b.Start < z && b.Color.A > 0 {
			f.texts = append(f.texts, b)
		}
	}
	p := ed.primary()
	f.primaryLine = t.LineOf(p.head)
	if !p.empty() && p.end()-p.start() <= 200 && t.LineOf(p.start()) == t.LineOf(p.end()) {
		if s := t.Slice(p.start(), p.end()); strings.TrimSpace(s) != "" {
			f.occurrence = s
		}
	}
	if p.empty() && len(ed.sels) == 1 {
		if o, c, ok := ed.enclosingBrackets(p.head); ok {
			f.brackets, f.bracketsOK = [2]Range{o, c}, true
		}
	}
	f.activeLines = map[int]bool{}
	for _, s := range selectionHeadsIn(ed.sels, a, z) {
		f.activeLines[t.LineOf(s.head)] = true
	}
	f.activeGuide.level = -1
	if ed.o.indentGuides && len(ed.sels) == 1 {
		ed.activeGuide(f, t.LineOf(p.head))
	}
}

// activeGuide finds the guide of the block holding line, which shows
// stronger.
func (ed *editor) activeGuide(f *frame, line int) {
	t := &ed.view.text
	tab := ed.tabSize()
	in := ed.lineIndent(line)
	if in <= 0 {
		return
	}
	level := (in - 1) / tab
	// A scoped theme may resolve a themed border differently at paint time.
	if level == 0 && ed.hasGutterBorder() && ed.o.theme != nil && !ed.o.theme.GutterBorder.Themed() {
		return
	}
	from, to := line, line
	for from > 0 && line-from < 2000 {
		if ed.lineIndent(from-1) <= level*tab {
			break
		}
		from--
	}
	for to+1 < t.LineCount() && to-line < 2000 {
		if ed.lineIndent(to+1) <= level*tab {
			break
		}
		to++
	}
	f.activeGuide.level, f.activeGuide.from, f.activeGuide.to = level, from, to
}

// lineIndent returns the columns of a line's indentation, a blank line
// taking the larger of the lines around it.
func (ed *editor) lineIndent(line int) int {
	t := &ed.view.text
	tab := ed.tabSize()
	// Read only through the first nonblank chunk. A line of compact JSON
	// can span thousands of chunks even when it has no indentation.
	indent := func(i int) (width int, nonblank bool) {
		start, end := t.LineRange(i)
		leading := true
		t.Chunks(start, end, func(s string) bool {
			if leading {
				width = indentWidthFrom(s, tab, width)
				// Other whitespace ends indentation but can still be blank.
				leading = len(indentOf(s)) == len(s)
			}
			nonblank = strings.TrimSpace(s) != ""
			return !nonblank
		})
		return width, nonblank
	}
	if width, ok := indent(line); ok {
		return width
	}
	before, after := 0, 0
	for i := line - 1; i >= 0 && line-i < 50; i-- {
		if width, ok := indent(i); ok {
			before = width
			break
		}
	}
	for i := line + 1; i < t.LineCount() && i-line < 50; i++ {
		if width, ok := indent(i); ok {
			after = width
			break
		}
	}
	return max(before, after)
}

// paintBlocks paints the blocks of the lines in view, across the gutter
// and the text.
func (ed *editor) paintBlocks(p *ui.Painter, r ui.Rect, f *frame) {
	if ed.o.decor == nil || len(ed.view.heights.blocks) == 0 {
		return
	}
	ed.eachBlock(f.first, f.last, func(b *block, top float64) { ed.paintBlock(p, r, b, top) })
}

// eachBlock calls fn with the blocks of lines first to last, and their
// tops in the content.
func (ed *editor) eachBlock(first, last int, fn func(b *block, top float64)) {
	h := &ed.view.heights
	for line := first; line <= last; line++ {
		g := h.geometry(line)
		above, below := h.blocksOf(line)
		top := g.top
		for i := range above {
			fn(&above[i], top)
			top += float64(above[i].height)
		}
		top = g.below
		for i := range below {
			fn(&below[i], top)
			top += float64(below[i].height)
		}
	}
}

// blocksInView calls fn with the blocks of the lines in view, as the
// last frame laid them out, and their tops in the content.
func (ed *editor) blocksInView(fn func(b *block, top float64)) {
	h := &ed.view.heights
	if len(h.blocks) == 0 || h.n == 0 {
		return
	}
	y0, y1 := ed.buildRange()
	ed.eachBlock(h.lineAt(y0), min(h.lineAt(y1), h.n-1), fn)
}

// fitWidth is the width an editor as high as its content lays out at as
// it builds: the one it was laid out at last, else its box's, else a
// guess until it shows.
func (ed *editor) fitWidth() float32 {
	switch {
	case ed.laidW > 0:
		return ed.laidW
	case ed.r.W > 0:
		return ed.r.W
	}
	return 600
}

// buildRange is the part of the content whose blocks make elements: the
// view's, or for an editor as high as its content what the window shows
// of it, and a view's height to either side.
func (ed *editor) buildRange() (y0, y1 float64) {
	if !ed.o.fitContent {
		return ed.scrollY, ed.scrollY + float64(ed.viewH)
	}
	return ed.shownY[0] - ed.pad, ed.shownY[1] + ed.pad
}

func (ed *editor) paintBlock(p *ui.Painter, r ui.Rect, b *block, top float64) {
	if ed.o.decor == nil {
		return
	}
	br := ui.Rect{X: r.X, Y: r.Y + float32(top-ed.scrollY), W: r.W, H: b.height}
	ed.o.decor.paintBlock(p, ed, b, br, top)
}

// occurrences visits the non-overlapping matches that meet this row and
// returns where the next row should resume. A match straddling a wrap is
// visited on both rows. Start at zero even when earlier rows are offscreen:
// starting at the visible byte could change which overlapping match wins.
func (l *lineLayout) occurrences(word string, at int, row *rowLayout, visit func(int, int)) int {
	from, to := row.from, row.to
	if len(l.segs) != 0 {
		// Display bytes need not be source bytes. Keep scanning the whole
		// line and let the painter clip the mapped spans as before.
		at, from, to = 0, 0, len(l.text)
	}
	limit := min(len(l.text), to+len(word)-1)
	for at < to {
		i := strings.Index(l.text[at:limit], word)
		if i < 0 {
			return to
		}
		a := at + i
		at = a + len(word)
		if at > from && (isWholeWord(l.text, a, at, "") || !isWordRune(firstRune(word))) {
			visit(l.dispSpan(a, at))
		}
		if at > to {
			return a
		}
	}
	return at
}

// paintLine paints the rows of a line.
func (ed *editor) paintLine(p *ui.Painter, r ui.Rect, f *frame, line int, g lineGeometry) {
	v := &ed.view
	ct := ed.theme
	l := v.line(line)
	lh := l.rowHeight
	ox := r.X + ed.textX - ed.scrollX
	textRect := ui.Rect{X: r.X + ed.gutterW, W: r.W - ed.gutterW}
	var st lineLook
	if ed.o.decor != nil {
		st = ed.o.decor.lineStyle(line)
	}
	active := f.activeLines[line] && ed.o.activeLine && ed.o.decor == nil
	lineSelected := false
	sels := selectionsIn(ed.sels, l.start, l.start+len(l.text))
	for _, s := range sels {
		if !s.empty() && s.start() <= l.start+len(l.text) && s.end() >= l.start {
			lineSelected = true
			break
		}
	}
	v.colorsOf(l, &f.colors)
	// The rows out of the editor's view of a line taller than it, as one
	// wrapped in thousands of rows, are left out: the row then paints
	// again as the editor scrolls, rather than replaying what it painted.
	culled := false
	nextOccurrence := 0
	for ri := range l.rows {
		row := &l.rows[ri]
		y := r.Y + float32(g.rows-ed.scrollY) + float32(ri)*lh
		if cy := g.rows - ed.scrollY + float64(ri)*float64(lh); cy+float64(lh) < 0 || cy > float64(ed.r.H) {
			if !culled {
				culled = true
				p.Visible()
			}
			continue
		}
		// Backgrounds: the line's, the app's, then the caret's line.
		if st.bg.A > 0 {
			p.Fill(ui.Rect{X: textRect.X, Y: y, W: textRect.W, H: lh}, st.bg, 0)
		}
		paintEdges(p, &st, textRect.X, textRect.W, y, lh, ri == 0, ri == len(l.rows)-1)
		for _, b := range ed.o.backgrounds {
			if line >= b.First && line <= b.Last && b.Color.A > 0 {
				p.Fill(ui.Rect{X: textRect.X, Y: y, W: textRect.W, H: lh}, b.Color, 0)
			}
		}
		if active && !lineSelected {
			p.Fill(ui.Rect{X: textRect.X, Y: y, W: textRect.W, H: lh}, ct.ActiveLine, 0)
		}
		// The app's ranges of text, at characters' edges.
		for _, b := range f.texts {
			if b.End <= l.start || b.Start >= l.start+len(l.text) {
				continue
			}
			a, z := runeAt(l.text, max(b.Start-l.start, 0)), runeAt(l.text, min(b.End-l.start, len(l.text)))
			da, dz := l.dispSpan(a, z)
			ed.fillRange(p, f, l, row, ox, y, da, dz, b.Color, 0)
		}
		// Words a diff changed.
		if ed.o.decor != nil {
			for _, w := range ed.o.decor.words(line) {
				da, db := l.dispSpan(w.start, w.end)
				ed.fillRange(p, f, l, row, ox, y, da, db, st.word(ct, ed), 3)
			}
		}
		// Matches of the find bar, and occurrences of the selection.
		for _, m := range f.matches {
			if m.end < l.start || m.start > l.start+len(l.text) {
				continue
			}
			c := ct.Match
			if m == f.current {
				c = ct.CurrentMatch
			}
			a, b := max(m.start-l.start, 0), min(m.end-l.start, len(l.text))
			da, db := l.dispSpan(a, b)
			ed.fillRange(p, f, l, row, ox, y, da, db, c, 2)
		}
		if f.occurrence != "" {
			nextOccurrence = l.occurrences(f.occurrence, nextOccurrence, row, func(a, b int) {
				ed.fillRange(p, f, l, row, ox, y, a, b, ct.Occurrence, 2)
			})
		}
		// The selections, with the convex corners of each rounded.
		selColor := ct.Selection
		if !ed.focused {
			selColor = ct.InactiveSelection
		}
		for _, s := range sels {
			if s.empty() || s.end() < l.start || s.start() > l.start+len(l.text) {
				continue
			}
			// The newline past the end of the line is part of its last
			// row's shape, so the run and the tick round as one.
			rects := ed.selectionRects(l, ri, s, f.rects[:0])
			f.rects = rects
			if len(rects) == 0 {
				continue
			}
			left, right := rectBounds(rects)
			radius := min(float32(3), lh/2)
			aboveL, aboveR, hasAbove := ed.selectionNeighbor(line, ri, s, f, false)
			belowL, belowR, hasBelow := ed.selectionNeighbor(line, ri, s, f, true)
			for i, rc := range rects {
				// Only the row's outer edges round: in a bidi row, the
				// rectangles between them stay square.
				var radii [4]float32
				if i == 0 {
					if !hasAbove || !coversLeft(aboveL, aboveR, left) {
						radii[0] = radius
					}
					if !hasBelow || !coversLeft(belowL, belowR, left) {
						radii[3] = radius
					}
				}
				if i == len(rects)-1 {
					if !hasAbove || !coversRight(aboveL, aboveR, right) {
						radii[1] = radius
					}
					if !hasBelow || !coversRight(belowL, belowR, right) {
						radii[2] = radius
					}
				}
				p.FillRadii(ui.Rect{X: ox + rc.X, Y: y, W: rc.W, H: lh}, radii, selColor)
			}
		}
		// Brackets around the caret.
		if f.bracketsOK {
			for _, b := range f.brackets {
				if b.Start >= l.start && b.Start < l.start+len(l.text) {
					da, db := l.dispSpan(b.Start-l.start, min(b.End, l.start+len(l.text))-l.start)
					f.rects = v.rangeRects(l, row, da, db, f.rects[:0])
					for _, rc := range f.rects {
						p.Border(ui.Rect{X: ox + rc.X, Y: y + 1, W: rc.W, H: lh - 2}, ct.MatchingBracket, 1, 2)
					}
				}
			}
		}
		if ri == 0 && ed.o.indentGuides && v.align == style.Start {
			ed.paintGuides(p, f, line, ox, y, len(l.rows))
		}
		if ri == 0 && ed.o.signs && st.sign != "" {
			if ds, ok := ed.o.decor.(*diffSide); ok {
				ds.paintSign(p, ed, st.sign, r.X+ed.textX-v.charWidth*1.5, y, st.number)
			}
		}
		// The word Cmd+click goes from, as a link.
		var link func(int, style.Color) style.Color
		if a, z := ed.link[0], ed.link[1]; z > a && a >= l.start && z <= l.start+len(l.text) {
			da, dz := l.dispSpan(a-l.start, z-l.start)
			c := ct.TokenColor(TokenLink)
			link = func(d int, cc style.Color) style.Color {
				if d >= da && d < dz {
					return c
				}
				return cc
			}
			ed.ruleRange(p, f, l, row, ox, y, da, dz, c)
		}
		ed.paintText(p, l, row, ox, y, &f.colors, link)
		ed.paintTokenDecorations(p, f, l, row, ox, y)
		ed.paintWhitespace(p, f, l, row, ox, y)
		v.paintInvisibles(p, l, row, ox, y, ed.rowX+ed.gutterW, ed.rowX+ed.r.W, ct.Warning)
		ed.paintMarked(p, f, l, row, ox, y)
		// Diagnostics under the text.
		for _, d := range ed.diags {
			if d.End < l.start || d.Start > l.start+len(l.text) {
				continue
			}
			a, b := max(d.Start-l.start, 0), min(max(d.End, d.Start+1)-l.start, len(l.text))
			da, db := l.dispSpan(a, max(b, a))
			f.rects = v.rangeRects(l, row, da, db, f.rects[:0])
			if a == b && len(l.text) == 0 {
				f.rects = append(f.rects, ui.Rect{X: row.indent, W: v.charWidth})
			}
			for _, rc := range f.rects {
				squiggle(p, ox+rc.X, y+lh-2.5, rc.W, ct.SeverityColor(d.Severity))
			}
		}
		if ri == len(l.rows)-1 && ed.isFolded(line) {
			x := ox + row.indent + row.width + 4
			w := v.charWidth*3 + 8
			p.Fill(ui.Rect{X: x, Y: y + 3, W: w, H: lh - 6}, ct.Occurrence, 4)
			ph := v.shaped.get("⋯", v.style)
			pc := rowLayout{pieces: []rowPiece{{to: 3, l: ph, width: ph.Width}}, to: 3}
			muted := ct.LineNumber
			var cc runColors
			ed.paintText(p, &lineLayout{disp: "⋯"}, &pc, x+(w-ph.Width)/2, y, &cc, func(int, style.Color) style.Color { return muted })
		}
	}
}

// paintCaret uses the same shape and focus treatment for source text and
// stand-ins. The cell stays full-height for IME anchors and reveal.
func (ed *editor) paintCaret(p *ui.Painter, cell ui.Rect) {
	color := ed.theme.Cursor
	switch ed.o.cursorShape {
	case CursorNone:
		return
	case CursorBlock:
		if ed.focused {
			p.Fill(cell, color.Alpha(0.4), 0)
		} else {
			p.Border(cell, color, 1, 0)
		}
	case CursorUnderline:
		h := min(float32(2), cell.H)
		cell.Y += cell.H - h
		cell.H = h
		p.Fill(cell, color, 0)
	default:
		p.Fill(cell, color, 0)
	}
}

// caretWidth returns the width of a block or underline caret at offset
// at, x in row: that of the character after it, with its combining marks,
// or what a replacement shows there, or of a space at the end of the line
// or of the row.
func (ed *editor) caretWidth(l *lineLayout, row *rowLayout, at int, x float32) float32 {
	v := &ed.view
	end := min(ed.overReplacements(at, graphemeRight(v.text, at)), l.start+len(l.text))
	if end <= at {
		return v.charWidth
	}
	da, db := l.dispSpan(at-l.start, end-l.start)
	if da != l.toDisp(at-l.start, true) || db > row.to {
		return v.charWidth
	}
	if w := v.xOf(l, row, db) - x; w > 0 {
		return w
	}
	return v.charWidth
}

func (s lineLook) word(ct *Theme, ed *editor) style.Color {
	if s.bar.A == 0 {
		return ct.Occurrence
	}
	return s.bar.Alpha(0.22)
}

// runeAt returns i, or the start of the character holding byte i of s.
func runeAt(s string, i int) int {
	for i > 0 && i < len(s) && !utf8.RuneStart(s[i]) {
		i--
	}
	return i
}

// fillRange fills displayed bytes a to b of a row.
func (ed *editor) fillRange(p *ui.Painter, f *frame, l *lineLayout, row *rowLayout, ox, y float32, a, b int, c style.Color, radius float32) {
	if b <= a {
		return
	}
	f.rects = mergeRects(ed.view.rangeRects(l, row, a, b, f.rects[:0]))
	for _, rc := range f.rects {
		p.Fill(ui.Rect{X: ox + rc.X, Y: y, W: rc.W, H: l.rowHeight}, c, radius)
	}
}

// selectionRects returns the rectangles a selection covers in row ri of l,
// the newline's tick past the end of the line included, left to right.
func (ed *editor) selectionRects(l *lineLayout, ri int, s sel, scratch []ui.Rect) []ui.Rect {
	if s.empty() || s.end() < l.start || s.start() > l.start+len(l.text) {
		return scratch[:0]
	}
	row := &l.rows[ri]
	a, b := max(s.start()-l.start, 0), min(s.end()-l.start, len(l.text))
	past := s.end() > l.start+len(l.text)
	da, db := l.dispSpan(a, b)
	if s.start() < l.start && (b > 0 || past) {
		da = 0
	}
	if past && s.start() < l.start+len(l.text) {
		// The hints at the end of the line are inside the selection.
		db = max(db, ed.view.endHints(l))
	}
	out := ed.view.rangeRects(l, row, da, db, scratch[:0])
	// Past the end of the line, the newline, on its last row.
	if past && ri == len(l.rows)-1 {
		out = append(out, ui.Rect{X: row.indent + row.width, W: ed.view.charWidth * 0.6, H: l.rowHeight})
	}
	return mergeRects(out)
}

// selectionRowBounds returns the left and right edges of a selection's row.
func (ed *editor) selectionRowBounds(line, ri int, s sel, f *frame) (float32, float32, bool) {
	l := ed.view.line(line)
	if ri < 0 || ri >= len(l.rows) {
		return 0, 0, false
	}
	rects := ed.selectionRects(l, ri, s, f.selRects[:0])
	f.selRects = rects
	if len(rects) == 0 {
		return 0, 0, false
	}
	left, right := rectBounds(rects)
	return left, right, true
}

// selectionNeighbor returns the bounds of the selected row next to line's
// row ri, when the rows touch.
func (ed *editor) selectionNeighbor(line, ri int, s sel, f *frame, down bool) (float32, float32, bool) {
	v, h := &ed.view, &ed.view.heights
	if !down {
		if ri > 0 {
			return ed.selectionRowBounds(line, ri-1, s, f)
		}
		for prev := line - 1; prev >= 0; prev-- {
			if h.isHidden(prev) {
				prev = h.hiddenSpan(prev).from
				continue
			}
			l := v.line(prev)
			if len(l.rows) == 0 {
				continue
			}
			last := len(l.rows) - 1
			if !ed.visualRowsTouch(prev, last, line, ri) {
				return 0, 0, false
			}
			return ed.selectionRowBounds(prev, last, s, f)
		}
		return 0, 0, false
	}
	l := v.line(line)
	if ri+1 < len(l.rows) {
		return ed.selectionRowBounds(line, ri+1, s, f)
	}
	for next := line + 1; next < h.n; next++ {
		if h.isHidden(next) {
			next = h.hiddenSpan(next).to
			continue
		}
		nl := v.line(next)
		if len(nl.rows) == 0 {
			continue
		}
		if !ed.visualRowsTouch(line, ri, next, 0) {
			return 0, 0, false
		}
		return ed.selectionRowBounds(next, 0, s, f)
	}
	return 0, 0, false
}

// visualRowSpan returns where a visual row of a line starts and ends in
// the content's height.
func (ed *editor) visualRowSpan(line, ri int) (top, bottom float64) {
	l := ed.view.line(line)
	g := ed.view.heights.geometry(line)
	top = g.rows + float64(ri)*float64(l.rowHeight)
	return top, top + float64(l.rowHeight)
}

// visualRowsTouch reports whether two visual rows meet without a block or
// hidden lines between them.
func (ed *editor) visualRowsTouch(aLine, aRi, bLine, bRi int) bool {
	_, aBottom := ed.visualRowSpan(aLine, aRi)
	bTop, _ := ed.visualRowSpan(bLine, bRi)
	return math.Abs(aBottom-bTop) < 0.01
}

func rectBounds(rs []ui.Rect) (left, right float32) {
	left, right = rs[0].X, rs[0].X+rs[0].W
	for _, r := range rs[1:] {
		left = min(left, r.X)
		right = max(right, r.X+r.W)
	}
	return left, right
}

// coversLeft reports whether a neighboring row spanning left to right
// covers a corner at x on a row's left edge: it reaches x and goes on to
// its right, with half a pixel of tolerance for fractional glyph edges.
// Rows meeting only at a point leave both corners there convex.
func coversLeft(left, right, x float32) bool {
	return left <= x+0.5 && right > x+0.5
}

// coversRight is coversLeft for a corner at x on a row's right edge.
func coversRight(left, right, x float32) bool {
	return left < x-0.5 && right >= x-0.5
}

// paintMarked rules a line under what an input method composes in a row, as
// the app's text inputs underline theirs until they are committed.
func (ed *editor) paintMarked(p *ui.Painter, f *frame, l *lineLayout, row *rowLayout, ox, y float32) {
	if !ed.markedActive {
		return
	}
	for _, m := range ed.marked {
		if m.End <= l.start || m.Start >= l.start+len(l.text) {
			continue
		}
		a, b := max(m.Start-l.start, 0), min(m.End-l.start, len(l.text))
		da, db := l.dispSpan(a, b)
		ed.ruleRange(p, f, l, row, ox, y, da, db, ed.theme.Text)
	}
}

// paintTokenDecorations draws Underline and Strikethrough rules for tokens
// whose TokenStyle enables them, skipping inlays and inline-object replacements
// and following SizeScale and BaselineShift.
func (ed *editor) paintTokenDecorations(p *ui.Painter, f *frame, l *lineLayout, row *rowLayout, ox, y float32) {
	v := &ed.view
	if !v.hasDecorations || len(l.toks) == 0 {
		return
	}
	ct := ed.theme
	rowHeight, ascent, descent := l.rowHeight, l.ascent, l.descent
	if rowHeight <= 0 {
		rowHeight, ascent, descent = v.lineHeight, v.ascent, v.descent
	}
	baseline := y + (rowHeight-(ascent+descent))/2 + ascent

	// Track Cmd+click link underline range in displayed bytes so underline is not doubled.
	linkA, linkB := 0, 0
	if a, z := ed.link[0], ed.link[1]; z > a && a >= l.start && z <= l.start+len(l.text) {
		linkA, linkB = l.dispSpan(a-l.start, z-l.start)
	}

	// The token's displayed bytes, less inlays and widgets: on the stack
	// unless a token runs past many of them.
	type dispSpan struct{ a, b int }
	var buf, nbuf [8]dispSpan
	spans := buf[:0]

	prev := 0
	for _, tok := range l.toks {
		tokStart, tokEnd := prev, tok.End
		prev = tok.End
		ts := ct.Tokens[tok.Kind]
		if !ts.Underline && !ts.Strikethrough || tokEnd <= tokStart {
			continue
		}
		da := max(l.toDisp(tokStart, false), row.from)
		db := min(l.toDisp(tokEnd, false), row.to)
		if da >= db {
			continue
		}
		spans = append(spans[:0], dispSpan{da, db})
		// Carve out inlays and element replacements (inline objects) so rules
		// never cross widgets or ghost text.
		for i, sg := range l.segs {
			if sg.kind != segInlay && !(sg.kind == segReplace && l.reps[sg.rep].Content != nil) {
				continue
			}
			sa, sb := sg.disp, sg.disp+segLen(l, i)
			if sb <= da || sa >= db {
				continue
			}
			next := nbuf[:0]
			for _, sp := range spans {
				if sb <= sp.a || sa >= sp.b {
					next = append(next, sp)
					continue
				}
				if sp.a < sa {
					next = append(next, dispSpan{sp.a, sa})
				}
				if sb < sp.b {
					next = append(next, dispSpan{sb, sp.b})
				}
			}
			spans = append(buf[:0], next...)
			if len(spans) == 0 {
				break
			}
		}
		if len(spans) == 0 {
			continue
		}

		// Placed and as thick as ui's text decorations (ui/decorate.go),
		// for the token's font size, snapped to device pixels.
		tf := normalizeTokenFace(ts)
		size := v.style.Size
		if l.owner != nil {
			size = l.owner.style.Size
		}
		if tf.sizeScale > 0 {
			size *= tf.sizeScale
		}
		ds := p.Scale()
		if ds <= 0 {
			ds = 1
		}
		snap := func(v float32) float32 { return float32(math.Round(float64(v*ds))) / ds }
		thick := float32(math.Max(1, math.Round(float64(size/14*ds)))) / ds
		base := baseline - tf.baselineShift
		underY := max(y, min(y+rowHeight-thick, snap(base+max(1, size*0.09))))
		strikeY := max(y, min(y+rowHeight-thick, snap(base-size*0.28)-thick/2))
		col := ct.TokenColor(tok.Kind)

		for _, sp := range spans {
			f.rects = mergeRects(v.rangeRects(l, row, sp.a, sp.b, f.rects[:0]))
			if ts.Strikethrough {
				for _, rc := range f.rects {
					p.Fill(ui.Rect{X: ox + rc.X, Y: strikeY, W: rc.W, H: thick}, col, 0)
				}
			}
			if ts.Underline {
				if linkB > linkA && sp.a >= linkA && sp.b <= linkB {
					continue
				}
				for _, rc := range f.rects {
					p.Fill(ui.Rect{X: ox + rc.X, Y: underY, W: rc.W, H: thick}, col, 0)
				}
			}
		}
	}
}

// ruleRange rules a line under displayed bytes a to b of a row.
func (ed *editor) ruleRange(p *ui.Painter, f *frame, l *lineLayout, row *rowLayout, ox, y float32, a, b int, c style.Color) {
	f.rects = mergeRects(ed.view.rangeRects(l, row, a, b, f.rects[:0]))
	for _, rc := range f.rects {
		p.Fill(ui.Rect{X: ox + rc.X, Y: y + l.rowHeight - 2, W: rc.W, H: 1}, c, 0)
	}
}

// columnX places a guide column from the scrolled text origin ox.
func (ed *editor) columnX(ox float32, col int) float32 {
	return ox + float32(col)*ed.view.charWidth
}

func (ed *editor) hasGutterBorder() bool { return ed.gutterW > 0 && ed.theme.GutterBorder.A > 0 }

// paintGuides draws the indent guides of a line, down its rows.
func (ed *editor) paintGuides(p *ui.Painter, f *frame, line int, ox, y float32, rows int) {
	ct := ed.theme
	tab := ed.tabSize()
	in := ed.lineIndent(line)
	h := ed.view.rowHeight(line) * float32(rows)
	first := 0
	if ed.hasGutterBorder() {
		first = 1
	}
	for level := first; level*tab < in; level++ {
		x := float32(math.Round(float64(ed.columnX(ox, level*tab))))
		c := ct.IndentGuide
		if level == f.activeGuide.level && line >= f.activeGuide.from && line <= f.activeGuide.to {
			c = ct.ActiveIndentGuide
		}
		p.Fill(ui.Rect{X: x, Y: y, W: 1, H: h}, c, 0)
	}
	for _, col := range ed.o.wrapGuides {
		x := float32(math.Round(float64(ed.columnX(ox, col))))
		p.Fill(ui.Rect{X: x, Y: y, W: 1, H: h}, ct.WrapGuide, 0)
	}
}

// paintWhitespace draws dots for spaces and arrows for tabs where the
// editor shows whitespace.
func (ed *editor) paintWhitespace(p *ui.Painter, f *frame, l *lineLayout, row *rowLayout, ox, y float32) {
	mode := ed.o.whitespace
	if mode == WhitespaceNone {
		return
	}
	v := &ed.view
	ct := ed.theme
	s := l.text
	// The row's text alone, and in Selection mode only rows a selection
	// meets.
	a, b := l.fromDisp(row.from), l.fromDisp(row.to)
	if mode == WhitespaceSelection && !slices.ContainsFunc(ed.sels, func(sel sel) bool {
		return !sel.empty() && sel.start() < l.start+b && sel.end() > l.start+a
	}) {
		return
	}
	trailFrom := 0
	if mode == WhitespaceTrailing {
		trailFrom = len(strings.TrimRight(s, " \t"))
		a = max(a, trailFrom)
	}
	for i := a; i < b; i++ {
		c := s[i]
		if c != ' ' && c != '\t' || l.replaced(i) {
			continue
		}
		show := false
		switch mode {
		case WhitespaceAll:
			show = true
		case WhitespaceTrailing:
			show = i >= trailFrom
		case WhitespaceBoundary:
			single := c == ' ' && i > 0 && i+1 < len(s) && s[i-1] != ' ' && s[i-1] != '\t' && s[i+1] != ' ' && s[i+1] != '\t'
			show = !single
		case WhitespaceSelection:
			for _, sel := range ed.sels {
				if l.start+i >= sel.start() && l.start+i < sel.end() {
					show = true
					break
				}
			}
		}
		if !show {
			continue
		}
		da, db := l.dispSpan(i, i+1)
		if da < row.from || da >= row.to {
			continue
		}
		x0 := ox + v.xOf(l, row, da)
		x1 := ox + v.xOf(l, row, db)
		cy := y + l.rowHeight/2
		if c == ' ' {
			dot := float32(2)
			p.Fill(ui.Rect{X: (x0+x1)/2 - dot/2, Y: cy - dot/2, W: dot, H: dot}, ct.Whitespace, dot/2)
			continue
		}
		w := min(x1-x0-4, v.charWidth*2)
		var path ui.Path
		path.MoveTo(x0+2, cy).LineTo(x0+2+w, cy)
		path.MoveTo(x0+2+w-3, cy-3).LineTo(x0+2+w, cy).LineTo(x0+2+w-3, cy+3)
		p.StrokePath(&path, 1, ct.Whitespace)
	}
}

// squiggle draws a wavy line under w DIPs from x, y.
func squiggle(p *ui.Painter, x, y, w float32, c style.Color) {
	if w <= 0 {
		return
	}
	const wave = 4
	amp := float32(1.25)
	pts := []ui.Point{{X: x, Y: y}}
	for i := float32(0); i < w; i += wave / 2 {
		dy := amp
		if int(i/(wave/2))%2 == 1 {
			dy = -amp
		}
		pts = append(pts, ui.Point{X: min(x+i+wave/2, x+w), Y: y + dy})
	}
	polyline(p, pts, 1, c)
}

// polyline strokes the segments between pts, width wide.
func polyline(p *ui.Painter, pts []ui.Point, width float32, c style.Color) {
	if len(pts) < 2 {
		return
	}
	var path ui.Path
	path.MoveTo(pts[0].X, pts[0].Y)
	for _, pt := range pts[1:] {
		path.LineTo(pt.X, pt.Y)
	}
	p.StrokePath(&path, width, c)
}

// fillTriangle fills the triangle of a, b and c.
func fillTriangle(p *ui.Painter, a, b, c ui.Point, col style.Color) {
	var path ui.Path
	path.MoveTo(a.X, a.Y).LineTo(b.X, b.Y).LineTo(c.X, c.Y).Close()
	p.FillPath(&path, col)
}

// foldMarker reports whether the line is folded and whether to show its marker.
func (ed *editor) foldMarker(line int) (folded, visible bool) {
	if !ed.o.folding || ed.o.decor != nil {
		return false, false
	}
	if ed.isFolded(line) {
		return true, true
	}
	hovered := ed.pointerIn && ed.pointer.X < ed.gutterW
	return false, (ed.o.keepFoldMarkers || hovered) && ed.foldable(line)
}

// paintGutterLine paints the gutter of a line: its number, fold marker,
// the marks of changes and the app's. r is the editor's box as
// paintLine takes it.
func (ed *editor) paintGutterLine(p *ui.Painter, r ui.Rect, f *frame, line int, g lineGeometry) {
	if ed.gutterW <= 0 {
		return
	}
	v := &ed.view
	ct := ed.theme
	lh := v.lineHeight
	numbersOn := ed.numbersOn()
	cur := f.primaryLine
	y := r.Y + float32(g.rows-ed.scrollY)
	rowsH := float32(g.below - g.rows)
	gutter := ui.Rect{X: r.X, Y: y, W: ed.gutterW, H: rowsH}
	p.Clip(gutter, 0, func() {
		active := f.activeLines[line] && ed.o.decor == nil
		if active && ct.ActiveLineGutter.A > 0 {
			ed.fillGutter(p, gutter, ct.ActiveLineGutter)
		}
		numRight := r.X + ed.gutterW - 4 - v.charWidth*0.5
		if ed.o.folding && ed.o.decor == nil {
			numRight -= lh * 0.8
		}
		if ed.gitDiff != nil || ed.o.changeColumn {
			numRight -= 6
		}
		var cc runColors
		// A styled line's number, mark and fold marker stand on the
		// baseline of its first row, in the editor's font: in the band of
		// a row of the editor's with that baseline.
		ny := y
		if v.rowHeight(line) != lh {
			l := v.line(line)
			ny = y + (l.rowHeight-(l.ascent+l.descent))/2 + l.ascent - ((lh-(v.ascent+v.descent))/2 + v.ascent)
		}
		var st lineLook
		if ed.o.decor != nil {
			st = ed.o.decor.lineStyle(line)
			if st.gutter.A > 0 {
				ed.fillGutter(p, gutter, st.gutter)
			}
			// The lines across a change the side lacks go over its gutter
			// too.
			paintEdges(p, &st, r.X, ed.gutterW, y, rowsH, true, true)
		}
		if numbersOn {
			n := line + 1
			if ed.o.decor != nil {
				n = ed.o.decor.number(line)
			}
			if ed.o.lineNumbers == LineNumbersRelative && line != cur {
				n = max(line-cur, cur-line)
			}
			if n >= 0 {
				s := strconv.Itoa(n)
				lay := v.shaped.get(s, v.style)
				row := rowLayout{pieces: []rowPiece{{to: len(s), l: lay, ascii: true, width: lay.Width}}, to: len(s)}
				col := ct.LineNumber
				if active {
					col = ct.ActiveLineNumber
				}
				if st.number.A > 0 {
					col = st.number
				}
				v.paintRow(p, &lineLayout{disp: s}, &row, numRight-lay.Width, ny, -1e9, 2e9, &cc, func(int, style.Color) style.Color { return col })
			}
		}
		markX := r.X + ed.markLeft()
		hinted := ed.markHintLine(line)
		if ed.paintLineMarks(p, ed.o.gutterMarks, line, markX, ny) {
			hinted = false
		}
		if hinted {
			paintGutterMark(p, GutterMark{Line: line, Color: ed.o.markHint.Color, Icon: ed.o.markHint.Icon}, markX, ny, lh, ed.lightTheme())
		}
		// Change bars.
		barX := r.X + ed.gutterW - 4 - 3
		if ed.o.folding && ed.o.decor == nil {
			barX -= lh * 0.8
		}
		if ed.gitDiff != nil {
			switch s := ed.gitDiff.status(line); s {
			case 1:
				p.Fill(ui.Rect{X: barX, Y: y, W: 3, H: rowsH}, ct.Added, 0)
			case 2:
				p.Fill(ui.Rect{X: barX, Y: y, W: 3, H: rowsH}, ct.Modified, 0)
			case 3, 4, 5:
				if s != 4 {
					fillTriangle(p, ui.Point{X: barX - 1, Y: y - 3}, ui.Point{X: barX + 5, Y: y}, ui.Point{X: barX - 1, Y: y + 3}, ct.Deleted)
				}
				if s != 3 {
					wy := y + rowsH
					fillTriangle(p, ui.Point{X: barX - 1, Y: wy - 3}, ui.Point{X: barX + 5, Y: wy}, ui.Point{X: barX - 1, Y: wy + 3}, ct.Deleted)
				}
			}
		}
		if st.bar.A > 0 {
			ed.paintBar(p, ui.Rect{X: r.X, Y: y, W: 4, H: rowsH}, g.rows, st)
		}
		if folded, visible := ed.foldMarker(line); visible {
			cx, cy := r.X+ed.gutterW-4-lh*0.4, ny+lh/2
			d := lh * 0.16
			var pts []ui.Point
			if folded {
				pts = []ui.Point{{X: cx - d/2, Y: cy - d}, {X: cx + d/2, Y: cy}, {X: cx - d/2, Y: cy + d}}
			} else {
				pts = []ui.Point{{X: cx - d, Y: cy - d/2}, {X: cx, Y: cy + d/2}, {X: cx + d, Y: cy - d/2}}
			}
			col := ct.LineNumber
			if line == ed.hoverLine {
				col = ct.ActiveLineNumber
			}
			polyline(p, pts, 1.5, col)
		}
	})
}

// paintBar draws a diff's change bar: solid for additions, striped for
// deletions, as Pierre's, so the two differ without their colors. The
// stripes keep to the content, not to r, so those of consecutive lines
// make one pattern, which scrolls with them; top is r's in the content.
func (ed *editor) paintBar(p *ui.Painter, r ui.Rect, top float64, s lineLook) {
	if !s.stripes {
		p.Fill(r, s.bar, 0)
		return
	}
	barStripes(r, top, func(sr ui.Rect) { p.Fill(sr, s.bar, 0) })
}

// barStripes calls fn with the stripes of a deletion bar r whose top is
// at top in the content: 2 DIPs every 4 from the content's top, cut to r.
func barStripes(r ui.Rect, top float64, fn func(ui.Rect)) {
	const period, width = 4, 2
	phase := math.Mod(top, period)
	if phase < 0 {
		phase += period
	}
	for y := r.Y - float32(phase); y < r.Y+r.H; y += period {
		y0, y1 := max(y, r.Y), min(y+width, r.Y+r.H)
		if y1 > y0 {
			fn(ui.Rect{X: r.X, Y: y0, W: r.W, H: y1 - y0})
		}
	}
}

// barIn returns a scroll bar in the window, the element at r.
func (ed *editor) barIn(r ui.Rect, horizontal bool) scrollbar {
	b := ed.bar(horizontal)
	b.Box.X += r.X
	b.Box.Y += r.Y
	return b
}

// barsHovered reports whether the pointer is over the editor, or over
// any part of the diff viewer it belongs to, which shares its scroll bars.
func (ed *editor) barsHovered() bool {
	if ed.pointerIn {
		return true
	}
	if ds, ok := ed.o.decor.(*diffSide); ok && ds.d != nil {
		return ds.d.pointerIn
	}
	return false
}

// barsStay reports whether the thumbs of the scroll bars show with the
// pointer away: when kept (KeepScrollbars), or as the desktop's settings pr
// have it.
func (ed *editor) barsStay(pr ui.Preferences) bool {
	return ed.o.keepScrollbars || pr.AlwaysShowScrollbars
}

const maxScrollbarCarets = 100

// paintScrollbars draws the scroll bars, the vertical one with markers
// of the matches, diagnostics, changes and carets.
func (ed *editor) paintScrollbars(p *ui.Painter, r ui.Rect) {
	v := &ed.view
	ct := ed.theme
	vertical, horizontal := ed.scrollbars()
	// The thumbs and the carets' marks show while the pointer is over the
	// editor, or drags a thumb, as a scroll container's do, or always
	// when kept (KeepScrollbars), looking the same; the marks of changes,
	// matches and diagnostics always. NoScrollbarCarets draws no carets'.
	shown := ed.barsHovered() || ed.scrollbar.active || ed.barsStay(p.Preferences())
	if vertical {
		width := ed.barWidth()
		x := r.X + r.W - width
		bar := ed.barIn(r, false)
		// The track goes under the marks of changes, matches and
		// diagnostics, and the thumb over them.
		paintTrack(p, bar)
		span := bar.Content
		mark := func(y float64, h float32, x0, w float32, c style.Color) {
			yy := float32(y/float64(span)) * bar.Box.H
			hh := min(max(h/span*bar.Box.H, 2), bar.Box.H)
			// Keep a minimum-sized mark at either end inside the track.
			yy = min(max(0, yy), bar.Box.H-hh)
			left, right := max(0, x0), min(width, x0+w)
			if right > left && hh > 0 {
				p.Fill(ui.Rect{X: x + left, Y: bar.Box.Y + yy, W: right - left, H: hh}, c, 0)
			}
		}
		h := &v.heights
		// Changes against the base, or of the whole diff, on the left.
		ds, isDiff := ed.o.decor.(*diffSide)
		if isDiff {
			ds.d.paintDiffScrollMarks(ct, func(top, bottom float64, c style.Color) {
				mark(top, float32(bottom-top), 0, 3, c)
			})
		} else if gd := ed.gitDiff; gd != nil {
			for _, hk := range gd.d.hunks[:min(len(gd.d.hunks), maxScrollMarks)] {
				c := ct.Modified
				switch {
				case hk.A0 == hk.A1:
					c = ct.Added
				case hk.B0 == hk.B1:
					c = ct.Deleted
				}
				top := h.top(hk.B0)
				mark(top, float32(h.top(max(hk.B1, hk.B0+1))-top), 0, 3, c)
			}
		}
		// Matches in the middle.
		if ed.find.open {
			last := float32(-10)
			for i, m := range ed.find.matches {
				if i > 20000 {
					break
				}
				y := h.top(v.text.LineOf(m.start))
				yy := float32(y / float64(span) * float64(bar.Box.H))
				if yy-last < 2 {
					continue
				}
				last = yy
				mark(y, v.lineHeight, 3, 4, ct.CurrentMatch)
			}
		}
		// App marks and diagnostics on the right, with diagnostics above.
		if isDiff && len(ds.d.ScrollMarks) != 0 {
			ds.d.paintAppScrollMarks(func(top, bottom float64, c style.Color) {
				mark(top, float32(bottom-top), width-3, 3, c)
			})
		}
		for _, m := range ed.o.scrollMarks[:min(len(ed.o.scrollMarks), maxScrollMarks)] {
			start, end := max(0, m.Start), min(h.n, m.End)
			if start < end {
				top := h.geometry(start).rows
				mark(top, float32(h.geometry(end-1).below-top), width-3, 3, m.Color)
			}
		}
		for i, d := range ed.diags {
			if i > 2000 {
				break
			}
			mark(h.top(v.text.LineOf(d.Start)), v.lineHeight, width-3, 3, ct.SeverityColor(d.Severity))
		}
		if !shown {
			return
		}
		// Carets.
		if !ed.o.noScrollbarCarets && len(ed.sels) <= maxScrollbarCarets {
			for _, s := range ed.sels {
				mark(h.top(v.text.LineOf(s.head)), 2, 0, width, ct.Text.Alpha(0.5))
			}
		}
		paintThumb(p, bar, scrollbarState{
			Hovered:  ed.pointerIn && ed.region == regionVScroll,
			Dragging: ed.scrollbar.active && !ed.scrollbar.horizontal,
		})
	}
	if horizontal && shown {
		paintThumb(p, ed.barIn(r, true), scrollbarState{
			Hovered:  ed.pointerIn && ed.region == regionHScroll,
			Dragging: ed.scrollbar.active && ed.scrollbar.horizontal,
		})
	}
}
