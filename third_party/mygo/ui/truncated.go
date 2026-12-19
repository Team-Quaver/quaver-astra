package ui

// truncations are the window's elements telling whether their text is
// cut (Element.Truncated).
type truncations struct {
	list []*truncation
	// of is the live watch of each element, which asking again returns.
	of map[nodeID]*truncation
	// moved and shaped are the engine's counts as the list was last
	// looked through: frames that moved no box and shaped no text leave
	// every answer as it was.
	moved  uint32
	shaped int
	first  bool
}

type truncation struct {
	id  nodeID
	gen uint32
	cut *Signal[bool]
}

// Truncated returns whether the element's text was cut with an ellipsis
// in the window's last frame, by MaxLines, or kept on one line (NoWrap)
// wider than its box: false until the element was laid out, and while its text fits.
// On an element without text of its own, as a Button, it tells whether a
// text shown inside it is cut. It changes after the frame that cut the
// text or let it fit, as a tooltip shows the whole text only when it is
// cut:
//
//	name := ui.Text(file.Name).Style(s.MaxLines(1))
//	cut := name.Truncated()
//	name.Tooltip(func() string {
//		if cut.Get() {
//			return file.Name
//		}
//		return ""
//	})
//
// Asked again, as a binding asks each time it runs, it returns the same
// reader, which tells what the last frame cut. Asked first after the
// element was laid out, it starts as that frame cut it; a text changed
// since reads false until the frame after has laid it out.
func (el Element) Truncated() Reader[bool] {
	id := el.node()
	if id == 0 {
		return NewSignal(false)
	}
	e := el.c.e
	v, _ := e.truncs.(*truncations)
	if v == nil {
		v = &truncations{}
		e.truncs = v
		e.afterFrame(func() { e.checkTruncated(v) })
	}
	gen := e.n(id).gen
	if w := v.of[id]; w != nil && w.gen == gen {
		return w.cut
	}
	// What the last frame cut, for an element laid out before it was
	// asked: the frames after tell only what changes. A text changed
	// since starts as not cut, as the check after the next frame tells.
	w := &truncation{id: id, gen: gen, cut: NewSignal(e.truncatedDrawn(id))}
	v.list = append(v.list, w)
	if v.of == nil {
		v.of = map[nodeID]*truncation{}
	}
	v.of[id] = w
	v.first = true
	return w.cut
}

// checkTruncated tells the elements whether their text is cut, after a
// frame that moved boxes or shaped text.
func (e *engine) checkTruncated(v *truncations) {
	if !v.first && v.moved == e.moved && v.shaped == e.stats.Shaped {
		return
	}
	v.first, v.moved, v.shaped = false, e.moved, e.stats.Shaped
	// What a handler makes as it hears appends to the list, after those
	// looked through, which keeps them.
	n, live := len(v.list), 0
	for i := range n {
		w := v.list[i]
		if nd := e.n(w.id); nd.gen != w.gen || nd.flags&flagRemoved != 0 {
			if v.of[w.id] == w {
				delete(v.of, w.id)
			}
			continue
		}
		v.list[live] = w
		live++
		cut := e.truncated(w.id)
		if cut != w.cut.Peek() {
			e.handle(func() { w.cut.Set(cut) })
		}
	}
	v.list = compact(v.list, n, live)
}
