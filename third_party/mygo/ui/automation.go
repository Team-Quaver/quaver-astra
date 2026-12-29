//go:build !mygo_noinspector

package ui

import (
	"fmt"
	"reflect"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
)

// automate hands the window's content to plugins/automation through
// surface.Automate. Production builds leave it out with the inspector.
func (h *windowHost) automate() {
	if a := surface.Automate; a != nil {
		a(h.conn, automated{h})
	}
}

// automated is a window's content as plugins/automation reads it.
type automated struct{ h *windowHost }

// AutomationTree returns what assistive technology reads of the last
// frame, and the keys of the rows of For and the collections, by element.
func (a automated) AutomationTree() (*platform.AccessTree, map[uint64]any) {
	e := a.h.e
	if e.closed {
		return &platform.AccessTree{}, map[uint64]any{}
	}
	t := e.accessTree()
	return t, e.automationKeys(t)
}

// automationKeys returns the keys of the elements of t, by ID: an
// element's own (Element.Key), or that of the row of a For or a
// collection whose first element it is, as rows are groups that
// assistive technology does not see.
func (e *engine) automationKeys(t *platform.AccessTree) map[uint64]any {
	keys := map[uint64]any{}
	seen := make(map[uint64]bool, len(t.Nodes))
	for _, n := range t.Nodes {
		seen[n.ID] = true
	}
	// The first element inside id that t has, in tree order, with no key
	// of its own.
	var first func(id nodeID) nodeID
	first = func(id nodeID) nodeID {
		for c := e.n(id).first; c != 0; c = e.n(c).next {
			if e.n(c).flags&(flagHidden|flagExiting|flagRemoved) != 0 {
				continue
			}
			if e.namedKey(c) != nil {
				continue
			}
			if seen[uint64(c)] {
				return c
			}
			if f := first(c); f != 0 {
				return f
			}
		}
		return 0
	}
	record := func(id nodeID) {
		k := e.namedKey(id)
		if k == nil || e.nodes[id].flags&flagRemoved != 0 {
			return
		}
		at := id
		if !seen[uint64(at)] {
			if at = first(at); at == 0 {
				return
			}
		}
		if _, ok := keys[uint64(at)]; !ok || at == id {
			keys[uint64(at)] = k
		}
	}
	for id := range e.keys {
		record(id)
	}
	for vid, x := range e.ext {
		if x == nil || vid == 0 {
			continue
		}
		id := nodeID(vid)
		if e.nodes[id].flags&(flagVirtual|flagRemoved) != flagVirtual {
			continue
		}
		for c := e.nodes[id].first; c != 0; c = e.nodes[c].next {
			if len(e.keys) > 0 && e.keys[c] != nil {
				continue
			}
			record(c)
		}
	}
	return keys
}

// namedKey returns id's key as automation and the inspector show it, or
// nil for none and for one that names nothing outside the app: a pointer,
// as of rows keyed by their items, which is another in each run, and
// whose printed form is all of what it points to as that changes. Those
// that print themselves (fmt.Stringer) name what they do.
func (e *engine) namedKey(id nodeID) any {
	k := e.nodeKey(id)
	if k == nil {
		return nil
	}
	switch reflect.TypeOf(k).Kind() {
	case reflect.Pointer, reflect.Chan, reflect.UnsafePointer:
		if _, ok := k.(fmt.Stringer); !ok {
			return nil
		}
	}
	return k
}

// FramePending reports whether the content asked for a frame that has not
// come, as after input and while something changes. In a window none of
// which shows, whose surface may draw no frame until it shows, only a
// frame that waits to be built is pending, as is the next of something
// that moves, as an animation, which the window holds until it shows:
// once Settle built them, the window has settled, though no surface drew
// them.
func (a automated) FramePending() bool {
	h := a.h
	switch {
	case h.detached:
		return false
	case h.occluded():
		return h.e.asked || h.e.held
	}
	return h.e.asked || h.e.held || h.unshown || h.deferred
}

// Settle builds at once the frame the content waits to build, whose
// surface may draw none before the window shows: the view takes the input
// plugins/automation gave it, and the plugin reads and captures what the
// window shows now. In a window out of sight, what moves, as an
// animation, moves on to where the time puts it, as it would in frames
// the window drew. The surface presents the frame when it next draws.
func (a automated) Settle() {
	h := a.h
	if !h.detached && !h.e.inFrame && (h.e.asked || h.e.held) {
		h.e.held = false
		h.size()
		h.e.frame(h.now())
	}
}
