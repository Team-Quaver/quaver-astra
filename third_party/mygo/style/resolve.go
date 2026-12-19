package style

import (
	"sync"
	"unsafe"

	sa "github.com/egoist/mygo/internal/styleattr"
)

// Resolved is what attributes set, each property's value once they all
// apply in order, for code that reads a style rather than gives it: a
// rich text editor drawing the runs an app styled with its own text
// stack. Resolve makes one. Each property's method returns its value,
// the zero value where no attribute sets it.
type Resolved struct{ m sa.Mem }

// Resolve returns what the attributes set, later ones over earlier
// ones. They are constants: it panics on an attribute given a function,
// a signal or a memo, on When and on Dynamic, which only an element
// follows.
//
//	r := s.Resolve(s.FontSize(14), s.Bold)
//	r.FontSize() // 14
func Resolve(attrs ...Attr) Resolved {
	// The attributes decode into a scratch of the pool, not into r: their
	// decoders are called through a pointer, which would move r to the
	// heap.
	m := scratch.Get().(*sa.Mem)
	defer func() { *m = sa.Mem{}; scratch.Put(m) }()
	for i := range attrs {
		x := &attrs[i]
		if op := sa.OpOf(x); op != nil && op.Kind == sa.KindBundle {
			if _, _, p := sa.Words(*x); (*sa.Bundle)(p).Parts != nil {
				panic("style: Resolve given a bundle of attributes that change")
			}
		}
		decodeStatic(unsafe.Pointer(m), x, "")
	}
	return Resolved{*m}
}

var scratch = sync.Pool{New: func() any { return new(sa.Mem) }}

func (r *Resolved) at(off uintptr) unsafe.Pointer { return unsafe.Add(unsafe.Pointer(&r.m), off) }

// Padding returns the padding the attributes set (Padding and its sides).
func (r Resolved) Padding() Edges { return *(*Edges)(r.at(sa.OffPaddingTop)) }

// Margin returns the margin the attributes set (Margin and its sides).
func (r Resolved) Margin() Edges { return *(*Edges)(r.at(sa.OffMarginTop)) }

// BorderWidth returns the width of the border the attributes set on all
// four sides (BorderWidth).
func (r Resolved) BorderWidth() float32 { return *(*float32)(r.at(sa.OffBorderWidth)) }

// Radius returns the radius of the corners the attributes set (Radius).
func (r Resolved) Radius() float32 { return *(*float32)(r.at(sa.OffRadius)) }

// Opacity returns the opacity the attributes set, and whether they set
// one (Opacity).
func (r Resolved) Opacity() (float32, bool) { return (*(*Fraction)(r.at(sa.OffOpacity))).Value() }
