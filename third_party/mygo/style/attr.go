package style

import (
	"math"
	"unsafe"

	"github.com/egoist/mygo/internal/reactive"
	sa "github.com/egoist/mygo/internal/styleattr"
)

// Attr is a style attribute: one property set to a value (Width,
// Background), a bundle of attributes (Of), the attributes of a state
// (Hover), or attributes switched on and off (When). Element.Style takes
// a list of them, and later attributes win:
//
//	var card = s.Of(s.Padding(12), s.Radius(8), s.Background(s.Palette.Surface))
//
//	ui.Box().Style(card, s.Width(240))
//
// The zero Attr sets nothing. An Attr is a small value: making one
// allocates nothing but for values held by pointer (a Transform, shadows,
// an Inset), and a list passed to Style stays on the stack.
type Attr = sa.Attr

// Of returns the attributes as one, a bundle, decoded once, now: share
// bundles as package variables, and give an element one or more of them
// with the attributes of its own:
//
//	var (
//		row     = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Hover(s.Background(s.Palette.SurfaceHover)))
//		actions = s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)))
//	)
//
// Later attributes win over earlier ones, those of a bundle as its own:
// s.Of(card, s.Padding(0)) is a card without padding. A bundle holding
// attributes that change (a function, signal or memo, When, Dynamic)
// keeps them in order, and each element given it binds them anew.
func Of(attrs ...Attr) Attr {
	n, consts := 0, true
	var only *Attr
	for i := range attrs {
		if x := &attrs[i]; sa.OpOf(x) != nil {
			n++
			only = x
			consts = consts && static(x)
		}
	}
	switch n {
	case 0:
		return Attr{}
	case 1:
		return *only
	}
	if !consts {
		parts := make([]Attr, 0, n)
		for i := range attrs {
			if sa.OpOf(&attrs[i]) != nil {
				parts = append(parts, attrs[i])
			}
		}
		return sa.Make(&bundleOp, 0, 0, unsafe.Pointer(&sa.Bundle{Parts: parts}))
	}
	b := sa.NewConsts(n)
	if n == len(attrs) {
		b.Consts = b.Consts[:n]
		copy(b.Consts, attrs)
	} else {
		for i := range attrs {
			if sa.OpOf(&attrs[i]) != nil {
				b.Consts = append(b.Consts, attrs[i])
			}
		}
	}
	return sa.Make(&bundleOp, 0, 0, unsafe.Pointer(b))
}

func init() {
	sa.DecodeConsts = func(m unsafe.Pointer, consts []Attr) {
		for i := range consts {
			x := &consts[i]
			if op := sa.OpOf(x); op != nil {
				if op.WordSize != 0 {
					sa.PutWordsFast(m, x)
				} else {
					decodeStatic(m, x, "")
				}
			}
		}
	}
}

var bundleOp = sa.Op{Name: "Of", Kind: sa.KindBundle}

// static reports whether x is a constant: a property, a state, or a
// bundle of constants.
func static(x *Attr) bool {
	op := sa.OpOf(x)
	switch {
	case op == nil:
		return true
	case op.Kind == sa.KindPlain, op.Kind == sa.KindState:
		return true
	case op.Kind == sa.KindBundle:
		_, _, p := sa.Words(*x)
		return (*sa.Bundle)(p).Parts == nil
	}
	return false
}

// decodeStatic decodes x, a constant, into the resolved style m: within
// the attributes of the state named in, which may hold no states, Enter
// or Exit.
func decodeStatic(m unsafe.Pointer, x *Attr, in string) {
	op := sa.OpOf(x)
	if op == nil {
		return
	}
	_, _, p := sa.Words(*x)
	switch op.Kind {
	case sa.KindPlain:
		if op.WordSize != 0 {
			sa.PutWordsFast(m, x)
		} else {
			op.Decode(m, *x)
		}
	case sa.KindBundle:
		b := (*sa.Bundle)(p)
		if in != "" && sa.HasStates(b.Resolved()) {
			panic("style: a bundle with states, Enter or Exit given to s." + in + ": the attributes of a state are properties")
		}
		sa.Merge(m, b.Resolved(), sa.Fresh)
	case sa.KindState:
		if in != "" {
			panic("style: s." + op.Name + " inside s." + in + ": the attributes of a state, Enter or Exit are properties, not states")
		}
		at := (*unsafe.Pointer)(unsafe.Add(m, op.Off))
		*at = sa.Fresh.Join(*at, (*sa.Bundle)(p).Resolved())
		sa.Mark(m, uint(op.Unit))
	default:
		if in != "" {
			panic("style: " + describe(op) + " inside s." + in + ": the attributes of a state, Enter or Exit are constants")
		}
		panic("style: " + describe(op) + " is not a constant")
	}
}

// describe names an attribute that is not a constant.
func describe(op *sa.Op) string {
	switch op.Kind {
	case sa.KindReactive:
		return "s." + op.Name + " given a function, signal or memo"
	case sa.KindBundle:
		return "a bundle of attributes that change"
	case sa.KindLive:
		return "ui." + op.Name
	}
	return "s." + op.Name
}

// state returns the attributes of a state, decoded once, as op's.
func state(op *sa.Op, attrs []Attr) Attr {
	m := sa.New()
	for i := range attrs {
		decodeStatic(m, &attrs[i], op.Name)
	}
	return sa.Make(op, 0, 0, unsafe.Pointer(&sa.Bundle{Style: m}))
}

// The ops of states, Enter and Exit.
var (
	hoverOp            = sa.Op{Name: "Hover", Kind: sa.KindState, Unit: sa.UHover, Off: sa.OffHover}
	pressedOp          = sa.Op{Name: "Pressed", Kind: sa.KindState, Unit: sa.UPressed, Off: sa.OffPressed}
	focusedOp          = sa.Op{Name: "Focused", Kind: sa.KindState, Unit: sa.UFocused, Off: sa.OffFocused}
	focusVisibleOp     = sa.Op{Name: "FocusVisible", Kind: sa.KindState, Unit: sa.UFocusVisible, Off: sa.OffFocusVisible}
	disabledOp         = sa.Op{Name: "Disabled", Kind: sa.KindState, Unit: sa.UDisabled, Off: sa.OffDisabled}
	checkedOp          = sa.Op{Name: "Checked", Kind: sa.KindState, Unit: sa.UChecked, Off: sa.OffChecked}
	invalidOp          = sa.Op{Name: "Invalid", Kind: sa.KindState, Unit: sa.UInvalid, Off: sa.OffInvalid}
	focusWithinOp      = sa.Op{Name: "FocusWithin", Kind: sa.KindState, Unit: sa.UFocusWithin, Off: sa.OffFocusWithin}
	groupHoverOp       = sa.Op{Name: "GroupHover", Kind: sa.KindState, Unit: sa.UGroupHover, Off: sa.OffGroupHover}
	groupPressedOp     = sa.Op{Name: "GroupPressed", Kind: sa.KindState, Unit: sa.UGroupPressed, Off: sa.OffGroupPressed}
	groupFocusWithinOp = sa.Op{Name: "GroupFocusWithin", Kind: sa.KindState, Unit: sa.UGroupFocusWithin, Off: sa.OffGroupFocusWithin}
	enterOp            = sa.Op{Name: "Enter", Kind: sa.KindState, Unit: sa.UEnter, Off: sa.OffEnter}
	exitOp             = sa.Op{Name: "Exit", Kind: sa.KindState, Unit: sa.UExit, Off: sa.OffExit}
)

// Hover is attributes the element shows while the pointer is over it,
// over its own: s.Hover(s.Background(s.Palette.SurfaceHover)). The
// engine resolves states as it paints, with no binding.
//
// States merge over the element's attributes in this order, each over
// those before it: GroupFocusWithin, GroupHover, GroupPressed,
// FocusWithin, Hover, Pressed, Focused, FocusVisible, Disabled, Checked,
// Invalid; an element's own states win over its group's. The attributes
// of a state are constants: properties and bundles of them, with no
// state, When or value that changes inside (which panics). Two Hovers
// merge, the later over the earlier, as a widget's and the app's do:
// the Hover an app gives a Link keeps its underline. An empty one,
// s.Hover(), takes away the Hover under it, as a widget's.
func Hover(attrs ...Attr) Attr { return state(&hoverOp, attrs) }

// Pressed is attributes the element shows while it is pressed, by the
// pointer or by Space, as Hover's.
func Pressed(attrs ...Attr) Attr { return state(&pressedOp, attrs) }

// Focused is attributes the element shows while it has the focus, as
// CSS's :focus.
func Focused(attrs ...Attr) Attr { return state(&focusedOp, attrs) }

// FocusVisible is attributes the element shows while it has the focus
// the keyboard gave it, as CSS's :focus-visible: a ring that shows as Tab
// reaches the element, but not as a click does.
func FocusVisible(attrs ...Attr) Attr { return state(&focusVisibleOp, attrs) }

// Disabled is attributes the element shows while it is disabled
// (Element.Disabled).
func Disabled(attrs ...Attr) Attr { return state(&disabledOp, attrs) }

// Checked is attributes the element shows while it is checked
// (Element.Checked).
func Checked(attrs ...Attr) Attr { return state(&checkedOp, attrs) }

// Invalid is attributes the element shows while its value is not valid
// (Element.Invalid, a Field's Error).
func Invalid(attrs ...Attr) Attr { return state(&invalidOp, attrs) }

// FocusWithin is attributes the element shows while it or one inside it
// has the focus, as CSS's :focus-within: a field's frame lit while its
// input is typed in.
func FocusWithin(attrs ...Attr) Attr { return state(&focusWithinOp, attrs) }

// GroupHover is attributes the element shows while the nearest group
// around it (Element.Group) is hovered, as Tailwind's group-hover: a
// row's actions that show as the row is hovered, with no binding.
func GroupHover(attrs ...Attr) Attr { return state(&groupHoverOp, attrs) }

// GroupPressed is attributes the element shows while the nearest group
// around it, or one inside it, is pressed, as Tailwind's group-active.
func GroupPressed(attrs ...Attr) Attr { return state(&groupPressedOp, attrs) }

// GroupFocusWithin is attributes the element shows while the focus is
// inside the nearest group around it, as Tailwind's group-focus-within.
func GroupFocusWithin(attrs ...Attr) Attr { return state(&groupFocusWithinOp, attrs) }

// Enter is attributes the element comes from as it appears, with its
// transition (ui.Animate): s.Enter(s.Opacity(0), s.Y(12)) fades it in
// from below. They are constants, as a state's, and merge as states do:
// an empty one takes away a widget's, as a menu that should not move.
func Enter(attrs ...Attr) Attr { return state(&enterOp, attrs) }

// Exit is attributes the element goes to as it leaves, with its
// transition, as Enter's.
func Exit(attrs ...Attr) Attr { return state(&exitOp, attrs) }

var whenOp = sa.Op{Name: "When", Kind: sa.KindWhen, Bind: sa.BindWhen}

// When is attrs switched on while cond is true: a bool, or a function,
// signal or memo of one, which the element follows with one binding,
// switching a layer of attributes decoded once on and off:
//
//	ui.Text(t.Title).Style(title, s.When(t.Done, struck))
//
// Its attributes are constants, as those of states, which they may hold:
// a When inside it, or a value that changes, panics. A constant cond makes
// no binding: When(true, a) is a, and When(false, a) nothing.
func When[C BoolValue](cond C, attrs ...Attr) Attr {
	var src sa.Src
	var p unsafe.Pointer
	switch x := any(cond).(type) {
	case bool:
		if x {
			return Of(attrs...)
		}
		return Attr{}
	case func() bool:
		src, p = sa.SrcFunc, sa.FuncPtr(x)
	case *reactive.Signal[bool]:
		src, p = sa.SrcSignal, unsafe.Pointer(x)
	case *reactive.Memo[bool]:
		src, p = sa.SrcMemo, unsafe.Pointer(x)
	}
	then := Of(attrs...)
	var b *sa.Bundle
	switch op := sa.OpOf(&then); {
	case op == nil:
		b = &sa.Bundle{Style: sa.New()}
	case op.Kind == sa.KindBundle:
		_, _, bp := sa.Words(then)
		b = (*sa.Bundle)(bp)
		if b.Parts != nil {
			for i := range b.Parts {
				if !static(&b.Parts[i]) {
					panic("style: " + describe(sa.OpOf(&b.Parts[i])) + " inside s.When: its attributes are constants")
				}
			}
		}
	default:
		if !static(&then) {
			panic("style: " + describe(op) + " inside s.When: its attributes are constants")
		}
		m := sa.New()
		decodeStatic(m, &then, "")
		b = &sa.Bundle{Style: m}
	}
	return sa.Make(&whenOp, 0, 0, unsafe.Pointer(&sa.When{Src: src, Cond: p, Then: b}))
}

var dynamicOp = sa.Op{Name: "Dynamic", Kind: sa.KindDynamic, Bind: sa.BindDynamic}

// AttrValue is what Dynamic takes: attributes, or a function, signal or
// memo giving them.
type AttrValue interface {
	Attr | func() Attr | *reactive.Signal[Attr] | *reactive.Memo[Attr]
}

// Dynamic is the attributes v gives, which the element follows with one
// binding, as Go that runs again: for a style easier said as code than as
// properties each bound, or switching between bundles made once.
//
//	ui.Box().Style(card, s.Dynamic(func() s.Attr {
//		if selected.Get() {
//			return picked
//		}
//		return s.Of(s.Width(w.Get()), s.Background(tint.Get()))
//	}))
//
// It reads what the attributes it returns read, in the same binding: a
// When's condition, a function given to a property. Prefer properties
// given functions where one property changes (s.Width(func() s.Length
// {…})), and bundles made once where whole styles switch: Of called in
// the function allocates each time it runs.
func Dynamic[V AttrValue](v V) Attr {
	if x, ok := is[Attr](&v); ok {
		return x
	}
	switch x := any(v).(type) {
	case func() Attr:
		return sa.Make(&dynamicOp, uint64(sa.SrcFunc), 0, sa.FuncPtr(x))
	case *reactive.Signal[Attr]:
		return sa.Make(&dynamicOp, uint64(sa.SrcSignal), 0, unsafe.Pointer(x))
	case *reactive.Memo[Attr]:
		return sa.Make(&dynamicOp, uint64(sa.SrcMemo), 0, unsafe.Pointer(x))
	}
	panic("unreachable")
}

// f32 returns the float32 of a word.
func f32(w uint64) float32 { return math.Float32frombits(uint32(w)) }

// w32 returns the word of a float32.
func w32(v float32) uint64 { return uint64(math.Float32bits(v)) }
