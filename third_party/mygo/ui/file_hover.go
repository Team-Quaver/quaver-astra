package ui

import (
	"slices"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

// OnFileDragHover runs fn with true while a native drag offering files is
// over the element or a descendant in the topmost hit chain, and with false
// when it leaves, the element is disabled or covered, or after a drop is
// delivered. Unlike OnFileDragOver, it does not accept files, negotiate a
// copy or move operation, or read file data: use OnFileDrop or OnDataDrop
// on the element that takes them. Passing nil removes the observer.
//
// Hover follows layout, clipping, disabled and content zoom changes under
// a stationary drag, and holds while a drop is delivered so a revealed
// destination (such as a drawer opened on hover) can receive it before
// closing.
func (el Element) OnFileDragHover(fn func(over bool)) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	if fn == nil {
		if h, ok := e.fileHover.(*fileHoverState); ok {
			h.remove(id)
		}
		return el
	}
	h := e.fileHovers()
	h.observers[id] = fileHoverObserver{gen: el.gen, fn: fn}
	return el
}

type fileHoverObserver struct {
	gen uint32
	fn  func(bool)
}

// fileHoverState tracks passive file drag observers for a window, allocated
// on the first OnFileDragHover call so apps without it link none of it.
type fileHoverState struct {
	observers   map[nodeID]fileHoverObserver
	wx, wy      float64 // window DIPs, so a content zoom change moves what is under a stationary drag
	active      bool
	clearQueued bool
	depth       int
	over, buf   []movingRef
}

func (e *engine) fileHovers() *fileHoverState {
	if h, ok := e.fileHover.(*fileHoverState); ok {
		return h
	}
	h := &fileHoverState{observers: map[nodeID]fileHoverObserver{}}
	e.fileHover = h
	e.watch(func(ev *platform.SurfaceEvent) { h.event(e, ev) })
	e.refileHover = func() bool { return h.recheck(e) }
	return h
}

func isFileOffer(d *platform.DataDragEvent) bool {
	return d != nil && (d.HasFiles || slices.Contains(d.Offer.Formats, transfer.FileList))
}

func (h *fileHoverState) remove(id nodeID) {
	delete(h.observers, id)
	if h.depth > 0 {
		h.over = slices.DeleteFunc(slices.Clone(h.over), func(r movingRef) bool { return r.id == id })
		return
	}
	h.over = slices.DeleteFunc(h.over, func(r movingRef) bool { return r.id == id })
}

func (h *fileHoverState) hasLive(e *engine) bool {
	for id, obs := range h.observers {
		if !e.alive(id, obs.gen) || e.n(id).flags&flagExiting != 0 {
			delete(h.observers, id)
			continue
		}
		return true
	}
	return false
}

func (h *fileHoverState) event(e *engine, ev *platform.SurfaceEvent) {
	switch ev.Kind {
	case platform.FileDragOver, platform.DataDragOver:
		live := h.hasLive(e)
		z := float64(e.zoomFactor())
		h.wx, h.wy = ev.X*z, ev.Y*z
		// An unobserved drag may never deliver a leave on every backend.
		// Discard its position so a later observer cannot resume it.
		h.active = live && ev.X >= 0 && ev.Y >= 0
		if ev.Kind == platform.DataDragOver {
			h.active = h.active && isFileOffer(ev.Drag)
			if ev.Drag != nil {
				ev.Drag.TrackHover = h.active
			}
		}
		if !h.active {
			h.setOver(e, nil)
			return
		}
		h.updateAt(e, Point{float32(ev.X), float32(ev.Y)})
	case platform.FileDragLeave, platform.DataDragLeave:
		h.active = false
		h.setOver(e, nil)
	case platform.FileDrop:
		// Keep hover alive while drops.fileDrop delivers the drop to a
		// revealed target, then clear it as the event finishes.
		h.active = false
		if len(h.over) > 0 {
			e.afterEvent = append(e.afterEvent, func() {
				if !h.active {
					h.setOver(e, nil)
				}
			})
		}
	case platform.DataDrop:
		// Keep hover alive through drops.dataDrop and any synchronous
		// FileDrop fallback in mygo.WindowHandler.SurfaceEvent, then clear
		// it before the next frame lays out and paints.
		h.active = false
		if len(h.over) > 0 && !h.clearQueued {
			h.clearQueued = true
			e.beforeLayout = append(e.beforeLayout, func() {
				h.clearQueued = false
				if !h.active {
					h.setOver(e, nil)
				}
			})
			e.wake()
		}
	}
}

func (h *fileHoverState) recheck(e *engine) bool {
	if !h.active {
		return false
	}
	if !h.hasLive(e) {
		h.active = false
		return h.setOver(e, nil)
	}
	z := float64(e.zoomFactor())
	return h.updateAt(e, Point{float32(h.wx / z), float32(h.wy / z)})
}

func (h *fileHoverState) updateAt(e *engine, p Point) bool {
	next := h.buf[:0]
	if p.X >= 0 && p.Y >= 0 {
		for id := e.deepHit(p); id != 0; id = e.n(id).parent {
			obs, ok := h.observers[id]
			if !ok {
				continue
			}
			n := e.n(id)
			if n.gen != obs.gen || n.flags&(flagRemoved|flagExiting) != 0 {
				delete(h.observers, id)
				continue
			}
			if n.flags&flagDisabled != 0 || n.state&stateDisabled != 0 {
				continue
			}
			next = append(next, movingRef{id: id, gen: obs.gen})
		}
	}
	return h.setOver(e, next)
}

func (h *fileHoverState) setOver(e *engine, next []movingRef) bool {
	if slices.Equal(next, h.over) {
		if next != nil && h.depth == 0 {
			h.buf = next[:0]
		}
		return false
	}
	old := h.over
	// Detach the scratch buffer while callbacks run so a re-entrant event
	// cannot alias old or next.
	if len(next) == 0 {
		h.over = nil
	} else {
		h.over = next
	}
	h.buf = nil
	h.depth++
	defer func() {
		h.depth--
		if h.depth == 0 && h.buf == nil {
			h.buf = old[:0]
		}
	}()
	e.handle(func() {
		for _, r := range old {
			if slices.Contains(next, r) || !e.alive(r.id, r.gen) {
				continue
			}
			if obs, ok := h.observers[r.id]; ok && obs.gen == r.gen && obs.fn != nil {
				obs.fn(false)
			}
		}
		for _, r := range next {
			if slices.Contains(old, r) || !e.alive(r.id, r.gen) {
				continue
			}
			if obs, ok := h.observers[r.id]; ok && obs.gen == r.gen && obs.fn != nil {
				obs.fn(true)
			}
		}
	})
	return true
}
