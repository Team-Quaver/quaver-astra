package ui

import (
	"slices"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// The small shapes the navigation widgets draw, made the first time one
// draws: apps without these widgets parse none.
type navShape uint8

const (
	chevronRight navShape = iota
	chevronLeft
	chevronDown
	chevronUp
	starFilled
	starOutline
	navShapes
)

var navSVG = [navShapes]string{
	chevronRight: `<path d="M6 3.5 10.5 8 6 12.5" fill="none" stroke="#000" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/>`,
	chevronLeft:  `<path d="M10 3.5 5.5 8 10 12.5" fill="none" stroke="#000" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/>`,
	chevronDown:  `<path d="M3.5 6 8 10.5 12.5 6" fill="none" stroke="#000" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/>`,
	chevronUp:    `<path d="M3.5 10 8 5.5 12.5 10" fill="none" stroke="#000" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/>`,
	starFilled:   `<path d="M8 1.2 10.1 5.6 14.9 6.2 11.4 9.5 12.3 14.3 8 12 3.7 14.3 4.6 9.5 1.1 6.2 5.9 5.6Z" fill="#000"/>`,
	starOutline:  `<path d="M8 1.9 9.9 5.9 14.2 6.5 11 9.5 11.8 13.7 8 11.7 4.2 13.7 5 9.5 1.8 6.5 6.1 5.9Z" fill="none" stroke="#000" stroke-width="1.1" stroke-linejoin="round"/>`,
}

// navIcons are the shapes parsed, nil until one draws.
var navIcons *[navShapes]*SVG

// navIcon returns a shape. Like the widgets drawing it, it runs on the
// main thread.
func navIcon(s navShape) *SVG {
	if navIcons == nil {
		var out [navShapes]*SVG
		for i, body := range navSVG {
			out[i] = MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16">` + body + `</svg>`))
		}
		navIcons = &out
	}
	return navIcons[s]
}

// looks returns *p, made with make the first time: the styles of a
// widget, made as the first is, so that apps without it make none, and
// shared by all, so that the window keeps one copy.
func looks[T any](p **T, make func() *T) *T {
	if *p == nil {
		*p = make()
	}
	return *p
}

// chevron returns an element drawing a chevron pointing dir, in the color
// of the text, 12 DIPs square unless styled.
func chevron(c *Context, dir navShape) Element {
	el := c.add(kindBox).baseStyle(style.Width(12), style.Height(12), style.NoShrink(true), style.AlignSelf(style.Center))
	e, id := c.e, el.id
	el.Draw(func(p *Painter, r Rect) { p.Icon(navIcon(e.along(id, dir)), r, e.textStyleOf(id).color) })
	return el
}

// dropArrow returns an element drawing the arrow of a button or a field
// that opens something below it, as a select or a menu button, 10 DIPs
// square, in the muted color of text.
func dropArrow(c *Context) Element {
	el := c.add(kindBox).baseStyle(style.Width(10), style.Height(10), style.NoShrink(true), style.AlignSelf(style.Center))
	el.Draw(func(p *Painter, r Rect) {
		var path Path
		path.MoveTo(r.X+r.W*0.1, r.Y+r.H*0.3).LineTo(r.X+r.W*0.5, r.Y+r.H*0.7).LineTo(r.X+r.W*0.9, r.Y+r.H*0.3)
		p.StrokePath(&path, 1.5, style.Palette.TextMuted)
	})
	return el
}

// along returns the chevron dir as it points at id: right to left, the
// one pointing to what comes next, or deeper, points left.
func (e *engine) along(id nodeID, dir navShape) navShape {
	if !e.rtlAt(id) {
		return dir
	}
	switch dir {
	case chevronLeft:
		return chevronRight
	case chevronRight:
		return chevronLeft
	}
	return dir
}

// accessDescriber is the widget of an element that tells assistive
// technology more than its role, name and states: how deep an item is,
// whether it is expanded, the page it is the current one of.
type accessDescriber interface{ describe(n *platform.AccessNode) }

// tabOrder returns the elements Tab goes through, in tree order (as
// eachChildInOrder goes through a node's children), and
// where those inside id start and end among them.
func (e *engine) tabOrder(id nodeID) (order []nodeID, start, end int) {
	var walk func(nodeID)
	walk = func(n nodeID) {
		nd := e.n(n)
		if nd.flags&flagHidden != 0 || len(e.inertRoots) > 0 && slices.Contains(e.inertRoots, n) {
			return
		}
		if n == id {
			start = len(order)
		}
		if n != id && nd.flags&(flagFocusable|flagTextInput) != 0 && nd.flags&flagDisabled == 0 && (e.skipTab == nil || !e.skipTab(n)) {
			order = append(order, n)
		}
		e.eachChildInOrder(n, walk)
		if n == id {
			end = len(order)
		}
	}
	walk(e.root)
	return order, start, end
}

// skipsTab reports whether Tab passes over id: a member of a group that
// is one stop of Tab (nodeExt.rove) other than the one Tab stops at.
func (e *engine) skipsTab(id nodeID) bool {
	x := e.ext[id]
	if x != nil && x.noTab {
		return true // TabStop(false)
	}
	if e.groupKeys != nil {
		// A focus group's elements but the one Tab enters it at; from
		// inside the group, Tab leaves it.
		if g := e.focusGroupOf(id); g != 0 {
			if id != e.focused && e.focused != 0 && e.focusGroupOf(e.focused) == g {
				return true
			}
			return e.groupEntry(g) != id
		}
	}
	g := e.roveOf(id)
	if g == 0 {
		return false
	}
	return e.tabStop(g) != id
}

// tabStop returns the member of the group g that Tab stops at: its radio
// button chosen in a radio group, else its stop, or while that one takes
// no focus, as disabled, its first that does.
func (e *engine) tabStop(g nodeID) nodeID {
	members := e.roving(g)
	x := e.ext[g]
	stop := x.stop
	if x.rove == roveChosen {
		stop = 0
		for _, m := range members {
			if r, ok := e.ext[m].widget.(radioOn); ok && r.on.Peek() {
				stop = m
				break
			}
		}
	}
	for _, m := range members {
		if m == stop {
			return m
		}
	}
	if len(members) > 0 {
		return members[0]
	}
	return 0
}

// roving returns the members of the group id that take the focus: the
// elements inside it that do, but those disabled or hidden, and in a
// radio group, the radio buttons alone: the arrows click the one they
// move to, which a button beside a choice must not be.
func (e *engine) roving(id nodeID) []nodeID {
	x := e.ext[id]
	radios := x != nil && x.rove == roveChosen
	var items []nodeID
	e.eachShown(id, func(n nodeID) {
		if f := e.n(n).flags; n != id && f&(flagFocusable|flagTextInput) != 0 && f&flagDisabled == 0 && (!radios || e.isRadio(n)) {
			items = append(items, n)
		}
	})
	return items
}

// focusPast moves the focus from inside id to the element Tab reaches
// after id, or before it going back: a group that is one stop of Tab.
func (e *engine) focusPast(id nodeID, back bool) {
	order, start, end := e.tabOrder(id)
	n := len(order) - (end - start)
	if n <= 0 {
		return
	}
	to := end
	if back {
		to = start - 1
	}
	to = (to + len(order)) % len(order)
	e.setFocus(order[to], true)
	e.reveal(order[to])
}

// eachShown calls fn with id and the elements inside it, in tree order,
// but those hidden and what is in them.
func (e *engine) eachShown(id nodeID, fn func(nodeID)) {
	n := e.n(id)
	if n.flags&flagHidden != 0 {
		return
	}
	fn(id)
	e.eachChildInOrder(id, func(c nodeID) { e.eachShown(c, fn) })
}

// eachIn calls fn with id and the elements inside it, in tree order,
// those hidden too: what a widget restyles as it is made, as a toolbar
// its buttons, which may show later.
func (e *engine) eachIn(id nodeID, fn func(nodeID)) {
	fn(id)
	for c := e.n(id).first; c != 0; c = e.n(c).next {
		e.eachIn(c, fn)
	}
}

// disabledIn reports whether id or an ancestor up to top is disabled.
func (e *engine) disabledIn(id, top nodeID) bool {
	for ; id != 0; id = e.n(id).parent {
		if e.n(id).flags&flagDisabled != 0 {
			return true
		}
		if id == top {
			break
		}
	}
	return false
}

// aroundDisabled returns id, or the element around the outermost
// disabled one of id and its ancestors: where scrolls, pans and
// pinches over a disabled element go, as they pass to what is around
// it rather than stop there as presses do.
func (e *engine) aroundDisabled(id nodeID) nodeID {
	at := id
	for ; id != 0; id = e.n(id).parent {
		if e.n(id).flags&flagDisabled != 0 {
			at = e.n(id).parent
		}
	}
	return at
}

// widgetOf returns the widget of the nearest of id and its ancestors
// whose widget is a T.
func widgetOf[T any](e *engine, id nodeID) (T, nodeID) {
	for ; id != 0; id = e.n(id).parent {
		if x := e.ext[id]; x != nil {
			if w, ok := x.widget.(T); ok {
				return w, id
			}
		}
	}
	var zero T
	return zero, 0
}
