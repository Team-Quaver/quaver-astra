package ui

import (
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// A CellsStyle paints the block of cells a Table chooses (CellSelect),
// and the rows chosen, in its own colors rather than the accent, as a
// spreadsheet does: the chosen cells stand out over their rows, and the
// rows alternate.
//
//	grid.CellsStyle(ui.CellsStyle{
//		Cell:     s.Palette.Accent,
//		CellText: s.Palette.AccentText,
//		Row:      s.Palette.Accent.Alpha(0.12),
//		Stripe:   s.Palette.Text.Alpha(0.04),
//	})
//
// A zero color paints none, leaving the table's background, except where
// Cell is zero: the block then shows as chosen rows do, in the accent
// while the table has the focus and in gray without it.
type CellsStyle struct {
	// Cell is the background of the cells of the block, and the border of
	// the cursor where it is out of the block.
	Cell style.Color
	// CellText is the color of their text and of the cursor's border in
	// the block, as AccentText is of chosen rows.
	CellText style.Color
	// Row is the background of the rows chosen.
	Row style.Color
	// Stripe is the background of every other row.
	Stripe style.Color
}

// ColumnRange is the columns of the block of cells a Table chooses
// (CellSelect), by column ID (TableColumn.ID, or Title).
type ColumnRange struct {
	// Cursor is the column the keys move from, where the border shows.
	Cursor string
	// Anchor is the column Shift extends the columns from.
	Anchor string
	// All chooses every column, as a click on a RowHeader cell does.
	All bool
}

// cellLook is what a row of a table choosing cells shows them by.
type cellLook struct {
	st cellState
	// border is the color of the cursor's border, by column, unset for
	// none.
	border []style.Color
}

// cellState is the state of a row of a table choosing cells: whether it
// is chosen, whether it is the one the keys move from, whether the table
// has the focus, the block's columns, and the columns' layout.
type cellState struct {
	on, cur, focus bool
	cells          ColumnRange
	ver            int
	// inCell is what holds the focus inside the rows (TableElement.inCell).
	inCell nodeID
}

// CellSelect makes the table choose a block of cells, as a spreadsheet:
// the rows SelectMany chooses, and of them the columns cells holds, from
// Anchor to Cursor in the order shown. A click on a cell chooses its row
// and its column, a Shift-click extends both, a Cmd-click adds the row
// keeping the columns, and a drag over the cells chooses those it goes
// over. Left and Right move the Cursor's column, Shift with them extends
// the columns; the keys that move the rows without Shift leave one column,
// and Cmd+A chooses every cell. The cells of the block show as a chosen
// row does, or as CellsStyle says, and the Cursor's cell has a border
// while the table has the focus. Cells of a RowHeader column choose whole
// rows. It needs SelectMany, given first.
//
//	ui.Table(rows, Row.Key, cols, cell).SelectMany(app.rows).CellSelect(app.cells)
func (tb *TableElement[T, K]) CellSelect(cells *Signal[ColumnRange]) *TableElement[T, K] {
	l := tb.Rows
	if l.ch.set == nil {
		panic("ui: a table chooses cells (CellSelect) among the rows SelectMany chooses: give SelectMany first")
	}
	tb.cells = cells
	t := tb.t
	e := t.e
	l.ownLook = true
	l.DragSelect()
	l.across = &dragAcross{
		to:     tb.cellDragTo,
		area:   tb.scrolledArea,
		chosen: tb.holdCell,
		commit: tb.commitHeld,
		clear:  func() { tb.held = false },
	}
	// The cursor's column stays made out of view (VirtualColumns), for the
	// keys to move from it.
	t.keep = func(j int) bool { return t.cols[j].id() == cells.Peek().Cursor }
	t.look = func(s *tableStrip, j int) { tb.styleCell(s, j) }
	placed := l.v.placed
	l.v.placed = func(r *vrow[T, K]) {
		placed(r)
		if s := t.strips[r.node]; s != nil && s.look != nil {
			tb.styleRow(r, s)
		}
	}
	// A cell whose editor takes the focus shows what it holds: the list
	// keeps its focus (followFocusOwned), so the cells follow what in
	// them has it.
	tb.inCell = NewSignal(nodeID(0))
	if st := e.more(); st.owners != nil {
		if owned := st.owners[l.id]; owned != nil {
			st.owners[l.id] = func(on bool) {
				owned(on)
				in := e.focused
				if in == l.id || !e.inside(in, l.id) {
					in = 0
				}
				tb.inCell.Set(in)
			}
		}
	}
	// The keys edit the EditableText of the cursor's cell.
	l.pickEditor = tb.cellEditor
	keys := e.x(l.id).more.onKey
	l.OnKey(func(k KeyEvent) bool { return tb.cellKeys(k, keys) })
	// The Cursor names a column shown that is not a RowHeader column, and
	// the Anchor too.
	WatchFunc(func() ColumnRange {
		t.verSig.Get()
		return tb.fixCells(cells.Get())
	}, func(f, _ ColumnRange) {
		if f != cells.Peek() {
			cells.Set(f)
		}
	}, nil)
	return tb
}

// CellsStyle paints the block of cells chosen (CellSelect) and the rows
// chosen in st's colors. Give it before the rows show, in the chain that
// makes the table.
func (tb *TableElement[T, K]) CellsStyle(st CellsStyle) *TableElement[T, K] {
	tb.look = st
	return tb
}

// cellRow makes row r of strip s show the block of cells chosen.
func (tb *TableElement[T, K]) cellRow(r *vrow[T, K], s *tableStrip) {
	t := tb.t
	e := t.e
	l := tb.Rows
	s.look = &cellLook{border: make([]style.Color, len(t.cols))}
	k := r.key
	reactive.Bind(func() cellState {
		return cellState{on: l.ch.chosen(k), cur: l.ch.sel.Get() == k, focus: l.focus.Get(), cells: tb.cells.Get(), ver: t.verSig.Get(), inCell: tb.inCell.Get()}
	}, func(st cellState) {
		if e.n(r.node).flags&flagRemoved != 0 {
			return
		}
		s.look.st = st
		tb.styleRow(r, s)
		for _, j := range s.made {
			tb.styleCell(s, j)
		}
	})
	// A right-click on a cell out of the block chooses it, alone, for the
	// menu to act on it; on one in the block, it keeps the block.
	x := e.x(r.node)
	press := x.more.onPointer
	x.fingerPans = false
	x.moreOf().onPointer = func(ev PointerEvent) {
		if press != nil {
			press(ev)
		}
		tb.cellPointer(r, ev)
	}
	x.moreOf().menuPress = func(nodeID) {
		// The rows may have changed since this one was placed: it is its
		// item's, wherever it went, and opens no menu where it went away.
		i, ok := l.v.current(r)
		switch {
		case !ok:
			e.menuGone = true
			return
		case l.ch.keepOnMenu || l.v.header != nil && l.v.header(i):
			return
		}
		j := tb.columnAt(e.pointer)
		if j >= 0 && s.look.st.on && tb.inBlock(j) {
			return
		}
		l.ch.choose(i)
		if j >= 0 {
			id := t.cols[j].id()
			setByUser(tb.t.e, tb.id, tb.cells, ColumnRange{Cursor: id, Anchor: id, All: t.cols[j].RowHeader})
		}
	}
}

// styleRow shows row r chosen, or striped (CellsStyle), and tells
// assistive technology whether it is chosen.
func (tb *TableElement[T, K]) styleRow(r *vrow[T, K], s *tableStrip) {
	e := tb.t.e
	id := r.node
	st := s.look.st
	var bg style.Color
	switch {
	case st.on:
		bg = tb.look.Row
	case r.i%2 == 1:
		bg = tb.look.Stripe
	}
	look := tb.Rows.v.chosen[0]
	if bg.IsSet() {
		look = e.styles.with(look, style.Background(bg))
	}
	e.setBase(id, look)
	x := e.x(id)
	was := x.states
	x.states |= accessSelectable
	if st.on {
		x.states |= accessSelected
	} else {
		x.states &^= accessSelected
	}
	if x.states != was {
		e.mark(id, dirtyAccess)
	}
}

// styleCell shows the cell of column j of strip s in the block, or as the
// cursor's, or neither.
func (tb *TableElement[T, K]) styleCell(s *tableStrip, j int) {
	t := tb.t
	e := t.e
	id := s.cells[j]
	if id == 0 || s.look == nil {
		return
	}
	st := s.look.st
	col := &t.cols[j]
	on := st.on && (col.RowHeader && st.cells.All || !col.RowHeader && tb.inBlockOf(st.cells, j))
	at := st.cur && st.focus && !col.RowHeader && col.id() == st.cells.Cursor
	// Assistive technology hears it chosen, whatever it shows.
	chosen := on
	if e.focused != 0 && e.focused != id && e.inside(e.focused, id) {
		// A cell holding the focus, as an editor in it, shows what it
		// holds.
		on, at = false, false
	}
	bg, fg := style.Palette.Accent, style.Palette.AccentText
	if !st.focus {
		// In gray with the text's own color without the focus, as a
		// chosen row.
		bg, fg = style.Palette.SurfacePressed, style.Color{}
	}
	if c := tb.look.Cell; c.IsSet() {
		bg = c
	}
	if c := tb.look.CellText; c.IsSet() {
		fg = c
	}
	// Over the column's style, not the base, which holds the last look.
	cell := t.rowCellStyle(j)
	look := e.styles.styleID(cell[:]...)
	var border style.Color
	switch {
	case on:
		look = e.styles.with(look, style.Background(bg), style.TextColor(fg))
		if at {
			// The border in the text's color, on the cell's own.
			border = fg
			if !border.IsSet() {
				border = style.Palette.Text
			}
		}
	case at:
		// The border in the block's own color, the accent without one.
		border = tb.look.Cell
		if !border.IsSet() {
			border = style.Palette.Accent
		}
	}
	e.setBase(id, look)
	if s.look.border[j] != border {
		s.look.border[j] = border
		e.mark(id, dirtyPaint)
	}
	if x := e.x(id); x.more.draw == nil {
		x.moreOf().draw = func(p *Painter, r Rect) {
			if c := s.look.border[j]; c.IsSet() {
				p.Border(r, c, 1, 0)
			}
		}
	}
	x := e.x(id)
	was := x.states
	x.states |= accessSelectable
	if chosen {
		x.states |= accessSelected
	} else {
		x.states &^= accessSelected
	}
	if x.states != was {
		e.mark(id, dirtyAccess)
	}
}

// inside reports whether id is in the subtree of root.
func (e *engine) inside(id, root nodeID) bool {
	for ; id != 0; id = e.n(id).parent {
		if id == root {
			return true
		}
	}
	return false
}

// block returns the places of the first and the last column of the block
// of cells, shown in the order of the columns, hi below lo for none.
func (tb *TableElement[T, K]) block(c ColumnRange) (lo, hi int) {
	t := tb.t
	t.order()
	if c.All {
		return 0, len(t.cols) - 1
	}
	a, b := tb.colIndex(c.Anchor), tb.colIndex(c.Cursor)
	if a < 0 || b < 0 {
		return 0, -1
	}
	return min(t.pos[a], t.pos[b]), max(t.pos[a], t.pos[b])
}

// inBlockOf reports whether column j is one of the block c chooses.
func (tb *TableElement[T, K]) inBlockOf(c ColumnRange, j int) bool {
	if tb.t.cols[j].RowHeader {
		return false
	}
	lo, hi := tb.block(c)
	k := tb.t.pos[j]
	return k >= lo && k <= hi
}

// inBlock reports whether column j is one of the block chosen now, as a
// RowHeader column is of whole rows.
func (tb *TableElement[T, K]) inBlock(j int) bool {
	c := tb.cells.Peek()
	if tb.t.cols[j].RowHeader {
		return c.All
	}
	return tb.inBlockOf(c, j)
}

// colIndex returns the column whose ID is id, or -1.
func (tb *TableElement[T, K]) colIndex(id string) int {
	for j := range tb.t.cols {
		if tb.t.cols[j].id() == id {
			return j
		}
	}
	return -1
}

// nextCol returns the column shown from place k on by d that is not a
// RowHeader column, or -1.
func (tb *TableElement[T, K]) nextCol(k, d int) int {
	t := tb.t
	order := t.order()
	for k += d; k >= 0 && k < len(order); k += d {
		if !t.cols[order[k]].RowHeader {
			return order[k]
		}
	}
	return -1
}

// fixCells returns c with its Cursor on the first column shown that is
// not a RowHeader column when it names none, and its Anchor on the
// Cursor when it names none.
func (tb *TableElement[T, K]) fixCells(c ColumnRange) ColumnRange {
	t := tb.t
	if j := tb.colIndex(c.Cursor); j < 0 || t.cols[j].RowHeader {
		c.Cursor = ""
		if j := tb.nextCol(-1, 1); j >= 0 {
			c.Cursor = t.cols[j].id()
		}
	}
	if j := tb.colIndex(c.Anchor); j < 0 || t.cols[j].RowHeader {
		c.Anchor = c.Cursor
	}
	return c
}

// columnAt returns the column whose cells are at the window's point p,
// as the table shows them under the poses around it, the nearest when p
// is past them, or -1.
func (tb *TableElement[T, K]) columnAt(p Point) int {
	t := tb.t
	e := t.e
	h := t.head
	if h.rowW == 0 {
		return -1
	}
	g := t.geom(h.rowW)
	b := e.absRect(h.holder)
	// Where p is among the columns from the start of their row.
	lx := e.unpose(h.holder, p).X - b.X
	if e.rtlAt(h.holder) {
		lx = b.W - lx
	}
	order := t.order()
	if t.frozenN > 0 && lx < t.frozenW {
		for k := range t.frozenN {
			if lx < g.x[k]+g.w[k] {
				return order[k]
			}
		}
	}
	lx += h.s
	for k := t.frozenN; k < len(order); k++ {
		if lx < g.x[k]+g.w[k] {
			return order[k]
		}
	}
	if len(order) == 0 {
		return -1
	}
	return order[len(order)-1]
}

// holdCell reports whether a press at p hits a cell inside a block of
// more than one cell, so both rows and columns wait for release or drag.
func (tb *TableElement[T, K]) holdCell(rowChosen bool, p Point) bool {
	if !rowChosen {
		return false
	}
	j := tb.columnAt(p)
	if j < 0 || !tb.inBlock(j) {
		return false
	}
	if tb.Rows.ch.set.PeekLen() > 1 {
		return true
	}
	lo, hi := tb.block(tb.cells.Peek())
	order := tb.t.order()
	cols := 0
	for k := max(lo, 0); k <= hi && k < len(order); k++ {
		if !tb.t.cols[order[k]].RowHeader {
			cols++
			if cols > 1 {
				return true
			}
		}
	}
	return false
}

// commitHeld applies the column press kept while Rows.held waited for
// release or drag.
func (tb *TableElement[T, K]) commitHeld() {
	if !tb.held {
		return
	}
	tb.held = false
	c := tb.cells.Peek()
	if tb.heldAll {
		c.All = true
	} else {
		c = ColumnRange{Cursor: tb.heldID, Anchor: tb.heldID}
	}
	setByUser(tb.t.e, tb.id, tb.cells, c)
}

// cellPointer sets the columns of the block as the pointer presses a cell
// of row r and drags over the cells.
func (tb *TableElement[T, K]) cellPointer(r *vrow[T, K], ev PointerEvent) {
	t := tb.t
	l := tb.Rows
	if ev.Button != 0 {
		return
	}
	if i, ok := l.v.current(r); !ok || l.v.header != nil && l.v.header(i) {
		return
	}
	switch ev.Kind {
	case PointerPress:
		j := tb.columnAt(ev.Window)
		if j < 0 {
			return
		}
		if l.held {
			tb.held = true
			tb.heldID, tb.heldAll = t.cols[j].id(), t.cols[j].RowHeader
			return
		}
		tb.held = false
		c, id := tb.cells.Peek(), t.cols[j].id()
		switch {
		case t.cols[j].RowHeader:
			c.All = true
		case ev.Mods&Shift != 0:
			c.Cursor, c.All = id, false
		case ev.Mods&Cmd != 0:
			return
		default:
			c = ColumnRange{Cursor: id, Anchor: id}
		}
		setByUser(tb.t.e, tb.id, tb.cells, c)
	case PointerMove:
		if d := l.drag; d != nil && d.on {
			tb.cellDragTo(ev.Window.X)
		}
	}
}

// cellDragTo sets the Cursor's column to the one at the window's x, as a
// drag over the cells goes.
func (tb *TableElement[T, K]) cellDragTo(x float32) {
	t := tb.t
	c := tb.cells.Peek()
	from := tb.colIndex(c.Anchor)
	if c.All || from < 0 {
		return // whole rows, from a row header
	}
	to := tb.columnAt(Point{x, t.e.pointer.Y})
	if to < 0 {
		return
	}
	if t.cols[to].RowHeader {
		// Over a RowHeader column, the nearest of the others toward the
		// cell pressed.
		dir := 1
		if t.pos[to] > t.pos[from] {
			dir = -1
		}
		if to = tb.nextCol(t.pos[to], dir); to < 0 {
			return
		}
	}
	c.Cursor = t.cols[to].id()
	setByUser(tb.t.e, tb.id, tb.cells, c)
}

// scrolledArea returns the part of the rows that scrolls sideways, in
// the window: beside the frozen columns.
func (tb *TableElement[T, K]) scrolledArea() (x, w float32) {
	t := tb.t
	b := tb.Rows.Bounds()
	fw := min(t.frozenW, b.W)
	if t.e.rtlAt(tb.Rows.id) {
		return b.X, b.W - fw
	}
	return b.X + fw, b.W - fw
}

// cellKeys moves the Cursor's column with Left and Right, extending the
// columns with Shift, as the screen shows them right to left too; the
// keys that move the rows without Shift leave one column, and Cmd+A
// chooses every column. keys are the list's.
func (tb *TableElement[T, K]) cellKeys(k KeyEvent, keys func(KeyEvent) bool) bool {
	t := tb.t
	e := t.e
	l := tb.Rows
	if e.focused != l.id && e.editor() != nil {
		return false
	}
	d := 0
	if k.Mods&^Shift == 0 && !tb.outline {
		switch k.Key {
		case KeyLeft:
			d = -1
		case KeyRight:
			d = 1
		}
	}
	if d != 0 {
		if e.rtlAt(l.id) {
			d = -d
		}
		c := tb.cells.Peek()
		if j := tb.colIndex(c.Cursor); j >= 0 {
			if next := tb.nextCol(t.pos[j], d); next >= 0 {
				c.Cursor = t.cols[next].id()
				tb.revealColumn(next)
			}
		}
		if k.Mods&Shift == 0 {
			c.Anchor, c.All = c.Cursor, false
			// One cell, as the keys moving the rows leave one row.
			if cur, ok := l.ch.cursor(); ok {
				l.ch.choose(cur)
			}
		}
		setByUser(tb.t.e, tb.id, tb.cells, c)
		return true
	}
	if !keys(k) {
		return false
	}
	c := tb.cells.Peek()
	switch {
	case k.Key == KeyA && k.Mods == Cmd:
		c.All = true
	case k.Mods&Shift == 0:
		switch k.Key {
		case KeyUp, KeyDown, KeyHome, KeyEnd, KeyPageUp, KeyPageDown:
			c.Anchor, c.All = c.Cursor, false
		}
	}
	setByUser(tb.t.e, tb.id, tb.cells, c)
	return true
}

// revealColumn scrolls the rows sideways as little as shows column j.
func (tb *TableElement[T, K]) revealColumn(j int) {
	t := tb.t
	e := t.e
	k := t.pos[j]
	if k < t.frozenN || t.head.rowW == 0 {
		return // pinned: always in view
	}
	g := t.geom(t.head.rowW)
	v := tb.Rows.v
	l, _, _, _ := e.style(v.id).edges()
	rowW := v.rowWidth()
	x := g.x[k]
	if e.rtlAt(v.id) {
		x = rowW - x - g.w[k]
	}
	left := float32(0)
	if v.side != nil {
		left = v.side.left(v.w, e.rtlAt(v.id))
	}
	v.revealSide(l-left+x, g.w[k], false)
}

// chooseEveryCell chooses every row and every column, as a click on the
// header of a RowHeader column does.
func (tb *TableElement[T, K]) chooseEveryCell() {
	if tb.cells == nil {
		return
	}
	l := tb.Rows
	reactive.Batch(func() {
		l.ch.all()
		c := tb.cells.Peek()
		c.All = true
		setByUser(tb.t.e, tb.id, tb.cells, c)
	})
	tb.t.e.setFocus(l.id, false)
}

// CellSelected reports whether the cell of the item keyed k and column col
// is chosen: its row is chosen and, in a table choosing cells
// (CellSelect), its column is in the block, or it is a RowHeader cell of
// a row chosen with every column. In a table that does not choose cells,
// every cell of a chosen row is. A binding reading it follows it, as a
// cell styling what it holds.
func (tb *TableElement[T, K]) CellSelected(k K, col int) bool {
	l := tb.Rows
	if col < 0 || col >= len(tb.t.cols) || !l.ch.chosen(k) {
		return false
	}
	if tb.cells == nil {
		return true
	}
	c := tb.cells.Get()
	tb.t.verSig.Get()
	if tb.t.cols[col].RowHeader {
		return c.All
	}
	return tb.inBlockOf(c, col)
}

// SelectedColumns returns the IDs of the columns of the block of cells
// chosen (CellSelect), in the order shown, without RowHeader columns.
func (tb *TableElement[T, K]) SelectedColumns() []string {
	if tb.cells == nil {
		return nil
	}
	t := tb.t
	lo, hi := tb.block(tb.cells.Peek())
	var ids []string
	order := t.order()
	for k := max(lo, 0); k <= hi && k < len(order); k++ {
		if col := &t.cols[order[k]]; !col.RowHeader {
			ids = append(ids, col.id())
		}
	}
	return ids
}

// SelectColumns chooses every row of a table choosing cells (CellSelect)
// and the columns from the one whose ID is from to the one whose ID is to,
// which becomes the Cursor.
func (tb *TableElement[T, K]) SelectColumns(from, to string) {
	if tb.cells == nil {
		return
	}
	reactive.Batch(func() {
		tb.Rows.ch.all()
		setByUser(tb.t.e, tb.id, tb.cells, ColumnRange{Cursor: to, Anchor: from})
	})
}
