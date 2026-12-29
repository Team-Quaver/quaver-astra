package richtext

import (
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A paragraph is laid out on its own, as its row of the editor's list is
// measured and painted: its text with its runs' fonts in one layout, or,
// for a row of a table, its cells side by side, each a layout of its own.
// The layout is kept until what it was made of changes: the paragraph's
// runs, style or composition, the width, the look, or what its neighbors
// make of it (the room above it, its first line's indent, its table's
// columns). Offsets in a layout are display runes: the paragraph's runes
// with what an input method composes at the caret.

// look is how the text of an editor looks: its font and its theme.
type look struct {
	Theme
	family string
	size   float32
	lineH  float32
	indent float32 // DIPs a level of indentation takes
	tags   func(tag string) style.Attr
}

// paraView is what the editor keeps of a paragraph while its row shows,
// or while the keys move through it: its layout and how it was made.
type paraView struct {
	id uint64
	// el is the row's element while it is made, and blockEl the
	// attachment's element it shows, for a block.
	el      ui.Element
	blockEl ui.Element
	block   bool
	// key is what the layout was made of; t the layout, runs the looks of
	// its runs, in display runes.
	key  layKey
	t    paraText
	runs []runLook
	// The room above and below the text, and left and right of it: the
	// paragraph is h high, its text's box at (left, above).
	above, below, left, right float32
	h                         float32
	// marker is the list marker painted beside it, laid out.
	marker    string
	markerLay *text.Layout
	// shown is what the row last painted, for the editor to tell whether
	// a change of the selection or the focus paints it again.
	shown paintKey
}

// layKey is what a paragraph's layout is made of.
type layKey struct {
	runs      *seq[attrRun]
	nruns, n  int
	style     ParagraphStyle
	compose   string
	composeAt int
	width     float32
	gen       uint32
	spans     int
	ctx       paraContext
}

// paraContext is what a paragraph's neighbors make of it.
type paraContext struct {
	// margin is room above it outside what it paints (Space), above the
	// room inside.
	margin       float32
	above, below float32
	indent       float32
	// codeFirst and codeLast say it starts or ends a block of code;
	// quoteAbove and quoteBelow are the depths of quotation around it.
	codeFirst, codeLast    bool
	quoteAbove, quoteBelow int
	// barTop is how far below its top the bars of a quotation it starts
	// start.
	barTop float32
	// marker is its list's marker; columns its table's widths, encoded.
	marker  string
	columns string
	header  bool
}

// paintKey is what a row painted of the selection and the caret: the
// caret shows while the editor has the focus, and the selection in gray
// while it does not.
type paintKey struct {
	selA, selB   int
	caret        int
	composeCaret int
	affinity     text.Affinity
	nl, dim      bool
}

// runLook is how a run of a paragraph paints, from its start up to end,
// in display runes.
type runLook struct {
	end        int
	color, bg  style.Color
	under      bool
	strike     bool
	code       bool
	radius     float32
	attachment *Attachment
	ow, oh     float32
}

// paraText is a paragraph laid out: one text layout, or a row's cells
// side by side.
type paraText interface {
	size() (w, h float32)
	caretAt(p text.CaretPosition) (x, y, h float32)
	positionAt(x, y float32) text.CaretPosition
	moveCaret(p text.CaretPosition, dir int) text.CaretPosition
	selection(a, b int) []text.Rect
	// line returns the runes of the visual line the caret p is on, and
	// its top and height.
	line(p text.CaretPosition) (start, end int, y, h float32)
	// each calls fn with each layout and where it is, and its first rune
	// in the paragraph.
	each(fn func(l *text.Layout, x, y float32, r0 int))
}

// plainText is a paragraph that is one layout.
type plainText struct{ l *text.Layout }

func (t plainText) size() (float32, float32) { return t.l.Width, t.l.Height }
func (t plainText) caretAt(p text.CaretPosition) (float32, float32, float32) {
	return t.l.CaretAt(p)
}
func (t plainText) positionAt(x, y float32) text.CaretPosition { return t.l.PositionAt(x, y) }
func (t plainText) moveCaret(p text.CaretPosition, dir int) text.CaretPosition {
	return t.l.MoveCaret(p, dir)
}
func (t plainText) selection(a, b int) []text.Rect { return t.l.Selection(a, b) }
func (t plainText) line(p text.CaretPosition) (int, int, float32, float32) {
	if len(t.l.Lines) == 0 {
		_, y, h := t.l.CaretAt(p)
		return 0, 0, y, h
	}
	ln := &t.l.Lines[max(0, min(t.l.CaretLine(p), len(t.l.Lines)-1))]
	return ln.Start, ln.End, ln.Y, ln.Height
}
func (t plainText) each(fn func(l *text.Layout, x, y float32, r0 int)) { fn(t.l, 0, 0, 0) }

// rowCell is a cell of a row laid out: its layout, where it is, and its
// runes in the row, from its first to the tab after it (or the row's end).
type rowCell struct {
	l      *text.Layout
	x, y   float32
	r0, r1 int
}

// rowText is a row laid out: its cells in its columns, from edges[k] to
// edges[k+1], as tall as its tallest cell and its padding.
type rowText struct {
	cells []rowCell
	edges []float32
	w, h  float32
}

func (t *rowText) cellAtRune(i int) int {
	for k, c := range t.cells {
		if i <= c.r1 {
			return k
		}
	}
	return len(t.cells) - 1
}

func (t *rowText) cellAtX(x float32) int {
	k := 0
	for k+1 < len(t.cells) && x >= t.edges[min(k+1, len(t.edges)-1)] {
		k++
	}
	return k
}

func (t *rowText) size() (float32, float32) { return t.w, t.h }

func (t *rowText) caretAt(p text.CaretPosition) (float32, float32, float32) {
	c := t.cells[t.cellAtRune(p.Index)]
	x, y, h := c.l.CaretAt(text.CaretPosition{Index: p.Index - c.r0, Affinity: p.Affinity})
	return x + c.x, y + c.y, h
}

func (t *rowText) positionAt(x, y float32) text.CaretPosition {
	c := t.cells[t.cellAtX(x)]
	p := c.l.PositionAt(x-c.x, y-c.y)
	p.Index = min(p.Index+c.r0, c.r1)
	return p
}

// moveCaret moves within a cell, and over the tab at its edge to the next
// or the one before.
func (t *rowText) moveCaret(p text.CaretPosition, dir int) text.CaretPosition {
	k := t.cellAtRune(p.Index)
	c := t.cells[k]
	local := text.CaretPosition{Index: p.Index - c.r0, Affinity: p.Affinity}
	n := c.l.MoveCaret(local, dir)
	if n.Index != local.Index {
		n.Index += c.r0
		return n
	}
	switch {
	case dir > 0 && k+1 < len(t.cells):
		return text.CaretPosition{Index: t.cells[k+1].r0}
	case dir < 0 && k > 0:
		return text.CaretPosition{Index: t.cells[k-1].r1}
	}
	return p
}

func (t *rowText) selection(a, b int) []text.Rect {
	var out []text.Rect
	for _, c := range t.cells {
		s, e := max(a, c.r0), min(b, c.r1)
		if s >= e {
			continue
		}
		for _, r := range c.l.Selection(s-c.r0, e-c.r0) {
			r.X, r.Y = r.X+c.x, r.Y+c.y
			out = append(out, r)
		}
	}
	return out
}

func (t *rowText) line(p text.CaretPosition) (int, int, float32, float32) {
	c := t.cells[t.cellAtRune(p.Index)]
	s, e, y, h := plainText{c.l}.line(text.CaretPosition{Index: p.Index - c.r0, Affinity: p.Affinity})
	return s + c.r0, e + c.r0, y + c.y, h
}

func (t *rowText) each(fn func(l *text.Layout, x, y float32, r0 int)) {
	for _, c := range t.cells {
		fn(c.l, c.x, c.y, c.r0)
	}
}

// heading returns the style of headings of level, from 1.
func (lk *look) heading(level int) *HeadingStyle {
	return &lk.Headings[min(max(level, 1), 6)-1]
}

// paraStyle returns the text style of a paragraph of style st.
func (lk *look) paraStyle(st ParagraphStyle) text.Style {
	s := text.Style{Family: lk.family, Size: lk.size, LineHeight: lk.lineH}
	switch {
	case st.Heading > 0:
		h := lk.heading(st.Heading)
		s.Size *= h.Size
		s.Weight = h.Weight
		if h.LineHeight > 0 {
			s.LineHeight = h.LineHeight
		}
	case st.CodeBlock:
		s.Family = lk.CodeFont
		s.Size *= lk.CodeSize
	}
	return s
}

// body reports whether a paragraph of style st is of the body's text,
// which Theme.FirstLineIndent and ParagraphSpacing set apart: not a
// heading, an item of a list, a row or code.
func body(st ParagraphStyle) bool {
	return st.Heading == 0 && st.List == NoList && !st.CodeBlock && st.Row == NoRow
}

// quoteIndent is how far a level of quotation goes, in DIPs.
func (lk *look) quoteIndent() float32 {
	if lk.QuoteIndent > 0 {
		return lk.size * lk.QuoteIndent
	}
	return lk.indent * 0.75
}

// insets returns the room left and right of a paragraph's text: its
// indentation, its list's marker, a quotation's bar, a block of code's
// padding.
func (lk *look) insets(st ParagraphStyle) (left, right float32) {
	left = float32(st.Indent) * lk.indent
	if st.List != NoList {
		left += lk.indent
	}
	if st.List == Tasks {
		left += lk.taskInset()
	}
	if st.Quote {
		left += lk.quoteIndent() * float32(st.quoteDepth())
	}
	if st.CodeBlock {
		left += lk.size * lk.CodeBlockPadding[0]
		right += lk.size * lk.CodeBlockPadding[0]
	}
	return left, right
}

// taskInset reserves at least one em for the check box when the task
// leaves the list indent empty.
func (lk *look) taskInset() float32 {
	if lk.TaskInset <= 0 {
		return 0
	}
	return lk.size * max(1, lk.TaskInset)
}

// context returns what paragraph p's neighbors in t make of it.
func (ed *editor) context(t Text, p int, para *richPara) paraContext {
	lk := &ed.look
	st := para.style
	n := t.ParagraphCount()
	var prev, next *richPara
	if p > 0 {
		prev = seqAt(t.seq(), p-1)
	}
	if p+1 < n {
		next = seqAt(t.seq(), p+1)
	}
	var c paraContext
	switch {
	case body(st):
		if lk.ParagraphSpacing > 0 && prev != nil && body(prev.style) {
			c.above = lk.size * lk.ParagraphSpacing
		}
	case st.Heading > 0:
		h := lk.heading(st.Heading)
		if prev != nil {
			c.above = lk.size * h.Size * h.Top
		}
		c.below = lk.size * h.Bottom
	case st.Row != NoRow:
		// Rows touch: room only around the table.
		if prev != nil && !sameTable(prev.style, st) {
			c.above = lk.size * lk.TableSpacing
		}
		if next != nil && !sameTable(st, next.style) {
			c.below = lk.size * lk.TableSpacing
		}
		c.header = prev == nil || !sameTable(prev.style, st)
	case st.CodeBlock:
		c.codeFirst = prev == nil || !sameCodeBlock(prev.style, st)
		c.codeLast = next == nil || !sameCodeBlock(st, next.style)
		if c.codeFirst {
			c.above = lk.size * lk.CodeBlockPadding[1]
		}
		if c.codeLast {
			c.below = lk.size * lk.CodeBlockPadding[1]
		}
	}
	if ed.opts.Space != nil {
		// The app's room: more, outside a block of code's background, or
		// less, down to none.
		if sp := ed.opts.Space(p); sp > 0 {
			c.margin = sp
		} else if sp < 0 {
			c.above = max(0, c.above+sp)
		}
	}
	if prev != nil {
		c.quoteAbove = prev.style.quoteDepth()
	}
	if next != nil {
		c.quoteBelow = next.style.quoteDepth()
	}
	if st.quoteDepth() > 0 && c.quoteAbove == 0 {
		// The room above the first paragraph of a quotation is outside
		// it. A heading that starts one keeps outside only Space's room
		// and the spacing a body paragraph would take there, the rest of
		// its room inside, so that the room above the quotation matches
		// the spacing below it.
		c.barTop = c.margin + c.above
		if st.Heading > 0 {
			var gap float32
			if lk.ParagraphSpacing > 0 && prev != nil && body(prev.style) {
				gap = lk.size * lk.ParagraphSpacing
			}
			c.barTop = c.margin + min(c.above, gap)
		}
	}
	// The first line's indent of prose: after a body paragraph of the
	// same quotation and level.
	if lk.FirstLineIndent > 0 && prev != nil && body(st) && st.Align == AlignStart {
		ps := prev.style
		if prev.n > 0 && body(ps) && ps.Align == AlignStart && ps.quoteDepth() == st.quoteDepth() && ps.Indent == st.Indent {
			c.indent = lk.size * lk.FirstLineIndent
		}
	}
	if st.List != NoList && st.List != Tasks {
		c.marker = ed.marker(t, p, st)
	}
	if st.Row != NoRow {
		c.columns = ed.tableKey(t, p)
	}
	return c
}

// listNumber returns the number of the item of a numbered list that
// paragraph p is: one more than the item of the same level before it, the
// deeper ones between them skipped, from 1 for the first.
func (ed *editor) listNumber(t Text, p int) int {
	if !ed.numbersOf.Same(t) {
		clear(ed.numbers)
		ed.numbersOf = t
	}
	if ed.numbers == nil {
		ed.numbers = map[int]int{}
	}
	if n, ok := ed.numbers[p]; ok {
		return n
	}
	s := t.seq()
	st := seqAt(s, p).style
	n := 1
	if p > 0 {
		seqEachBack(s, p-1, func(q int, rp *richPara) bool {
			qs := rp.style
			if qs.List == NoList || qs.Indent < st.Indent {
				return false
			}
			if qs.Indent > st.Indent {
				return true
			}
			if qs.List == Numbers {
				n = ed.listNumber(t, q) + 1
			}
			return false
		})
	}
	ed.numbers[p] = n
	return n
}

// marker returns what marks item p of a list: a bullet for its level, or
// its number, in digits, letters or Roman numerals by level.
func (ed *editor) marker(t Text, p int, st ParagraphStyle) string {
	switch st.List {
	case Bullets:
		return []string{"•", "◦", "▪"}[st.Indent%3]
	case Numbers:
		n := ed.listNumber(t, p)
		switch st.Indent % 3 {
		case 1:
			return alphaNumber(n) + "."
		case 2:
			return romanNumber(n) + "."
		}
		return strconv.Itoa(n) + "."
	}
	return ""
}

// alphaNumber returns n as letters: a, b, … z, aa.
func alphaNumber(n int) string {
	var b []byte
	for ; n > 0; n = (n - 1) / 26 {
		b = append([]byte{byte('a' + (n-1)%26)}, b...)
	}
	return string(b)
}

// romanNumber returns n in lowercase Roman numerals.
func romanNumber(n int) string {
	if n <= 0 || n >= 4000 {
		return strconv.Itoa(n)
	}
	vals := []int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	syms := []string{"m", "cm", "d", "cd", "c", "xc", "l", "xl", "x", "ix", "v", "iv", "i"}
	var b []byte
	for i, val := range vals {
		for n >= val {
			b = append(b, syms[i]...)
			n -= val
		}
	}
	return string(b)
}

// runLookOf returns how a run with attributes a looks in a paragraph of
// style st, and its font beside the paragraph's.
func (lk *look) runLookOf(a Attributes, st ParagraphStyle) (runLook, text.Span) {
	r := runLook{color: a.Color, bg: a.Background, under: a.Underline, strike: a.Strikethrough}
	sp := text.Span{Family: a.Font, Size: a.Size, Weight: a.Weight, Italic: a.Italic}
	if a.Code {
		r.code = true
		sp.Family = lk.CodeFont
		if sp.Size == 0 {
			sp.Size = lk.size * lk.CodeSize
		}
		if !r.bg.IsSet() {
			r.bg = lk.CodeBackground
		}
		r.radius = max(3, sp.Size/4)
	}
	if a.Link != "" {
		if !r.color.IsSet() {
			r.color = lk.Link
		}
		r.under = true
	}
	if st.List == Tasks && st.Checked {
		r.strike = true
		if !r.color.IsSet() {
			r.color = lk.Muted
		}
	}
	if st.Quote && !r.color.IsSet() {
		r.color = lk.QuoteText
	}
	if (a.Code || st.CodeBlock) && !r.color.IsSet() {
		r.color = lk.Code
	}
	if st.Row == HeaderRow && sp.Weight == 0 {
		sp.Weight = lk.TableHeaderWeight
	}
	if st.Heading > 0 && !r.color.IsSet() {
		r.color = lk.heading(st.Heading).Color
	}
	if a.Tag != "" && lk.tags != nil {
		s := style.Resolve(lk.tags(a.Tag))
		if c := s.TextColor(); c.IsSet() {
			r.color = c
		}
		if c := s.Background(); c.IsSet() {
			r.bg = c
		}
		if w := s.FontWeight(); w != 0 {
			sp.Weight = int(w)
		}
		sp.Italic = sp.Italic || s.Italic()
		r.under = r.under || s.Underline()
		r.strike = r.strike || s.Strikethrough()
		if rad := s.Radius(); rad > 0 {
			r.radius = rad
		}
	}
	if at := a.Attachment; at != nil {
		r.attachment = at
		r.ow, r.oh = at.size()
	}
	return r, sp
}

// lineOf returns the text of paragraph p of t, without its newline.
func lineOf(t Text, p int) string { return rope.TextOf(t.text).Line(p) }

// view returns the view of paragraph p of the text shown, laid out at
// width, made if it is not kept.
func (ed *editor) view(p int, width float32) *paraView {
	t := ed.text
	para := seqAt(t.seq(), p)
	pv := ed.paras[para.id]
	if pv == nil {
		pv = &paraView{id: para.id, shown: paintKey{caret: -1}}
		ed.paras[para.id] = pv
	}
	ed.layout(pv, p, para, width)
	return pv
}

// fingerprint returns what of a paragraph its layout follows: its runs,
// which a new version of the paragraph has new ones of where they changed.
func fingerprint(para *richPara) (*seq[attrRun], int) {
	return para.runs, seqLen(para.runs)
}

// keyOf returns what paragraph p's layout at width is made of.
func (ed *editor) keyOf(p int, para *richPara, width float32) layKey {
	runs, nruns := fingerprint(para)
	k := layKey{runs: runs, nruns: nruns, n: para.n, style: para.style, width: width, gen: ed.lookGen,
		ctx: ed.context(ed.text, p, para)}
	if ed.opts.Spans != nil {
		k.spans = ed.spansVer
	}
	if ed.compose != "" && ed.caretPara() == p {
		k.compose, k.composeAt = ed.composeShown, ed.caret-ed.text.paraStart(p)
	}
	return k
}

// layout lays paragraph p out at width, unless its layout is of what it
// would be made of.
func (ed *editor) layout(pv *paraView, p int, para *richPara, width float32) {
	k := ed.keyOf(p, para, width)
	if pv.t != nil && pv.key == k {
		return
	}
	lk := &ed.look
	st := para.style
	pv.key = k
	pv.block = blockAttachment(para) != nil && k.compose == ""
	pv.left, pv.right = lk.insets(st)
	pv.above, pv.below = k.ctx.margin+k.ctx.above, k.ctx.below
	w := max(width-pv.left-pv.right-1, 1)
	// The runs' texts and fonts, with the composition at its place.
	line := lineOf(ed.text, p)
	var b strings.Builder
	var spans []text.Span
	pv.runs = pv.runs[:0]
	end := 0
	add := func(s string, a Attributes) {
		if s == "" {
			return
		}
		r, sp := lk.runLookOf(a, st)
		if r.attachment != nil && r.ow > w {
			r.oh, r.ow = r.oh*w/r.ow, w
		}
		b.WriteString(s)
		end += rope.CountRunes(s)
		r.end, sp.End = end, end
		if r.attachment != nil {
			sp.ObjectWidth, sp.ObjectHeight = r.ow, r.oh
		}
		pv.runs = append(pv.runs, r)
		spans = append(spans, sp)
	}
	oneByte := len(line) == para.n
	off, at := 0, 0
	cAt := -1
	if k.compose != "" {
		cAt = k.composeAt
	}
	for r := range eachRun(para.runs) {
		if at >= para.n {
			break
		}
		n := min(r.n, para.n-at)
		var e int
		if at+n >= para.n {
			e = len(line)
		} else if oneByte {
			e = min(off+n, len(line))
		} else {
			e = advanceRunes(line, off, n)
		}
		s := line[off:e]
		if cAt >= at && cAt < at+n {
			// The composition, in the typing attributes, inside this run.
			cut := runeOffset(s, cAt-at)
			add(s[:cut], r.a)
			add(k.compose, ed.doc.typingAttributes())
			cAt = -1
			add(s[cut:], r.a)
		} else {
			add(s, r.a)
		}
		off, at = e, at+n
	}
	if cAt >= 0 {
		add(k.compose, ed.doc.typingAttributes())
	}
	if ed.opts.Spans != nil && len(pv.runs) > 0 {
		spans, pv.runs = ed.restyle(p, st, b.String(), spans, pv.runs)
	}
	ts := lk.paraStyle(st)
	if st.Row != NoRow {
		pv.t = ed.layRow(p, b.String(), spans, ts, st, w)
	} else {
		params := text.Params{Text: b.String(), Style: ts, Width: w, KeepSpaces: true, Indent: k.ctx.indent}
		switch st.Align {
		case AlignCenter:
			params.Align = text.Center
		case AlignEnd:
			params.Align = text.End
		}
		if len(spans) > 0 {
			params.Spans = text.EncodeSpans(spans)
		}
		if end > chunkRunes && !directional(params.Text) {
			// A paragraph this long is laid out in chunks.
			pv.t = ed.layChunks(pv.t, params, spans)
		} else {
			pl, ok := pv.t.(plainText)
			var l *text.Layout
			if ok && pl.l.Params.Text == params.Text && pl.l.Params.Spans == params.Spans && pl.l.Params.Style == params.Style {
				// Only its lines break again.
				l = ed.ts.LayoutFrom(pl.l, params)
			} else {
				l = ed.ts.Layout(params)
			}
			pv.t = plainText{l}
			ed.stats.laid++
		}
	}
	if st.Row != NoRow {
		ed.stats.laid++
	}
	_, h := pv.t.size()
	if h <= 0 {
		_, _, h = ed.ts.Metrics(ts)
	}
	pv.h = pv.above + h + pv.below
	if pv.block {
		pv.h = 0
	}
	// The marker beside it.
	pv.marker, pv.markerLay = k.ctx.marker, nil
	if pv.marker != "" {
		pv.markerLay = ed.ts.Layout(text.Params{Text: pv.marker, Style: ts})
	}
}

// restyle gives the runs of paragraph p, of text s, to EditorOptions.Spans
// as ui's spans, and returns them as it says they are drawn: split where
// its spans are, each piece with the look its span gives over the run's
// font and attachment. Spans whose text is not s leave the runs as they
// were.
func (ed *editor) restyle(p int, st ParagraphStyle, s string, spans []text.Span, runs []runLook) ([]text.Span, []runLook) {
	in := make([]ui.Span, len(runs))
	at, r0 := 0, 0
	for k := range runs {
		e := at + runeOffset(s[at:], runs[k].end-r0)
		sp, rl := &spans[k], &runs[k]
		in[k] = ui.Span{Text: s[at:e], Style: style.Of(style.Font(sp.Family), style.FontSize(sp.Size), style.FontWeight(style.Weight(sp.Weight)),
			style.Italic(sp.Italic), style.LetterSpacing(sp.LetterSpacing), style.TextColor(rl.color), style.Background(rl.bg),
			style.Underline(rl.under), style.Strikethrough(rl.strike))}
		if sp.PaddingX > 0 || sp.PaddingStart > 0 {
			in[k].Style = style.Of(in[k].Style, style.Padding(0, sp.PaddingX, 0, sp.PaddingX+sp.PaddingStart))
		}
		at, r0 = e, runs[k].end
	}
	out := ed.opts.Spans(p, st, in)
	n := 0
	for _, o := range out {
		if !strings.HasPrefix(s[n:], o.Text) {
			return spans, runs
		}
		n += len(o.Text)
	}
	if n != len(s) {
		return spans, runs
	}
	ns := make([]text.Span, 0, len(out))
	nr := make([]runLook, 0, len(out))
	k, start := 0, 0
	for _, o := range out {
		end := start + utf8.RuneCountInString(o.Text)
		for start < end {
			for runs[k].end <= start {
				k++
			}
			seg := min(end, runs[k].end)
			sp, rl := spans[k], runs[k]
			os := style.Resolve(o.Style)
			sp.Family, sp.Size, sp.Weight, sp.Italic = os.Font(), os.FontSize(), int(os.FontWeight()), os.Italic()
			sp.LetterSpacing, sp.SpacingSet = os.LetterSpacing(), os.LetterSpacing() != 0
			// Room left and right of the run take room in its lines, the
			// larger at its start, as in a RichText's runs.
			sp.PaddingX, sp.PaddingStart = 0, 0
			if pad := os.Padding(); pad.IsSet() {
				l, r := max(pad.Left, 0), max(pad.Right, 0)
				sp.PaddingX, sp.PaddingStart = min(l, r), max(l, r)-min(l, r)
			}
			rl.color, rl.bg, rl.under, rl.strike = os.TextColor(), os.Background(), os.Underline(), os.Strikethrough()
			sp.End, rl.end = seg, seg
			ns, nr = append(ns, sp), append(nr, rl)
			start = seg
		}
	}
	return ns, nr
}

// runeOffset returns the byte offset of rune i of s.
func runeOffset(s string, i int) int {
	for at := range s {
		if i == 0 {
			return at
		}
		i--
	}
	return len(s)
}

// runAt returns the look of the run holding display rune i.
func (pv *paraView) runAt(i int) *runLook {
	k := sort.Search(len(pv.runs), func(k int) bool { return pv.runs[k].end > i })
	if k >= len(pv.runs) {
		return nil
	}
	return &pv.runs[k]
}
