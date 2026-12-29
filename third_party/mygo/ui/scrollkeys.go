package ui

import "github.com/egoist/mygo/internal/platform"

// Scrolling by the keyboard, as browsers scroll pages: the arrows by a
// line, Page Up, Page Down and Space by a page, Home and End to the ends.

// keyLine is how far an arrow key scrolls, as a notch of the wheel does.
const keyLine = 40

// scrollKeyDelta returns how far k scrolls a container: by dx, dy, by
// page views (1 down, -1 up), or to its top (end -1) or bottom (end 1).
// ok is false for a key that does not scroll.
func scrollKeyDelta(k KeyEvent) (dx, dy, page float32, end int, ok bool) {
	mods, key := k.Mods, k.Key
	switch {
	case mods == 0 && key == KeyDown:
		dy = keyLine
	case mods == 0 && key == KeyUp:
		dy = -keyLine
	case mods == 0 && key == KeyRight:
		dx = keyLine
	case mods == 0 && key == KeyLeft:
		dx = -keyLine
	case mods == 0 && (key == KeyPageDown || key == KeySpace):
		page = 1
	case mods == 0 && key == KeyPageUp, mods == Shift && key == KeySpace:
		page = -1
	case (mods == 0 || mods == Cmd) && key == KeyHome, mods == Cmd && key == KeyUp && platform.MacKeys:
		end = -1
	case (mods == 0 || mods == Cmd) && key == KeyEnd, mods == Cmd && key == KeyDown && platform.MacKeys:
		end = 1
	default:
		return 0, 0, 0, 0, false
	}
	return dx, dy, page, end, true
}

// scrollKey scrolls by k the innermost scroll container around the
// focus that can go that way, or, when no container holds the focus, the
// one under the pointer, and reports whether one moved. A container that
// snaps goes on to its next place that way.
func (e *engine) scrollKey(k KeyEvent) bool {
	dx, dy, page, end, ok := scrollKeyDelta(k)
	if !ok {
		return false
	}
	if typesText(k) {
		if e.focusTakesText() {
			// Space types a space where the focus takes text, rather
			// than paging, as in a web page's field: the text comes
			// after the key.
			return false
		}
	} else if ed, ok := e.editor().(textKeys); ok && ed.ownsKeys() {
		// A text input moves its caret with the others. An app's
		// editor (TextClient, TextInputClient) takes those it wants with
		// OnKey, and the rest scroll as elsewhere.
		return false
	}
	start := e.focused
	if !e.scrollerAround(start) && e.pointerIn {
		start = e.deepHit(e.pointer)
	}
	for id := start; id != 0; id = e.n(id).parent {
		if e.scrollKeyIn(id, dx, dy, page, end) {
			return true
		}
	}
	return false
}

// focusTakesText reports whether the focus takes text typed: an editor
// that is not read only.
func (e *engine) focusTakesText() bool {
	ed := e.editor()
	if ed == nil || e.n(e.focused).flags&flagDisabled != 0 {
		return false
	}
	if w, ok := ed.(textKeys); ok {
		return w.takesText()
	}
	return true
}

// textKeys is an editor that tells the keys it takes. Methods rather
// than its type, so that an app without text inputs links none.
type textKeys interface {
	// ownsKeys reports whether it takes all the keys that scroll,
	// moving its caret with them, as a text input does.
	ownsKeys() bool
	// takesText reports whether it takes text typed: not read only.
	takesText() bool
}

func (ed *textEdit) ownsKeys() bool  { return true }
func (ed *textEdit) takesText() bool { return !ed.readOnly }

func (c *clientEditor) ownsKeys() bool  { return false }
func (c *clientEditor) takesText() bool { return c.client() != nil }

// scrollerAround reports whether id or an element around it scrolls.
func (e *engine) scrollerAround(id nodeID) bool {
	for ; id != 0; id = e.n(id).parent {
		if e.keyScroller(id) {
			return true
		}
	}
	return false
}

// keyScroller reports whether the keys scroll id: an element whose
// Overflow scrolls, or a virtual list.
func (e *engine) keyScroller(id nodeID) bool {
	if e.n(id).flags&(flagHidden|flagRemoved|flagExiting|flagDisabled) != 0 {
		return false
	}
	if x := e.ext[id]; x != nil && virtualList(x) != nil {
		return true
	}
	sx, sy := e.style(id).scrolls()
	return sx || sy
}

// scrollKeyIn scrolls container id as scrollKey does, and reports whether
// it moved.
func (e *engine) scrollKeyIn(id nodeID, dx, dy, page float32, end int) bool {
	if !e.keyScroller(id) {
		return false
	}
	x := e.x(id)
	n := e.n(id)
	ox, oy, mx, my, _ := e.scrollLimits(id)
	if page != 0 {
		// A page keeps a line of the last one in view.
		dy = page * max(n.h-keyLine, n.h/2)
	}
	switch end {
	case -1:
		dy = -oy
	case 1:
		dy = my - oy
	}
	sx, sy := e.style(id).scrolls()
	v := virtualList(x)
	if v != nil {
		// Its rows scroll down, and sideways where they are wider than
		// it, which its wheel knows.
		sx, sy = true, true
	}
	if !sx {
		dx = 0
	}
	if !sy {
		dy = 0
	}
	can := dy > 0 && oy < my || dy < 0 && oy > 0 || dx > 0 && ox < mx || dx < 0 && ox > 0
	if v != nil && dx != 0 {
		can = true
	}
	if !can {
		return false
	}
	if e.snap != nil && x.scroll.snap != nil && e.snap.notch(id, dx, dy) {
		// To the next place it rests at.
		return true
	}
	if v != nil {
		// Its wheel, which Shift would turn sideways.
		took, mods := false, e.mods
		e.mods = 0
		e.handle(func() { took = x.scroll.onScroll(dx, dy) })
		e.mods = mods
		if took && x.scroll.snap != nil && e.snap != nil {
			e.snap.scrolled(id)
		}
		return took
	}
	e.stopWheel(id)
	e.scrollBy(id, dx, dy)
	if e.snap != nil {
		e.snap.scrolled(id)
	}
	e.rehover()
	return true
}

// accessScroll scrolls by a page what is around the element assistive
// technology names, as ev asks (platform.AccessScrollUp), and reports
// whether anything moved.
func (e *engine) accessScroll(ev platform.SurfaceEvent) bool {
	id := nodeID(ev.ID) // of a link, the text it is in
	if int(id) >= len(e.nodes) || id == 0 || e.n(id).flags&flagRemoved != 0 {
		return false
	}
	if hidden, _ := e.unread(id); hidden {
		return false
	}
	for ; id != 0; id = e.n(id).parent {
		var dx, page float32
		w := e.n(id).w
		switch across := max(w-keyLine, w/2); ev.Action {
		case platform.AccessScrollUp:
			page = -1
		case platform.AccessScrollDown:
			page = 1
		case platform.AccessScrollLeft:
			dx = -across
		case platform.AccessScrollRight:
			dx = across
		}
		if e.scrollKeyIn(id, dx, 0, page, 0) {
			return true
		}
	}
	return false
}

// stopWheel stops the notches of a wheel on their way through id: the
// keys or the app take over.
func (e *engine) stopWheel(id nodeID) {
	kept := e.wheels[:0]
	for _, g := range e.wheels {
		if g.id != id {
			kept = append(kept, g)
		}
	}
	e.wheels = kept
}
