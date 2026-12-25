package ui

import (
	"slices"

	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// toolbarLooks are the looks of the widgets of this file, under the app's, made
// as the first is.
type toolbarLooks struct {
	toolbarStyle, toolbarFlat, toolbarPad, splitFlat, splitSegment, splitLine, more style.Attr
}

var toolbarLooksMade *toolbarLooks

func toolbarLooksOf() *toolbarLooks {
	return looks(&toolbarLooksMade, func() *toolbarLooks {
		return &toolbarLooks{
			toolbarStyle: style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(4), style.Padding(4), style.MinWidth(0)),
			// Its buttons have no face nor border until hovered, and are
			// narrower, but where their widget pads them its own way.
			toolbarFlat: style.Of(style.Background(style.Transparent), style.BorderWidth(0)),
			toolbarPad:  style.Padding(buttonPadY, 10),
			// A split button has no face nor border until the pointer is
			// over it, then the face of a toolbar's hovered button, the
			// segment under the pointer a shade darker, halfway to the
			// pressed face, and the line between them.
			splitFlat: style.Of(
				style.Background(style.Transparent), style.BorderWidth(0),
				style.Hover(style.Background(style.Palette.SurfaceHover)),
			),
			splitSegment: style.Hover(style.Background(style.Palette.SurfacePressed.Alpha(0.5))),
			splitLine:    style.Of(style.Background(style.Transparent), style.GroupHover(style.Background(style.Palette.Border))),
			// The overflow button, as a toolbar's.
			more: style.Of(style.NoShrink(true), style.Background(style.Transparent), style.BorderWidth(0), style.Padding(buttonPadY, 10)),
		}
	})
}

// Toolbar returns a row of the controls that fn makes, as along the top
// of a window: the buttons and split buttons in it take no face of their
// own until hovered. It is one stop of Tab, entered at the control the
// focus left it from, or else at its first, and Left and Right move the
// focus among its controls, Home and End to the first and the last;
// assistive technology sees a toolbar, which Label names. Spacer pushes
// those after it to the end.
//
// Controls that do not fit go, from the last, into a menu at its end,
// where choosing one clicks it: a toggle's item is checked while it is
// on, a menu button's opens its menu as a submenu, a MenuBase's opens
// the app's menu below the overflow button, and a split button has its
// two, the action and its menu; a group of controls, as a ToggleGroup,
// is set apart by separators.
//
//	ui.Toolbar(func() {
//		ui.Button("Bold").OnClick(app.bold)
//		ui.Spacer()
//		ui.Button("Share").OnClick(app.share)
//	}).Label("Format")
func Toolbar(fn func()) Element {
	c := cur()
	e := c.e
	l := toolbarLooksOf()
	// One stop of Tab, entered where it was left, or at its first
	// control: the groups inside it are part of it.
	el := c.add(kindBox).baseStyle(l.toolbarStyle).Role(RoleToolbar).FocusGroup(Horizontal)
	id := el.id
	tb := &toolbar{c: c, e: e, id: id}
	// Before fn, whose ToolbarOverflow finds it.
	e.x(id).widget = tb
	el.Children(func() {
		fn()
		tb.more = buttonBase(c).baseStyle(buttonStyle.get(), l.more).Label(l10n.More).Menu(tb.menu)
		tb.more.Children(func() { chevrons(c) })
		e.n(tb.more.id).flags |= flagHidden
	})
	// The buttons fn made lose their face, under what the app styled,
	// those hidden too, which may show later, and those a Show, For or
	// Dynamic in it makes later.
	tb.flatten(id)
	if e.madeIn == nil {
		e.madeIn = toolbarMadeIn(e)
	}
	el.OnKey(func(k KeyEvent) bool {
		if k.Key == KeyTab && k.Mods&^Shift == 0 {
			e.focusPast(id, k.Mods&Shift != 0)
			return true
		}
		if k.Mods != 0 {
			return false
		}
		var items []nodeID
		e.eachShown(id, func(n nodeID) {
			if f := e.n(n).flags; n != id && f&(flagFocusable|flagTextInput) != 0 && f&flagDisabled == 0 {
				items = append(items, n)
			}
		})
		at := -1
		for i, n := range items {
			if e.within(e.focused, n) {
				at = i
			}
		}
		if at < 0 || len(items) == 0 {
			return false
		}
		to := at
		// Right to left, Left goes on.
		switch e.lineKey(id, k.Key) {
		case KeyRight:
			to = min(at+1, len(items)-1)
		case KeyLeft:
			to = max(at-1, 0)
		case KeyHome:
			to = 0
		case KeyEnd:
			to = len(items) - 1
		default:
			return false
		}
		e.setFocus(items[to], true)
		return true
	})
	return el
}

// toolbar is what a Toolbar keeps: its overflow button, more, the
// controls it hid, over, as they did not fit, and what ToolbarOverflow
// adds to its menu, extra.
type toolbar struct {
	c     *Context
	e     *engine
	id    nodeID
	more  Element
	over  []hid
	extra []func(m *Menu)
	// flats are the base styles the toolbar's look went over, by node.
	flats   map[nodeID]flatStyle
	sweepAt int
}

// flatStyle is the base style a node had before a toolbar's look.
type flatStyle struct {
	gen  uint32
	base uint32
}

// ToolbarOverflow adds rows to the overflow menu of the Toolbar it is
// made in: commands that belong in that menu rather than on the bar, as a
// toolbar's secondary ones. build makes them as the menu opens, after the
// controls that did not fit, set apart by a separator, and their OnClick
// runs as they are chosen. The overflow button then shows even where
// every control fits, taking its room on the bar.
//
//	ui.Toolbar(func() {
//		ui.Button("Bold").OnClick(app.bold)
//		ui.ToolbarOverflow(func(m *ui.Menu) {
//			m.Item("Reset layout").OnClick(app.resetLayout)
//		})
//	})
func ToolbarOverflow(build func(m *Menu)) {
	c := cur()
	e := c.e
	for id := c.parent; id != 0; id = e.n(id).parent {
		if x := e.ext[id]; x != nil {
			if tb, ok := x.widget.(*toolbar); ok {
				tb.extra = append(tb.extra, build)
				return
			}
		}
	}
	panic("ui: ToolbarOverflow is made outside a Toolbar")
}

// toolbarMadeIn returns what flattens the buttons a Show, For or Dynamic
// makes anew in a toolbar (engine.madeIn).
func toolbarMadeIn(e *engine) func(nodeID) {
	return func(group nodeID) {
		for p := e.n(group).parent; p != 0; p = e.n(p).parent {
			if x := e.ext[p]; x != nil {
				if tb, ok := x.widget.(*toolbar); ok {
					tb.flatten(group)
					return
				}
			}
		}
	}
}

// flatten takes the face off the buttons and split buttons in top, as
// the toolbar's look, under what the app styled.
func (tb *toolbar) flatten(top nodeID) {
	c, e, l := tb.c, tb.e, toolbarLooksOf()
	var split uint32
	if splitLooksMade != nil {
		split = e.styles.styleID(splitLooksMade.group)
	}
	e.eachIn(top, func(n nodeID) {
		nd := e.n(n)
		x := e.ext[n]
		base := tb.flatBase(n, nd)
		var flat style.Attr
		switch {
		case split != 0 && base == split:
			flat = l.splitFlat
			// Its line shows with its face, and its segments, without the
			// group's border, round as a button and a shade darker under
			// the pointer; the action is as narrow as a toolbar's buttons.
			Element{c: c, id: n, gen: nd.gen}.Group()
			lead, trail := segmentCorners(e, n, 6)
			for s := nd.first; s != 0; s = e.n(s).next {
				sn := e.n(s)
				sx := e.ext[s]
				sbase := tb.flatBase(s, sn)
				look := l.splitLine
				if sx != nil && (sx.role == RoleButton || sx.role == RoleMenuButton) {
					look = style.Of(l.splitSegment, trail)
					if s == nd.first {
						look = style.Of(l.splitSegment, lead, l.toolbarPad)
					}
				}
				tb.keepFlat(s, sn, sbase)
				sn.base = e.styles.with(sbase, look)
				// The app's style over the toolbar's look.
				e.setStyle(s, e.composeStyle(s))
			}
		case x == nil || x.role != RoleButton && x.role != RoleMenuButton || e.styles.get(base).Background != style.Palette.Surface:
			return
		default:
			flat = l.toolbarFlat
			if p := e.styles.get(base).Padding; p.Top == buttonPadY && p.Bottom == buttonPadY && p.Left == buttonPadX && p.Right == buttonPadX {
				flat = style.Of(flat, l.toolbarPad)
			}
		}
		f := e.styles.with(base, flat)
		styled := nd.style != nd.base
		tb.keepFlat(n, nd, base)
		nd.base = f
		if styled {
			// The app's style over the toolbar's look.
			e.setStyle(n, e.composeStyle(n))
		} else {
			e.setStyle(n, f)
		}
	})
}

// hid is a control a toolbar hid: its node and the node's generation.
type hid struct {
	id  nodeID
	gen uint32
}

// hides reports whether the toolbar still hides h.
func (tb *toolbar) hides(h hid) bool {
	return tb.e.alive(h.id, h.gen) && tb.e.overHidden(h.id)
}

// releaseChild keeps the overflow button in the toolbar.
func (tb *toolbar) releaseChild(e *engine, child, to nodeID) bool {
	return child != tb.more.node()
}

// adoptChild keeps the overflow button last.
func (tb *toolbar) adoptChild(e *engine, child, from, before nodeID) (nodeID, bool) {
	m := tb.more.node()
	if child == m {
		return 0, false
	}
	if m != 0 && (before == 0 || before == m) {
		before = m
	}
	return before, true
}

// movedChild updates what a move in or out of the toolbar changed.
func (tb *toolbar) movedChild(e *engine, child, from, to nodeID) {
	if child == tb.more.node() {
		return
	}
	was, is := e.within(from, tb.id), e.within(to, tb.id)
	if was && !is {
		tb.releaseOver(child)
		tb.unflatten(child)
	}
	if is {
		tb.flatten(child)
	}
	e.mark(tb.id, dirtyLayout|dirtyPaint|dirtyAccess)
}

// releaseOver takes child and what is inside it out of the overflow list.
func (tb *toolbar) releaseOver(child nodeID) {
	e := tb.e
	kept := tb.over[:0]
	for _, h := range tb.over {
		if h.id == child || e.within(h.id, child) {
			if e.alive(h.id, h.gen) {
				if x := e.ext[h.id]; x != nil && x.over {
					e.n(h.id).flags &^= flagHidden
					x.over = false
				}
			}
			continue
		}
		kept = append(kept, h)
	}
	tb.over = kept
}

// flatBase returns the base style n had before the toolbar's look.
func (tb *toolbar) flatBase(n nodeID, nd *node) uint32 {
	if tb.flats != nil {
		if f, ok := tb.flats[n]; ok && f.gen == nd.gen {
			return f.base
		}
	}
	return nd.base
}

// eachStyleID passes keep the base styles the toolbar's look went over,
// which it gives back (unflatten): the window keeps them.
func (tb *toolbar) eachStyleID(t *styleTable) {
	for n, f := range tb.flats {
		t.keep(&f.base)
		if t.moving {
			tb.flats[n] = f
		}
	}
}

// keepFlat remembers the base style n had before the toolbar's look.
func (tb *toolbar) keepFlat(n nodeID, nd *node, base uint32) {
	if tb.flats == nil {
		tb.flats = make(map[nodeID]flatStyle)
		tb.sweepAt = 32
	}
	if f, ok := tb.flats[n]; !ok || f.gen != nd.gen {
		tb.flats[n] = flatStyle{gen: nd.gen, base: base}
		// Sweep on growth, not every time a new For row is styled.
		if len(tb.flats) >= tb.sweepAt {
			for id, f := range tb.flats {
				if !tb.e.alive(id, f.gen) {
					delete(tb.flats, id)
				}
			}
			tb.sweepAt = max(32, 2*len(tb.flats))
		}
	}
}

// unflatten takes the toolbar's look off top and what is inside it.
func (tb *toolbar) unflatten(top nodeID) {
	e := tb.e
	e.eachIn(top, func(n nodeID) {
		if tb.flats == nil {
			return
		}
		nd := e.n(n)
		f, ok := tb.flats[n]
		if !ok || f.gen != nd.gen {
			return
		}
		styled := nd.style != nd.base
		nd.base = f.base
		delete(tb.flats, n)
		if styled {
			e.setStyle(n, e.composeStyle(n))
		} else {
			e.setStyle(n, nd.base)
		}
	})
}

// overflowOf returns the overflow button of the toolbar that hid id, or
// the control id is in, as it did not fit, while the button shows: 0 when
// id is not in such a control, or is hidden besides.
func (e *engine) overflowOf(id nodeID) nodeID {
	for ; id != 0; id = e.n(id).parent {
		n := e.n(id)
		if n.flags&flagHidden == 0 {
			continue
		}
		if !e.overHidden(id) {
			return 0
		}
		for t := n.parent; t != 0; t = e.n(t).parent {
			if x := e.ext[t]; x != nil {
				if tb, ok := x.widget.(*toolbar); ok {
					m := tb.more.node()
					if m != 0 && e.shown(m) && slices.Contains(tb.over, hid{id, n.gen}) {
						return m
					}
					return 0
				}
			}
		}
		return 0
	}
	return 0
}

// show shows again the controls the toolbar hid, and hides its overflow
// button.
func (tb *toolbar) show() {
	e := tb.e
	for _, h := range tb.over {
		if tb.hides(h) {
			e.n(h.id).flags &^= flagHidden
			e.ext[h.id].over = false
		}
	}
	tb.over = tb.over[:0]
	if m := tb.more.node(); m != 0 {
		e.n(m).flags |= flagHidden
	}
}

// measureContent sizes the toolbar as wide as all its controls, those it
// hid too, so that it gets the room for them where there is some.
func (tb *toolbar) measureContent(maxW, maxH float32) (float32, float32) {
	e := tb.e
	gap, _ := e.style(tb.id).gaps()
	more := tb.more.node()
	var w, h float32
	n := 0
	add := func(c nodeID) {
		if c == more || e.style(c).outOfFlow() {
			return
		}
		cw, ch := tb.measure(c, maxH)
		w += cw
		h = max(h, ch)
		n++
	}
	for c := e.firstKid(tb.id); c != 0; c = e.nextKid(c, tb.id) {
		add(c)
	}
	for _, h := range tb.over {
		if tb.hides(h) {
			add(h.id)
		}
	}
	if len(tb.extra) > 0 && more != 0 {
		// The overflow button shows whatever fits.
		cw, ch := e.measure(more, inf, maxH)
		w += cw
		h = max(h, ch)
		n++
	}
	if n > 1 {
		w += gap * float32(n-1)
	}
	return min(w, maxW), h
}

// measure returns the size of control c, its margins around it.
func (tb *toolbar) measure(c nodeID, maxH float32) (float32, float32) {
	w, h := tb.e.measure(c, inf, maxH)
	if m := &tb.e.style(c).Margin; m.IsSet() {
		w += noAuto(m.Left) + noAuto(m.Right)
		h += noAuto(m.Top) + noAuto(m.Bottom)
	}
	return w, h
}

// fit hides the controls that do not fit in iw, from the last, and shows
// the overflow button in their place.
func (tb *toolbar) fit(iw, ih float32) {
	e := tb.e
	more := tb.more.node()
	was := slices.Clone(tb.over)
	tb.show()
	if more == 0 {
		return
	}
	defer func() {
		if !slices.Equal(was, tb.over) {
			// What shows changed: it paints anew, and assistive
			// technology reads it anew.
			for _, h := range append(was, tb.over...) {
				if e.alive(h.id, h.gen) {
					e.mark(h.id, dirtyPaint|dirtyAccess)
				}
			}
			e.mark(more, dirtyPaint)
			e.mark(tb.id, dirtyPaint|dirtyAccess)
		}
	}()
	gap, _ := e.style(tb.id).gaps()
	var kids []nodeID
	var widths []float32
	total := float32(0)
	for c := e.firstKid(tb.id); c != 0; c = e.nextKid(c, tb.id) {
		if e.style(c).outOfFlow() {
			continue
		}
		w, _ := tb.measure(c, ih)
		if len(kids) > 0 {
			total += gap
		}
		total += w
		kids, widths = append(kids, c), append(widths, w)
	}
	if total <= iw+0.5 && len(tb.extra) == 0 {
		return
	}
	mw, _ := e.measure(more, inf, ih)
	room := iw - mw - gap
	used := float32(0)
	fits := 0
	for ; fits < len(kids); fits++ {
		w := widths[fits]
		if fits > 0 {
			w += gap
		}
		if used+w > room+0.5 {
			break
		}
		used += w
	}
	for _, c := range kids[fits:] {
		e.n(c).flags |= flagHidden
		e.x(c).over = true
		tb.over = append(tb.over, hid{c, e.n(c).gen})
		if e.focused != 0 && e.within(e.focused, c) {
			// The focus goes to the overflow button, which holds the
			// control now: once laid out, which runs no handler.
			gen := e.n(more).gen
			e.beforeLayout = append(e.beforeLayout, func() {
				if e.alive(more, gen) && e.focused != 0 && !e.shown(e.focused) && e.within(e.focused, tb.id) {
					e.setFocus(more, e.focusVisible)
				}
			})
			e.wake()
		}
	}
	e.n(more).flags &^= flagHidden
}

// menu makes the overflow menu of the controls the toolbar hid.
func (tb *toolbar) menu(m *Menu) {
	group := false
	for _, h := range tb.over {
		if !tb.hides(h) {
			continue
		}
		n := len(m.items)
		tb.items(m, h.id)
		added := len(m.items) - n
		if added == 0 {
			continue
		}
		g := added > 1
		if (g || group) && n > 0 {
			// A group of controls is set apart.
			m.items = append(m.items[:n], append([]*MenuItem{{kind: platform.MenuItemSeparator}}, m.items[n:]...)...)
		}
		group = g
	}
	for _, build := range tb.extra {
		n := len(m.items)
		build(m)
		if len(m.items) > n && n > 0 && m.items[n].kind != platform.MenuItemSeparator && m.items[n-1].kind != platform.MenuItemSeparator {
			// The app's set apart from the controls.
			m.items = append(m.items[:n], append([]*MenuItem{{kind: platform.MenuItemSeparator}}, m.items[n:]...)...)
		}
	}
}

// items adds to m the items of the control id, or of the controls in it.
func (tb *toolbar) items(m *Menu, id nodeID) {
	e := tb.e
	n := e.n(id)
	x := e.ext[id]
	if n.flags&flagRemoved != 0 || x != nil && x.ignore {
		return
	}
	if x != nil && (n.flags&flagClickable != 0 || x.role == RoleButton || x.role == RoleMenuButton) {
		label := x.label
		if label == "" {
			label = e.innerText(id)
		}
		disabled := e.disabledIn(id, 0)
		if t, ok := x.widget.(*menuTrigger); ok && t.button {
			// A menu button's menu opens as a submenu.
			m.Submenu(label, t.build).Disabled(disabled)
			return
		}
		it := m.Item(label).Disabled(disabled).OnClick(func() { e.activate(id) })
		if x.role == RoleToggleButton || x.role == RoleCheckBox || x.role == RoleSwitch {
			it.Checked(n.state&stateChecked != 0)
		}
		return
	}
	for c := n.first; c != 0; c = e.n(c).next {
		if e.n(c).flags&flagHidden == 0 {
			tb.items(m, c)
		}
	}
}

// chevrons returns », the icon of a toolbar's overflow button, « right
// to left, 12 DIPs square in the color of text.
func chevrons(c *Context) Element {
	el := c.add(kindBox).baseStyle(style.Width(12), style.Height(12), style.NoShrink(true))
	e, id := c.e, el.id
	el.Draw(func(p *Painter, r Rect) {
		rtl := e.rtlAt(id)
		for _, x := range []float32{0.2, 0.5} {
			var path Path
			if rtl {
				path.MoveTo(r.X+r.W*(1-x), r.Y+r.H*0.25).LineTo(r.X+r.W*(0.75-x), r.Y+r.H*0.5).LineTo(r.X+r.W*(1-x), r.Y+r.H*0.75)
			} else {
				path.MoveTo(r.X+r.W*x, r.Y+r.H*0.25).LineTo(r.X+r.W*(x+0.25), r.Y+r.H*0.5).LineTo(r.X+r.W*x, r.Y+r.H*0.75)
			}
			p.StrokePath(&path, 1.5, e.textStyleOf(id).color)
		}
	})
	return el
}
