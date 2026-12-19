package ui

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
// layoutDirection environment do.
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
	if x.dir == 0 {
		e.dirs++
	}
	if x.dir == uint8(d)+1 {
		return el
	}
	x.dir = uint8(d) + 1
	e.redirect(id)
	return el
}

// Direction returns the direction of the element being made: of the
// window, or of the element given one around it. Widgets of the app's
// that draw what points along the line read it; a binding, memo or
// effect reading it runs again when it changes.
func (c *Context) Direction() Direction {
	readWindowValue(&c.e.dirSig)
	if c.e.rtlAt(c.parent) {
		return RightToLeft
	}
	return LeftToRight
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
	for ; id != 0; id = e.n(id).parent {
		if x := e.ext[id]; x != nil && x.dir != 0 {
			return x.dir == uint8(RightToLeft)+1
		}
	}
	return e.rtl
}

// setDirection lays the window out right to left, or left to right.
func (e *engine) setDirection(rtl bool) {
	if e.rtl == rtl {
		return
	}
	e.rtl = rtl
	e.redirect(e.root)
	for _, l := range e.layers {
		e.redirect(l.root)
	}
}

// redirect lays out and paints anew what is in id, whose direction
// changed, its texts shaped anew.
func (e *engine) redirect(id nodeID) {
	e.bumpTextStyle()
	e.markTree(id, dirtyLayout|dirtyText|dirtyPaint|dirtyAccess)
	e.changed(e.dirSig)
	var walk func(nodeID)
	walk = func(n nodeID) {
		if e.n(n).kind == kindText && int(n) < len(e.tcache) {
			e.tcache[n].ok = false
		}
		if e.styles.logical {
			// Its logical sides swap.
			e.restyle(n)
		}
		for c := e.n(n).first; c != 0; c = e.n(c).next {
			walk(c)
		}
	}
	walk(id)
	e.moved++
}

// SetDirection lays the window out in d, as an app in a language read
// right to left does.
func (t *Tester) SetDirection(d Direction) {
	t.e.setDirection(d == RightToLeft)
	t.Frame()
}
