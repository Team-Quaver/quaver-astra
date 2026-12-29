package ui

import (
	"time"

	"github.com/egoist/mygo/internal/reactive"
)

// dragSel is a drag over a list's rows choosing them (DragSelect): from
// the row pressed, with add when Cmd was held as it began, which then
// keeps the rows chosen before; on once the pointer went a few DIPs.
type dragSel struct {
	on, pressed, add, extend bool
	from                     int
	at                       Point
	cancel                   func()
}

// dragAcross is what a drag choosing a table's cells (CellSelect) does
// sideways: to chooses the columns to the window's x, area returns the
// part of the rows that scrolls sideways, in the window, and
// chosen/commit/clear keep a held press's columns in step with the rows.
type dragAcross struct {
	to     func(x float32)
	area   func() (x, w float32)
	chosen func(rowChosen bool, p Point) bool
	commit func()
	clear  func()
}

// dragScrollEdge is how near an edge of a scrolling element the pointer
// dragging in it scrolls it, faster nearer and past.
const dragScrollEdge = 32

// dragScrollSpeed returns how far a frame scrolls an element whose size
// the pointer is at, on its axis, dragging: back near its start, on near
// its end, faster nearer and past them.
func dragScrollSpeed(at, size float32) float32 {
	// In an element shorter than both edges, each takes its half.
	edge := min(dragScrollEdge, max(size, 0)/2)
	switch {
	case at < edge:
		return -min(edge-at, 2*dragScrollEdge) / 2
	case at > size-edge:
		return min(at-(size-edge), 2*dragScrollEdge) / 2
	}
	return 0
}

// DragSelect lets a drag over the rows choose them, in a list choosing
// several (SelectMany), as Finder's lists: those from the row pressed to
// the one under the pointer, as a Shift-click on it would, and with Cmd
// (Ctrl on Linux and Windows) held as the press began, those besides the
// rows chosen. Rows the drag leaves are no longer chosen by it. Held near
// the list's top or bottom, or past them, the drag scrolls the list.
func (l *ListElement[T, K]) DragSelect() *ListElement[T, K] {
	l.drag = &dragSel{}
	return l
}

// DragSelecting reports whether a drag choosing rows (DragSelect) goes
// on: an app can put off work following the choice until it ends.
func (l *ListElement[T, K]) DragSelecting() bool { return l.drag != nil && l.drag.on }

// dragPointer follows the pointer pressing row i for DragSelect.
func (l *ListElement[T, K]) dragPointer(i int, ev PointerEvent) {
	d := l.drag
	switch ev.Kind {
	case PointerPress:
		l.endDrag()
		if l.v.header != nil && l.v.header(i) {
			return
		}
		d.pressed, d.from, d.at = true, i, ev.Window
		d.add, d.extend = ev.Mods&Cmd != 0, ev.Mods&Shift != 0
	case PointerMove:
		if !d.pressed {
			return
		}
		if !d.on {
			if dx, dy := ev.Window.X-d.at.X, ev.Window.Y-d.at.Y; dx*dx+dy*dy < dragSlop*dragSlop {
				return
			}
			d.on = true
			if l.held {
				// The press on a row chosen waited for the release: the
				// drag goes from it, alone.
				l.held = false
				reactive.Batch(func() {
					l.ch.choose(d.from)
					if l.across != nil && l.across.commit != nil {
						l.across.commit()
					}
				})
			}
			if !d.extend {
				// The press chose the row, or toggled it with Cmd: the
				// drag goes from it, chosen.
				if d.add && l.ch.set.Set(l.ch.key(d.from), true) {
					l.ch.dirty = true
				}
				l.ch.setPivot(d.from)
			}
		}
		d.at = ev.Window
		l.dragTo(ev.Window.Y)
		l.dragScroll()
	case PointerRelease, PointerCancel:
		l.endDrag()
	}
}

// endDrag ends a drag choosing rows.
func (l *ListElement[T, K]) endDrag() {
	d := l.drag
	if d.cancel != nil {
		d.cancel()
	}
	d.on, d.pressed, d.cancel = false, false, nil
}

// dragTo chooses the rows from the pivot to the one at the window's y, in
// place of those the drag chose before.
func (l *ListElement[T, K]) dragTo(y float32) {
	// Where the rows are laid out, under the poses of the list and those
	// around it.
	y = l.c.e.unpose(l.id, Point{l.drag.at.X, y}).Y
	to := l.rowAt(y)
	if to < 0 || l.v.header != nil && l.v.header(to) {
		return
	}
	ch := l.ch
	n, s, p := ch.count(), ch.set, ch.pivotAt()
	if p < 0 || p >= n {
		return
	}
	lo, hi := min(p, to), max(p, to)
	reactive.Batch(func() {
		last := max(0, min(p+ch.span, n-1))
		for j := min(p, last); j <= max(p, last); j++ {
			if (j < lo || j > hi) && s.Set(ch.key(j), false) {
				ch.dirty = true
			}
		}
		for j := lo; j <= hi; j++ {
			if (l.v.header == nil || !l.v.header(j)) && s.Set(ch.key(j), true) {
				ch.dirty = true
			}
		}
	})
	ch.span = to - p
	ch.lead(to, false)
}

// rowAt returns the row placed at the window's y, the first or last of
// those placed when y is above or below them, or -1 for none.
func (l *ListElement[T, K]) rowAt(y float32) int {
	e := l.c.e
	first, last := -1, -1
	var fy, ly float32
	for _, r := range l.v.rows {
		if r.pass != l.v.pass {
			continue
		}
		b := e.absRect(r.node)
		if y >= b.Y && y < b.Y+b.H {
			return r.i
		}
		if first < 0 || b.Y < fy {
			first, fy = r.i, b.Y
		}
		if last < 0 || b.Y+b.H > ly {
			last, ly = r.i, b.Y+b.H
		}
	}
	switch {
	case first < 0:
		return -1
	case y < fy:
		return first
	case y >= ly:
		return last
	}
	return -1
}

// dragScroll scrolls the list while the pointer dragging is near its top
// or bottom, or past them, a step a frame, choosing the rows coming.
func (l *ListElement[T, K]) dragScroll() {
	d := l.drag
	if !d.on || d.cancel != nil {
		return
	}
	// The edges are those its scroll bars keep clear of (ScrollbarInsets),
	// as a bar floating over its end.
	e := l.c.e
	b := l.Bounds()
	top, h := b.Y, b.H
	if x := e.ext[l.id]; x != nil && x.scroll.bars != nil {
		in := x.scroll.bars.inset.Physical(e.rtlAt(l.id))
		top, h = top+in.Top, h-in.Top-in.Bottom
	}
	dy := dragScrollSpeed(d.at.Y-top, h)
	moved := dy != 0 && l.v.scrollBy(float64(dy))
	if a := l.across; a != nil && l.v.side != nil {
		// Choosing cells, near the sides of the columns that scroll
		// sideways, or past them, it scrolls them.
		x, w := a.area()
		if dx := dragScrollSpeed(d.at.X-x, w); dx != 0 && l.v.side.scrollBy(l.v, dx) {
			moved = true
		}
	}
	if !moved {
		return
	}
	l.v.noteUser()
	d.cancel = e.schedule(16*time.Millisecond, func() {
		d.cancel = nil
		if !l.Valid() || !d.on {
			return
		}
		// The frame since placed the rows where it scrolled: those under
		// the pointer now are chosen.
		l.dragTo(d.at.Y)
		if l.across != nil {
			l.across.to(d.at.X)
		}
		l.dragScroll()
	})
}
