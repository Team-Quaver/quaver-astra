package ui

import "github.com/egoist/mygo/style"

// InViewOptions say when an element counts as in view (Element.InView).
type InViewOptions struct {
	// Margin grows the window and the scroll containers around the
	// element by that many DIPs on each side before it looks, as
	// IntersectionObserver's rootMargin: a thumbnail starts loading 300
	// DIPs before it scrolls in. A negative margin shrinks them, to count
	// an element in view only once it is that far inside.
	Margin style.Edges
	// Amount is the part of the element's area, from 0 to 1, that must
	// show, as IntersectionObserver's threshold: an impression counts
	// once half of a card shows (0.5), not as it peeks in. 0 is any of
	// it, 1 all of it.
	Amount float32
}

// inViews are the window's elements telling whether they are in view.
type inViews struct {
	list []*inView
	// of is the live watch of each element and options, which asking
	// again returns.
	of    map[inViewKey]*inView
	moved uint32
	first bool
}

type inViewKey struct {
	id nodeID
	o  InViewOptions
}

type inView struct {
	id  nodeID
	gen uint32
	o   InViewOptions
	in  *Signal[bool]
}

// InView returns whether some of the element showed in the window's last
// frame, within the scroll containers and clips around it and as its pose
// moves it, as o says: to bring it in as it scrolls into view, or load
// what it shows as it nears. It changes after the frame that scrolled the
// element in or out, and costs nothing in frames that moved no box.
//
//	shown := card.InView(ui.InViewOptions{Amount: 0.5})
//	ui.Effect(func() {
//		if shown.Get() {
//			counted(ad.ID)
//		}
//	})
//
// Asked again with the same o, as a binding asks each time it runs, it
// returns the same reader, which tells what the last frame showed.
func (el Element) InView(o InViewOptions) Reader[bool] {
	id := el.node()
	if id == 0 {
		return NewSignal(false)
	}
	e := el.c.e
	v, _ := e.inViews.(*inViews)
	if v == nil {
		v = &inViews{first: true}
		e.inViews = v
		e.afterFrame(func() { e.checkInView(v) })
	}
	gen := e.n(id).gen
	k := inViewKey{id, o}
	if w := v.of[k]; w != nil && w.gen == gen {
		return w.in
	}
	w := &inView{id: id, gen: gen, o: o, in: NewSignal(false)}
	v.list = append(v.list, w)
	if v.of == nil {
		v.of = map[inViewKey]*inView{}
	}
	v.of[k] = w
	v.first = true
	return w.in
}

// checkInView tells the elements whether they are in view, after a frame
// that moved boxes.
func (e *engine) checkInView(v *inViews) {
	if !v.first && v.moved == e.moved {
		return
	}
	v.first, v.moved = false, e.moved
	// What a handler makes as it hears appends to the list, after those
	// looked through, which keeps them.
	n, live := len(v.list), 0
	for i := range n {
		w := v.list[i]
		if nd := e.n(w.id); nd.gen != w.gen || nd.flags&flagRemoved != 0 {
			if k := (inViewKey{w.id, w.o}); v.of[k] == w {
				delete(v.of, k)
			}
			continue
		}
		v.list[live] = w
		live++
		in := e.inViewOf(w.id, w.o)
		if in != w.in.Peek() {
			e.handle(func() { w.in.Set(in) })
		}
	}
	v.list = compact(v.list, n, live)
}

// compact moves list[n:], appended while list[:n] was looked through,
// after the live of these, which were moved to its start, and clears what
// is left.
func compact[T any](list []T, n, live int) []T {
	m := live + copy(list[live:], list[n:])
	clear(list[m:])
	return list[:m]
}

// inViewOf reports whether id shows as o says.
func (e *engine) inViewOf(id nodeID, o InViewOptions) bool {
	n := e.n(id)
	if !n.laid || !e.shown(id) {
		return false
	}
	for a := id; a != 0; a = e.n(a).parent {
		if e.style(a).Invisible {
			// Laid out, but showing nowhere.
			return false
		}
	}
	grow := func(r Rect) Rect {
		m := o.Margin
		return Rect{r.X - m.Left, r.Y - m.Top, r.W + m.Left + m.Right, r.H + m.Top + m.Bottom}
	}
	shown := e.shownBox(id)
	area := shown.W * shown.H
	vis := shown.Intersect(grow(Rect{0, 0, e.width, e.height}))
	// What flies (lifted) paints out of the clips around it.
	for p := id; !vis.Empty() && !e.n(p).lifted; {
		if p = e.n(p).parent; p == 0 {
			break
		}
		if e.n(p).kind == kindGroup {
			continue
		}
		st := e.style(p)
		if !st.clips() {
			continue
		}
		r := e.posedRect(p, st.clipTo(e.absRect(p)))
		if x := e.ext[p]; x != nil && (x.scroll.contentH > 0 || x.scroll.contentW > 0 || x.scroll.virt != nil) {
			r = grow(r)
		}
		vis = vis.Intersect(r)
	}
	if vis.Empty() {
		return false
	}
	if o.Amount <= 0 || area <= 0 {
		return true
	}
	return vis.W*vis.H >= min(o.Amount, 1)*area-0.01
}
