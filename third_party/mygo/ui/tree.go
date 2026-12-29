package ui

import (
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// treeEntry is an item of a tree that shows, as a row of its list: its
// depth, its place among its siblings and how many they are, and whether it
// has children.
type treeEntry[T any] struct {
	item             T
	depth, pos, size int32
	kids             bool
}

// The look of trees.
var (
	treeRowBase = &lazyStyle{make: func() style.Attr {
		return style.Of(style.Direction(style.Horizontal), style.Align(style.Center), themedRadius(5))
	}}
	treeRowStyle   = &lazyStyle{make: func() style.Attr { return style.Of(treeRowBase.get(), style.Gap(4), style.Padding(4, 8)) }}
	treeArrowStyle = &lazyStyle{make: func() style.Attr { return style.Of(style.Width(16), style.Height(16), style.NoShrink(true)) }}
)

// treeIndent is how far each level of a tree is indented by default.
const treeIndent = 16

// treeAllMod returns the modifier with which a click on an arrow, Right
// and Left open and close all inside an item: Option on macOS, as in
// AppKit's outline views, Shift elsewhere, as in GTK's tree views.
func treeAllMod() Modifiers {
	if macKeys {
		return Alt
	}
	return Shift
}

// TreeRow is an item of a Tree or an OutlineTable, as its row function,
// or its Prefix, makes it.
type TreeRow struct {
	ListRow
	t treeHandle
}

type treeHandle interface {
	depth() int
	open() bool
	hasChildren() bool
	toggle()
	arrow() Element
}

// Depth returns how deep the item is, 0 for the roots.
func (r TreeRow) Depth() int { return r.t.depth() }

// Expanded reports whether the item shows its children, and a binding
// reading it follows it.
func (r TreeRow) Expanded() bool { return r.t.open() }

// HasChildren reports whether the item has children, or may, as an empty
// folder: whether children gave it a slice that is not nil.
func (r TreeRow) HasChildren() bool { return r.t.hasChildren() }

// Toggle shows the item's children, or hides them.
func (r TreeRow) Toggle() { r.t.toggle() }

// Arrow makes, in a Prefix, the box that opens and closes the item as the
// tree's arrow does, a click with Option (Shift elsewhere) opening or
// closing all inside it: size it and draw in it, as an icon turning as
// Expanded says. It is empty, and takes no clicks, for an item without
// children.
func (r TreeRow) Arrow() Element { return r.t.arrow() }

// treeModel is what a Tree and an OutlineTable share: the items of a tree
// that show, in the rows of a list, which arrows and keys open and close.
type treeModel[T any, K comparable] struct {
	c        *Context
	l        *ListElement[treeEntry[T], K]
	key      func(T) K
	children func(T) []T
	expanded *Signal[*Set[K]]
	// indent is how far each level is indented; prefix, unless nil, makes
	// the start of the rows in place of the indentation and the arrow.
	indent float32
	prefix func(r TreeRow)
}

// treeRow is what a TreeRow reads.
type treeRow[T any, K comparable] struct {
	t *treeModel[T, K]
	r *vrow[treeEntry[T], K]
}

func (h treeRow[T, K]) depth() int        { return int(h.r.item.depth) }
func (h treeRow[T, K]) hasChildren() bool { return h.r.item.kids }
func (h treeRow[T, K]) open() bool        { return h.t.expanded.Get().Has(h.r.key) }
func (h treeRow[T, K]) toggle() {
	h.t.setOpen(h.r.item.item, !h.t.expanded.Peek().PeekHas(h.r.key), false)
}
func (h treeRow[T, K]) index() int       { return h.r.index() }
func (h treeRow[T, K]) selected() bool   { return h.r.selected() }
func (h treeRow[T, K]) focused() bool    { return h.r.focused() }
func (h treeRow[T, K]) element() Element { return h.r.element() }
func (h treeRow[T, K]) arrow() Element   { return h.t.arrowBox(h.r, Box()) }

// newTreeModel makes l show the items of the tree of roots that show,
// and its keys open and close them.
func newTreeModel[T any, K comparable](c *Context, l *ListElement[treeEntry[T], K], roots func() []T, key func(T) K, children func(T) []T) *treeModel[T, K] {
	e := c.e
	t := &treeModel[T, K]{c: c, l: l, key: key, children: children, indent: treeIndent,
		expanded: NewSignalFunc(NewSet[K](), func(a, b *Set[K]) bool { return a == b }).OwnedWrite()}
	l.v.role = RoleTreeItem
	// A row is its item's at its depth: where the item is among its
	// siblings, which a reorder changes, is only what placed tells
	// assistive technology, so the row stays.
	same := sameItem[T]()
	l.v.same = func(a, b treeEntry[T]) bool { return a.depth == b.depth && a.kids == b.kids && same(a.item, b.item) }
	l.v.placed = func(r *vrow[treeEntry[T], K]) {
		x := e.x(r.node)
		ac := x.accOf()
		ac.posInSet, ac.setSize, ac.level = int(r.item.pos)+1, int(r.item.size), int(r.item.depth)+1
		if r.item.kids {
			x.states |= platform.AccessExpandable
		}
		if l.label != nil {
			l.nameRow(r)
		}
		e.mark(r.node, dirtyAccess)
	}
	// The list reads the current snapshot while the next one is built.
	// Alternate buffers so only the snapshot it no longer uses is reused.
	var spare []treeEntry[T]
	WatchFunc(func() []treeEntry[T] {
		open := t.expanded.Get()
		out := spare
		spare = nil
		var walk func(items []T, depth int32)
		walk = func(items []T, depth int32) {
			for p, it := range items {
				kids := children(it)
				out = append(out, treeEntry[T]{item: it, depth: depth, pos: int32(p), size: int32(len(items)), kids: kids != nil})
				if kids != nil && open.Has(key(it)) {
					walk(kids, depth+1)
				}
			}
		}
		walk(roots(), 0)
		if cap(out) > 2*len(out) {
			// A collapse can leave far fewer rows than the reused buffer held.
			out = append([]treeEntry[T](nil), out...)
		}
		return out
	}, func(out, previous []treeEntry[T]) {
		l.setItems(out)
		if cap(previous) <= 2*len(out) {
			clear(previous) // spare holds no references to the old items
			spare = previous[:0]
		}
	}, nil)
	keys := e.x(l.id).more.onKey
	l.OnKey(func(k KeyEvent) bool { return t.keyDown(k) || keys(k) })
	return t
}

// start makes the start of row r: the indentation and the arrow, or the
// tree's Prefix.
func (t *treeModel[T, K]) start(r *vrow[treeEntry[T], K]) {
	if t.prefix != nil {
		h := treeRow[T, K]{t, r}
		t.prefix(TreeRow{ListRow{h}, h})
		return
	}
	// The indentation and the arrow, apart from the row's gap.
	Row().Style(style.NoShrink(true)).Children(func() {
		if d := r.item.depth; d > 0 {
			Box().Style(style.Width(float32(d) * t.indent))
		}
		arrow := Box().Style(treeArrowStyle.get())
		if r.item.kids {
			t.drawArrow(r, arrow)
		}
		t.arrowBox(r, arrow)
	})
}

// drawArrow draws the arrow of row r in el, a chevron pointing toward
// where the row's content goes, turning down as the item opens, in the
// text's color on the row chosen while the tree has the focus and muted
// elsewhere, as AppKit's outline views draw it.
func (t *treeModel[T, K]) drawArrow(r *vrow[treeEntry[T], K], el Element) {
	e := t.c.e
	l := t.l
	turn := newTween(b2f(t.expanded.Peek().PeekHas(r.key)))
	ink := style.Palette.TextMuted
	el.Draw(func(p *Painter, rc Rect) {
		f := turn.at(p, 150*time.Millisecond)
		p.StrokePath(disclosurePath(rc, 90*f, e.rtlAt(el.id)), 1.5, ink)
	})
	Effect(func() {
		turn.set(b2f(t.expanded.Get().Has(r.key)))
		ink = style.Palette.TextMuted
		if l.ch.chosen(r.key) && (l.focus.Get() || l.selBg.IsSet()) {
			switch {
			case l.selText.IsSet():
				ink = l.selText
			case l.selBg.IsSet():
				ink = style.Palette.Text
			default:
				ink = style.Palette.AccentText
			}
		}
		el.Repaint()
	})
}

// arrowBox makes el the arrow of row r, which opens and closes its item,
// and tells assistive technology whether the row is expanded.
func (t *treeModel[T, K]) arrowBox(r *vrow[treeEntry[T], K], el Element) Element {
	if !r.item.kids {
		return el
	}
	e := t.c.e
	el.OnClick(func() {
		t.setOpen(r.item.item, !t.expanded.Peek().PeekHas(r.key), e.mods&treeAllMod() != 0)
	})
	t.expandable(r)
	return el
}

// expandable has row r tell assistive technology whether its item is
// expanded, which it may expand and collapse: a tree's row with an arrow,
// or any of TreeBase's, whose row draws its own.
func (t *treeModel[T, K]) expandable(r *vrow[treeEntry[T], K]) {
	e := t.c.e
	id := r.node
	if !r.item.kids {
		return
	}
	if _, ok := e.x(id).widget.(treeExpander[T, K]); ok {
		return
	}
	e.x(id).widget = treeExpander[T, K]{t, r}
	Effect(func() {
		x := e.x(id)
		if t.expanded.Get().Has(r.key) {
			x.states |= platform.AccessExpanded
		} else {
			x.states &^= platform.AccessExpanded
		}
		e.mark(id, dirtyAccess)
	})
}

// treeExpander opens and closes a row's item for assistive technology.
type treeExpander[T any, K comparable] struct {
	t *treeModel[T, K]
	r *vrow[treeEntry[T], K]
}

func (x treeExpander[T, K]) accessExpand(open bool) { x.t.setOpen(x.r.item.item, open, false) }

// setOpen opens or closes item, and with all the items inside it.
// Closing an item with the choice inside it chooses the item.
func (t *treeModel[T, K]) setOpen(item T, open, all bool) {
	l := t.l
	k := t.key(item)
	if !open {
		if i, ok := l.ch.cursor(); ok && l.ch.sel != nil {
			if at := t.indexOf(k, i); at >= 0 && at < i {
				l.ch.choose(at)
			}
		}
	}
	set := t.expanded.Peek()
	reactive.Batch(func() {
		set.Set(k, open)
		if !all {
			return
		}
		var walk func(items []T)
		walk = func(items []T) {
			for _, it := range items {
				if kids := t.children(it); kids != nil {
					set.Set(t.key(it), open)
					walk(kids)
				}
			}
		}
		walk(t.children(item))
	})
}

// indexOf returns the index of the row of key k when it is row i or
// holds it, -1 when it does not: the rows above i less deep than all
// those between are those holding it.
func (t *treeModel[T, K]) indexOf(k K, i int) int {
	items := t.l.items
	d := items[i].depth
	for j := i; j >= 0; j-- {
		if j == i || items[j].depth < d {
			d = items[j].depth
			if t.key(items[j].item) == k {
				return j
			}
			if d == 0 {
				break
			}
		}
	}
	return -1
}

// keyDown opens and closes with Right and Left, all inside with
// treeAllMod.
func (t *treeModel[T, K]) keyDown(k KeyEvent) bool {
	l := t.l
	if t.c.e.focused != l.id && t.c.e.editor() != nil {
		return false
	}
	if k.Mods != 0 && k.Mods != treeAllMod() || k.Key != KeyLeft && k.Key != KeyRight {
		return false
	}
	i, ok := l.ch.cursor()
	if !ok || l.ch.sel == nil {
		return false
	}
	all := k.Mods == treeAllMod()
	// Right to left, Left opens, as the arrow points.
	k.Key = t.c.e.lineKey(l.id, k.Key)
	en := l.items[i]
	open := t.expanded.Peek()
	k0 := l.ch.key(i)
	switch {
	case k.Key == KeyRight && en.kids && (!open.PeekHas(k0) || all):
		t.setOpen(en.item, true, all)
	case k.Key == KeyRight && en.kids:
		// To the first child, unless the item, open, has none.
		if i+1 < len(l.items) && l.items[i+1].depth > en.depth {
			l.ch.choose(i + 1)
		}
	case k.Key == KeyLeft && en.kids && (open.PeekHas(k0) || all):
		t.setOpen(en.item, false, all)
	case k.Key == KeyLeft:
		for j := i - 1; j >= 0; j-- {
			if l.items[j].depth < en.depth {
				l.ch.choose(j)
				break
			}
		}
	}
	return true
}

// TreeElement is a Tree.
type TreeElement[T any, K comparable] struct {
	*ListElement[treeEntry[T], K]
	tree *treeModel[T, K]
}

// Tree returns a tree of items: roots, and the children children gives
// of an item, those of an item expanded showing under it, indented. It is
// a List of the items that show, keyed by key, so only those in view are
// made: trees of a million items are as fast as small ones. row makes the
// content of an item's row, after the arrow that expands it. An item
// whose children are nil has no arrow; one whose children are none but
// not nil, as an empty folder, has one.
//
// While the tree has the focus, Up and Down choose the items around, Home
// and End the first and the last, Right expands the item chosen or goes
// to its first child, and Left collapses it or goes to its parent; with
// Option on macOS, Shift elsewhere, they expand and collapse all inside
// it, as Option-click on an arrow does. Collapsing an item with the item
// chosen inside it chooses the item. Which items are expanded is a Set of
// their keys, the tree's own unless Expanded gives one.
//
//	ui.Tree(app.roots, func(n *Node) string { return n.Path }, func(n *Node) []*Node { return n.Kids },
//		func(n *Node, r ui.TreeRow) { ui.Text(n.Name) }).Select(app.chosen)
func Tree[T any, K comparable, V ListValue[T]](roots V, key func(T) K, children func(T) []T, row func(item T, r TreeRow)) *TreeElement[T, K] {
	return tree(cur(), roots, key, children, row, true)
}

// TreeBase returns a tree without a look, as Tree does: the same rows,
// keys, choice and assistive technology's tree, without the list's and
// the rows' look, the indentation and the arrow. row makes the whole
// content of an item's row, indenting it by Depth and drawing an arrow
// that calls Toggle, from Expanded and HasChildren (or with TreeRow.Arrow):
//
//	ui.TreeBase(roots, key, kids, func(n *Node, r ui.TreeRow) {
//		ui.Row().Style(s.Padding(2, 0, 2, float32(r.Depth())*20)).Children(func() {
//			if r.HasChildren() {
//				ui.ButtonBase().OnClick(r.Toggle).Children(func() { app.arrow(r) })
//			}
//			ui.Text(n.Name)
//		})
//	})
func TreeBase[T any, K comparable, V ListValue[T]](roots V, key func(T) K, children func(T) []T, row func(item T, r TreeRow)) *TreeElement[T, K] {
	return tree(cur(), roots, key, children, row, false)
}

func tree[T any, K comparable, V ListValue[T]](c *Context, roots V, key func(T) K, children func(T) []T, row func(item T, r TreeRow), look bool) *TreeElement[T, K] {
	key = hashableKey(key)
	ls, rs := style.Attr{}, style.Attr{}
	if look {
		ls, rs = listStyle.get(), treeRowStyle.get()
	}
	l := newList(c, func(en treeEntry[T]) K { return key(en.item) }, ls, rs)
	l.Role(RoleTree)
	t := &TreeElement[T, K]{ListElement: l}
	t.tree = newTreeModel(c, l, listReader[T](roots), key, children)
	l.v.mount = func(r *vrow[treeEntry[T], K]) {
		l.mountRow(r)
		if look {
			t.tree.start(r)
		} else {
			t.tree.expandable(r)
		}
		h := treeRow[T, K]{t.tree, r}
		row(r.item.item, TreeRow{ListRow{h}, h})
	}
	return t
}

// listReader returns a function reading a ListValue, following it when
// it changes.
func listReader[T any, V ListValue[T]](v V) func() []T {
	switch x := any(v).(type) {
	case []T:
		return func() []T { return x }
	case func() []T:
		return x
	case *Signal[[]T]:
		return x.Get
	case *Memo[[]T]:
		return x.Get
	default:
		if get, ok := asyncRead(x).(func() []T); ok {
			return get
		}
	}
	return func() []T { return nil }
}

// Expanded makes set the keys of the items expanded, which the user
// changes and the app may too.
func (t *TreeElement[T, K]) Expanded(set *Set[K]) *TreeElement[T, K] {
	t.tree.expanded.Set(set)
	return t
}

// Indent sets how far each level is indented, 16 DIPs by default.
func (t *TreeElement[T, K]) Indent(px float32) *TreeElement[T, K] {
	t.tree.indent = max(px, 0)
	return t
}

// Prefix makes the start of each row with fn, in place of the
// indentation and the arrow, for rows of a look of your own, as a file
// tree's with lines along its levels: its TreeRow says how deep the item
// is and whether it has children and shows them, and Arrow makes the box
// that opens and closes it. The rows then have neither a gap nor padding
// at their start, and center what they hold; the keys, the choice and
// assistive technology are the tree's. Set it as the tree is made.
//
//	tree.Prefix(func(r ui.TreeRow) {
//		ui.Box().Style(s.Width(16*float32(r.Depth())), s.NoShrink(true))
//		r.Arrow().Style(s.Width(20), s.Height(28)).Children(func() {
//			ui.Show(r.HasChildren(), func() { ui.Text(func() string { return chevron(r.Expanded()) }) })
//		})
//	})
func (t *TreeElement[T, K]) Prefix(fn func(r TreeRow)) *TreeElement[T, K] {
	t.tree.prefix = fn
	// The rows of a tree with a Prefix of its own, without a gap after
	// it: With leaves a Gap of 0 unset.
	t.rowStyle = style.Of(treeRowBase.get(), style.Gap(0), style.Padding(0, 6, 0, 0))
	t.setRowStyle()
	return t
}

// Select lets the user choose an item, as a List's Select does.
func (t *TreeElement[T, K]) Select(sel *Signal[K]) *TreeElement[T, K] {
	t.ListElement.Select(sel)
	return t
}

// SelectMany lets the user choose several items, as a List's SelectMany
// does.
func (t *TreeElement[T, K]) SelectMany(set *Set[K]) *TreeElement[T, K] {
	t.ListElement.SelectMany(set)
	return t
}

// DragSelect lets a drag over the rows choose them, as a List's
// DragSelect does.
func (t *TreeElement[T, K]) DragSelect() *TreeElement[T, K] {
	t.ListElement.DragSelect()
	return t
}

// MenuKeepsSelection leaves the items chosen as they are for a
// right-click, as a List's MenuKeepsSelection does.
func (t *TreeElement[T, K]) MenuKeepsSelection() *TreeElement[T, K] {
	t.ListElement.MenuKeepsSelection()
	return t
}

// Toggles makes a click on an item take it into the choice or out of
// it, as a List's Toggles does.
func (t *TreeElement[T, K]) Toggles() *TreeElement[T, K] {
	t.ListElement.Toggles()
	return t
}

// ToggleAt makes a click on an item toggle it only where fn reports true,
// as a List's ToggleAt does.
func (t *TreeElement[T, K]) ToggleAt(fn func(item T, at Point) bool) *TreeElement[T, K] {
	t.ListElement.ToggleAt(func(e treeEntry[T], at Point) bool { return fn(e.item, at) })
	return t
}

// OnActivate runs fn with an item double clicked, or chosen when Enter
// is pressed.
func (t *TreeElement[T, K]) OnActivate(fn func(item T)) *TreeElement[T, K] {
	t.ListElement.OnActivate(func(en treeEntry[T]) { fn(en.item) })
	return t
}

// RowLabel names the items, as a List's RowLabel does.
func (t *TreeElement[T, K]) RowLabel(fn func(T) string) *TreeElement[T, K] {
	t.ListElement.RowLabel(func(en treeEntry[T]) string { return fn(en.item) })
	return t
}

// RowHeight gives every row the height h, which spares measuring them.
func (t *TreeElement[T, K]) RowHeight(h float32) *TreeElement[T, K] {
	t.ListElement.RowHeight(h)
	return t
}

// MoveAnimation makes the rows glide to their places as items open and
// close, as a List's MoveAnimation does.
func (t *TreeElement[T, K]) MoveAnimation(a Animation) *TreeElement[T, K] {
	t.ListElement.MoveAnimation(a)
	return t
}

// RowStyle styles the rows, over the tree's own row style and Prefix's,
// as a List's RowStyle does.
func (t *TreeElement[T, K]) RowStyle(s style.Attr) *TreeElement[T, K] {
	t.ListElement.RowStyle(s)
	return t
}

// EstimatedRowHeight is how high the tree takes rows it has not measured
// to be, as a List's EstimatedRowHeight does.
func (t *TreeElement[T, K]) EstimatedRowHeight(h float32) *TreeElement[T, K] {
	t.ListElement.EstimatedRowHeight(h)
	return t
}

// Overscan makes n rows beyond each edge of the view, as a List's
// Overscan does.
func (t *TreeElement[T, K]) Overscan(n int) *TreeElement[T, K] {
	t.ListElement.Overscan(n)
	return t
}

// Style sets the element's style, as Element.Style does.
func (t *TreeElement[T, K]) Style(attrs ...style.Attr) *TreeElement[T, K] {
	t.ListElement.Style(attrs...)
	return t
}

// Label names the element for assistive technology, as Element.Label
// does.
func (t *TreeElement[T, K]) Label[V StringValue](v V) *TreeElement[T, K] {
	t.ListElement.Label(v)
	return t
}
