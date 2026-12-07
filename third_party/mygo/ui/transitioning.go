package ui

// transitionings are the window's elements telling whether their
// transition moves them (Element.Transitioning).
type transitionings struct {
	list []*transitioning
}

type transitioning struct {
	id     nodeID
	gen    uint32
	moving *Signal[bool]
}

// Transitioning returns whether the element's Transition, or a spring of
// its Draggable, was moving it, changing its colors or its pose in the
// window's last frame: false once it is where it goes. It changes after
// the frame that set it moving or brought it to rest, as a pager settling
// a page only once its spring arrived:
//
//	moving := page.Transitioning()
//	ui.Watch(moving.Get, func(on, _ bool) {
//		if !on {
//			settle()
//		}
//	})
func (el Element) Transitioning() Reader[bool] {
	sig := NewSignal(false)
	id := el.node()
	if id == 0 {
		return sig
	}
	e := el.c.e
	v, _ := e.inMotion.(*transitionings)
	if v == nil {
		v = &transitionings{}
		e.inMotion = v
		e.afterFrame(func() { e.checkTransitioning(v) })
	}
	v.list = append(v.list, &transitioning{id: id, gen: e.n(id).gen, moving: sig})
	return sig
}

// checkTransitioning tells the elements whether they move, after a frame.
func (e *engine) checkTransitioning(v *transitionings) {
	live := v.list[:0]
	for _, w := range v.list {
		n := e.n(w.id)
		if n.gen != w.gen || n.flags&flagRemoved != 0 {
			continue
		}
		live = append(live, w)
		if on := n.flags&flagMoving != 0; on != w.moving.Peek() {
			e.handle(func() { w.moving.Set(on) })
		}
	}
	clear(v.list[len(live):])
	v.list = live
}
