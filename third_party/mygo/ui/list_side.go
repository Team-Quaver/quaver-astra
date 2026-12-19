package ui

import "github.com/egoist/mygo/style"

// sideScroll is how a virtual container whose rows are wider than its
// view (RowWidth) scrolls them sideways: by its own offset, as it scrolls
// down by its anchor, placing the rows in view again, rather than by the
// engine's offset of a scroll container, so that what goes with them (a
// table's frozen cells, its columns made only in view) follows as the
// rows are placed.
type sideScroll struct {
	// rowW is how wide the rows are at least, and sx how far they are
	// scrolled from their start: from their left, or right to left from
	// their right, which stays where it is as they widen.
	rowW, sx float32
	// pinned is how wide what stays at the start of the rows is as they
	// scroll (a table's frozen columns): what scrolls shows beside it.
	pinned float32
	// with are the elements going sideways with the rows (ScrollWith).
	with []Element
	// moved, when set, runs as the rows are placed scrolled sideways
	// elsewhere than when it last ran (told): a table places its header
	// again.
	moved func()
	told  float32
}

// room returns how far the rows of v scroll sideways.
func (s *sideScroll) room(w float32) float32 { return max(s.rowW-w, 0) }

// left returns how far the rows' left is left of the view's.
func (s *sideScroll) left(w float32, rtl bool) float32 {
	m := s.room(w)
	s.sx = max(min(s.sx, m), 0)
	if rtl {
		return m - s.sx
	}
	return s.sx
}

// by scrolls the rows of v by dx DIPs to the right (their content going
// left), and reports whether they moved.
func (s *sideScroll) by(v sideView, dx float32) bool {
	w, rtl := v.sideView()
	if rtl {
		dx = -dx
	}
	to := max(min(s.sx+dx, s.room(w)), 0)
	if to == s.sx {
		return false
	}
	s.sx = to
	v.sideMoved()
	return true
}

// sideView is the virtual container a sideScroll scrolls.
type sideView interface {
	// sideView returns the width of the view and whether it is laid out
	// right to left; sideMoved places the rows again where they scrolled.
	sideView() (w float32, rtl bool)
	sideMoved()
}

func (v *virtual[T, K]) sideView() (float32, bool) { return v.w, v.e.rtlAt(v.id) }

func (v *virtual[T, K]) sideMoved() {
	v.e.flashBars(v.id)
	v.e.mark(v.id, dirtyWindow|dirtyPaint|dirtyAccess)
}

func (s *sideScroll) scrollBy(v sideView, dx float32) bool { return s.by(v, dx) }

// follow moves the content of the elements going with the rows as far as
// the rows went: right to left, both are laid out from their right.
func (s *sideScroll) follow(e *engine, w float32, rtl bool) {
	shift := s.left(w, rtl)
	if rtl {
		shift -= s.room(w)
	}
	k := 0
	for _, el := range s.with {
		id := el.node()
		if id == 0 {
			continue
		}
		s.with[k] = el
		k++
		if x := e.x(id); x.scrollX != shift {
			x.scrollX = shift
			e.mark(id, dirtyPaint|dirtyAccess)
		}
	}
	clear(s.with[k:])
	s.with = s.with[:k]
	if s.moved != nil && s.told != s.sx {
		s.told = s.sx
		s.moved()
	}
}

// revealX scrolls the rows sideways as little as shows the part of them
// from x, w wide, in the container's box: past what stays pinned at their
// start, unless it is what stays there.
func (v *virtual[T, K]) revealX(x, w float32) { v.revealSide(x, w, true) }

// revealSide is revealX, of a part that may be pinned or not: one that
// scrolls under the pinned part is scrolled out from under it.
func (v *virtual[T, K]) revealSide(x, w float32, mayPin bool) {
	s := v.side
	if s == nil || s.room(v.w) == 0 {
		return
	}
	l, _, _, _ := v.e.style(v.id).edges()
	from, to := l, l+v.w
	if s.pinned > 0 {
		if v.e.rtlAt(v.id) {
			if mayPin && x >= to-s.pinned && x+w <= to {
				return
			}
			to -= s.pinned
		} else {
			if mayPin && x >= from && x+w <= from+s.pinned {
				return
			}
			from += s.pinned
		}
	}
	switch {
	case x < from:
		s.by(v, x-from)
	case x+w > to:
		s.by(v, min(x+w-to, x-from))
	}
}

// sideRevealer is a virtual container whose rows may scroll sideways,
// which revealX scrolls to show the part from x, w wide, in its box.
type sideRevealer interface{ revealX(x, w float32) }

// barX returns where the view is among the rows sideways, how wide they
// are and how wide the view, for the scroll bar; 0s when they do not
// scroll sideways.
func (v *virtual[T, K]) barX() (off, content, view float64) {
	s := v.side
	if s == nil || s.room(v.w) == 0 {
		return 0, 0, 0
	}
	return float64(s.left(v.w, v.e.rtlAt(v.id))), float64(s.rowW), float64(v.w)
}

// endReach calls a list's EndReached as the user's scrolling brings the
// rows in view near the end.
type endReach struct {
	fn   func(last int)
	near int
	// user says the user scrolled since the rows were last placed; called
	// that fn was called for the rows near the end, of rows rows.
	user   bool
	called bool
	rows   int
}

// noteUser notes that the user scrolled the container: the wheel, a
// finger, the keys, a drag.
func (v *virtual[T, K]) noteUser() {
	if v.end != nil {
		v.end.user = true
	}
}

// check calls fn, once the frame is done, when the user's scrolling
// brought the rows in view near the end: as they come there, and again
// once they left it or the rows changed in number.
func (r *endReach) check(e *engine, first, last, n int) {
	user := r.user
	r.user = false
	switch {
	case n == 0 || last < first || last < n-1-r.near:
		r.called = false
	case r.called && r.rows == n || !user:
		// Called for these rows already, or brought near by the app, a
		// resize or rows coming: the user scrolling there calls it.
	default:
		r.called, r.rows = true, n
		fn := r.fn
		e.schedule(0, func() { fn(last) })
	}
}

// RowWidth makes the rows at least w DIPs wide, as the columns of a table
// ask: where they are wider than the list, it scrolls sideways too (the
// wheel sideways, or with Shift), and where they are not they are as wide
// as it. A header above the rows goes with them through ScrollWith. Table
// does this for its columns.
//
//	head := ui.Row().Style(s.Overflow(s.Clip)).Children(titles)
//	ui.List(rows, Row.Key, row).RowWidth(600).ScrollWith(head)
func (l *ListElement[T, K]) RowWidth[V FloatValue](w V) *ListElement[T, K] {
	if l.v.side == nil {
		l.v.side = &sideScroll{}
	}
	bindFloat(w, func(w float64) {
		s := l.v.side
		if s.rowW == float32(w) {
			return
		}
		s.rowW = max(float32(w), 0)
		l.c.e.mark(l.id, dirtyWindow|dirtyPaint|dirtyAccess)
	})
	return l
}

// ScrollWith moves the content of el sideways as far as the list scrolls
// its rows (RowWidth), as a table's header goes with its rows. Give el
// Overflow Clip, so that what goes out of it does not show, and its
// content the width of the rows.
func (l *ListElement[T, K]) ScrollWith(el Element) *ListElement[T, K] {
	if l.v.side == nil {
		l.v.side = &sideScroll{}
	}
	l.v.side.with = append(l.v.side.with, el)
	l.c.e.mark(l.id, dirtyWindow)
	return l
}

// ScrollX returns how far the list scrolled its rows sideways from their
// start (RowWidth), in DIPs: from their left, or right to left from their
// right.
func (l *ListElement[T, K]) ScrollX() float32 {
	if l.v.side == nil {
		return 0
	}
	return l.v.side.sx
}

// EndReached runs fn once the user's scrolling (the wheel, a touchpad,
// the keys, a drag) brought the rows in view within NearEnd rows of the
// end, with the last row in view: load more rows there, off the main
// thread, and those loaded show as they come. It runs as the rows in view
// come near the end, not again while they stay there; once they left it,
// or the rows changed in number, as a page loaded, the user's next scroll
// near the end runs it again. Rows coming do not run it by themselves,
// nor do ScrollTo, ScrollBy, ScrollToEnd, the list showing first, being
// resized or rows sorted again: a list whose first page does not fill it
// cannot be scrolled, so load a first page taller than the list.
//
//	ui.List(app.chats, Chat.Key, chatRow).NearEnd(20).EndReached(func(last int) {
//		if !app.loading.Peek() {
//			app.loading.Set(true)
//			go app.loadPage()
//		}
//	})
func (l *ListElement[T, K]) EndReached(fn func(last int)) *ListElement[T, K] {
	if l.v.end == nil {
		l.v.end = &endReach{}
	}
	l.v.end.fn = fn
	return l
}

// NearEnd is how many rows before the last count as near the end for
// EndReached: 0, the default, for the last row alone.
func (l *ListElement[T, K]) NearEnd(n int) *ListElement[T, K] {
	if l.v.end == nil {
		l.v.end = &endReach{fn: func(int) {}}
	}
	l.v.end.near = max(n, 0)
	return l
}

// KeepAccent shows the chosen rows in the accent while neither the list
// nor anything in it has the keyboard focus too. Without it they show
// there in the theme's SurfacePressed, a gray, with the text's own color,
// as AppKit's tables do, so that of two lists the one the keys move
// stands out. Set it for a list whose keys another control takes, as the
// results under a launcher's search field. A list with a SelectionColor
// keeps it with or without the focus.
func (l *ListElement[T, K]) KeepAccent() *ListElement[T, K] {
	l.keep = true
	l.focus.Set(true)
	return l
}

// KeepFocus has the list choose its rows without taking the keyboard
// focus, for a list whose keys another control takes, as the options of a
// combo box or a command palette under its field, which moves the choice
// (Select's signal) with its own keys: a press on a row, or between the
// rows, leaves the focus where it is, and neither the list nor its rows
// take the focus, by Tab or for assistive technology, which reads them as
// a list choosing its rows. The rows chosen show in the accent, as
// KeepAccent's.
func (l *ListElement[T, K]) KeepFocus() *ListElement[T, K] {
	l.Element.KeepFocus()
	l.Element.TabStop(false)
	l.c.e.n(l.id).flags &^= flagFocusable
	return l.KeepAccent()
}

// SelectionColor fills the rows chosen with c in place of the accent, as
// a quiet gray in a file tree beside an editor, where the accent would be
// loud: with or without the focus, and in a window not drawn as active,
// where the accent fades. Their text keeps the theme's Text, unless
// SelectionTextColor says otherwise. Set it before the list shows.
func (l *ListElement[T, K]) SelectionColor(c style.Color) *ListElement[T, K] {
	l.selBg = c
	l.setRowStyle(l.rowStyle)
	return l
}

// SelectionTextColor colors the text of the rows chosen with c in place
// of the accent's text color: on the SelectionColor, or on the accent
// while the list has the focus, not on the gray of a list without it.
// Set it before the list shows.
func (l *ListElement[T, K]) SelectionTextColor(c style.Color) *ListElement[T, K] {
	l.selText = c
	l.setRowStyle(l.rowStyle)
	return l
}

// selectionStyles returns the styles chosen rows add over theirs, without
// the focus and with it: the accent, or the list's SelectionColor and
// SelectionTextColor.
func selectionStyles(bg, fg style.Color) (dim, focus style.Attr) {
	dim, focus = chosenDim.get(), chosenFocus.get()
	switch {
	case bg.IsSet():
		if !fg.IsSet() {
			fg = style.Palette.Text
		}
		dim = style.Of(style.Background(bg), style.TextColor(fg))
		focus = dim
	case fg.IsSet():
		focus = style.Of(style.Background(style.Palette.Accent), style.TextColor(fg))
	}
	return dim, focus
}
