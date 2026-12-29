package ui

import (
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// Lines the engine draws for an element: Dividers between its children,
// and the Debug outlines of the boxes in it. They reach the engine through
// ruleDrawer, set by the first element given either, so that apps
// without them link none of it.

// nodeRules are the lines drawn for an element.
type nodeRules struct {
	dividers style.Rule
	debug    bool
}

// ruleDrawer draws the lines of nodeRules.
type ruleDrawer interface {
	// dividers draws the lines between the children of id, which paints
	// in box.
	dividers(p *Painter, id nodeID, box Rect, st *cstyle, d style.Rule)
	// debug outlines id, painted at (x, y), and what is in it, unless an
	// element around it does.
	debug(p *Painter, id nodeID, x, y float32)
}

// ruleCode is the ruleDrawer.
type ruleCode struct{}

// Dividers draws a line between each two children of a row or a column,
// across it inside its border, in the middle of the room between them
// (give it a Gap at least as wide), as CSS's column-rule; a row that
// wraps draws them between the children of each line, and a List below
// each of its rows but the last:
//
//	ui.Row().Style(s.Gap(13)).Dividers(s.Rule{Width: 1, Color: s.Palette.Border})
func (el Element) Dividers(r style.Rule) Element {
	if id := el.node(); id != 0 {
		el.rules(id).dividers = r
	}
	return el
}

// Debug outlines the element and every element inside it, to see the
// layout: their margins in orange, their content boxes inside their
// padding in green, and their boxes in blue.
func (el Element) Debug() Element {
	if id := el.node(); id != 0 {
		el.rules(id).debug = true
	}
	return el
}

// rules returns the lines drawn for id, to set, marking it to paint.
func (el Element) rules(id nodeID) *nodeRules {
	e := el.c.e
	e.rules = ruleCode{}
	xe := e.x(id)
	if xe.more.rules == nil {
		xe.moreOf().rules = &nodeRules{}
	}
	e.mark(id, dirtyPaint)
	return xe.more.rules
}

func (ruleCode) dividers(p *Painter, id nodeID, box Rect, st *cstyle, d style.Rule) {
	if d.Width > 0 && d.Color.IsSet() {
		p.dividers(id, box, st, d)
	}
}

func (ruleCode) debug(p *Painter, id nodeID, x, y float32) {
	e := p.e
	for a := e.n(id).parent; a != 0; a = e.n(a).parent {
		if xe := e.ext[a]; xe != nil && xe.more.rules != nil && xe.more.rules.debug && e.n(a).kind != kindGroup {
			return
		}
	}
	p.debug(id, x, y)
}

// dividers draws the lines between the children of id (Element.Dividers),
// in the middle of the room between each two: below each row of a
// virtual container but its last, else between children next to each
// other in the tree, on the same line. box is where id paints.
func (p *Painter) dividers(id nodeID, box Rect, st *cstyle, d style.Rule) {
	e := p.e
	c := e.theme.Resolve(d.Color)
	if c.A == 0 {
		return
	}
	n := e.n(id)
	row := st.Direction == style.Horizontal && n.flags&flagVirtual == 0
	if st.isGrid() {
		return
	}
	// Across the element inside its border, or as far as children reach
	// beyond it, as the rows of a table scrolling sideways.
	bt, br, bb, bl := st.borders()
	ox, oy := box.X, box.Y
	if xe := e.ext[id]; xe != nil {
		ox -= xe.scroll.scrollX + xe.scroll.overX
		oy -= xe.scroll.scrollY + xe.scroll.overY
	}
	lo, hi := box.Y+bt, box.Y+box.H-bb
	if !row {
		lo, hi = box.X+bl, box.X+box.W-br
	}
	if n.flags&flagVirtual != 0 {
		// Its rows, in any order: a line below each but the last.
		off, content, _ := e.ext[id].scroll.virt.bar()
		_, gy := st.gaps()
		for k := n.first; k != 0; k = e.n(k).next {
			kn := e.n(k)
			if kn.flags&flagHidden != 0 || kn.kind == kindGroup {
				continue
			}
			if float64(kn.y+kn.h-bt)+off >= content-0.5 {
				continue
			}
			p.divider(false, oy+kn.y+kn.h+max(gy, 0)/2, min(lo, ox+kn.x), max(hi, ox+kn.x+kn.w), d.Width, c)
		}
		return
	}
	wraps := st.Wrap || st.WrapReverse
	var prev nodeID
	for k := e.firstKid(id); k != 0; k = e.nextKid(k, id) {
		if e.style(k).outOfFlow() || e.collapsed(k) < 1 {
			continue
		}
		if prev != 0 {
			a, b := e.n(prev), e.n(k)
			// Along the direction, the starts and ends of a and b; across
			// it, their extents.
			as, ae, bs, be := a.y, a.y+a.h, b.y, b.y+b.h
			ax0, ax1, bx0, bx1 := a.x, a.x+a.w, b.x, b.x+b.w
			if row {
				as, ae, bs, be = a.x, a.x+a.w, b.x, b.x+b.w
				ax0, ax1, bx0, bx1 = a.y, a.y+a.h, b.y, b.y+b.h
			}
			// On the same line of a row or a column that wraps.
			if !wraps || ax0 < bx1 && bx0 < ax1 {
				mid := (ae + bs) / 2
				if bs < as {
					mid = (be + as) / 2 // mirrored or reversed
				}
				base, cross := ox, oy
				if !row {
					base, cross = oy, ox
				}
				p.divider(row, base+mid, min(lo, cross+min(ax0, bx0)), max(hi, cross+max(ax1, bx1)), d.Width, c)
			}
		}
		prev = k
	}
}

// divider draws a line width DIPs thick centered on at, from lo to hi
// across: vertical in a row, horizontal in a column, whole pixels thick.
func (p *Painter) divider(row bool, at, lo, hi, width float32, c style.Color) {
	s := p.scale
	t := max(round(width*s), 1)
	a := round(at*s - t/2)
	r := scene.Rect{X: round(lo * s), Y: a, W: round(hi*s) - round(lo*s), H: t}
	box := Rect{lo, a / s, hi - lo, t / s}
	if row {
		r = scene.Rect{X: a, Y: round(lo * s), W: t, H: round(hi*s) - round(lo*s)}
		box = Rect{a / s, lo, t / s, hi - lo}
	}
	if p.clip.Intersect(box).Empty() {
		p.culls++
		return
	}
	p.add(scene.Op{Kind: scene.OpFill, Rect: r, Color: sceneColor(c), Wide: p.wide(c, style.Color{}, style.Color{})})
}

// The colors of Debug's outlines: margins orange, padding green, boxes
// blue.
var (
	debugMargin  = style.RGBA(249, 115, 22, 0.8)
	debugPadding = style.RGBA(34, 197, 94, 0.8)
	debugBox     = style.RGBA(59, 130, 246, 0.9)
)

// debug outlines id, painted at (x, y), and the elements inside it: their
// margins in orange, their content boxes inside their padding in green,
// and their boxes in blue.
func (p *Painter) debug(id nodeID, x, y float32) {
	e := p.e
	saved := p.opacity
	p.opacity = 1
	defer func() { p.opacity = saved }()
	var walk func(id nodeID, x, y float32)
	walk = func(id nodeID, x, y float32) {
		n := e.n(id)
		if n.flags&flagHidden != 0 {
			return
		}
		if n.kind == kindGroup {
			for c := n.first; c != 0; c = e.n(c).next {
				walk(c, x, y)
			}
			return
		}
		st := e.style(id)
		if st.Invisible {
			return
		}
		x, y = x+n.x, y+n.y
		box := Rect{x, y, n.w, n.h}
		if m := st.Margin; m.IsSet() {
			t, r, b, l := noAuto(m.Top), noAuto(m.Right), noAuto(m.Bottom), noAuto(m.Left)
			if t != 0 || r != 0 || b != 0 || l != 0 {
				p.fill(Rect{x - l, y - t, n.w + l + r, n.h + t + b}, 0, style.Transparent, 1, debugMargin)
			}
		}
		if l, t, r, b := st.edges(); l != 0 || t != 0 || r != 0 || b != 0 {
			p.fill(Rect{x + l, y + t, max(n.w-l-r, 0), max(n.h-t-b, 0)}, 0, style.Transparent, 1, debugPadding)
		}
		p.fill(box, 0, style.Transparent, 1, debugBox)
		cx, cy := x, y
		if xe := e.ext[id]; xe != nil {
			cx -= xe.scroll.scrollX + xe.scroll.overX
			cy -= xe.scroll.scrollY + xe.scroll.overY
		}
		for c := n.first; c != 0; c = e.n(c).next {
			walk(c, cx, cy)
		}
	}
	n := e.n(id)
	walk(id, x-n.x, y-n.y)
}
