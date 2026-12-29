package ui

import (
	"maps"
	"slices"
	"sort"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// tableCore is what the header and the rows of a Table share, apart from
// its items: its columns, the layout the user gave them, and where they
// go in a row. The header and each row place their cells themselves
// (tableStrip), at the places the columns' widths give them, as the rows
// scroll sideways by the list's sideScroll.
type tableCore struct {
	e    *engine
	c    *Context
	cols []TableColumn
	// owner is the table's element, whose OnChange runs as the user
	// moves, widens or fits a column.
	owner nodeID
	// lay is the order and the widths the user gave the columns, saved
	// the signal Columns gave, written as a gesture ends.
	lay   TableLayout
	saved *Signal[TableLayout]
	// ver counts the changes of the columns' order and widths, verSig
	// for bindings following them.
	ver    int
	verSig *Signal[int]
	// ord is the columns in the order shown, pos their places, frozenN
	// how many lead pinned, frozenW how wide they are, and leastW how
	// wide a row is at least, the room of the rows' scroll bar, barW,
	// after its columns, all as of ordVer.
	ord, pos []int
	frozenN  int
	frozenW  float32
	leastW   float32
	barW     float32
	ordVer   int
	// g is where the columns go in a row as wide as gW, as of gVer and
	// gBar.
	g    tableGeom
	gVer int
	gW   float32
	gBar float32
	// frozen says a column is Frozen: the header and the rows hold the
	// cells scrolling in a box of their own, beside those pinned.
	frozen   bool
	virtCols bool
	// padY is the padding of the rows' cells above and below.
	padY float32
	head *tableStrip
	list nodeID
	side *sideScroll
	// rowsW returns how wide the view of the rows is.
	rowsW  func() float32
	strips map[nodeID]*tableStrip
	// move and resize are the gestures on the header.
	move   tableMove
	resize tableResize
	// keep, when set, reports whether a row keeps column j made out of
	// view (VirtualColumns), as the cursor's of a table choosing cells;
	// look styles a cell made in a row.
	keep func(j int) bool
	look func(s *tableStrip, j int)
}

// tableGeom is where the columns go in a row: by their place, from the
// row's start, and how wide.
type tableGeom struct {
	x, w []float32
	// allW says every column has a width: none shares the room left.
	allW bool
}

// tableMove is a header pressed, which moves its column once dragged.
type tableMove struct {
	on, moving bool
	col        int
	// at is where the press was, shift how far the column's place moved
	// since, dx how far the header is from its place.
	at, shift, dx float32
	from          TableLayout
}

// tableResize is an edge of a header pressed, which resizes its column.
type tableResize struct {
	on       bool
	col      int
	at, from float32
	was      TableLayout
}

func newTableCore(c *Context, cols []TableColumn) *tableCore {
	t := &tableCore{e: c.e, c: c, cols: cols, verSig: NewSignal(0).OwnedWrite(), padY: 6, strips: map[nodeID]*tableStrip{}, ordVer: -1, gVer: -1}
	for _, col := range cols {
		t.frozen = t.frozen || col.Frozen
	}
	return t
}

// width returns the width of column j: the user's, or the table's, or
// false for one sharing the room left.
func (t *tableCore) width(j int) (float32, bool) {
	col := &t.cols[j]
	w := col.Width
	if v, ok := t.lay.Widths[col.id()]; ok && !col.Fixed {
		w = v
	}
	if w <= 0 {
		return 0, false
	}
	return clampWidth(col, w), true
}

func clampWidth(col *TableColumn, w float32) float32 {
	if col.MaxWidth > 0 {
		w = min(w, col.MaxWidth)
	}
	return max(w, col.MinWidth, 16)
}

// order returns the columns in the order shown: those the layout names in
// its order, the others after them in theirs, and Fixed columns where they
// are.
func (t *tableCore) order() []int {
	bar := t.barRoom()
	if t.ordVer == t.ver && t.barW == bar {
		return t.ord
	}
	t.ordVer, t.barW = t.ver, bar
	cols := t.cols
	var named []int
	for _, id := range t.lay.Order {
		if j := slices.IndexFunc(cols, func(col TableColumn) bool { return col.id() == id }); j >= 0 && !cols[j].Fixed && !slices.Contains(named, j) {
			named = append(named, j)
		}
	}
	movable := named
	for j := range cols {
		if !cols[j].Fixed && !slices.Contains(named, j) {
			movable = append(movable, j)
		}
	}
	t.ord, t.pos = t.ord[:0], slices.Grow(t.pos[:0], len(cols))[:len(cols)]
	for j := range cols {
		if cols[j].Fixed {
			t.ord = append(t.ord, j)
		} else {
			t.ord = append(t.ord, movable[0])
			movable = movable[1:]
		}
	}
	// The least width of a row, and the run of Frozen columns with widths
	// from the first, which are pinned.
	t.leastW, t.frozenN, t.frozenW = 0, 0, 0
	for k, j := range t.ord {
		t.pos[j] = k
		w, ok := t.width(j)
		if ok {
			t.leastW += w
		} else {
			t.leastW += max(cols[j].MinWidth, tableFlexMin)
		}
		if ok && cols[j].Frozen && k == t.frozenN {
			t.frozenN++
			t.frozenW += w
		}
	}
	t.leastW += bar
	if t.side != nil {
		t.side.rowW = t.leastW
	}
	return t.ord
}

// barRoom returns the room a row leaves after its last column for the
// rows' vertical scroll bar, which lies over them at their side, the
// left right to left: the bar's TrackWidth, there or not, so the last
// column's text keeps clear of it, and the columns stay where they are
// as it comes and goes, as AppKit's table views leave room for overlay
// scrollers. The header leaves as much, lined up. None when the rows
// hide their scroll bars.
func (t *tableCore) barRoom() float32 {
	if t.list == 0 {
		return 0
	}
	e := t.e
	var own ScrollbarStyle
	if xe := e.ext[t.list]; xe != nil && xe.scroll.bars != nil {
		if xe.scroll.bars.hide&barHideAll != 0 {
			return 0
		}
		if xe.scroll.bars.style != nil {
			own = *xe.scroll.bars.style
		}
	}
	return own.Resolve(e.theme).TrackWidth
}

// geom returns where the columns go in a row rowW wide: the room the
// columns with widths leave shared among the others, each at least its
// MinWidth and 60.
func (t *tableCore) geom(rowW float32) *tableGeom {
	g := &t.g
	order := t.order()
	if t.gVer == t.ver && t.gW == rowW && t.gBar == t.barW {
		return g
	}
	t.gVer, t.gW, t.gBar = t.ver, rowW, t.barW
	n := len(order)
	g.x, g.w = slices.Grow(g.x[:0], n)[:n], slices.Grow(g.w[:0], n)[:n]
	// The room after the last column is the scroll bar's (barRoom).
	room := rowW - t.barW
	flex := 0
	for k, j := range order {
		if w, ok := t.width(j); ok {
			g.w[k] = w
			room -= w
		} else {
			g.w[k] = -1
			flex++
		}
	}
	g.allW = flex == 0
	// Equal shares, but for those whose least is more, which take it,
	// leaving the others less.
	for flex > 0 {
		share := max(room, 0) / float32(flex)
		took := false
		for k, j := range order {
			if g.w[k] == -1 {
				if least := max(t.cols[j].MinWidth, tableFlexMin); least > share {
					g.w[k] = -least - 1 // taken, told apart from those sharing
					room -= least
					flex--
					took = true
				}
			}
		}
		if !took {
			for k := range order {
				if g.w[k] == -1 {
					g.w[k] = share
				}
			}
			break
		}
	}
	var x float32
	for k := range order {
		if g.w[k] < -1 {
			g.w[k] = -g.w[k] - 1
		}
		g.x[k] = x
		x += g.w[k]
	}
	return g
}

// changed follows a change of the columns' order or widths: the header
// and the rows place their cells again.
func (t *tableCore) changed() {
	e := t.e
	t.ver++
	t.verSig.Set(t.ver)
	t.order()
	if t.side != nil {
		t.side.rowW = t.leastW
		t.side.pinned = t.frozenW
	}
	if t.head != nil {
		e.mark(t.head.holder, dirtyWindow|dirtyPaint|dirtyAccess)
	}
	for id := range t.strips {
		e.mark(id, dirtyWindow|dirtyPaint|dirtyAccess)
	}
	if t.list != 0 {
		e.mark(t.list, dirtyWindow|dirtyPaint|dirtyAccess)
	}
}

// setLayout gives the columns the order and the widths l gives them.
func (t *tableCore) setLayout(l TableLayout) {
	t.lay = l.clone()
	t.changed()
}

// setWidth gives column j the width w the user chose.
func (t *tableCore) setWidth(j int, w float32) {
	col := &t.cols[j]
	w = clampWidth(col, w)
	if old, ok := t.lay.Widths[col.id()]; ok && old == w {
		return
	}
	// A copy, as the app may hold the map it restored.
	t.lay.Widths = maps.Clone(t.lay.Widths)
	if t.lay.Widths == nil {
		t.lay.Widths = map[string]float32{}
	}
	t.lay.Widths[col.id()] = w
	t.changed()
}

// commit tells the app the layout the user gave the columns (Columns),
// and runs the table's OnChange.
func (t *tableCore) commit() {
	if t.saved != nil {
		t.saved.Set(t.lay.clone())
	}
	t.e.userChanged(t.owner)
}

// setPadY sets the padding of the rows' cells above and below for rows
// of the height h, 0 for rows as high as their cells.
func (t *tableCore) setPadY(h float32) {
	t.padY = 6
	if h > 0 {
		t.padY = 0
	}
}

// cellStyle returns the style of the cells of column j: the header's, or
// with the rows' padding.
func (t *tableCore) cellStyle(j int) [2]style.Attr {
	var justify style.Alignment
	switch t.cols[j].Align {
	case style.Center:
		justify = style.Center
	case style.End:
		justify = style.End
	}
	return [2]style.Attr{tableCellStyle.get(), style.Justify(justify)}
}

// rowCellStyle returns the style of the rows' cells of column j: on one
// line in rows of a height given, wrapping in rows as high as their
// cells.
func (t *tableCore) rowCellStyle(j int) [4]style.Attr {
	c := t.cellStyle(j)
	return [4]style.Attr{c[0], c[1], style.Padding(t.padY, 10), style.NoWrap(t.padY == 0)}
}

// cellMade notes cell id, made for column j in strip s.
func (t *tableCore) cellMade(s *tableStrip, j int, id nodeID) {
	s.cells[j] = id
	s.made = append(s.made, j)
	s.linked = -1
	// Its place among all the columns, for assistive technology to pair it
	// with its header as the ones not made leave a gap.
	t.e.x(id).accOf().access = func(a *platform.AccessNode) { a.ColIndex = t.pos[j] + 1 }
	if t.look != nil && !s.header {
		t.look(s, j)
	}
}

// tableStrip is the header of a Table or a row, which places its cells
// where their columns go: those of the pinned columns at its start, the
// others in a box of their own beside them that scrolls (wrap), when
// a column is Frozen.
type tableStrip struct {
	t            *tableCore
	holder, wrap nodeID
	header       bool
	// cells are the cells by column, 0 for those not made; made the
	// columns made, as they were.
	cells []nodeID
	made  []int
	// edges are the header's edges, which resize the columns.
	edges []nodeID
	// make makes the cell of column j, inPlace as the strip is placed.
	make func(j int, inPlace bool) nodeID
	// linked is the ver of the order the cells were linked in, -1 when
	// they are to be checked again.
	linked int
	// s is the scroll sideways the strip was placed at, w and h its size,
	// rowW the width its columns were placed in; wx and ww are where its
	// wrap is and how wide. view is how wide the view was that the columns
	// were made for (VirtualColumns).
	s, w, h, rowW, wx, ww, view float32
	placing                     bool
	// look is how a row choosing cells shows them (CellSelect).
	look *cellLook
}

// newStrip makes the strip of holder, the header or a row.
func (t *tableCore) newStrip(holder nodeID, header bool) *tableStrip {
	s := &tableStrip{t: t, holder: holder, header: header, cells: make([]nodeID, len(t.cols)), linked: -1}
	if header {
		s.edges = make([]nodeID, len(t.cols))
	} else {
		t.strips[holder] = s
	}
	if t.frozen {
		c := t.c
		c.in(holder, 0, func() {
			w := c.add(kindBox).baseStyle(style.Overflow(style.Clip))
			s.wrap = w.id
			w.Placer(tableWrap{s})
		})
	}
	return s
}

// fill makes the cells of every column, but for those of a table making
// only those in view (VirtualColumns), which placing it makes.
func (s *tableStrip) fill() {
	if s.t.virtCols {
		return
	}
	for _, j := range s.t.order() {
		s.make(j, false)
	}
}

// parentOf returns the element a cell of column j goes in.
func (s *tableStrip) parentOf(j int) nodeID {
	t := s.t
	t.order()
	if s.wrap != 0 && t.pos[j] >= t.frozenN {
		return s.wrap
	}
	return s.holder
}

// follows reports whether a row places its cells again as the rows
// scroll sideways: those pinned stay where they are in view, and with
// VirtualColumns, those in view come, also as the view widens.
func (s *tableStrip) follows() bool { return s.wrap != 0 || s.t.virtCols }

// ContentSize returns the least width of the columns, and the height of
// the tallest cell, at least the header's.
func (s *tableStrip) ContentSize() (float32, float32) {
	t := s.t
	t.order()
	h := tableRowHeight * t.e.spacingOf(s.holder)
	if s.header {
		return t.leastW, h
	}
	g := t.geom(max(t.rowsW(), t.leastW))
	e := t.e
	for _, j := range s.made {
		if id := s.cells[j]; id != 0 {
			_, ch := e.measure(id, g.w[t.pos[j]], inf)
			h = max(h, ch)
		}
	}
	return t.leastW, h
}

// Place places the cells where their columns go, in a strip w×h.
func (s *tableStrip) Place(w, h float32) {
	t := s.t
	e := t.e
	rowW := w
	if s.header {
		rowW = max(w, t.leastW)
	}
	g := t.geom(rowW)
	sx := float32(0)
	if t.side != nil {
		sx = t.side.sx
	}
	s.s, s.w, s.h, s.rowW = sx, w, h, rowW
	madeBefore := len(s.made)
	if t.virtCols && !s.header {
		s.window(g, sx)
	}
	if s.linked != t.ver {
		s.relink()
	}
	rtl := e.rtlAt(s.holder)
	// The header stays where it is as the rows scroll: its cells go.
	var base float32
	if s.header {
		base = -sx
		// The edges first: the headers lay them out as they are placed.
		s.placeEdges(rtl)
	}
	for k := range t.frozenN {
		s.put(t.ord[k], base+sx+g.x[k], g.w[k], w, h, rtl)
	}
	if s.wrap != 0 {
		s.wx = base + sx + t.frozenW
		s.ww = max(w-s.wx, 0)
		x := s.wx
		if rtl {
			x = w - s.wx - s.ww
		}
		s.placing = true
		t.placeNode(s.wrap, x, 0, s.ww, h)
		s.placing = false
	}
	s.placeWrapped(g, rtl)
	if len(s.made) != madeBefore {
		// The cells made were placed: the strip is not laid out again for
		// them.
		e.n(s.holder).dirty &^= dirtyLayout
		if s.wrap != 0 {
			e.n(s.wrap).dirty &^= dirtyLayout
		}
	}
}

// placeWrapped places the cells of the columns that scroll: in the wrap,
// or in the strip.
func (s *tableStrip) placeWrapped(g *tableGeom, rtl bool) {
	t := s.t
	var base, W float32
	switch {
	case s.wrap != 0:
		base, W = -t.frozenW-s.s, s.ww
	case s.header:
		base, W = -s.s, s.w
	default:
		W = s.w
	}
	for k := t.frozenN; k < len(t.ord); k++ {
		s.put(t.ord[k], base+g.x[k], g.w[k], W, s.h, rtl)
	}
}

// put places the cell of column j at x from the start of its parent, W
// wide, the other way right to left; the header being moved follows the
// pointer.
func (s *tableStrip) put(j int, x, w, W, h float32, rtl bool) {
	id := s.cells[j]
	if id == 0 {
		return
	}
	if rtl {
		x = W - x - w
	}
	if m := &s.t.move; s.header && m.moving && m.col == j {
		x += m.dx
	}
	s.t.placeNode(id, x, 0, w, h)
}

// placeNode puts id at (x, y) in its parent's content box, w×h, as
// Element.Place does.
func (t *tableCore) placeNode(id nodeID, x, y, w, h float32) {
	e := t.e
	l, tp, _, _ := e.style(e.n(id).parent).edges()
	e.place(id, l+x, tp+y)
	e.arrange(id, w, h)
}

// placeEdges shows the edges of the header's columns, on their end side,
// but for the last column sharing the room left, which ends at the
// table's end: an edge there would resize nothing, as AppKit's has none.
func (s *tableStrip) placeEdges(rtl bool) {
	t := s.t
	e := t.e
	st := e.styles.styleID(tableEdgeLTR.get())
	if rtl {
		st = e.styles.styleID(tableEdgeRTL.get())
	}
	last := len(t.ord) - 1
	for j, id := range s.edges {
		if id == 0 {
			continue
		}
		if e.n(id).base != st {
			e.setBase(id, st)
		}
		_, sized := t.width(j)
		t.setHidden(id, !sized && t.pos[j] == last)
	}
}

// setHidden takes id out of the window, or back.
func (t *tableCore) setHidden(id nodeID, on bool) {
	e := t.e
	n := e.n(id)
	if (n.flags&flagHidden != 0) == on {
		return
	}
	if on {
		n.flags |= flagHidden
	} else {
		n.flags &^= flagHidden
	}
	e.mark(n.parent, dirtyLayout|dirtyPaint|dirtyAccess)
	e.mark(id, dirtyLayout|dirtyPaint)
}

// relink links the cells in the order of their columns, those pinned in
// the strip before the wrap, the others in it, for Tab and assistive
// technology to go through them in the order they show.
func (s *tableStrip) relink() {
	t := s.t
	e := t.e
	s.linked = t.ver
	order := t.order()
	link := func(parent, tail nodeID, ks []int) {
		next, moved := tail, false
		for i := len(ks) - 1; i >= 0; i-- {
			id := s.cells[order[ks[i]]]
			if id == 0 {
				continue
			}
			if n := e.n(id); n.parent != parent || n.next != next {
				if from := n.parent; from != parent {
					// What it painted is replayed from where its parent
					// painted: it paints anew in its new parent.
					e.mark(from, dirtyPaint|dirtyAccess)
					e.mark(id, dirtyPaint)
					n.painted = false
				}
				e.detach(id)
				e.link(parent, id, next)
				moved = true
			}
			next = id
		}
		if moved {
			e.mark(parent, dirtyPaint|dirtyAccess)
		}
	}
	if s.wrap != 0 && e.n(s.holder).last != s.wrap {
		e.detach(s.wrap)
		e.link(s.holder, s.wrap, 0)
		e.mark(s.holder, dirtyPaint|dirtyAccess)
	}
	var buf [64]int
	ks := buf[:0]
	for k := range t.frozenN {
		ks = append(ks, k)
	}
	if s.wrap != 0 {
		link(s.holder, s.wrap, ks)
		ks = ks[:0]
	}
	for k := t.frozenN; k < len(order); k++ {
		ks = append(ks, k)
	}
	if s.wrap != 0 {
		link(s.wrap, 0, ks)
	} else {
		link(s.holder, 0, ks)
	}
}

// window makes the cells of the columns in view and half a view on each
// side, those pinned, and those the table keeps (the focus's, the
// cursor's), and removes the others. A table with a column sharing the
// room left makes them all.
func (s *tableStrip) window(g *tableGeom, sx float32) {
	t := s.t
	e := t.e
	n := len(t.ord)
	lo, hi := 0, n
	s.view = t.rowsW()
	if g.allW {
		vw := s.view
		x0, x1 := sx-vw/2, sx+vw+vw/2
		lo = t.frozenN + sort.Search(n-t.frozenN, func(i int) bool {
			k := t.frozenN + i
			return g.x[k]+g.w[k] > x0
		})
		hi = t.frozenN + sort.Search(n-t.frozenN, func(i int) bool { return g.x[t.frozenN+i] >= x1 })
	}
	focus := s.holding()
	want := func(j int) bool {
		k := t.pos[j]
		return k < t.frozenN || k >= lo && k < hi || j == focus || t.keep != nil && t.keep(j)
	}
	// Those leaving go.
	kept := s.made[:0]
	for _, j := range s.made {
		if id := s.cells[j]; id != 0 && !want(j) {
			e.detach(id)
			e.retire(id)
			s.cells[j] = 0
			continue
		}
		kept = append(kept, j)
	}
	if len(kept) != len(s.made) {
		e.mark(s.holder, dirtyPaint|dirtyAccess)
		if s.wrap != 0 {
			e.mark(s.wrap, dirtyPaint|dirtyAccess)
		}
	}
	clear(s.made[len(kept):])
	s.made = kept
	// Those coming are made.
	for k := range t.frozenN {
		if j := t.ord[k]; s.cells[j] == 0 {
			s.make(j, true)
		}
	}
	for k := lo; k < hi; k++ {
		if j := t.ord[k]; s.cells[j] == 0 {
			s.make(j, true)
		}
	}
	if focus >= 0 && s.cells[focus] == 0 {
		s.make(focus, true)
	}
	if t.keep != nil {
		for j := range t.cols {
			if s.cells[j] == 0 && t.keep(j) {
				s.make(j, true)
			}
		}
	}
}

// holding returns the column of the cell holding the keyboard focus, or
// pressed, which stays made out of view: it would lose the focus, or be
// skipped by Tab, were it to go. -1 for none.
func (s *tableStrip) holding() int {
	e := s.t.e
	for _, at := range [2]nodeID{e.focused, e.pressed} {
		for id := at; id != 0; id = e.n(id).parent {
			p := e.n(id).parent
			if p == s.holder || p == s.wrap && s.wrap != 0 {
				for _, j := range s.made {
					if s.cells[j] == id {
						return j
					}
				}
				break
			}
		}
	}
	return -1
}

// tableWrap places the cells scrolling in their box, as the engine asks.
type tableWrap struct{ s *tableStrip }

func (w tableWrap) ContentSize() (float32, float32) { return 0, 0 }

func (w tableWrap) Place(float32, float32) {
	if s := w.s; !s.placing && s.rowW > 0 {
		s.placeWrapped(s.t.geom(s.rowW), s.t.e.rtlAt(s.holder))
	}
}

// edge makes the edge of the header of column j, which resizes the column
// when dragged, fits it to its cells on a double click, and shows where
// the columns part.
func (t *tableCore) edge(c *Context, j int) {
	e := t.e
	// Dragged by the pointer alone, it is nothing to assistive
	// technology, which reads the header around it as a whole.
	el := c.add(kindBox).baseStyle(tableEdgeLTR.get()).AccessHidden(true)
	t.head.edges[j] = el.id
	el.Draw(func(p *Painter, r Rect) {
		x := r.X + r.W - 1
		if e.rtlAt(el.id) {
			x = r.X
		}
		p.Fill(Rect{x, r.Y + r.H/4, 1, r.H / 2}, e.style(el.id).TextColor, 0)
	})
	el.OnPointer(func(ev PointerEvent) { t.edgePointer(j, ev) })
	// A finger moving across drags the edge rather than a draggable
	// ancestor.
	e.touchOf(el.id).drags = panX
}

// edgePointer resizes column j as its edge is dragged.
func (t *tableCore) edgePointer(j int, ev PointerEvent) {
	r := &t.resize
	switch ev.Kind {
	case PointerPress:
		if ev.Button != 0 {
			return
		}
		if ev.Clicks == 2 {
			t.fit(j)
			return
		}
		*r = tableResize{on: true, col: j, at: t.pointerX(ev), was: t.lay.clone()}
		g := t.geom(t.head.rowW)
		if g.allW {
			r.from = g.w[t.pos[j]]
			return
		}
		// The columns before it sharing the room left keep the widths
		// they have, for the edge to follow the pointer: the room the
		// column takes or gives comes from the columns after it, or
		// scrolls.
		// Copy the saved widths once, then update the layout after all
		// the preceding columns have their widths.
		madeWidths := false
		for k, jj := range t.order() {
			if jj == j {
				r.from = g.w[k]
				break
			}
			if _, ok := t.width(jj); ok {
				continue
			}
			col := &t.cols[jj]
			id, w := col.id(), clampWidth(col, g.w[k])
			if old, ok := t.lay.Widths[id]; ok && old == w {
				continue
			}
			if !madeWidths {
				t.lay.Widths = maps.Clone(t.lay.Widths)
				if t.lay.Widths == nil {
					t.lay.Widths = map[string]float32{}
				}
				madeWidths = true
			}
			t.lay.Widths[id] = w
		}
		if madeWidths {
			t.changed()
		}
	case PointerMove:
		if !r.on || r.col != j {
			return
		}
		dx := t.pointerX(ev) - r.at
		if t.e.rtlAt(t.head.holder) {
			// The edge is on the left: dragging it left widens.
			dx = -dx
		}
		t.setWidth(j, r.from+dx)
	case PointerRelease, PointerCancel:
		if r.on && r.col == j {
			was, from := r.was, r.from
			*r = tableResize{}
			if w, ok := t.width(j); !ok || w == from {
				// The column is as it was: the widths the press gave the
				// columns before it go too, and nothing changed.
				if !t.lay.Equal(was) {
					t.lay = was
					t.changed()
				}
				return
			}
			if !t.lay.Equal(was) {
				t.commit()
			}
		}
	}
}

// fit makes column j as wide as the widest of its cells made, and its
// header.
func (t *tableCore) fit(j int) {
	e := t.e
	w := float32(16)
	measure := func(id nodeID) {
		if id != 0 {
			cw, _ := e.measure(id, inf, inf)
			w = max(w, cw)
		}
	}
	measure(t.head.cells[j])
	for _, s := range t.strips {
		measure(s.cells[j])
	}
	ver := t.ver
	t.setWidth(j, w)
	if t.ver != ver {
		t.commit()
	}
}

// pointerX returns where the pointer is across the table as its headers
// are laid out, under the poses around them.
func (t *tableCore) pointerX(ev PointerEvent) float32 {
	return t.e.unpose(t.head.holder, ev.Window).X
}

// headPointer moves column j as its header is dragged past the middle of
// a neighbor, keeping it under the pointer.
func (t *tableCore) headPointer(j int, ev PointerEvent) {
	e := t.e
	m := &t.move
	switch ev.Kind {
	case PointerPress:
		if ev.Button == 0 && !t.cols[j].Fixed {
			*m = tableMove{on: true, col: j, at: t.pointerX(ev)}
		}
	case PointerMove:
		if !m.on || m.col != j {
			return
		}
		x := t.pointerX(ev)
		dx := x - m.at - m.shift
		if !m.moving {
			if abs32(dx) <= 4 {
				return
			}
			// Moving, not clicking: the release sorts nothing.
			m.moving, m.from = true, t.lay.clone()
			e.pressTaken = true
			if id := t.head.cells[j]; id != 0 {
				// Pressed, and drawn above the headers it goes over.
				e.setStyle(id, e.styles.with(e.composeStyle(id), style.Background(style.Palette.SurfacePressed), style.ZIndex(1)))
			}
		}
		sign := float32(1)
		if e.rtlAt(t.head.holder) {
			sign = -1
		}
		g := t.geom(t.head.rowW)
		order := t.order()
		k, d := t.pos[j], dx*sign
		switch {
		case d > 0 && k+1 < len(order) && !t.cols[order[k+1]].Fixed && d > g.w[k+1]/2:
			m.shift += sign * g.w[k+1]
			t.swap(k, k+1)
		case d < 0 && k > 0 && !t.cols[order[k-1]].Fixed && -d > g.w[k-1]/2:
			m.shift -= sign * g.w[k-1]
			t.swap(k, k-1)
		}
		m.dx = x - m.at - m.shift
		e.mark(t.head.holder, dirtyWindow|dirtyPaint)
	case PointerRelease, PointerCancel:
		if !m.on || m.col != j {
			return
		}
		moved, from := m.moving, m.from
		*m = tableMove{}
		if moved {
			if id := t.head.cells[j]; id != 0 {
				e.setStyle(id, e.composeStyle(id))
			}
			e.mark(t.head.holder, dirtyWindow|dirtyPaint)
			if !t.lay.Equal(from) {
				t.commit()
			}
		}
	}
}

// swap swaps the columns at places a and b.
func (t *tableCore) swap(a, b int) {
	order := t.order()
	ids := make([]string, len(order))
	for k, j := range order {
		ids[k] = t.cols[j].id()
	}
	ids[a], ids[b] = ids[b], ids[a]
	t.lay.Order = ids
	t.changed()
}
