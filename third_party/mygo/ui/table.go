package ui

import (
	"maps"
	"slices"
	"strconv"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// TableColumn describes a column of a Table.
type TableColumn struct {
	// Title heads the column. ID tells it apart, for the sort
	// (SortOrder.Column) and the layout the user gives the columns
	// (TableLayout): the Title when empty.
	Title, ID string
	// Width is the column's width in DIPs, or 0 to share the room the
	// others leave with the other columns of no width. The user resizes a
	// column by dragging the end edge of its header, between MinWidth and
	// MaxWidth (none for 0), and fits it to its cells with a double click
	// there.
	Width, MinWidth, MaxWidth float32
	// Align places the content of its cells: Start (the default), Center
	// or End.
	Align style.Alignment
	// Sortable lets a click on the column's header sort the rows by it
	// (Table's Sort), as Enter and Space do on the header Tab reaches.
	Sortable bool
	// Fixed keeps the column where it is and as wide as it is: the user
	// neither moves nor resizes it. It does not pin the column as the
	// table scrolls sideways; that is Frozen.
	Fixed bool
	// RowHeader marks a column of row headers, as a spreadsheet's row
	// numbers: assistive technology reads its cells as naming their rows,
	// and in a table choosing cells (CellSelect), a click or a drag on its
	// cells chooses whole rows, with every column, and a click on its
	// header chooses every row. It does not sort.
	RowHeader bool
	// Frozen pins the column at the start of the table while the others
	// scroll sideways beside it, and nothing else: unlike Fixed, the user
	// still moves and resizes it. Only the columns from the first in a
	// run are pinned, each with a width: a Frozen column after one that is
	// not, or sharing the room left, scrolls as the others. What is pinned
	// follows the order of the columns, so moving a Frozen column pins the
	// one that takes its place if that one is Frozen too.
	Frozen bool
}

func (col *TableColumn) id() string {
	if col.ID != "" {
		return col.ID
	}
	return col.Title
}

// sortable reports whether a click on the column's header sorts by it.
func (col *TableColumn) sortable() bool { return col.Sortable && !col.RowHeader }

// SortOrder is how a table's rows are sorted: by the column whose ID is
// Column, in ascending order unless Descending.
type SortOrder struct {
	Column     string
	Descending bool
}

// The look of tables, as before 1.0: a header of muted titles without a
// background over a line, its columns parted by short lines at their
// edges, and rows at least 32 high.
var (
	tableStyle     = &lazyStyle{make: func() style.Attr { return style.Overflow(style.Clip) }}
	tableHeadStyle = &lazyStyle{make: func() style.Attr {
		return style.Of(style.Height(tableRowHeight), style.NoShrink(true), style.Overflow(style.Clip))
	}}
	tableLineStyle = &lazyStyle{make: func() style.Attr {
		return style.Of(style.Height(1), style.NoShrink(true), style.Background(style.Palette.Border))
	}}
	tableBodyStyle = &lazyStyle{make: func() style.Attr { return style.Of(style.Overflow(style.Scroll), style.Grow(1)) }}
	tableRowStyle  = &lazyStyle{make: func() style.Attr { return style.Of(style.Direction(style.Horizontal), style.Align(style.Stretch)) }}
	tableCellStyle = &lazyStyle{make: func() style.Attr {
		return style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(4), style.Padding(6, 10),
			style.Overflow(style.Clip), style.NoWrap(true))
	}}
	tableTitleStyle = &lazyStyle{make: func() style.Attr {
		return style.Of(style.FontWeight(style.Semibold), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
	}}
	tableSectionStyle = &lazyStyle{make: func() style.Attr {
		return style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.Padding(6, 10),
			style.Background(style.Palette.Surface), style.FontWeight(style.Semibold), style.NoWrap(true))
	}}
	tableEdgeLTR = &lazyStyle{make: func() style.Attr {
		return style.Of(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Right(0), style.Width(tableGrip),
			style.Cursor(style.CursorResizeColumn), style.TextColor(style.Palette.Border),
			style.Hover(style.TextColor(style.Palette.Accent)), style.Pressed(style.TextColor(style.Palette.Accent)))
	}}
	tableEdgeRTL = &lazyStyle{make: func() style.Attr {
		return style.Of(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Left(0), style.Width(tableGrip),
			style.Cursor(style.CursorResizeColumn), style.TextColor(style.Palette.Border),
			style.Hover(style.TextColor(style.Palette.Accent)), style.Pressed(style.TextColor(style.Palette.Accent)))
	}}
)

const (
	// tableRowHeight is the height of the header, and the least of the
	// rows, at the default Spacing, which it follows.
	tableRowHeight = 32
	// tableFlexMin is the least width of a column sharing the room left.
	tableFlexMin = 60
	// tableGrip is how wide the edge of a header is that resizes its
	// column.
	tableGrip = 8
)

// TableElement is a Table.
type TableElement[T any, K comparable] struct {
	Element
	// Rows is the list of the table's rows, to scroll it or ask what shows.
	Rows *ListElement[T, K]
	t    *tableCore
	// sort is the order Sort gave, and by SortBy's, which the headers
	// follow.
	sort *Signal[*Signal[SortOrder]]
	by   *Signal[*Signal[[]SortOrder]]
	// heads are the columns' headers, by column.
	heads []Element
	// cellMenu fills the context menu of a cell (CellMenu), headerMenu
	// that of a header (HeaderMenu), and headCell adds to the headers
	// (HeaderCell).
	cellMenu   func(m *Menu, item T, col int)
	headerMenu func(m *Menu, col int)
	headCell   func(cell Element, col int)
	// section says which items head sections (Header).
	section func(item T) bool
	// cells are the columns of the block of cells chosen (CellSelect),
	// look how it shows.
	cells *Signal[ColumnRange]
	look  CellsStyle
	// inCell is the element holding the focus inside the rows, as an
	// editor in a cell, for the cells to show as they hold it
	// (CellSelect); 0 for none.
	inCell *Signal[nodeID]
	// outline leaves Left and Right to an OutlineTable's rows, which they
	// expand and collapse.
	outline bool
	// held is the column press waiting for release or drag alongside
	// Rows.held (CellSelect).
	held    bool
	heldID  string
	heldAll bool
}

// Table returns a table of items under a header of columns, a row for
// each item keyed by key, made only while it shows, as a List's rows are:
// cell makes the content of an item's column, usually a Text. Rows are as
// high as the header, 8 units of the theme's Spacing (32 DIPs at the
// default), unless RowHeight says otherwise.
//
// The user resizes a column by dragging the end edge of its header, fits
// it to its cells with a double click there, and moves it by dragging its
// header; Columns keeps what the user did. Columns wider than the table
// scroll sideways, the header with them. With Sort, a click on the header
// of a Sortable column sorts by it, ascending, and another click reverses
// it, which the header shows: sort the items as the order says. Select,
// SelectMany and OnActivate choose rows as a List's.
//
//	cols := []ui.TableColumn{{Title: "Name", Sortable: true}, {Title: "Size", Width: 90, Align: s.End}}
//	ui.Table(files, func(f File) int { return f.ID }, cols, func(f File, col int) {
//		switch col {
//		case 0:
//			ui.Text(f.Name)
//		case 1:
//			ui.Text(f.Size())
//		}
//	}).Sort(app.sort).Select(app.chosen)
func Table[T any, K comparable, V ListValue[T]](items V, key func(T) K, columns []TableColumn, cell func(item T, col int)) *TableElement[T, K] {
	c := cur()
	e := c.e
	tb := &TableElement[T, K]{
		sort: NewSignalFunc[*Signal[SortOrder]](nil, func(a, b *Signal[SortOrder]) bool { return a == b }).OwnedWrite(),
		by:   NewSignalFunc[*Signal[[]SortOrder]](nil, func(a, b *Signal[[]SortOrder]) bool { return a == b }).OwnedWrite(),
	}
	t := newTableCore(c, slices.Clone(columns))
	tb.t = t
	tb.Element = Column().baseStyle(tableStyle.get()).Role(RoleTable)
	t.owner = tb.id
	e.n(tb.id).grp |= groupManaged
	n := len(columns)
	e.x(tb.id).accOf().access = func(a *platform.AccessNode) { a.ColCount = n }
	tb.Children(func() {
		head := c.add(kindBox).baseStyle(tableHeadStyle.get()).Role(RoleRow)
		t.head = t.newStrip(head.id, true)
		for k := range n {
			j := t.order()[k]
			tb.header(c, j)
		}
		head.Placer(t.head)
		head.ContextMenu(func(m *Menu) {
			// The part of the header past the columns, as AppKit's
			// clickedColumn -1.
			if tb.headerMenu != nil {
				tb.headerMenu(m, -1)
			}
		})
		c.add(kindBox).baseStyle(tableLineStyle.get())
		rows := newList(c, key, tableBodyStyle.get(), tableRowStyle.get())
		tb.Rows = rows
		// The rows chosen are the table's change.
		rows.ch.owner = tb.id
		// A table is one stop of Tab, choosing rows or not, and assistive
		// technology sees the table take the focus, its rows in it.
		rows.Role(RoleGroup).Focusable()
		e.x(rows.id).accessFold = true
		e.x(tb.id).widget = accessFolder{rows.id}
		// 32 at the default Spacing, following the theme's as the
		// header does.
		rows.v.spaced = tableRowHeight
		rows.v.fixed = tableRowHeight * e.spacingOf(rows.id)
		rows.v.role = RoleRow
		t.list = rows.id
		t.order()
		t.side = &sideScroll{rowW: t.leastW, pinned: t.frozenW, moved: func() { e.mark(t.head.holder, dirtyWindow|dirtyPaint|dirtyAccess) }}
		rows.v.side = t.side
		t.rowsW = func() float32 { return rows.v.w }
		rows.v.laidRow = func(r *vrow[T, K]) {
			if s := t.strips[r.node]; s != nil && s.follows() && (s.s != t.side.sx || t.virtCols && s.view != rows.v.w) {
				e.x(r.node).scroll.virt.layout(false)
			}
		}
		rows.v.dropped = func(r *vrow[T, K]) { delete(t.strips, r.node) }
		rows.v.mount = func(r *vrow[T, K]) {
			rows.mountRow(r)
			if tb.section != nil && tb.section(r.item) {
				// A section's header spans the columns, cell making it as
				// column 0.
				c.add(kindBox).baseStyle(tableSectionStyle.get()).Children(func() { cell(r.item, 0) })
				return
			}
			s := t.newStrip(r.node, false)
			s.make = func(j int, inPlace bool) nodeID {
				var id nodeID
				mk := func() {
					parent := s.parentOf(j)
					c.in(parent, 0, func() {
						rowCell := t.rowCellStyle(j)
						el := c.add(kindBox).baseStyle(rowCell[:]...).Role(RoleCell)
						if t.cols[j].RowHeader {
							el.Role(RoleRowHeader) // naming its row
						}
						id = el.id
						e.n(id).grp |= groupBoundary
						if tb.cellMenu != nil {
							item := r.item
							el.ContextMenu(func(m *Menu) { tb.cellMenu(m, item, j) })
						}
						el.Children(func() { cell(r.item, j) })
					})
				}
				if !inPlace {
					mk()
				} else {
					// Made as the columns scroll into view, with an owner of
					// its own, disposed as it leaves.
					var owner *reactive.Owner
					r.owner.Run(func() { owner = reactive.NewRoot() })
					owner.Run(mk)
					e.x(id).moreOf().owner = owner
				}
				t.cellMade(s, j, id)
				return id
			}
			s.fill()
			if tb.cells != nil {
				tb.cellRow(r, s)
			}
			Element{c: c, id: r.node, gen: e.n(r.node).gen}.Placer(s)
		}
		rows.ch.rangeTracked = itemsHaveRevision[T](items)
		bindItems(rows.Valid, items, rows.setItems)
	})
	return tb
}

// header makes the header of column j.
func (tb *TableElement[T, K]) header(c *Context, j int) {
	t := tb.t
	e := c.e
	col := &t.cols[j]
	id := col.id()
	var h Element
	cell := t.cellStyle(j)
	c.in(t.head.parentOf(j), 0, func() { h = c.add(kindBox).baseStyle(cell[:]...).Role(RoleColumnHeader).Label(col.Title) })
	t.cellMade(t.head, j, h.id)
	if tb.heads == nil {
		tb.heads = make([]Element, len(t.cols))
	}
	tb.heads[j] = h
	h.Children(func() {
		// The header is named by its title, which needs no node of its own
		// beside it.
		Text(col.Title).Style(tableTitleStyle.get()).AccessHidden(true)
		if col.sortable() {
			tb.sortArrow(c, id)
		}
		if !col.Fixed {
			t.edge(c, j)
		}
	})
	h.ContextMenu(func(m *Menu) {
		if tb.headerMenu != nil {
			tb.headerMenu(m, j)
		}
	})
	h.OnPointer(func(ev PointerEvent) { t.headPointer(j, ev) })
	if !col.Fixed {
		e.touchOf(h.id).drags = panX
	}
	sorts := col.sortable()
	if sorts || col.RowHeader {
		cell := t.cellStyle(j)
		e.setBase(h.id, e.styles.styleID(cell[0], cell[1], style.Hover(style.Background(style.Palette.SurfaceHover))))
	}
	if col.RowHeader {
		h.OnClick(func() { tb.chooseEveryCell() })
	}
	if !sorts {
		return
	}
	// A header that sorts is a button to the keyboard too, as WAI-ARIA's
	// sortable table has it: Tab reaches it, and Enter or Space sorts by
	// it as a click does. A click leaves the focus with the rows, for the
	// keys moving the choice and typing a row's name.
	h.Focusable()
	h.OnClick(func() {
		if e.focused == h.id && !e.focusVisible {
			e.setFocus(tb.Rows.id, false)
		}
		if by := tb.by.Peek(); by != nil {
			// Cmd-click as Finder, Shift-click as web grids, adds the
			// column to those sorting the rows.
			next := sortClicked(by.Peek(), id, e.mods&(Cmd|Shift) != 0)
			reactive.Batch(func() {
				by.Set(next)
				if order := tb.sort.Peek(); order != nil {
					var first SortOrder
					if len(next) > 0 {
						first = next[0]
					}
					order.Set(first)
				}
			})
			e.userChanged(tb.id)
			return
		}
		if order := tb.sort.Peek(); order != nil {
			setByUser(e, tb.id, order, sortClicked([]SortOrder{order.Peek()}, id, false)[0])
		}
	})
	Effect(func() {
		dir := SortNone
		if place, _, desc := tb.sortPlace(id); place >= 0 {
			dir = SortAscending
			if desc {
				dir = SortDescending
			}
		}
		h.Sort(dir)
	})
}

// sortArrow makes the arrow of the column whose ID is id, which shows
// while the rows are sorted by it, after its place among the columns
// sorting them when there are several.
func (tb *TableElement[T, K]) sortArrow(c *Context, id string) {
	Show(func() bool { place, _, _ := tb.sortPlace(id); return place >= 0 }, func() {
		place := Text(func() string {
			if place, n, _ := tb.sortPlace(id); n > 1 {
				return strconv.Itoa(place + 1)
			}
			return ""
		})
		place.Style(style.FontSize(func() float32 { return place.fontSize() * 0.75 }), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
		var desc bool
		arrow := c.add(kindBox).baseStyle(style.Width(10), style.Height(10), style.NoShrink(true))
		arrow.Draw(func(p *Painter, r Rect) {
			var path Path
			if desc {
				path.MoveTo(r.X+r.W*0.1, r.Y+r.H*0.3).LineTo(r.X+r.W*0.5, r.Y+r.H*0.7).LineTo(r.X+r.W*0.9, r.Y+r.H*0.3)
			} else {
				path.MoveTo(r.X+r.W*0.1, r.Y+r.H*0.7).LineTo(r.X+r.W*0.5, r.Y+r.H*0.3).LineTo(r.X+r.W*0.9, r.Y+r.H*0.7)
			}
			p.StrokePath(&path, 1.5, style.Palette.TextMuted)
		})
		Effect(func() {
			_, _, desc = tb.sortPlace(id)
			arrow.Repaint()
		})
	})
}

// sortPlace returns the place of the column whose ID is id among those the
// rows are sorted by, from 0, or -1, how many there are, and whether it
// sorts them descending, following them.
func (tb *TableElement[T, K]) sortPlace(id string) (place, n int, desc bool) {
	if by := tb.by.Get(); by != nil {
		orders := by.Get()
		for i, o := range orders {
			if o.Column == id {
				return i, len(orders), o.Descending
			}
		}
		return -1, len(orders), false
	}
	if order := tb.sort.Get(); order != nil {
		if o := order.Get(); o.Column == id {
			return 0, 1, o.Descending
		}
	}
	return -1, 0, false
}

// sortClicked returns, as a new slice, the columns sorted by after a click
// on the header of the column whose ID is id, a Cmd- or Shift-click when
// add: a click sorts by it alone, ascending, or reverses it when it alone
// or first sorted; add puts it after those sorting, ascending, reverses
// it, then takes it out.
func sortClicked(by []SortOrder, id string, add bool) []SortOrder {
	i := slices.IndexFunc(by, func(o SortOrder) bool { return o.Column == id })
	if !add {
		if i == 0 {
			return []SortOrder{{Column: id, Descending: !by[0].Descending}}
		}
		return []SortOrder{{Column: id}}
	}
	by = slices.Clone(by)
	switch {
	case i < 0:
		return append(by, SortOrder{Column: id})
	case !by[i].Descending:
		by[i].Descending = true
		return by
	default:
		return slices.Delete(by, i, i+1)
	}
}

// SortDirection is the order a table's rows are sorted in by a column
// (Element.Sort), as ARIA's aria-sort says.
type SortDirection uint8

const (
	// SortNone is not sorted by the column.
	SortNone SortDirection = iota
	// SortAscending and SortDescending sort the rows up or down the
	// column's values.
	SortAscending
	SortDescending
	// SortOther sorts them in an order of another kind.
	SortOther
)

// Sort tells assistive technology the order a table's rows are sorted in
// by the column whose header the element is (RoleColumnHeader), as ARIA's
// aria-sort: for a table of your own, whose headers show it. Table's
// headers tell it from Sort and SortBy.
func (el Element) Sort(dir SortDirection) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	x := e.x(id)
	const all = platform.AccessSortAscending | platform.AccessSortDescending | platform.AccessSortOther
	was := x.states
	x.states &^= all
	switch dir {
	case SortAscending:
		x.states |= platform.AccessSortAscending
	case SortDescending:
		x.states |= platform.AccessSortDescending
	case SortOther:
		x.states |= platform.AccessSortOther
	}
	if x.states != was {
		e.mark(id, dirtyAccess)
	}
	return el
}

// HeaderMenu gives the columns' headers a context menu, which fill fills
// for column col as it opens: to hide columns, or fit them to their
// content. The header past the columns opens it with col -1.
func (tb *TableElement[T, K]) HeaderMenu(fill func(m *Menu, col int)) *TableElement[T, K] {
	tb.headerMenu = fill
	return tb
}

// HeaderCell adds to the header of each column with fn, called with the
// header's cell and the column, after its title and sort arrow: a filter
// button or a badge. The cell lays out its content in a row.
func (tb *TableElement[T, K]) HeaderCell(fn func(cell Element, col int)) *TableElement[T, K] {
	tb.headCell = fn
	c := tb.c
	for j, h := range tb.heads {
		if h.Valid() {
			c.in(h.id, 0, func() { fn(h, j) })
		}
	}
	return tb
}

// CellMenu gives the cells a context menu, which fill fills for the item
// of the cell's row and its column as it opens. A right-click on a row
// not chosen chooses it first, in a table choosing several rows, unless
// MenuKeepsSelection. Give it before the rows show, in the chain that
// makes the table.
func (tb *TableElement[T, K]) CellMenu(fill func(m *Menu, item T, col int)) *TableElement[T, K] {
	tb.cellMenu = fill
	return tb
}

// Sort sets the order the rows are sorted in, which a click on a Sortable
// column's header changes: sort the items as it says.
func (tb *TableElement[T, K]) Sort(order *Signal[SortOrder]) *TableElement[T, K] {
	tb.sort.Set(order)
	return tb
}

// SortBy sets the columns the rows are sorted by, the first first, which
// clicks on Sortable columns' headers change: a click sorts by the column
// alone, or reverses it; a Cmd-click (Finder's way) or a Shift-click (web
// grids') adds it after the others, reverses it, then takes it out. The
// headers show the order, numbered when there are several. Sort the
// items as it says. With Sort too, Sort holds the first.
func (tb *TableElement[T, K]) SortBy(by *Signal[[]SortOrder]) *TableElement[T, K] {
	tb.by.Set(by)
	// Sort holds the first, as the app sets the columns too.
	type first struct {
		order SortOrder
		to    *Signal[SortOrder]
	}
	Watch(func() first {
		var f first
		if b := tb.by.Get(); b != nil {
			if v := b.Get(); len(v) > 0 {
				f.order = v[0]
			}
		}
		f.to = tb.sort.Get()
		return f
	}, func(f, _ first) {
		if f.to != nil && f.to.Peek() != f.order {
			f.to.Set(f.order)
		}
	})
	return tb
}

// Columns keeps the order and the widths the user gives the columns in
// layout, and gives them those it holds: restore a layout saved, and save
// it as it changes, once the user lets go of a header or its edge.
// Columns it does not name keep their place and width.
//
//	saved := ui.NewSignalFunc(prefs.Columns, ui.TableLayout.Equal)
//	ui.Effect(func() { prefs.Save(saved.Get()) })
//	ui.Table(files, File.Key, cols, fileCell).Columns(saved)
func (tb *TableElement[T, K]) Columns(layout *Signal[TableLayout]) *TableElement[T, K] {
	t := tb.t
	t.saved = layout
	Effect(func() {
		l := layout.Get()
		if !l.Equal(t.lay) {
			t.setLayout(l)
		}
	})
	return tb
}

// VirtualColumns makes each row only the cells of the columns in view, and
// those near them, as the rows themselves are: for tables of many
// columns, as a spreadsheet's. It needs every column to have a width; a
// table with a column sharing the room left makes them all. Assistive
// technology reads each cell's place among all the columns. Give it before
// the rows show, in the chain that makes the table.
func (tb *TableElement[T, K]) VirtualColumns() *TableElement[T, K] {
	tb.t.virtCols = true
	return tb
}

// RoundRows rounds the corners of the rows, which their choice and the
// pointer over them show, as a source list's: a table not filling the
// window's width, as in a sidebar or a card.
func (tb *TableElement[T, K]) RoundRows() *TableElement[T, K] {
	tb.Rows.rowStyle = style.Of(tableRowStyle.get(), themedRadius(6))
	tb.Rows.setRowStyle()
	return tb
}

// Header says which items head sections, as a List's Header does: their
// rows span every column, cell making them as column 0, and the header of
// the section at the top stays there while the rows of its section scroll
// under it.
func (tb *TableElement[T, K]) Header(fn func(item T) bool) *TableElement[T, K] {
	tb.section = fn
	tb.Rows.Header(fn)
	return tb
}

// Select lets the user choose a row, as a List's Select does.
func (tb *TableElement[T, K]) Select(sel *Signal[K]) *TableElement[T, K] {
	tb.Rows.Select(sel)
	return tb
}

// SelectMany lets the user choose several rows, as a List's SelectMany
// does.
func (tb *TableElement[T, K]) SelectMany(set *Set[K]) *TableElement[T, K] {
	tb.Rows.SelectMany(set)
	// Assistive technology reads the table as choosing several rows.
	tb.c.e.x(tb.id).states |= platform.AccessSelectable | platform.AccessMultiselectable
	return tb
}

// DragSelect lets a drag over the rows choose them, as a List's
// DragSelect does.
func (tb *TableElement[T, K]) DragSelect() *TableElement[T, K] {
	tb.Rows.DragSelect()
	return tb
}

// Reorder lets the user drag rows to move them, as a List's Reorder does.
func (tb *TableElement[T, K]) Reorder(fn func(rows []int, to int)) *TableElement[T, K] {
	tb.Rows.Reorder(fn)
	return tb
}

// DragRows lets the user drag rows out of the table, as a List's DragRows
// does.
func (tb *TableElement[T, K]) DragRows(fn func(rows []int) any) *TableElement[T, K] {
	tb.Rows.DragRows(fn)
	return tb
}

// DragLabel labels the rows dragged out (DragRows), as a List's DragLabel
// does.
func (tb *TableElement[T, K]) DragLabel(fn func(rows []int) string) *TableElement[T, K] {
	tb.Rows.DragLabel(fn)
	return tb
}

// MenuKeepsSelection leaves the rows chosen as they are for a
// right-click, as a List's MenuKeepsSelection does.
func (tb *TableElement[T, K]) MenuKeepsSelection() *TableElement[T, K] {
	tb.Rows.MenuKeepsSelection()
	return tb
}

// Toggles makes a click on a row take it into the choice or out of it,
// as a List's Toggles does.
func (tb *TableElement[T, K]) Toggles() *TableElement[T, K] {
	tb.Rows.Toggles()
	return tb
}

// ToggleAt makes a click on a row toggle it only where fn reports true,
// as a List's ToggleAt does: on a check box in the row's first cell.
func (tb *TableElement[T, K]) ToggleAt(fn func(item T, at Point) bool) *TableElement[T, K] {
	tb.Rows.ToggleAt(fn)
	return tb
}

// OnActivate runs fn with the item of a row double clicked, or chosen
// when Enter is pressed.
func (tb *TableElement[T, K]) OnActivate(fn func(item T)) *TableElement[T, K] {
	tb.Rows.OnActivate(fn)
	return tb
}

// RowHeight gives every row the height h, the header's by default; 0
// measures them, each as high as its tallest cell and at least the
// header, the text of their cells wrapping to the column's width. Cells
// of rows of a height given hold their content on one line in their
// middle, without the padding above and below that would keep short rows
// from shrinking.
func (tb *TableElement[T, K]) RowHeight(h float32) *TableElement[T, K] {
	tb.Rows.RowHeight(h)
	tb.t.setPadY(h)
	return tb
}

// KeepOffset keeps the table where it is scrolled as its items change,
// while v is true, rather than with the item at its top, as a List's
// KeepOffset does: for rows sorted again as they change.
func (tb *TableElement[T, K]) KeepOffset[V BoolValue](v V) *TableElement[T, K] {
	tb.Rows.KeepOffset(v)
	return tb
}

// RowLabel names the items, as a List's RowLabel does.
func (tb *TableElement[T, K]) RowLabel(fn func(T) string) *TableElement[T, K] {
	tb.Rows.RowLabel(fn)
	return tb
}

// Style sets the element's style, as Element.Style does.
func (tb *TableElement[T, K]) Style(attrs ...style.Attr) *TableElement[T, K] {
	tb.Element.Style(attrs...)
	return tb
}

// Label names the element for assistive technology, as Element.Label
// does.
func (tb *TableElement[T, K]) Label[V StringValue](v V) *TableElement[T, K] {
	tb.Element.Label(v)
	return tb
}

// Scrollbars shows or hides the scroll bars of the table's rows, which
// scroll, as Element.Scrollbars does a container's.
func (tb *TableElement[T, K]) Scrollbars(visible bool) *TableElement[T, K] {
	tb.Rows.Scrollbars(visible)
	return tb
}

// ScrollbarAxes shows or hides the horizontal and vertical scroll bars of
// the table's rows on their own, as Element.ScrollbarAxes does.
func (tb *TableElement[T, K]) ScrollbarAxes(horizontal, vertical bool) *TableElement[T, K] {
	tb.Rows.ScrollbarAxes(horizontal, vertical)
	return tb
}

// KeepScrollbars keeps the scroll bars of the table's rows showing, as
// Element.KeepScrollbars does.
func (tb *TableElement[T, K]) KeepScrollbars(keep bool) *TableElement[T, K] {
	tb.Rows.KeepScrollbars(keep)
	return tb
}

// ScrollbarStyle styles the scroll bars of the table's rows, as
// Element.ScrollbarStyle does.
func (tb *TableElement[T, K]) ScrollbarStyle(st ScrollbarStyle) *TableElement[T, K] {
	tb.Rows.ScrollbarStyle(st)
	return tb
}

// ScrollbarInsets moves the scroll bars of the table's rows in from their
// edges, as Element.ScrollbarInsets does.
func (tb *TableElement[T, K]) ScrollbarInsets(in style.Edges) *TableElement[T, K] {
	tb.Rows.ScrollbarInsets(in)
	return tb
}

// TableLayout is the order and the widths the user gave the columns of a
// Table (Columns), by their IDs. Columns it does not name keep the order
// and the widths the table gives them.
type TableLayout struct {
	Order  []string
	Widths map[string]float32
}

// Equal reports whether l gives the columns the order and the widths o
// does: for a signal holding a layout (NewSignalFunc).
func (l TableLayout) Equal(o TableLayout) bool {
	return slices.Equal(l.Order, o.Order) && maps.Equal(l.Widths, o.Widths)
}

// clone returns a copy of l that changes nothing l holds.
func (l TableLayout) clone() TableLayout {
	return TableLayout{Order: slices.Clone(l.Order), Widths: maps.Clone(l.Widths)}
}
