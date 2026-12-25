package editor

import (
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// elemKey names an element of the app's in the text: a block by its Key,
// or its id without one, or a replacement by where it starts.
type elemKey struct {
	block bool
	id    int
	key   any
}

// elemNode is an element of the app's the editor placed: made as it came
// into view, its Content run once, and removed as it leaves it. What
// Content made with bindings is owner's, which goes with it, as a List
// row's does (#3046).
type elemNode struct {
	el    ui.Element
	owner *reactive.Owner
	pass  int
	// box is where place last put it.
	box ui.Rect
}

// place puts the element at (x, y) in what holds it, w×h.
func (n *elemNode) place(x, y, w, h float32) {
	n.box = ui.Rect{X: x, Y: y, W: w, H: h}
	n.el.Place(x, y, w, h)
}

// newElemNode makes an element with mk in an owner of its own under
// parent, the owner the view was made in: what it makes goes with the
// element (drop), or with the view.
func newElemNode(parent *reactive.Owner, mk func() ui.Element) *elemNode {
	n := &elemNode{}
	run := func() { n.owner = reactive.NewOwner() }
	if parent != nil {
		parent.Run(run)
	} else {
		run()
	}
	n.owner.Run(func() { n.el = mk() })
	return n
}

// drop removes the element, and disposes what its content made.
func (n *elemNode) drop() {
	n.el.Remove()
	n.owner.Dispose()
}

// placeElements places the elements of the replacements and the blocks
// in view, making those coming into view and removing those leaving it,
// and measures the blocks, whose heights the lines around them follow.
func (ed *editor) placeElements(w, h float32) {
	v := &ed.view
	if ed.elems == nil {
		ed.elems = map[elemKey]*elemNode{}
	}
	if v.contents > 0 || len(v.blocks) > 0 {
		y0, y1 := ed.scrollY, ed.scrollY+float64(h)
		if ed.o.fitContent {
			y0, y1 = ed.shownY[0], ed.shownY[1]
		}
		var placed []placed
		placed = ed.placeReplacements(y0, y1, placed)
		placed = ed.placeBlocks(y0, y1, placed)
		remeasure := false
		for _, p := range placed {
			if p.block {
				if p.blockIndex >= len(v.blocks) {
					continue
				}
				b := &v.blocks[p.blockIndex]
				ek := elemKey{block: true, id: b.id}
				if b.keyed() {
					// The Key names the element wherever SetBlocks moves
					// the block.
					ek = elemKey{block: true, key: b.Key}
				}
				n := ed.elem(ek, b.Label, b.Interactive, func(e ui.Element) { b.Content(e, b.Block) })
				x := ed.textX - ed.gutterW
				_, bh := n.el.MeasureWithin(p.rect.W, 1e30)
				if bh > 0 && b.rowHeight(v.lineHeight) != bh {
					b.height, b.measured = bh, true
					v.blocksStale = true
					remeasure = true
				}
				n.el.Place(ed.gutterW+x, p.rect.Y, p.rect.W, max(bh, p.rect.H))
				continue
			}
			r, ok := v.replacementAt(p.start)
			if !ok || r.Content == nil {
				continue
			}
			n := ed.elem(elemKey{block: false, id: r.Start}, r.Label, r.Interactive, func(e ui.Element) { r.Content(e, r) })
			n.el.Place(ed.textX+p.rect.X-ed.scrollX, float32(float64(p.rect.Y)-ed.scrollY), p.rect.W, p.rect.H)
		}
		if remeasure {
			// The lines around the blocks measured move: placed again.
			ed.update()
		}
	}
	for k, n := range ed.elems {
		if n.pass != ed.pass {
			n.drop()
			delete(ed.elems, k)
		}
	}
}

// elem returns the element of k, made with content if it is not.
func (ed *editor) elem(k elemKey, label string, interactive bool, content func(e ui.Element)) *elemNode {
	n := ed.elems[k]
	if n == nil {
		n = newElemNode(ed.owner, func() (el ui.Element) {
			ed.elemBox.Children(func() {
				el = ui.Box()
				ed.describeElement(el, label, interactive)
				el.Children(func() { content(el) })
			})
			return el
		})
		ed.elems[k] = n
	}
	n.pass = ed.pass
	return n
}

// describeElement gives an element of the app's over the text its role
// and name, and the default cursor when it is interactive.
func (ed *editor) describeElement(e ui.Element, label string, interactive bool) {
	if label != "" {
		// A picture of what the text says, or what holds the controls
		// that act on it; Content can say otherwise.
		role := ui.RoleImage
		if interactive {
			role = ui.RoleGroup
		}
		e.Role(role).Label(label)
	}
	if interactive {
		e.Style(style.Cursor(style.CursorDefault))
	}
}

// dropElems removes the elements of the blocks, or the replacements, for
// those set anew to make theirs with their Content.
func (ed *editor) dropElems(blocks bool) {
	for k, n := range ed.elems {
		if k.block == blocks {
			n.drop()
			delete(ed.elems, k)
		}
	}
}

// dropBlockElems removes the elements of the blocks, for those set anew
// to make theirs with their Content, but those of the keyed blocks still
// shown, which keep theirs.
func (ed *editor) dropBlockElems() {
	if len(ed.elems) == 0 {
		return
	}
	v := &ed.view
	live := v.blockKeysOf(v.blocks)
	for k, n := range ed.elems {
		if !k.block {
			continue
		}
		if k.key != nil {
			if _, ok := live[k.key]; ok {
				continue
			}
		}
		n.drop()
		delete(ed.elems, k)
	}
}
