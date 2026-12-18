package style

//go:generate go run gen.go

import (
	"math"
	"sync/atomic"
	"unsafe"

	"github.com/egoist/mygo/internal/reactive"
	sa "github.com/egoist/mygo/internal/styleattr"
)

// The attributes that set more than one unit, or take more than one
// value: edges and corners as CSS's shorthands take them, shadows, the
// parts of a pose, an attachment and the underlines. The attributes of
// one value each are generated (attrs_gen.go, from gen.go).

// f64 marks a number attribute's source as one of float64.
const f64 = 1 << 8

// readNumber returns the number a reactive number attribute reads.
func readNumber(a uint64, p unsafe.Pointer) float32 {
	if a&f64 != 0 {
		return float32(sa.Read[float64](sa.Src(a&0xff), p))
	}
	return sa.Read[float32](sa.Src(a), p)
}

// colorWords returns the words holding c.
func colorWords(c Color) (a, b uint64) {
	var w [2]uint64
	*(*Color)(unsafe.Pointer(&w)) = c
	return w[0], w[1]
}

// wordsColor returns the color the words hold.
func wordsColor(a, b uint64) Color {
	w := [2]uint64{a, b}
	return *(*Color)(unsafe.Pointer(&w))
}

// EdgesValue is what Padding, Margin and BorderWidth take: a number of
// DIPs for every side (more for the others, as CSS's shorthands), Edges,
// or a function, signal or memo giving one of them.
type EdgesValue interface {
	int | float32 | float64 | Edges | func() float32 | func() float64 | func() Edges |
		*reactive.Signal[float32] | *reactive.Signal[float64] | *reactive.Signal[Edges] |
		*reactive.Memo[float32] | *reactive.Memo[float64] | *reactive.Memo[Edges]
}

// The units of the sides of edges, from the top, and of its flags.
type edgeUnits struct {
	off, flagsOff            uintptr // the edges' offset, and their flags'
	top, right, bottom, left uint8
	flags                    uint8
}

// edgesSrc marks the source of a reactive edges attribute as one of
// Edges, not of a number.
const edgesSrc = 1 << 9

// The reactive values of edges, as a case lists them.
//
//	case func() float32, func() float64, func() Edges, *reactive.Signal[float32], *reactive.Signal[float64],
//		*reactive.Signal[Edges], *reactive.Memo[float32], *reactive.Memo[float64], *reactive.Memo[Edges]:

// edgesAttr returns the attribute of the edges e: of op, or of logical
// for logical edges.
func edgesAttr(op, logical *sa.Op, e Edges) Attr {
	if e.logical {
		op = logical
	}
	return sa.Make(op, w32(e.Top)|w32(e.Right)<<32, w32(e.Bottom)|w32(e.Left)<<32, nil)
}

// constEdges returns the edges the value at p and more say, as CSS's
// padding takes them, if t, a nil pointer to the value's type, is a
// constant's.
func constEdges(t any, p unsafe.Pointer, more []float32) (Edges, bool) {
	if _, ok := t.(*Edges); ok {
		return *(*Edges)(p), true
	}
	if n, ok := number(t, p); ok {
		switch len(more) {
		case 0:
			return Pad(n), true
		case 1:
			return Pad(n, more[0]), true
		case 2:
			return Pad(n, more[0], more[1]), true
		}
		return Pad(n, more[0], more[1], more[2]), true
	}
	return Edges{}, false
}

// is returns *v if V is T. It tells types apart by a nil *V, which boxes
// nothing, where any(*v) would box a constant: a constant attribute
// allocates nothing.
func is[T, V any](v *V) (T, bool) {
	if _, ok := any((*V)(nil)).(*T); ok {
		return *(*T)(unsafe.Pointer(v)), true
	}
	var zero T
	return zero, false
}

// number returns the number at p if t, a nil pointer to its type, is
// one of a number type. Constructors pass any((*V)(nil)), which boxes
// nothing, and the address of their value, so that a constant allocates
// nothing and each instantiation is a call: one function tells the types
// apart for all of them.
func number(t any, p unsafe.Pointer) (float32, bool) {
	switch t.(type) {
	case *int:
		return float32(*(*int)(p)), true
	case *float32:
		return *(*float32)(p), true
	case *float64:
		return float32(*(*float64)(p)), true
	}
	return 0, false
}

// edgesOf returns the attribute of the constant edges at p and more, of
// op, or of logical for logical edges, if t is a constant's type.
func edgesOf(op, logical *sa.Op, t any, p unsafe.Pointer, more []float32) (Attr, bool) {
	e, ok := constEdges(t, p, more)
	if !ok {
		return Attr{}, false
	}
	return edgesAttr(op, logical, e), true
}

// edgesReactive returns the attribute of op, reactive edges, for x, a
// function, signal or memo of a number or of Edges.
func edgesReactive(op *sa.Op, x any, more []float32) Attr {
	if len(more) > 0 {
		panic("style: s." + op.Name + " given a function, signal or memo and more values")
	}
	src, p, _ := numberSource(x)
	switch x := x.(type) {
	case func() Edges:
		src, p = uint64(sa.SrcFunc)|edgesSrc, sa.FuncPtr(x)
	case *reactive.Signal[Edges]:
		src, p = uint64(sa.SrcSignal)|edgesSrc, unsafe.Pointer(x)
	case *reactive.Memo[Edges]:
		src, p = uint64(sa.SrcMemo)|edgesSrc, unsafe.Pointer(x)
	}
	return sa.Make(op, src, 0, p)
}

// put writes the sides of edges and their flags.
func (u *edgeUnits) put(d unsafe.Pointer, e Edges) {
	sa.Put(d, u.off, uint(u.top), e.Top)
	sa.Put(d, u.off+4, uint(u.right), e.Right)
	sa.Put(d, u.off+8, uint(u.bottom), e.Bottom)
	sa.Put(d, u.off+12, uint(u.left), e.Left)
	sa.Put(d, u.flagsOff, uint(u.flags), [2]bool{true, e.logical})
}

// decodeEdges writes constant edges.
func decodeEdges(u *edgeUnits, d unsafe.Pointer, x Attr, logical bool) {
	a, b, _ := sa.Words(x)
	u.put(d, Edges{Top: f32(a), Right: f32(a >> 32), Bottom: f32(b), Left: f32(b >> 32), set: true, logical: logical})
}

// evalEdges writes reactive edges.
func evalEdges(u *edgeUnits, d unsafe.Pointer, x Attr) {
	a, _, p := sa.Words(x)
	if a&edgesSrc != 0 {
		e := sa.Read[Edges](sa.Src(a&0xff), p)
		e.set = true
		u.put(d, e)
		return
	}
	v := readNumber(a, p)
	u.put(d, Edges{Top: v, Right: v, Bottom: v, Left: v, set: true})
}

var (
	padding = edgeUnits{off: sa.OffPaddingTop, flagsOff: sa.OffPaddingFlags, top: sa.UPaddingTop, right: sa.UPaddingRight,
		bottom: sa.UPaddingBottom, left: sa.UPaddingLeft, flags: sa.UPaddingFlags}
	margin = edgeUnits{off: sa.OffMarginTop, flagsOff: sa.OffMarginFlags, top: sa.UMarginTop, right: sa.UMarginRight,
		bottom: sa.UMarginBottom, left: sa.UMarginLeft, flags: sa.UMarginFlags}
	borders = edgeUnits{off: sa.OffBordersTop, flagsOff: sa.OffBordersFlags, top: sa.UBordersTop, right: sa.UBordersRight,
		bottom: sa.UBordersBottom, left: sa.UBordersLeft, flags: sa.UBordersFlags}
)

var (
	paddingOp        = sa.Op{Name: "Padding", Unit: sa.UPaddingTop, Decode: func(d unsafe.Pointer, x Attr) { decodeEdges(&padding, d, x, false) }}
	paddingLogicalOp = sa.Op{Name: "Padding", Unit: sa.UPaddingTop, Decode: func(d unsafe.Pointer, x Attr) { decodeEdges(&padding, d, x, true) }}
	paddingEval      = sa.Op{Name: "Padding", Kind: sa.KindReactive, Bind: sa.BindEval, Unit: sa.UPaddingTop, Eval: func(d unsafe.Pointer, x Attr) { evalEdges(&padding, d, x) }}
	marginOp         = sa.Op{Name: "Margin", Unit: sa.UMarginTop, Decode: func(d unsafe.Pointer, x Attr) { decodeEdges(&margin, d, x, false) }}
	marginLogicalOp  = sa.Op{Name: "Margin", Unit: sa.UMarginTop, Decode: func(d unsafe.Pointer, x Attr) { decodeEdges(&margin, d, x, true) }}
	marginEval       = sa.Op{Name: "Margin", Kind: sa.KindReactive, Bind: sa.BindEval, Unit: sa.UMarginTop, Eval: func(d unsafe.Pointer, x Attr) { evalEdges(&margin, d, x) }}
	bordersOp        = sa.Op{Name: "BorderWidth", Unit: sa.UBordersTop, Decode: func(d unsafe.Pointer, x Attr) { decodeEdges(&borders, d, x, false) }}
	bordersLogicalOp = sa.Op{Name: "BorderWidth", Unit: sa.UBordersTop, Decode: func(d unsafe.Pointer, x Attr) { decodeEdges(&borders, d, x, true) }}
)

var hitslop = edgeUnits{off: sa.OffHitSlopTop, flagsOff: sa.OffHitSlopFlags, top: sa.UHitSlopTop, right: sa.UHitSlopRight,
	bottom: sa.UHitSlopBottom, left: sa.UHitSlopLeft, flags: sa.UHitSlopFlags}

var (
	hitslopOp        = sa.Op{Name: "HitSlop", Unit: sa.UHitSlopTop, Decode: func(d unsafe.Pointer, x Attr) { decodeEdges(&hitslop, d, x, false) }}
	hitslopLogicalOp = sa.Op{Name: "HitSlop", Unit: sa.UHitSlopTop, Decode: func(d unsafe.Pointer, x Attr) { decodeEdges(&hitslop, d, x, true) }}
	hitslopEval      = sa.Op{Name: "HitSlop", Kind: sa.KindReactive, Bind: sa.BindEval, Unit: sa.UHitSlopTop, Eval: func(d unsafe.Pointer, x Attr) { evalEdges(&hitslop, d, x) }}
)

// Padding is the room inside the element's edges, around its children,
// in DIPs, as CSS's padding takes it: one value for all four sides; two
// for the top and bottom, then the sides; three for the top, the sides,
// then the bottom; or four for the top, right, bottom and left. It takes
// Edges too, s.Padding(s.Pad(8, 12, 8, 24).Logical()) for sides that
// swap right to left, and a function, signal or memo of a number or of
// Edges. PaddingX, PaddingTop and the others set some sides.
func Padding[V EdgesValue](v V, more ...float32) Attr {
	if x, ok := edgesOf(&paddingOp, &paddingLogicalOp, any((*V)(nil)), unsafe.Pointer(&v), more); ok {
		return x
	}
	switch x := any(v).(type) {
	case func() float32, func() float64, func() Edges, *reactive.Signal[float32], *reactive.Signal[float64],
		*reactive.Signal[Edges], *reactive.Memo[float32], *reactive.Memo[float64], *reactive.Memo[Edges]:
		return edgesReactive(&paddingEval, x, more)
	}
	panic("unreachable")
}

// HitSlop is how far past its box the element takes the pointer, in DIPs,
// as Padding takes its values, so that a small control is easy to hit: an
// icon of 18 DIPs with s.HitSlop(6) hovers, shows its cursor and takes
// presses and clicks over 30. It lays out and paints as without one.
//
// The slop gives way to what else is there: a neighbour takes the pointer
// in its own box, and between two slops the nearer element does. Over the
// element's own ancestors, as a clickable row it is in, the slop is the
// element's. It stops where an ancestor clips (Overflow), an element's
// HitTest decides in it too, and a negative value is as 0.
func HitSlop[V EdgesValue](v V, more ...float32) Attr {
	if x, ok := edgesOf(&hitslopOp, &hitslopLogicalOp, any((*V)(nil)), unsafe.Pointer(&v), more); ok {
		return x
	}
	switch x := any(v).(type) {
	case func() float32, func() float64, func() Edges, *reactive.Signal[float32], *reactive.Signal[float64],
		*reactive.Signal[Edges], *reactive.Memo[float32], *reactive.Memo[float64], *reactive.Memo[Edges]:
		return edgesReactive(&hitslopEval, x, more)
	}
	panic("unreachable")
}

// Margin is the room outside the element's edges, which its parent keeps
// around it, as Padding takes it: a side of AutoMargin takes the room
// left on it, as CSS's margin: auto.
func Margin[V EdgesValue](v V, more ...float32) Attr {
	if x, ok := edgesOf(&marginOp, &marginLogicalOp, any((*V)(nil)), unsafe.Pointer(&v), more); ok {
		return x
	}
	switch x := any(v).(type) {
	case func() float32, func() float64, func() Edges, *reactive.Signal[float32], *reactive.Signal[float64],
		*reactive.Signal[Edges], *reactive.Memo[float32], *reactive.Memo[float64], *reactive.Memo[Edges]:
		return edgesReactive(&marginEval, x, more)
	}
	panic("unreachable")
}

// A side of edges: the units it writes, and whether it makes the edges
// logical.
type sideOp struct {
	units    [2]uint8 // the sides it sets, the second 0xff for one
	offs     [2]uintptr
	flags    uint8
	flagsOff uintptr
	logical  bool
}

// putSide writes v to the sides of s.
func putSide(d unsafe.Pointer, s *sideOp, v float32) {
	for i, u := range s.units {
		if u != 0xff {
			sa.Put(d, s.offs[i], uint(u), v)
		}
	}
	if s.logical {
		sa.Put(d, s.flagsOff, uint(s.flags), [2]bool{true, true})
	}
}

var (
	paddingX = sideOp{units: [2]uint8{sa.UPaddingLeft, sa.UPaddingRight}, offs: [2]uintptr{sa.OffPaddingLeft, sa.OffPaddingRight},
		flags: sa.UPaddingFlags, flagsOff: sa.OffPaddingFlags}
	paddingY = sideOp{units: [2]uint8{sa.UPaddingTop, sa.UPaddingBottom}, offs: [2]uintptr{sa.OffPaddingTop, sa.OffPaddingBottom},
		flags: sa.UPaddingFlags, flagsOff: sa.OffPaddingFlags}
	paddingTop    = sideOp{units: [2]uint8{sa.UPaddingTop, 0xff}, offs: [2]uintptr{sa.OffPaddingTop}, flags: sa.UPaddingFlags, flagsOff: sa.OffPaddingFlags}
	paddingRight  = sideOp{units: [2]uint8{sa.UPaddingRight, 0xff}, offs: [2]uintptr{sa.OffPaddingRight}, flags: sa.UPaddingFlags, flagsOff: sa.OffPaddingFlags}
	paddingBottom = sideOp{units: [2]uint8{sa.UPaddingBottom, 0xff}, offs: [2]uintptr{sa.OffPaddingBottom}, flags: sa.UPaddingFlags, flagsOff: sa.OffPaddingFlags}
	paddingLeft   = sideOp{units: [2]uint8{sa.UPaddingLeft, 0xff}, offs: [2]uintptr{sa.OffPaddingLeft}, flags: sa.UPaddingFlags, flagsOff: sa.OffPaddingFlags}
	paddingStart  = sideOp{units: [2]uint8{sa.UPaddingLeft, 0xff}, offs: [2]uintptr{sa.OffPaddingLeft}, flags: sa.UPaddingFlags, flagsOff: sa.OffPaddingFlags, logical: true}
	paddingEnd    = sideOp{units: [2]uint8{sa.UPaddingRight, 0xff}, offs: [2]uintptr{sa.OffPaddingRight}, flags: sa.UPaddingFlags, flagsOff: sa.OffPaddingFlags, logical: true}
	marginX       = sideOp{units: [2]uint8{sa.UMarginLeft, sa.UMarginRight}, offs: [2]uintptr{sa.OffMarginLeft, sa.OffMarginRight},
		flags: sa.UMarginFlags, flagsOff: sa.OffMarginFlags}
	marginY = sideOp{units: [2]uint8{sa.UMarginTop, sa.UMarginBottom}, offs: [2]uintptr{sa.OffMarginTop, sa.OffMarginBottom},
		flags: sa.UMarginFlags, flagsOff: sa.OffMarginFlags}
	marginTop    = sideOp{units: [2]uint8{sa.UMarginTop, 0xff}, offs: [2]uintptr{sa.OffMarginTop}, flags: sa.UMarginFlags, flagsOff: sa.OffMarginFlags}
	marginRight  = sideOp{units: [2]uint8{sa.UMarginRight, 0xff}, offs: [2]uintptr{sa.OffMarginRight}, flags: sa.UMarginFlags, flagsOff: sa.OffMarginFlags}
	marginBottom = sideOp{units: [2]uint8{sa.UMarginBottom, 0xff}, offs: [2]uintptr{sa.OffMarginBottom}, flags: sa.UMarginFlags, flagsOff: sa.OffMarginFlags}
	marginLeft   = sideOp{units: [2]uint8{sa.UMarginLeft, 0xff}, offs: [2]uintptr{sa.OffMarginLeft}, flags: sa.UMarginFlags, flagsOff: sa.OffMarginFlags}
	marginStart  = sideOp{units: [2]uint8{sa.UMarginLeft, 0xff}, offs: [2]uintptr{sa.OffMarginLeft}, flags: sa.UMarginFlags, flagsOff: sa.OffMarginFlags, logical: true}
	marginEnd    = sideOp{units: [2]uint8{sa.UMarginRight, 0xff}, offs: [2]uintptr{sa.OffMarginRight}, flags: sa.UMarginFlags, flagsOff: sa.OffMarginFlags, logical: true}
	hitslopX     = sideOp{units: [2]uint8{sa.UHitSlopLeft, sa.UHitSlopRight}, offs: [2]uintptr{sa.OffHitSlopLeft, sa.OffHitSlopRight},
		flags: sa.UHitSlopFlags, flagsOff: sa.OffHitSlopFlags}
	hitslopY = sideOp{units: [2]uint8{sa.UHitSlopTop, sa.UHitSlopBottom}, offs: [2]uintptr{sa.OffHitSlopTop, sa.OffHitSlopBottom},
		flags: sa.UHitSlopFlags, flagsOff: sa.OffHitSlopFlags}
	hitslopTop    = sideOp{units: [2]uint8{sa.UHitSlopTop, 0xff}, offs: [2]uintptr{sa.OffHitSlopTop}, flags: sa.UHitSlopFlags, flagsOff: sa.OffHitSlopFlags}
	hitslopRight  = sideOp{units: [2]uint8{sa.UHitSlopRight, 0xff}, offs: [2]uintptr{sa.OffHitSlopRight}, flags: sa.UHitSlopFlags, flagsOff: sa.OffHitSlopFlags}
	hitslopBottom = sideOp{units: [2]uint8{sa.UHitSlopBottom, 0xff}, offs: [2]uintptr{sa.OffHitSlopBottom}, flags: sa.UHitSlopFlags, flagsOff: sa.OffHitSlopFlags}
	hitslopLeft   = sideOp{units: [2]uint8{sa.UHitSlopLeft, 0xff}, offs: [2]uintptr{sa.OffHitSlopLeft}, flags: sa.UHitSlopFlags, flagsOff: sa.OffHitSlopFlags}
	hitslopStart  = sideOp{units: [2]uint8{sa.UHitSlopLeft, 0xff}, offs: [2]uintptr{sa.OffHitSlopLeft}, flags: sa.UHitSlopFlags, flagsOff: sa.OffHitSlopFlags, logical: true}
	hitslopEnd    = sideOp{units: [2]uint8{sa.UHitSlopRight, 0xff}, offs: [2]uintptr{sa.OffHitSlopRight}, flags: sa.UHitSlopFlags, flagsOff: sa.OffHitSlopFlags, logical: true}
)

// reactiveOf returns the attribute of op, reactive, for x, a function,
// signal or memo of T.
func reactiveOf[T any](op *sa.Op, x any) Attr {
	switch x := x.(type) {
	case func() T:
		return sa.Make(op, uint64(sa.SrcFunc), 0, sa.FuncPtr(x))
	case *reactive.Signal[T]:
		return sa.Make(op, uint64(sa.SrcSignal), 0, unsafe.Pointer(x))
	case *reactive.Memo[T]:
		return sa.Make(op, uint64(sa.SrcMemo), 0, unsafe.Pointer(x))
	}
	panic("unreachable")
}

// lengthNum marks a reactive length given numbers of DIPs.
const lengthNum = 1 << 9

// reactiveLength returns the attribute of op, a reactive length, for x,
// a function, signal or memo of a number of DIPs.
func reactiveLength(op *sa.Op, x any) Attr {
	src, p, _ := numberSource(x)
	return sa.Make(op, src|lengthNum, 0, p)
}

// readLength reads the length of a reactive length's source.
func readLength(a uint64, p unsafe.Pointer) Length {
	if a&lengthNum != 0 {
		return Px(readNumber(a&^lengthNum, p))
	}
	return sa.Read[Length](sa.Src(a), p)
}

// readOffset reads the length of a reactive inset's source: numbers of
// DIPs less than 0 too (Offset).
func readOffset(a uint64, p unsafe.Pointer) Length {
	if a&lengthNum != 0 {
		return Offset(readNumber(a&^lengthNum, p))
	}
	return sa.Read[Length](sa.Src(a), p)
}

// reactiveNum returns the attribute of op, reactive, for x, a function,
// signal or memo of a number.
func reactiveNum(op *sa.Op, x any) Attr {
	src, p, _ := numberSource(x)
	return sa.Make(op, src, 0, p)
}

// numberSource returns the source of v if it is a function, signal or
// memo of a number, as a reactive number attribute holds it.
func numberSource(v any) (src uint64, p unsafe.Pointer, ok bool) {
	switch x := v.(type) {
	case func() float32:
		return uint64(sa.SrcFunc), sa.FuncPtr(x), true
	case *reactive.Signal[float32]:
		return uint64(sa.SrcSignal), unsafe.Pointer(x), true
	case *reactive.Memo[float32]:
		return uint64(sa.SrcMemo), unsafe.Pointer(x), true
	case func() float64:
		return uint64(sa.SrcFunc) | f64, sa.FuncPtr(x), true
	case *reactive.Signal[float64]:
		return uint64(sa.SrcSignal) | f64, unsafe.Pointer(x), true
	case *reactive.Memo[float64]:
		return uint64(sa.SrcMemo) | f64, unsafe.Pointer(x), true
	}
	return 0, nil, false
}

var (
	borderWidthOp = sa.Op{Name: "BorderWidth", Unit: sa.UBorderWidth, Decode: func(d unsafe.Pointer, x Attr) {
		a, _, _ := sa.Words(x)
		putBorderWidth(d, f32(a))
	}}
	borderWidthEval = sa.Op{Name: "BorderWidth", Kind: sa.KindReactive, Bind: sa.BindEval, Unit: sa.UBorderWidth, Eval: func(d unsafe.Pointer, x Attr) {
		a, _, p := sa.Words(x)
		putBorderWidth(d, readNumber(a, p))
	}}
)

// putBorderWidth writes the border's width, taking away the sides
// BorderWidth gave each.
func putBorderWidth(d unsafe.Pointer, v float32) {
	sa.Put(d, sa.OffBorderWidth, sa.UBorderWidth, v)
	for _, u := range [...]uint{sa.UBordersTop, sa.UBordersRight, sa.UBordersBottom, sa.UBordersLeft, sa.UBordersFlags} {
		sa.Clear(d, u)
	}
}

// borderWidthOf returns the attribute of BorderWidth for the constant
// at p and more, if t is a constant's type.
func borderWidthOf(t any, p unsafe.Pointer, more []float32) (Attr, bool) {
	if w, ok := number(t, p); ok && len(more) == 0 {
		return sa.Make(&borderWidthOp, w32(w), 0, nil), true
	}
	return edgesOf(&bordersOp, &bordersLogicalOp, t, p, more)
}

// BorderWidth outlines the element inside its edges, in DIPs, with
// BorderColor: one width for every side, or one for each, as Padding
// takes them (a line below a header: s.BorderWidth(0, 0, 1, 0)). A
// function, signal or memo gives one width for every side.
func BorderWidth[V EdgesValue](v V, more ...float32) Attr {
	if x, ok := borderWidthOf(any((*V)(nil)), unsafe.Pointer(&v), more); ok {
		return x
	}
	switch x := any(v).(type) {
	case func() float32, func() float64, *reactive.Signal[float32], *reactive.Signal[float64],
		*reactive.Memo[float32], *reactive.Memo[float64]:
		if len(more) > 0 {
			panic("style: s.BorderWidth given a function, signal or memo and more values")
		}
		return reactiveNum(&borderWidthEval, x)
	case func() Edges, *reactive.Signal[Edges], *reactive.Memo[Edges]:
		panic("style: s.BorderWidth given a function, signal or memo of Edges; give one of a number")
	}
	panic("unreachable")
}

var (
	radiusOp = sa.Op{Name: "Radius", Unit: sa.URadius, Decode: func(d unsafe.Pointer, x Attr) {
		a, _, _ := sa.Words(x)
		sa.Put(d, sa.OffRadius, sa.URadius, f32(a))
		sa.Clear(d, sa.UCorners)
	}}
	radiusEval = sa.Op{Name: "Radius", Kind: sa.KindReactive, Bind: sa.BindEval, Unit: sa.URadius, Eval: func(d unsafe.Pointer, x Attr) {
		a, _, p := sa.Words(x)
		sa.Put(d, sa.OffRadius, sa.URadius, readNumber(a, p))
		sa.Clear(d, sa.UCorners)
	}}
	cornersOp = sa.Op{Name: "Radius", Unit: sa.UCorners, Decode: func(d unsafe.Pointer, x Attr) {
		a, b, _ := sa.Words(x)
		sa.Put(d, sa.OffCorners, sa.UCorners, Round(f32(a), f32(a>>32), f32(b), f32(b>>32)))
		sa.Clear(d, sa.URadius)
	}}
)

// CornersValue is what Radius takes: a radius, or a function, signal or
// memo of one.
type CornersValue interface {
	int | float32 | float64 | func() float32 | func() float64 |
		*reactive.Signal[float32] | *reactive.Signal[float64] | *reactive.Memo[float32] | *reactive.Memo[float64]
}

// Radius rounds the element's corners by v DIPs, or each by its own
// radius as CSS's border-radius takes them: the top left and bottom
// right, then the top right and bottom left; the top left, the top right
// and bottom left, then the bottom right; or the top left, top right,
// bottom right and bottom left (s.Radius(12, 12, 0, 0): a sheet's top).
func Radius[V CornersValue](v V, more ...float32) Attr {
	if x, ok := radiusOf(any((*V)(nil)), unsafe.Pointer(&v), more); ok {
		return x
	}
	switch x := any(v).(type) {
	case func() float32, func() float64, *reactive.Signal[float32], *reactive.Signal[float64],
		*reactive.Memo[float32], *reactive.Memo[float64]:
		if len(more) > 0 {
			panic("style: s.Radius given a function, signal or memo and more radii")
		}
		return reactiveNum(&radiusEval, x)
	}
	panic("unreachable")
}

// radiusOf returns the attribute of Radius for the constant at p and
// more, if t is a constant's type.
func radiusOf(t any, p unsafe.Pointer, more []float32) (Attr, bool) {
	r, ok := number(t, p)
	if !ok {
		return Attr{}, false
	}
	var c Corners
	switch len(more) {
	case 0:
		return sa.Make(&radiusOp, w32(r), 0, nil), true
	case 1:
		c = Round(r, more[0])
	case 2:
		c = Round(r, more[0], more[1])
	default:
		c = Round(r, more[0], more[1], more[2])
	}
	return sa.Make(&cornersOp, w32(c.TopLeft)|w32(c.TopRight)<<32, w32(c.BottomRight)|w32(c.BottomLeft)<<32, nil), true
}

// ShadowValue is what Shadow takes: a shadow or a list of them, or a
// function, signal or memo of either.
type ShadowValue interface {
	BoxShadow | func() BoxShadow | *reactive.Signal[BoxShadow] | *reactive.Memo[BoxShadow] |
		[]BoxShadow | func() []BoxShadow | *reactive.Signal[[]BoxShadow] | *reactive.Memo[[]BoxShadow]
}

// shadowList is the shadows of a Shadow given more than one.
type shadowList struct {
	first BoxShadow
	rest  *[]BoxShadow
}

var (
	shadowOp = sa.Op{Name: "Shadow", Unit: sa.UShadow, Decode: func(d unsafe.Pointer, x Attr) {
		_, _, p := sa.Words(x)
		l := (*shadowList)(p)
		sa.Put(d, sa.OffShadow, sa.UShadow, l.first)
		sa.Put(d, sa.OffShadows, sa.UShadows, l.rest)
	}}
	shadowEval = sa.Op{Name: "Shadow", Kind: sa.KindReactive, Bind: sa.BindEval, Unit: sa.UShadow, Eval: func(d unsafe.Pointer, x Attr) {
		a, _, p := sa.Words(x)
		sa.Put(d, sa.OffShadow, sa.UShadow, sa.Read[BoxShadow](sa.Src(a), p))
		sa.Clear(d, sa.UShadows)
	}}
	shadowsEval = sa.Op{Name: "Shadow", Kind: sa.KindReactive, Bind: sa.BindEval, Unit: sa.UShadow, Eval: func(d unsafe.Pointer, x Attr) {
		a, _, p := sa.Words(x)
		putShadows(d, sa.Read[[]BoxShadow](sa.Src(a), p))
	}}
)

// putShadows writes a list of shadows: the first, and the others after
// it, copied; none for an empty list.
func putShadows(d unsafe.Pointer, l []BoxShadow) {
	var first BoxShadow
	var rest *[]BoxShadow
	if len(l) > 0 {
		first = l[0]
	}
	if len(l) > 1 {
		r := append([]BoxShadow(nil), l[1:]...)
		rest = &r
	}
	sa.Put(d, sa.OffShadow, sa.UShadow, first)
	sa.Put(d, sa.OffShadows, sa.UShadows, rest)
}

// Shadow is the shadows the element casts, painted in order, each over
// those before it, outer ones under the background and inset ones over
// it, as CSS's box-shadow lists them. It sets all of them:
// s.Shadow(s.BoxShadow{}) casts none.
//
//	var raised = s.Shadow(
//		s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.12)},
//		s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.08)},
//	)
//
// A list of them, or a function, signal or memo of one, gives as many
// as it holds, which may change: a card's shadows deepen as it lifts.
//
//	s.Shadow(func() []s.BoxShadow {
//		if lifted.Get() {
//			return deep
//		}
//		return flat
//	})
//
// It holds its shadows by pointer: share them as package variables.
func Shadow[V ShadowValue](v V, more ...BoxShadow) Attr {
	if x, ok := is[BoxShadow](&v); ok {
		return shadowsOf(x, more)
	}
	if x, ok := is[[]BoxShadow](&v); ok {
		if len(more) > 0 {
			panic("style: s.Shadow given a list and more shadows")
		}
		if len(x) == 0 {
			return shadowsOf(BoxShadow{}, nil)
		}
		return shadowsOf(x[0], x[1:])
	}
	if len(more) > 0 {
		panic("style: s.Shadow given a function, signal or memo and more shadows")
	}
	switch x := any(v).(type) {
	case func() BoxShadow, *reactive.Signal[BoxShadow], *reactive.Memo[BoxShadow]:
		return reactiveOf[BoxShadow](&shadowEval, x)
	case func() []BoxShadow, *reactive.Signal[[]BoxShadow], *reactive.Memo[[]BoxShadow]:
		return reactiveOf[[]BoxShadow](&shadowsEval, x)
	}
	panic("unreachable")
}

// shadowsOf returns the attribute of constant shadows: first, then more.
func shadowsOf(first BoxShadow, more []BoxShadow) Attr {
	if len(more) == 0 {
		return sa.Make(&shadowOp, 0, 0, unsafe.Pointer(oneShadow(first)))
	}
	l := &shadowList{first: first}
	rest := append([]BoxShadow(nil), more...)
	l.rest = &rest
	return sa.Make(&shadowOp, 0, 0, unsafe.Pointer(l))
}

// shadowCache keeps the lists of one shadow made last, by a hash of it:
// a list never changes, and the decoder copies the shadow out of it, so
// the same shadow given each time a function runs, as a Dynamic's, takes
// the list made before rather than allocate one.
var shadowCache [256]atomic.Pointer[shadowList]

// oneShadow returns a list of the shadow s alone.
func oneShadow(s BoxShadow) *shadowList {
	h := math.Float32bits(s.X)*0x9e3779b1 ^ math.Float32bits(s.Y)*0x85ebca77 ^ math.Float32bits(s.Blur)*0xc2b2ae3d ^
		math.Float32bits(s.Spread)*0x27d4eb2f ^ uint32(s.Color.R)<<24 ^ uint32(s.Color.G)<<16 ^ uint32(s.Color.B)<<8 ^ uint32(s.Color.A)
	slot := &shadowCache[(h^h>>16)&255]
	if l := slot.Load(); l != nil && l.first == s {
		return l
	}
	l := &shadowList{first: s}
	slot.Store(l)
	return l
}

// TransformValue is what Pose takes: a transform, or a function, signal
// or memo of one.
type TransformValue interface {
	Transform | func() Transform | *reactive.Signal[Transform] | *reactive.Memo[Transform]
}

// The units of a pose, in the order of Transform's fields.
var poseUnits = [...]uint{
	sa.UPoseX, sa.UPoseY, sa.UPoseXPercent, sa.UPoseYPercent, sa.UPoseScale, sa.UPoseRotate,
	sa.UPoseOriginX, sa.UPoseOriginY, sa.UPoseScaleX, sa.UPoseScaleY, sa.UPoseSkewX, sa.UPoseSkewY,
	sa.UPoseRotateX, sa.UPoseRotateY, sa.UPoseZ, sa.UPosePerspective,
}

// putPose writes every part of a pose.
func putPose(d unsafe.Pointer, t *Transform) {
	*(*Transform)(unsafe.Add(d, sa.OffPoseX)) = *t
	for _, u := range poseUnits {
		sa.Mark(d, u)
	}
}

var (
	poseOp = sa.Op{Name: "Pose", Unit: sa.UPoseX, Decode: func(d unsafe.Pointer, x Attr) {
		_, _, p := sa.Words(x)
		putPose(d, (*Transform)(p))
	}}
	poseEval = sa.Op{Name: "Pose", Kind: sa.KindReactive, Bind: sa.BindEval, Unit: sa.UPoseX, Eval: func(d unsafe.Pointer, x Attr) {
		a, _, p := sa.Words(x)
		t := sa.Read[Transform](sa.Src(a), p)
		putPose(d, &t)
	}}
)

// Pose moves, scales and turns the element and what is inside it where
// it paints, after layout, and where the pointer finds it: every part of
// it, those it does not set going back to none, so that
// s.Pose(s.Transform{}) takes away the pose of the attributes before
// it. Translate, X, Y, Scale, Rotate and the others set one part each,
// as CSS's translate, scale and rotate, which a state or a transition
// sets over the others:
//
//	s.Of(s.Scale(0.98), s.Hover(s.Y(-2)))
//
// An animated value poses it at paint, with no binding: ui.LivePose.
func Pose[V TransformValue](v V) Attr {
	if x, ok := is[Transform](&v); ok {
		return sa.Make(&poseOp, 0, 0, unsafe.Pointer(&x))
	}
	switch x := any(v).(type) {
	case func() Transform, *reactive.Signal[Transform], *reactive.Memo[Transform]:
		return reactiveOf[Transform](&poseEval, x)
	}
	panic("unreachable")
}

// scaled is a scale as a Transform holds it, where 0 keeps the size: the
// least scale for 0, which shows nothing.
func scaled(v float32) float32 {
	if v == 0 {
		return 1e-6
	}
	return v
}

// putPair writes two parts of a pose from the words of a constant.
func putPair(d unsafe.Pointer, x Attr, offX, offY uintptr, ux, uy uint) {
	a, _, _ := sa.Words(x)
	sa.Put(d, offX, ux, f32(a))
	sa.Put(d, offY, uy, f32(a>>32))
}

var (
	translateOp = sa.Op{Name: "Translate", Unit: sa.UPoseX, Decode: func(d unsafe.Pointer, x Attr) {
		putPair(d, x, sa.OffPoseX, sa.OffPoseY, sa.UPoseX, sa.UPoseY)
	}}
	translatePercentOp = sa.Op{Name: "TranslatePercent", Unit: sa.UPoseXPercent, Decode: func(d unsafe.Pointer, x Attr) {
		putPair(d, x, sa.OffPoseXPercent, sa.OffPoseYPercent, sa.UPoseXPercent, sa.UPoseYPercent)
	}}
	skewOp = sa.Op{Name: "Skew", Unit: sa.UPoseSkewX, Decode: func(d unsafe.Pointer, x Attr) {
		putPair(d, x, sa.OffPoseSkewX, sa.OffPoseSkewY, sa.UPoseSkewX, sa.UPoseSkewY)
	}}
	originOp = sa.Op{Name: "Origin", Unit: sa.UPoseOriginX, Decode: func(d unsafe.Pointer, x Attr) {
		a, _, _ := sa.Words(x)
		sa.Put(d, sa.OffPoseOriginX, sa.UPoseOriginX, Frac(f32(a)))
		sa.Put(d, sa.OffPoseOriginY, sa.UPoseOriginY, Frac(f32(a>>32)))
	}}
)

// Translate moves the element x DIPs right and y down where it paints
// (Pose), as CSS's translate: the elements around it stay where the
// layout put them. X and Y move it along one axis, and take a function,
// signal or memo.
func Translate(x, y float32) Attr { return sa.Make(&translateOp, w32(x)|w32(y)<<32, 0, nil) }

// TranslatePercent moves the element by x and y percent of its own width
// and height where it paints, as CSS's translate(-50%, -50%).
func TranslatePercent(x, y float32) Attr {
	return sa.Make(&translatePercentOp, w32(x)|w32(y)<<32, 0, nil)
}

// Skew slants the element by x degrees along the horizontal axis and y
// along the vertical, as CSS's skew().
func Skew(x, y float32) Attr { return sa.Make(&skewOp, w32(x)|w32(y)<<32, 0, nil) }

// Origin is the point the element scales and turns around: x and y are
// parts of its box from its left and top edges (0.5, 0.5, its center,
// by default), as CSS's transform-origin.
func Origin(x, y float32) Attr { return sa.Make(&originOp, w32(x)|w32(y)<<32, 0, nil) }

var attachOp = sa.Op{Name: "Attach", Unit: sa.UAttach, Decode: func(d unsafe.Pointer, x Attr) {
	a, _, _ := sa.Words(x)
	sa.Put(d, sa.OffAttach, sa.UAttach, Attachment(a))
}}

// Attach takes the element out of its parent's flow, as Position
// Absolute does, and puts its point self on the point at of its parent's
// padding box: s.Attach(s.AnchorTopRight, s.AnchorCenter) centers a
// badge on its parent's top right corner, and s.Attach(s.AnchorBottomRight,
// s.AnchorBottomRight) puts a button in its bottom right corner. Top,
// Right, Bottom and Left then move it from there; it keeps its own size.
func Attach(at, self Anchor) Attr { return sa.Make(&attachOp, uint64(attachment(at, self)), 0, nil) }

// putUnderline writes a wavy or dotted underline, taking the other away
// when on.
// putBreakAll writes s.BreakAll, telling package ui as it is on, which
// links breaking lines between any graphemes only then (sa.Uses).
func putBreakAll(d unsafe.Pointer, on bool) {
	sa.Put(d, sa.OffBreakAll, sa.UBreakAll, on)
	if on && sa.Uses != nil {
		sa.Uses.BreakAll()
	}
}

func putUnderline(d unsafe.Pointer, on, wavy bool) {
	off, u, other := sa.OffWavyUnderline, uint(sa.UWavyUnderline), uint(sa.UDottedUnderline)
	if !wavy {
		off, u, other = sa.OffDottedUnderline, sa.UDottedUnderline, sa.UWavyUnderline
	}
	sa.Put(d, off, u, on)
	if on {
		sa.Clear(d, other)
	}
}

var (
	sizeOp = sa.Op{Name: "Size", Unit: sa.UWidth, Decode: func(d unsafe.Pointer, x Attr) {
		a, _, _ := sa.Words(x)
		w, h := Length(f32(a)), Length(f32(a>>32))
		if w != 0 {
			sa.Put(d, sa.OffWidth, sa.UWidth, w)
		}
		if h != 0 {
			sa.Put(d, sa.OffHeight, sa.UHeight, h)
		}
	}}
	sizeEval = sa.Op{Name: "Size", Kind: sa.KindReactive, Bind: sa.BindEval, Unit: sa.UWidth, Eval: func(d unsafe.Pointer, x Attr) {
		a, _, p := sa.Words(x)
		v := readLength(a, p)
		if v != 0 {
			sa.Put(d, sa.OffWidth, sa.UWidth, v)
			sa.Put(d, sa.OffHeight, sa.UHeight, v)
		}
	}}
	insetsOp = sa.Op{Name: "Insets", Unit: sa.UTop, Decode: func(d unsafe.Pointer, x Attr) {
		a, b, _ := sa.Words(x)
		t, r, bt, l := Length(f32(a)), Length(f32(a>>32)), Length(f32(b)), Length(f32(b>>32))
		if t != 0 {
			sa.Put(d, sa.OffTop, sa.UTop, t)
		}
		if r != 0 {
			sa.Put(d, sa.OffRight, sa.URight, r)
		}
		if bt != 0 {
			sa.Put(d, sa.OffBottom, sa.UBottom, bt)
		}
		if l != 0 {
			sa.Put(d, sa.OffLeft, sa.ULeft, l)
		}
	}}
	insetsEval = sa.Op{Name: "Insets", Kind: sa.KindReactive, Bind: sa.BindEval, Unit: sa.UTop, Eval: func(d unsafe.Pointer, x Attr) {
		a, _, p := sa.Words(x)
		v := readOffset(a, p)
		if v != 0 {
			sa.Put(d, sa.OffTop, sa.UTop, v)
			sa.Put(d, sa.OffRight, sa.URight, v)
			sa.Put(d, sa.OffBottom, sa.UBottom, v)
			sa.Put(d, sa.OffLeft, sa.ULeft, v)
		}
	}}
)

// Size sets Width and Height together: one value makes a square of w×w
// (s.Size(24), s.Size(s.Fill)), and two set width and height separately
// (s.Size(120, 40), s.Size(s.Fill, 48)). A function, signal or memo sets
// both sides reactively.
func Size[V LengthValue](w V, h ...Length) Attr {
	if lv, ok := constLength(any((*V)(nil)), unsafe.Pointer(&w)); ok {
		hv := lv
		if len(h) > 0 {
			hv = h[0]
			if hv == 0 {
				hv = lengthZero
			}
		}
		return sa.Make(&sizeOp, w32(float32(lv))|w32(float32(hv))<<32, 0, nil)
	}
	if len(h) > 0 {
		panic("style: s.Size given a function, signal or memo and a height")
	}
	switch x := any(w).(type) {
	case func() Length, *reactive.Signal[Length], *reactive.Memo[Length]:
		return reactiveOf[Length](&sizeEval, x)
	case func() float32, func() float64, *reactive.Signal[float32], *reactive.Signal[float64],
		*reactive.Memo[float32], *reactive.Memo[float64]:
		return reactiveLength(&sizeEval, x)
	}
	panic("unreachable")
}

func constLength(t any, p unsafe.Pointer) (Length, bool) {
	if _, ok := t.(*Length); ok {
		return *(*Length)(p), true
	}
	if n, ok := number(t, p); ok {
		return Px(n), true
	}
	return 0, false
}

func constOffset(t any, p unsafe.Pointer) (Length, bool) {
	if _, ok := t.(*Length); ok {
		return *(*Length)(p), true
	}
	if n, ok := number(t, p); ok {
		return Offset(n), true
	}
	return 0, false
}

// Insets sets Top, Right, Bottom and Left together, as CSS's inset
// shorthand: one value for all four sides (s.Insets(0) fills the parent
// with s.Position(s.Absolute)), two for top/bottom and right/left, three
// for top, sides and bottom, or four for top, right, bottom and left.
// A function, signal or memo sets all four sides reactively.
func Insets[V LengthValue](v V, more ...float32) Attr {
	if first, ok := constOffset(any((*V)(nil)), unsafe.Pointer(&v)); ok {
		var t, r, b, l Length
		switch len(more) {
		case 0:
			t, r, b, l = first, first, first, first
		case 1:
			m := Offset(more[0])
			t, r, b, l = first, m, first, m
		case 2:
			m0, m1 := Offset(more[0]), Offset(more[1])
			t, r, b, l = first, m0, m1, m0
		default:
			t, r, b, l = first, Offset(more[0]), Offset(more[1]), Offset(more[2])
		}
		return sa.Make(&insetsOp, w32(float32(t))|w32(float32(r))<<32, w32(float32(b))|w32(float32(l))<<32, nil)
	}
	if len(more) > 0 {
		panic("style: s.Insets given a function, signal or memo and more values")
	}
	switch x := any(v).(type) {
	case func() Length, *reactive.Signal[Length], *reactive.Memo[Length]:
		return reactiveOf[Length](&insetsEval, x)
	case func() float32, func() float64, *reactive.Signal[float32], *reactive.Signal[float64],
		*reactive.Memo[float32], *reactive.Memo[float64]:
		return reactiveLength(&insetsEval, x)
	}
	panic("unreachable")
}
