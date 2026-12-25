package ui

import (
	"math/bits"
	"reflect"
	"slices"
	"sync/atomic"
	"unsafe"

	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/style"
)

// cstyle is a resolved style: the attributes given an element
// (package style's, Element.Style) decoded into what the engine reads,
// one value the window keeps one copy of (styleTable), compared as a
// whole: a thousand rows with the same style share it. Its fields hold
// the properties, set marks the units (internal/styleattr) the
// attributes set, so that an explicit zero (s.Padding(0)) is told from
// none, and merging styles copies what one sets over another. Text
// properties (Font, FontSize, FontWeight, Italic, TextColor, LineHeight,
// TextAlign, LetterSpacing, Underline, Strikethrough) are inherited by
// the text inside the element, as in CSS.
type cstyle struct {
	// The table compares styles by their bytes (equal), never with ==,
	// which would link an equality function of every field, kilobytes,
	// for each type holding one: none is made for a type that cannot be
	// compared.
	_ [0]func()
	// Direction lays the children out side by side (Horizontal) or top to
	// bottom (Vertical, the default); Reverse lays them out the other way,
	// a row from its end, a column from its bottom, as CSS's row-reverse
	// and column-reverse: Justify's Start is then the end or the bottom.
	Direction style.Axis
	Reverse   bool
	// Width and Height size the element: a number of DIPs, Percent of the
	// parent's content box, Fill (all of it) or Auto (its content's size,
	// the default). Min and Max bound them.
	Width, Height       style.Length
	MinWidth, MinHeight style.Length
	MaxWidth, MaxHeight style.Length
	// Padding is the room inside the element's edges, around its
	// children; Margin the room outside them, which its parent keeps
	// around it, a side of s.AutoMargin taking the room left on it, as
	// CSS's margin: auto. Logical edges (Edges.Logical) swap their left
	// and right right to left.
	Padding style.Edges
	Margin  style.Edges
	// Gap is the room between the children: along the direction, between
	// the lines of a Wrap, and between the columns and the rows of a grid.
	// GapX and GapY set the room horizontally and vertically over it: a
	// row's GapX is between its children, its GapY between its lines.
	Gap        float32
	GapX, GapY float32
	// Wrap breaks the children onto more lines where they do not fit along
	// the direction, as chips do, the lines placed across it by
	// AlignContent; WrapReverse wraps them onto lines that stack the other
	// way, up in a row and to the start in a column.
	Wrap, WrapReverse bool
	// Grow takes a share of the room left in the parent's direction, in
	// proportion to the other children's; NoShrink keeps the element from
	// shrinking below its size when the room is short. In a row, none
	// shrinks below its widest word, or its MinWidth when set (CSS's
	// min-width: auto). A widget's own
	// Grow, as a Spacer's, gives way to a Width or Height the app sets
	// along the parent's direction, unless the app sets Grow too.
	Grow     float32
	NoShrink bool
	// Basis is the size the element starts from along its parent's
	// direction before it grows or shrinks, as CSS's flex-basis; Shrink is
	// its share of what the children give up where the room is short, in
	// proportion to that size: 1 unless set, 0 as NoShrink.
	Basis  style.Length
	Shrink float32
	// yieldGrow says along which axes (1 across, 2 down) the widget's own
	// Grow gives way to a size the app set.
	yieldGrow uint8
	// natural says the widget's Width and Height are the size of what it
	// shows, an Image's picture's, which give way to the app's insets on
	// both sides of an axis as an auto size does (composeStyle).
	natural bool
	// themeRadius says the widget's corners are made for a theme Radius
	// of 6 and follow the theme's (composeStyle): Radius and Corners move
	// by what the theme's Radius differs from 6, to no less than 0.
	themeRadius bool
	// AspectRatio makes the element's height its width divided by it, or
	// its width its height times it when only the height is known, as
	// CSS's aspect-ratio: 16.0 / 9 for a video. With neither set, a column
	// that stretches it gives it its width: a card's square cover.
	AspectRatio float32
	// Align places the children across the direction (Stretch by
	// default), Justify along it; AlignSelf places the element in its
	// parent, over the parent's Align.
	Align     style.Alignment
	Justify   style.Alignment
	AlignSelf style.Alignment
	// AlignContent places the lines of a Wrap across the direction, and a
	// grid's rows down it, in the room they leave: Start by default for
	// lines, and for a grid's rows sharing the room among those that fit
	// their content; Stretch grows the lines to fill it.
	AlignContent style.Alignment

	// Columns and Rows lay the children out in a grid, as CSS grid does:
	// they fill its cells row by row, or go where ColumnStart and RowStart
	// put them, and the grid adds rows, fitting their content, as they
	// need them. s.Repeat(3, s.Fr(1)) is three columns of equal width,
	// s.Tracks(s.Fixed(220), s.Fr(1)) a sidebar and the rest. A grid's
	// Justify places its columns in the room they leave (sharing it among
	// those that fit their content when not set), AlignContent its rows;
	// JustifyItems places its children in their cells horizontally
	// (Stretch by default), Align vertically.
	Columns, Rows style.TrackList
	JustifyItems  style.Alignment
	// JustifySelf places the element in its grid cell horizontally, over
	// its grid's JustifyItems, as AlignSelf does vertically.
	JustifySelf style.Alignment
	// ColumnStart and RowStart put the element in a column and a row of
	// its grid, counting from 1 (0 places it); ColumnSpan and RowSpan
	// make it span that many, a negative span every track to the last the
	// grid sets.
	ColumnStart, RowStart, ColumnSpan, RowSpan int16
	// Position Absolute takes the element out of its parent's flow, and
	// places it by Top, Right, Bottom and Left from the parent's edges
	// inside its border (CSS's padding box), of which their percentages
	// are; Sticky leaves it in the flow and holds it that far in from the
	// edges of the scroll containers around it while its parent shows.
	// Otherwise they move the element from where its parent's flow puts
	// it, its siblings staying, as CSS's relative positioning. Start and
	// End are the left and the right, the right and the left right to
	// left, over Left and Right.
	Position                 style.PositionMode
	Top, Right, Bottom, Left style.Length
	Start, End               style.Length
	// Attach takes the element out of its parent's flow, as Absolute
	// does, and puts a point of it on a point of its parent's padding box
	// (s.Attach(s.AnchorTopRight, s.AnchorCenter): a badge centered on the
	// corner), which Top, Right, Bottom and Left then move it from.
	Attach style.Attachment
	// ZIndex orders the element among its siblings where they paint and
	// take the pointer, as CSS's z-index: a higher value paints above, a
	// negative one under its siblings, still above its parent's
	// background. The layout, Tab and assistive technology follow the
	// tree.
	ZIndex int16
	// Overflow clips the children to the element, or scrolls them.
	Overflow style.OverflowMode
	// SnapAlign marks a place where the scroll container around the
	// element comes to rest, if it snaps (Element.ScrollSnap): where the
	// element's Start, Center or End lines up with the container's content
	// box, as CSS's scroll-snap-align; SnapAlignX and SnapAlignY on one
	// axis only.
	SnapAlign, SnapAlignX, SnapAlignY style.Alignment
	// Invisible hides the element and what is inside it, which keep their
	// room but paint nothing and take neither the pointer, the focus nor
	// assistive technology, as CSS's visibility: hidden. Element.Hidden
	// takes the room away too.
	Invisible bool

	// Background fills the element; BorderWidth and BorderColor outline
	// it, inside its edges; Radius rounds its corners, and Corners each
	// corner by its own radius (s.Round(12, 12, 0, 0)), over Radius.
	// Borders sets the border's width on each side, over BorderWidth (a
	// line below a header: s.Pad(0, 0, 1, 0)), and BorderStyle draws it
	// Solid or Dashed.
	Background  style.Color
	BorderWidth float32
	Borders     style.Edges
	BorderStyle style.LineStyle
	BorderColor style.Color
	Radius      float32
	Corners     style.Corners
	// Gradient fills the element in place of Background: a
	// LinearGradient, RadialGradient or ConicGradient, or Stripes, which
	// paint over Background. BorderGradient paints the border in place of
	// BorderColor. Styles compare them as the one value given (sameValue):
	// make them once, as package variables, as the styles of states are.
	Gradient       Gradient
	BorderGradient Gradient
	// Shadow is cast under the element (or inside it, Inset), and Shadows
	// after it, each over those before. A style that sets Shadows sets
	// all the shadows: merged over another (With), it takes off the
	// other's Shadow too, so that Shadows: &s.Shadows{} has none, as
	// CSS's box-shadow: none.
	Shadow  style.BoxShadow
	Shadows *[]style.BoxShadow
	// ClipInset clips the element and what is inside it, its shadows
	// included, to its box inset by so much on each side, as CSS's
	// clip-path: inset(): what the clip hides takes no clicks.
	ClipInset style.Inset
	// Opacity fades the element and what is inside it as one group, as
	// CSS's opacity does (opaque by default): what overlaps inside it,
	// children or its own background, renders into a layer drawn at the
	// opacity, rather than each faded through the others.
	Opacity style.Fraction
	// Pose moves, scales and turns the element and what is inside it
	// where it paints, after layout, and where the pointer finds it.
	Pose style.Transform
	// Transforms are transforms composed in their order, before the
	// Pose: nil for none (Transforms).
	Transforms *[]style.Transform
	// BackfaceHidden hides the element, and takes it from the pointer,
	// while its Pose turns its back to the viewer, as CSS's
	// backface-visibility: hidden: the two faces of a card turning over,
	// the back turned 180 degrees more than the front, show one at a time.
	BackfaceHidden bool
	// Collapse takes the element's room along its parent's direction
	// away, its height in a column or its width in a row, its content
	// clipped rather than laid out smaller: in an Enter or an Exit, it
	// grows in and collapses out, moving its siblings, and changing, it
	// opens and closes a panel, with a Transition.
	Collapse bool
	// Cursor is the pointer's shape over the element.
	Cursor style.CursorShape
	// Blur blurs the element and what is in it by that many DIPs, as an
	// Enter or Exit crossing through a blur. Its code comes with
	// transitions': it blurs in apps with a Transition.
	Blur float32

	// Font is the family of the text ("" inherits, and the theme's at the
	// top); FontSize its size in DIPs; FontWeight its weight, from 100 to
	// 900.
	Font       string
	FontSize   float32
	FontWeight style.Weight
	Italic     bool
	TextAlign  style.Alignment
	TextColor  style.Color
	// LineHeight is the height of a line as a multiple of FontSize.
	LineHeight    float32
	LetterSpacing float32
	// MaxLines cuts the text to that many lines, ending it with "…";
	// NoWrap keeps it on one line per paragraph. SingleLine keeps it on
	// one line, cut with "…", which a row shrinks to nothing.
	MaxLines   int
	NoWrap     bool
	SingleLine bool
	// Underline and Strikethrough draw lines along the text, as a link's
	// on hover: s.Hover(s.Underline(true)).
	Underline, Strikethrough bool
	// FixedLineHeight is the height of a line in DIPs, whatever the font
	// size, over LineHeight: rows of text that line up with a grid.
	FixedLineHeight float32
	// WavyUnderline and DottedUnderline underline the text in a wave, as
	// spell checkers mark a word, or in dots. DecorationColor and
	// DecorationThickness are the color and thickness in DIPs of its
	// underlines and strikethroughs, and UnderlineOffset puts its
	// underlines that many DIPs below the baseline, or above it when
	// negative, as CSS's text-decoration-color, text-decoration-thickness
	// and text-underline-offset: a link underlined clear of the
	// descenders. Zero leaves them where the font puts them.
	WavyUnderline, DottedUnderline       bool
	DecorationColor                      style.Color
	DecorationThickness, UnderlineOffset float32
	// BaselineShift raises a run of a RichText that many DIPs above the
	// baseline, or lowers it when negative, as superscripts and
	// subscripts with a smaller FontSize: footnote references, exponents,
	// chemical formulas. The line makes room for it, and its underline
	// and strikethrough go with it. It moves an element in a RichText's
	// lines as much, as CSS's vertical-align: a formula reaching below the
	// baseline. It is not inherited.
	BaselineShift float32
	// TextBackground fills the lines of the text behind it, as a
	// highlight.
	TextBackground style.Color
	// TextStroke strokes the outlines of the glyphs under their fill
	// (NewTextStroke), a halo that keeps a label readable over what is
	// behind it, and TextShadow casts a shadow of them (NewTextShadow),
	// as a caption over a photo: the text of the elements inside takes
	// them too, unless it sets its own.
	TextStroke textStroke
	TextShadow textShadow
	// FontFeatures turns on OpenType features of the font by tag, or sets
	// them with tag=value, comma separated: "tnum" gives digits of one
	// width for numbers that change, "liga=0" turns ligatures off. A font
	// without a feature ignores it.
	FontFeatures string
	// TabSize puts tab stops every TabSize spaces of the font from the
	// start of each line, as CSS's tab-size: a code block's tabs indent 2
	// or 4 columns. Without it, tabs stop where the system's text stack
	// puts them, which differs between systems.
	TabSize float32
	// Balance wraps the element's text in lines of about the same length,
	// as CSS's text-wrap: balance, a heading of two lines splitting near
	// its middle; Pretty keeps the last line of each paragraph from
	// holding a single word, as text-wrap: pretty. Ellipsis ends text that
	// MaxLines cuts in place of "…". Like MaxLines, they apply to the
	// element's own text.
	Balance, Pretty bool
	// BreakAll breaks lines of the text between any two graphemes, within
	// words too, as CSS's word-break: break-all and the platforms'
	// character wrapping. The text inside the element takes it, unless it
	// sets its own.
	BreakAll bool
	Ellipsis string
	// SelectionColor is the highlight of selected text in place of the
	// theme's Selection, as text on a colored bubble needs one that shows
	// on it; CaretColor the color of the caret of text inputs, as CSS's
	// caret-color, and PlaceholderColor that of the placeholder an empty
	// input shows, in place of the theme's TextMuted.
	SelectionColor, CaretColor, PlaceholderColor style.Color
	// CaretWidth is how wide the caret of text inputs is, in DIPs, 1
	// when 0: a terminal-like field's block or a thicker caret on a large
	// font. It is painted on whole device pixels, one at least; a
	// negative width hides the caret, as a field drawing its own does.
	CaretWidth float32
	// TextBoxTrim trims the top of the element's text's first line and
	// the bottom of its last to the edges TextBoxEdge gives, as CSS's
	// text-box-trim. It is not inherited. TextBoxEdge is inherited.
	TextBoxTrim style.TextTrim
	TextBoxEdge style.TextEdges

	// The styles merged over this one while the element is hovered,
	// pressed, has the focus, has the focus the keyboard gave it, is
	// disabled, checked or invalid (its value is not valid:
	// Element.Invalid, a Field's Error). FocusVisible is CSS's
	// :focus-visible, Focused its :focus: a ring or a highlight that
	// shows as Tab reaches the element, but not as a click does.
	// FocusWithin applies while the element or one inside it has the
	// focus, as CSS's :focus-within: a field's frame lit while its input
	// is typed in.
	//
	// GroupHover, GroupPressed and GroupFocusWithin apply while the
	// nearest group around the element (Element.Group) is hovered,
	// pressed (it or one inside it, as CSS's :active) or has the focus
	// inside it, as Tailwind's group-hover, group-active and
	// group-focus-within: a row's actions that show as the row is
	// hovered, with no binding.
	//
	// They merge in this order, each over those before it: GroupFocusWithin,
	// GroupHover, GroupPressed, FocusWithin, Hover, Pressed, Focused,
	// FocusVisible, Disabled, Checked, Invalid. An element's own states
	// win over its group's.
	//
	// Merging a style over another merges their states' styles property
	// by property too, as their own: the s.Hover an app gives a Link
	// keeps its underline. An empty one, s.Hover(), takes away the
	// state's style under it, as a widget's.
	Hover, Pressed, Focused, FocusVisible, Disabled, Checked, Invalid *cstyle
	FocusWithin, GroupHover, GroupPressed, GroupFocusWithin           *cstyle

	// Transition, a *Transition, animates the changes of the element's
	// style: of its states', its bindings', the theme's. Enter is the
	// style merged over this one that the element comes from as it
	// appears, and Exit the one it goes to as it leaves, with the
	// Transition. They merge as the states' styles do: an empty one
	// takes a widget's away, as a menu that should not move.
	Transition  TransitionValue
	Enter, Exit *cstyle

	// AutoRows and AutoColumns size implicitly created grid rows and columns;
	// AutoFlow controls grid auto-placement (FlowRow, FlowColumn, dense);
	// Order sets flex/grid layout order among siblings.
	AutoRows, AutoColumns style.TrackList
	AutoFlow              style.GridFlow
	Order                 int16

	// HitSlop is how far past its box the element takes the pointer, in
	// DIPs.
	HitSlop style.Edges

	// set marks the units the attributes set (styleattr.Mask).
	set [sa.MaskWords]uint64
}

// p returns s as package styleattr takes it.
func (s *cstyle) p() unsafe.Pointer { return unsafe.Pointer(s) }

// has reports whether the attributes set unit u (sa.U…) of s.
func (s *cstyle) has(u uint) bool { return sa.Has(s.p(), u) }

// mergeOwn copies the units o sets but its states over s.
func (s *cstyle) mergeOwn(o *cstyle) { sa.MergeOwn(s.p(), o.p()) }

// The interaction states of an element, which pick the styles merged over
// its own.
const (
	stateHover uint8 = 1 << iota
	statePressed
	stateFocused
	stateDisabled
	stateChecked
	// stateFocusVisible is set with stateFocused when the focus came from
	// the keyboard, which shows the ring.
	stateFocusVisible
	// stateInvalid is set while the element's value is not valid
	// (Element.Invalid).
	stateInvalid
	// stateFocusWithin is set while the element or one inside it has the
	// focus (moveWithin).
	stateFocusWithin
)

// The states of the group around an element (Element.Group, groups.go),
// in node.grp, which pick its group styles: as states (node.states), they
// follow the element's own, shifted by 8.
const (
	groupFocusWithin uint8 = 1 << iota
	groupHover
	groupPressed
	// groupStates are the bits above.
	groupStates = groupFocusWithin | groupHover | groupPressed
	// groupBoundary marks a subtree with its own lifetime. A move cannot cross it.
	groupBoundary uint8 = 1 << 4
	// groupManaged marks a container that controls its own child list.
	groupManaged uint8 = 1 << 5
	// groupDep says the node is in its group's list of dependents: its
	// style has group styles, and a group is around it.
	groupDep uint8 = 1 << 6
	// groupIs says the node is a group (Element.Group).
	groupIs uint8 = 1 << 7
)

// The states of a node as resolve takes them: its own, and its group's.
const (
	stateGroupFocusWithin = uint16(groupFocusWithin) << 8
	stateGroupHover       = uint16(groupHover) << 8
	stateGroupPressed     = uint16(groupPressed) << 8
)

// states returns the states that pick the node's style: its own, and its
// group's.
func (n *node) states() uint16 { return uint16(n.state) | uint16(n.grp&groupStates)<<8 }

// styleTable keeps one copy of every distinct style of a window, by id.
// Id 0 is the empty style.
//
// An id is a slot of the table and the slot's generation: the styles no
// element holds any more (a dragged width, an animated pose a binding
// gave) are swept between frames (sweep), and their slots made again
// under a new generation, so that an id kept by mistake past its sweep
// never names another style.
//
// Styles are told apart by their bytes (styleLayout), their strings by
// their text: applying one costs about what the fluent methods of styles
// before 1.0 did, a compare of memory, where hashing and comparing a
// style field by field cost more than all else in making an element.
// Styles equal by == but not by their bytes (+0 and -0) take two ids,
// which make an element do nothing again (styleDiff).
type styleTable struct {
	// serial tells this table from all others, for the ids bundles keep
	// (bundleID): the low 32 bits of a count.
	serial uint64
	// sweepLive and sweepFree are sweep's, kept from sweep to sweep;
	// moving says keep points ids at the slots compaction moved their
	// styles to, rather than keeping them.
	sweepLive, sweepFree []bool
	moving               bool
	// ids finds styles by their hash (Style.hash): it maps a hash to the
	// last id with it, plus one, and same, by slot, to the id before it
	// with the same hash, plus one, 0 for none. A map keyed by Style
	// would link the hash Go makes for it, of each of its many fields,
	// into every app.
	ids  map[uint64]uint32
	same []uint32
	list []cstyle
	// meta holds a compact precomputed layout summary for each slot of list,
	// avoiding scattered reads across cstyle during hot layout passes.
	meta []layMeta
	// hashes are the hashes of the slots' styles, once hashed is
	// hashKnown: sweeps hash a style once. A style fresh made is hashed by
	// the second sweep that keeps it (hashYoung, then hashOld): one made
	// each frame, as a Dynamic's that moves, is gone before.
	hashes []uint64
	hashed []uint8
	// gens are the generations of the slots; free are the slots swept.
	gens []uint16
	free []uint32
	// grown counts the styles made since the last sweep, which sweeps
	// once it passes next.
	grown, next int
	// resolved maps a style id, states and a direction (resolveKey) to the id of the
	// style with its states' styles merged over it, its logical sides
	// made physical.
	resolved map[uint64]uint32
	// logical says a style with sides that swap right to left was made.
	logical bool
	// slop is the widest side of the hit slops of the styles made, 0 while
	// none has one: how far past its box an element may take the pointer,
	// which hit testing looks for elements within.
	slop float32
	// joined are the styles of states merged (join), by the two merged,
	// so that merging the same styles makes the same style, and one id:
	// a binding giving the same Hover over a widget's restyles nothing.
	// Sweeps empty it.
	joined map[[2]*cstyle]*cstyle
	// states are the styles of states, Enter and Exit the table's styles
	// point to, by their hash: a style interned points to these, so that
	// a Hover made anew, as a binding makes it each time it runs, is the
	// same Hover, and its style the same style. Sweeps keep those of the
	// styles kept.
	states map[uint64][]*cstyle
	// recent are the ids of the styles last interned, plus one, which a
	// style the same to the byte finds without hashing it: the thousand
	// rows given one style, or two, each one after the other.
	recent [4]uint32
	turn   uint8
	// pairs are merges (merged), compositions (engine.composeStyle) and
	// diffs (diff) of two ids, by the two: what a thousand rows each make
	// again. Sweeps empty it, and a change of the theme's spacing
	// (composedAt) or radius (composedRadius) its compositions.
	pairs                      *[256]stylePair
	composedAt, composedRadius float32
	// rowBase, zstackBase and spacerBase cache the base style IDs of Row,
	// ZStack and Spacer. Sweeps clear them.
	rowBase, zstackBase, spacerBase uint32
	// attrCache caches interned style IDs for short lists of constant
	// plain/bundle attributes passed to Element.Style. Sweeps clear it.
	attrCache *[attrCacheSize]attrCacheEntry
	// scratch are styles attributes are decoded into, taken (take) up to
	// taken; evalScratch holds zeroed styles for BindEval, cleared by set
	// units on giveEval rather than zeroing the full cstyle each time.
	scratch     []*cstyle
	taken       int
	evalScratch []*cstyle
	evalTaken   int
}

const (
	attrCacheSize = 256
	attrCacheMax  = 6
)

type attrCacheEntry struct {
	n     uint8
	id    uint32 // interned style ID + 1 (0 = empty)
	attrs [attrCacheMax]style.Attr
}

// A stylePair is an entry of styleTable.pairs: what op made of a and b,
// an id or styleDiff's bits, plus one.
type stylePair struct {
	a, b, op, id uint32
}

// The ops of stylePair.
const (
	pairMerge uint32 = iota
	pairCompose
	pairDiff
)

// An id's low styleSlotBits are its slot, the rest its generation.
const (
	styleSlotBits = 22
	styleSlotMask = 1<<styleSlotBits - 1
	styleGenMask  = 1<<(32-styleSlotBits) - 1
	// styleSweepAt is the fewest styles made between sweeps.
	styleSweepAt = 4096
)

// styleTables counts the style tables made, for their serial numbers.
var styleTables atomic.Uint64

func newStyleTable() styleTable {
	var empty cstyle
	return styleTable{serial: styleTables.Add(1) & (1<<32 - 1), ids: map[uint64]uint32{empty.hash(): 1}, same: []uint32{0}, list: []cstyle{empty},
		meta: []layMeta{{}}, hashes: []uint64{empty.hash()}, hashed: []uint8{hashKnown}, gens: []uint16{0}, next: styleSweepAt, resolved: map[uint64]uint32{}, pairs: new([256]stylePair), composedAt: 1}
}

// merge copies the units o sets over s, the styles of its states joined
// into those of s the same each time for the same two (joined).
func (t *styleTable) merge(s, o *cstyle) { sa.Merge(s.p(), o.p(), t) }

// Join returns the style of a state, o over a, for styleattr.Merge: o
// where a is nil, empty or o and where o is empty, else the two merged,
// the same style each time for the same two.
func (t *styleTable) Join(a, o unsafe.Pointer) unsafe.Pointer {
	if j, ok := sa.JoinTrivial(a, o); ok {
		return j
	}
	return unsafe.Pointer(t.join((*cstyle)(a), (*cstyle)(o)))
}

// canonStates points the states of s, its Enter and Exit, to the table's
// styles equal to them (states).
func (t *styleTable) canonStates(s *cstyle) {
	sa.EachState(s.p(), func(at *unsafe.Pointer) {
		if *at != nil {
			*at = unsafe.Pointer(t.canonState((*cstyle)(*at)))
		}
	})
}

// canonState returns the table's style of a state equal to *o, made a
// copy of *o if it has none.
func (t *styleTable) canonState(o *cstyle) *cstyle {
	c := *o
	c.canon()
	h := c.hash()
	for _, k := range t.states[h] {
		if k == o || k.equal(&c) {
			return k
		}
	}
	k := new(cstyle)
	*k = c
	if t.states == nil {
		t.states = map[uint64][]*cstyle{}
	}
	t.states[h] = append(t.states[h], k)
	return k
}

// keepState keeps o, the style of a state of a style a sweep keeps, the
// table's.
func (t *styleTable) keepState(o *cstyle) {
	if o == nil {
		return
	}
	h := o.hash()
	if !slices.Contains(t.states[h], o) {
		if t.states == nil {
			t.states = map[uint64][]*cstyle{}
		}
		t.states[h] = append(t.states[h], o)
	}
}

// join returns o merged over a, the same style each time for the same
// two.
func (t *styleTable) join(a, o *cstyle) *cstyle {
	k := [2]*cstyle{a, o}
	if m, ok := t.joined[k]; ok {
		return m
	}
	m := new(cstyle)
	*m = *a
	m.mergeOwn(o) // a state's style has none of its own
	if t.joined == nil {
		t.joined = map[[2]*cstyle]*cstyle{}
	}
	t.joined[k] = m
	return m
}

// pair returns the entry of pairs for op of a and b, which holds what op
// made of them when its id is not 0.
func (t *styleTable) pair(a, b, op uint32) *stylePair {
	h := (a*0x9e3779b1 ^ b*0x85ebca77 ^ op*0xc2b2ae3d) >> 24
	p := &t.pairs[h]
	if p.a != a || p.b != b || p.op != op {
		*p = stylePair{a: a, b: b, op: op}
	}
	return p
}

// merged returns the id of the style of b merged over that of a, as
// merge.
func (t *styleTable) merged(a, b uint32) uint32 {
	p := t.pair(a, b, pairMerge)
	if p.id == 0 {
		m := *t.get(a)
		t.merge(&m, t.get(b))
		p.id = t.internp(&m) + 1
	}
	return p.id - 1
}

// diff returns what an element must do again when its style goes from
// the style of a to that of b (styleDiff).
func (t *styleTable) diff(a, b uint32) uint32 {
	p := t.pair(a, b, pairDiff)
	if p.id == 0 {
		p.id = styleDiff(t.get(a), t.get(b)) + 1
	}
	return p.id - 1
}

// intern returns the id of s.
func (t *styleTable) intern(s cstyle) uint32 { return t.internp(&s) }

// internp returns the id of *s, which it copies. It may zero the padding
// of *s (canon).
func (t *styleTable) internp(s *cstyle) uint32 {
	for _, r := range t.recent {
		if r != 0 && sameBytes(s, &t.list[(r-1)&styleSlotMask]) {
			return r - 1
		}
	}
	id := t.find(s)
	t.recent[t.turn%uint8(len(t.recent))] = id + 1
	t.turn++
	return id
}

// find returns the id of *s, making one if no style is equal to it. It
// zeroes the padding of *s (canon).
func (t *styleTable) find(s *cstyle) uint32 {
	s.canon()
	t.canonStates(s)
	h := s.hash()
	for i := t.ids[h]; i != 0; i = t.same[(i-1)&styleSlotMask] {
		if s.equal(&t.list[(i-1)&styleSlotMask]) {
			return i - 1
		}
	}
	id := t.add(s, t.ids[h])
	t.ids[h] = id + 1
	t.hashes[id&styleSlotMask], t.hashed[id&styleSlotMask] = h, hashKnown
	return id
}

// How far a slot's style is hashed (styleTable.hashed).
const (
	hashYoung uint8 = iota // made since the last sweep, by fresh
	hashOld                // kept by a sweep, not hashed
	hashKnown              // in hashes
	hashOwn                // a binding's own (own), never hashed
)

// add puts *s in a slot of its own and returns its id, linked to same,
// the id plus one of the last style with its hash (0 for none, for one
// that no hash finds).
func (t *styleTable) add(s *cstyle, same uint32) uint32 {
	slot := t.reserve()
	t.list[slot] = *s
	return t.commit(slot, same)
}

// reserve returns a slot for a style, empty, which commit makes the
// style's or unreserve frees again.
func (t *styleTable) reserve() uint32 {
	if n := len(t.free); n > 0 {
		slot := t.free[n-1]
		t.free = t.free[:n-1]
		// Swept slots are empty (sweep).
		return slot
	}
	slot := uint32(len(t.list))
	if slot > styleSlotMask {
		panic("ui: more than 4M distinct styles in a window")
	}
	t.list = append(t.list, cstyle{})
	t.meta = append(t.meta, layMeta{})
	t.same = append(t.same, 0)
	t.hashes = append(t.hashes, 0)
	t.hashed = append(t.hashed, hashYoung)
	if int(slot) == len(t.gens) {
		// A slot cut off (cut) keeps its generation.
		t.gens = append(t.gens, 0)
	}
	return slot
}

// unreserve frees a slot reserve returned, which held no style: no id
// of it was given out.
func (t *styleTable) unreserve(slot uint32) {
	t.list[slot] = cstyle{}
	t.meta[slot] = layMeta{}
	t.free = append(t.free, slot)
}

// commit returns the id of the style in the slot reserve returned, linked
// to same as add links it.
func (t *styleTable) commit(slot, same uint32) uint32 {
	if !t.logical && t.list[slot].anyLogical() {
		t.logical = true
	}
	t.updateMeta(slot)
	t.same[slot], t.hashed[slot] = same, hashYoung
	t.grown++
	return slot | uint32(t.gens[slot])<<styleSlotBits
}

// fresh returns an id holding *s without looking for an equal style, for
// a style made anew each time a binding runs (a Dynamic's, dynamicID),
// which no other element has: its padding is zeroed once a sweep keeps
// it, and it is hashed once a second does. Equal styles may then have two ids,
// which restyling tells apart by what they hold (styleDiff).
func (t *styleTable) fresh(s *cstyle) uint32 {
	t.canonStates(s)
	return t.add(s, 0)
}

// own returns the id of a style holding *s that a binding's layer alone
// holds, changed in place each time it runs: id, the one it returned
// before, while it lasts, else one made now. No hash finds it, as no
// other style is the same for long: the value of a property that changes
// each frame, which a style made anew each time would make as many
// styles to sweep.
func (t *styleTable) own(id uint32, s *cstyle) uint32 {
	id, _ = t.ownChanged(id, s)
	return id
}

// ownChanged is own, also reporting whether the layer's style changed.
// An own layer only feeds mergeLayers and is never an element's rstyle, so
// layout never reads its meta and updateMeta is skipped.
func (t *styleTable) ownChanged(id uint32, s *cstyle) (uint32, bool) {
	if id != 0 && t.valid(id) && t.hashed[id&styleSlotMask] == hashOwn {
		slot := id & styleSlotMask
		o := &t.list[slot]
		if mo, ms := sa.Mask(o.p()), sa.Mask(s.p()); *mo == *ms && !sa.HasStates(s.p()) {
			// The same units, the only bytes either holds (an attribute
			// writes the units it marks), and no states: those alone
			// compared and copied, not all of a style.
			if setUnits(o, s, ms) {
				if !t.logical && o.logical() {
					t.logical = true
				}
				return id, true
			}
			return id, false
		}
		if !o.equal(s) {
			if sa.HasStates(s.p()) {
				t.canonStates(s)
			}
			*o = *s
			if !t.logical && o.anyLogical() {
				t.logical = true
			}
			return id, true
		}
		return id, false
	}
	return t.addOwn(s), true
}

// addOwn puts *s into a new hashOwn slot for a binding's layer without
// computing layMeta, which layout only reads on resolved element styles.
func (t *styleTable) addOwn(s *cstyle) uint32 {
	if sa.HasStates(s.p()) {
		t.canonStates(s)
	}
	slot := t.reserve()
	t.list[slot] = *s
	if !t.logical && t.list[slot].anyLogical() {
		t.logical = true
	}
	t.same[slot], t.hashed[slot] = 0, hashOwn
	t.grown++
	return slot | uint32(t.gens[slot])<<styleSlotBits
}

// setUnits copies the units of mask m from s to o, and reports whether
// any differed.
func setUnits(o, s *cstyle, m *[sa.MaskWords]uint64) bool {
	changed := false
	for w, bitsOf := range m {
		for ; bitsOf != 0; bitsOf &= bitsOf - 1 {
			if sa.CopyChanged(o.p(), s.p(), uint(w*64+bits.TrailingZeros64(bitsOf))) {
				changed = true
			}
		}
	}
	return changed
}

// sweepStyles frees the styles no element holds, between frames, but
// for those the inspector keeps the ids of (its edits').
func (e *engine) sweepStyles() {
	e.styles.sweep(func(t *styleTable) {
		e.eachStyleID()
		if inspectorBuilt && e.insp != nil {
			e.insp.keepStyles(t)
		}
	})
}

// A styleHolder keeps style IDs that elements may not hold, such as a
// list's row styles or a drag preview's look. It passes each to keep.
type styleHolder interface {
	eachStyleID(t *styleTable)
}

// keep keeps the style of *id through a sweep or, compacting (moving),
// points *id at the slot its style moved to.
func (t *styleTable) keep(id *uint32) {
	slot := *id & styleSlotMask
	if slot >= uint32(len(t.list)) || t.gens[slot] != uint16(*id>>styleSlotBits) {
		return
	}
	if !t.moving {
		t.sweepLive[slot] = true
	} else if to := t.same[slot]; t.sweepFree[slot] && to != 0 {
		*id = to - 1
	}
}

// eachStyleID passes each id of a style the window holds to keep, but
// the inspector's: its elements' and their layers', and those of the
// widgets, views and gestures that keep their own (styleHolder). A sweep
// keeps them, and compaction moves them (compactStyles).
func (e *engine) eachStyleID() {
	t := &e.styles
	if e.gesture != nil {
		e.gesture.eachStyleID(t)
	}
	for i := range e.nodes {
		n := &e.nodes[i]
		t.keep(&n.base)
		t.keep(&n.app)
		t.keep(&n.style)
		t.keep(&n.rstyle)
		x := e.ext[i]
		if x == nil {
			continue
		}
		if n.styled == appLayers {
			for k, l := range x.layers {
				id := uint32(l)
				t.keep(&id)
				x.layers[k] = l&^(layerBound-1) | uint64(id)
			}
		}
		if h, ok := x.widget.(styleHolder); ok {
			h.eachStyleID(t)
		}
		if h, ok := x.virt.(styleHolder); ok {
			h.eachStyleID(t)
		}
	}
}

// restStyles has a window at rest keep about the memory of the styles it
// shows, at idle, on the main thread: it sweeps, freeing what the next
// sweep would wait for more styles to be made to free, as those of the
// elements freed since the last (tidy), and where over half of the table
// is then free, packs the styles held low (compactStyles) and cuts the
// free end off (cut). Never inside a frame, an event's handling, a
// Dynamic's remaking or before a flush's layers merge, where ids are held
// in variables: those end in a frame, which has idle run again. (No code
// of the window keeps an id in a variable across a callback of the app's
// otherwise, which a nested run loop could have idle run under.) Kept
// from resting so, as by a modal's run loop, it waits for the next idle.
func (e *engine) restStyles() {
	if e.inFrame || e.handling > 0 || e.replacing != 0 || len(e.layersDue) != 0 {
		if t, ok := e.host.(tidyHost); ok {
			t.tidyLater()
		}
		return
	}
	t := &e.styles
	e.sweepStyles()
	packed, moved := e.compactStyles()
	if !packed {
		return
	}
	if moved {
		// It frees the slots the styles moved from.
		e.sweepStyles()
	}
	// The styles held are below the free slots now: those go.
	end := len(t.list) - len(t.free)
	t.free = slices.DeleteFunc(t.free, func(slot uint32) bool { return int(slot) >= end })
	t.cut(end)
}

// compactStyles moves the styles held in slots above the table's lowest
// free ones into those, where over half of it is free, and points their
// holders at them (eachStyleID): the sweep after frees the slots left. It
// reports whether it packed the table so, those held below those free,
// and whether it moved any. Nothing moves while the inspector keeps ids
// of its edits.
//
// Other ids of a slot moved are of the table before: it takes a new
// serial, so that a bundle's (bundleID) and a binding's last (restyled)
// name no style of it, whatever the slot's generation comes to, and the
// ping-pong slots (dynamicID, mergeLayers) start anew, as their element
// holds neither. A bound layer's own style (own) is the element's.
func (e *engine) compactStyles() (packed, moved bool) {
	t := &e.styles
	n := len(t.list)
	if n <= 256 || 2*len(t.free) <= n || inspectorBuilt && e.insp != nil && e.insp.keepsStyles() {
		return false, false
	}
	free := slices.Grow(t.sweepFree[:0], n)[:n]
	t.sweepFree = free
	clear(free)
	for _, slot := range t.free {
		free[slot], t.same[slot] = true, 0
	}
	lo := 1
	for hi := n - 1; hi > lo; hi-- {
		if free[hi] {
			continue
		}
		for lo < hi && !free[lo] {
			lo++
		}
		if lo == hi {
			break
		}
		t.list[lo], t.meta[lo] = t.list[hi], t.meta[hi]
		t.hashes[lo], t.hashed[lo] = t.hashes[hi], t.hashed[hi]
		// A free slot's same is the new id of the style it held, plus
		// one (keep): the sweep after makes it again.
		free[lo], free[hi] = false, true
		t.same[hi] = uint32(lo) | uint32(t.gens[lo])<<styleSlotBits + 1
		moved = true
	}
	if !moved {
		// The free slots are all above those held already.
		return true, false
	}
	t.free = slices.DeleteFunc(t.free, func(slot uint32) bool { return !free[slot] })
	t.moving = true
	e.eachStyleID()
	t.moving = false
	t.serial = styleTables.Add(1) & (1<<32 - 1)
	return true, true
}

// cut drops the slots of the list from n on, all free and empty, and
// gives back its arrays where under a quarter of them is in use, 940
// bytes a slot. The slots' generations stay (gens keeps its length), so
// that ids of them kept name no style when reserve makes them again.
func (t *styleTable) cut(n int) {
	if c := cap(t.list); c > 256 && n < c/4 {
		t.list = append(make([]cstyle, 0, 2*n), t.list[:n]...)
		t.meta = append(make([]layMeta, 0, 2*n), t.meta[:n]...)
		t.same = append(make([]uint32, 0, 2*n), t.same[:n]...)
		t.hashes = append(make([]uint64, 0, 2*n), t.hashes[:n]...)
		t.hashed = append(make([]uint8, 0, 2*n), t.hashed[:n]...)
		t.sweepLive, t.sweepFree = nil, nil
		return
	}
	t.list, t.meta, t.same = t.list[:n], t.meta[:n], t.same[:n]
	t.hashes, t.hashed = t.hashes[:n], t.hashed[:n]
}

// due reports whether enough styles were made since the last sweep to
// sweep again.
func (t *styleTable) due() bool { return t.grown > t.next }

// sweep frees the styles of the ids that no element or view holds (held,
// which passes each to keep), and the resolved styles of
// those, between frames, when no id is held in a variable. It keeps the
// table within twice the styles held, and the new styles made between
// sweeps.
func (t *styleTable) sweep(held func(t *styleTable)) {
	live := slices.Grow(t.sweepLive[:0], len(t.list))[:len(t.list)]
	t.sweepLive = live
	clear(live)
	live[0] = true // the empty style's
	held(t)
	// A resolved style lives while what it was resolved from does and an
	// element shows it.
	alive := func(id uint32) bool {
		slot := id & styleSlotMask
		return live[slot] && t.gens[slot] == uint16(id>>styleSlotBits)
	}
	for k, r := range t.resolved {
		if !alive(uint32(k>>resolveIDShift)) || !alive(r) {
			delete(t.resolved, k)
		}
	}
	free := slices.Grow(t.sweepFree[:0], len(t.list))[:len(t.list)]
	t.sweepFree = free
	clear(free)
	for _, slot := range t.free {
		free[slot] = true
	}
	clear(t.ids)
	clear(t.joined)
	clear(t.states)
	t.recent = [4]uint32{}
	clear(t.pairs[:])
	t.rowBase, t.zstackBase, t.spacerBase = 0, 0, 0
	if t.attrCache != nil {
		clear(t.attrCache[:])
	}
	n := 0
	for slot := range t.list {
		switch {
		case free[slot]:
			continue
		case !live[slot]:
			t.list[slot] = cstyle{} // drops what it points to
			t.meta[slot] = layMeta{}
			// A new generation now, so that ids of it kept (a bundle's,
			// bundleID) name no style.
			t.gens[slot] = (t.gens[slot] + 1) & styleGenMask
			t.free = append(t.free, uint32(slot))
			continue
		}
		n++
		sa.EachState(t.list[slot].p(), func(at *unsafe.Pointer) { t.keepState((*cstyle)(*at)) })
		switch t.hashed[slot] {
		case hashYoung:
			// What fresh made, kept once: hashed if the next sweep keeps
			// it too, its padding zeroed now.
			t.list[slot].canon()
			t.hashed[slot], t.same[slot] = hashOld, 0
			continue
		case hashOwn:
			t.list[slot].canon()
			t.same[slot] = 0
			continue
		case hashOld:
			t.hashes[slot], t.hashed[slot] = t.list[slot].hash(), hashKnown
		}
		h := t.hashes[slot]
		t.same[slot] = t.ids[h]
		t.ids[h] = uint32(slot) | uint32(t.gens[slot])<<styleSlotBits + 1
	}
	t.grown, t.next = 0, max(styleSweepAt, n)
}

// styleWord is the size of the words a Style is made of, a pointer's:
// 8 bytes, or 4 on 32-bit targets.
const styleWord = unsafe.Sizeof(uintptr(0))

// styleWords is the size of a Style in words.
const styleWords = unsafe.Sizeof(cstyle{}) / styleWord

// styleLayout is where a Style holds its value, from its type: which
// bytes of a word are padding between fields (canon zeroes them), where
// its strings are, which compare by their text, and the spans of bytes
// between them. Pointers and interfaces compare by address, as == takes
// them.
var styleLayout = func() (l struct {
	// pads are the words with padding, and the bits of their fields'.
	pads []stylePad
	// strs are the offsets of the strings; spans the bytes between them.
	strs  []uintptr
	spans [][2]uintptr
	// strWords are where the strings' words go in hash's lanes.
	strWords []styleLane
}) {
	if unsafe.Sizeof(cstyle{})%styleWord != 0 || unsafe.Alignof(cstyle{}) < styleWord {
		panic("ui: Style is not made of whole words")
	}
	var mask [styleWords]uintptr
	var walk func(t reflect.Type, at uintptr)
	walk = func(t reflect.Type, at uintptr) {
		switch t.Kind() {
		case reflect.Struct:
			for i := range t.NumField() {
				f := t.Field(i)
				walk(f.Type, at+f.Offset)
			}
			return
		case reflect.Array:
			for i := range t.Len() {
				walk(t.Elem(), at+uintptr(i)*t.Elem().Size())
			}
			return
		case reflect.String:
			l.strs = append(l.strs, at)
		case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
			reflect.Float32, reflect.Float64, reflect.Pointer, reflect.Interface, reflect.UnsafePointer:
		default:
			panic("ui: a Style holds a " + t.String())
		}
		for b := at; b < at+t.Size(); b++ {
			mask[b/styleWord] |= 0xff << (b % styleWord * 8)
		}
	}
	walk(reflect.TypeFor[cstyle](), 0)
	for i, m := range mask {
		if m != ^uintptr(0) {
			l.pads = append(l.pads, stylePad{uint32(i), m})
		}
	}
	from := uintptr(0)
	for _, at := range l.strs {
		l.spans = append(l.spans, [2]uintptr{from, at})
		from = at + unsafe.Sizeof("")
		for w := at / styleWord; w < from/styleWord; w++ {
			l.strWords = append(l.strWords, styleWordAt(int(w)))
		}
	}
	l.spans = append(l.spans, [2]uintptr{from, unsafe.Sizeof(cstyle{})})
	return l
}()

// A stylePad is a word of a Style with padding: its index, and the bits
// of the fields in it.
type stylePad struct {
	i    uint32
	keep uintptr
}

// A styleLane is where a word of a Style goes in hash: its lane, and how
// far later words of the lane turn it.
type styleLane struct {
	lane, rot int
}

// styleWordAt returns where word i goes in hash's lanes.
func styleWordAt(i int) styleLane {
	steps := (int(styleWords) - 1 - i) / 8 // the lane's words after it
	return styleLane{i % 8, steps * 7 % 64}
}

// words returns the words of s.
func (s *cstyle) words() *[styleWords]uintptr { return (*[styleWords]uintptr)(unsafe.Pointer(s)) }

// canon zeroes the padding between the fields of s, which copies of a
// style made field by field may not have kept zero, so that equal styles
// have the same bytes, but for the addresses of their strings.
func (s *cstyle) canon() {
	w := s.words()
	for _, p := range styleLayout.pads {
		w[p.i] &= p.keep
	}
}

// sameBytes reports whether a and b are the same to the byte, and so
// equal.
func sameBytes(a, b *cstyle) bool {
	return unsafe.String((*byte)(unsafe.Pointer(a)), unsafe.Sizeof(*a)) ==
		unsafe.String((*byte)(unsafe.Pointer(b)), unsafe.Sizeof(*b))
}

// equal reports whether s and o, both canon, are equal: the same bytes
// but for their strings, which have the same text.
func (s *cstyle) equal(o *cstyle) bool {
	if sameBytes(s, o) {
		return true
	}
	a, b := unsafe.Pointer(s), unsafe.Pointer(o)
	for _, sp := range styleLayout.spans {
		n := sp[1] - sp[0]
		if unsafe.String((*byte)(unsafe.Add(a, sp[0])), n) != unsafe.String((*byte)(unsafe.Add(b, sp[0])), n) {
			return false
		}
	}
	for _, at := range styleLayout.strs {
		if *(*string)(unsafe.Add(a, at)) != *(*string)(unsafe.Add(b, at)) {
			return false
		}
	}
	return true
}

// hash returns a hash of s, canon: of its bytes, and its strings' text
// in place of their addresses, so that equal styles hash the same.
//
// It folds the words into eight lanes, turning each lane as it goes, at
// a cycle a word, then mixes the lanes; equal styles hash the same, and
// the table compares those that collide.
func (s *cstyle) hash() uint64 {
	w := s.words()
	var a, b, c, d, e, f, g, h uint64
	i := 0
	for ; i+8 <= len(w); i += 8 {
		a = bits.RotateLeft64(a, 7) ^ uint64(w[i])
		b = bits.RotateLeft64(b, 7) ^ uint64(w[i+1])
		c = bits.RotateLeft64(c, 7) ^ uint64(w[i+2])
		d = bits.RotateLeft64(d, 7) ^ uint64(w[i+3])
		e = bits.RotateLeft64(e, 7) ^ uint64(w[i+4])
		f = bits.RotateLeft64(f, 7) ^ uint64(w[i+5])
		g = bits.RotateLeft64(g, 7) ^ uint64(w[i+6])
		h = bits.RotateLeft64(h, 7) ^ uint64(w[i+7])
	}
	lanes := [8]uint64{a, b, c, d, e, f, g, h}
	for ; i < len(w); i++ {
		lanes[i%8] = bits.RotateLeft64(lanes[i%8], 7) ^ uint64(w[i])
	}
	// The strings by their text: their words, which fold in as any
	// other, folded out.
	for k, at := range styleLayout.strs {
		p := unsafe.Add(unsafe.Pointer(s), at)
		for j, sw := range styleLayout.strWords[2*k : 2*k+2] {
			lanes[sw.lane&7] ^= bits.RotateLeft64(uint64(*(*uintptr)(unsafe.Add(p, styleWord*uintptr(j)))), sw.rot)
		}
		if str := *(*string)(p); str != "" {
			lanes[k&7] ^= uint64(len(str)) | uint64(str[0])<<32 | uint64(str[len(str)/2])<<40 | uint64(str[len(str)-1])<<48
		}
	}
	mix := func(x, y uint64) uint64 {
		hi, lo := bits.Mul64(x^0xa0761d6478bd642f, y^0xe7037ed1a0b428db)
		return hi ^ lo
	}
	return mix(mix(lanes[0], lanes[1])^mix(lanes[2], lanes[3]), mix(lanes[4], lanes[5])^mix(lanes[6], lanes[7]))
}

// valid reports whether id names a style of the table, not one swept.
func (t *styleTable) valid(id uint32) bool {
	slot := id & styleSlotMask
	// A slot swept takes its next generation as it is; one cut off at
	// rest (cut) is past the list, though its generation stays.
	return slot < uint32(len(t.list)) && uint32(t.gens[slot]) == id>>styleSlotBits
}

// get returns the style of an id.
func (t *styleTable) get(id uint32) *cstyle { return &t.list[id&styleSlotMask] }

// radii returns the radii of the element's corners, in DIPs, from the
// top left clockwise: its Corners', or its Radius for each.
func (s *cstyle) radii() [4]float32 {
	if s.Corners.IsSet() {
		return s.Corners.Radii()
	}
	return [4]float32{s.Radius, s.Radius, s.Radius, s.Radius}
}

// hasStates reports whether the style changes with any of states.
func (s *cstyle) hasStates(states uint16) bool {
	return states&uint16(stateHover) != 0 && s.Hover != nil ||
		states&uint16(statePressed) != 0 && s.Pressed != nil ||
		states&uint16(stateFocused|stateFocusVisible) != 0 && s.Focused != nil ||
		states&uint16(stateFocusVisible) != 0 && s.FocusVisible != nil ||
		states&uint16(stateDisabled) != 0 && s.Disabled != nil ||
		states&uint16(stateChecked) != 0 && s.Checked != nil ||
		states&uint16(stateInvalid) != 0 && s.Invalid != nil ||
		states&^0xff != 0 && s.groupStyled() ||
		states&uint16(stateFocusWithin) != 0 && s.FocusWithin != nil
}

// groupStyled reports whether the style has styles of its group's states.
func (s *cstyle) groupStyled() bool {
	return s.GroupHover != nil || s.GroupPressed != nil || s.GroupFocusWithin != nil
}

// logical reports whether the style has sides that swap right to left:
// logical edges, Start or End.
func (s *cstyle) logical() bool {
	return s.Start != 0 || s.End != 0 || s.Padding.IsLogical() || s.Margin.IsLogical() || s.Borders.IsLogical() || s.HitSlop.IsLogical()
}

// anyLogical reports whether the style or one of its states' has sides
// that swap right to left.
func (s *cstyle) anyLogical() bool {
	if s.logical() {
		return true
	}
	if !sa.HasStates(s.p()) {
		return false
	}
	for _, st := range [...]*cstyle{s.Hover, s.Pressed, s.Focused, s.FocusVisible, s.Disabled, s.Checked, s.Invalid,
		s.FocusWithin, s.GroupHover, s.GroupPressed, s.GroupFocusWithin} {
		if st != nil && st.logical() {
			return true
		}
	}
	return false
}

// physical puts the logical sides of s where they go, right to left
// (rtl) or left to right: Start and End on Left and Right.
func (s *cstyle) physical(rtl bool) {
	s.Padding, s.Margin, s.Borders, s.HitSlop = s.Padding.Physical(rtl), s.Margin.Physical(rtl), s.Borders.Physical(rtl), s.HitSlop.Physical(rtl)
	start, end := &s.Left, &s.Right
	su, eu := uint(sa.ULeft), uint(sa.URight)
	if rtl {
		start, end, su, eu = end, start, eu, su
	}
	if s.has(sa.UStart) {
		*start = s.Start
		sa.Mark(s.p(), su)
	}
	if s.has(sa.UEnd) {
		*end = s.End
		sa.Mark(s.p(), eu)
	}
	sa.Unset(s.p(), sa.UStart)
	sa.Unset(s.p(), sa.UEnd)
}

// resolveKey is the key of a resolved style (styleTable.resolved): the
// style's id over its states, over whether it was resolved right to left.
const resolveIDShift = 1 + 16

func resolveKey(id uint32, states uint16, rtl bool) uint64 {
	k := uint64(id)<<resolveIDShift | uint64(states)<<1
	if rtl {
		k |= 1
	}
	return k
}

// resolve returns the id of the style of id with the styles of states
// merged over it, its logical sides put where they go right to left (rtl)
// or left to right.
func (t *styleTable) resolve(id uint32, states uint16, rtl bool) uint32 {
	s := &t.list[id&styleSlotMask]
	logical := t.logical && s.anyLogical()
	if (states == 0 || !s.hasStates(states)) && !logical {
		return id
	}
	key := resolveKey(id, states, logical && rtl)
	if r, ok := t.resolved[key]; ok {
		return r
	}
	m := *s
	// The group's states first, the element's own over them.
	for _, st := range [...]struct {
		on    bool
		style *cstyle
	}{
		{states&stateGroupFocusWithin != 0, s.GroupFocusWithin},
		{states&stateGroupHover != 0, s.GroupHover},
		{states&stateGroupPressed != 0, s.GroupPressed},
		{states&uint16(stateFocusWithin) != 0, s.FocusWithin},
		{states&uint16(stateHover) != 0, s.Hover},
		{states&uint16(statePressed) != 0, s.Pressed},
		{states&uint16(stateFocused) != 0, s.Focused},
		{states&uint16(stateFocusVisible) != 0, s.FocusVisible},
		{states&uint16(stateDisabled) != 0, s.Disabled},
		{states&uint16(stateChecked) != 0, s.Checked},
		{states&uint16(stateInvalid) != 0, s.Invalid},
	} {
		if st.on && st.style != nil {
			m.mergeOwn(st.style)
		}
	}
	sa.DropStates(m.p())
	if logical {
		m.physical(rtl)
	}
	r := t.intern(m)
	t.resolved[key] = r
	t.grown++
	return r
}

// What a change of style makes the element do again.
const (
	dirtyLayout uint32 = 1 << iota
	dirtyText
	dirtyPaint
	dirtyAccess
	// dirtyInherit says the text properties its descendants inherit
	// changed.
	dirtyInherit
	// dirtyWindow says a virtual container (virtual.go) must place its
	// rows again: it scrolled, its items changed, or a row in it laid out
	// anew. Unlike dirtyLayout it does not climb as layout, as the
	// container's own size does not follow its rows': its ancestors get
	// only the high bit, which leads the layout pass down to it.
	dirtyWindow
	// dirtyRedraw says the node paints anew, as dirtyPaint does, but
	// what it renders into a layer of its own (Effect, Cache, Blur, a
	// group's fade) stays: its effect, its pose, its opacity or its blur
	// changed, or Repaint asked for its Draw, which a layer keeps. Its
	// ancestors get dirtyPaint's high bit.
	dirtyRedraw
)

// growIn returns the share of the room left the element takes in a parent
// laying out in rows (row) or in a column.
func (s *cstyle) growIn(row bool) float32 {
	if row && s.yieldGrow&1 != 0 || !row && s.yieldGrow&2 != 0 {
		return 0
	}
	return s.Grow
}

// styleDiff returns what the element must do again when its style goes
// from a to b.
func styleDiff(a, b *cstyle) uint32 {
	if a == b {
		return 0
	}
	var d uint32
	if a.Left != b.Left || a.Top != b.Top || a.Width != b.Width || a.Height != b.Height ||
		a.Direction != b.Direction ||
		a.MinWidth != b.MinWidth || a.MinHeight != b.MinHeight || a.MaxWidth != b.MaxWidth ||
		a.MaxHeight != b.MaxHeight || a.Padding != b.Padding || a.Gap != b.Gap || a.Grow != b.Grow || a.yieldGrow != b.yieldGrow ||
		a.GapX != b.GapX || a.GapY != b.GapY || a.Wrap != b.Wrap || a.AlignContent != b.AlignContent ||
		a.Columns != b.Columns || a.Rows != b.Rows || a.AutoRows != b.AutoRows || a.AutoColumns != b.AutoColumns ||
		a.AutoFlow != b.AutoFlow || a.Order != b.Order || a.JustifyItems != b.JustifyItems ||
		a.JustifySelf != b.JustifySelf || a.ColumnStart != b.ColumnStart || a.RowStart != b.RowStart ||
		a.ColumnSpan != b.ColumnSpan || a.RowSpan != b.RowSpan ||
		a.NoShrink != b.NoShrink || a.Basis != b.Basis || a.Shrink != b.Shrink || a.Align != b.Align || a.Justify != b.Justify ||
		a.AlignSelf != b.AlignSelf || a.Position != b.Position ||
		a.Right != b.Right || a.Bottom != b.Bottom || a.Overflow != b.Overflow ||
		a.BorderWidth != b.BorderWidth || a.Collapse != b.Collapse ||
		a.Reverse != b.Reverse || a.Margin != b.Margin || a.WrapReverse != b.WrapReverse ||
		a.AspectRatio != b.AspectRatio || a.Start != b.Start || a.End != b.End || a.Attach != b.Attach ||
		a.Borders != b.Borders || a.SnapAlign != b.SnapAlign ||
		a.SnapAlignX != b.SnapAlignX || a.SnapAlignY != b.SnapAlignY {
		d |= dirtyLayout | dirtyPaint
	}
	// The units of text, side by side from Font to CaretWidth: skip the
	// byte comparison when neither style sets any text unit.
	if (a.hasAny(textUnitsMask) || b.hasAny(textUnitsMask)) && !sameRange(a, b, sa.OffFont, sa.OffHover) {
		d |= textDiff(a, b)
	}
	if d&dirtyPaint == 0 && (a.Background != b.Background || a.BorderColor != b.BorderColor || a.Radius != b.Radius ||
		a.Shadow != b.Shadow || a.Opacity != b.Opacity || a.Cursor != b.Cursor || a.Pose != b.Pose || a.Transforms != b.Transforms ||
		a.Corners != b.Corners || !sameValue(a.Gradient, b.Gradient) || !sameValue(a.BorderGradient, b.BorderGradient) ||
		a.Shadows != b.Shadows || a.ClipInset != b.ClipInset ||
		a.BackfaceHidden != b.BackfaceHidden || a.Blur != b.Blur || a.BorderStyle != b.BorderStyle ||
		a.ZIndex != b.ZIndex) {
		d |= dirtyPaint
	}
	if a.Invisible != b.Invisible {
		d |= dirtyPaint | dirtyAccess | dirtyInherit
	}
	// Units read as set or not, not only by value: an explicit zero
	// differs from none (s.GapX(0) over Gap, s.Italic(false) over an
	// ancestor's italics).
	if masked(a, b, &hasLayout) {
		d |= dirtyLayout | dirtyPaint
	}
	if masked(a, b, &hasText) {
		d |= dirtyText | dirtyLayout | dirtyPaint | dirtyInherit
	}
	if masked(a, b, &hasTextPaint) {
		d |= dirtyPaint | dirtyInherit
	}
	return d
}

// textDiff is styleDiff of the units of text.
func textDiff(a, b *cstyle) uint32 {
	var d uint32
	if a.Font != b.Font || a.FontSize != b.FontSize || a.FontWeight != b.FontWeight ||
		a.Italic != b.Italic || a.LineHeight != b.LineHeight || a.LetterSpacing != b.LetterSpacing ||
		a.TextAlign != b.TextAlign || a.MaxLines != b.MaxLines || a.NoWrap != b.NoWrap || a.SingleLine != b.SingleLine ||
		a.FixedLineHeight != b.FixedLineHeight || a.FontFeatures != b.FontFeatures || a.TabSize != b.TabSize ||
		a.Balance != b.Balance || a.Pretty != b.Pretty || a.BreakAll != b.BreakAll || a.Ellipsis != b.Ellipsis || a.BaselineShift != b.BaselineShift ||
		a.TextBoxTrim != b.TextBoxTrim || a.TextBoxEdge != b.TextBoxEdge {
		d |= dirtyText | dirtyLayout | dirtyPaint | dirtyInherit
	}
	if a.TextColor != b.TextColor || a.Underline != b.Underline || a.Strikethrough != b.Strikethrough ||
		a.WavyUnderline != b.WavyUnderline || a.DottedUnderline != b.DottedUnderline ||
		a.DecorationColor != b.DecorationColor || a.DecorationThickness != b.DecorationThickness ||
		a.UnderlineOffset != b.UnderlineOffset || a.TextBackground != b.TextBackground ||
		a.TextStroke != b.TextStroke || a.TextShadow != b.TextShadow ||
		a.SelectionColor != b.SelectionColor || a.CaretColor != b.CaretColor ||
		a.PlaceholderColor != b.PlaceholderColor || a.CaretWidth != b.CaretWidth {
		d |= dirtyPaint | dirtyInherit
	}
	return d
}

// sameRange reports whether a and b hold the same bytes from offset from
// to offset to.
func sameRange(a, b *cstyle, from, to uintptr) bool {
	n := int(to - from)
	return unsafe.String((*byte)(unsafe.Add(unsafe.Pointer(a), from)), n) ==
		unsafe.String((*byte)(unsafe.Add(unsafe.Pointer(b), from)), n)
}

// The units read as set or not: by layout, by the texts inside when
// shaped, and when painted.
var (
	hasLayout    = unitMask(sa.UGapX, sa.UGapY)
	hasText      = unitMask(sa.UItalic, sa.ULetterSpacing, sa.UNoWrap, sa.UTabSize)
	hasTextPaint = unitMask(sa.UUnderline, sa.UStrikethrough, sa.UWavyUnderline, sa.UDottedUnderline)
)

// unitMask returns a mask of the units us.
func unitMask(us ...uint) (m [sa.MaskWords]uint64) {
	for _, u := range us {
		m[u/64] |= 1 << (u % 64)
	}
	return m
}

// masked reports whether a and b differ in which of the units of m they
// set.
func masked(a, b *cstyle, m *[sa.MaskWords]uint64) bool {
	ma, mb := sa.Mask(a.p()), sa.Mask(b.p())
	for i := range m {
		if (ma[i]^mb[i])&m[i] != 0 {
			return true
		}
	}
	return false
}
