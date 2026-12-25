//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import "math"

// A touchpad's scrolling on Wayland, as GTK 4 scrolls a GtkScrolledWindow:
// the compositor gives the fingers' moves in the surface's pixels, which
// the content scrolls 2.5 times as far (touchpadScale), and leaves it to
// the client to coast after they lift (wl_pointer.axis_stop), which GTK
// does from the speed of the last moves, slowing down as exp(-4t). These
// are GTK's numbers (gtkscrolledwindow.c, gtkeventcontrollerscroll.c,
// gtkkineticscrolling.c), so that the content scrolls as far as the
// system's own apps do for the same swipe.
const (
	// touchpadScale is GTK's MAGIC_SCROLL_FACTOR.
	touchpadScale = 2.5
	// kineticWindow is how far back the moves the speed is measured over
	// go, in milliseconds (SCROLL_CAPTURE_THRESHOLD_MS).
	kineticWindow = 150
	// kineticFriction is how fast the coasting slows down
	// (DECELERATION_FRICTION): its speed is v·exp(-friction·t).
	kineticFriction = 4
	// The speed of a coasting still on as the fingers flick again adds
	// to the new one, as GTK accumulates it (VELOCITY_ACCUMULATION_*).
	kineticAccumulateFloor = 0.33
	kineticAccumulateCeil  = 1.0
	kineticAccumulateMax   = 6.0
	// kineticRest is how close to where the coasting ends, in DIPs, it
	// goes the rest of the way at once and stops.
	kineticRest = 0.5
)

// kineticSample is one move of the fingers: the DIPs it scrolls, at the
// event's time in milliseconds.
type kineticSample struct {
	dx, dy float64
	time   uint32
}

// kinetic is the coasting of the content after the fingers left the
// touchpad: it keeps the fingers' last moves, measures their speed as
// they lift (lift), and scrolls by what each frame's time adds (step),
// until it comes to rest, or stops (stop) for another scroll or a press.
type kinetic struct {
	history []kineticSample

	// on tells that it coasts, from start (in microseconds of the frame
	// clock) at vx, vy DIPs a second, and has scrolled sentX, sentY of
	// the way.
	on           bool
	start        int64
	vx, vy       float64
	sentX, sentY float64
	// last is a coasting the fingers stopped by scrolling again, whose
	// speed adds to the next one's if they flick on as fast.
	last struct {
		on     bool
		start  int64
		vx, vy float64
	}
}

// begin is the fingers beginning to scroll: they stop the coasting, and
// their moves start over.
func (k *kinetic) begin() {
	k.halt(true)
	k.history = k.history[:0]
}

// move keeps a move of the fingers (or the lift, which moves nothing, as
// GTK keeps it): the speed is of the moves in the kineticWindow before it.
func (k *kinetic) move(dx, dy float64, time uint32) {
	i := 0
	for i < len(k.history) && k.history[i].time < time-min(time, kineticWindow) {
		i++
	}
	k.history = append(k.history[:0], k.history[i:]...)
	k.history = append(k.history, kineticSample{dx, dy, time})
}

// velocity returns the speed of the moves kept, in DIPs a second.
func (k *kinetic) velocity() (vx, vy float64) {
	if len(k.history) < 2 {
		return 0, 0
	}
	var sx, sy float64
	for _, s := range k.history {
		sx += s.dx
		sy += s.dy
	}
	dt := float64(k.history[len(k.history)-1].time - k.history[0].time)
	if dt <= 0 {
		return 0, 0
	}
	return sx * 1000 / dt, sy * 1000 / dt
}

// lift is the fingers lifting at now (the frame clock's microseconds):
// the content coasts at the speed of their last moves, reporting whether
// it does.
func (k *kinetic) lift(now int64) bool {
	vx, vy := k.velocity()
	k.history = k.history[:0]
	if l := k.last; l.on {
		vx = accumulate(vx, decayed(l.vx, now-l.start))
		vy = accumulate(vy, decayed(l.vy, now-l.start))
	}
	k.last.on = false
	k.on, k.start, k.vx, k.vy, k.sentX, k.sentY = false, now, vx, vy, 0, 0
	if math.Abs(vx)/kineticFriction < kineticRest && math.Abs(vy)/kineticFriction < kineticRest {
		return false
	}
	k.on = true
	return true
}

// stop ends the coasting, for a wheel's notch or a press.
func (k *kinetic) stop() { k.halt(false) }

// halt ends the coasting, keeping it for the next flick's speed to add
// to if keep.
func (k *kinetic) halt(keep bool) {
	if k.on && keep {
		k.last.on, k.last.start, k.last.vx, k.last.vy = true, k.start, k.vx, k.vy
	} else {
		k.last.on = false
	}
	k.on = false
}

// step returns how far the coasting scrolls by now (the frame clock's
// microseconds) since the last step, and whether it goes on after.
func (k *kinetic) step(now int64) (dx, dy float64, more bool) {
	if !k.on {
		return 0, 0, false
	}
	if k.start == 0 {
		// Lifted before the window had a frame clock: it starts with the
		// first frame.
		k.start = now
	}
	t := float64(max(now-k.start, 0)) / 1e6
	gone := 1 - math.Exp(-kineticFriction*t)
	// Where it ends is v/friction from where it began: it goes there at
	// once, once it is that close.
	endX, endY := k.vx/kineticFriction, k.vy/kineticFriction
	x, y := endX*gone, endY*gone
	if math.Abs(endX-x) < kineticRest && math.Abs(endY-y) < kineticRest {
		x, y = endX, endY
		k.on = false
	}
	dx, dy = x-k.sentX, y-k.sentY
	k.sentX, k.sentY = x, y
	return dx, dy, k.on
}

// decayed returns the speed v slowed down to after us microseconds of
// coasting.
func decayed(v float64, us int64) float64 {
	return v * math.Exp(-kineticFriction*float64(max(us, 0))/1e6)
}

// accumulate adds the speed last of a coasting still on to the speed v of
// a flick the same way as fast as a third of it or more, by up to six
// times itself, as GTK does
// (gtk_scrolled_window_accumulate_velocity).
func accumulate(v, last float64) float64 {
	if last == 0 || (v >= 0) != (last >= 0) || math.Abs(v) < math.Abs(last)*kineticAccumulateFloor {
		return v
	}
	lo, hi := last*kineticAccumulateFloor, last*kineticAccumulateCeil
	return v + last*min((v-lo)/(hi-lo), kineticAccumulateMax)
}
