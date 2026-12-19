package ui

import "github.com/egoist/mygo/style"

// outlineCellStyle lays out the first cell of an OutlineTable's rows: the
// indentation and the arrow before the cell's content.
func outlineCellStyle() style.Attr {
	return style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(4))
}

// OutlineTableElement is an OutlineTable.
type OutlineTableElement[T any, K comparable] struct {
	Element
	table *TableElement[treeEntry[T], K]
	tree  *treeModel[T, K]
}

// OutlineTable returns a tree of items in a Table's columns, as AppKit's
// outline view and Finder's list view: roots, and the children children
// gives of an item, those of an item expanded showing under it. The first
// column shows the arrows, indented as the items are deep, before what
// cell makes; the columns are a table's, which the user resizes and,
// with Sort, sorts: sort roots and children as the order says. Only the
// rows in view are made, as a Table's.
//
// The keys, the arrows and Expanded are a Tree's: Right and Left expand
// and collapse the item chosen, or go to its first child and its parent,
// all inside it with Option on macOS, Shift elsewhere.
//
//	cols := []ui.TableColumn{{Title: "Name", Sortable: true}, {Title: "Size", Width: 90, Align: s.End}}
//	ui.OutlineTable(roots, func(f *File) string { return f.Path }, func(f *File) []*File { return f.Kids }, cols,
//		func(f *File, col int) {
//			switch col {
//			case 0:
//				ui.Text(f.Name)
//			case 1:
//				ui.Text(f.Size())
//			}
//		}).Select(app.chosen)
func OutlineTable[T any, K comparable, V ListValue[T]](roots V, key func(T) K, children func(T) []T, columns []TableColumn, cell func(item T, col int)) *OutlineTableElement[T, K] {
	key = hashableKey(key)
	c := cur()
	o := &OutlineTableElement[T, K]{}
	// mounting is the row whose cells are being made, for the first to
	// make its arrow.
	var mounting *vrow[treeEntry[T], K]
	o.table = Table([]treeEntry[T](nil), func(en treeEntry[T]) K { return key(en.item) }, columns, func(en treeEntry[T], col int) {
		if col > 0 {
			cell(en.item, col)
			return
		}
		r := mounting
		Row().Style(outlineCellStyle()).Children(func() {
			o.tree.start(r)
			cell(en.item, 0)
		})
	})
	o.Element = o.table.Element
	rows := o.table.Rows
	mount := rows.v.mount
	rows.v.mount = func(r *vrow[treeEntry[T], K]) {
		mounting = r
		mount(r)
	}
	o.tree = newTreeModel(c, rows, listReader[T](roots), key, children)
	return o
}

// Expanded makes set the keys of the items expanded, as a Tree's
// Expanded does.
func (o *OutlineTableElement[T, K]) Expanded(set *Set[K]) *OutlineTableElement[T, K] {
	o.tree.expanded.Set(set)
	return o
}

// Indent sets how far each level is indented, 16 DIPs by default.
func (o *OutlineTableElement[T, K]) Indent(px float32) *OutlineTableElement[T, K] {
	o.tree.indent = max(px, 0)
	return o
}

// Prefix makes the start of the first column's cells with fn, in place
// of the indentation and the arrow, as a Tree's Prefix does.
func (o *OutlineTableElement[T, K]) Prefix(fn func(r TreeRow)) *OutlineTableElement[T, K] {
	o.tree.prefix = fn
	return o
}

// Sort sets the order the rows are sorted in, as a Table's Sort does:
// sort roots and children as it says.
func (o *OutlineTableElement[T, K]) Sort(order *Signal[SortOrder]) *OutlineTableElement[T, K] {
	o.table.Sort(order)
	return o
}

// Select lets the user choose an item, as a List's Select does.
func (o *OutlineTableElement[T, K]) Select(sel *Signal[K]) *OutlineTableElement[T, K] {
	o.table.Select(sel)
	return o
}

// SelectMany lets the user choose several items, as a List's SelectMany
// does.
func (o *OutlineTableElement[T, K]) SelectMany(set *Set[K]) *OutlineTableElement[T, K] {
	o.table.SelectMany(set)
	return o
}

// CellSelect makes the outline choose a block of cells, as a Table's
// CellSelect does, among the items SelectMany chooses, given first. Left
// and Right stay the outline's: they expand and collapse the item chosen,
// and leave the columns as they are.
func (o *OutlineTableElement[T, K]) CellSelect(cells *Signal[ColumnRange]) *OutlineTableElement[T, K] {
	o.table.outline = true
	o.table.CellSelect(cells)
	return o
}

// OnActivate runs fn with an item double clicked, or chosen when Enter
// is pressed.
func (o *OutlineTableElement[T, K]) OnActivate(fn func(item T)) *OutlineTableElement[T, K] {
	o.table.OnActivate(func(en treeEntry[T]) { fn(en.item) })
	return o
}

// RowLabel names the items, as a List's RowLabel does.
func (o *OutlineTableElement[T, K]) RowLabel(fn func(T) string) *OutlineTableElement[T, K] {
	o.table.RowLabel(func(en treeEntry[T]) string { return fn(en.item) })
	return o
}

// RowHeight gives every row the height h, 28 by default; 0 measures them.
func (o *OutlineTableElement[T, K]) RowHeight(h float32) *OutlineTableElement[T, K] {
	o.table.RowHeight(h)
	return o
}

// KeepOffset keeps the table where it is scrolled as its items change,
// while v is true, rather than with the item at its top, as a List's
// KeepOffset does.
func (o *OutlineTableElement[T, K]) KeepOffset[V BoolValue](v V) *OutlineTableElement[T, K] {
	o.table.KeepOffset(v)
	return o
}

// Style sets the element's style, as Element.Style does.
func (o *OutlineTableElement[T, K]) Style(attrs ...style.Attr) *OutlineTableElement[T, K] {
	o.Element.Style(attrs...)
	return o
}

// Label names the element for assistive technology, as Element.Label
// does.
func (o *OutlineTableElement[T, K]) Label[V StringValue](v V) *OutlineTableElement[T, K] {
	o.Element.Label(v)
	return o
}
