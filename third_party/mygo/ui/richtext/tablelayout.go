package richtext

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
	"unsafe"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/ui"
)

// A table is its rows, paragraphs of style Row next to each other, each a
// row of the editor's list. Its columns are as wide as its widest cells
// fit, shared by its rows: they are worked out once for the table and the
// width, and again when a row of it changes.

// cellPadding is the room around a cell's text, in DIPs.
func (lk *look) cellPadding() (x, y float32) {
	return lk.size * lk.TableCellPadding[0], lk.size * lk.TableCellPadding[1]
}

// minColumnWidth is how narrow a column gets, in ems, its padding in it:
// an empty column stays wide enough to click into.
const minColumnWidth = 3

// measuredRows is how many of a table's rows its columns take their widths
// from, its first.
const measuredRows = 100

// rowColumns returns how many columns the table of a row of style st with
// cells cells has.
func rowColumns(st ParagraphStyle, cells int) int { return max(len(st.Columns), cells, 1) }

// tableSpan is a table's columns, for its rows and the width they were
// worked out in: first is its first row's id, sig the signature of its
// rows (tableSig), a and z its rows as last found.
type tableSpan struct {
	first  uint64
	sig    uint64
	width  float32
	gen    uint32
	a, z   int
	widths []float32
	key    string
}

// tableOf returns the first and last rows of the table holding row p.
func tableOf(t Text, p int) (int, int) {
	s := t.seq()
	n := t.ParagraphCount()
	a, z := p, p
	for a > 0 && sameTable(seqAt(s, a-1).style, seqAt(s, a).style) {
		a--
	}
	for z+1 < n && sameTable(seqAt(s, z).style, seqAt(s, z+1).style) {
		z++
	}
	return a, z
}

// tableSig returns a signature of the rows a to z of a table: how many
// they are, and the ids, runs and styles of those its columns are worked
// out from, which change as they are edited.
func tableSig(t Text, a, z int) uint64 {
	h := uint64(14695981039346656037)
	mix := func(v uint64) { h = (h ^ v) * 1099511628211 }
	mix(uint64(z - a))
	seqEach(t.seq(), a, func(i int, p *richPara) bool {
		runs, n := fingerprint(p)
		mix(p.id)
		mix(uint64(uintptr(unsafe.Pointer(runs))))
		mix(uint64(n))
		for _, c := range p.style.Columns {
			mix(uint64(c))
		}
		mix(uint64(p.style.Row))
		return i < min(z, a+measuredRows-1)
	})
	return h
}

// tableKey returns the widths of the columns of row p's table, encoded, at
// the width the editor lays out at.
func (ed *editor) tableKey(t Text, p int) string {
	ts := ed.tableWidths(t, p, ed.width)
	if ts == nil {
		return ""
	}
	return ts.key
}

// tableWidths returns the columns of row p's table, as a browser lays a
// table out: each column as wide as its widest cell unwrapped, as wide as
// that when it fits; when that's wider than width, the columns narrower
// than an equal share keep their width and the others share what's left,
// wrapping. They are worked out once for a table's rows and the width,
// whatever changes elsewhere, and found once for each version of the text.
func (ed *editor) tableWidths(t Text, p int, width float32) *tableSpan {
	if width <= 0 {
		return nil
	}
	if !ed.tableText.Same(t) {
		ed.tableText = t
		clear(ed.tableAt)
		ed.tableAt = ed.tableAt[:0]
	}
	i, at := slices.BinarySearchFunc(ed.tableAt, p, func(r tableRows, p int) int {
		switch {
		case r.z < p:
			return -1
		case r.a > p:
			return 1
		}
		return 0
	})
	if at {
		if ts := ed.tableAt[i].ts; ts.width == width && ts.gen == ed.lookGen {
			return ts
		}
	}
	a, z := tableOf(t, p)
	first := seqAt(t.seq(), a).id
	sig := tableSig(t, a, z)
	var found *tableSpan
	for _, ts := range ed.tables {
		if ts.first == first && ts.sig == sig && ts.width == width && ts.gen == ed.lookGen {
			found = ts
			break
		}
	}
	if found == nil {
		found = ed.workColumns(t, p, a, z, width)
		found.first, found.sig = first, sig
		// The table's columns as they were go.
		kept := ed.tables[:0]
		for _, ts := range ed.tables {
			if ts.first != first {
				kept = append(kept, ts)
			}
		}
		ed.tables = append(kept, found)
		if len(ed.tables) > 64 {
			ed.tables = ed.tables[1:]
		}
	}
	found.a, found.z = a, z
	if r := (tableRows{a, z, found}); at {
		ed.tableAt[i] = r
	} else {
		ed.tableAt = slices.Insert(ed.tableAt, i, r)
	}
	return found
}

// tableRows is a table's rows, a to z, of a version of the text, and its
// columns.
type tableRows struct {
	a, z int
	ts   *tableSpan
}

// workColumns works out the columns of the table of rows a to z, of row p.
func (ed *editor) workColumns(t Text, p, a, z int, width float32) *tableSpan {
	lk := &ed.look
	var want []float32
	for q := a; q <= min(z, a+measuredRows-1); q++ {
		for k, w := range ed.naturalWidths(t, q) {
			if k >= len(want) {
				want = append(want, 0)
			}
			want[k] = max(want[k], w)
		}
	}
	n := max(len(want), len(seqAt(t.seq(), p).style.Columns), 1)
	for len(want) < n {
		want = append(want, 0)
	}
	padX, _ := lk.cellPadding()
	var sum float32
	for k := range want {
		want[k] = max(want[k]+2*padX, lk.size*minColumnWidth)
		sum += want[k]
	}
	avail := max(width-1, 1)
	out := make([]float32, n)
	if sum <= avail {
		copy(out, want)
	} else {
		fixed := make([]bool, n)
		left, free := avail, n
		for changed := true; changed && free > 0; {
			changed = false
			share := left / float32(free)
			for k := range want {
				if !fixed[k] && want[k] <= share {
					fixed[k], out[k] = true, want[k]
					left -= want[k]
					free--
					changed = true
				}
			}
		}
		for k := range want {
			if !fixed[k] {
				out[k] = max(left/float32(free), 1)
			}
		}
	}
	var key strings.Builder
	for _, w := range out {
		key.WriteString(strconv.FormatFloat(float64(w), 'f', 2, 32))
		key.WriteByte(' ')
	}
	return &tableSpan{width: width, gen: ed.lookGen, widths: out, key: key.String()}
}

// naturalWidths returns the width of each of row q's cells on one line,
// its widest line where it breaks, kept until the row's runs change.
func (ed *editor) naturalWidths(t Text, q int) []float32 {
	para := seqAt(t.seq(), q)
	runs, nruns := fingerprint(para)
	if c, ok := ed.natural[para.id]; ok && c.runs == runs && c.nruns == nruns && c.style == para.style && c.gen == ed.lookGen {
		return c.widths
	}
	lk := &ed.look
	ts := lk.paraStyle(para.style)
	var ws []float32
	cell := func(s string, spans []text.Span) {
		p := text.Params{Text: strings.ReplaceAll(s, string(CellLineBreak), "\n"), Style: ts}
		if len(spans) > 0 {
			p.Spans = text.EncodeSpans(spans)
		}
		ws = append(ws, ed.ts.Layout(p).Width)
	}
	line := lineOf(t, q)
	var b strings.Builder
	var spans []text.Span
	end := 0
	off, at := 0, 0
	for _, r := range para.runs {
		if at >= para.n {
			break
		}
		n := min(r.n, para.n-at)
		e := off
		for i := 0; i < n && e < len(line); i++ {
			_, size := utf8.DecodeRuneInString(line[e:])
			e += size
		}
		_, sp := lk.runLookOf(r.a, para.style)
		for rest := line[off:e]; ; {
			part, after, cut := strings.Cut(rest, string(CellSeparator))
			if part != "" {
				b.WriteString(part)
				end += utf8.RuneCountInString(part)
				sp.End = end
				spans = append(spans, sp)
			}
			if !cut {
				break
			}
			cell(b.String(), spans)
			b.Reset()
			spans, end = spans[:0], 0
			rest = after
		}
		off, at = e, at+n
	}
	cell(b.String(), spans)
	if ed.natural == nil || len(ed.natural) > 4096 {
		ed.natural = map[uint64]naturalCells{}
	}
	ed.natural[para.id] = naturalCells{runs: runs, nruns: nruns, style: para.style, gen: ed.lookGen, widths: ws}
	return ws
}

// naturalCells are a row's cells' widths on one line, for the runs and
// style they were measured for.
type naturalCells struct {
	runs   *attrRun
	nruns  int
	style  ParagraphStyle
	gen    uint32
	widths []float32
}

// layRow lays a row's text out in its table's columns: its runs' spans
// cut at the tabs, each cell's lines broken at its line separators.
func (ed *editor) layRow(p int, s string, spans []text.Span, ts text.Style, st ParagraphStyle, width float32) *rowText {
	lk := &ed.look
	var widths []float32
	if tw := ed.tableWidths(ed.text, p, ed.width); tw != nil {
		widths = tw.widths
	}
	runes := []rune(s)
	cells := rowCells(runes)
	if len(widths) == 0 {
		n := rowColumns(st, len(cells))
		widths = make([]float32, n)
		for k := range widths {
			widths[k] = max(width/float32(n), 1)
		}
	}
	n := len(widths)
	padX, padY := lk.cellPadding()
	t := &rowText{edges: []float32{0}}
	for _, w := range widths {
		t.edges = append(t.edges, t.edges[len(t.edges)-1]+w)
	}
	t.w = t.edges[n]
	var tallest float32
	for k, c := range cells {
		colW := widths[min(k, n-1)]
		var cs []text.Span
		for _, sp := range spans {
			if sp.End <= c[0] {
				continue
			}
			x := sp
			x.End = min(sp.End, c[1]) - c[0]
			if x.End > 0 {
				cs = append(cs, x)
			}
			if sp.End >= c[1] {
				break
			}
		}
		params := text.Params{Text: strings.ReplaceAll(string(runes[c[0]:c[1]]), string(CellLineBreak), "\n"),
			Style: ts, Width: max(colW-2*padX, 1), KeepSpaces: true}
		switch columnAlign(st.Columns, k) {
		case AlignCenter:
			params.Align = text.Center
		case AlignEnd:
			params.Align = text.End
		}
		if len(cs) > 0 {
			params.Spans = text.EncodeSpans(cs)
		}
		l := ed.ts.Layout(params)
		h := l.Height
		if len(l.Lines) == 0 {
			_, _, h = ed.ts.Metrics(ts)
		}
		tallest = max(tallest, h)
		x := t.edges[min(k, n-1)] + padX
		t.cells = append(t.cells, rowCell{l: l, x: x, y: padY, r0: c[0], r1: c[1]})
	}
	t.h = tallest + 2*padY
	return t
}

// rowCells returns where each cell of a row's runes starts and ends.
func rowCells(runes []rune) [][2]int {
	var out [][2]int
	start := 0
	for i, r := range runes {
		if r == CellSeparator {
			out = append(out, [2]int{start, i})
			start = i + 1
		}
	}
	return append(out, [2]int{start, len(runes)})
}

// paintRow paints a row's grid behind its text: the header's fill, its
// lines between cells and around the table.
func (ed *editor) paintRow(p *ui.Painter, pv *paraView, t *rowText, x, y float32) {
	lk := &ed.look
	line := lk.TableBorder
	if pv.key.style.Row == HeaderRow {
		p.Fill(ui.Rect{X: x, Y: y, W: t.w, H: t.h}, lk.TableHeaderBackground, 0)
	}
	if pv.key.ctx.header {
		p.Fill(ui.Rect{X: x, Y: y, W: t.w, H: 1}, line, 0)
	}
	p.Fill(ui.Rect{X: x, Y: y + t.h - 1, W: t.w, H: 1}, line, 0)
	for _, e := range t.edges {
		ex := min(x+e, x+t.w-1)
		p.Fill(ui.Rect{X: ex, Y: y, W: 1, H: t.h}, line, 0)
	}
}
