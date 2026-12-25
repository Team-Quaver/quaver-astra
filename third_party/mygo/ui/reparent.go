package ui

import (
	"slices"

	"github.com/egoist/mygo/internal/reactive"
)

// ReparentTo moves the element to the end of parent's children, keeping
// its node, state and bindings. It reports whether the element is there
// afterwards: a container that places its children itself, as a Toolbar,
// may refuse the move or choose where the element goes, and a move stays
// within the same lifetime boundary, such as a For row or a reactive
// Show branch. This check follows the element tree. A binding created
// in another scope (for example, by calling Children on an outside
// element from a Show branch) still ends with its original scope.
func (el Element) ReparentTo(parent Element) bool {
	return el.reparent(parent, 0)
}

// ReparentBefore moves the element into parent, before before, a live
// child of parent, subject to the same restrictions as ReparentTo.
func (el Element) ReparentBefore(parent, before Element) bool {
	if el.c != before.c {
		return false
	}
	bid := before.node()
	if bid == 0 {
		return false
	}
	return el.reparent(parent, bid)
}

// reparent moves el into parent before before, 0 for the end. It checks
// everything before changing the tree.
func (el Element) reparent(parent Element, before nodeID) bool {
	id, pid := el.node(), parent.node()
	if id == 0 || pid == 0 || id == pid || el.c != parent.c {
		return false
	}

	e := el.c.e
	if e.within(pid, id) {
		return false
	}
	n := e.n(id)
	old := n.parent
	if old == 0 || n.grp&groupBoundary != 0 || n.flags&flagExiting != 0 {
		return false
	}
	boundary := e.moveBoundary(old)
	if boundary == 0 || boundary != e.moveBoundary(pid) {
		return false
	}
	switch e.n(pid).kind {
	case kindText, kindRun:
		return false
	}
	switch e.n(id).kind {
	case kindRun, kindGroup:
		return false
	}
	if e.keepsChildren(old) || e.keepsChildren(pid) {
		return false
	}

	if before != 0 && (before == id || e.n(before).parent != pid || e.n(before).flags&flagExiting != 0) {
		return false
	}

	if old != pid {
		if h, ok := e.releaserAt(old); ok && !h.releaseChild(e, id, pid) {
			return false
		}
	}
	if h, ok := e.adopterAt(pid); ok {
		b, ok := h.adoptChild(e, id, old, before)
		if !ok {
			return false
		}
		before = b
	}
	if before != 0 && (before == id || e.n(before).parent != pid) {
		return false
	}

	if old == pid {
		if before == 0 && e.n(pid).last == id || before != 0 && e.n(id).next == before {
			return true
		}
	}

	oldText, oldRTL := e.textStyleOf(id), e.rtlAt(id)

	if old != pid {
		e.n(id).painted = false
	}
	e.unlink(id)
	e.insert(pid, id, before)
	e.moved++
	e.restyleMoved(id)
	rtlChanged := e.rtlAt(id) != oldRTL
	if rtlChanged || e.textStyleOf(id) != oldText {
		// It inherits another font, size, color or direction: its texts
		// shape and break again where they are.
		e.bumpTextStyle()
		e.markTree(id, dirtyText|dirtyLayout|dirtyPaint)
	} else {
		e.markTree(id, dirtyPaint)
	}

	// A container above either parent may place what is inside it, as a
	// toolbar its controls, so every container above both hears of it,
	// once.
	seen := map[nodeID]bool{}
	notify := func(p nodeID) {
		for ; p != 0; p = e.n(p).parent {
			if seen[p] {
				return
			}
			seen[p] = true
			if h, ok := e.movedAt(p); ok {
				h.movedChild(e, id, old, pid)
			}
		}
	}
	notify(old)
	notify(pid)
	if old != pid {
		e.syncLayers()
		e.movedInput(id)
	}
	if rtlChanged {
		e.notifyDir(e.redirectLayers(id, e.collectDirSigs(id, nil)))
	}
	return true
}

// movedInput follows the pointer and the keyboard once id, in another
// parent now, moved with what they are on.
func (e *engine) movedInput(id nodeID) {
	if e.within(e.hovered, id) {
		// The pointer may stay on it: the frame leaves what held it and
		// enters what holds it now (rehover).
		e.hoverLost = true
	}
	if e.within(e.pressed, id) && e.disabledIn(e.pressed, 0) {
		e.cancelPress(e.pointer)
	}
	if f := e.focused; e.within(f, id) {
		if e.disabledIn(f, 0) || !e.shown(f) || e.inert(f) || e.invisible(f) {
			// Where it is now, nothing takes the focus (setFocus).
			// Snapshot the old chain before setFocus so its ancestors
			// wake too (f already has its new parent) without giving
			// the destination FocusWithin along the way.
			var was []movingRef
			if e.wakeFocus != nil {
				was = slices.Clone(e.withinChain)
			}
			reactive.Batch(func() {
				e.setFocus(e.focusOutside(id), false)
				for _, r := range was {
					if e.alive(r.id, r.gen) && !e.within(e.focused, r.id) {
						e.wakeFocus(r.id, r.id)
					}
				}
			})
		} else {
			// The focused control stays focused. Only its ancestors changed.
			was := e.withinChain
			e.moveWithin(f)
			if e.wakeFocus != nil {
				// Both parents may already have held the focus (moving a
				// button up one level). Wake only ancestors that gained or
				// lost it, after the styles and container state are current.
				now := e.withinChain
				reactive.Batch(func() {
					for _, r := range was {
						if !hoverHas(now, r) && e.alive(r.id, r.gen) {
							e.wakeFocus(r.id, r.id)
						}
					}
					for _, r := range now {
						if !hoverHas(was, r) {
							e.wakeFocus(r.id, r.id)
						}
					}
				})
			}
		}
	}
}

func (e *engine) invisible(id nodeID) bool {
	for ; id != 0; id = e.n(id).parent {
		if e.style(id).Invisible {
			return true
		}
	}
	return false
}

// childReleaser is a container that may refuse to let a child go. It
// answers before the move and changes nothing: what a move costs it it
// does in movedChild.
type childReleaser interface {
	releaseChild(e *engine, child, to nodeID) bool
}

// childAdopter is a container that may refuse a child, or choose where it
// goes, before the move.
type childAdopter interface {
	adoptChild(e *engine, child, from, before nodeID) (nodeID, bool)
}

// childMoved is a container told of a move of a child, or of anything
// below it, once it happened.
type childMoved interface {
	movedChild(e *engine, child, from, to nodeID)
}

func (e *engine) releaserAt(id nodeID) (childReleaser, bool) {
	if id == 0 {
		return nil, false
	}
	if x := e.ext[id]; x != nil {
		h, ok := x.widget.(childReleaser)
		return h, ok
	}
	return nil, false
}

func (e *engine) adopterAt(id nodeID) (childAdopter, bool) {
	if id == 0 {
		return nil, false
	}
	if x := e.ext[id]; x != nil {
		h, ok := x.widget.(childAdopter)
		return h, ok
	}
	return nil, false
}

func (e *engine) keepsChildren(id nodeID) bool {
	// A static Show is transparent to the container placing its children.
	for id != 0 && e.n(id).kind == kindGroup {
		id = e.n(id).parent
	}
	return id != 0 && e.n(id).grp&groupManaged != 0
}

func (e *engine) movedAt(id nodeID) (childMoved, bool) {
	if id == 0 {
		return nil, false
	}
	if x := e.ext[id]; x != nil {
		h, ok := x.widget.(childMoved)
		return h, ok
	}
	return nil, false
}

// restyleMoved gives what moved the style it inherits where it is now:
// the sides that swap with the direction, and the widgets' metrics of the
// theme's Spacing (composeStyle).
func (e *engine) restyleMoved(id nodeID) {
	if !e.styles.logical && !e.themed {
		return
	}
	e.eachIn(id, func(n nodeID) {
		if e.n(n).flags&flagExiting != 0 {
			// Leaving: it shows its Exit's style.
			return
		}
		if e.themed && e.n(n).base != 0 {
			e.setStyle(n, e.composeStyle(n))
		}
		if e.styles.logical {
			e.restyle(n)
		}
	})
}

// moveBoundary finds the nearest lifetime boundary, managed container
// or root. Walk from the parent so a whole Form can move but a wrapper
// around its fields cannot carry them out. Check for Exit all the way up.
func (e *engine) moveBoundary(id nodeID) nodeID {
	var boundary nodeID
	for ; id != 0; id = e.n(id).parent {
		n := e.n(id)
		if n.flags&(flagExiting|flagRemoved) != 0 {
			return 0
		}
		if boundary == 0 && (n.grp&(groupBoundary|groupManaged) != 0 || n.parent == 0) {
			boundary = id
		}
	}
	return boundary
}
