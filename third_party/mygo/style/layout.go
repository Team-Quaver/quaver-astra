package style

import "math"

// AutoMargin is a margin that takes the room left on its side, as CSS's
// margin: auto: s.Margin(0, s.AutoMargin) centers an element across a
// column, and a row's child with s.MarginLeft(s.AutoMargin) goes to its
// end with those after it.
const AutoMargin = float32(math.MaxFloat32)

// IsAutoMargin reports whether a side of a margin is AutoMargin.
func IsAutoMargin(v float32) bool { return v >= AutoMargin }

// Logical returns the edges with their Right the end and their Left the
// start of the lines, as CSS's padding-inline-end and -start: the right
// and the left left to right, the left and the right right to left. A
// row's padding before its first child stays before it either way:
//
//	s.Padding(s.Pad(8, 12, 8, 24).Logical()) // 24 at the start
func (e Edges) Logical() Edges {
	e.logical, e.set = true, true
	return e
}

// IsLogical reports whether the edges were made Logical.
func (e Edges) IsLogical() bool { return e.logical }

// Sides returns the edges' top, right, bottom and left, in a box laid out
// right to left (rtl) or left to right: logical edges swap their sides
// right to left.
func (e Edges) Sides(rtl bool) (top, right, bottom, left float32) {
	if e.logical && rtl {
		return e.Top, e.Left, e.Bottom, e.Right
	}
	return e.Top, e.Right, e.Bottom, e.Left
}

// Rule is a line drawn between things, as between the children of an
// element (ui.Element.Dividers), as CSS's column-rule: Width DIPs thick, in
// Color. The zero Rule draws nothing.
type Rule struct {
	Width float32
	Color Color
}

// LineStyle is how a border is drawn (BorderStyle).
type LineStyle uint8

const (
	// Solid draws the border as one line, the default.
	Solid LineStyle = iota + 1
	// Dashed draws each side in dashes about three times as long as the
	// side is wide, with a dash at both ends.
	Dashed
)

// Anchor is a point of a box: its corners, the middles of its sides or
// its center, and those on the side lines start on or end on (the left
// and the right, or the right and the left right to left), as Flutter's
// AlignmentDirectional.
type Anchor uint8

// Anchors, from left to right and top to bottom, then those on the side
// lines start on and on the other.
const (
	AnchorTopLeft Anchor = iota
	AnchorTop
	AnchorTopRight
	AnchorLeft
	AnchorCenter
	AnchorRight
	AnchorBottomLeft
	AnchorBottom
	AnchorBottomRight
	AnchorTopStart
	AnchorStart
	AnchorBottomStart
	AnchorTopEnd
	AnchorEnd
	AnchorBottomEnd
)

// Physical returns the anchor on the left or the right that a is, laid
// out right to left (rtl) or left to right.
func (a Anchor) Physical(rtl bool) Anchor {
	if a < AnchorTopStart || a > AnchorBottomEnd {
		return min(a, AnchorBottomRight)
	}
	end := a >= AnchorTopEnd
	row := (a - AnchorTopStart) % 3
	if end != rtl {
		return row*3 + 2
	}
	return row * 3
}

// Fractions returns where a physical anchor is across a box and down it,
// from 0 to 1.
func (a Anchor) Fractions() (fx, fy float32) { return float32(a%3) / 2, float32(a/3) / 2 }

// Attachment puts a point of an element on a point of its parent's
// padding box, as Attach sets it. The zero Attachment attaches nothing.
type Attachment uint8

// attachment returns the attachment putting self on at (Attach).
func attachment(at, self Anchor) Attachment {
	return Attachment(1 + int(min(at, AnchorBottomEnd))*15 + int(min(self, AnchorBottomEnd)))
}

// Anchors returns the attachment's points of the parent's box and of the
// element's, and whether it attaches anything.
func (a Attachment) Anchors() (at, self Anchor, ok bool) {
	if a == 0 {
		return 0, 0, false
	}
	return Anchor((a - 1) / 15), Anchor((a - 1) % 15), true
}

// Snap is how a scroll container comes to rest at the places the elements
// in it mark (ui.Element.ScrollSnap and SnapAlign), as CSS's
// scroll-snap-type.
type Snap uint8

const (
	// SnapMandatory always rests at a place: a notch of the wheel goes on
	// to the next place.
	SnapMandatory Snap = iota + 1
	// SnapProximity rests at a place only where scrolling stops within a
	// third of the view of it, and wherever it stops in between.
	SnapProximity
	// SnapPaged rests at a place as SnapMandatory does, and a finger
	// lifted from it goes no further than one place on its way, however
	// fast it flings: the next place for a flick, else the nearest, one
	// page a swipe as a pager's (UIScrollView's isPagingEnabled,
	// Android's PagerSnapHelper). Wheels and touchpads scroll it as
	// SnapMandatory.
	SnapPaged
)

// Physical returns the edges with their sides where they go laid out
// right to left (rtl) or left to right, no longer logical.
func (e Edges) Physical(rtl bool) Edges {
	if e.logical && rtl {
		e.Left, e.Right = e.Right, e.Left
	}
	e.logical = false
	return e
}
