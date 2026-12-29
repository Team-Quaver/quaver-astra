package ui

import "github.com/egoist/mygo/internal/platform"

// Pinch is two fingers pinching or turning on a touch screen, or on a
// touchpad (Element.OnPinch).
type Pinch struct {
	// X and Y are where between the fingers it is, in the element's box.
	X, Y float32
	// Scale is how much larger the fingers made it since the last Pinch:
	// above 1 apart, below together. Rotation is how far they turned it
	// since, in radians clockwise, where the system tells.
	Scale, Rotation float32
}

// OnPinch runs fn as two fingers pinch or turn on the element, or on an
// element inside it, as on a photo or a map: the innermost element hearing
// pinches under them hears them.
func (el Element) OnPinch(fn func(Pinch)) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	e.touchOf(id).onPinch = fn
	e.n(id).flags |= flagHovers
	e.on(platform.PointerZoom, e.pinch)
	return el
}

// pinch hands a pinch to the innermost element hearing pinches.
func (e *engine) pinch(ev platform.SurfaceEvent) bool {
	if (ev.Scale == 1 || ev.Scale == 0) && ev.Rotation == 0 {
		// One that zooms and turns by nothing, as a touchpad tells a
		// magnification of 0.
		return false
	}
	p := evPoint(ev)
	// What is disabled hears none, and passes them to what is around
	// it, as scrolls.
	for id := e.aroundDisabled(e.deepHit(p)); id != 0; id = e.n(id).parent {
		xe := e.ext[id]
		if xe == nil || xe.more.touch == nil || xe.more.touch.onPinch == nil {
			continue
		}
		r := e.absRect(id)
		at := e.unpose(id, p)
		pn := Pinch{X: at.X - r.X, Y: at.Y - r.Y, Scale: float32(ev.Scale), Rotation: float32(ev.Rotation)}
		if pn.Scale == 0 {
			pn.Scale = 1
		}
		fn := xe.more.touch.onPinch
		e.handle(func() { fn(pn) })
		return true
	}
	return false
}

// Pinch pinches by scale at p, as two fingers or a touchpad do.
func (t *Tester) Pinch(p Point, scale float32) {
	t.send(platform.SurfaceEvent{Kind: platform.PointerZoom, X: float64(p.X), Y: float64(p.Y), Scale: float64(scale)})
}
