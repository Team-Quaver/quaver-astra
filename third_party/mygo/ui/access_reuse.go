package ui

import (
	"fmt"
	"os"
	"slices"

	"github.com/egoist/mygo/internal/platform"
)

// The tree assistive technology reads is the window's, made after each
// frame that changed what it reads; most of it is the last one's, as
// typing into a field changes the field's node alone. The walk making it
// takes each subtree nothing changed in, as it was told last, rather
// than describe its nodes again: a node marked anything (markAccess, as
// mark has it while the window is read) and the nodes holding it are
// walked, and so is a subtree entered otherwise than last time (disabled,
// in a scroll container or a text, under another clip), showing
// elsewhere (its root's box), holding the focus, under a node whose role
// changed (cells read their table's), or holding a node whose node reads
// more than its own state (volatile in accessTreeIn's walk). A tree whose
// focus, modal layer, layers, size or zoom changed is made whole.
//
// MYGO_CHECK_ACCESS=1 has each tree told made whole too, and compared:
// a tree made so that differs panics (checkAccess).

// accessRange is where a node's subtree was in the tree the walk made
// last, and how the walk entered it.
type accessRange struct {
	start, end int32
	gen, walk  uint32
	entry      uint8
	// ok says it can be taken as it was: it is no group, and nothing in
	// it is volatile.
	ok        bool
	box, clip Rect
}

// accessKey is what the whole tree depends on beside its nodes.
type accessKey struct {
	focused       nodeID
	modal, layers int
	w, h          float32
	zoomed        bool
}

// accessEntry packs how the walk enters a node: unavailable, disabled, in
// a scroll container, in a text.
func accessEntry(off, gone, scrolled, inText bool) uint8 {
	var b uint8
	for i, f := range [4]bool{off, gone, scrolled, inText} {
		if f {
			b |= 1 << i
		}
	}
	return b
}

// startAccessReuse starts a walk making a tree to tell, and reports
// whether it may take subtrees from the tree told last.
func (e *engine) startAccessReuse() bool {
	key := accessKey{e.focused, e.topModal(), len(e.layers), e.width, e.height, e.zoomed()}
	ok := e.accessTold != nil && key == e.accessKey && !key.zoomed && len(e.accessDerivedTold) == len(e.accessTold.Nodes) && !checkAccessWhole
	e.accessKey = key
	e.accessWalks++
	if n := len(e.nodes); len(e.accessRanges) < n {
		e.accessRanges = append(e.accessRanges, make([]accessRange, n-len(e.accessRanges))...)
	}
	return ok
}

// recordAccess notes where id's subtree is in the tree being made, from
// start to end, and how the walk entered it.
func (e *engine) recordAccess(id nodeID, n *node, start, end int, entry uint8, clip Rect, volatile bool) {
	if int(id) >= len(e.accessRanges) {
		e.accessRanges = append(e.accessRanges, make([]accessRange, len(e.nodes)-len(e.accessRanges))...)
	}
	e.accessRanges[id] = accessRange{start: int32(start), end: int32(end), gen: n.gen, walk: e.accessWalks, entry: entry,
		ok: n.kind != kindGroup && !volatile, box: e.shownBox(id), clip: clip}
}

// accessReuse appends id's subtree as the tree told last has it, under
// the node at parent, if nothing of it changed, and reports whether it
// did.
func (e *engine) accessReuse(t *platform.AccessTree, id nodeID, n *node, parent int, entry uint8, clip Rect) bool {
	if n.kind == kindGroup || n.dirty&(dirtyAccess|dirtyAccess<<16) != 0 || int(id) >= len(e.accessRanges) {
		return false
	}
	r := &e.accessRanges[id]
	told := e.accessTold
	if !r.ok || r.walk != e.accessWalks-1 || r.gen != n.gen || r.entry != entry || r.clip != clip ||
		int(r.end) > len(told.Nodes) || r.box != e.shownBox(id) || e.focused != 0 && e.within(e.focused, id) {
		return false
	}
	at := len(t.Nodes)
	delta := int32(at) - r.start
	t.Nodes = append(t.Nodes, told.Nodes[r.start:r.end]...)
	e.accessDerivedNew = append(e.accessDerivedNew, e.accessDerivedTold[r.start:r.end]...)
	for k := at; k < len(t.Nodes); k++ {
		if an := &t.Nodes[k]; an.Parent >= int(r.start) {
			an.Parent += int(delta)
		} else {
			an.Parent = parent
		}
	}
	e.shiftAccess(id, delta)
	return true
}

// shiftAccess moves where the subtrees of id and the nodes inside it are
// in the tree being made by delta: taken as they were, they are where
// they were in the last, moved along.
func (e *engine) shiftAccess(id nodeID, delta int32) {
	if int(id) < len(e.accessRanges) {
		if r := &e.accessRanges[id]; r.walk == e.accessWalks-1 && r.gen == e.n(id).gen {
			r.start += delta
			r.end += delta
			r.walk = e.accessWalks
		}
	}
	for c := e.n(id).first; c != 0; c = e.n(c).next {
		e.shiftAccess(c, delta)
	}
}

// accessRoleWas reports whether id's node in the tree told last had role.
func (e *engine) accessRoleWas(id nodeID, role platform.AccessRole) bool {
	if int(id) >= len(e.accessRanges) || e.accessTold == nil {
		return false
	}
	r := &e.accessRanges[id]
	if r.walk != e.accessWalks-1 || r.gen != e.n(id).gen || int(r.start) >= len(e.accessTold.Nodes) {
		return false
	}
	an := &e.accessTold.Nodes[r.start]
	return an.ID == uint64(id) && an.Role == role
}

// checkAccess, with MYGO_CHECK_ACCESS=1, has each tree told made whole too
// and compared with the one taking from the last: one that differs
// panics. Testers then have their windows read from the start.
// checkAccessWhole, with MYGO_CHECK_ACCESS=whole, makes every tree whole.
var (
	checkAccess      = os.Getenv("MYGO_CHECK_ACCESS") == "1"
	checkAccessWhole = os.Getenv("MYGO_CHECK_ACCESS") == "whole"
)

// checkAccessTree panics unless t, made taking from the last tree, is the
// tree made whole.
func (e *engine) checkAccessTree(t *platform.AccessTree) {
	whole := new(platform.AccessTree)
	e.accessTreeIn(whole, false)
	if t.Focus == whole.Focus && t.Selected == whole.Selected && slices.Equal(t.Announcements, whole.Announcements) &&
		slices.Equal(t.Alerts, whole.Alerts) && len(t.Nodes) == len(whole.Nodes) &&
		slices.EqualFunc(t.Nodes, whole.Nodes, func(a, b platform.AccessNode) bool { return sameAccessNode(&a, &b) }) {
		return
	}
	i := 0
	for i < min(len(t.Nodes), len(whole.Nodes)) && sameAccessNode(&t.Nodes[i], &whole.Nodes[i]) {
		i++
	}
	var got, want any
	if i < len(t.Nodes) {
		got = t.Nodes[i]
	}
	if i < len(whole.Nodes) {
		want = whole.Nodes[i]
	}
	panic(fmt.Sprintf("MYGO_CHECK_ACCESS: (focus %d, %d; announced %q, %q) the tree taken from the last (%d nodes) differs from it made whole (%d) at node %d:\n%+v\nwant\n%+v", t.Focus, whole.Focus, t.Announcements, whole.Announcements, len(t.Nodes), len(whole.Nodes), i, got, want))
}
