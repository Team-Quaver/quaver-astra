package ui

import (
	"math"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// gridChunk is a row of a GridView: the items from start, cols of them,
// as of the items' generation gen.
type gridChunk struct {
	start, cols int
	gen         uint32
}

// The look of grids.
var (
	gridStyle = &lazyStyle{make: func() style.Attr {
		return style.Of(style.Overflow(style.Scroll), style.Padding(8), style.Gap(8))
	}}
	gridCellStyle = &lazyStyle{make: func() style.Attr {
		return style.Of(style.Grow(1), style.Width(0), themedRadius(6), style.Padding(6), style.Align(style.Center), style.Justify(style.Center), style.Overflow(style.Clip))
	}}
)

// GridElement is a GridView.
type GridElement[T any, K comparable] struct {
	Element
	v        *virtual[gridChunk, int]
	ch       *choice[K]
	items    []T
	key      func(T) K
	label    func(T) string
	activate func(T)
	focus    *Signal[bool]
	// cols is how many items a row takes, minW and cellH the size of the
	// cells, gap the room between a row's, and gen the generation of the
	// items and of the gap.
	cols        int
	minW, cellH float32
	gap         float32
	gen         uint32
	// reorder moves items dragged (Reorder); held is a press on an item
	// chosen among several, which chooses it alone as it is released;
	// tapped is a finger's press, which chooses as it lifts.
	reorder func(items []int, to int)
	held    bool
	tapped  bool
	// cells are the cells made, by their items' keys: a row of the grid
	// is made anew as the items change, but the cells of the items that
	// stay move into the rows they go to, with what they hold. parked
	// are those whose row went, until a row takes them or the layout
	// ends without.
	cells  map[K]*gridCellRow[T]
	parked []*gridCellRow[T]
}

// gridCellRow is the cell made for an item of a GridView: its node, its
// owner, the item it shows and its index, which kept cells change.
type gridCellRow[T any] struct {
	node   nodeID
	gen    uint32
	owner  *reactive.Owner
	item   T
	i      int
	idx    *reactive.Signal[int]
	parked bool
	// placed is the generation of the items it was last placed for.
	placed uint32
}

// index returns the cell's index, and a binding reading it follows it.
func (r *gridCellRow[T]) index() int {
	if r.idx == nil {
		r.idx = reactive.NewSignal(r.i)
	}
	return r.idx.Get()
}

// GridView returns a grid of items, as Photos' library and Finder's icon
// view: as many columns as fit cells at least 120 DIPs wide (CellSize),
// which share the width left, in rows made only as they show, so grids of
// millions of items are as fast as small ones. cell makes the content of
// an item's cell; the grid's Gap spaces them, or its GapX and GapY. With
// Select a click or the arrow keys, in both directions, choose an item,
// with SelectMany several.
//
//	ui.GridView(app.photos, func(p Photo) int { return p.ID }, func(p Photo, r ui.ListRow) {
//		ui.Text(p.Name)
//	}).CellSize(140, 120).Select(app.photo)
func GridView[T any, K comparable, V ListValue[T]](items V, key func(T) K, cell func(item T, r ListRow)) *GridElement[T, K] {
	key = hashableKey(key)
	c := cur()
	e := c.e
	v, el := newVirtual(c, func(ch gridChunk) int { return ch.start }, gridStyle.get())
	g := &GridElement[T, K]{Element: el, v: v, key: key, focus: NewSignal(false), cols: 1, minW: 120, cellH: 120, cells: map[K]*gridCellRow[T]{}}
	same := sameItem[T]()
	el.Role(RoleList)
	v.fixed = g.cellH
	v.role = 0
	v.same = func(a, b gridChunk) bool { return a == b }
	v.at = func(i int) gridChunk { return gridChunk{i * g.cols, g.cols, g.gen} }
	v.rowStyle = e.styles.styleID(style.Direction(style.Horizontal), style.Align(style.Stretch))
	t := &e.styles
	v.chosen = chosenStyles{t.styleID(gridCellStyle.get()), t.styleID(gridCellStyle.get(), chosenDim.get()), t.styleID(gridCellStyle.get(), chosenFocus.get())}
	v.columns = func(w, gap float32) {
		if w == v.w && gap == g.gap {
			return
		}
		if gap != g.gap {
			// The rows in view are made again, the room between their
			// cells their own.
			g.gap = gap
			g.gen++
			v.count(g.rows())
		}
		cols := max(1, int(math.Floor(float64((w+gap)/(g.minW+gap)))))
		if cols == g.cols {
			return
		}
		// The rows in view keep their first items.
		first := v.anchor * g.cols
		g.cols = cols
		v.count(g.rows())
		v.anchor, v.off, v.keyed = first/cols, 0, false
	}
	v.mount = func(r *vrow[gridChunk, int]) {
		// Over the row's style as an app's is: the gap follows the theme's
		// Spacing as the grid's does, not once more in the row.
		Element{c: c, id: r.node, gen: e.n(r.node).gen}.Style(style.Gap(g.gap))
		for j := r.item.start; j < r.item.start+r.item.cols; j++ {
			if j >= len(g.items) {
				Box().Style(style.Grow(1), style.Width(0))
				continue
			}
			g.placeCell(c, r.node, j, same, cell)
		}
	}
	// The cells of a row that goes wait for a row to take them, until
	// the layout ends: then those left go.
	v.dropped = func(r *vrow[gridChunk, int]) {
		for id := e.n(r.node).first; id != 0; {
			next := e.n(id).next
			if cr := g.cellOf(id); cr != nil {
				e.n(id).painted = false
				e.detach(id)
				cr.parked = true
				g.parked = append(g.parked, cr)
			}
			id = next
		}
	}
	v.swept = func() {
		for _, cr := range g.parked {
			if cr.parked {
				cr.parked = false
				delete(g.cells, g.key(cr.item))
				e.retire(cr.node)
			}
		}
		g.parked = g.parked[:0]
	}
	reactive.OnCleanup(func() {
		for _, cr := range g.cells {
			cr.owner.Dispose()
		}
	})
	g.ch = &choice[K]{
		e:     e,
		owner: el.id,
		scope: v.owner,
		count: func() int { return len(g.items) },
		key:   func(i int) K { return key(g.items[i]) },
		gen:   func() uint32 { return g.gen },
		show:  func(i int) { v.show(i/g.cols, 0) },
		step:  g.step,
	}
	el.OnFocus(func(on bool) {
		g.ch.focusIn(on)
		g.focus.Set(on)
	})
	el.OnKey(func(k KeyEvent) bool {
		if e.focused != el.id && e.editor() != nil || e.clicksInside(el.id, k) {
			return false
		}
		return g.ch.keyDown(k) || v.pageKeys(k)
	})
	// The menu key opens the menu of the item chosen.
	e.x(el.id).widget = g
	if e.rowMenu == nil {
		e.rowMenu = chosenRowMenu
	}
	bindItems(el.Valid, items, func(list []T) {
		g.items = list
		g.gen++
		v.setItems(g.rows())
		e.x(el.id).accOf().setSize = len(list)
	})
	return g
}

// rows returns how many rows the items take.
func (g *GridElement[T, K]) rows() int { return (len(g.items) + g.cols - 1) / g.cols }

// cellOf returns the cell of node id, nil for none.
func (g *GridElement[T, K]) cellOf(id nodeID) *gridCellRow[T] {
	k, ok := g.c.e.nodeKey(id).(K)
	if !ok {
		return nil
	}
	if cr := g.cells[k]; cr != nil && cr.node == id {
		return cr
	}
	return nil
}

// placeCell puts the cell of item j in row: the cell its key had, moved
// there, unless its item changed, or a cell made for it.
func (g *GridElement[T, K]) placeCell(c *Context, row nodeID, j int, same func(a, b T) bool, cell func(item T, r ListRow)) {
	e := c.e
	item := g.items[j]
	k := g.key(item)
	cr := g.cells[k]
	if cr != nil && cr.placed == g.gen && cr.i != j && !cr.parked {
		// A second item of a key: the first keeps the cell, and this one
		// has one of its row's.
		g.mountCell(c, &gridCellRow[T]{item: item, i: j}, cell)
		return
	}
	if cr != nil {
		if n := e.n(cr.node); n.gen != cr.gen || n.flags&flagRemoved != 0 || !same(cr.item, item) {
			// Gone, or its item changed under its key: made anew.
			delete(g.cells, k)
			if cr.parked {
				cr.parked = false
				e.retire(cr.node)
			} else if n.gen == cr.gen && n.flags&flagRemoved == 0 {
				e.remove(cr.node)
			}
			cr.owner.Dispose()
			cr = nil
		}
	}
	if cr == nil {
		cr = &gridCellRow[T]{item: item, i: j}
		run := func() { cr.owner = reactive.NewRoot() }
		if g.v.owner != nil {
			g.v.owner.Run(run)
		} else {
			run()
		}
		ok := false
		func() {
			defer func() {
				if !ok {
					cr.owner.Dispose()
				}
			}()
			cr.owner.Run(func() { g.mountCell(c, cr, cell) })
			ok = true
		}()
		e.x(cr.node).moreOf().owner = cr.owner
		e.setNodeKey(cr.node, k)
		cr.placed = g.gen
		g.cells[k] = cr
		return
	}
	// Kept: into its place in row, at its index.
	cr.parked, cr.placed = false, g.gen
	if e.n(cr.node).parent != row {
		e.n(cr.node).painted = false
	}
	e.unlink(cr.node)
	e.insert(row, cr.node, 0)
	cr.item = item
	if cr.i != j {
		cr.i = j
		if cr.idx != nil {
			cr.idx.Set(j)
		}
	}
	x := e.x(cr.node)
	ac := x.accOf()
	ac.posInSet, ac.setSize = j+1, len(g.items)
	if g.label != nil {
		x.label = g.label(item)
	}
	e.mark(cr.node, dirtyAccess)
}

// mountCell makes the cell of cr's item in the row being made.
func (g *GridElement[T, K]) mountCell(c *Context, cr *gridCellRow[T], cell func(item T, r ListRow)) {
	e := c.e
	item := cr.item
	k := g.key(item)
	el := c.add(kindBox).baseStyle(gridCellStyle.get()).Role(RoleListItem)
	id := el.id
	cr.node, cr.gen = id, e.n(id).gen
	e.n(id).grp |= groupBoundary
	x := e.x(id)
	ac := x.accOf()
	ac.posInSet, ac.setSize = cr.i+1, len(g.items)
	if g.label != nil {
		x.label = g.label(item)
	}
	el.OnPointer(func(ev PointerEvent) {
		if ev.Button != 0 {
			return
		}
		// The items may have changed since the cell was placed: the cell
		// is its item's, wherever it went.
		i, ok := g.current(cr.i, k)
		switch ev.Kind {
		case PointerRelease:
			if g.tapped {
				g.tapped = false
				if ok {
					g.ch.click(i, ev.Mods)
					if ev.Clicks == 2 && g.activate != nil {
						g.activate(g.items[i])
					}
				}
				return
			}
			if g.held {
				g.held = false
				if ok {
					g.ch.click(i, 0)
				}
			}
			return
		case PointerCancel:
			g.held, g.tapped = false, false
			return
		case PointerPress:
			g.held, g.tapped = false, false
			if !ok {
				return
			}
		default:
			return
		}
		if e.byFinger && x.fingerPans {
			g.tapped = true
			return
		}
		if g.reorder != nil && ev.Mods == 0 && ev.Clicks < 2 && g.ch.set != nil && g.ch.set.PeekLen() > 1 && g.ch.set.PeekHas(k) {
			// Dragging the items chosen keeps them.
			g.held = true
			return
		}
		g.ch.click(i, ev.Mods)
		if ev.Clicks == 2 && g.activate != nil {
			g.activate(g.items[i])
		}
	})
	x.fingerPans = true
	if g.reorder != nil {
		el.DragFrom(func() any {
			if i, ok := g.current(cr.i, k); ok {
				return g.itemDrag(i)
			}
			return nil
		})
	}
	e.x(id).moreOf().menuPress = func(nodeID) {
		if i, ok := g.current(cr.i, k); ok {
			g.ch.menuPress(i)
		} else {
			e.menuGone = true
		}
	}
	if g.ch.sel != nil || g.ch.set != nil {
		bindChosen(e, id, k, g.ch.chosen, g.focus, &g.v.chosen)
	}
	el.Children(func() { cell(item, ListRow{gridCell[T, K]{g.ch, cr, k, el}}) })
}

// current returns the index of item k now, whose cell was placed as
// item j: the app may have changed the items since, before the grid laid
// its cells out again.
func (g *GridElement[T, K]) current(j int, k K) (int, bool) {
	return findKey(len(g.items), func(i int) K { return g.key(g.items[i]) }, k, j, true)
}

// menuRow returns the cell of the item chosen that the keys move from, if
// it is made, for the menu key (menuRower): its cell, kept by its key.
func (g *GridElement[T, K]) menuRow() nodeID {
	i, ok := g.ch.cursor()
	if !ok || i >= len(g.items) {
		return 0
	}
	k := g.key(g.items[i])
	cr := g.cells[k]
	if cr == nil || cr.parked || cr.placed != g.gen || !reactive.Untrack(func() bool { return g.ch.chosen(k) }) {
		return 0
	}
	if n := g.c.e.n(cr.node); n.gen != cr.gen || n.flags&flagRemoved != 0 {
		return 0
	}
	return cr.node
}

// gridCell is what a cell's ListRow reads.
type gridCell[T any, K comparable] struct {
	ch *choice[K]
	r  *gridCellRow[T]
	k  K
	el Element
}

func (c gridCell[T, K]) index() int       { return c.r.index() }
func (c gridCell[T, K]) selected() bool   { return c.ch.chosen(c.k) }
func (c gridCell[T, K]) focused() bool    { return c.ch.focused(c.k) }
func (c gridCell[T, K]) element() Element { return c.el }

// step is how the keys move through the cells, in two directions.
func (g *GridElement[T, K]) step(i int, k Key) int {
	n, cols := len(g.items), g.cols
	if i < 0 {
		switch k {
		case KeyUp, KeyDown, KeyLeft, KeyRight, KeyHome:
			return 0
		}
	}
	switch k {
	case KeyRight:
		return i + 1
	case KeyLeft:
		return i - 1
	case KeyDown:
		if i+cols >= n && i/cols < (n-1)/cols {
			return n - 1 // to the last item, in the last row
		}
		return i + cols
	case KeyUp:
		return i - cols
	case KeyHome:
		return 0
	case KeyEnd:
		return n - 1
	case KeyPageDown, KeyPageUp:
		if macKeys {
			return -1
		}
		page := max(1, int(g.v.h/(g.cellH+g.v.gap))) * cols
		if k == KeyPageUp {
			return max(i-page, 0)
		}
		return min(i+page, n-1)
	}
	return -1
}

// CellSize makes the cells at least minWidth wide, sharing the width
// left, and height high.
func (g *GridElement[T, K]) CellSize(minWidth, height float32) *GridElement[T, K] {
	g.minW, g.cellH = max(minWidth, 1), max(height, 1)
	g.v.fixed = g.cellH
	g.v.w = -1 // the columns are fitted again
	g.c.e.mark(g.id, dirtyLayout)
	return g
}

// Select lets the user choose an item, with a click or the arrow keys.
// sel holds its key, which the app may set too: a key no item has chooses
// none.
func (g *GridElement[T, K]) Select(sel *Signal[K]) *GridElement[T, K] {
	g.ch.sel, g.ch.appSel, g.ch.keyRow = sel, true, nil
	if g.ch.set == nil {
		g.ch.selector = NewSelector[K](sel)
	}
	// Choosing items, it takes the focus, for the keys; and assistive
	// technology sees a grid choosing its items.
	g.Focusable()
	g.c.e.x(g.id).states |= accessSelectable
	return g
}

// SelectMany lets the user choose several items, as a List's SelectMany
// does rows.
func (g *GridElement[T, K]) SelectMany(set *Set[K]) *GridElement[T, K] {
	g.ch.set, g.ch.selector = set, nil
	if g.ch.sel == nil {
		var zero K
		g.ch.sel = reactive.NewSignal(zero)
	}
	g.Focusable()
	g.c.e.x(g.id).states |= accessSelectable | accessMultiselectable
	return g
}

// MenuKeepsSelection leaves the items chosen as they are for a
// right-click, as a List's MenuKeepsSelection does.
func (g *GridElement[T, K]) MenuKeepsSelection() *GridElement[T, K] {
	g.ch.keepOnMenu = true
	return g
}

// OnActivate runs fn with an item double clicked, or chosen when Enter
// is pressed.
func (g *GridElement[T, K]) OnActivate(fn func(item T)) *GridElement[T, K] {
	g.activate = fn
	g.ch.activate = func(i int) { fn(g.items[i]) }
	return g
}

// ItemLabel names the items: assistive technology reads a cell's name,
// and typing the first letters of a name chooses its item.
func (g *GridElement[T, K]) ItemLabel(fn func(T) string) *GridElement[T, K] {
	g.label = fn
	g.ch.label = func(i int) string { return fn(g.items[i]) }
	return g
}

// ScrollTo scrolls the grid to show the item of index i, as a List's
// ScrollTo does a row, gliding there given an Animation.
func (g *GridElement[T, K]) ScrollTo(i int, align style.Alignment, a ...Animation) {
	if g.Valid() {
		g.v.glideTo(i/max(g.cols, 1), align, a)
	}
}

// Style sets the element's style, as Element.Style does.
func (g *GridElement[T, K]) Style(attrs ...style.Attr) *GridElement[T, K] {
	g.Element.Style(attrs...)
	return g
}

// Label names the element for assistive technology, as Element.Label
// does.
func (g *GridElement[T, K]) Label[V StringValue](v V) *GridElement[T, K] {
	g.Element.Label(v)
	return g
}
