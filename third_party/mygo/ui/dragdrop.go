package ui

import (
	"errors"
	"image"
	"time"

	"github.com/egoist/mygo/internal/raster"
	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
)

// Elements drag what they stand for out of themselves once the pointer
// pressing them moves a few DIPs: a value to elements of the window that
// take its type (Drag, OnDrop), with a copy of the element following the
// pointer, or data to other apps and windows (DragData, OnDataDrop),
// which the system drags with a picture of the element. A press that
// drags is no click. Escape gives up a drag. On a touch screen a finger
// moving on a source scrolls what is around it; held still for a long
// press, it lifts the source, which then drags as it moves, as Android's
// lists and Flutter's reorder theirs.

// dragStart is how far, in DIPs, the pointer pressing a source moves
// before it drags, unless the source says (DragStartDistance): 4, as
// Windows' SM_CXDRAG and AppKit's drags of a view.
const dragStart = 4

// dragOpacity is the opacity of the copy of a source following the
// pointer, unless its DragLook sets one.
const dragOpacity = 0.75

// Drag makes the element the source of value, dragged within the window
// once the pointer pressing the element moves a few DIPs: a copy of the
// element follows the pointer, and the innermost element taking values of
// its type under it (OnDrop) gets it as the pointer is released. With
// DragData too, the value goes to the elements taking its type in the
// app's other windows, through the system's drag.
func (el Element) Drag(value any) Element {
	if s := el.dragSource(); s != nil {
		s.value, s.valueFn = value, nil
	}
	return el
}

// DragFrom is Drag with the value value returns as the drag starts, as
// the rows chosen in a list; nil drags nothing.
func (el Element) DragFrom(value func() any) Element {
	if s := el.dragSource(); s != nil {
		s.value, s.valueFn = nil, value
	}
	return el
}

// DragData makes the element a source of data the system drags, to other
// apps and windows, once the pointer pressing it moves a few DIPs. The
// default operation is copy and the default picture the element as it
// shows.
func (el Element) DragData(data transfer.Data, options ...transfer.DragOptions) Element {
	return el.DragDataFrom(func() transfer.Data { return data }, options...)
}

// DragDataFrom is DragData with the data data returns as the drag starts,
// as a changing selection. data and options.Done run on the main thread.
// See transfer.Lazy for deferring individual serialized representations.
func (el Element) DragDataFrom(data func() transfer.Data, options ...transfer.DragOptions) Element {
	if data == nil {
		panic("ui: nil drag data source")
	}
	if len(options) > 1 {
		panic("ui: DragData expects at most one options value")
	}
	if s := el.dragSource(); s != nil {
		s.data = data
		s.options = transfer.DragOptions{}
		if len(options) == 1 {
			s.options = options[0]
		}
	}
	return el
}

// OnDragMissed runs fn with where, in the window, the value the element
// drags (Drag) was let go over no element taking it: outside the window
// when it was let go past its edge, as to tear a tab out into a window of
// its own. A drag given up with Escape is not missed.
func (el Element) OnDragMissed(fn func(at Point)) Element {
	if s := el.dragSource(); s != nil {
		s.missed = fn
	}
	return el
}

// DragStartDistance sets how far, in DIPs, the pointer pressing the
// element moves before it drags what it stands for (Drag, DragData): 4
// by default, as Windows' system drag threshold (SM_CXDRAG) and AppKit.
// A longer distance keeps a slightly moving click a click, as on rows
// that are both clicked and reordered; GTK drags after 8 and Qt after 10.
func (el Element) DragStartDistance(dips float32) Element {
	if s := el.dragSource(); s != nil {
		s.start = max(dips, 0)
	}
	return el
}

// DragLook styles the copy of the element that follows the pointer as
// it drags its value within the window (Drag), the attributes merged over
// the element's own: a Background, Shadow and Radius to show it lifted as
// a card. The copy paints at an opacity of 0.75 unless the look sets an
// Opacity. Attributes that change the element's size or layout, or that
// its children inherit, change nothing; the attributes are constants.
//
//	row.DragLook(s.Opacity(1), s.Background(s.Palette.Surface), s.Radius(6),
//		s.Shadow(s.BoxShadow{Y: 4, Blur: 12, Color: s.RGBA(0, 0, 0, 0.25)}))
func (el Element) DragLook(attrs ...style.Attr) Element {
	if s := el.dragSource(); s != nil {
		t := &el.c.e.styles
		m := t.take()
		for _, x := range attrs {
			t.decodeConst(m, x)
		}
		s.look, s.looks = t.internp(m), len(attrs) > 0
		t.give()
	}
	return el
}

// OnDragging runs fn with true as the element starts dragging what it
// stands for (Drag, DragData), and with false as the drag ends.
func (el Element) OnDragging(fn func(bool)) Element {
	if s := el.dragSource(); s != nil {
		s.dragging = fn
	}
	return el
}

// dragSource is what an element drags.
type dragSource struct {
	gen      uint32
	value    any
	valueFn  func() any
	data     func() transfer.Data
	options  transfer.DragOptions
	missed   func(Point)
	dragging func(bool)
	// start is how far the pointer moves before it drags (0: dragStart);
	// look is the style of its copy, when looks says it has one
	// (DragLook).
	start float32
	look  uint32
	looks bool
}

// dragger follows the drags of a window's sources.
type dragger struct {
	e       *engine
	sources map[nodeID]*dragSource
	// The press of a source: src, and where the pointer pressed it.
	src   nodeID
	gen   uint32
	from  Point
	start float32
	// waits says a finger pressed src, which drags once held for a long
	// press (lift).
	waits bool
	// active is the drag going on.
	active *valueDrag
	// at is where the pointer drags it, and scrolling cancels the step
	// of the container it scrolls near an edge (autoScroll).
	at        Point
	scrolling func()
	// copied is the element whose copy the last frame painted, of
	// generation copiedGen, which the next paints anew (beforePaint).
	copied    nodeID
	copiedGen uint32
}

// eachStyleID keeps the looks of drag sources and the copy in flight.
// The source may have changed its look since the drag started.
func (d *dragger) eachStyleID(t *styleTable) {
	for _, s := range d.sources {
		if s.looks {
			t.keep(&s.look)
		}
	}
	if a := d.active; a != nil && a.looks {
		t.keep(&a.look)
	}
}

// valueDrag is what is dragged.
type valueDrag struct {
	src   nodeID
	gen   uint32
	value any
	// shower shows more of it than the copy of its source, when it does
	// (dragShower).
	shower dragShower
	// off is where the pointer pressed the source, in its box; native
	// says the system drags it.
	off    Point
	native bool
	// kept says its source went as it was dragged, which keep keeps out
	// of the tree until the drag ends, for its copy to follow the pointer;
	// scope is the theme of the Themed it was in when last in the tree,
	// which the copy takes.
	kept  bool
	scope *Theme
	// layers are the layers the copy paints into (Painter.copies), kept
	// for the drag.
	layers map[*effectState]*effectState
	// look is the style of the copy merged over its source's, when looks
	// says it has one (DragLook), and style the two merged, which the copy
	// paints with.
	look  uint32
	looks bool
	style cstyle
}

// shownValue is a value dragged with what shows of it beyond the copy of
// its source, as the rows a list drags out with their number: a source's
// DragFrom returns one, and the elements taking it get value.
type shownValue struct {
	value  any
	shower dragShower
}

// copyless is a dragShower that shows in place of the copy of the source
// while noCopy says so, as the label of rows a list drags out.
type copyless interface{ noCopy() bool }

// dragSource returns the element's record, made the first time.
func (el Element) dragSource() *dragSource {
	id := el.node()
	if id == 0 {
		return nil
	}
	e := el.c.e
	d, ok := e.gesture.(*dragger)
	if !ok {
		d = &dragger{e: e, sources: map[nodeID]*dragSource{}}
		e.gesture = d
	}
	s := d.sources[id]
	if s == nil || s.gen != el.gen {
		s = &dragSource{gen: el.gen}
		d.sources[id] = s
	}
	return s
}

// source returns the record of id, nil when it has none or is disabled.
func (d *dragger) source(id nodeID) *dragSource {
	s := d.sources[id]
	if s == nil {
		return nil
	}
	n := d.e.n(id)
	if n.gen != s.gen || n.flags&flagRemoved != 0 {
		delete(d.sources, id)
		return nil
	}
	if d.e.disabledIn(id, 0) {
		return nil
	}
	return s
}

func (d *dragger) lifts(id nodeID) bool { return d.source(id) != nil }

func (d *dragger) lift() { d.waits = false }

func (d *dragger) dragging() bool { return d.active != nil }

// press notes the source around what the pointer pressed at p: unless an
// element inside it follows the pointer's moves itself, as a text input
// or a slider, the source drags once the pointer moves.
func (d *dragger) press(p Point, button int) {
	d.src = 0
	if button != 0 || d.active != nil {
		return
	}
	e := d.e
	for id := e.pressHit(p); id != 0; id = e.n(id).parent {
		if e.n(id).flags&flagDisabled != 0 {
			return
		}
		if s := d.source(id); s != nil {
			d.src, d.gen, d.from, d.start = id, e.n(id).gen, p, dragStart
			d.waits = e.byFinger && e.touch != nil
			if s.start > 0 {
				d.start = s.start
			}
			return
		}
		if e.n(id).flags&flagTextInput != 0 {
			return
		}
		if x := e.ext[id]; x != nil && x.more.onPointer != nil || e.virtualRowPointer(id) != nil {
			return
		}
	}
}

// move starts dragging the source pressed once the pointer moved far
// enough, and follows the element taking the value under it.
func (d *dragger) move(p Point) bool {
	e := d.e
	if a := d.active; a != nil {
		if !a.native {
			d.over(p)
			if s := a.shower; s != nil {
				e.handle(func() { s.dragMove(p) })
			}
			d.autoScroll(p)
			// The copy under the pointer paints over the window anew.
			e.mark(e.root, dirtyPaint)
		}
		return true
	}
	if d.src == 0 || d.waits {
		return false
	}
	if dx, dy := p.X-d.from.X, p.Y-d.from.Y; dx*dx+dy*dy < d.start*d.start {
		return false
	}
	id := d.src
	d.src = 0
	s := d.source(id)
	if s == nil || !e.alive(id, d.gen) {
		return false
	}
	value := s.value
	if s.valueFn != nil {
		e.handle(func() { value = s.valueFn() })
	}
	shower, _ := value.(dragShower)
	if w, ok := value.(*shownValue); ok {
		value, shower = w.value, w.shower
	}
	if value == nil && s.data == nil {
		return false
	}
	// The press drags: the element pressed has no click.
	e.cancelPress(p)
	// paint applies id's own pose to the copy, not its ancestors': undo only
	// those so the point pressed stays under the pointer.
	r, from := e.absRect(id), d.from
	if !e.n(id).lifted {
		from = e.unpose(e.n(id).parent, d.from)
	}
	a := &valueDrag{src: id, gen: d.gen, value: value, shower: shower, off: Point{from.X - r.X, from.Y - r.Y}, scope: e.scopedTheme(id), look: s.look, looks: s.looks}
	d.active = a
	if s.dragging != nil {
		e.handle(func() { s.dragging(true) })
	}
	if s.data == nil {
		d.over(p)
		if s := a.shower; s != nil {
			e.handle(func() { s.dragMove(p) })
		}
		d.autoScroll(p)
		e.mark(e.root, dirtyPaint)
		return true
	}
	a.native = true
	var data transfer.Data
	e.handle(func() { data = s.data() })
	options := s.options
	if options.Preview == nil {
		options.Preview, options.Hotspot = e.preview(id, d.from)
	}
	done := options.Done
	options.Done = func(result transfer.Result) {
		if d.active == a {
			d.end(a)
		}
		if done != nil {
			e.handle(func() { done(result) })
		}
	}
	h, ok := e.host.(dataDragHost)
	var err error = errNoDataDrag
	if ok {
		at := e.windowPoint(p)
		err = h.startDataDrag(data, value, options, at.X, at.Y)
	}
	if err != nil {
		options.Done(transfer.Result{Err: err})
	}
	return true
}

// dragShower is a value dragged within the window that shows more than
// the copy of its source as it is dragged: rows a list reorders, which
// show where they would go, and scroll it near its edges.
type dragShower interface {
	// dragMove follows the pointer at p, in the window; dragPaint paints
	// above the window and the copy; dragEnd ends the drag.
	dragMove(p Point)
	dragPaint(p *Painter)
	dragEnd()
}

// errNoDataDrag is the error of a drag of data where the window drags
// none.
var errNoDataDrag = errors.New("ui: the window drags no data")

// over makes the element taking the value dragged at p the one it is
// over.
func (d *dragger) over(p Point) {
	e := d.e
	dr := e.madeDrops()
	if dr == nil {
		return
	}
	id, r := d.target(dr, p)
	entered := id != dr.valueOver
	d.setOver(id, d.active.value)
	if id != 0 {
		dr.moved(r, d.active.value, p, entered)
	}
}

// target returns the element taking the value dragged at p, and its
// record: the innermost under p, or else the one its shower keeps.
func (d *dragger) target(dr *drops, p Point) (nodeID, *dropRecord) {
	a := d.active
	offer := transfer.Offer{Operations: transfer.Copy | transfer.Move, Suggested: suggestedOperation(d.e.mods)}
	id, r, refused := dr.valueTarget(p, a.value, offer)
	if refused {
		return 0, nil
	}
	if k, ok := a.shower.(targetKeeper); ok && id == 0 {
		// Past the window's edge, a source that hears of a miss gets it
		// (OnDragMissed), as a row torn out into a window of its own.
		if !(Rect{0, 0, d.e.width, d.e.height}).Contains(p) {
			if src := d.source(a.src); src != nil && src.missed != nil {
				return 0, nil
			}
		}
		if t := k.keeps(p); t != 0 {
			if r = dr.record(t); r != nil && r.takesValue(a.value) {
				if op, _ := dr.valueOperation(r, a.value, offer); op != transfer.None {
					return t, r
				}
			}
		}
	}
	return id, r
}

// targetKeeper is a dragShower whose value goes on to the element keeps
// returns when nothing under p takes it, 0 for none: rows a list reorders
// keep it as their target above or below it, or over a bar covering its
// end.
type targetKeeper interface{ keeps(p Point) nodeID }

// reover finds the element taking the value dragged within the window
// under the pointer after a frame moved things, as one made under a
// pointer standing still.
func (d *dragger) reover() {
	if a := d.active; a != nil && !a.native {
		d.over(d.e.pointer)
	}
}

// setOver makes id the element the value v is dragged over.
func (d *dragger) setOver(id nodeID, v any) {
	dr := d.e.madeDrops()
	if dr == nil || dr.valueOver == id {
		return
	}
	tell := func(id nodeID, in bool) {
		if r := dr.record(id); r != nil {
			for _, t := range r.values {
				if t.over != nil && t.takes(v) {
					d.e.handle(func() { t.over(v, in) })
				}
			}
		}
	}
	was := dr.valueOver
	dr.valueOver = id
	tell(was, false)
	tell(id, true)
}

// release drops the value dragged on the element taking it under the
// pointer, and reports whether a drag ended, which is no click.
func (d *dragger) release(p Point, canceled bool) bool {
	d.src = 0
	a := d.active
	if a == nil {
		return false
	}
	if a.native {
		return true // the system's drag ends it (Done)
	}
	e := d.e
	var target *dropRecord
	if dr := e.madeDrops(); dr != nil && !canceled {
		_, target = d.target(dr, p)
	}
	s := d.source(a.src)
	d.end(a)
	switch {
	case canceled:
	case target != nil:
		for _, t := range target.values {
			if t.drop != nil && t.takes(a.value) {
				e.handle(func() { t.drop(a.value, p) })
				break
			}
		}
	case s != nil && s.missed != nil:
		e.handle(func() { s.missed(p) })
	}
	return true
}

// end ends the drag a.
func (d *dragger) end(a *valueDrag) {
	e := d.e
	d.active = nil
	if d.scrolling != nil {
		d.scrolling()
		d.scrolling = nil
	}
	if s := a.shower; s != nil {
		e.handle(s.dragEnd)
	}
	d.setOver(0, a.value)
	if dr := e.madeDrops(); dr != nil {
		// The system's drag over the window, which this one is, ends with
		// it, and so does its scrolling.
		dr.stopEdge()
		dr.clearData()
	}
	if s := d.source(a.src); s != nil && s.dragging != nil {
		e.handle(func() { s.dragging(false) })
	}
	if a.kept {
		e.retire(a.src)
	}
	if !e.closed {
		e.wake()
		e.mark(e.root, dirtyPaint)
	}
}

// keep keeps id, the source of the value dragged within the window, which
// goes as it is dragged, out of the tree until the drag ends, for its copy
// to follow the pointer: it reports whether it did. The system's drag of
// data of a source going is given up.
func (d *dragger) keep(id nodeID) bool {
	a := d.active
	if a == nil || a.src != id || a.gen != d.e.n(id).gen {
		return false
	}
	if a.native {
		// The system's drag of a source gone is given up.
		d.escape()
		return false
	}
	d.e.detach(id)
	d.e.gone(id)
	a.kept = true
	return true
}

// escape gives up the drag going on.
func (d *dragger) escape() bool {
	a := d.active
	if a == nil {
		return false
	}
	if a.native {
		if h, ok := d.e.host.(dataDragHost); ok {
			h.cancelDataDrag()
		}
		return true
	}
	d.end(a)
	return true
}

// paint paints a copy of the element dragging its value under the
// pointer, above the rest. The copy paints the element's nodes anew,
// which then paint anew in the next frame too (beforePaint), in the theme
// of the Themed around it, as in place, and into layers of its own: the
// element's layers keep what the frame draws in place.
func (d *dragger) paint(p *Painter) {
	a := d.active
	e := d.e
	if a == nil || a.native || !e.alive(a.src, a.gen) || !e.shown(a.src) {
		return
	}
	n := e.n(a.src)
	at := Point{e.pointer.X - a.off.X, e.pointer.Y - a.off.Y}
	saved, savedClip := p.opacity, p.clip
	if a.layers == nil {
		a.layers = map[*effectState]*effectState{}
	}
	p.opacity, p.clip, p.copying, p.copies = dragOpacity, Rect{0, 0, e.width, e.height}, true, a.layers
	if c, ok := a.shower.(copyless); !ok || !c.noCopy() {
		if a.looks {
			// Its look paints over its own style; an opacity of the
			// look's takes the place of the copy's.
			t := &e.styles
			a.style = *t.get(t.merged(n.rstyle, a.look))
			if t.get(a.look).has(sa.UOpacity) {
				p.opacity = 1
			}
			e.looked, e.look = a.src, &a.style
		}
		if !a.kept {
			a.scope = e.scopedTheme(a.src)
		}
		// Out of the tree, it is in no Themed: it takes the one it was in.
		savedTheme := e.theme
		if a.scope != nil {
			e.theme = e.drawnScoped(a.scope)
		}
		p.node(a.src, at.X-n.x, at.Y-n.y, [3]int32{}, [3]int32{}, false)
		e.theme, e.looked, e.look = savedTheme, 0, nil
	}
	p.opacity, p.copying, p.copies = saved, false, nil
	if s := a.shower; s != nil {
		s.dragPaint(p)
	}
	p.clip = savedClip
	d.copied, d.copiedGen = a.src, a.gen
}

// beforePaint has the element whose copy the last frame painted paint anew
// in this one, as what it painted last is not where its nodes keep it. The
// copy does not mark it as it paints: that would ask for a frame after
// each, for as long as the drag lasts.
func (d *dragger) beforePaint() {
	if d.copied != 0 && d.e.alive(d.copied, d.copiedGen) {
		d.e.taint(d.copied)
	}
	d.copied = 0
}

// taint marks id and what is inside it to paint anew, without asking for
// a frame.
func (e *engine) taint(id nodeID) {
	e.paintDirty = paintDirtyMany
	var walk func(nodeID)
	walk = func(id nodeID) {
		n := e.n(id)
		n.dirty |= dirtyPaint | dirtyPaint<<16
		for c := n.first; c != 0; c = e.n(c).next {
			walk(c)
		}
	}
	walk(id)
	for p := e.n(id).parent; p != 0; p = e.n(p).parent {
		e.n(p).dirty |= dirtyPaint << 16
	}
}

// cancelPress ends the press of the element pressed without a click, as
// a drag takes it or it is disabled.
func (e *engine) cancelPress(p Point) {
	id := e.pressed
	if id == 0 {
		return
	}
	e.pressed = 0
	e.setState(id, statePressed, false)
	if e.n(id).flags&flagRemoved == 0 {
		e.pointerTo(id, PointerCancel, p, e.pressButton, 0)
	}
}

// preview returns a picture of id as the last frame shows it, at most
// 512 DIPs square, and the point of it at at, for the system to drag: of
// the box it shows in, as its poses move, scale and turn it.
func (e *engine) preview(id nodeID, at Point) (image.Image, image.Point) {
	r := e.shownBox(id)
	w, h := min(int(r.W), 512), min(int(r.H), 512)
	if w <= 0 || h <= 0 || e.prev == nil || e.prev.Width <= 0 {
		return nil, image.Point{}
	}
	var rr raster.Renderer
	rr.Render(e.prev)
	defer rr.Release()
	m := &rr.Image
	s := e.scale
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			px, py := int((r.X+float32(x))*s), int((r.Y+float32(y))*s)
			if px < 0 || py < 0 || px >= m.W || py >= m.H {
				continue
			}
			i, j := (py*m.W+px)*4, (y*w+x)*4
			img.Pix[j], img.Pix[j+1], img.Pix[j+2], img.Pix[j+3] = m.Pix[i+2], m.Pix[i+1], m.Pix[i], m.Pix[i+3]
		}
	}
	return img, image.Pt(min(max(int(at.X-r.X), 0), w-1), min(max(int(at.Y-r.Y), 0), h-1))
}

// autoScroller is a dragShower that scrolls the container id itself as
// the pointer nears its edges, as a list reordering its rows.
type autoScroller interface{ scrollsItself(id nodeID) bool }

// autoScroll scrolls the scroll container under the pointer while a value
// is dragged near one of its edges, or past them, faster nearer, a step a
// frame: what the value is dragged to may be out of view.
func (d *dragger) autoScroll(p Point) {
	d.at = p
	if d.scrolling == nil {
		d.scrollStep()
	}
}

// scrollStep scrolls the container under the pointer a frame's way, and
// asks for the next step while it moves.
func (d *dragger) scrollStep() {
	d.scrolling = nil
	a := d.active
	e := d.e
	if a == nil || a.native || e.closed {
		return
	}
	id, dx, dy := e.edgeScroll(d.at)
	if id == 0 {
		return
	}
	if s, ok := a.shower.(autoScroller); ok && s.scrollsItself(id) {
		return
	}
	if !e.edgeStep(id, dx, dy) {
		return
	}
	// What is under the pointer changes as the content moves.
	d.over(d.at)
	d.scrolling = e.schedule(16*time.Millisecond, d.scrollStep)
	e.wake()
}

// edgeStep scrolls container id, which edgeScroll returned, by (dx,
// dy), and reports whether it moved.
func (e *engine) edgeStep(id nodeID, dx, dy float32) bool {
	x := e.x(id)
	moved := false
	if x.scroll.virt != nil {
		fn := x.scroll.onScroll
		e.handle(func() { moved = fn(dx, dy) })
	} else {
		sx, sy := x.scroll.scrollX, x.scroll.scrollY
		e.scrollBy(id, dx, dy)
		moved = x.scroll.scrollX != sx || x.scroll.scrollY != sy
	}
	return moved
}

// edgeScroll returns the innermost scroll container under at that at is
// near an edge of, which it can scroll toward, and how far a frame
// scrolls it.
func (e *engine) edgeScroll(at Point) (nodeID, float32, float32) {
	for id := e.deepHit(at); id != 0; id = e.n(id).parent {
		x := e.ext[id]
		if x == nil {
			continue
		}
		n := e.n(id)
		box, p := e.absRect(id), e.unpose(id, at)
		var dx, dy float32
		if x.scroll.virt != nil {
			if x.scroll.onScroll == nil {
				continue
			}
			off, content, view := x.scroll.virt.bar()
			if dy = dragScrollSpeed(p.Y-box.Y, box.H); dy < 0 && off <= 0 || dy > 0 && off+view >= content-0.5 {
				dy = 0
			}
			if s, ok := x.scroll.virt.(sideBar); ok {
				if off, content, view := s.barX(); content > view {
					if dx = dragScrollSpeed(p.X-box.X, box.W); dx < 0 && off <= 0 || dx > 0 && off+view >= content-0.5 {
						dx = 0
					}
				}
			}
		} else {
			sx, sy := e.style(id).scrolls()
			if sy && x.scroll.contentH > n.h {
				if dy = dragScrollSpeed(p.Y-box.Y, box.H); dy < 0 && x.scroll.scrollY <= 0 || dy > 0 && x.scroll.scrollY >= x.scroll.contentH-n.h {
					dy = 0
				}
			}
			if sx && x.scroll.contentW > n.w {
				if dx = dragScrollSpeed(p.X-box.X, box.W); dx < 0 && x.scroll.scrollX <= 0 || dx > 0 && x.scroll.scrollX >= x.scroll.contentW-n.w {
					dx = 0
				}
			}
		}
		if dx != 0 || dy != 0 {
			return id, dx, dy
		}
	}
	return 0, 0, 0
}
