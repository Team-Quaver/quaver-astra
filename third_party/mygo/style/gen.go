//go:build ignore

// gen writes attrs_gen.go: the attributes that set one property to a
// value of one of the kinds below, with their docs.
package main

import (
	"bytes"
	"fmt"
	"go/format"
	"os"
	"strings"
)

// A kind is the type of a property's value: what its attribute takes,
// and how the value is held in an Attr and written.
type kind struct {
	// typ is the value's type, constraint the attribute's.
	typ, constraint string
	// consts are the constant types the constraint takes besides typ,
	// and how each converts to typ.
	consts map[string]string
	// sources are the reactive types, besides func, signal and memo of
	// typ.
	enc, dec string // encode v (typ) to a, b, p; decode x to a typ
	// unset is the expression telling v sets nothing, "" for none.
	unset string
	// words says that enc writes the value's bits into a (and b, for
	// a value larger than a word) as its field holds them, so that
	// sa.PutWords writes it: dec is then not used for constants.
	words bool
}

var kinds = map[string]kind{
	"len": {typ: "Length", words: true, constraint: "LengthValue",
		consts: map[string]string{"int": "Px(float32(x))", "float32": "Px(x)", "float64": "Px(float32(x))"},
		enc:    "a = w32(float32(v))", dec: "Length(f32(a))", unset: "v == 0"},
	// An inset's: numbers less than 0 too.
	"offset": {typ: "Length", words: true, constraint: "LengthValue",
		consts: map[string]string{"int": "Offset(float32(x))", "float32": "Offset(x)", "float64": "Offset(float32(x))"},
		enc:    "a = w32(float32(v))", dec: "Length(f32(a))", unset: "v == 0"},
	"num": {typ: "float32", words: true, constraint: "NumberValue",
		consts: map[string]string{"int": "float32(x)", "float64": "float32(x)"},
		enc:    "a = w32(v)", dec: "f32(a)"},
	"int16": {typ: "int", words: true, constraint: "IntValue", consts: map[string]string{"int16": "int(x)"}, enc: "a = uint64(int64(v))", dec: "int16(int64(a))"},
	"int":   {typ: "int", words: true, constraint: "IntValue", consts: map[string]string{"int16": "int(x)"}, enc: "a = uint64(int64(v))", dec: "int(int64(a))"},
	"bool":  {typ: "bool", words: true, constraint: "BoolValue", enc: "if v { a = 1 }", dec: "a != 0"},
	"color": {typ: "Color", words: true, constraint: "ColorValue",
		enc: "a, b = colorWords(v)", dec: "wordsColor(a, b)", unset: "!v.IsSet()"},
	"string": {typ: "string", constraint: "StringValue",
		enc: "a, p = uint64(len(v)), unsafe.Pointer(unsafe.StringData(v))", dec: "unsafe.String((*byte)(p), int(a))", unset: `v == ""`},
	"align":    enumKind("Alignment"),
	"axis":     enumKind("Axis"),
	"gridflow": enumKind("GridFlow"),
	"position": enumKind("PositionMode"),
	"overflow": enumKind("OverflowMode"),
	"cursor":   enumKind("CursorShape"),
	"line":     enumKind("LineStyle"),
	"trim":     enumKind("TextTrim"),
	"weight": {typ: "Weight", words: true, constraint: "WeightValue", consts: map[string]string{"int": "Weight(x)"},
		enc: "a = uint64(int64(v))", dec: "Weight(int64(a))", unset: "v == 0"},
	"tracks": {typ: "TrackList", constraint: "TracksValue", enc: "p = unsafe.Pointer(v.l)", dec: "TrackList{(*trackListData)(p)}", unset: "v.l == nil"},
	"inset":  {typ: "Inset", constraint: "InsetValue", enc: "p = unsafe.Pointer(&v)", dec: "*(*Inset)(p)", unset: "!v.IsSet()"},
}

func enumKind(t string) kind {
	c := strings.TrimSuffix(strings.TrimSuffix(t, "Mode"), "Shape") + "Value"
	if t == "Alignment" {
		c = "AlignmentValue"
	}
	return kind{typ: t, constraint: c, enc: "a = uint64(v)", dec: t + "(a)", unset: "v == 0", words: true}
}

// reactiveCases returns the reactive types of k's constraint, as a case
// lists them.
func reactiveCases(k kind) string {
	cases := "func() " + k.typ + ", *reactive.Signal[" + k.typ + "], *reactive.Memo[" + k.typ + "]"
	if k.typ == "float32" {
		cases += ", func() float64, *reactive.Signal[float64], *reactive.Memo[float64]"
	}
	return cases
}

// constraintOf returns the declaration of the constraint of k.
func constraintOf(k kind) string {
	var terms []string
	terms = append(terms, k.typ)
	for _, c := range sortedKeys(k.consts) {
		terms = append(terms, c)
	}
	terms = append(terms, "func() "+k.typ, "*reactive.Signal["+k.typ+"]", "*reactive.Memo["+k.typ+"]")
	switch k.typ {
	case "float32":
		terms = append(terms, "func() float64", "*reactive.Signal[float64]", "*reactive.Memo[float64]")
	case "Length":
		// Numbers that change are DIPs, as constant ones are.
		terms = append(terms, "func() float32", "func() float64", "*reactive.Signal[float32]", "*reactive.Signal[float64]",
			"*reactive.Memo[float32]", "*reactive.Memo[float64]")
	}
	return strings.Join(terms, " | ")
}

func sortedKeys(m map[string]string) []string {
	var ks []string
	for _, k := range []string{"int", "int16", "float32", "float64"} {
		if _, ok := m[k]; ok {
			ks = append(ks, k)
		}
	}
	return ks
}

// A prop is an attribute: its function, the unit it writes (its field)
// and the kind of its value, with its doc.
type prop struct {
	fn, unit, kind, doc string
}

// A customProp is a prop whose value its own statements write, in place
// of its kind's (put and eval): decode a constant's from x, eval a
// reactive value's read from x.
type customProp struct {
	prop
	decode, eval string
}

var props = []prop{
	{"Direction", "Direction", "axis", `lays the children out side by side (Horizontal) or top to bottom
(Vertical, the default), as ui.Row and ui.Column do.`},
	{"Reverse", "Reverse", "bool", `lays the children out the other way: a row from its end, a column
from its bottom, as CSS's row-reverse and column-reverse. Justify's
Start is then the end or the bottom.`},
	{"Width", "Width", "len", `sizes the element: a number of DIPs, Percent of the parent's content
box, Fill (all of it) or Auto (its content's size, the default).
s.Width(0) is no width at all.`},
	{"Height", "Height", "len", `sizes the element's height, as Width its width.`},
	{"MinWidth", "MinWidth", "len", `bounds the element's width from below. In a row, an element shrinks
no further than the Width it sets or its widest word, or its MinWidth
when set (CSS's min-width: auto). In a parent that scrolls sideways,
a percentage is of what the parent shows: s.MinWidth(s.Fill) makes
the element at least as wide as the scrollport, and wider as its
content needs, as CSS's min-width: 100%.`},
	{"MinHeight", "MinHeight", "len", `bounds the element's height from below. In a parent that scrolls
down, a percentage is of what the parent shows, as MinWidth's.`},
	{"MaxWidth", "MaxWidth", "len", `bounds the element's width from above. In a parent that scrolls
sideways, a percentage is of what the parent shows, as MinWidth's.`},
	{"MaxHeight", "MaxHeight", "len", `bounds the element's height from above. In a parent that scrolls
down, a percentage is of what the parent shows, as MinHeight's.`},
	{"Gap", "Gap", "num", `is the room between the children: along the direction, between the
lines of a Wrap, and between the columns and the rows of a grid.`},
	{"GapX", "GapX", "num", `is the room between the children horizontally, over Gap: a row's
between its children, a column's between its lines.`},
	{"GapY", "GapY", "num", `is the room between the children vertically, over Gap.`},
	{"Wrap", "Wrap", "bool", `breaks the children onto more lines where they do not fit along the
direction, as chips do, the lines placed across it by AlignContent.`},
	{"WrapReverse", "WrapReverse", "bool", `wraps the children onto lines that stack the other way, up in a row
and to the start in a column.`},
	{"Grow", "Grow", "num", `takes a share of the room left in the parent's direction, in
proportion to the other children's. A widget's own Grow, as a list's,
gives way to a Width or Height the app sets along the parent's
direction, unless the app sets Grow too.`},
	{"NoShrink", "NoShrink", "bool", `keeps the element from shrinking below its size when the room is
short.`},
	{"Basis", "Basis", "len", `is the size the element starts from along its parent's direction
before it grows or shrinks, as CSS's flex-basis: a number of DIPs or
Percent of the parent's content box. Without it, the element starts
from its Width or Height there, or its content's size, and from none
when it grows.`},
	{"Shrink", "Shrink", "num", `is the element's share of what the children give up along the
parent's direction where the room is short, in proportion to its size,
as CSS's flex-shrink: 1 unless set; 0 keeps its size, as NoShrink. Set
by the app, it also lets a widget that keeps its size, as a check box,
shrink.`},
	{"AspectRatio", "AspectRatio", "num", `makes the element's height its width divided by it, as CSS's
aspect-ratio: 16.0 / 9 for a video. Where its parent sizes its width to
its content, as a column does, a Height it sets gives its width.`},
	{"Align", "Align", "align", `places the children across the direction: Stretch (the default),
Start, Center, End or Baseline.`},
	{"Justify", "Justify", "align", `places the children along the direction: Start (the default),
Center, End, or SpaceBetween, SpaceAround and SpaceEvenly. A grid's
Justify places its columns in the room they leave.`},
	{"AlignSelf", "AlignSelf", "align", `places the element across its parent's direction, over the parent's
Align.`},
	{"AlignContent", "AlignContent", "align", `places the lines of a Wrap across the direction, and a grid's rows
down it, in the room they leave: Start by default for lines, and for a
grid's rows sharing the room among those that fit their content;
Stretch grows the lines to fill it.`},
	{"Columns", "Columns", "tracks", `lays the children out in a grid of these columns, as CSS grid does:
s.Columns(s.Repeat(3, s.Fr(1))) is three columns of equal width,
s.Columns(s.Tracks(s.Fixed(220), s.Fr(1))) a sidebar and the rest. The
children fill its cells row by row, or go where ColumnStart and RowStart
put them, and the grid adds rows, fitting their content, as they need
them.`},
	{"Rows", "Rows", "tracks", `sets the rows of a grid, as Columns its columns.`},
	{"AutoRows", "AutoRows", "tracks", `sets the track sizes of implicitly created rows of a grid, cycling
through the tracks when more than one is given, as CSS's grid-auto-rows.`},
	{"AutoColumns", "AutoColumns", "tracks", `sets the track sizes of implicitly created columns of a grid, cycling
through the tracks when more than one is given, as CSS's grid-auto-columns.`},
	{"AutoFlow", "AutoFlow", "gridflow", `controls how auto-placed items fill a grid: FlowRow (default),
FlowColumn, FlowRowDense or FlowColumnDense, as CSS's grid-auto-flow.`},
	{"JustifyItems", "JustifyItems", "align", `places a grid's children in their cells horizontally (Stretch by
default); Align places them vertically.`},
	{"JustifySelf", "JustifySelf", "align", `places the element in its grid cell horizontally, over its grid's
JustifyItems, as AlignSelf does vertically.`},
	{"ColumnStart", "ColumnStart", "int16", `puts the element in a column of its grid, counting from 1.`},
	{"RowStart", "RowStart", "int16", `puts the element in a row of its grid, counting from 1.`},
	{"ColumnSpan", "ColumnSpan", "int16", `makes the element span that many columns of its grid, a negative
span every column to the last the grid sets.`},
	{"RowSpan", "RowSpan", "int16", `makes the element span that many rows of its grid, as ColumnSpan.`},
	{"Order", "Order", "int16", `sets the layout order of a flex or grid item among its siblings (0 by
default; lower values come first, ties keep tree order), as CSS's order.`},
	{"Position", "Position", "position", `takes the element out of its parent's flow: Absolute places it by
Top, Right, Bottom and Left from the parent's edges inside its border
(CSS's padding box), of which their percentages are; Sticky leaves it
in the flow and holds it that far in from the edges of the scroll
containers around it while its parent shows. Otherwise (Relative, the
default) Top, Right, Bottom and Left move the element from where its
parent's flow puts it, its siblings staying.`},
	{"Top", "Top", "offset", `places the element from its parent's top edge (Position): a number
less than 0 places it past the edge, as s.Top(-6) moves a badge up over
it (Offset).`},
	{"Right", "Right", "offset", `places the element from its parent's right edge (Position).`},
	{"Bottom", "Bottom", "offset", `places the element from its parent's bottom edge (Position).`},
	{"Left", "Left", "offset", `places the element from its parent's left edge (Position).`},
	{"InsetStart", "Start", "offset", `places the element from its parent's edge where lines start: the
left, the right right to left, over Left and Right (Position).`},
	{"InsetEnd", "End", "offset", `places the element from its parent's edge where lines end: the
right, the left right to left, over Left and Right (Position).`},
	{"ZIndex", "ZIndex", "int16", `orders the element among its siblings where they paint and take the
pointer, as CSS's z-index: a higher value paints above, a negative one
under its siblings, still above its parent's background. The layout,
Tab and assistive technology follow the tree.`},
	{"Overflow", "Overflow", "overflow", `is what happens to children that do not fit: Visible shows them past
the element's edges (the default), Clip cuts them, ClipX and ClipY cut
them along one axis, and Scroll, ScrollX and ScrollBoth scroll them.`},
	{"SnapAlign", "SnapAlign", "align", `marks a place where the scroll container around the element comes to
rest, if it snaps (Element.ScrollSnap): where the element's Start,
Center or End lines up with the container's content box, as CSS's
scroll-snap-align.`},
	{"SnapAlignX", "SnapAlignX", "align", `is SnapAlign on the horizontal axis only.`},
	{"SnapAlignY", "SnapAlignY", "align", `is SnapAlign on the vertical axis only.`},
	{"Invisible", "Invisible", "bool", `hides the element and what is inside it, which keep their room but
paint nothing and take neither the pointer, the focus nor assistive
technology, as CSS's visibility: hidden. Element.Hidden takes the room
away too.`},
	{"Background", "Background", "color", `fills the element.`},
	{"BorderStyle", "BorderStyle", "line", `draws the border Solid (the default) or Dashed.`},
	{"BorderColor", "BorderColor", "color", `colors the border (BorderWidth).`},
	{"ClipInset", "ClipInset", "inset", `clips the element and what is inside it, its shadows included, to
its box inset by so much on each side, as CSS's clip-path: inset():
what the clip hides takes no clicks.`},
	{"BackfaceHidden", "BackfaceHidden", "bool", `hides the element, and takes it from the pointer, while its pose
turns its back to the viewer, as CSS's backface-visibility: hidden: the
two faces of a card turning over, the back turned 180 degrees more than
the front, show one at a time.`},
	{"Collapse", "Collapse", "bool", `takes the element's room along its parent's direction away, its
height in a column or its width in a row, its content clipped rather
than laid out smaller: in an Enter or an Exit, it grows in and
collapses out, moving its siblings, and changing, it opens and closes a
panel, with a transition.`},
	{"Cursor", "Cursor", "cursor", `is the pointer's shape over the element.`},
	{"Blur", "Blur", "num", `blurs the element and what is in it by that many DIPs, as an Enter
or Exit crossing through a blur.`},
	{"Font", "Font", "string", `is the family of the text inside the element (the theme's when no
element sets it). Text properties are inherited by the text inside the
element, as in CSS.`},
	{"FontSize", "FontSize", "num", `is the size of the text, in DIPs.`},
	{"FontWeight", "FontWeight", "weight", `is the weight of the text, from 100 to 900: s.Bold, s.Semibold, 500.`},
	{"Italic", "Italic", "bool", `slants the text. s.Italic(false) turns off the italics the text
inherits.`},
	{"TextAlign", "TextAlign", "align", `places the lines of the text: Start (the default), Center or End.`},
	{"TextColor", "TextColor", "color", `colors the text.`},
	{"LineHeight", "LineHeight", "num", `is the height of a line of the text as a multiple of its FontSize.`},
	{"LetterSpacing", "LetterSpacing", "num", `adds that many DIPs between the letters of the text.`},
	{"MaxLines", "MaxLines", "int", `cuts the element's text to that many lines, ending it with "…"
(Ellipsis).`},
	{"NoWrap", "NoWrap", "bool", `keeps the text on one line per paragraph.`},
	{"SingleLine", "SingleLine", "bool", `keeps the element's text on one line, ending it with "…" (Ellipsis)
where it does not fit, as MaxLines(1) does, and lets a row shrink it to
nothing: a label that gives way to what is beside it, where MaxLines(1)
keeps its widest word.`},
	{"Underline", "Underline", "bool", `draws a line under the text, as a link's on hover:
s.Hover(s.Underline(true)).`},
	{"Strikethrough", "Strikethrough", "bool", `draws a line through the text.`},
	{"FixedLineHeight", "FixedLineHeight", "num", `is the height of a line in DIPs, whatever the font size, over
LineHeight: rows of text that line up with a grid.`},
	{"DecorationColor", "DecorationColor", "color", `colors the underlines and strikethroughs of the text, as CSS's
text-decoration-color.`},
	{"DecorationThickness", "DecorationThickness", "num", `is the thickness in DIPs of the underlines and strikethroughs of the
text, as CSS's text-decoration-thickness.`},
	{"UnderlineOffset", "UnderlineOffset", "num", `puts the underlines of the text that many DIPs below the baseline, or
above it when negative, as CSS's text-underline-offset: a link
underlined clear of the descenders.`},
	{"BaselineShift", "BaselineShift", "num", `raises a run of a RichText that many DIPs above the baseline, or
lowers it when negative, as superscripts and subscripts with a smaller
FontSize. The line makes room for it, and its underline and
strikethrough go with it. It moves an element in a RichText's lines as
much, as CSS's vertical-align. It is not inherited.`},
	{"TextBackground", "TextBackground", "color", `fills the lines of the text behind it, as a highlight.`},
	{"FontFeatures", "FontFeatures", "string", `turns on OpenType features of the font by tag, or sets them with
tag=value, comma separated: "tnum" gives digits of one width for
numbers that change, "liga=0" turns ligatures off. A font without a
feature ignores it.`},
	{"TabSize", "TabSize", "num", `puts tab stops every that many spaces of the font from the start of
each line, as CSS's tab-size. Without it, tabs stop where the system's
text stack puts them, which differs between systems.`},
	{"Balance", "Balance", "bool", `wraps the element's text in lines of about the same length, as CSS's
text-wrap: balance, a heading of two lines splitting near its middle.`},
	{"Pretty", "Pretty", "bool", `keeps the last line of each paragraph of the element's text from
holding a single word, as CSS's text-wrap: pretty.`},
	{"Ellipsis", "Ellipsis", "string", `ends text that MaxLines or SingleLine cuts in place of "…".`},
	{"SelectionColor", "SelectionColor", "color", `is the highlight of selected text in place of the theme's Selection,
as text on a colored bubble needs one that shows on it.`},
	{"CaretColor", "CaretColor", "color", `is the color of the caret of text inputs, as CSS's caret-color.`},
	{"PlaceholderColor", "PlaceholderColor", "color", `is the color of the placeholder an empty input shows, in place of the
theme's TextMuted.`},
	{"CaretWidth", "CaretWidth", "num", `is how wide the caret of text inputs is, in DIPs, 1 by default: a
terminal-like field's block or a thicker caret on a large font. It is
painted on whole device pixels, one at least; a negative width hides
the caret, as a field drawing its own does.`},
}

// custom are the attributes of one value written by statements of their
// own (prop.decode, prop.eval): the sides of edges, the parts of a pose,
// the opacity, the underlines, BreakAll and TextBoxTrim.
var custom = []customProp{
	{prop: prop{fn: "PaddingX", unit: "PaddingLeft", kind: "num", doc: `is the padding on the left and the right, the other sides staying.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &paddingX, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &paddingX, readNumber(a, p))"},
	{prop: prop{fn: "PaddingY", unit: "PaddingTop", kind: "num", doc: `is the padding on the top and the bottom, the other sides staying.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &paddingY, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &paddingY, readNumber(a, p))"},
	{prop: prop{fn: "PaddingTop", unit: "PaddingTop", kind: "num", doc: `is the padding on the top, the other sides staying.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &paddingTop, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &paddingTop, readNumber(a, p))"},
	{prop: prop{fn: "PaddingRight", unit: "PaddingRight", kind: "num", doc: `is the padding on the right, the other sides staying.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &paddingRight, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &paddingRight, readNumber(a, p))"},
	{prop: prop{fn: "PaddingBottom", unit: "PaddingBottom", kind: "num", doc: `is the padding on the bottom, the other sides staying.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &paddingBottom, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &paddingBottom, readNumber(a, p))"},
	{prop: prop{fn: "PaddingLeft", unit: "PaddingLeft", kind: "num", doc: `is the padding on the left, the other sides staying.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &paddingLeft, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &paddingLeft, readNumber(a, p))"},
	{prop: prop{fn: "PaddingStart", unit: "PaddingLeft", kind: "num", doc: `is the padding where lines start, the left, or the right right to left, as CSS's padding-inline-start: it makes the padding's sides logical, its left the start and its right the end.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &paddingStart, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &paddingStart, readNumber(a, p))"},
	{prop: prop{fn: "PaddingEnd", unit: "PaddingRight", kind: "num", doc: `is the padding where lines end, as PaddingStart.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &paddingEnd, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &paddingEnd, readNumber(a, p))"},
	{prop: prop{fn: "MarginX", unit: "MarginLeft", kind: "num", doc: `is the margin on the left and the right, the other sides staying: s.MarginX(s.AutoMargin) centers the element across a column.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &marginX, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &marginX, readNumber(a, p))"},
	{prop: prop{fn: "MarginY", unit: "MarginTop", kind: "num", doc: `is the margin on the top and the bottom, the other sides staying.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &marginY, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &marginY, readNumber(a, p))"},
	{prop: prop{fn: "MarginTop", unit: "MarginTop", kind: "num", doc: `is the margin on the top, the other sides staying.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &marginTop, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &marginTop, readNumber(a, p))"},
	{prop: prop{fn: "MarginRight", unit: "MarginRight", kind: "num", doc: `is the margin on the right, the other sides staying.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &marginRight, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &marginRight, readNumber(a, p))"},
	{prop: prop{fn: "MarginBottom", unit: "MarginBottom", kind: "num", doc: `is the margin on the bottom, the other sides staying.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &marginBottom, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &marginBottom, readNumber(a, p))"},
	{prop: prop{fn: "MarginLeft", unit: "MarginLeft", kind: "num", doc: `is the margin on the left, the other sides staying: a row's child with s.MarginLeft(s.AutoMargin) goes to its end with those after it.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &marginLeft, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &marginLeft, readNumber(a, p))"},
	{prop: prop{fn: "MarginStart", unit: "MarginLeft", kind: "num", doc: `is the margin where lines start, as PaddingStart.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &marginStart, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &marginStart, readNumber(a, p))"},
	{prop: prop{fn: "MarginEnd", unit: "MarginRight", kind: "num", doc: `is the margin where lines end, as PaddingStart.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &marginEnd, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &marginEnd, readNumber(a, p))"},
	{prop: prop{fn: "HitSlopX", unit: "HitSlopLeft", kind: "num", doc: `is the hit slop on the left and the right, the other sides staying.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &hitslopX, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &hitslopX, readNumber(a, p))"},
	{prop: prop{fn: "HitSlopY", unit: "HitSlopTop", kind: "num", doc: `is the hit slop on the top and the bottom, the other sides staying.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &hitslopY, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &hitslopY, readNumber(a, p))"},
	{prop: prop{fn: "HitSlopTop", unit: "HitSlopTop", kind: "num", doc: `is the hit slop on the top, the other sides staying.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &hitslopTop, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &hitslopTop, readNumber(a, p))"},
	{prop: prop{fn: "HitSlopRight", unit: "HitSlopRight", kind: "num", doc: `is the hit slop on the right, the other sides staying.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &hitslopRight, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &hitslopRight, readNumber(a, p))"},
	{prop: prop{fn: "HitSlopBottom", unit: "HitSlopBottom", kind: "num", doc: `is the hit slop on the bottom, the other sides staying.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &hitslopBottom, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &hitslopBottom, readNumber(a, p))"},
	{prop: prop{fn: "HitSlopLeft", unit: "HitSlopLeft", kind: "num", doc: `is the hit slop on the left, the other sides staying.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &hitslopLeft, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &hitslopLeft, readNumber(a, p))"},
	{prop: prop{fn: "HitSlopStart", unit: "HitSlopLeft", kind: "num", doc: `is the hit slop where lines start, as PaddingStart.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &hitslopStart, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &hitslopStart, readNumber(a, p))"},
	{prop: prop{fn: "HitSlopEnd", unit: "HitSlopRight", kind: "num", doc: `is the hit slop where lines end, as PaddingStart.`},
		decode: "a, _, _ := sa.Words(x)\nputSide(d, &hitslopEnd, f32(a))", eval: "a, _, p := sa.Words(x)\nputSide(d, &hitslopEnd, readNumber(a, p))"},
	{prop: prop{fn: "Opacity", unit: "Opacity", kind: "num", doc: `fades the element and what is inside it as one group, from 0 (not shown) to 1 (opaque, the default), as CSS's opacity does: what overlaps inside it, children or its own background, renders into a layer drawn at the opacity, rather than each faded through the others. An animated value fades it at paint, with no binding: ui.LiveOpacity.`},
		decode: "a, _, _ := sa.Words(x)\nsa.Put(d, sa.OffOpacity, sa.UOpacity, Frac(f32(a)))", eval: "a, _, p := sa.Words(x)\nsa.Put(d, sa.OffOpacity, sa.UOpacity, Frac(readNumber(a, p)))"},
	{prop: prop{fn: "X", unit: "PoseX", kind: "num", doc: `moves the element v DIPs right where it paints (Pose), the pose's other parts staying.`},
		decode: "a, _, _ := sa.Words(x)\nsa.Put(d, sa.OffPoseX, sa.UPoseX, f32(a))", eval: "a, _, p := sa.Words(x)\nsa.Put(d, sa.OffPoseX, sa.UPoseX, readNumber(a, p))"},
	{prop: prop{fn: "Y", unit: "PoseY", kind: "num", doc: `moves the element v DIPs down where it paints (Pose), the pose's other parts staying: s.Enter(s.Opacity(0), s.Y(12)) comes up from below.`},
		decode: "a, _, _ := sa.Words(x)\nsa.Put(d, sa.OffPoseY, sa.UPoseY, f32(a))", eval: "a, _, p := sa.Words(x)\nsa.Put(d, sa.OffPoseY, sa.UPoseY, readNumber(a, p))"},
	{prop: prop{fn: "Scale", unit: "PoseScale", kind: "num", doc: `scales the element by v where it paints (Pose), around its origin: s.Scale(0) shows nothing.`},
		decode: "a, _, _ := sa.Words(x)\nsa.Put(d, sa.OffPoseScale, sa.UPoseScale, scaled(f32(a)))", eval: "a, _, p := sa.Words(x)\nsa.Put(d, sa.OffPoseScale, sa.UPoseScale, scaled(readNumber(a, p)))"},
	{prop: prop{fn: "ScaleX", unit: "PoseScaleX", kind: "num", doc: `scales the element horizontally by v more, after Scale.`},
		decode: "a, _, _ := sa.Words(x)\nsa.Put(d, sa.OffPoseScaleX, sa.UPoseScaleX, scaled(f32(a)))", eval: "a, _, p := sa.Words(x)\nsa.Put(d, sa.OffPoseScaleX, sa.UPoseScaleX, scaled(readNumber(a, p)))"},
	{prop: prop{fn: "ScaleY", unit: "PoseScaleY", kind: "num", doc: `scales the element vertically by v more, after Scale.`},
		decode: "a, _, _ := sa.Words(x)\nsa.Put(d, sa.OffPoseScaleY, sa.UPoseScaleY, scaled(f32(a)))", eval: "a, _, p := sa.Words(x)\nsa.Put(d, sa.OffPoseScaleY, sa.UPoseScaleY, scaled(readNumber(a, p)))"},
	{prop: prop{fn: "Rotate", unit: "PoseRotate", kind: "num", doc: `turns the element by v degrees, clockwise, around its origin (Pose).`},
		decode: "a, _, _ := sa.Words(x)\nsa.Put(d, sa.OffPoseRotate, sa.UPoseRotate, f32(a))", eval: "a, _, p := sa.Words(x)\nsa.Put(d, sa.OffPoseRotate, sa.UPoseRotate, readNumber(a, p))"},
	{prop: prop{fn: "RotateX", unit: "PoseRotateX", kind: "num", doc: `turns the element in 3D around the horizontal axis through its origin, its top going away for positive degrees, as CSS's rotateX(): see it in Perspective.`},
		decode: "a, _, _ := sa.Words(x)\nsa.Put(d, sa.OffPoseRotateX, sa.UPoseRotateX, f32(a))", eval: "a, _, p := sa.Words(x)\nsa.Put(d, sa.OffPoseRotateX, sa.UPoseRotateX, readNumber(a, p))"},
	{prop: prop{fn: "RotateY", unit: "PoseRotateY", kind: "num", doc: `turns the element in 3D around the vertical axis through its origin, its right side going away for positive degrees, as CSS's rotateY().`},
		decode: "a, _, _ := sa.Words(x)\nsa.Put(d, sa.OffPoseRotateY, sa.UPoseRotateY, f32(a))", eval: "a, _, p := sa.Words(x)\nsa.Put(d, sa.OffPoseRotateY, sa.UPoseRotateY, readNumber(a, p))"},
	{prop: prop{fn: "TranslateZ", unit: "PoseZ", kind: "num", doc: `moves the element v DIPs toward the viewer, as CSS's translateZ().`},
		decode: "a, _, _ := sa.Words(x)\nsa.Put(d, sa.OffPoseZ, sa.UPoseZ, f32(a))", eval: "a, _, p := sa.Words(x)\nsa.Put(d, sa.OffPoseZ, sa.UPoseZ, readNumber(a, p))"},
	{prop: prop{fn: "Perspective", unit: "PosePerspective", kind: "num", doc: `sees the element's 3D pose from v DIPs in front of it (800 looks natural for a card turning over), without which a turn only looks narrower. Each element flattens its 3D pose into its parent's plane, as CSS's flat transform-style.`},
		decode: "a, _, _ := sa.Words(x)\nsa.Put(d, sa.OffPosePerspective, sa.UPosePerspective, f32(a))", eval: "a, _, p := sa.Words(x)\nsa.Put(d, sa.OffPosePerspective, sa.UPosePerspective, readNumber(a, p))"},
	{prop: prop{fn: "WavyUnderline", unit: "WavyUnderline", kind: "bool", doc: `underlines the text in a wave, as spell checkers mark a word, over a DottedUnderline.`},
		decode: "a, _, _ := sa.Words(x)\nputUnderline(d, a != 0, true)", eval: "a, _, p := sa.Words(x)\nputUnderline(d, sa.Read[bool](sa.Src(a), p), true)"},
	{prop: prop{fn: "DottedUnderline", unit: "DottedUnderline", kind: "bool", doc: `underlines the text in dots, over a WavyUnderline.`},
		decode: "a, _, _ := sa.Words(x)\nputUnderline(d, a != 0, false)", eval: "a, _, p := sa.Words(x)\nputUnderline(d, sa.Read[bool](sa.Src(a), p), false)"},
	{prop: prop{fn: "BreakAll", unit: "BreakAll", kind: "bool", doc: `breaks the lines of the text between any two graphemes, within words
too, as CSS's word-break: break-all and the platforms' character
wrapping: a log line, a path or JSON fills each line rather than moving
a long word to the next. A letter with its marks or an emoji stays whole,
the spaces ending a line hang, and selecting or copying the text gives
it as it is. NoWrap wins over it. The text inside the element takes it,
unless it sets its own.`},
		decode: "a, _, _ := sa.Words(x)\nputBreakAll(d, a != 0)", eval: "a, _, p := sa.Words(x)\nputBreakAll(d, sa.Read[bool](sa.Src(a), p))"},
	{prop: prop{fn: "TextBoxTrim", unit: "TextBoxTrim", kind: "trim", doc: `trims the top of the element's text's first line, the bottom of its
last, or both (TrimStart, TrimEnd, TrimBoth) to the edges of its fonts
that TextBoxEdge gives, as CSS's text-box-trim: s.TextBoxEdge(s.EdgeCap,
s.EdgeAlphabetic) from the top of its capitals to its baseline, so that
the element's padding is the room around them, whatever the font. The
lines move up with the first, and their ink may reach past the box. Text
inputs don't trim theirs. It is not inherited.`},
		decode: "a, _, _ := sa.Words(x)\nputTextBoxTrim(d, TextTrim(a))", eval: "a, _, p := sa.Words(x)\nputTextBoxTrim(d, sa.Read[TextTrim](sa.Src(a), p))"},
}

func main() {
	var b bytes.Buffer
	b.WriteString(`// Code generated by go generate ./style; DO NOT EDIT.

package style

import (
	"unsafe"

	"github.com/egoist/mygo/internal/reactive"
	sa "github.com/egoist/mygo/internal/styleattr"
)

`)
	seen := map[string]bool{}
	for _, name := range []string{"len", "offset", "num", "int16", "int", "bool", "color", "string", "align", "axis", "gridflow", "position", "overflow", "cursor", "line", "trim", "weight", "tracks", "inset"} {
		k := kinds[name]
		if !seen[k.constraint] {
			seen[k.constraint] = true
			fmt.Fprintf(&b, "// %s is what an attribute of a %s takes: a %s%s, or a function, signal or memo\n// giving one, which the element follows.\ntype %s interface {\n\t%s\n}\n\n",
				k.constraint, strings.ToLower(k.typ[:1])+k.typ[1:], k.typ, constsDoc(k), k.constraint, constraintOf(k))
		}
		writeHelpers(&b, name, k)
	}
	var all []customProp
	for _, p := range props {
		all = append(all, customProp{prop: p})
	}
	all = append(all, custom...)
	for _, p := range all {
		k := kinds[p.kind]
		helper := helperName(p.kind)
		name := lower(p.fn)
		// The reactive op is named only in the cases of reactive values,
		// which a constant's instantiation leaves out: an app giving
		// constants links no reactive code.
		read := fmt.Sprintf("reactiveOf[%s](&%sEval, x)", k.typ, name)
		if k.typ == "float32" {
			read = fmt.Sprintf("reactiveNum(&%sEval, x)", name)
		}
		// The constants first, told apart by a nil *V, which boxes
		// nothing: a constant allocates nothing. Their kind's one function
		// reads and encodes them, so that each instantiation is a call. The
		// reactive values after, by v itself, which a constant never
		// reaches: its instantiation leaves them out.
		fmt.Fprintf(&b, "// %s %s\nfunc %s[V %s](v V) Attr {\n", p.fn, wrap(p.doc), p.fn, k.constraint)
		fmt.Fprintf(&b, "\tif x, ok := %sOf(&%sOp, any((*V)(nil)), unsafe.Pointer(&v)); ok {\n\t\treturn x\n\t}\n", helper, name)
		fmt.Fprintf(&b, "\tswitch x := any(v).(type) {\n\tcase %s:\n\t\treturn %s\n", reactiveCases(k), read)
		if k.typ == "Length" {
			fmt.Fprintf(&b, "\tcase func() float32, func() float64, *reactive.Signal[float32], *reactive.Signal[float64], *reactive.Memo[float32], *reactive.Memo[float64]:\n\t\treturn reactiveLength(&%sEval, x)\n", name)
		}
		b.WriteString("\t}\n\tpanic(\"unreachable\")\n}\n\n")
		if p.decode != "" {
			fmt.Fprintf(&b, "var %sOp = sa.Op{Name: %q, Unit: sa.U%s, Off: sa.Off%s, Decode: func(d unsafe.Pointer, x Attr) {\n%s\n}}\n\n", name, p.fn, p.unit, p.unit, p.decode)
			fmt.Fprintf(&b, "var %sEval = sa.Op{Name: %q, Kind: sa.KindReactive, Bind: sa.BindEval, Unit: sa.U%s, Off: sa.Off%s, Eval: func(d unsafe.Pointer, x Attr) {\n%s\n}}\n\n", name, p.fn, p.unit, p.unit, p.eval)
			continue
		}
		if k.words {
			fieldType := k.typ
			if p.kind == "int16" {
				fieldType = "int16"
			}
			fmt.Fprintf(&b, "var %sOp = sa.Op{Name: %q, Unit: sa.U%s, WordSize: uint8(unsafe.Sizeof(*(*%s)(nil))), Off: sa.Off%s, Decode: sa.PutWords}\n\n", name, p.fn, p.unit, fieldType, p.unit)
		} else {
			decode := "put" + title(helper)
			fmt.Fprintf(&b, "var %sOp = sa.Op{Name: %q, Unit: sa.U%s, Off: sa.Off%s, Decode: %s}\n\n", name, p.fn, p.unit, p.unit, decode)
		}
		fmt.Fprintf(&b, "var %sEval = sa.Op{Name: %q, Kind: sa.KindReactive, Bind: sa.BindEval, Unit: sa.U%s, Off: sa.Off%s, Eval: eval%s}\n\n", name, p.fn, p.unit, p.unit, title(helper))
	}
	// What Resolve reads: the value of each property of one field.
	for _, p := range props {
		k := kinds[p.kind]
		get := fmt.Sprintf("*(*%s)(r.at(sa.Off%s))", k.typ, p.unit)
		if p.kind == "int16" {
			get = fmt.Sprintf("int(*(*int16)(r.at(sa.Off%s)))", p.unit)
		}
		fmt.Fprintf(&b, "// %s returns the value the attributes give %s, zero for none.\nfunc (r Resolved) %s() %s { return %s }\n\n", p.fn, p.fn, p.fn, k.typ, get)
	}
	src, err := format.Source(b.Bytes())
	if err != nil {
		os.WriteFile("attrs_gen.go", b.Bytes(), 0o644)
		panic(err)
	}
	if err := os.WriteFile("attrs_gen.go", src, 0o644); err != nil {
		panic(err)
	}
	writeTest()
}

// samples are a value of each kind decoded by sa.PutWords, not zero, for
// the test that the value reads back.
var samples = map[string]string{
	"len": "Length(7)", "offset": "Length(7)", "num": "float32(3.5)", "int16": "3", "int": "3", "bool": "true",
	"color": "RGB(1, 2, 3)", "weight": "Weight(700)",
}

// writeTest writes attrs_gen_test.go: that each attribute whose op
// decodes with sa.PutWords writes a unit as large as its value, and that
// the value reads back.
func writeTest() {
	var b bytes.Buffer
	b.WriteString(`// Code generated by go generate ./style; DO NOT EDIT.

package style

import (
	"testing"
	"unsafe"

	sa "github.com/egoist/mygo/internal/styleattr"
)

// TestWordsDecode checks that the attributes sa.PutWords decodes write
// units as large as their values, which read back.
func TestWordsDecode(t *testing.T) {
	for _, c := range []struct {
		op   *sa.Op
		size uintptr
	}{
`)
	var trips bytes.Buffer
	for _, p := range props {
		k := kinds[p.kind]
		if !k.words {
			continue
		}
		field := k.typ
		if p.kind == "int16" {
			field = "int16"
		}
		fmt.Fprintf(&b, "\t\t{&%sOp, unsafe.Sizeof(*new(%s))},\n", lower(p.fn), field)
		v, ok := samples[p.kind]
		if !ok {
			v = k.typ + "(1)"
		}
		fmt.Fprintf(&trips, "\tif got, want := Resolve(%s(%s)).%s(), %s(%s); got != want {\n\t\tt.Errorf(\"%s(%%v) reads back %%v\", want, got)\n\t}\n", p.fn, v, p.fn, k.typ, v, p.fn)
	}
	b.WriteString(`	} {
		if got := uintptr(sa.Units[c.op.Unit].Size); got != c.size {
			t.Errorf("%s writes a unit of %d bytes, its value is %d", c.op.Name, got, c.size)
		}
	}
`)
	b.Write(trips.Bytes())
	b.WriteString("}\n")
	src, err := format.Source(b.Bytes())
	if err != nil {
		os.WriteFile("attrs_gen_test.go", b.Bytes(), 0o644)
		panic(err)
	}
	if err := os.WriteFile("attrs_gen_test.go", src, 0o644); err != nil {
		panic(err)
	}
}

func constsDoc(k kind) string {
	switch k.typ {
	case "Length":
		return " or a number of DIPs"
	case "float32":
		return ""
	case "Weight":
		return " or a number"
	}
	return ""
}

func helperName(kind string) string {
	if kind == "int16" {
		return "int16"
	}
	return kind
}

func lower(s string) string { return strings.ToLower(s[:1]) + s[1:] }
func title(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

// wrap returns doc, its lines joined to fit after the function's name.
func wrap(doc string) string {
	words := strings.Fields(doc)
	var out strings.Builder
	line := 3 + 20
	for i, w := range words {
		if i > 0 {
			if line+1+len(w) > 74 {
				out.WriteString("\n// ")
				line = 3
			} else {
				out.WriteByte(' ')
				line++
			}
		}
		out.WriteString(w)
		line += len(w)
	}
	return out.String()
}

// writeHelpers writes the constructor and the decoders of a kind.
func writeHelpers(b *bytes.Buffer, name string, k kind) {
	h := helperName(name)
	t := k.typ
	// The constant.
	fmt.Fprintf(b, "func %sConst(op *sa.Op, v %s) Attr {\n", h, t)
	if k.unset != "" {
		fmt.Fprintf(b, "\tif %s {\n\t\treturn Attr{}\n\t}\n", k.unset)
	}
	b.WriteString("\tvar a, b uint64\n\tvar p unsafe.Pointer\n\t" + k.enc + "\n\treturn sa.Make(op, a, b, p)\n}\n\n")
	// The constants of the kind, by t, a nil pointer to the type of the
	// value at p.
	fmt.Fprintf(b, "// %sOf returns the attribute of op for the constant at p, of the type t\n// points to, if it is one.\nfunc %sOf(op *sa.Op, t any, p unsafe.Pointer) (Attr, bool) {\n\tswitch t.(type) {\n", h, h)
	fmt.Fprintf(b, "\tcase *%s:\n\t\treturn %sConst(op, *(*%s)(p)), true\n", t, h, t)
	for _, c := range sortedKeys(k.consts) {
		if c == t {
			continue
		}
		fmt.Fprintf(b, "\tcase *%s:\n\t\tx := *(*%s)(p)\n\t\treturn %sConst(op, %s), true\n", c, c, h, k.consts[c])
	}
	b.WriteString("\t}\n\treturn Attr{}, false\n}\n\n")
	// The decoders.
	field := t
	if name == "int16" {
		field = "int16"
	}
	if !k.words {
		fmt.Fprintf(b, "func put%s(d unsafe.Pointer, x Attr) {\n\top := sa.OpOf(&x)\n\ta, b, p := sa.Words(x)\n\t_, _, _ = a, b, p\n\tsa.Put(d, op.Off, uint(op.Unit), %s)\n}\n\n", title(h), k.dec)
	}
	read := fmt.Sprintf("sa.Read[%s](sa.Src(a), p)", t)
	switch t {
	case "float32":
		read = "readNumber(a, p)"
	case "Length":
		read = "readLength(a, p)"
		if name == "offset" {
			read = "readOffset(a, p)"
		}
	}
	fmt.Fprintf(b, "func eval%s(d unsafe.Pointer, x Attr) {\n\top := sa.OpOf(&x)\n\ta, _, p := sa.Words(x)\n\tv := %s\n", title(h), read)
	if k.unset != "" {
		fmt.Fprintf(b, "\tif %s {\n\t\treturn\n\t}\n", k.unset)
	}
	conv := "v"
	if field != t {
		conv = field + "(v)"
	}
	fmt.Fprintf(b, "\tsa.Put(d, op.Off, uint(op.Unit), %s)\n}\n", conv)
}
