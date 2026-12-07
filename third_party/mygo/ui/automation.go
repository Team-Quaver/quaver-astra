//go:build !mygo_noinspector

package ui

import (
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
)

// automate hands the window's content to plugins/automation, when the app
// links it and MYGO_AUTOMATION asks for it (surface.Automate). Production
// builds leave it out, as they do the inspector.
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
			if x := e.ext[c]; x != nil && x.key != nil {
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
	for id, x := range e.ext {
		if x == nil || x.key == nil || e.nodes[id].flags&flagRemoved != 0 {
			continue
		}
		at := nodeID(id)
		if !seen[uint64(at)] {
			if at = first(at); at == 0 {
				continue
			}
		}
		if _, ok := keys[uint64(at)]; !ok || at == nodeID(id) {
			keys[uint64(at)] = x.key
		}
	}
	return keys
}

// FramePending reports whether the content asked for a frame that has not
// come, as after input and while something changes. In a window none of
// which shows, whose surface may draw no frame until it shows, only a
// frame that waits to be built is pending: once Settle built it, the
// window has settled, though no surface drew it.
func (a automated) FramePending() bool {
	h := a.h
	switch {
	case h.detached:
		return false
	case h.occluded():
		return h.e.asked
	}
	return h.e.asked || h.unshown || h.deferred
}

// Settle builds at once the frame the content waits to build, whose
// surface may draw none before the window shows: the view takes the input
// plugins/automation gave it, and the plugin reads and captures what the
// window shows now. The surface presents the frame when it next draws.
func (a automated) Settle() {
	h := a.h
	if !h.detached && !h.e.inFrame && h.e.asked {
		h.size()
		h.e.frame(time.Now())
	}
}
