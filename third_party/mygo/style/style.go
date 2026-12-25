// Package style is how elements of native UI look and lay out: typed
// attributes, each setting one property (Width, Padding, Background,
// Hover…), and the values they take: lengths, colors and the theme's
// color tokens, alignments, shadows, transforms, cursors and the rest.
// Apps import it as s, beside package ui:
//
//	import (
//		"github.com/egoist/mygo/ui"
//		s "github.com/egoist/mygo/style"
//	)
//
//	var page = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(16))
//
//	ui.Column().Style(page, s.Gap(8)).Children(…)
//
// An attribute is an Attr; Of makes attributes one, a bundle, which is an
// Attr too, so that shared styles, single properties and conditional
// layers (When) mix in one list. Later attributes win, and each sets
// exactly its value, 0 and false included: s.Padding(0) and s.Opacity(0)
// set what they say. A property no attribute sets keeps the widget's
// default, or the layout's. Attributes
// taking a value take a function, signal or memo of it too, which the
// element follows: one binding writing one property.
package style

import "github.com/egoist/mygo/internal/platform"

// Length is a size: a number of DIPs (Px), or Percent, Fill or Auto. The
// zero Length is not set: an attribute given it sets nothing. Attributes
// taking a length take numbers too, s.Width(44), which are DIPs.
type Length float32

const (
	lengthZero       Length = -1
	lengthAuto       Length = -2
	lengthMinContent Length = -3
	lengthMaxContent Length = -4
	lengthFit        Length = -5
	lengthPercent    Length = -1e6
	// lengthNeg less a number of DIPs is that many DIPs left or above, as
	// an inset takes them (Offset): down to lengthPercent.
	lengthNeg Length = -1e5
)

// Px returns a size of v DIPs, 0 for v of 0 or less: for a function giving
// a length, func() s.Length { return s.Px(w.Get()) }.
func Px(v float32) Length {
	if v <= 0 {
		return lengthZero
	}
	return Length(v)
}

// Offset returns a length of v DIPs that may be less than 0, as the
// insets take it (Top, Right, Bottom, Left, InsetStart and InsetEnd): an
// inset of -6 places the element 6 DIPs past its parent's edge, as a
// badge hanging over a corner. Given numbers, the insets take them so;
// sizes take Px, which none goes below 0 in.
func Offset(v float32) Length {
	if v >= 0 {
		return Px(v)
	}
	return lengthNeg + Length(max(v, float32(lengthPercent-lengthNeg)+1))
}

// Percent returns a size of p percent of the parent's content box.
func Percent(p float32) Length { return lengthPercent - Length(max(p, 0)) }

// Fill is all of the parent's content box; Auto is the size of the
// content. MinContent, MaxContent and Fit size to the element's intrinsic
// content, as CSS's min-content, max-content and fit-content: Fit clamps
// to the available space without stretching to fill it.
const (
	Fill       Length = lengthPercent - 100
	Auto       Length = lengthAuto
	MinContent Length = lengthMinContent
	MaxContent Length = lengthMaxContent
	Fit        Length = lengthFit
)

// IsIntrinsic reports whether l is MinContent, MaxContent or Fit.
func (l Length) IsIntrinsic() bool {
	return l == lengthMinContent || l == lengthMaxContent || l == lengthFit
}

// Unbounded is a base of Resolve that has no size, as the room of a
// parent that scrolls: a percentage of it has no length. A minimum or a
// maximum in percent there (MinWidth, MaxHeight) is of the scrollport,
// what the parent shows.
const Unbounded = float32(1e30)

// Resolve returns the length in DIPs within base, and whether it has one:
// Auto and a Length not set have none, nor has a percentage of a base of
// Unbounded or more.
func (l Length) Resolve(base float32) (float32, bool) {
	switch {
	case l > 0:
		return float32(l), true
	case l == lengthZero:
		return 0, true
	case l <= lengthNeg && l > lengthPercent:
		return float32(l - lengthNeg), true
	case l <= lengthPercent:
		if base >= Unbounded {
			return 0, false
		}
		return base * float32(lengthPercent-l) / 100, true
	}
	return 0, false
}

// Percent returns the percentage l is, if it is one (Fill is 100).
func (l Length) Percent() (float32, bool) {
	if l <= lengthPercent {
		return float32(lengthPercent - l), true
	}
	return 0, false
}

// Edges are the four sides of a box, in DIPs.
//
// As margins, a side may be AutoMargin; made Logical, Right and Left are
// the end and the start of the lines, which swap right to left.
type Edges struct {
	Top, Right, Bottom, Left float32
	set, logical             bool
}

// Pad returns edges as CSS's padding takes them: one value for all four
// sides; two for the top and bottom, then the sides; three for the top,
// the sides, then the bottom; or four for the top, right, bottom and
// left. Pad(0) and Pad() set edges of 0, which a literal of zeros does
// not; values past four are ignored. Padding and Margin take edges, and
// the same values themselves: s.Padding(8, 12).
func Pad(v ...float32) Edges {
	switch len(v) {
	case 0:
	case 1:
		return Edges{v[0], v[0], v[0], v[0], true, false}
	case 2:
		return Edges{v[0], v[1], v[0], v[1], true, false}
	case 3:
		return Edges{v[0], v[1], v[2], v[1], true, false}
	default:
		return Edges{v[0], v[1], v[2], v[3], true, false}
	}
	return Edges{set: true}
}

// IsSet reports whether the edges were set: made by Pad, or with a side
// that is not 0.
func (e Edges) IsSet() bool {
	return e.set || e.Top != 0 || e.Right != 0 || e.Bottom != 0 || e.Left != 0
}

// Fraction is a value from 0 to 1 that can be set to 0, as a transform's
// origin. The zero Fraction is not set.
type Fraction struct {
	v   float32
	set bool
}

// Frac returns the fraction v, kept between 0 and 1.
func Frac(v float32) Fraction { return Fraction{max(0, min(v, 1)), true} }

// Value returns the fraction, and whether it was set.
func (f Fraction) Value() (float32, bool) { return f.v, f.set }

// BoxShadow is a shadow an element casts (Shadow): moved by X and Y,
// blurred by Blur and grown by Spread, in DIPs. As CSS's box-shadow, it shows only
// outside the element's box, so that a translucent background does not
// show it through. An Inset shadow shows only inside the box instead,
// within its border and rounded corners, over the background and under
// the content, as CSS's box-shadow: inset: Spread grows it inward.
type BoxShadow struct {
	X, Y, Blur, Spread float32
	Color              Color
	Inset              bool
}

// Corners are the radii of a box's corners, in DIPs: its top left, top
// right, bottom right and bottom left (Radius given four). Made by Round;
// the zero Corners are not set.
type Corners struct {
	TopLeft, TopRight, BottomRight, BottomLeft float32
	set                                        bool
}

// Round returns the radii of corners as CSS's border-radius takes them:
// one radius for all four; the top left and bottom right, then the top
// right and bottom left; the top left, the top right and bottom left, then
// the bottom right; or the top left, top right, bottom right and bottom
// left. Round(0) and Round() set square corners, which a literal of
// zeros does not; values past four are ignored.
func Round(r ...float32) Corners {
	switch len(r) {
	case 0:
		return Corners{set: true}
	case 1:
		return Corners{r[0], r[0], r[0], r[0], true}
	case 2:
		return Corners{r[0], r[1], r[0], r[1], true}
	case 3:
		return Corners{r[0], r[1], r[2], r[1], true}
	}
	return Corners{r[0], r[1], r[2], r[3], true}
}

// IsSet reports whether the corners were set: made by Round, or with a
// radius that is not 0.
func (c Corners) IsSet() bool {
	return c.set || c.TopLeft != 0 || c.TopRight != 0 || c.BottomRight != 0 || c.BottomLeft != 0
}

// Radii returns the radii, from the top left corner clockwise.
func (c Corners) Radii() [4]float32 {
	return [4]float32{c.TopLeft, c.TopRight, c.BottomRight, c.BottomLeft}
}

// Inset is how far a clip lies inside each edge of a box (ClipInset), as CSS's clip-path: inset() takes it: in DIPs, or
// with Percent in percent of the box's height (Top and Bottom) and width
// (Right and Left). A negative side reaches beyond the box, as a clip
// along one axis that leaves a shadow whole along the other. Radius rounds
// the clip's corners. The zero Inset is not set:
//
//	s.ClipInset(s.Inset{Right: 50, Percent: true}) // its left half
type Inset struct {
	Top, Right, Bottom, Left float32
	Percent                  bool
	Radius                   float32
}

// IsSet reports whether the inset was set.
func (i Inset) IsSet() bool { return i != Inset{} }

// Edges returns the insets in DIPs within a box w×h DIPs: its top, right,
// bottom and left.
func (i Inset) Edges(w, h float32) [4]float32 {
	if i.Percent {
		return [4]float32{i.Top * h / 100, i.Right * w / 100, i.Bottom * h / 100, i.Left * w / 100}
	}
	return [4]float32{i.Top, i.Right, i.Bottom, i.Left}
}

// Transform moves, scales and turns an element where it paints, after
// layout (Pose): the elements around it stay where the layout put them,
// and the pointer finds the element where it shows. A state
// (s.Hover(s.Y(-2))) or a transition's Enter and Exit can pose it, and a
// ui.Transition animates it. Translate, X, Y, Scale, Rotate and the
// others set its parts one by one, as CSS's translate, scale and rotate.
//
// It moves by X and Y DIPs and by XPercent and YPercent percent of the
// element's own width and height, scales by Scale (0 keeps the size) and
// turns by Rotate degrees, clockwise, around OriginX and OriginY, a part
// of the element's box from its left and top edges (its center when not
// set). Pose(Transform{}) is no pose, which takes away the pose of the
// attributes before it.
//
// ScaleX and ScaleY scale one axis more, after Scale (0 keeps it), and
// SkewX and SkewY slant it by degrees along the horizontal and the
// vertical axis, as CSS's skew(). RotateX and RotateY turn it in 3D
// around the horizontal and the vertical axis through its origin, its top
// or its right side going away for positive degrees, and Z moves it
// toward the viewer, as CSS's rotateX(), rotateY() and translateZ();
// Perspective sees them from that many DIPs in front of it (800 looks
// natural for a card turning over), without which a turn only looks
// narrower. Each element flattens its 3D pose into its parent's plane, as
// CSS's flat transform-style.
type Transform struct {
	X, Y               float32
	XPercent, YPercent float32
	Scale              float32
	Rotate             float32
	OriginX, OriginY   Fraction
	ScaleX, ScaleY     float32
	SkewX, SkewY       float32
	RotateX, RotateY   float32
	Z                  float32
	Perspective        float32
}

// Is3D reports whether p turns or moves in 3D, or sees in perspective.
func (p Transform) Is3D() bool {
	return p.RotateX != 0 || p.RotateY != 0 || p.Z != 0 || p.Perspective != 0
}

// Axis is the direction children are laid out in (Direction).
type Axis uint8

const (
	// Vertical lays children out top to bottom, the default.
	Vertical Axis = iota + 1
	// Horizontal lays them out side by side.
	Horizontal
	// Stacked overlays children on top of each other along the Z axis, as
	// SwiftUI's ZStack, sizing the container to the largest child in each
	// dimension: Justify/JustifySelf align horizontally, Align/AlignSelf
	// vertically.
	Stacked
)

// GridFlow controls how auto-placed items flow into a grid (AutoFlow), as
// CSS's grid-auto-flow.
type GridFlow uint8

const (
	// FlowRow fills cells row by row, the default.
	FlowRow GridFlow = iota + 1
	// FlowColumn fills cells column by column.
	FlowColumn
	// FlowRowDense fills cells row by row, backfilling earlier empty cells
	// left by spanning items.
	FlowRowDense
	// FlowColumnDense fills cells column by column, backfilling earlier
	// empty cells left by spanning items.
	FlowColumnDense
)

// Alignment places things: children across their parent's direction
// (Align, Stretch by default), along it (Justify, Start by default), an
// element in its parent (AlignSelf), and lines of text (TextAlign, Start
// by default). A value that means nothing for a field
// acts as Start there: Stretch along a direction or for text, the spaces
// across one or for text.
type Alignment uint8

const (
	// Start, Center and End place things at the start, in the middle or
	// at the end: the top or the left, as the direction and the language
	// read.
	Start Alignment = iota + 1
	Center
	End
	// Stretch stretches children across their parent's direction.
	Stretch
	// SpaceBetween, SpaceAround and SpaceEvenly share the room left along
	// the direction between the children: between them only, half as much
	// at the ends as between them, or as much at the ends as between them.
	SpaceBetween
	SpaceAround
	SpaceEvenly
	// Baseline lines up the first lines of text of the children of a row,
	// or of a grid's row (Align and AlignSelf), as a large price beside
	// its small unit: a child without text lines up its bottom. Across a
	// column, and for a grid's child spanning rows, it is Start.
	Baseline
)

// PositionMode takes an element out of its parent's flow (Position).
type PositionMode uint8

const (
	// Relative leaves the element in its parent's flow, the default.
	Relative PositionMode = iota + 1
	// Absolute takes it out, placed by Top, Right, Bottom and Left from
	// the parent's edges.
	Absolute
	// Sticky leaves it in the flow, and holds it inside the scroll
	// containers around it while its parent shows, as CSS's position:
	// sticky: Top, Right, Bottom and Left (or Start and End) say how far
	// in from their edges it stays.
	Sticky
)

// OverflowMode is what happens to children that do not fit (Overflow).
type OverflowMode uint8

const (
	// Visible shows them past the element's edges, the default; Clip cuts
	// them at its edges.
	Visible OverflowMode = iota + 1
	Clip
	// Scroll scrolls the children vertically, ScrollX horizontally, and
	// ScrollBoth both ways.
	Scroll
	ScrollX
	ScrollBoth
	// ClipX cuts them at the element's left and right edges only, and
	// ClipY at its top and bottom only, showing them past the others, as
	// CSS's overflow-x: clip and overflow-y: clip: a row of tabs that
	// cuts what is too wide while their badges hang above it. As Clip,
	// ClipX lets the element shrink in a row below the width of its
	// content.
	ClipX
	ClipY
)

// Weight is the weight of a font, from 100 to 900.
type Weight int

// Weights.
const (
	Thin     Weight = 100
	Light    Weight = 300
	Regular  Weight = 400
	Medium   Weight = 500
	Semibold Weight = 600
	Bold     Weight = 700
	Black    Weight = 900
)

// CursorShape is a pointer shape (Cursor). The zero CursorShape is not
// set: the element shows its parent's, the default arrow at the root.
// CursorDefault sets the arrow, over an ancestor's cursor.
type CursorShape uint8

// Pointer shapes.
const (
	CursorDefault    = CursorShape(platform.CursorDefault) + 1
	CursorPointer    = CursorShape(platform.CursorPointer) + 1
	CursorText       = CursorShape(platform.CursorText) + 1
	CursorMove       = CursorShape(platform.CursorMove) + 1
	CursorResizeEW   = CursorShape(platform.CursorResizeEW) + 1
	CursorResizeNS   = CursorShape(platform.CursorResizeNS) + 1
	CursorResizeNWSE = CursorShape(platform.CursorResizeNWSE) + 1
	CursorResizeNESW = CursorShape(platform.CursorResizeNESW) + 1
	CursorNotAllowed = CursorShape(platform.CursorNotAllowed) + 1
	CursorCrosshair  = CursorShape(platform.CursorCrosshair) + 1
	CursorGrab       = CursorShape(platform.CursorGrab) + 1
	CursorGrabbing   = CursorShape(platform.CursorGrabbing) + 1
	// CursorResizeN, E, S and W resize toward one side only, as at the
	// limit of a resize.
	CursorResizeN = CursorShape(platform.CursorResizeN) + 1
	CursorResizeE = CursorShape(platform.CursorResizeE) + 1
	CursorResizeS = CursorShape(platform.CursorResizeS) + 1
	CursorResizeW = CursorShape(platform.CursorResizeW) + 1
	// CursorResizeColumn and CursorResizeRow move the line between columns
	// or rows, as of a table or a split.
	CursorResizeColumn = CursorShape(platform.CursorResizeColumn) + 1
	CursorResizeRow    = CursorShape(platform.CursorResizeRow) + 1
	CursorVerticalText = CursorShape(platform.CursorVerticalText) + 1
	// CursorCopy and CursorAlias show that a drop copies or links what is
	// dragged.
	CursorCopy        = CursorShape(platform.CursorCopy) + 1
	CursorAlias       = CursorShape(platform.CursorAlias) + 1
	CursorContextMenu = CursorShape(platform.CursorContextMenu) + 1
	// CursorNone hides the pointer over the element, as over a video.
	CursorNone = CursorShape(platform.CursorNone) + 1
	// CursorProgress shows that the app is busy while it can still be
	// used, as over an element marked busy (aria-busy), and CursorWait
	// that it cannot be.
	CursorProgress = CursorShape(platform.CursorProgress) + 1
	CursorWait     = CursorShape(platform.CursorWait) + 1
	CursorHelp     = CursorShape(platform.CursorHelp) + 1
	// CursorCell selects cells, as of a spreadsheet.
	CursorCell = CursorShape(platform.CursorCell) + 1
	// CursorZoomIn and CursorZoomOut show that a click zooms, as over an
	// image.
	CursorZoomIn  = CursorShape(platform.CursorZoomIn) + 1
	CursorZoomOut = CursorShape(platform.CursorZoomOut) + 1
	// CursorAllScroll scrolls in every direction, as a middle-button
	// autoscroll does.
	CursorAllScroll = CursorShape(platform.CursorAllScroll) + 1
	// CursorNoDrop shows that what is dragged cannot be dropped here.
	CursorNoDrop = CursorShape(platform.CursorNoDrop) + 1
)
