package markdown

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/internal/tablehook"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// tableState keeps a table's column widths, which only grow while the
// table is being written, so that its columns do not jump as its cells
// fill, and the widths of its cells' text, by the cells' rows.
type tableState struct {
	widths *ui.Signal[[]float32]
	cells  map[*blockRow]cellWidth
	// buf is where a sync measures the widths.
	buf   []float32
	base  spanStyle
	lines bool
}

// cellWidth is the width of a cell's text as it was at a revision.
type cellWidth struct {
	rev   uint32
	end   int
	width float32
}

// syncTable makes a table's rows and cells follow it, and its columns'
// widths their cells': as wide as their widest, up to
// Theme.TableMaxColumn, beyond which they wrap.
func (st *viewState) syncTable(r *blockRow, j int, base spanStyle) {
	d := st.doc
	th := &st.th
	b := d.Block(j)
	ts := r.tab
	if ts == nil {
		ts = &tableState{widths: ui.NewSignalFunc[[]float32](nil, slices.Equal), cells: map[*blockRow]cellWidth{}}
		r.tab = ts
	}
	cols := len(b.Align)
	padX := th.em(th.TableCellPadding[0])
	maxW := th.em(th.TableMaxColumn)
	// The widths are measured in the table's buffer, and become the
	// columns' only as they change.
	widths := slices.Grow(ts.buf[:0], cols)[:cols]
	clear(widths)
	// A table that ends the document stays open once written.
	writing := b.Open && d.Streaming()
	if writing {
		copy(widths, ts.widths.Peek())
	}
	ts.buf = widths
	rows := st.kidsOf(r)
	keep := 0
	// For small tables, the regular sync costs less than managing a
	// retained prefix. A custom resolver may change an earlier cell.
	if len(rows.cur)*cols >= 256 && st.tableAppend && writing &&
		st.synced == nil && st.o.Block == nil && st.o.LinkIcon == nil &&
		st.o.InlineMath == nil && ts.base == base && ts.lines == st.o.PreserveLineBreaks {
		keep = min(tablehook.RetainedRows(d, j), len(rows.cur))
		// Rows near the end may have changed opacity even though their
		// source did not. Their last cell marks their end in the source.
		if keep > 0 && d.Block(j+keep*(cols+1)).End > st.tableStable {
			lo, hi := 0, keep
			for lo < hi {
				mid := (lo + hi + 1) / 2
				if d.Block(j+mid*(cols+1)).End <= st.tableStable {
					lo = mid
				} else {
					hi = mid - 1
				}
			}
			keep = lo
		}
	}
	ts.base, ts.lines = base, st.o.PreserveLineBreaks
	// Keep selection, copy and anchors able to find the retained rows.
	// These rows need no parsing, style updates or width lookups.
	for _, row := range rows.cur[:keep] {
		row.pass = st.pass
		for _, cell := range row.kidRows() {
			cell.pass = st.pass
		}
	}
	rows.n = keep
	for k := j + 1 + keep*(cols+1); k < b.Next; k = d.Block(k).Next {
		row := st.rowOf(r, k)
		if row.number == nil {
			row.number = ui.NewSignal(0)
		}
		row.number.Set(rows.n)
		rb := d.Block(k)
		s := base
		if rb.Header {
			s.weight = th.StrongWeight
		}
		cells := st.kidsOf(row)
		for cell := k + 1; cell < rb.Next && cells.n < cols; cell = d.Block(cell).Next {
			cr := st.rowOf(row, cell)
			if cr.number == nil {
				cr.number, cr.plain = ui.NewSignal(0), ui.NewSignal("")
			}
			cr.number.Set(cells.n)
			built := st.syncPara(cr, cell, s)
			cb := d.Block(cell)
			cw, ok := ts.cells[cr]
			if !ok || built && (cw.rev != cb.Revision() || cw.end != cb.End || cb.Healed() || !cr.para.fading) {
				// As wide as what the cell shows: its spans, code in its
				// own font, and its objects.
				cw = cellWidth{cb.Revision(), cb.End, st.measure(&cr.para, s)}
				ts.cells[cr] = cw
			}
			k := cells.n
			widths[k] = max(widths[k], min(cw.width, maxW)+2*padX+1)
			cells.add(cr)
		}
		if keep != 0 {
			for _, cell := range cells.cur {
				if cell.pass != st.pass {
					delete(ts.cells, cell)
				}
			}
		}
		st.setKids(row, &cells)
		rows.add(row)
	}
	if keep == 0 {
		st.setKids(r, &rows)
		for cr := range ts.cells {
			if cr.pass != st.pass {
				delete(ts.cells, cr)
			}
		}
	} else {
		for _, row := range rows.cur[keep:] {
			if row.pass != st.pass {
				delete(r.kidMap, row.key)
				for _, cell := range row.kidRows() {
					delete(ts.cells, cell)
				}
			}
		}
		publishKids(r, &rows)
	}
	if !slices.Equal(widths, ts.widths.Peek()) {
		ts.widths.Set(slices.Clone(widths))
	}
}

// measure returns the width of paragraph p in base style s, on one line.
func (st *viewState) measure(p *para, s spanStyle) float32 {
	th := &st.th
	spans := p.spans
	if len(p.objects) > 0 {
		// An object is as wide as it draws.
		spans = slices.Clone(spans)
		for _, pc := range p.pieces {
			if pc.obj > 0 {
				spans[pc.end-1].ObjectWidth = p.objects[pc.obj-1].w
			}
		}
	}
	l := st.c.ShapeRichText(spans, style.Of(style.Font(th.Font), style.FontSize(th.FontSize), style.FontWeight(s.weight)), 0)
	return l.Width
}

// A column rule paints only inside its cell. A Draw has unknown bounds
// after a resize, forcing offscreen cells and their text to paint too.
type columnRule struct {
	color  Color
	column *ui.Signal[int]
}

func (r columnRule) PaintMaterial(p *ui.Painter, b ui.Rect, _ [4]float32) {
	if r.column.Peek() == 0 {
		return
	}
	b.W = 1
	p.Fill(b, r.color, 0)
}

// table makes a table: rows of cells as wide as their columns, scrolling
// sideways when wider than the view.
func (st *viewState) table(r *blockRow) {
	th := &st.th
	ts := r.tab
	padX, padY := th.em(th.TableCellPadding[0]), th.em(th.TableCellPadding[1])
	border := th.TableBorder
	ui.Column().Style(style.Overflow(style.ScrollX), style.Align(style.Start)).Children(func() {
		grid := ui.Column().Style(style.BorderWidth(1), style.BorderColor(border), style.Radius(th.em(0.3)), style.Overflow(style.Clip), style.NoShrink(true)).Role(ui.RoleTable)
		grid.Children(func() {
			ui.For(kidsSignal(r), rowKey, func(row *blockRow) {
				header := row.key.header
				el := ui.Row().Role(ui.RoleRow).Style(style.Dynamic(func() style.Attr {
					s := style.Align(style.Stretch)
					if header {
						s = style.Of(s, style.Background(th.TableHeader))
					} else if row.number.Get()%2 == 1 && th.TableStripe.IsSet() {
						// Every other row after the header.
						s = style.Of(s, style.Background(th.TableStripe))
					}
					return s
				}))
				el.Draw(func(p *ui.Painter, b ui.Rect) {
					if row.number.Peek() > 0 {
						p.Fill(ui.Rect{X: b.X, Y: b.Y, W: b.W, H: 1}, border, 0)
					}
				})
				el.Children(func() {
					ui.For(kidsSignal(row), rowKey, func(cell *blockRow) {
						role := ui.RoleCell
						if header {
							role = ui.RoleColumnHeader
						}
						box := ui.Column().Role(role).Style(style.Dynamic(func() style.Attr {
							k := cell.number.Get()
							s := style.Of(style.Padding(padY, padX), style.NoShrink(true))
							if w := ts.widths.Get(); k < len(w) {
								s = style.Of(s, style.Width(w[k]))
							}
							return s
						}))
						box.Label(cell.plain)
						box.Material(columnRule{border, cell.number})
						box.Children(func() {
							align := style.Start
							switch cell.key.align {
							case parser.AlignCenter:
								align = style.Center
							case parser.AlignRight:
								align = style.End
							}
							s := style.TextAlign(align)
							if header {
								s = style.Of(s, style.FontWeight(th.StrongWeight))
							}
							st.text(cell, s)
						})
					})
				})
			})
		})
	})
}

// spansText returns the text of spans.
func spansText(spans []ui.Span) string {
	n := 0
	for _, s := range spans {
		n += len(s.Text)
	}
	b := make([]byte, 0, n)
	for _, s := range spans {
		b = append(b, s.Text...)
	}
	return string(b)
}
