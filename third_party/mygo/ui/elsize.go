package ui

// sizeWatches are the window's elements telling their size (Element.Size).
type sizeWatches struct {
	list []*sizeWatch
	// of is the live watch of each element, which asking again returns.
	of map[nodeID]*sizeWatch
	// moved is the engine's count as the list was last looked through:
	// frames that moved no box leave every size as it was.
	moved uint32
	first bool
}

type sizeWatch struct {
	id   nodeID
	gen  uint32
	size *Signal[Size]
}

// Size returns the size of the element's box, in DIPs, as the window's
// last frame laid it out, before any pose scales it: zero until the
// element was laid out. It changes after the frame that resized it, as a
// chart chooses how many ticks fit its width, or a panel says how wide it
// is:
//
//	size := panel.Size()
//	ui.Text(func() string { return fmt.Sprintf("%.0f wide", size.Get().Width) })
//
// Asked again, as a binding asks each time it runs, it returns the same
// reader, which tells what the last frame laid out.
//
// LayoutBounds reads the box once, in a handler.
func (el Element) Size() Reader[Size] {
	id := el.node()
	if id == 0 {
		return NewSignal(Size{})
	}
	e := el.c.e
	v, _ := e.sizes.(*sizeWatches)
	if v == nil {
		v = &sizeWatches{}
		e.sizes = v
		e.afterFrame(func() { e.checkSizes(v) })
	}
	gen := e.n(id).gen
	if w := v.of[id]; w != nil && w.gen == gen {
		return w.size
	}
	w := &sizeWatch{id: id, gen: gen, size: NewSignal(Size{})}
	v.list = append(v.list, w)
	if v.of == nil {
		v.of = map[nodeID]*sizeWatch{}
	}
	v.of[id] = w
	v.first = true
	return w.size
}

// checkSizes tells the elements their sizes, after a frame that moved
// boxes.
func (e *engine) checkSizes(v *sizeWatches) {
	if !v.first && v.moved == e.moved {
		return
	}
	v.first, v.moved = false, e.moved
	// What a handler makes as it hears appends to the list, after those
	// looked through, which keeps them.
	n, live := len(v.list), 0
	for i := range n {
		w := v.list[i]
		nd := e.n(w.id)
		if nd.gen != w.gen || nd.flags&flagRemoved != 0 {
			if v.of[w.id] == w {
				delete(v.of, w.id)
			}
			continue
		}
		v.list[live] = w
		live++
		if s := (Size{nd.w, nd.h}); s != w.size.Peek() {
			e.handle(func() { w.size.Set(s) })
		}
	}
	v.list = compact(v.list, n, live)
}
