package ui

import (
	"math"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// ScrubOptions are how dragging an element changes a number (Scrub).
type ScrubOptions struct {
	// Axis is the way the pointer drags: s.Horizontal, the default, where
	// moving toward the end of the line raises the value (right, or left
	// right to left), or s.Vertical, where moving up raises it.
	Axis style.Axis
	// Pixels is how far the pointer moves for each step, in DIPs: 2 when
	// zero. More makes the drag slower and finer.
	Pixels float32
	// Scrubbing, if set, follows whether the pointer holds the element,
	// from its press to its release, as to show the value larger while
	// it does.
	Scrubbing *Signal[bool]
	// OnScrubEnd runs as the pointer lets go after a drag that changed
	// the value, with the value at the press and the value now: one entry
	// of an undo history for the whole drag, however many values it went
	// through.
	OnScrubEnd func(from, to float64)
}

// Scrub lets the pointer drag across the element to change value, as the
// labels beside number fields in design tools do, and returns the
// element. Each 2 DIPs the pointer moves (ScrubOptions.Pixels) change the
// value by step, held between lo and hi and rounded to step's decimals,
// as a NumberInput of the same value, lo, hi and step holds it: a
// NumberInput beside it shows each new value as the drag goes. With Shift
// held, a drag moves by ten steps; with Alt (Option on macOS), ten times
// slower, a step every 20 DIPs.
//
// The pointer shows the resize cursor of the axis over the element and
// while it drags, which goes on past the window's edge until the button
// is released. A press that changes the value clicks nothing. On a touch
// screen a finger moving along the axis drags, and one moving across it
// scrolls what is around. A disabled element drags nothing.
//
// The element stays what it was for assistive technology, which has no
// press of it: the number input is the control, and its keys step the
// value.
//
//	ui.Row().Children(func() {
//		ui.Text("W").Scrub(width, 0, 4000, 1)
//		ui.NumberInput(width, 0, 4000, 1).Label("Width")
//	})
func (el Element) Scrub(value *Signal[float64], lo, hi, step float64, options ...ScrubOptions) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	if !(step > 0) || !(lo <= hi) {
		panic("ui: Scrub needs a step above 0 and lo no more than hi")
	}
	var o ScrubOptions
	if len(options) > 0 {
		o = options[0]
	}
	px := float64(o.Pixels)
	if !(px > 0) {
		px = 2
	}
	vertical := o.Axis == style.Vertical
	e := el.c.e
	f := newNumberFit(lo, hi, step)
	shape, axis := style.CursorResizeEW, panX
	if vertical {
		shape, axis = style.CursorResizeNS, panY
	}
	el.Style(style.Cursor(shape))
	// A finger moving along the axis drags it, one moving across scrolls
	// what is around it (touch.go).
	e.touchOf(id).drags = axis
	x := e.x(id)
	x.pointerOnly = true
	e.n(id).flags |= flagClickable
	var (
		pressed, moved bool
		// last is where the pointer was along the axis, in the window;
		// steps how many steps it moved that are not taken yet.
		last  float32
		steps float64
		// from is the value at the press.
		from float64
	)
	at := func(ev PointerEvent) float32 {
		if vertical {
			return ev.Window.Y
		}
		return ev.Window.X
	}
	scrub := func(ev PointerEvent) {
		switch ev.Kind {
		case PointerPress:
			if ev.Button != 0 {
				// The primary button's alone, as a slider's.
				return
			}
			pressed, moved, steps = true, false, 0
			last, from = at(ev), value.Peek()
			if o.Scrubbing != nil {
				o.Scrubbing.Set(true)
			}
		case PointerMove:
			if !pressed {
				return
			}
			p := at(ev)
			d := float64(p - last)
			last = p
			// Up raises it; across, toward the end of the line.
			if vertical || e.rtlAt(id) {
				d = -d
			}
			per, by := px, step
			switch {
			case ev.Mods&Alt != 0:
				per *= 10
			case ev.Mods&Shift != 0:
				by *= 10
			}
			steps += d / per
			n := math.Trunc(steps)
			if n == 0 {
				return
			}
			// What is left over goes on to the next move: held at a bound,
			// the value turns back as soon as the pointer does.
			steps -= n
			moved = true
			e.pressTaken = true
			setByUser(e, id, value, f.fit(value.Peek()+n*by))
		case PointerRelease, PointerCancel:
			if !pressed {
				return
			}
			pressed = false
			if o.Scrubbing != nil {
				o.Scrubbing.Set(false)
			}
			if ev.Kind == PointerCancel {
				// Taken by the system, as a finger by a scroll: the value
				// goes back, as a Draggable's offset does.
				setByUser(e, id, value, from)
				return
			}
			if moved && o.OnScrubEnd != nil && value.Peek() != from {
				o.OnScrubEnd(from, value.Peek())
			}
		}
	}
	// Gone as the pointer drags it, it drags no more.
	reactive.OnCleanup(func() {
		if pressed && o.Scrubbing != nil {
			o.Scrubbing.Set(false)
		}
	})
	// After an OnPointer given before, as one given after runs first.
	x.moreOf().onPointer, x.fingerPans = beforePointer(x.more.onPointer, scrub), false
	return el
}
