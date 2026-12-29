// Package styleattr is what package style's attributes are made of, and
// what package ui reads them with: the attribute value (style.Attr), the
// ops that say what an attribute does, bundles (style.Of) and the merge
// of decoded styles by their units.
//
// An attribute decodes into ui's resolved style, a struct package style
// cannot name, as ui imports style. Its layout is told here instead, by
// units generated from it (units.go, and units64.go and units32.go for
// targets of 64-bit and of 32-bit pointers: go test ./ui -run
// TestStyleUnits -update): where each property lies in the struct, how
// large it is and whether it holds pointers. Decoders write a property
// at its offset and mark its unit set; merges copy the units one style
// sets over another.
// Package ui checks the units against its struct as it starts, so that a
// stale table panics rather than writes in the wrong place.
package styleattr

import (
	"math/bits"
	"sync/atomic"
	"unsafe"

	"github.com/egoist/mygo/internal/reactive"
)

// Attr is an attribute: one property set to a value, a bundle of
// attributes, a state's or a condition's attributes, or a value that
// changes (a function, signal or memo). It is small and holds no
// pointer but p, so that a list of them passed to Element.Style stays on
// the stack.
type Attr struct {
	op   *Op
	a, b uint64
	p    unsafe.Pointer
}

// Make returns an attribute of op with the words a and b and the pointer
// p.
func Make(op *Op, a, b uint64, p unsafe.Pointer) Attr { return Attr{op, a, b, p} }

// OpOf returns the op of x, nil for the zero attribute, which sets
// nothing.
func OpOf(x *Attr) *Op { return x.op }

// Words returns the value words of x.
func Words(x Attr) (a, b uint64, p unsafe.Pointer) { return x.a, x.b, x.p }

// Kind is what an op does.
type Kind uint8

// The kinds of ops.
const (
	// KindPlain writes properties: Decode.
	KindPlain Kind = iota
	// KindBundle is a bundle (style.Of): p is its *Bundle.
	KindBundle
	// KindState is the attributes of a state, of Enter or of Exit: p is
	// the *Bundle of them, constants, which is joined into the state's
	// unit, Op.Unit.
	KindState
	// KindReactive is a property given a function, signal or memo: Eval
	// reads it, tracked, and writes it.
	KindReactive
	// KindWhen is attributes switched on and off: p is its *When.
	KindWhen
	// KindDynamic is attributes a function, signal or memo gives: a is
	// its Src, p it.
	KindDynamic
	// KindLive is an attribute package ui reads as the element mounts
	// (Op.Bind), as an animated value moving it at paint.
	KindLive
)

// Op says what an attribute does. Ops are package variables of the
// packages making attributes, so that an app links the code of only the
// attributes it makes.
type Op struct {
	// Name is the property's name, as its function: "Width", "Hover".
	Name string
	Kind Kind
	// Unit is the unit a state's attributes are joined into, and the
	// first unit a plain op writes; WordSize, when non-zero, says the
	// op's constant form writes that many bytes from Attr's words directly
	// at Off (PutWordsFast); Off is its offset in a resolved style.
	Unit     uint8
	WordSize uint8
	Off      uintptr
	// Decode writes the property into dst, a resolved style.
	Decode func(dst unsafe.Pointer, x Attr)
	// Eval reads a reactive attribute's value, tracked, and writes it
	// into dst.
	Eval func(dst unsafe.Pointer, x Attr)
	// Bind gives x, an attribute that is not a constant (reactive, When,
	// Dynamic, live), to the element id of generation gen, through h:
	// BindEval, BindWhen or BindDynamic, or package ui's own for KindLive.
	Bind func(h Host, id, gen uint32, x Attr)
}

// Host is package ui's window, which binds the attributes that change
// on its elements. The ops of those attributes reach its methods through
// BindEval, BindWhen and BindDynamic alone, so that an app links the code
// binding a kind of attribute only as it makes one: an interface's method
// is linked only where a call of it is.
type Host interface {
	BindEval(id, gen uint32, x Attr)
	BindWhen(id, gen uint32, x Attr)
	BindDynamic(id, gen uint32, x Attr)
}

// BindEval binds x, a property given a function, signal or memo: the
// Bind of reactive ops.
func BindEval(h Host, id, gen uint32, x Attr) { h.BindEval(id, gen, x) }

// BindWhen binds x, a When: the Bind of its op.
func BindWhen(h Host, id, gen uint32, x Attr) { h.BindWhen(id, gen, x) }

// BindDynamic binds x, a Dynamic: the Bind of its op.
func BindDynamic(h Host, id, gen uint32, x Attr) { h.BindDynamic(id, gen, x) }

// Src is where a reactive value comes from.
type Src uint64

// The sources of reactive values: a function, a signal or a memo.
const (
	SrcFunc Src = iota + 1
	SrcSignal
	SrcMemo
)

// Read returns the value of a function, signal or memo of T, as src says
// what p is, tracked.
func Read[T any](src Src, p unsafe.Pointer) T {
	switch src {
	case SrcFunc:
		return (*(*func() T)(unsafe.Pointer(&p)))()
	case SrcSignal:
		return (*reactive.Signal[T])(p).Get()
	}
	return (*reactive.Memo[T])(p).Get()
}

// FuncPtr returns the pointer a func value is.
func FuncPtr[F any](f F) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&f)) }

// Bundle is attributes made one (style.Of), decoded once.
type Bundle struct {
	// Style is the attributes decoded, a resolved style (*Mem): nil when
	// Parts holds them, and until Resolved decodes Consts. Read it with
	// Resolved.
	Style unsafe.Pointer
	// Consts are the attributes of a bundle of constants that Of keeps
	// rather than decode them as it makes it: a bundle given once, as a
	// Dynamic's function makes one each time it runs, is decoded where
	// it is used (DecodeConsts), into memory of the user's, and the 875
	// bytes of a resolved style are made only for one that a style merges
	// (Resolved).
	Consts []Attr
	// Parts are the attributes, in order, of a bundle holding attributes
	// that are not constants (reactive, When, Dynamic, live), which an
	// element mounting it makes bindings of.
	Parts []Attr
	// Cache is package ui's: the serial number of the style table of the
	// window it was last given in (not a pointer, which would keep the
	// window of a package's bundle alive), over the id of Style there.
	Cache atomic.Uint64
}

// NewConsts returns a bundle of constants with room for n attributes in
// its Consts: in the bundle's own memory, one allocation, for as many as
// most hold.
func NewConsts(n int) *Bundle {
	switch {
	case n <= 2:
		cb := new(constsBundle2)
		cb.Consts = cb.inline[:0:n]
		return &cb.Bundle
	case n <= 4:
		cb := new(constsBundle4)
		cb.Consts = cb.inline[:0:n]
		return &cb.Bundle
	case n <= 8:
		cb := new(constsBundle8)
		cb.Consts = cb.inline[:0:n]
		return &cb.Bundle
	}
	return &Bundle{Consts: make([]Attr, 0, n)}
}

// constsBundle2, 4 and 8 are bundles with room for the attributes most
// bundles of constants hold, which their Consts take.
type (
	constsBundle2 struct {
		Bundle
		inline [2]Attr
	}
	constsBundle4 struct {
		Bundle
		inline [4]Attr
	}
	constsBundle8 struct {
		Bundle
		inline [8]Attr
	}
)

// When is attributes switched on while a condition holds.
type When struct {
	Src  Src
	Cond unsafe.Pointer
	Then *Bundle
}

// New returns a new, empty resolved style.
func New() unsafe.Pointer { return unsafe.Pointer(new(Mem)) }

// Mask returns the set units of the resolved style at p.
func Mask(p unsafe.Pointer) *[MaskWords]uint64 {
	return (*[MaskWords]uint64)(unsafe.Add(p, OffSet))
}

// Has reports whether unit u of the resolved style at p is set.
func Has(p unsafe.Pointer, u uint) bool { return Mask(p)[u/64]&(1<<(u%64)) != 0 }

// Mark sets unit u of the resolved style at p.
func Mark(p unsafe.Pointer, u uint) { Mask(p)[u/64] |= 1 << (u % 64) }

// Empty reports whether the resolved style at p sets nothing.
func Empty(p unsafe.Pointer) bool { return *Mask(p) == [MaskWords]uint64{} }

// PutWords writes x, a constant whose value its words hold, into the
// resolved style at p, at its op's offset, and marks its op's unit set:
// as many low bytes of a as the unit holds, or the bytes of a and b for
// a unit larger than a word. It is the Decode of the ops of numbers,
// lengths, flags, enumerations and colors, one function for all of them.
func PutWords(p unsafe.Pointer, x Attr) {
	putWordsSized(p, &x, uint8(Units[x.op.Unit].Size))
}

// PutWordsFast writes x, a constant op with op.WordSize > 0, into p without
// looking up Units or making an indirect Decode call.
func PutWordsFast(p unsafe.Pointer, x *Attr) {
	putWordsSized(p, x, x.op.WordSize)
}

func putWordsSized(p unsafe.Pointer, x *Attr, n uint8) {
	op := x.op
	at := unsafe.Add(p, op.Off)
	switch n {
	case 1:
		*(*uint8)(at) = uint8(x.a)
	case 2:
		*(*[2]byte)(at) = [2]byte{byte(x.a), byte(x.a >> 8)}
	case 4:
		if op.Off&3 == 0 {
			*(*uint32)(at) = uint32(x.a)
		} else {
			w := uint32(x.a)
			*(*[4]byte)(at) = *(*[4]byte)(unsafe.Pointer(&w))
		}
	case 8:
		if op.Off&7 == 0 {
			*(*uint64)(at) = x.a
		} else if op.Off&3 == 0 {
			*(*uint32)(at) = uint32(x.a)
			*(*uint32)(unsafe.Add(at, 4)) = uint32(x.a >> 32)
		} else {
			w := x.a
			*(*[8]byte)(at) = *(*[8]byte)(unsafe.Pointer(&w))
		}
	case 12:
		if op.Off&7 == 0 {
			*(*uint64)(at) = x.a
			*(*uint32)(unsafe.Add(at, 8)) = uint32(x.b)
		} else if op.Off&3 == 0 {
			*(*uint32)(at) = uint32(x.a)
			*(*uint32)(unsafe.Add(at, 4)) = uint32(x.a >> 32)
			*(*uint32)(unsafe.Add(at, 8)) = uint32(x.b)
		} else {
			w := [2]uint64{x.a, x.b}
			*(*[12]byte)(at) = *(*[12]byte)(unsafe.Pointer(&w))
		}
	case 16:
		if op.Off&7 == 0 {
			*(*uint64)(at) = x.a
			*(*uint64)(unsafe.Add(at, 8)) = x.b
		} else if op.Off&3 == 0 {
			*(*uint32)(at) = uint32(x.a)
			*(*uint32)(unsafe.Add(at, 4)) = uint32(x.a >> 32)
			*(*uint32)(unsafe.Add(at, 8)) = uint32(x.b)
			*(*uint32)(unsafe.Add(at, 12)) = uint32(x.b >> 32)
		} else {
			w := [2]uint64{x.a, x.b}
			*(*[16]byte)(at) = *(*[16]byte)(unsafe.Pointer(&w))
		}
	default:
		w := [2]uint64{x.a, x.b}
		copy(unsafe.Slice((*byte)(at), n), unsafe.Slice((*byte)(unsafe.Pointer(&w)), n))
	}
	Mark(p, uint(op.Unit))
}

// Put writes v at off in the resolved style at p, and marks unit u set.
func Put[T any](p unsafe.Pointer, off uintptr, u uint, v T) {
	*(*T)(unsafe.Add(p, off)) = v
	Mark(p, u)
}

// Joiner merges the styles of states: the style of o over that of a, as
// Join does.
type Joiner interface {
	Join(a, o unsafe.Pointer) unsafe.Pointer
}

// Fresh joins styles of states into new styles, as bundles are decoded
// (style.Of): a package ui's style table joins them into styles it keeps.
var Fresh Joiner = freshJoiner{}

type freshJoiner struct{}

func (freshJoiner) Join(a, o unsafe.Pointer) unsafe.Pointer {
	if j, ok := JoinTrivial(a, o); ok {
		return j
	}
	m := New()
	MergeOwn(m, a)
	MergeOwn(m, o)
	return m
}

// JoinTrivial returns the style of a state that o over a is without
// making one: o where a is nil, empty or o, and where o is empty, which
// takes away the state's style under it.
func JoinTrivial(a, o unsafe.Pointer) (unsafe.Pointer, bool) {
	switch {
	case o == nil:
		return a, true
	case a == nil || a == o || Empty(a) || Empty(o):
		return o, true
	}
	return nil, false
}

// MergeOwn copies the units src sets but its states over dst.
func MergeOwn(dst, src unsafe.Pointer) {
	m := Mask(src)
	d := Mask(dst)
	for w := range m {
		set := m[w] &^ stateUnits[w]
		if set == 0 {
			continue
		}
		d[w] |= set
		for ; set != 0; set &= set - 1 {
			copyUnit(dst, src, &Units[w*64+bits.TrailingZeros64(set)])
		}
	}
}

// Merge copies the units src sets over dst, joining the styles of its
// states into those of dst with j.
func Merge(dst, src unsafe.Pointer, j Joiner) {
	m := Mask(src)
	d := Mask(dst)
	for w := range m {
		mw := m[w]
		if mw == 0 {
			continue
		}
		for set := mw &^ stateUnits[w]; set != 0; set &= set - 1 {
			copyUnit(dst, src, &Units[w*64+bits.TrailingZeros64(set)])
		}
		for set := mw & stateUnits[w]; set != 0; set &= set - 1 {
			u := &Units[w*64+bits.TrailingZeros64(set)]
			at := (*unsafe.Pointer)(unsafe.Add(dst, uintptr(u.Off)))
			*at = j.Join(*at, *(*unsafe.Pointer)(unsafe.Add(src, uintptr(u.Off))))
		}
		d[w] |= mw
	}
}

// HasStates reports whether the resolved style at p has a state's, an
// Enter's or an Exit's style.
func HasStates(p unsafe.Pointer) bool {
	m := Mask(p)
	for w := range m {
		if m[w]&stateUnits[w] != 0 {
			return true
		}
	}
	return false
}

// copyUnit copies unit u of src over dst, as its kind says: pointers as
// pointers, so that the collector sees them written.
func copyUnit(dst, src unsafe.Pointer, u *Unit) {
	d, s := unsafe.Add(dst, uintptr(u.Off)), unsafe.Add(src, uintptr(u.Off))
	switch u.Kind {
	case UnitBytes:
		switch u.Size {
		case 1:
			*(*uint8)(d) = *(*uint8)(s)
		case 2:
			*(*[2]byte)(d) = *(*[2]byte)(s)
		case 4:
			if u.Off&3 == 0 {
				*(*uint32)(d) = *(*uint32)(s)
			} else {
				*(*[4]byte)(d) = *(*[4]byte)(s)
			}
		case 8:
			if u.Off&7 == 0 {
				*(*uint64)(d) = *(*uint64)(s)
			} else if u.Off&3 == 0 {
				*(*uint32)(d) = *(*uint32)(s)
				*(*uint32)(unsafe.Add(d, 4)) = *(*uint32)(unsafe.Add(s, 4))
			} else {
				*(*[8]byte)(d) = *(*[8]byte)(s)
			}
		case 12:
			*(*[12]byte)(d) = *(*[12]byte)(s)
		default:
			copy(unsafe.Slice((*byte)(d), u.Size), unsafe.Slice((*byte)(s), u.Size))
		}
	case UnitPointer, UnitState:
		*(*unsafe.Pointer)(d) = *(*unsafe.Pointer)(s)
	case UnitString:
		*(*string)(d) = *(*string)(s)
	case UnitInterface:
		*(*[2]unsafe.Pointer)(d) = *(*[2]unsafe.Pointer)(s)
	}
}

// CopyChanged copies unit u of the resolved style at src over the one at
// dst, as copyUnit does, if their bytes differ, and reports whether they
// did.
func CopyChanged(dst, src unsafe.Pointer, u uint) bool {
	un := &Units[u]
	n := int(un.Size)
	if unsafe.String((*byte)(unsafe.Add(dst, uintptr(un.Off))), n) == unsafe.String((*byte)(unsafe.Add(src, uintptr(un.Off))), n) {
		return false
	}
	copyUnit(dst, src, un)
	return true
}

// DiffSetUnits compares the units marked set in a against b (whose set mask
// must equal a's) and returns the mask of units whose values differ.
func DiffSetUnits(a, b unsafe.Pointer) (diff [MaskWords]uint64) {
	m := Mask(a)
	for w, bitsOf := range m {
		if bitsOf == 0 {
			continue
		}
		var d uint64
		for ; bitsOf != 0; bitsOf &= bitsOf - 1 {
			bit := uint(bits.TrailingZeros64(bitsOf))
			un := &Units[w*64+int(bit)]
			pa, pb := unsafe.Add(a, uintptr(un.Off)), unsafe.Add(b, uintptr(un.Off))
			var eq bool
			switch un.Kind {
			case UnitBytes:
				switch un.Size {
				case 1:
					eq = *(*uint8)(pa) == *(*uint8)(pb)
				case 2:
					eq = *(*[2]byte)(pa) == *(*[2]byte)(pb)
				case 4:
					if un.Off&3 == 0 {
						eq = *(*uint32)(pa) == *(*uint32)(pb)
					} else {
						eq = *(*[4]byte)(pa) == *(*[4]byte)(pb)
					}
				case 8:
					if un.Off&7 == 0 {
						eq = *(*uint64)(pa) == *(*uint64)(pb)
					} else if un.Off&3 == 0 {
						eq = *(*uint32)(pa) == *(*uint32)(pb) &&
							*(*uint32)(unsafe.Add(pa, 4)) == *(*uint32)(unsafe.Add(pb, 4))
					} else {
						eq = *(*[8]byte)(pa) == *(*[8]byte)(pb)
					}
				case 12:
					if un.Off&3 == 0 {
						eq = *(*uint32)(pa) == *(*uint32)(pb) &&
							*(*uint32)(unsafe.Add(pa, 4)) == *(*uint32)(unsafe.Add(pb, 4)) &&
							*(*uint32)(unsafe.Add(pa, 8)) == *(*uint32)(unsafe.Add(pb, 8))
					} else {
						eq = *(*[12]byte)(pa) == *(*[12]byte)(pb)
					}
				case 16:
					if un.Off&3 == 0 {
						eq = *(*uint32)(pa) == *(*uint32)(pb) &&
							*(*uint32)(unsafe.Add(pa, 4)) == *(*uint32)(unsafe.Add(pb, 4)) &&
							*(*uint32)(unsafe.Add(pa, 8)) == *(*uint32)(unsafe.Add(pb, 8)) &&
							*(*uint32)(unsafe.Add(pa, 12)) == *(*uint32)(unsafe.Add(pb, 12))
					} else {
						eq = *(*[16]byte)(pa) == *(*[16]byte)(pb)
					}
				case 20:
					if un.Off&3 == 0 {
						eq = *(*uint32)(pa) == *(*uint32)(pb) &&
							*(*uint32)(unsafe.Add(pa, 4)) == *(*uint32)(unsafe.Add(pb, 4)) &&
							*(*uint32)(unsafe.Add(pa, 8)) == *(*uint32)(unsafe.Add(pb, 8)) &&
							*(*uint32)(unsafe.Add(pa, 12)) == *(*uint32)(unsafe.Add(pb, 12)) &&
							*(*uint32)(unsafe.Add(pa, 16)) == *(*uint32)(unsafe.Add(pb, 16))
					} else {
						eq = *(*[20]byte)(pa) == *(*[20]byte)(pb)
					}
				case 24:
					if un.Off&3 == 0 {
						eq = *(*uint32)(pa) == *(*uint32)(pb) &&
							*(*uint32)(unsafe.Add(pa, 4)) == *(*uint32)(unsafe.Add(pb, 4)) &&
							*(*uint32)(unsafe.Add(pa, 8)) == *(*uint32)(unsafe.Add(pb, 8)) &&
							*(*uint32)(unsafe.Add(pa, 12)) == *(*uint32)(unsafe.Add(pb, 12)) &&
							*(*uint32)(unsafe.Add(pa, 16)) == *(*uint32)(unsafe.Add(pb, 16)) &&
							*(*uint32)(unsafe.Add(pa, 20)) == *(*uint32)(unsafe.Add(pb, 20))
					} else {
						eq = *(*[24]byte)(pa) == *(*[24]byte)(pb)
					}
				default:
					n := int(un.Size)
					eq = unsafe.String((*byte)(pa), n) == unsafe.String((*byte)(pb), n)
				}
			case UnitPointer, UnitState:
				eq = *(*unsafe.Pointer)(pa) == *(*unsafe.Pointer)(pb)
			case UnitString:
				eq = *(*string)(pa) == *(*string)(pb)
			case UnitInterface:
				eq = *(*[2]unsafe.Pointer)(pa) == *(*[2]unsafe.Pointer)(pb)
			}
			if !eq {
				d |= 1 << bit
			}
		}
		diff[w] = d
	}
	return diff
}

// ClearMask zeroes every unit marked in mask in the resolved style at p
// without modifying p's set mask.
func ClearMask(p unsafe.Pointer, mask *[MaskWords]uint64) {
	for w, bitsOf := range mask {
		for ; bitsOf != 0; bitsOf &= bitsOf - 1 {
			clearUnit(p, &Units[w*64+bits.TrailingZeros64(bitsOf)])
		}
	}
}

// Clear zeroes unit u of the resolved style at p and marks it set, as
// an attribute does that takes away what another set (BorderWidth taking
// away the sides Borders set).
func Clear(p unsafe.Pointer, u uint) {
	clearUnit(p, &Units[u])
	Mark(p, u)
}

// ClearSet zeroes every unit marked set in the resolved style at p and clears
// its set mask. Valid for a style that started zero and was only written
// through styleattr ops.
func ClearSet(p unsafe.Pointer) {
	m := Mask(p)
	for w, bitsOf := range m {
		if bitsOf == 0 {
			continue
		}
		for ; bitsOf != 0; bitsOf &= bitsOf - 1 {
			clearUnit(p, &Units[w*64+bits.TrailingZeros64(bitsOf)])
		}
		m[w] = 0
	}
}

func clearUnit(p unsafe.Pointer, un *Unit) {
	d := unsafe.Add(p, uintptr(un.Off))
	switch un.Kind {
	case UnitBytes:
		switch un.Size {
		case 1:
			*(*uint8)(d) = 0
		case 2:
			*(*[2]byte)(d) = [2]byte{}
		case 4:
			if un.Off&3 == 0 {
				*(*uint32)(d) = 0
			} else {
				*(*[4]byte)(d) = [4]byte{}
			}
		case 8:
			if un.Off&7 == 0 {
				*(*uint64)(d) = 0
			} else if un.Off&3 == 0 {
				*(*uint32)(d) = 0
				*(*uint32)(unsafe.Add(d, 4)) = 0
			} else {
				*(*[8]byte)(d) = [8]byte{}
			}
		case 12:
			*(*[12]byte)(d) = [12]byte{}
		default:
			clear(unsafe.Slice((*byte)(d), un.Size))
		}
	case UnitPointer, UnitState:
		*(*unsafe.Pointer)(d) = nil
	case UnitString:
		*(*string)(d) = ""
	case UnitInterface:
		*(*[2]unsafe.Pointer)(d) = [2]unsafe.Pointer{}
	}
}

// A UnitKind is how a unit holds its value.
type UnitKind uint8

// The kinds of units.
const (
	// UnitBytes holds no pointer.
	UnitBytes UnitKind = iota
	// UnitPointer is a pointer, UnitString a string and UnitInterface an
	// interface.
	UnitPointer
	UnitString
	UnitInterface
	// UnitState is the style of a state, Enter or Exit: a pointer to a
	// resolved style, merged by joining.
	UnitState
)

// A Unit is what merges as one: a property, or a side of edges and a
// part of a pose, which set apart (PaddingTop, Translate). It holds no
// pointer, and its name is apart (UnitNames), which only the inspector
// and tests read, so that the table is a few bytes a unit.
type Unit struct {
	Off  uint16
	Size uint16
	Kind UnitKind
}

// Unset zeroes unit u of the resolved style at p and marks it not set.
func Unset(p unsafe.Pointer, u uint) {
	Clear(p, u)
	Mask(p)[u/64] &^= 1 << (u % 64)
}

// DropStates takes away the styles of the states of the resolved style
// at p, as a style resolved for its states has none, keeping its Enter
// and Exit.
func DropStates(p unsafe.Pointer) {
	m := Mask(p)
	for w := range m {
		states := stateUnits[w]
		for _, u := range [...]uint{UEnter, UExit} {
			if u/64 == uint(w) {
				states &^= 1 << (u % 64)
			}
		}
		for set := m[w] & states; set != 0; set &= set - 1 {
			u := &Units[w*64+bits.TrailingZeros64(set)]
			*(*unsafe.Pointer)(unsafe.Add(p, uintptr(u.Off))) = nil
		}
		m[w] &^= states
	}
}

// IsState reports whether unit u is the style of a state, Enter or Exit.
func IsState(u uint) bool { return stateUnits[u/64]&(1<<(u%64)) != 0 }

// EachState calls fn with the field of each state, Enter and Exit the
// resolved style p sets.
func EachState(p unsafe.Pointer, fn func(at *unsafe.Pointer)) {
	m := Mask(p)
	for w := range m {
		for set := m[w] & stateUnits[w]; set != 0; set &= set - 1 {
			fn((*unsafe.Pointer)(unsafe.Add(p, uintptr(Units[w*64+bits.TrailingZeros64(set)].Off))))
		}
	}
}

// Uses is package ui's, which the attributes needing code of their own
// tell as they are decoded or evaluated, so that an app links that code
// only as it makes one of them, as Host's methods are: BreakAll that a
// text may break its lines between any graphemes (s.BreakAll),
// TextBoxTrim that it may trim its box (s.TextBoxTrim).
var Uses interface {
	BreakAll()
	TextBoxTrim()
}

// DecodeConsts decodes the constant attributes of a bundle into the
// resolved style m, as package style decodes them (set by it).
var DecodeConsts func(m unsafe.Pointer, consts []Attr)

// Resolved returns the attributes of b decoded, a resolved style (*Mem),
// decoding its Consts the first time.
func (b *Bundle) Resolved() unsafe.Pointer {
	if p := atomic.LoadPointer(&b.Style); p != nil || b.Consts == nil {
		return p
	}
	m := New()
	DecodeConsts(m, b.Consts)
	if !atomic.CompareAndSwapPointer(&b.Style, nil, m) {
		return atomic.LoadPointer(&b.Style)
	}
	return m
}

// Decoded returns the attributes of b decoded, or nil when Resolved has
// not decoded its Consts yet.
func (b *Bundle) Decoded() unsafe.Pointer { return atomic.LoadPointer(&b.Style) }
