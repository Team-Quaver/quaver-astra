package markdown

import (
	"html"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// Copying: as text, a view joins its paragraphs with blank lines, a code
// block's lines and a tight list's items with newlines and a table's
// cells with tabs; as Markdown, it copies the source between the
// selection's ends, with the syntax of emphasis, code and links cut by
// them completed.

// elemNote is what a view notes of a text it made, for copying: the row
// of the block it shows, and, for a code block's, the chunk of its lines
// it shows; line is -1 for the text of a paragraph, a heading or a cell,
// 0 for an HTML or math block's.
type elemNote struct {
	el    ui.Element
	row   *blockRow
	chunk *codeChunk
	line  int
}

// elemInfo is where a text of the view is among its blocks: the block it
// shows, and the first of its lines that it shows, -1 for the text of a
// paragraph, a heading or a cell.
type elemInfo struct {
	row         *blockRow
	block, line int
}

// note notes el, a text of block row r (of chunk of its code), for
// copying, until it goes.
func (st *viewState) note(el ui.Element, r *blockRow, chunk *codeChunk, line int) {
	id := el.ID()
	if st.elems == nil {
		st.elems = map[uint64]elemNote{}
	}
	st.elems[id] = elemNote{el, r, chunk, line}
	ui.OnCleanup(func() { delete(st.elems, id) })
}

// elem returns where the text of element id is among the view's blocks,
// or false for a text the view did not make, or whose block it no longer
// shows.
func (st *viewState) elem(id uint64) (elemInfo, bool) {
	n, ok := st.elems[id]
	if !ok || n.row.pass != st.pass {
		return elemInfo{}, false
	}
	inf := elemInfo{row: n.row, block: n.row.i, line: n.line}
	if n.chunk != nil {
		k := -1
		if n.row.code != nil {
			k = slices.Index(n.row.code.chunks, n.chunk)
		}
		if k < 0 {
			return elemInfo{}, false
		}
		inf.line = k * chunkLines
	}
	return inf, true
}

// copyText returns the text of the selected parts.
func (st *viewState) copyText(parts []ui.SelectedText) string {
	var b strings.Builder
	var prev elemInfo
	for k, p := range parts {
		inf, ok := st.elem(p.Element.ID())
		if k > 0 {
			if ok {
				b.WriteString(st.separator(prev, inf))
			} else {
				b.WriteString("\n")
			}
		}
		if ok {
			st.writeText(&b, inf, p)
		} else {
			b.WriteString(runeSlice(p.Text, p.Start, p.End))
		}
		prev = inf
	}
	return b.String()
}

// writeText writes the text of a selected part, with the source of the
// math drawn as objects, as $x_i$, in place of their characters, and
// without links' icons, which have no source, or their joiners.
func (st *viewState) writeText(b *strings.Builder, inf elemInfo, p ui.SelectedText) {
	text := runeSlice(p.Text, p.Start, p.End)
	if inf.line != -1 || inf.row == nil || len(inf.row.para.objects) == 0 {
		b.WriteString(text)
		return
	}
	objects := inf.row.para.objects
	src := st.doc.Source()
	r := p.Start
	for _, c := range text {
		if c == linkIconJoiner {
			if k, found := slices.BinarySearchFunc(objects, r-1, func(o mathObject, r int) int { return o.rune - r }); found && objects[k].src == objects[k].end {
				r++
				continue
			}
		}
		k, found := slices.BinarySearchFunc(objects, r, func(o mathObject, r int) int { return o.rune - r })
		if found && c == '\uFFFC' && objects[k].end <= len(src) {
			b.WriteString(src[objects[k].src:objects[k].end])
		} else {
			b.WriteRune(c)
		}
		r++
	}
}

// copyData returns the selection as Copy puts it on the clipboard: as
// text, as HTML and as Markdown.
func (st *viewState) copyData(parts []ui.SelectedText) transfer.Data {
	md := st.copyMarkdown(parts)
	text := st.copyText(parts)
	return clipboardData(text, st.copyHTML(parts, md, text), md)
}

// clipboardData is the text, the HTML body and the Markdown of a copy.
func clipboardData(text, body, md string) transfer.Data {
	return transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.Text, []byte(text)),
		transfer.Bytes(transfer.HTML, []byte(`<meta charset="utf-8">`+body)),
		transfer.Bytes(transfer.Markdown, []byte(md)),
	))
}

// copyHTML returns the HTML of the selected parts, whose Markdown is md
// and text text.
func (st *viewState) copyHTML(parts []ui.SelectedText, md, text string) string {
	var body string
	if owner, fm := st.inFrontmatter(parts); owner != nil {
		// Metadata is not Markdown, which would read a comment as a
		// heading and a dash as a list item: its lines are code.
		body = `<pre><code class="language-` + html.EscapeString(owner.doc.Block(fm).Info()) + `">` + html.EscapeString(text) + "\n</code></pre>\n"
	} else {
		// A selection is not a document: lines of it that look like the
		// fences of front matter, as code of YAML selected in part, are
		// not any.
		d := parser.New(st.doc.Extensions() &^ parser.ExtFrontmatter)
		d.Set(md)
		body = d.HTML()
	}
	return body
}

// inFrontmatter returns the view and block of front matter that all the
// selected parts are in, those of views sharing this one's selection
// included.
func (st *viewState) inFrontmatter(parts []ui.SelectedText) (*viewState, int) {
	var view *viewState
	fm := 0
	for _, p := range parts {
		owner := st
		inf, ok := owner.elem(p.Element.ID())
		for !ok {
			next, _, found := owner.owner(p.Element.ID())
			if !found || next == owner {
				return nil, 0
			}
			owner = next
			inf, ok = owner.elem(p.Element.ID())
		}
		if owner.doc.Block(inf.block).Kind != parser.Frontmatter || view != nil && (view != owner || fm != inf.block) {
			return nil, 0
		}
		view, fm = owner, inf.block
	}
	return view, fm
}

// markdownData returns Markdown as Copy as Markdown puts it on the
// clipboard: as text, and as Markdown.
func markdownData(md string) transfer.Data {
	return transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.Text, []byte(md)),
		transfer.Bytes(transfer.Markdown, []byte(md)),
	))
}

func runeSlice(s string, from, to int) string {
	i, n := 0, 0
	a, z := len(s), len(s)
	for i < len(s) {
		if n == from {
			a = i
		}
		if n == to {
			z = i
			break
		}
		_, w := utf8.DecodeRuneInString(s[i:])
		i += w
		n++
	}
	if from >= n && a == len(s) {
		a = len(s)
	}
	return s[a:max(a, z)]
}

// separator returns what goes between the text of two blocks copied.
func (st *viewState) separator(a, b elemInfo) string {
	d := st.doc
	if a.block == b.block {
		return "\n"
	}
	ab, bb := d.Block(a.block), d.Block(b.block)
	if ab.Kind == parser.TableCell && bb.Kind == parser.TableCell {
		if ab.Parent == bb.Parent {
			return "\t"
		}
		return "\n"
	}
	// Items of the same tight list.
	if l := st.listOf(b.block); l > 0 && d.Block(l).Tight && st.listOf(a.block) == l || st.listOf(a.block) > 0 && d.Block(st.listOf(a.block)).Tight && st.within(b.block, st.listOf(a.block)) {
		return "\n"
	}
	return "\n\n"
}

// listOf returns the nearest list around block i, or 0.
func (st *viewState) listOf(i int) int {
	for p := st.doc.Block(i).Parent; p > 0; p = st.doc.Block(p).Parent {
		if st.doc.Block(p).Kind == parser.List {
			return p
		}
	}
	return 0
}

func (st *viewState) within(i, anc int) bool {
	for p := st.doc.Block(i).Parent; p >= 0; p = st.doc.Block(p).Parent {
		if p == anc {
			return true
		}
	}
	return false
}

// srcAt returns the source offset of rune r of an element's text, for
// the end of a selection when end.
func (st *viewState) srcAt(inf elemInfo, r int, end bool) int {
	d := st.doc
	b := d.Block(inf.block)
	switch b.Kind {
	case parser.CodeBlock, parser.HTMLBlock, parser.MathBlock, parser.Frontmatter:
		// Lines from inf.line on, each followed by a newline.
		n := d.LineCount(inf.block)
		for k := max(inf.line, 0); k < n; k++ {
			line, at := d.Line(inf.block, k)
			c := utf8.RuneCountInString(line)
			if r <= c || k == n-1 {
				// Spaces standing for a tab partly taken by indentation
				// are not the source's.
				pad := linePad(d.Source(), line, at)
				off := at
				for j := pad; j < r && off < len(d.Source()); j++ {
					_, w := utf8.DecodeRuneInString(d.Source()[off:])
					off += w
				}
				return off
			}
			r -= c + 1
		}
		return b.Start
	}
	if inf.row != nil && inf.row.built {
		return inf.row.para.sourceAt(d.Source(), r, end)
	}
	return b.Start
}

// copyMarkdown returns the Markdown of the selected parts, or of the
// whole document when none is selected. The parts of views sharing the
// selection (Options.ShareSelection) built within this one's blocks copy
// as those views copy them, each as the Markdown of its own source,
// between this one's.
func (st *viewState) copyMarkdown(parts []ui.SelectedText) string {
	if len(parts) == 0 {
		src := st.doc.Source()
		return st.hardBreaks(src, 0, len(src))
	}
	runs := st.runs(parts)
	if len(runs) == 1 && runs[0].st == st {
		// This view's alone, with what it does not know at its ends.
		return st.ownMarkdown(parts)
	}
	if len(runs) == 0 {
		return st.copyText(parts)
	}
	var b strings.Builder
	for k, r := range runs {
		if k > 0 {
			b.WriteString(st.separator(runs[k-1].last, r.first))
		}
		b.WriteString(r.st.copyMarkdown(parts[r.from:r.to]))
	}
	return b.String()
}

// hardBreaks returns the source of a selection, from a to b, with the soft
// breaks of the paragraphs whose lines the view keeps as hard breaks, so
// that the Markdown copied shows the lines the view shows.
func (st *viewState) hardBreaks(src string, a, b int) string {
	if !st.o.PreserveLineBreaks || b <= a {
		return src[a:b]
	}
	var at []int
	for i := range st.doc.Len() {
		blk := st.doc.Block(i)
		switch blk.Kind {
		case parser.Paragraph, parser.Heading, parser.TableCell:
		default:
			continue
		}
		if blk.End < a || blk.Start > b {
			continue
		}
		for _, inl := range st.doc.Inlines(i) {
			if inl.Kind == parser.SoftBreak && inl.Start >= a && inl.Start < b {
				at = append(at, inl.Start)
			}
		}
	}
	if len(at) == 0 {
		return src[a:b]
	}
	var out strings.Builder
	prev := a
	for _, o := range at {
		out.WriteString(src[prev:o])
		out.WriteString("\\\n")
		prev = o + 1
	}
	out.WriteString(src[prev:b])
	return out.String()
}

// mdRun is a run of selected parts that one view copies as Markdown:
// this one, or a view sharing its selection within it. first and last
// are where the run starts and ends among this view's blocks.
type mdRun struct {
	st          *viewState
	from, to    int
	first, last elemInfo
}

// runs splits the selected parts into runs of the views that know them.
// Parts no view knows within a run (the text of blocks built by
// Options.Block, Math or HTML) stay in it, and those between runs or at
// the ends go.
func (st *viewState) runs(parts []ui.SelectedText) []mdRun {
	var runs []mdRun
	for k, p := range parts {
		owner, at, ok := st.owner(p.Element.ID())
		if !ok {
			continue
		}
		if n := len(runs); n > 0 && runs[n-1].st == owner {
			runs[n-1].to, runs[n-1].last = k+1, at
			continue
		}
		runs = append(runs, mdRun{st: owner, from: k, to: k + 1, first: at, last: at})
	}
	return runs
}

// owner returns the view that copies element id, this one or a view
// sharing its selection within it, and where the element is among this
// view's blocks.
func (st *viewState) owner(id uint64) (*viewState, elemInfo, bool) {
	if inf, ok := st.elem(id); ok {
		return st, inf, true
	}
	for _, n := range st.nested {
		if n.st.knows(id) {
			return n.st, elemInfo{row: n.row, block: n.row.i, line: -1}, true
		}
	}
	return nil, elemInfo{}, false
}

// knows reports whether the view, or a view sharing its selection within
// it, built element id.
func (st *viewState) knows(id uint64) bool {
	_, _, ok := st.owner(id)
	return ok
}

// ownMarkdown returns the Markdown of the selected parts of this view's
// own text.
func (st *viewState) ownMarkdown(parts []ui.SelectedText) string {
	d := st.doc
	first, last := parts[0], parts[len(parts)-1]
	fi, ok1 := st.elem(first.Element.ID())
	li, ok2 := st.elem(last.Element.ID())
	if !ok1 || !ok2 {
		return st.copyText(parts)
	}
	fb, lb := d.Block(fi.block), d.Block(li.block)
	a := st.srcAt(fi, first.Start, false)
	b := st.srcAt(li, last.End, true)
	atStart := first.Start == 0 && fi.line <= 0
	atEnd := last.End >= utf8.RuneCountInString(last.Text)
	if (lb.Kind == parser.CodeBlock || lb.Kind == parser.Frontmatter) && atEnd {
		// Only the last chunk of lines ends the block.
		atEnd = li.line+chunkLines >= d.LineCount(li.block)
	}
	// From a block's start, or to its end, its syntax too: a heading's #,
	// a list's marker, a quote's >, a table row's pipes, a code block's
	// fences when it is selected whole.
	switch {
	case !atStart:
	case fb.Kind == parser.TableCell:
		// A row's pipes go with it when cells after it are selected too.
		if fi.block == fb.Parent+1 && li.block != fi.block {
			a = lineStartOf(d.Source(), fb.Start)
		}
	case fb.Kind == parser.Frontmatter:
	case fb.Kind == parser.CodeBlock:
		if fb.Fenced && atEnd && fi.block == li.block {
			a = lineStartOf(d.Source(), fb.Start)
		}
	default:
		a = lineStartOf(d.Source(), fb.Start)
	}
	switch {
	case !atEnd:
	case lb.Kind == parser.TableCell:
		if lb.Next == d.Block(lb.Parent).Next && li.block != fi.block {
			b = lineEndOf(d.Source(), lb.End)
		}
	case lb.Kind == parser.Frontmatter:
	case lb.Kind == parser.CodeBlock:
		if lb.Fenced && !lb.Open && atStart && fi.block == li.block {
			b = lb.End
		}
	default:
		b = lineEndOf(d.Source(), lb.End)
	}
	if b < a {
		a, b = b, a
	}
	body := st.hardBreaks(d.Source(), a, b)
	prefix := st.openAt(fi.block, a)
	suffix := st.closeAt(li.block, b)
	// Emphasis's delimiters open and close nothing next to whitespace,
	// as **bold **: what the selection has at its ends goes outside them.
	var lead, trail string
	if st.inEmphasis(fi.block, a) {
		rest := strings.TrimLeftFunc(body, unicode.IsSpace)
		lead, body = body[:len(body)-len(rest)], rest
	}
	if st.inEmphasis(li.block, b) {
		rest := strings.TrimRightFunc(body, unicode.IsSpace)
		trail, body = body[len(rest):], rest
	}
	if body == "" {
		return lead + trail
	}
	return lead + prefix + body + suffix + trail
}

// inEmphasis reports whether the innermost span of block i whose syntax
// copying completes, that offset at falls inside, is emphasis, strong or
// strikethrough.
func (st *viewState) inEmphasis(i, at int) bool {
	in := st.doc.Inlines(i)
	inner := -1
	for k := range in {
		if n := &in[k]; n.Start < at && at < n.End && st.openSyntax(in, k) != "" {
			inner = k
		}
	}
	if inner == -1 {
		return false
	}
	switch in[inner].Kind {
	case parser.Emphasis, parser.Strong, parser.Strikethrough:
		return true
	}
	return false
}

func lineEndOf(src string, off int) int {
	for off < len(src) && src[off] != '\n' && src[off] != '\r' {
		off++
	}
	return off
}

// openAt returns the opening syntax of the inline spans of block i that
// offset at falls inside, outermost first.
func (st *viewState) openAt(i, at int) string {
	in := st.doc.Inlines(i)
	var b strings.Builder
	for k := range in {
		n := &in[k]
		if n.Start < at && at < n.End {
			if open := st.openSyntax(in, k); open != "" {
				b.WriteString(open)
			}
		}
	}
	return b.String()
}

// closeAt returns the closing syntax of the inline spans of block i that
// offset at falls inside, innermost first.
func (st *viewState) closeAt(i, at int) string {
	in := st.doc.Inlines(i)
	var closes []string
	for k := range in {
		n := &in[k]
		if n.Start < at && at < n.End {
			if c := st.closeSyntax(in, k); c != "" {
				closes = append(closes, c)
			}
		}
	}
	slices.Reverse(closes)
	return strings.Join(closes, "")
}

func (st *viewState) openSyntax(in []parser.Inline, k int) string {
	n := &in[k]
	src := st.doc.Source()
	switch n.Kind {
	case parser.Emphasis, parser.Strong, parser.Strikethrough, parser.Link:
		if k+1 < n.Next {
			return src[n.Start:in[k+1].Start]
		}
	case parser.Code:
		return src[n.Start:codeStart(src, n)]
	}
	return ""
}

func (st *viewState) closeSyntax(in []parser.Inline, k int) string {
	n := &in[k]
	src := st.doc.Source()
	switch n.Kind {
	case parser.Emphasis, parser.Strong, parser.Strikethrough, parser.Link:
		if k+1 < n.Next {
			// The end of its last child.
			end := in[k+1].End
			for j := k + 1; j < n.Next; j = in[j].Next {
				end = in[j].End
			}
			return src[end:n.End]
		}
	case parser.Code:
		ticks := codeStart(src, n) - n.Start
		return src[n.End-ticks : n.End]
	}
	return ""
}

// linePad returns how many spaces a code line starts with that are not
// the source's at, standing for a tab partly taken by indentation.
func linePad(src, line string, at int) int {
	pad := 0
	for pad < len(line) && line[pad] == ' ' && !strings.HasPrefix(src[at:], line[pad:]) {
		pad++
	}
	return pad
}

func lineStartOf(src string, off int) int {
	for off > 0 && src[off-1] != '\n' && src[off-1] != '\r' {
		off--
	}
	return off
}
