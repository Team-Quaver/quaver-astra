package ui

import "github.com/egoist/mygo/style"

// Reorder lets the user drag the tabs to other places in the list: move
// gets the index of the tab dragged and that of the tab it goes before,
// the number of tabs for the end; move its item there, as MoveItems does.
// As a tab is dragged, a copy of it follows the pointer, and a line beside
// a tab shows where it would go. The tab dragged is chosen as it drops, as
// the systems' tab bars choose a tab as it is pressed, and selected
// follows the tab chosen. Make the tabs with a For, which moves each with
// its item:
//
//	tabs := ui.TabsBase(app.tab)
//	tabs.Reorder(func(from, to int) {
//		app.files.Set(ui.MoveItems(app.files.Peek(), []int{from}, to))
//	})
//	tabs.List.Children(func() {
//		ui.For(app.files, File.Path, func(f File) {
//			tabs.Tab().Label(f.Name).Children(func() { ui.Text(f.Name) })
//		})
//	})
//
// Reorder takes the tabs' Drag; a tab's OnDragging, as to dim it while it
// is dragged, follows it. Only the list's own tabs drop on it: a value of
// the app's dropped on List is its OnDrop's, and a tab let go elsewhere, as
// past the window's edge to tear it out into a window of its own, tells
// its OnDragMissed. A disabled tab stays where it is; one disabled as it
// is dragged moves, but is not chosen.
func (t *TabsParts) Reorder(move func(from, to int)) {
	cb := t.cb
	if cb.row.node() == 0 {
		return
	}
	cb.reorder = move
	if cb.made != nil || move == nil {
		// The tabs drag already, or nothing moves them.
		return
	}
	drags := func(tab Element) {
		tab.DragFrom(func() any {
			if cb.reorder == nil {
				return nil
			}
			return &tabDrag{cb: cb, tab: tab}
		})
	}
	for _, tab := range cb.items {
		drags(tab)
	}
	cb.made = drags
	rec := cb.row.dropTarget()
	rec.values = append(rec.values, valueTaker{
		takes: func(v any) bool { d, ok := v.(*tabDrag); return ok && d.cb == cb },
		drop:  func(v any, at Point) { cb.dropped(v.(*tabDrag), at) },
	})
	cb.c.e.drops().formatsDirty = true
}

// tabDrag is a tab dragged to another place in its list (Reorder): p is
// where the pointer has it.
type tabDrag struct {
	cb  *choiceBase
	tab Element
	p   Point
}

func (d *tabDrag) dragMove(p Point) { d.p = p }
func (d *tabDrag) dragEnd()         {}

// dragPaint paints the line showing where the tab would go, while it is
// over its list.
func (d *tabDrag) dragPaint(p *Painter) {
	cb := d.cb
	e := cb.c.e
	dr := e.madeDrops()
	if dr == nil || cb.row.node() == 0 || dr.valueOver != cb.row.id {
		return
	}
	_, at, after, ok := cb.dropAt(d.p)
	if !ok {
		return
	}
	// Beside the tab, past half the gap.
	row, back := cb.axis()
	gap, _ := e.style(cb.row.id).flexGaps(row)
	line := Rect{at.X + 4, at.Y - gap/2 - 1, max(at.W-8, 2), 2}
	if row {
		line = Rect{at.X - gap/2 - 1, at.Y + 4, 2, max(at.H-8, 2)}
	}
	if after != back {
		if row {
			line.X += at.W + gap
		} else {
			line.Y += at.H + gap
		}
	}
	// Past the list's ends, but not out of the view of one that scrolls.
	clip := e.clipOf(cb.row.id)
	if st := e.style(cb.row.id); st.clips() {
		clip = clip.Intersect(st.clipTo(e.absRect(cb.row.id)))
	}
	line, clip = e.posedRect(cb.row.id, line), e.posedRect(cb.row.id, clip)
	p.Clip(clip, 0, func() { p.Fill(line, style.Palette.Accent, 1) })
}

// shownTabs calls fn with the tabs laid out and their boxes in the
// window, in order, until it returns false.
func (cb *choiceBase) shownTabs(fn func(i int, r Rect) bool) {
	e := cb.c.e
	cb.sort()
	for i, tab := range cb.items {
		if !e.shown(tab.id) {
			continue
		}
		if r := e.absRect(tab.id); (r.W > 0 || r.H > 0) && !fn(i, r) {
			return
		}
	}
}

// axis tells whether the tabs go across, as they are laid out, rather
// than down, and whether backwards, as right to left: from their first
// two, or for one from the list's direction.
func (cb *choiceBase) axis() (row, back bool) {
	e := cb.c.e
	var a Rect
	n := 0
	cb.shownTabs(func(_ int, r Rect) bool {
		n++
		if n == 1 {
			a = r
			return true
		}
		dx, dy := r.Center().X-a.Center().X, r.Center().Y-a.Center().Y
		if dx*dx >= dy*dy {
			row, back = true, dx < 0
		} else {
			row, back = false, dy < 0
		}
		return false
	})
	if n < 2 {
		s := e.style(cb.row.id)
		row, back = s.Direction == style.Horizontal, s.Reverse
		if row && e.rtlAt(cb.row.id) {
			back = !back
		}
	}
	return row, back
}

// dropAt returns the index of the tab before which a tab dropped at p,
// in the window, goes, the number of tabs for the end: the first whose
// middle is past p, along the list. at is that tab's box, or the last's
// for the end, which the line showing it goes after; ok is false with no
// tab laid out.
func (cb *choiceBase) dropAt(p Point) (to int, at Rect, after, ok bool) {
	row, back := cb.axis()
	p = cb.c.e.unpose(cb.row.id, p)
	to, after = len(cb.items), true
	cb.shownTabs(func(i int, r Rect) bool {
		pos, mid := p.Y, r.Y+r.H/2
		if row {
			pos, mid = p.X, r.X+r.W/2
		}
		at, ok = r, true
		if (pos < mid) != back {
			to, after = i, false
			return false
		}
		return true
	})
	return to, at, after, ok
}

// dropped moves the tab d before the tab its drop at p names, and chooses
// it. A tab disabled as it was dragged is not chosen: the one chosen
// stays chosen, at its place after the move.
func (cb *choiceBase) dropped(d *tabDrag, p Point) {
	if cb.reorder == nil || d.tab.node() == 0 {
		return
	}
	e := cb.c.e
	from := cb.index(d.tab.id)
	if from < 0 {
		return
	}
	to, _, _, _ := cb.dropAt(p)
	chosen, at := cb.selected.Peek(), from
	if to != from && to != from+1 {
		cb.reorder(from, to)
		at = to
		if to > from {
			at--
		}
	}
	switch {
	case e.n(d.tab.id).flags&flagDisabled == 0:
		cb.selected.Set(at)
		if chosen != from {
			// Another tab is chosen, the one dragged, be it at the index
			// of the one that was.
			e.userChanged(cb.row.id)
		}
	case chosen == from:
		cb.selected.Set(at)
	case from < chosen && chosen <= at:
		cb.selected.Set(chosen - 1)
	case at <= chosen && chosen < from:
		cb.selected.Set(chosen + 1)
	}
}

// OnClose lets the user close the tabs: close gets the index of the tab
// to close; take its item away. Delete, or Backspace, on the tab with the
// focus closes it, as WAI-ARIA's tabs do, and so does a click on its
// CloseButton. selected follows the tab chosen; when it is the one
// closed, the tab after it is chosen, or the one before it for the last,
// as the systems' tab bars do, and takes the focus the closed one had.
// Make the tabs with a For, which keeps the others as one goes:
//
//	tabs.OnClose(func(i int) {
//		app.files.Set(slices.Delete(slices.Clone(app.files.Peek()), i, i+1))
//	})
func (t *TabsParts) OnClose(close func(i int)) {
	cb := t.cb
	cb.closeAt = nil
	if close == nil {
		return
	}
	cb.closeAt = func(i int, keys bool) {
		cb.sort()
		n := len(cb.items)
		if i < 0 || i >= n {
			return
		}
		e := cb.c.e
		s := cb.selected.Peek()
		// The tab chosen once this one is closed, which takes the focus
		// it had.
		var next Element
		chosen := s
		switch {
		case i < s:
			chosen = s - 1
			if s < n {
				next = cb.items[s]
			}
		case i > s:
			if s >= 0 {
				next = cb.items[s]
			}
		case i < n-1:
			next = cb.items[i+1]
		case i > 0:
			chosen, next = i-1, cb.items[i-1]
		}
		focused := e.focused != 0 && e.within(e.focused, cb.items[i].id)
		keys = keys || e.focusVisible
		close(i)
		cb.selected.Set(chosen)
		if i == s {
			e.userChanged(cb.row.id)
		}
		if focused && next.node() != 0 {
			e.setFocus(next.id, keys)
		}
	}
}

// CloseButton makes a button without a look that closes the tab it is
// made in, as OnClose says: give it children, as an ×. A click on it
// neither chooses the tab nor takes the focus, which goes to the tab
// chosen next when the one closed had it. It is no stop of Tab, and
// assistive technology does not read it, to which what is inside a tab
// is the tab's name: Delete on the tab closes it.
func (t *TabsParts) CloseButton() Element {
	cb := t.cb
	c := here()
	e := c.e
	// The tab it is in.
	tab := nodeID(0)
	for p := c.parent; p != 0 && p != cb.row.id && tab == 0; p = e.n(p).parent {
		for _, it := range cb.items {
			if it.id == p {
				tab = p
			}
		}
	}
	b := c.add(kindBox).baseStyle(centeredRow.get()).Role(RoleButton).AccessHidden(true)
	e.x(b.id).keepFocus = true
	return b.OnClick(func() {
		if i := cb.index(tab); i >= 0 && cb.closeAt != nil {
			cb.closeAt(i, false)
		}
	})
}
