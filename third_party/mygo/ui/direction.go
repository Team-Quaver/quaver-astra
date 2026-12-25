package ui

import "github.com/egoist/mygo/internal/reactive"

// Direction is the direction an interface reads in: left to right, or
// right to left, as Arabic and Hebrew are, as Flutter's TextDirection,
// SwiftUI's LayoutDirection and CSS's direction say.
//
// A window takes the direction of the app's language (package mygo gives
// it), and an element that of the element it is in, unless it is given
// one (Element.Direction). Right to left, a Row lays its children out
// from the right, and the Start of Justify, Align, AlignSelf and
// TextAlign is the right; an absolute element placed from neither side
// goes to the right; scrolling sideways starts at the right, and the
// vertical scroll bar is on the left; and the controls mirror what points
// along the line: arrows and chevrons, the fill of sliders and progress
// bars, switches, which way pages slide, and where menus open. Paragraphs
// without a strongly directional character, as numbers, read right to
// left; the others take the direction of their first strong character
// either way.
//
// As in Godot, the coordinate system is not mirrored: X still grows to
// the right, in Rect, in Draw's painter and in pointer positions, and
// what is physical stays so, as in CSS: Left, Right, the left and right
// of Padding, scroll offsets. Text, images and icons are not mirrored;
// draw what must point the other way after reading Context.Direction.
type Direction uint8

const (
	LeftToRight Direction = iota
	RightToLeft
)

func (d Direction) String() string {
	if d == RightToLeft {
		return "rtl"
	}
	return "ltr"
}

// Direction lays the element and what is inside it out in d, whatever the
// direction around it: Direction(ui.LeftToRight) keeps a code sample, a
// phone number or a media player's controls left to right in a
// right-to-left window, as Flutter's Directionality and SwiftUI's
// layoutDirection environment do. The popovers, menus, tooltips and
// dialogs opened from inside it are laid out in d too.
//
// Give it right after making the element, before its children: widgets
// read the direction as they are made.
func (el Element) Direction(d Direction) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	x := e.x(id)
	if x.dir == uint8(d)+1 {
		return el
	}
	oldRTL := e.rtlAt(id)
	if x.dir == 0 {
		e.dirs++
	}
	x.dir = uint8(d) + 1
	if (d == RightToLeft) != oldRTL {
		e.notifyDir(e.redirectLayers(id, e.redirect(id, nil)))
	}
	return el
}

// Direction returns the direction of the element being made: of the
// window, or of the element given one around it. Widgets of the app's
// that draw what points along the line read it; a binding, memo or
// effect reading it runs again when it changes.
func (c *Context) Direction() Direction {
	if reactive.Tracking() && c.parent != 0 {
		c.e.readDirection(c.e.kept(c.parent))
	} else {
		readWindowValue(&c.e.dirSig)
	}
	if c.e.rtlAt(c.parent) {
		return RightToLeft
	}
	return LeftToRight
}

// readDirection tracks the direction at id for a binding, memo or effect:
// id's own signal when id != 0, else the window's.
func (e *engine) readDirection(id nodeID) {
	if !reactive.Tracking() {
		return
	}
	if id == 0 {
		readChanges(&e.dirSig)
		return
	}
	s := e.dirSigs[id]
	if s == nil {
		if e.dirSigs == nil {
			e.dirSigs = map[nodeID]changeSig{}
		}
		s = reactive.NewSignal(0)
		e.dirSigs[id] = s
	}
	s.Get()
}

// lineKey returns k as it moves along the line at id: right to left,
// Left and Right swap, so that the arrow pointing to the next item, the
// higher value or the deeper level is Right in either direction.
func (e *engine) lineKey(id nodeID, k Key) Key {
	if (k == KeyLeft || k == KeyRight) && e.rtlAt(id) {
		return KeyLeft + KeyRight - k
	}
	return k
}

// rtlAt reports whether id is laid out right to left.
func (e *engine) rtlAt(id nodeID) bool {
	if e.dirs == 0 {
		return e.rtl
	}
	if id = e.directedBy(id); id != 0 {
		return e.ext[id].dir == uint8(RightToLeft)+1
	}
	return e.rtl
}

// directedBy returns the element whose Element.Direction id is laid out
// in: the innermost around it, or around the element its layer was opened
// from, as its theme is (scopedTheme); 0 for the window's direction.
func (e *engine) directedBy(id nodeID) nodeID {
	for range 64 { // against layers opened from one another in a cycle
		top := id
		for ; id != 0; id = e.n(id).parent {
			if x := e.ext[id]; x != nil && x.dir != 0 {
				return id
			}
			top = id
		}
		if id = e.openedFrom(top); id == 0 {
			break
		}
	}
	return 0
}

// setDirection lays the window out right to left, or left to right.
func (e *engine) setDirection(rtl bool) {
	if e.rtl == rtl {
		return
	}
	e.rtl = rtl
	var notify []changeSig
	if x := e.ext[e.root]; x == nil || x.dir == 0 {
		notify = e.redirect(e.root, notify)
	}
	for _, l := range e.layers {
		if e.directedBy(l.root) == 0 {
			notify = e.redirect(l.root, notify)
		}
	}
	if e.dirSig != nil {
		notify = append(notify, e.dirSig)
	}
	e.notifyDir(notify)
}

// redirect lays out and paints anew what is in id, whose direction
// changed, its texts shaped anew, and appends the per-node direction
// signals inside id whose direction changed to notify.
func (e *engine) redirect(id nodeID, notify []changeSig) []changeSig {
	e.bumpTextStyle()
	e.markTree(id, dirtyLayout|dirtyText|dirtyPaint|dirtyAccess)
	hasDirSigs := len(e.dirSigs) > 0
	var walk func(nodeID)
	walk = func(n nodeID) {
		if n != id {
			if x := e.ext[n]; x != nil && x.dir != 0 {
				return
			}
		}
		if e.n(n).kind == kindText && int(n) < len(e.tcache) {
			e.tcache[n].ok = false
		}
		if e.styles.logical {
			// Its logical sides swap.
			e.restyle(n)
		}
		if hasDirSigs {
			if s := e.dirSigs[n]; s != nil {
				notify = append(notify, s)
			}
		}
		for c := e.n(n).first; c != 0; c = e.n(c).next {
			walk(c)
		}
	}
	walk(id)
	e.moved++
	return notify
}

// redirectLayers is redirect for the layers opened from inside id, whose
// direction changed, that are laid out in the direction id is.
func (e *engine) redirectLayers(id nodeID, notify []changeSig) []changeSig {
	by := e.directedBy(id)
	for _, l := range e.layers {
		if e.directedBy(l.root) == by && e.openedInside(l.root, id) {
			notify = e.redirect(l.root, notify)
		}
	}
	return notify
}

// collectDirSigs appends the per-node direction signals in id's subtree
// that inherit id's direction (stopping at any node with its own
// Direction) to notify.
func (e *engine) collectDirSigs(id nodeID, notify []changeSig) []changeSig {
	if len(e.dirSigs) == 0 {
		return notify
	}
	var walk func(nodeID)
	walk = func(n nodeID) {
		if x := e.ext[n]; x != nil && x.dir != 0 {
			return
		}
		if s := e.dirSigs[n]; s != nil {
			notify = append(notify, s)
		}
		for c := e.n(n).first; c != 0; c = e.n(c).next {
			walk(c)
		}
	}
	walk(id)
	return notify
}

// notifyDir tells the direction signals in sigs that their direction
// changed, in one batch.
func (e *engine) notifyDir(sigs []changeSig) {
	if len(sigs) == 0 {
		return
	}
	e.handle(func() {
		for _, s := range sigs {
			s.Set(s.Peek() + 1)
		}
	})
}

// SetDirection lays the window out in d, as an app in a language read
// right to left does.
func (t *Tester) SetDirection(d Direction) {
	t.e.setDirection(d == RightToLeft)
	t.Frame()
}
