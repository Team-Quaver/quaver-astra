package ui

import (
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// The links of a RichText are reached as Links are: Tab and Shift+Tab
// stop at each, which shows the focus ring around its words, and Enter
// or Space opens it; assistive technology reads each as a link inside
// the text, and presses or focuses it.

// linkNodeID marks the IDs of the nodes standing for the links of a
// RichText in the tree of assistive technology: the text's node, and the
// link's run above it.
const linkNodeID = 1 << 61

// spanLinkAction does what assistive technology asks of a link of a
// RichText, set as a RichText first has links: apps without them link
// none of it.
var spanLinkAction func(e *engine, ev platform.SurfaceEvent)

// isLink reports whether run k is a link: its element runs something
// when clicked, as a Link.
func (tn *textNode) isLink(k int) bool {
	if k < 0 || k >= len(tn.runs) || tn.runs[k] == 0 {
		return false
	}
	x := tn.e.ext[tn.runs[k]]
	return x != nil && x.onClick != nil && !tn.runDisabled(k)
}

// runDisabled reports whether run k, or a group around it in the text,
// is disabled: it takes no click, and no focus.
func (tn *textNode) runDisabled(k int) bool {
	return tn.e.disabledIn(tn.runs[k], tn.id)
}

// active reports whether the pointer interacts with run k: a link, or a
// run with a tooltip or a context menu of its own.
func (tn *textNode) active(k int) bool {
	if k < 0 || k >= len(tn.runs) || tn.runs[k] == 0 {
		return false
	}
	x := tn.e.ext[tn.runs[k]]
	return x != nil && (x.onClick != nil || x.desc != "" || x.run != nil && x.run.menu != nil || tn.e.n(tn.runs[k]).flags&flagTip != 0)
}

// nextLink returns the link after run k, or before it (back), -1 for
// none.
func (tn *textNode) nextLink(k int, back bool) int {
	step := 1
	if back {
		step = -1
	}
	for k += step; k >= 0 && k < len(tn.spans); k += step {
		if tn.isLink(k) {
			return k
		}
	}
	return -1
}

// takeLinks has the text's links take the keyboard and assistive
// technology's requests, as setSpans finds it has links.
func (tn *textNode) takeLinks() {
	e := tn.e
	e.n(tn.id).flags |= flagFocusable
	x := e.x(tn.id)
	if x.onKey == nil {
		x.onKey = tn.key
	}
	x.onTabIn = func(back bool) {
		if back {
			tn.focusLink(tn.nextLink(len(tn.spans), true))
		} else {
			tn.focusLink(tn.nextLink(-1, false))
		}
	}
	x.accessIn = tn.accessLinks
	spanLinkAction = linkAction
	// Beside its links, a text that selects nothing takes no press: it
	// goes to what holds the text, as a row the text names a link in.
	if in := e.inputOf(tn.id); in.hit == nil {
		in.hit = tn.takes
	}
}

// takes reports whether the text takes the pointer at (x, y), in the window,
// in its box r: over a link or a run with a tooltip, or anywhere when it
// selects.
func (tn *textNode) takes(x, y float32, r Rect) bool {
	if tn.selectable || !tn.unselectable && tn.e.selScopeAround(tn.id) != nil {
		return true
	}
	return tn.linkAt(x-r.X, y-r.Y) >= 0
}

// focusLink puts the keyboard's focus on link k of the text.
func (tn *textNode) focusLink(k int) {
	if k != tn.fl {
		tn.fl = k
		tn.e.mark(tn.id, dirtyPaint|dirtyAccess)
		if tn.tips && tn.e.tips != nil {
			tn.e.tips.update()
		}
		if tn.e.cards != nil {
			tn.e.cards.moved()
		}
	}
}

// linkKey moves the focus from link to link with Tab, and opens the
// link with the focus with Enter or Space.
func (tn *textNode) linkKey(k KeyEvent) bool {
	if tn.fl < 0 || tn.fl >= len(tn.spans) {
		return false
	}
	switch {
	case k.Key == KeyTab && k.Mods&^Shift == 0:
		next := tn.nextLink(tn.fl, k.Mods&Shift != 0)
		if next < 0 {
			return false // on to the element after the text
		}
		tn.focusLink(next)
		tn.e.focusVisible = true
		return true
	case (k.Key == KeyEnter || k.Key == KeySpace) && k.Mods == 0:
		tn.open(tn.fl)
		return true
	}
	return false
}

// open activates link k: runs the OnClick of its element.
func (tn *textNode) open(k int) {
	if !tn.isLink(k) {
		return
	}
	if fn := tn.e.ext[tn.runs[k]].onClick; fn != nil {
		fn()
	}
}

// ownRing reports whether the text paints the focus ring itself: around
// the words of the link with the focus.
func (tn *textNode) ownRing() bool { return tn.links }

// paintRing rings the words of the link with the focus, on each line
// they take, while the keyboard gave it.
func (tn *textNode) paintRing(p *Painter, x, y float32) {
	e := tn.e
	if !tn.links || e.focused != tn.id || !e.focusVisible || tn.fl < 0 || tn.fl >= len(tn.spans) || tn.skips(tn.fl) {
		return
	}
	l, _, _ := tn.layout()
	start := 0
	if tn.fl > 0 {
		start = tn.ends[tn.fl-1]
	}
	const w, off = 2, 1
	for _, r := range l.Selection(start, tn.ends[tn.fl]) {
		p.fill(Rect{x + r.X - off - w, y + r.Y - off - w, r.W + 2*(off+w), r.H + 2*(off+w)}, 3, style.Transparent, w, e.theme.Focus)
	}
}

// accessLinks tells assistive technology of the text's links, under the
// text's node at parent.
func (tn *textNode) accessLinks(t *platform.AccessTree, parent int) {
	e := tn.e
	if parent < 0 || !tn.links {
		return
	}
	lay, l, top := tn.layout()
	box := e.absRect(tn.id)
	start := 0
	for k, sp := range tn.spans {
		end := tn.ends[k]
		if !tn.isLink(k) {
			start = end
			continue
		}
		b := tn.shownLinkBox(k, linkBox(lay, box, l, top, start, end, false))
		id := linkNodeID | uint64(k)<<32 | uint64(tn.id)
		label, value := sp.Text, ""
		if x := e.ext[tn.runs[k]]; x != nil {
			if x.label != "" {
				label = x.label
			}
			value = x.value
		}
		an := platform.AccessNode{ID: id, Parent: parent, Role: platform.RoleLink, Label: label, Value: value,
			Bounds: rectF(b), States: platform.AccessFocusable, Actions: platform.ActionFocus | platform.ActionPress | platform.ActionScrollIntoView}
		if x := e.ext[tn.runs[k]]; x != nil && x.desc != "" {
			// What its tip says describes it.
			an.Description = x.desc
		}
		t.Nodes = append(t.Nodes, an)
		if e.focused == tn.id && tn.fl == k {
			t.Focus = id
		}
		start = end
	}
}

// linkAction focuses or opens the link of a RichText that assistive
// technology names.
func linkAction(e *engine, ev platform.SurfaceEvent) {
	id, k := nodeID(uint32(ev.ID)), int(ev.ID>>32&0xfffffff)
	if int(id) >= len(e.nodes) || id == 0 || e.n(id).flags&(flagRemoved|flagDisabled) != 0 {
		return
	}
	tn, ok := e.ext[id].widgetOf().(*textNode)
	if !ok || k >= len(tn.spans) || !tn.isLink(k) {
		return
	}
	switch ev.Action {
	case platform.AccessFocus:
		e.setFocus(id, true)
		tn.focusLink(k)
		e.reveal(id)
	case platform.AccessScrollIntoView:
		e.reveal(id)
	default:
		e.setFocus(id, true)
		tn.focusLink(k)
		e.handle(func() { tn.open(k) })
	}
}

// shownLinkBox returns b, the box of run k's words where the layout put
// them, where the poses of the run and of the text show it.
func (tn *textNode) shownLinkBox(k int, b Rect) Rect {
	id := tn.id
	if k < len(tn.runs) && tn.runs[k] != 0 {
		id = tn.runs[k] // its own pose, and those around it
	}
	return tn.e.posedRect(id, b)
}

// linkBox returns the box of the runes from start to end of lay, in the
// window, the text's box at box and its layout l, top in it: around all
// of its lines, or its first line's alone with first.
func linkBox(lay *text.Layout, box Rect, l, top float32, start, end int, first bool) Rect {
	var b Rect
	for i, q := range lay.Selection(start, end) {
		r := Rect{box.X + l + q.X, box.Y + top + q.Y, q.W, q.H}
		if i == 0 {
			b = r
			if first {
				break
			}
		} else {
			x0, y0 := min(b.X, r.X), min(b.Y, r.Y)
			b = Rect{x0, y0, max(b.X+b.W, r.X+r.W) - x0, max(b.Y+b.H, r.Y+r.H) - y0}
		}
	}
	return b
}
