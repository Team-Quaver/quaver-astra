package ui

// Groups: an element made a group (Element.Group) lends its states to the
// elements inside it, which show their GroupHover, GroupPressed and
// GroupFocusWithin styles while it is hovered, pressed or holds the focus,
// as Tailwind's group-hover: a row's actions shown as the row is hovered,
// resolved by the engine as the element's own states are, with no
// binding.
//
// Each group keeps the list of its dependents: the elements whose style
// has group styles and whose nearest group it is. They join it as they are
// styled or moved into it and leave it as they are styled without group
// styles, moved out or removed, so that a change of the group's states
// restyles them alone, with no walk of the tree. The code is linked only
// by apps that call Group: the engine reaches it through groupFollower.

// groupFollower is what the engine tells the groups of a window
// (groupTracker), set by the first Element.Group.
type groupFollower interface {
	// restyled tells that id's style changed, before it is resolved: it
	// joins its group's dependents or leaves them.
	restyled(e *engine, id nodeID)
	// changed tells that id's own states went from was to now.
	changed(e *engine, id nodeID, was, now uint8)
	// moved tells that id was linked into a parent: it and what is in it
	// may be in another group.
	moved(e *engine, id nodeID)
	// retired tells that id leaves the window.
	retired(e *engine, id nodeID)
}

// groupTracker follows the groups of a window and their dependents.
type groupTracker struct {
	// recs are the groups, by their nodes.
	recs map[nodeID]*groupRec
	// of is where each dependent is, by its node: its group, and its
	// place in the group's deps. Only nodes with groupDep have one.
	of []depSlot
	// down are the nodes pressed (statePressed: a pointer's press, Space
	// held), and pressedIn the groups with one of them inside them.
	down, pressedIn []nodeID
}

// groupRec is a group: the states it lends, and its dependents.
type groupRec struct {
	on   uint8 // groupHover and the others
	deps []nodeID
}

// depSlot is where a dependent is.
type depSlot struct {
	group nodeID
	at    int32
}

// Group makes the element a group: the elements inside it show their
// GroupHover, GroupPressed and GroupFocusWithin styles while it is
// hovered (the pointer over it or over what is inside it), pressed (it
// or what is inside it, by the pointer or by Space) or holds the focus
// inside it, as Tailwind's group. An element follows the nearest group
// around it, not one further out, so that groups nest: a card's buttons
// follow the card, a row's within it the row.
//
//	var actions = s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)))
//
//	ui.Row().Group().Children(func() {
//		ui.Text(name).Style(s.Grow(1))
//		ui.Button("Delete").Style(actions)
//	})
//
// A group follows the pointer over all its box, as an element with a
// Hover style does. Changing its states restyles only the elements that
// show them, and runs no binding.
func (el Element) Group() Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	n := e.n(id)
	if n.grp&groupIs != 0 {
		return el
	}
	t, _ := e.groups.(*groupTracker)
	if t == nil {
		t = &groupTracker{recs: map[nodeID]*groupRec{}}
		e.groups = t
	}
	n.grp |= groupIs
	n.flags |= flagHovers
	t.recs[id] = &groupRec{on: t.lent(e, id)}
	// What was made in it already, and followed a group further out or
	// none, follows it now.
	for c := n.first; c != 0; c = e.n(c).next {
		t.moved(e, c)
	}
	return el
}

// lent returns the states group id lends as they are now.
func (t *groupTracker) lent(e *engine, id nodeID) uint8 {
	var on uint8
	st := e.n(id).state
	if st&stateHover != 0 {
		on |= groupHover
	}
	if st&stateFocusWithin != 0 {
		on |= groupFocusWithin
	}
	for _, d := range t.down {
		if e.within(d, id) {
			on |= groupPressed
			break
		}
	}
	return on
}

// groupAround returns the nearest group around id, 0 for none.
func (e *engine) groupAround(id nodeID) nodeID {
	for a := e.n(id).parent; a != 0; a = e.n(a).parent {
		if e.n(a).grp&groupIs != 0 {
			return a
		}
	}
	return 0
}

// join puts id among the dependents of the group it follows now, if its
// style has group styles, taking it from those of the group it followed,
// and reports whether its group's states changed.
func (t *groupTracker) join(e *engine, id nodeID) bool {
	n := e.n(id)
	var g nodeID
	if n.flags&flagRemoved == 0 && e.styles.get(n.style).groupStyled() {
		g = e.groupAround(id)
	}
	var cur nodeID
	if n.grp&groupDep != 0 {
		cur = t.of[id].group
	}
	if g == cur {
		return false
	}
	was := n.grp & groupStates
	if cur != 0 {
		t.leave(e, id)
	}
	rec := t.recs[g]
	if rec == nil {
		return was != 0
	}
	if int(id) >= len(t.of) {
		t.of = append(t.of, make([]depSlot, int(id)+1-len(t.of))...)
	}
	t.of[id] = depSlot{g, int32(len(rec.deps))}
	rec.deps = append(rec.deps, id)
	n.grp |= groupDep | rec.on
	return rec.on != was
}

// leave takes dependent id from its group's list, and its group's states
// from it.
func (t *groupTracker) leave(e *engine, id nodeID) {
	n := e.n(id)
	slot := t.of[id]
	n.grp &^= groupDep | groupStates
	t.of[id] = depSlot{}
	rec := t.recs[slot.group]
	if rec == nil {
		return
	}
	last := len(rec.deps) - 1
	if int(slot.at) <= last && rec.deps[slot.at] == id {
		moved := rec.deps[last]
		rec.deps[slot.at] = moved
		t.of[moved].at = slot.at
		rec.deps = rec.deps[:last]
	}
}

func (t *groupTracker) restyled(e *engine, id nodeID) { t.join(e, id) }

func (t *groupTracker) moved(e *engine, id nodeID) {
	n := e.n(id)
	if n.first == 0 && n.grp&groupDep == 0 && n.style == 0 {
		return // new, with nothing in it yet
	}
	if t.join(e, id) {
		e.restyle(id)
	}
	if n.grp&groupIs != 0 {
		// What is inside follows it, wherever it is.
		return
	}
	for c := n.first; c != 0; c = e.n(c).next {
		t.moved(e, c)
	}
}

func (t *groupTracker) retired(e *engine, id nodeID) {
	n := e.n(id)
	if n.grp&groupDep != 0 {
		t.leave(e, id)
	}
	if n.grp&groupIs != 0 {
		if rec := t.recs[id]; rec != nil {
			// Its dependents left it already, as they are inside it, unless
			// one moved out unseen: they follow no group now.
			for _, d := range rec.deps {
				e.n(d).grp &^= groupDep | groupStates
				t.of[d] = depSlot{}
			}
		}
		delete(t.recs, id)
		n.grp &^= groupIs
	}
	for i, d := range t.down {
		if d == id {
			t.down = append(t.down[:i], t.down[i+1:]...)
			t.press(e)
			break
		}
	}
}

func (t *groupTracker) changed(e *engine, id nodeID, was, now uint8) {
	d := was ^ now
	if d&statePressed != 0 {
		if now&statePressed != 0 {
			t.down = append(t.down, id)
		} else if i := indexNode(t.down, id); i >= 0 {
			t.down = append(t.down[:i], t.down[i+1:]...)
		}
		t.press(e)
	}
	if d&(stateHover|stateFocusWithin) != 0 && e.n(id).grp&groupIs != 0 {
		rec := t.recs[id]
		on := rec.on &^ (groupHover | groupFocusWithin)
		if now&stateHover != 0 {
			on |= groupHover
		}
		if now&stateFocusWithin != 0 {
			on |= groupFocusWithin
		}
		t.lend(e, rec, on)
	}
}

// press moves groupPressed to the groups with a node pressed inside them.
func (t *groupTracker) press(e *engine) {
	var in [8]nodeID
	next := in[:0]
	for _, d := range t.down {
		for a := d; a != 0; a = e.n(a).parent {
			if e.n(a).grp&groupIs != 0 && indexNode(next, a) < 0 {
				next = append(next, a)
			}
		}
	}
	for _, g := range t.pressedIn {
		if rec := t.recs[g]; rec != nil && indexNode(next, g) < 0 {
			t.lend(e, rec, rec.on&^groupPressed)
		}
	}
	for _, g := range next {
		if rec := t.recs[g]; rec != nil && indexNode(t.pressedIn, g) < 0 {
			t.lend(e, rec, rec.on|groupPressed)
		}
	}
	t.pressedIn = append(t.pressedIn[:0], next...)
}

// lend sets the states a group lends to on, restyling its dependents.
func (t *groupTracker) lend(e *engine, rec *groupRec, on uint8) {
	if rec.on == on {
		return
	}
	rec.on = on
	for _, d := range rec.deps {
		n := e.n(d)
		if n.grp&groupStates != on {
			n.grp = n.grp&^groupStates | on
			e.restyle(d)
		}
	}
}

// indexNode returns where id is in ids, -1 if not.
func indexNode(ids []nodeID, id nodeID) int {
	for i, x := range ids {
		if x == id {
			return i
		}
	}
	return -1
}
