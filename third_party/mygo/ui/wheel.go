package ui

import "time"

// wheelDuration is how long a notch of a mouse wheel scrolls: along a
// short ease out, as browsers scroll them, rather than the whole notch at
// once.
const wheelDuration = 150 * time.Millisecond

// wheelGlide is the notches of a wheel on their way through a scroll
// container: it scrolls dx, dy in all from start, along an ease out, to
// the offset toX, toY, and left the offset at lastX, lastY in the last
// frame. What moves the content meanwhile, as a list measuring its rows,
// moves where it goes by as much, so that it does not throw it off; it
// lands on toX, toY exactly, whatever the frames it took.
type wheelGlide struct {
	id           nodeID
	gen          uint32
	start        time.Time
	dx, dy       float32
	toX, toY     float32
	lastX, lastY float32
}

// wheelScroll scrolls container id by a notch of dx, dy smoothly, on top
// of what notches on their way there have left to go.
func (e *engine) wheelScroll(id nodeID, dx, dy float32) {
	// It takes over from a scroll on its way (ScrollTo, ScrollIntoView),
	// as the content scrolled by the wheel at once does (scrollBy).
	e.stopScroll(id)
	now := e.clock()
	for i := range e.wheels {
		g := &e.wheels[i]
		if g.id != id || g.gen != e.n(id).gen {
			continue
		}
		// What is left of it, and the notch; reversed, it turns at once.
		x := e.x(id)
		g.shifted(x.scrollX, x.scrollY)
		lx, ly := g.toX-x.scrollX, g.toY-x.scrollY
		if lx*dx < 0 {
			lx = 0
		}
		if ly*dy < 0 {
			ly = 0
		}
		*g = e.newWheelGlide(id, now, lx+dx, ly+dy)
		e.wake()
		return
	}
	e.wheels = append(e.wheels, e.newWheelGlide(id, now, dx, dy))
	e.wake()
}

// newWheelGlide starts a glide of container id by dx, dy from where it
// is scrolled.
func (e *engine) newWheelGlide(id nodeID, now time.Time, dx, dy float32) wheelGlide {
	x := e.x(id)
	return wheelGlide{id: id, gen: e.n(id).gen, start: now, dx: dx, dy: dy,
		toX: x.scrollX + dx, toY: x.scrollY + dy, lastX: x.scrollX, lastY: x.scrollY}
}

// shifted moves where the glide goes by what moved the content since
// its last frame, which is at x, y.
func (g *wheelGlide) shifted(x, y float32) {
	g.toX += x - g.lastX
	g.toY += y - g.lastY
	g.lastX, g.lastY = x, y
}

// glideWheels moves the containers that notches of a wheel scroll to the
// frame's time.
func (e *engine) glideWheels(now time.Time) {
	kept := e.wheels[:0]
	for _, g := range e.wheels {
		if !e.alive(g.id, g.gen) {
			continue
		}
		f := float32(1)
		if el := now.Sub(g.start); el < wheelDuration {
			f = float32(el) / float32(wheelDuration)
			f = 1 - (1-f)*(1-f)*(1-f)
		}
		sx := e.x(g.id)
		x0, y0 := sx.scrollX, sx.scrollY
		g.shifted(x0, y0)
		// Where the ease puts it, which at its end is toX, toY.
		x, y := g.toX, g.toY
		if f < 1 {
			x, y = g.toX-g.dx*(1-f), g.toY-g.dy*(1-f)
		}
		ddx, ddy := x-x0, y-y0
		e.scrollBy(g.id, ddx, ddy)
		g.lastX, g.lastY = sx.scrollX, sx.scrollY
		moved := sx.scrollX != x0 || sx.scrollY != y0
		// It stops there, or at the end of the content.
		if f < 1 && (moved || ddx == 0 && ddy == 0) {
			kept = append(kept, g)
		}
	}
	e.wheels = kept
	if len(kept) > 0 {
		e.rehover()
	}
}
