package ui

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
)

// Reorder lets the user drag rows to another place in the list: the rows
// chosen, when the row dragged is one of them, else that row. move gets
// their indexes, in order, and the index of the row they go before, the
// number of items for the end; move the items there. As they are dragged,
// a copy of the row follows the pointer, a line shows where they would
// go, and the list scrolls while the pointer is near its top or bottom.
// Let go above or below the list, they go to its first or last place;
// let go past the window's edge, they go to a row's OnDragMissed when it
// has one, as to tear them out into a window of their own. Dropped where
// they are, nothing moves. With MoveAnimation, the rows
// glide to their new places. The items may change meanwhile: the rows
// dragged that are still there move, from where they are by then.
//
// A press on a row chosen among several chooses it alone as it is
// released, not pressed, so that dragging the rows chosen keeps them.
// Reorder takes the rows' Drag; a row's OnDragging, as to dim it while it
// is dragged, follows it. Set it before the list shows.
//
//	ui.List(app.tasks, Task.ID, row).Reorder(func(rows []int, to int) {
//		app.tasks.Set(ui.MoveItems(app.tasks.Get(), rows, to))
//	})
func (l *ListElement[T, K]) Reorder(move func(rows []int, to int)) *ListElement[T, K] {
	if !l.Valid() {
		return l
	}
	if l.out != nil {
		panic("ui: a list cannot both Reorder and DragRows")
	}
	l.reorder = move
	e := l.c.e
	t := l.dropTarget()
	t.values = append(t.values, valueTaker{
		takes: func(v any) bool { d, ok := v.(*rowDrag); return ok && d.list == l.id },
		drop: func(v any, at Point) {
			d := v.(*rowDrag)
			rows, to := d.rows(), l.dropAt(at)
			if len(rows) == 0 || len(rows) == 1 && (to == rows[0] || to == rows[0]+1) {
				return
			}
			move(rows, to)
		},
	})
	e.drops().formatsDirty = true
	return l
}

// MoveItems returns items with those at the indexes of rows, in order,
// moved before the item at index to, or to the end for len(items): what
// a list's Reorder does. It makes a new slice.
func MoveItems[T any](items []T, rows []int, to int) []T {
	moved := make([]T, 0, len(rows))
	taken := make(map[int]bool, len(rows))
	for _, r := range rows {
		moved = append(moved, items[r])
		taken[r] = true
	}
	out := make([]T, 0, len(items))
	at := -1
	for i, it := range items {
		if i == to {
			at = len(out)
		}
		if !taken[i] {
			out = append(out, it)
		}
	}
	if at < 0 {
		at = len(out)
	}
	out = append(out[:at], append(moved, out[at:]...)...)
	return out
}

// reorderRow makes row r drag the rows to reorder.
func (l *ListElement[T, K]) reorderRow(r *vrow[T, K]) {
	r.element().DragFrom(func() any {
		rows := l.dragged(r)
		if rows == nil {
			return nil
		}
		return &rowDrag{e: l.c.e, list: l.id, gen: l.gen, n: len(rows), rows: l.ch.follow(rows), at: l.dropAt, line: l.lineAt, scroll: l.v.scrollBy, user: l.v.noteUser}
	})
}

// dragged returns the rows a drag from row r moves: those chosen when it
// is one of them, else r, and none when its item is gone.
func (l *ListElement[T, K]) dragged(r *vrow[T, K]) []int {
	i, ok := l.v.current(r)
	if !ok {
		return nil
	}
	set := l.ch.set
	if set == nil || !set.PeekHas(l.ch.key(i)) {
		return []int{i}
	}
	var rows []int
	for j := range l.items {
		if set.PeekHas(l.ch.key(j)) {
			rows = append(rows, j)
		}
	}
	return rows
}

// dropAt returns the index of the row before which rows dropped at p, in
// the window, go: the first whose middle is below p, the number of items
// past the last.
func (l *ListElement[T, K]) dropAt(p Point) int {
	v := l.v
	if v.n == 0 {
		return 0
	}
	y := l.contentY(v.e.unpose(v.id, p).Y)
	i := v.rowAt(y)
	if y >= v.top(i)+v.height(i)/2 {
		i++
	}
	return i
}

// contentY returns where y, in the window as the list is laid out, is in
// the list's content.
func (l *ListElement[T, K]) contentY(y float32) float64 {
	v := l.v
	_, t, _, _ := v.e.style(v.id).edges()
	r := v.e.absRect(v.id)
	return float64(y-r.Y-t) + v.top(v.anchor) + v.off
}

// lineAt returns the line that shows where rows dropped at p, in the
// window, go, and the list's box, which it is clipped to, both as the list
// is laid out.
func (l *ListElement[T, K]) lineAt(p Point) (line, box Rect) {
	v := l.v
	e := v.e
	box = e.absRect(v.id)
	le, t, ri, _ := e.style(v.id).edges()
	to := l.dropAt(p)
	var y float64
	switch {
	case v.n == 0:
	case to < v.n:
		y = v.top(to) - float64(v.gap)/2
	default:
		y = v.top(v.n-1) + v.height(v.n-1) + float64(v.gap)/2
	}
	y += float64(box.Y+t) - v.top(v.anchor) - v.off
	return Rect{box.X + le, float32(y) - 1, box.W - le - ri, 2}, box
}

// rowDrag is rows of a list dragged to another place in it (Reorder).
type rowDrag struct {
	e    *engine
	list nodeID
	gen  uint32
	// n is how many rows are dragged, and rows returns their indexes now.
	n    int
	rows func() []int
	at   func(Point) int
	line func(Point) (Rect, Rect)
	// scroll scrolls the list; p is where the pointer is, speed how fast
	// the list scrolls near an edge, and stop stops it.
	scroll func(float64) bool
	user   func()
	p      Point
	speed  float32
	stop   func()
}

// reorderEdge is how near the list's top or bottom the pointer scrolls
// it, and reorderSpeed how far it scrolls in a frame at its edge.
const (
	reorderEdge  = 24
	reorderSpeed = 12
)

func (d *rowDrag) dragMove(p Point) {
	d.p = p
	e := d.e
	d.speed = 0
	if dr := e.madeDrops(); dr != nil && dr.valueOver == d.list && e.alive(d.list, d.gen) {
		r := e.absRect(d.list)
		if b := e.ext[d.list].scroll.bars; b != nil {
			// The edges are those of the part not under the bars the
			// scroll bars keep clear of (ScrollbarInsets).
			r.Y += b.inset.Top
			r.H -= b.inset.Top + b.inset.Bottom
		}
		p := e.unpose(d.list, p)
		switch {
		case p.Y < r.Y+reorderEdge:
			d.speed = -reorderSpeed * min((r.Y+reorderEdge-p.Y)/reorderEdge, 1)
		case p.Y > r.Y+r.H-reorderEdge:
			d.speed = reorderSpeed * min((p.Y-(r.Y+r.H-reorderEdge))/reorderEdge, 1)
		}
	}
	if d.speed == 0 {
		if d.stop != nil {
			d.stop()
			d.stop = nil
		}
	} else if d.stop == nil {
		d.step()
	}
}

// step scrolls the list a frame's way while the pointer is near its edge.
func (d *rowDrag) step() {
	d.stop = nil
	if d.speed == 0 || d.e.closed || !d.e.alive(d.list, d.gen) {
		return
	}
	if !d.scroll(float64(d.speed)) {
		return
	}
	if d.user != nil {
		d.user()
	}
	d.stop = d.e.schedule(16*time.Millisecond, d.step)
}

// keeps keeps the list the rows' target off it, above or below it or over
// a bar covering its end, while the pointer is between its sides.
func (d *rowDrag) keeps(p Point) nodeID {
	if !d.e.alive(d.list, d.gen) {
		return 0
	}
	p = d.e.unpose(d.list, p)
	if r := d.e.absRect(d.list); p.X >= r.X && p.X < r.X+r.W {
		return d.list
	}
	return 0
}

// scrollsItself says the list scrolls itself as the rows near its edges.
func (d *rowDrag) scrollsItself(id nodeID) bool { return id == d.list }

// paintDragCount paints a badge counting n things dragged, beside the
// pointer at at, or on the corner of corner, a label of them.
func paintDragCount(p *Painter, at Point, n int, corner *Rect) {
	if n <= 1 {
		return
	}
	l := p.ShapeText(strconv.Itoa(n), style.Of(style.FontSize(11), style.FontWeight(style.Semibold)), 0)
	const h = 18
	w := max(l.Width+10, h)
	r := Rect{at.X + 10, at.Y - h - 4, w, h}
	if corner != nil {
		r.X, r.Y = max(corner.X+corner.W-w/2-2, 0), max(corner.Y-h/2, 0)
	}
	p.Fill(r, style.Palette.Accent, h/2)
	p.Text(l, r.X+(w-l.Width)/2, r.Y+(h-l.Height)/2, style.Palette.AccentText)
}

func (d *rowDrag) dragPaint(p *Painter) {
	// A badge counts the rows dragged.
	paintDragCount(p, d.p, d.n, nil)
	dr := d.e.madeDrops()
	if dr == nil || dr.valueOver != d.list || !d.e.alive(d.list, d.gen) {
		return
	}
	line, box := d.line(d.p)
	dot := d.e.posedRect(d.list, Rect{line.X, line.Y - 3, 8, 8})
	line, box = d.e.posedRect(d.list, line), d.e.posedRect(d.list, box)
	p.clip = box
	p.Clip(box, 0, func() {
		p.Fill(line, style.Palette.Accent, 1)
		p.Fill(dot, style.Palette.Accent, min(dot.W, dot.H)/2)
	})
}

func (d *rowDrag) dragEnd() {
	d.speed = 0
	if d.stop != nil {
		d.stop()
		d.stop = nil
	}
}
