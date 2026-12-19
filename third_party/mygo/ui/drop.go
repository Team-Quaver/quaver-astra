package ui

import (
	"slices"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

// Elements take what is dropped on them: files dragged from other apps,
// such as Finder or Explorer (OnFileDrop), data of other apps and windows
// in the formats they name (OnDataDrop), and values of a type dragged
// within the app (OnDrop, from Element.Drag). The innermost element under
// the pointer that takes what is dragged takes it. The window takes files
// only over such an element, or anywhere when it has OnFileDrop
// listeners (mygo.Window.OnFileDrop), which get what no element takes.

// OnFileDrop makes the element take files dragged from other apps over it,
// and runs fn with their paths when they are dropped on it.
func (el Element) OnFileDrop(fn func(files []string)) Element {
	if t := el.dropTarget(); t != nil {
		t.files = fn
	}
	return el
}

// OnFileDragOver runs fn with true as files dragged from another app come
// over the element, which takes them (OnFileDrop), and with false as they
// leave it, or are dropped, for showing it would take them.
func (el Element) OnFileDragOver(fn func(over bool)) Element {
	if t := el.dropTarget(); t != nil {
		t.fileOver = fn
	}
	return el
}

// OnFileDragMove runs fn with where files dragged from another app are,
// in the window, as they come over the element, which takes them
// (OnFileDrop), and as they move over it: an editor's timeline shows where
// dropped files would go, and puts them there as they drop, where they
// moved last.
func (el Element) OnFileDragMove(fn func(at Point)) Element {
	if t := el.dropTarget(); t != nil {
		t.fileMove = fn
	}
	return el
}

// OnDataDrop makes the element take data dragged from other apps and
// windows (transfer.Data, as Element.DragData drags) in one of the formats
// of options, and runs fn with what is dropped, read in those formats.
// Empty Formats takes nothing.
func (el Element) OnDataDrop(options transfer.DropOptions, fn func(transfer.Drop)) Element {
	if t := el.dropTarget(); t != nil {
		t.data, t.dataDrop = &options, fn
		el.c.e.drops().formatsDirty = true
	}
	return el
}

// OnDataDragOver runs fn with the formats and operations offered while
// data the element takes (OnDataDrop) is dragged over it, and with over
// false as it leaves, or is dropped. Hovering reads none of the data: the
// paths of files dragged from other apps are in the offer's Files where
// the system gives them before the drop.
func (el Element) OnDataDragOver(fn func(offer transfer.Offer, over bool)) Element {
	if t := el.dropTarget(); t != nil {
		t.dataOver = fn
	}
	return el
}

// OnDrop makes the element take values of type T dragged within the app
// (Element.Drag), in this window or another, and runs fn with the value
// dropped on it, and where, in the window:
//
//	folder.OnDrop(func(f *File, at ui.Point) { app.move(f, dir) })
//
// An element takes values of several types with an OnDrop for each.
func (el Element) OnDrop[T any](fn func(v T, at Point)) Element {
	if t := el.dropTarget(); t != nil {
		t.values = append(t.values, valueTaker{
			takes: func(v any) bool { _, ok := v.(T); return ok },
			drop:  func(v any, at Point) { fn(v.(T), at) },
		})
		el.c.e.drops().formatsDirty = true
	}
	return el
}

// OnDragOver runs fn with a value of type T dragged over the element,
// which takes it (OnDrop), with over true, and with over false as it
// leaves, or is dropped, for showing it would take it.
func (el Element) OnDragOver[T any](fn func(v T, over bool)) Element {
	if t := el.dropTarget(); t != nil {
		t.values = append(t.values, valueTaker{
			takes: func(v any) bool { _, ok := v.(T); return ok },
			over:  func(v any, in bool) { fn(v.(T), in) },
		})
	}
	return el
}

// OnDragMove runs fn with a value of type T dragged within the app over
// the element, which takes it (OnDrop), and where it is, in the window,
// as it comes over the element and as it moves over it: a timeline
// inserting clips between others shows where the value would go, and
// OnDrop puts it there.
func (el Element) OnDragMove[T any](fn func(v T, at Point)) Element {
	if t := el.dropTarget(); t != nil {
		t.values = append(t.values, valueTaker{
			takes: func(v any) bool { _, ok := v.(T); return ok },
			move:  func(v any, at Point) { fn(v.(T), at) },
		})
	}
	return el
}

// OnDropOperation chooses the drag operation the element accepts for a
// value of type T dragged over it, or transfer.None to refuse the drop.
// Without it, OnDrop takes values of type T with copy semantics. Returning
// transfer.None refuses the drop without falling through to ancestor
// targets, OnDataDrop, or OnFileDrop.
func (el Element) OnDropOperation[T any](fn func(v T, offer transfer.Offer) transfer.Operation) Element {
	if t := el.dropTarget(); t != nil {
		t.values = append(t.values, valueTaker{
			takes:     func(v any) bool { _, ok := v.(T); return ok },
			operation: func(v any, offer transfer.Offer) transfer.Operation { return fn(v.(T), offer) },
		})
	}
	return el
}

// drops are a window's drop targets.
type drops struct {
	e       *engine
	targets map[nodeID]*dropRecord
	// The targets of files, data and values over which something is
	// dragged now, and what: incoming is the data of another app or
	// window, value one dragged within the window.
	fileOver, dataOver, valueOver nodeID
	incoming                      *platform.DataDragEvent
	value                         any
	// formats are the formats the window was told it takes, and
	// formatsDirty says the targets' formats may have changed.
	formats      []transfer.Format
	formatsDirty bool
	// inAt is where files or data from another app are dragged (filesIn
	// says files), and scrolling cancels the step of the container they
	// scroll near an edge of.
	inAt      Point
	filesIn   bool
	scrolling func()
	// fileAt is where files were last told to be over fileOver.
	fileAt Point
	// valueAt is where a value was last told to be over valueOver or
	// dataOver (OnDragMove).
	valueAt Point
}

// dropRecord is what an element takes.
type dropRecord struct {
	gen      uint32
	files    func([]string)
	fileOver func(bool)
	fileMove func(Point)
	data     *transfer.DropOptions
	dataDrop func(transfer.Drop)
	dataOver func(transfer.Offer, bool)
	values   []valueTaker
}

// valueTaker takes values of a type: a drop, its hover, or both.
type valueTaker struct {
	takes     func(any) bool
	drop      func(any, Point)
	over      func(any, bool)
	move      func(any, Point)
	operation func(any, transfer.Offer) transfer.Operation
}

// moved tells the takers of r that v is dragged at p, as it entered their
// element or moved from where they were told it was last.
func (d *drops) moved(r *dropRecord, v any, p Point, entered bool) {
	if r == nil || !entered && p == d.valueAt {
		return
	}
	d.valueAt = p
	for _, t := range r.values {
		if t.move != nil && t.takes(v) {
			d.e.handle(func() { t.move(v, p) })
		}
	}
}

// takesValue reports whether r takes v dropped.
func (r *dropRecord) takesValue(v any) bool {
	return v != nil && slices.ContainsFunc(r.values, func(t valueTaker) bool { return t.drop != nil && t.takes(v) })
}

// dropTarget returns the element's record, made the first time.
func (el Element) dropTarget() *dropRecord {
	id := el.node()
	if id == 0 {
		return nil
	}
	d := el.c.e.drops()
	r := d.targets[id]
	if r == nil || r.gen != el.gen {
		r = &dropRecord{gen: el.gen}
		d.targets[id] = r
	}
	return r
}

// dataDragHost is the side of a window's host that drags data in and out
// of it.
type dataDragHost interface {
	startDataDrag(data transfer.Data, local any, options transfer.DragOptions, x, y float32) error
	cancelDataDrag()
	setDropFormats(f []transfer.Format)
}

func (h *windowHost) startDataDrag(data transfer.Data, local any, options transfer.DragOptions, x, y float32) error {
	if h.conn.StartDataDrag == nil {
		return errNoDataDrag
	}
	return h.conn.StartDataDrag(data, local, options, float64(x), float64(y))
}

func (h *windowHost) cancelDataDrag() {
	if h.conn.CancelDataDrag != nil {
		h.conn.CancelDataDrag()
	}
}

func (h *windowHost) setDropFormats(f []transfer.Format) { h.conn.Surface.SetDropFormats(f) }

// drops returns the window's drop targets, making their hooks the first
// time.
func (e *engine) drops() *drops {
	if d, ok := e.drop.(*drops); ok {
		return d
	}
	d := &drops{e: e, targets: map[nodeID]*dropRecord{}, formatsDirty: true}
	e.drop = d
	e.on(platform.FileDragOver, func(ev platform.SurfaceEvent) bool {
		p := evPoint(ev)
		d.edge(p, true)
		return d.fileDrag(p)
	})
	e.on(platform.FileDragLeave, func(platform.SurfaceEvent) bool { d.stopEdge(); d.setFileOver(0); return false })
	e.on(platform.FileDrop, func(ev platform.SurfaceEvent) bool { d.stopEdge(); return d.fileDrop(ev) })
	e.on(platform.DataDragOver, func(ev platform.SurfaceEvent) bool {
		d.edge(evPoint(ev), false)
		return d.dataDrag(ev)
	})
	e.on(platform.DataDragLeave, func(platform.SurfaceEvent) bool {
		d.stopEdge()
		d.clearData()
		if e.unfocused {
			e.setMods(0)
		}
		return false
	})
	e.on(platform.DataDrop, func(ev platform.SurfaceEvent) bool { d.stopEdge(); return d.dataDrop(ev) })
	e.afterFrame(d.frame)
	return d
}

// edge follows files (files) or data from another app dragged at p: near
// an edge of a scroll container, or past it, they scroll it, a step a
// frame, as a value dragged in the window does (dragger.autoScroll).
func (d *drops) edge(p Point, files bool) {
	d.inAt, d.filesIn = p, files
	if d.scrolling == nil {
		d.edgeStep()
	}
}

// edgeStep scrolls the container under what is dragged in a frame's
// way, and asks for the next step while it moves.
func (d *drops) edgeStep() {
	d.scrolling = nil
	e := d.e
	if e.closed {
		return
	}
	id, dx, dy := e.edgeScroll(d.inAt)
	if id == 0 || !e.edgeStep(id, dx, dy) {
		return
	}
	// What is under it changes as the content moves.
	if d.filesIn {
		d.fileDrag(d.inAt)
	} else if in := d.incoming; in != nil {
		dd := *in
		dd.Offer.Formats = slices.Clone(in.Offer.Formats)
		dd.Offer.Files = slices.Clone(in.Offer.Files)
		id, _ := d.dataTarget(d.inAt, &dd)
		d.setDataOver(id, &dd)
	}
	d.scrolling = e.schedule(16*time.Millisecond, d.edgeStep)
	e.wake()
}

// stopEdge stops scrolling for what is dragged in: it left, or dropped.
func (d *drops) stopEdge() {
	if d.scrolling != nil {
		d.scrolling()
		d.scrolling = nil
	}
}

// madeDrops returns the window's drop targets, nil while it has none.
func (e *engine) madeDrops() *drops {
	d, _ := e.drop.(*drops)
	return d
}

// record returns the drop record of id, nil when it has none or it is
// disabled.
func (d *drops) record(id nodeID) *dropRecord {
	r := d.targets[id]
	if r == nil {
		return nil
	}
	n := d.e.n(id)
	if n.gen != r.gen || n.flags&flagRemoved != 0 {
		delete(d.targets, id)
		return nil
	}
	if d.e.disabledIn(id, 0) {
		return nil
	}
	return r
}

// at returns the innermost element at p whose record takes what ok
// reports, and its record.
func (d *drops) at(p Point, ok func(*dropRecord) bool) (nodeID, *dropRecord) {
	e := d.e
	if p.X < 0 || p.Y < 0 {
		return 0, nil
	}
	for id := e.deepHit(p); id != 0; id = e.n(id).parent {
		if e.n(id).flags&flagDisabled != 0 {
			return 0, nil
		}
		if r := d.record(id); r != nil && ok(r) {
			return id, r
		}
	}
	return 0, nil
}

// fileDrag follows files dragged over p, and reports whether an element
// takes them there.
func (d *drops) fileDrag(p Point) bool {
	id, r := d.at(p, func(r *dropRecord) bool { return r.files != nil })
	entered := id != d.fileOver
	d.setFileOver(id)
	if r != nil && r.fileMove != nil && (entered || p != d.fileAt) {
		d.fileAt = p
		d.e.handle(func() { r.fileMove(p) })
	}
	return id != 0
}

// setFileOver makes id the element files are dragged over.
func (d *drops) setFileOver(id nodeID) {
	if id == d.fileOver {
		return
	}
	if r := d.record(d.fileOver); r != nil && r.fileOver != nil {
		d.e.handle(func() { r.fileOver(false) })
	}
	d.fileOver = id
	if r := d.record(id); r != nil && r.fileOver != nil {
		d.e.handle(func() { r.fileOver(true) })
	}
}

// fileDrop drops files at the event's point, and reports whether an
// element took them.
func (d *drops) fileDrop(ev platform.SurfaceEvent) bool {
	d.setFileOver(0)
	_, r := d.at(evPoint(ev), func(r *dropRecord) bool { return r.files != nil })
	if r == nil || len(ev.Files) == 0 {
		return false
	}
	files := slices.Clone(ev.Files)
	d.e.handle(func() { r.files(files) })
	return true
}

// valueOperation returns the operation r accepts for v with offer, and
// whether an OnDropOperation handler explicitly refused it.
func (d *drops) valueOperation(r *dropRecord, v any, offer transfer.Offer) (transfer.Operation, bool) {
	var fn func(any, transfer.Offer) transfer.Operation
	for _, t := range r.values {
		if t.operation != nil && t.takes(v) {
			fn = t.operation
		}
	}
	if fn == nil {
		return transfer.Negotiate(offer.Operations, transfer.Copy, offer.Suggested), false
	}
	cloned := offer
	cloned.Formats = slices.Clone(offer.Formats)
	cloned.Files = slices.Clone(offer.Files)
	var chosen transfer.Operation
	d.e.handle(func() { chosen = fn(v, cloned) })
	chosen &= transfer.Copy | transfer.Move
	if chosen == transfer.None {
		return transfer.None, true
	}
	op := transfer.Negotiate(offer.Operations, chosen, offer.Suggested)
	return op, op == transfer.None
}

// valueTarget returns the innermost element at p taking v with offer, or
// refused=true when an element taking v's type explicitly refused it.
func (d *drops) valueTarget(p Point, v any, offer transfer.Offer) (nodeID, *dropRecord, bool) {
	e := d.e
	if p.X < 0 || p.Y < 0 {
		return 0, nil, false
	}
	for id := e.deepHit(p); id != 0; id = e.n(id).parent {
		if e.n(id).flags&flagDisabled != 0 {
			return 0, nil, false
		}
		r := d.record(id)
		if r == nil || !r.takesValue(v) {
			continue
		}
		op, refused := d.valueOperation(r, v, offer)
		if op != transfer.None {
			return id, r, false
		}
		if refused {
			return 0, nil, true
		}
	}
	return 0, nil, false
}

func suggestedOperation(mods Modifiers) transfer.Operation {
	if macOS {
		if mods&Alt != 0 {
			return transfer.Copy
		}
		if mods&Super != 0 {
			return transfer.Move
		}
		return transfer.None
	}
	if mods&Ctrl != 0 {
		return transfer.Copy
	}
	if mods&Shift != 0 {
		return transfer.Move
	}
	return transfer.None
}

// dataTarget returns the innermost element at p taking the data of dd,
// setting the operation and formats it takes them in.
func (d *drops) dataTarget(p Point, dd *platform.DataDragEvent) (nodeID, *dropRecord) {
	dd.Operation, dd.Formats, dd.Refused = transfer.None, nil, false
	if p.X < 0 || p.Y < 0 {
		return 0, nil
	}
	e := d.e
	for id := e.deepHit(p); id != 0; id = e.n(id).parent {
		if e.n(id).flags&flagDisabled != 0 {
			return 0, nil
		}
		r := d.record(id)
		if r == nil {
			continue
		}
		if dd.Local != nil && r.takesValue(dd.Local) {
			op, refused := d.valueOperation(r, dd.Local, dd.Offer)
			if op != transfer.None {
				dd.Operation = op
				return id, r
			}
			if refused {
				dd.Refused = true
				return 0, nil
			}
		}
		if o := r.data; o != nil && r.dataDrop != nil {
			for _, f := range o.Formats {
				if f != platform.DragSessionFormat && slices.Contains(dd.Offer.Formats, f) && !slices.Contains(dd.Formats, f) {
					dd.Formats = append(dd.Formats, f)
				}
			}
			dd.Operation = transfer.Negotiate(dd.Offer.Operations, o.Operations, dd.Offer.Suggested)
			if len(dd.Formats) > 0 && dd.Operation != transfer.None {
				return id, r
			}
			dd.Formats = nil
		}
		dd.Operation = transfer.None
	}
	return 0, nil
}

// dataDrag follows data dragged over the event's point, and reports
// whether an element takes it there.
func (d *drops) dataDrag(ev platform.SurfaceEvent) bool {
	dd := ev.Drag
	if dd == nil {
		return false
	}
	d.e.setMods(Modifiers(ev.Mods))
	p := evPoint(ev)
	id, r := d.dataTarget(p, dd)
	entered := id != d.dataOver
	in := *dd
	in.Offer.Formats = slices.Clone(dd.Offer.Formats)
	in.Offer.Files = slices.Clone(dd.Offer.Files)
	d.setDataOver(id, &in)
	if len(dd.Formats) == 0 && dd.Local != nil && r != nil && r.takesValue(dd.Local) {
		d.moved(r, dd.Local, p, entered)
	}
	return id != 0
}

// setDataOver makes id the element the data in is dragged over.
func (d *drops) setDataOver(id nodeID, in *platform.DataDragEvent) {
	was, wasIn := d.dataOver, d.incoming
	d.dataOver, d.incoming = id, in
	if was == id && (wasIn == nil) == (in == nil) {
		return
	}
	tell := func(id nodeID, dd *platform.DataDragEvent, over bool) {
		r := d.record(id)
		if r == nil || dd == nil {
			return
		}
		if len(dd.Formats) == 0 && dd.Local != nil && r.takesValue(dd.Local) {
			for _, t := range r.values {
				if t.over != nil && t.takes(dd.Local) {
					d.e.handle(func() { t.over(dd.Local, over) })
				}
			}
			return
		}
		if r.dataOver != nil {
			offer := dd.Offer
			offer.Formats = slices.Clone(offer.Formats)
			offer.Files = slices.Clone(offer.Files)
			d.e.handle(func() { r.dataOver(offer, over) })
		}
	}
	if was != id {
		tell(was, wasIn, false)
		tell(id, in, true)
	}
}

// clearData forgets the data dragged over the window.
func (d *drops) clearData() { d.setDataOver(0, nil) }

// dataDrop drops data at the event's point, and reports whether an
// element took it.
func (d *drops) dataDrop(ev platform.SurfaceEvent) bool {
	d.clearData()
	dd := ev.Drag
	if dd == nil {
		return false
	}
	d.e.setMods(Modifiers(ev.Mods))
	defer func() {
		if d.e.unfocused {
			d.e.setMods(0)
		}
	}()
	p := evPoint(ev)
	_, r := d.dataTarget(p, dd)
	if r == nil {
		return false
	}
	if len(dd.Formats) == 0 && dd.Local != nil && r.takesValue(dd.Local) {
		v := dd.Local
		for _, t := range r.values {
			if t.drop != nil && t.takes(v) {
				d.e.handle(func() { t.drop(v, p) })
				break
			}
		}
		return true
	}
	data, err := dd.Data.Materialize(dd.Formats)
	if err != nil {
		dd.Operation = transfer.None
		return false
	}
	drop := transfer.Drop{Data: data, Operation: dd.Operation}
	d.e.handle(func() { r.dataDrop(drop) })
	return true
}

// frame tells the window the formats its targets take, when they changed.
func (d *drops) frame() {
	if !d.formatsDirty {
		return
	}
	d.formatsDirty = false
	formats := []transfer.Format{transfer.FileList, transfer.URIList, platform.DragSessionFormat}
	for id, r := range d.targets {
		if d.record(id) == nil || r.data == nil {
			continue
		}
		for _, f := range r.data.Formats {
			if !slices.Contains(formats, f) {
				formats = append(formats, f)
			}
		}
	}
	slices.Sort(formats)
	if slices.Equal(formats, d.formats) {
		return
	}
	d.formats = formats
	if h, ok := d.e.host.(dataDragHost); ok {
		h.setDropFormats(formats)
	}
}
