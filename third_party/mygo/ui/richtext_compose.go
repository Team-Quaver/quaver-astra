package ui

import (
	"strings"
)

// A RichText is made of the elements inside it (RichText). A Text, Textf,
// Link or Spans made there is a run (kindRun): a hidden node keeping its
// text, its style and its handlers, following its signals as any
// element, whose words its paragraph lays out and paints. compose makes
// the paragraph's spans from its runs as it lays out, after any of them
// changed (runChanged), and each other element takes an object
// replacement character of its text, which the inliner (inline.go) sizes
// and places the element at.
//
// The code is reached through RichText, which sets engine.inline, so
// that apps without one link none of it.

// runExt is what a run holds besides its text: its spans, for a Spans,
// whether it is a RichText inside another (nest), whose runs go in that
// paragraph, and whether the app hid it (Element.Hidden).
type runExt struct {
	// list is a Spans' runs.
	list  []Span
	spans bool
	nest  bool
	off   bool
	// menu opens its context menu (Element.ContextMenu) at p, or for the
	// keys, and reports whether it has items: a func, so that the type
	// of every element's side table does not link menus.
	menu func(p Point, keys bool) bool
}

func (x *nodeExt) runOf() *runExt {
	if x.more.run == nil {
		x.moreOf().run = &runExt{}
	}
	return x.more.run
}

// paraOf returns the RichText that elements made into p go in, through
// the groups (Show, For, Dynamic) and the RichTexts inside it between, 0
// for none.
func (e *engine) paraOf(p nodeID) nodeID {
	for ; p != 0; p = e.n(p).parent {
		switch n := e.n(p); n.kind {
		case kindGroup:
			continue
		case kindRun:
			if x := e.ext[p]; x != nil && x.more.run != nil && x.more.run.nest {
				continue
			}
		case kindText:
			if x := e.ext[p]; x != nil {
				if tn, ok := x.widget.(*textNode); ok && tn.composed {
					return p
				}
			}
		}
		return 0
	}
	return 0
}

func (ic inlineCode) runChanged(id nodeID) {
	e := ic.e
	if p := e.paraOf(e.n(id).parent); p != 0 {
		e.textNode(p).stale = true
		e.mark(p, dirtyText|dirtyLayout|dirtyPaint|dirtyAccess)
	}
}

func (ic inlineCode) moved(parent nodeID) {
	e := ic.e
	if p := e.paraOf(parent); p != 0 {
		e.textNode(p).stale = true
		e.mark(p, dirtyText|dirtyLayout|dirtyPaint|dirtyAccess)
	}
}

// compose makes the spans of a RichText from the elements inside it: a
// span for each run, an object replacement character for each other
// element, in order. It marks nothing: the paragraph lays out with them.
func (tn *textNode) compose() {
	e := tn.e
	var spans []Span
	var runs []nodeID
	var looks []cstyle
	t := &e.styles
	tn.slots = tn.slots[:0]
	at := 0
	tips, menus, blurs := false, false, false
	// walk takes the runs and the elements inside p, the style of the
	// RichTexts they are in (under) under theirs.
	var walk func(p nodeID, under *cstyle)
	walk = func(p nodeID, under *cstyle) {
		for c := e.n(p).first; c != 0; c = e.n(c).next {
			n := e.n(c)
			switch {
			case n.flags&flagRemoved != 0, n.kind == kindRun && n.flags&flagExiting != 0:
			case n.kind == kindGroup:
				if n.flags&flagHidden == 0 || e.overHidden(c) {
					walk(c, under)
				}
			case n.kind == kindRun:
				x := e.ext[c]
				if x != nil && x.more.run != nil && x.more.run.off {
					continue
				}
				st := *t.get(n.style)
				if under != nil {
					m := *under
					t.merge(&m, &st)
					st = m
				}
				if x != nil && x.more.run != nil && x.more.run.nest {
					walk(c, &st)
					continue
				}
				if x != nil && x.more.run != nil && x.more.run.spans {
					for _, sp := range x.more.run.list {
						look := st
						t.decodeConst(&look, sp.Style)
						spans, runs, looks = append(spans, sp), append(runs, c), append(looks, look)
						at += runeCount(sp.Text)
					}
				} else {
					s := e.texts[c]
					spans, runs, looks = append(spans, Span{Text: s}), append(runs, c), append(looks, st)
					at += runeCount(s)
				}
				if x != nil {
					tips = tips || x.acc.desc != "" || n.flags&flagTip != 0
					menus = menus || x.more.run != nil && x.more.run.menu != nil
					blurs = blurs || x.more.fx != nil // a layer, of its Blur
				}
			default:
				// An element in the lines: one object.
				spans, runs, looks = append(spans, Span{Text: "￼"}), append(runs, 0), append(looks, cstyle{})
				tn.slots = append(tn.slots, at)
				at++
			}
		}
	}
	walk(tn.id, nil)
	id := tn.id
	if x := e.ext[id]; x != nil && x.more.content != nil {
		// A content transition from what it shows (ContentTransition).
		var b strings.Builder
		for _, sp := range spans {
			b.WriteString(sp.Text)
		}
		if str := b.String(); str != e.texts[id] {
			x.more.content.changeText(e, id, str)
		}
	}
	tn.apply(spans, runs, looks)
	tn.blurs = blurs
	if tips {
		tn.tips = true
		if e.n(id).flags&flagHovers == 0 {
			e.hitDirty = true
		}
		e.n(id).flags |= flagTip | flagHovers
	}
	if menus && !tn.menus {
		tn.menus = true
		tn.takeMenus()
	}
}

// runeCount returns how many runes s has.
func runeCount(s string) int {
	n := 0
	for range s {
		n++
	}
	return n
}

// takeMenus opens the context menu of a run of the text where it is
// clicked with the secondary button, or for the menu key while the link
// has the focus; the text beside them keeps the menu around the text.
func (tn *textNode) takeMenus() {
	e, id := tn.e, tn.id
	x := e.x(id)
	own := x.more.onMenu
	x.moreOf().onMenu = func(p Point, keys bool) {
		k := -1
		switch {
		case keys && e.focused == id:
			k = tn.fl
		case !keys:
			q, r := e.unpose(id, p), e.absRect(id)
			k = tn.linkAt(q.X-r.X, q.Y-r.Y)
		}
		if k >= 0 && k < len(tn.runs) && tn.runs[k] != 0 {
			if rx := e.ext[tn.runs[k]]; rx != nil && rx.more.run != nil && rx.more.run.menu != nil && rx.more.run.menu(p, keys) {
				return
			}
		}
		if own != nil {
			own(p, keys)
			return
		}
		// The menu around the text.
		for at := e.n(id).parent; at != 0; at = e.n(at).parent {
			if e.n(at).flags&flagDisabled != 0 {
				return
			}
			if ax := e.ext[at]; ax != nil && ax.more.onMenu != nil {
				ax.more.onMenu(p, keys)
				return
			}
		}
	}
}

func (ic inlineCode) runRect(id nodeID) Rect {
	e := ic.e
	p := e.paraOf(e.n(id).parent)
	if p == 0 {
		return Rect{}
	}
	box := e.absRect(p)
	tn := e.textNode(p)
	start, end := -1, -1
	for k, r := range tn.runs {
		if r != id {
			continue
		}
		if start < 0 {
			start = 0
			if k > 0 {
				start = tn.ends[k-1]
			}
		}
		end = tn.ends[k]
	}
	if start < 0 || start == end {
		return Rect{box.X, box.Y, 0, 0}
	}
	lay, l, top := tn.layout()
	return linkBox(lay, box, l, top, start, end, false)
}

func (ic inlineCode) focusRun(id nodeID, options []FocusOptions) {
	e := ic.e
	p := e.paraOf(e.n(id).parent)
	if p == 0 || !e.runShown(id) || e.disabledIn(id, 0) || !e.shown(p) || e.inert(p) {
		return
	}
	if e.heldIn(p) {
		e.focusAfter = &heldFocus{Element{c: e.ctx, id: id, gen: e.n(id).gen}, e.n(id).gen, options}
		return
	}
	tn := e.textNode(p)
	if tn.stale {
		tn.compose()
	}
	k := -1
	for i, r := range tn.runs {
		if r == id && tn.isLink(i) {
			k = i
			break
		}
	}
	if k < 0 {
		return
	}
	moved := e.focused != p || tn.fl != k
	e.setFocus(p, e.focusVisible || len(options) > 0 && options[0].FocusVisible)
	if e.focused != p {
		return
	}
	tn.focusLink(k)
	if moved && e.pressed == 0 && (len(options) == 0 || !options[0].PreventScroll) {
		e.revealFocus = true
		e.wake()
	}
}

func (ic inlineCode) focusedRun(p nodeID) nodeID {
	x := ic.e.ext[p]
	if x == nil {
		return 0
	}
	tn, ok := x.widget.(*textNode)
	if !ok || !tn.links || tn.fl < 0 || tn.fl >= len(tn.runs) {
		return 0
	}
	return tn.runs[tn.fl]
}

// runShown reports whether id is a run of a RichText that shows: in its
// paragraph's words, not hidden by the app.
func (e *engine) runShown(id nodeID) bool {
	n := e.n(id)
	if n.kind != kindRun || n.flags&(flagRemoved|flagExiting) != 0 {
		return false
	}
	x := e.ext[id]
	return x == nil || x.more.run == nil || !x.more.run.off
}
