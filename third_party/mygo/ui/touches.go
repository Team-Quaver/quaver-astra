package ui

import (
	"math"

	"github.com/egoist/mygo/internal/platform"
)

// Touch is a finger on a touchscreen, on an element that hears its
// fingers (Element.OnTouch).
type Touch struct {
	// ID tells the finger apart from the others for as long as it
	// touches, from TouchBegan to TouchEnded or TouchCanceled.
	ID uint64
	// X and Y are where the finger is, and StartX and StartY where it
	// landed, relative to the element's box, in its units as its pose
	// and its ancestors' show it.
	X, Y           float32
	StartX, StartY float32
	// Phase is what the finger did.
	Phase TouchPhase
	// Pressure is how hard the finger presses, from 0 to 1, where the
	// system tells it, else 0.5 while it touches, as Pointer Events'.
	Pressure float32
	// Width and Height are the size of the finger's contact with the
	// screen, in the element's units, where the system tells it, else 0.
	Width, Height float32
}

// TouchPhase is what a finger did (Touch.Phase).
type TouchPhase uint8

const (
	// TouchBegan is a finger that landed.
	TouchBegan TouchPhase = iota
	// TouchMoved is a finger that moved.
	TouchMoved
	// TouchEnded is a finger that lifted.
	TouchEnded
	// TouchCanceled is a finger the system took, as for a gesture of its
	// own at the screen's edge: no completed gesture.
	TouchCanceled
)

// OnTouch runs fn with the fingers on a touchscreen that land on the
// element or on an element inside it, as they land, move and lift, unless
// the element is disabled: a view tells them apart by ID and recognizes
// gestures of its own, as a whiteboard turning the page as four fingers
// swipe. The innermost element hearing fingers under one that lands hears
// it until it lifts. The pointer's events that the system makes of the
// fingers (taps, scrolls) come as well. Windows, Linux and browsers tell
// of fingers; macOS has no touchscreen.
func (el Element) OnTouch(fn func(Touch)) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	t, _ := e.touches.(*touches)
	if t == nil {
		t = &touches{e: e, handlers: map[nodeID]touchHandler{}, fingers: map[uint64]finger{}}
		e.touches = t
		for _, k := range []platform.SurfaceEventKind{platform.TouchDown, platform.TouchMove, platform.TouchUp, platform.TouchCancel} {
			e.on(k, t.event)
		}
	}
	t.handlers[id] = touchHandler{el.gen, fn}
	return el
}

// touches are the fingers on a window's elements that hear them.
type touches struct {
	e        *engine
	handlers map[nodeID]touchHandler
	fingers  map[uint64]finger
}

type touchHandler struct {
	gen uint32
	fn  func(Touch)
}

// finger is a finger down on an element.
type finger struct {
	id    nodeID
	gen   uint32
	start Point
}

// handler returns the handler of id, if it has one and is not disabled.
func (t *touches) handler(id nodeID) (touchHandler, bool) {
	h, ok := t.handlers[id]
	if !ok {
		return h, false
	}
	n := t.e.n(id)
	if n.gen != h.gen || n.flags&flagRemoved != 0 {
		delete(t.handlers, id)
		return h, false
	}
	return h, n.flags&flagDisabled == 0
}

// event follows a finger.
func (t *touches) event(ev platform.SurfaceEvent) bool {
	e := t.e
	p := evPoint(ev)
	f, ok := t.fingers[ev.ID]
	if ev.Kind == platform.TouchDown {
		ok = false
		for id := e.pressHit(p); id != 0; id = e.n(id).parent {
			// A disabled ancestor stops the finger there, as it
			// stops a press: nothing inside it hears, and nothing
			// around it hears through it.
			if e.n(id).flags&flagDisabled != 0 {
				break
			}
			if _, has := t.handler(id); has {
				if e.disabledIn(id, 0) {
					break
				}
				f, ok = finger{id, e.n(id).gen, p}, true
				t.fingers[ev.ID] = f
				break
			}
		}
	}
	if !ok {
		return false
	}
	phase := TouchMoved
	switch ev.Kind {
	case platform.TouchDown:
		phase = TouchBegan
	case platform.TouchUp:
		phase = TouchEnded
	case platform.TouchCancel:
		phase = TouchCanceled
	}
	if phase >= TouchEnded {
		delete(t.fingers, ev.ID)
	}
	h, has := t.handler(f.id)
	if !has || h.gen != f.gen {
		return false
	}
	if phase == TouchMoved && e.disabledIn(f.id, 0) {
		return false
	}
	// In the element's units, as its pose or its ancestors' show it.
	r := e.absRect(f.id)
	at, start := e.unpose(f.id, p), e.unpose(f.id, f.start)
	cw, ch := float32(ev.Width), float32(ev.Height)
	if cw > 0 || ch > 0 {
		across, down := e.unpose(f.id, Point{p.X + cw, p.Y}), e.unpose(f.id, Point{p.X, p.Y + ch})
		cw = float32(math.Hypot(float64(across.X-at.X), float64(across.Y-at.Y)))
		ch = float32(math.Hypot(float64(down.X-at.X), float64(down.Y-at.Y)))
	}
	pressure := float32(min(max(ev.Pressure, 0), 1))
	if pressure == 0 && !ev.PressureKnown && phase < TouchEnded {
		pressure = 0.5
	}
	touch := Touch{ID: ev.ID, X: at.X - r.X, Y: at.Y - r.Y, StartX: start.X - r.X, StartY: start.Y - r.Y,
		Phase: phase, Pressure: pressure, Width: cw, Height: ch}
	e.handle(func() { h.fn(touch) })
	return false
}
