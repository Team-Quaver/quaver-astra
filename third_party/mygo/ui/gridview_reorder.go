package ui

import "github.com/egoist/mygo/style"

// Reorder lets the user drag items to another place in the grid: the
// items chosen, when the item dragged is one of them, else that item.
// move gets their indexes, in order, and the index of the item they go
// before, the number of items for the end; move the items there
// (MoveItems). As they are dragged, a copy of the cell follows the
// pointer, a line beside a cell shows where they would go, and the grid
// scrolls while the pointer is near its top or bottom. Dropped where they
// are, nothing moves. The grid's items may change meanwhile: those
// dragged that are still there move, from where they are by then.
//
// A press on an item chosen among several chooses it alone as it is
// released, not pressed, so that dragging the items chosen keeps them.
// Set it before the grid shows.
//
//	ui.GridView(app.photos, Photo.Key, photoCell).Reorder(func(items []int, to int) {
//		app.photos.Set(ui.MoveItems(app.photos.Peek(), items, to))
//	})
func (g *GridElement[T, K]) Reorder(move func(items []int, to int)) *GridElement[T, K] {
	if !g.Valid() {
		return g
	}
	g.reorder = move
	e := g.c.e
	t := g.dropTarget()
	t.values = append(t.values, valueTaker{
		takes: func(v any) bool { d, ok := v.(*itemDrag); return ok && d.grid == g.id },
		drop: func(v any, at Point) {
			d := v.(*itemDrag)
			items := d.items()
			to, _, _ := g.dropAt(at)
			if len(items) == 0 || len(items) == 1 && (to == items[0] || to == items[0]+1) {
				return
			}
			move(items, to)
		},
	})
	e.drops().formatsDirty = true
	return g
}

// itemDrag returns what a drag from item i drags.
func (g *GridElement[T, K]) itemDrag(i int) any {
	items := []int{i}
	if set := g.ch.set; set != nil && set.PeekHas(g.key(g.items[i])) {
		items = items[:0]
		for j, it := range g.items {
			if set.PeekHas(g.key(it)) {
				items = append(items, j)
			}
		}
	}
	return &itemDrag{e: g.c.e, grid: g.id, n: len(items), items: g.ch.follow(items), line: g.lineAt}
}

// geometry returns the grid's view in the window, the content box's left
// and top inside it, the width of a cell and the gap between a row's cells.
func (g *GridElement[T, K]) geometry() (box Rect, l, t, cellW, gap float32) {
	e := g.c.e
	box = e.absRect(g.id)
	l, t, _, _ = e.style(g.id).edges()
	gap = g.gap
	cols := float32(max(g.cols, 1))
	cellW = max((g.v.w-gap*(cols-1))/cols, 0)
	return
}

// dropAt returns the index of the item before which items dropped at p,
// in the window, go, the item the line showing it goes beside, and on
// which side: the cell under the pointer, or the nearest in its row, and
// past the last below the cells.
func (g *GridElement[T, K]) dropAt(p Point) (to, at int, after bool) {
	n := len(g.items)
	if n == 0 {
		return 0, -1, false
	}
	v := g.v
	p = v.e.unpose(g.id, p)
	box, l, t, cellW, gap := g.geometry()
	y := float64(p.Y-box.Y-t) + v.top(v.anchor) + v.off
	if y >= v.total() {
		return n, n - 1, true
	}
	row := v.rowAt(max(y, 0))
	x := p.X - box.X - l
	rtl := g.c.e.rtlAt(g.id)
	if rtl {
		x = v.w - x
	}
	col := max(min(int(x/(cellW+gap)), g.cols-1), 0)
	i := min(row*g.cols+col, n-1)
	mid := float32(i-row*g.cols)*(cellW+gap) + cellW/2
	if x >= mid {
		return i + 1, i, true
	}
	return i, i, false
}

// lineAt returns the line that shows where items dropped at p, in the
// window, go, and the grid's box, which it is clipped to, both as the grid
// is laid out.
func (g *GridElement[T, K]) lineAt(p Point) (line, box Rect) {
	_, at, after := g.dropAt(p)
	box, l, t, cellW, gap := g.geometry()
	if at < 0 {
		return Rect{}, box
	}
	v := g.v
	row, col := at/g.cols, at%g.cols
	x := float32(col)*(cellW+gap) - gap/2
	if after {
		x += cellW + gap
	}
	if g.c.e.rtlAt(g.id) {
		x = v.w - x
	}
	y := float32(v.top(row)-v.top(v.anchor)-v.off) + box.Y + t
	return Rect{box.X + l + x - 1, y + 4, 2, max(g.cellH-8, 2)}, box
}

// itemDrag is items of a grid dragged to another place in it (Reorder).
type itemDrag struct {
	e    *engine
	grid nodeID
	// n is how many items are dragged, and items returns their indexes now.
	n     int
	items func() []int
	line  func(Point) (Rect, Rect)
	p     Point
}

func (d *itemDrag) dragMove(p Point) { d.p = p }
func (d *itemDrag) dragEnd()         {}

func (d *itemDrag) dragPaint(p *Painter) {
	// A badge counts the items dragged.
	paintDragCount(p, d.p, d.n, nil)
	dr := d.e.madeDrops()
	if dr == nil || dr.valueOver != d.grid {
		return
	}
	line, box := d.line(d.p)
	if line.W == 0 {
		return
	}
	line, box = d.e.posedRect(d.grid, line), d.e.posedRect(d.grid, box)
	p.Clip(box, 0, func() { p.Fill(line, style.Palette.Accent, 1) })
}
