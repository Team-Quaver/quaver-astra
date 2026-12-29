package ui

import (
	"cmp"
	"slices"
	"time"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// A layer is a root of elements above the window's content: a popover, a
// dialog, a menu drawn in the window, a tooltip, the toasts. Layers are
// kept in a stack, the last opened on top: they lay out, paint and take
// the pointer after the view, each from its own root, so that opening
// one makes, lays out and paints only its nodes while the view copies
// what it painted.
//
// A layer is either anchored, its root being its panel, measured and
// placed beside an element (or a point) and flipped to stay in the
// window, or it fills the window, as a dialog's backdrop or the toasts'
// viewport.
type layer struct {
	root  nodeID
	owner *reactive.Owner
	flags layerFlags
	// panel is the element whose box is the layer's inside, which an
	// outside press is outside of: the root of an anchored layer, a
	// dialog's panel; 0 for a layer whose elements alone are inside it.
	panel nodeID
	// dismiss runs for a press outside the layer (layerOutside), Escape
	// (layerEscape), and when its anchor goes.
	dismiss func()

	// anchor is the element the layer is placed by, as it last laid out;
	// at the box it is placed by when anchor is 0, as a point for a
	// context menu.
	anchor    nodeID
	anchorGen uint32
	at        Rect
	place     Placement
	// follow narrows the anchor's box to the pointer at pt, as a tip
	// following it (Element.TooltipFollowsPointer) is placed: across (1),
	// down (2) or both (3).
	follow uint8
	pt     Point
	// side is the side of its anchor it went to, flipped or not, and
	// placed what the view reads of it (Element.AttachedPlacement), made
	// as it first does.
	side   Side
	placed *Signal[Placement]
	gone   bool
	// mirrored is the Enter's mirroring (Transition.Flip) done since
	// the layer last opened (pushLayer): across and down, as flipped says.
	mirrored [2]bool
	// waits says its anchor went before it was ever laid out: it asks
	// for no frame, and lays out as the view does once its anchor shows.
	waits bool

	// modal is the element Modal made the layer modal by: while it or
	// what it is in hides, the layer is not modal (syncModal).
	modal    nodeID
	modalGen uint32

	// ret is the element that had the focus as the layer opened, which
	// gets it back as the layer closes with the focus in it.
	ret    nodeID
	retGen uint32
	// from is the element the layer was opened from, whose theme it
	// takes (Themed) when it has no anchor; byFrom says the layer goes
	// with it, as a context menu does as its page goes.
	from    nodeID
	fromGen uint32
	byFrom  bool
	open    bool
	// ghost says the layer is what a closed one left while its elements
	// go to their Exit (transition.go): it takes no input, and goes once
	// they left.
	ghost bool
	// muted says the layer is hidden, as what it was opened from is
	// (syncLayers), and mutedFlags are the flags taking input it gave up
	// meanwhile.
	muted      bool
	mutedFlags layerFlags
}

// layerFlags say how a layer treats input.
type layerFlags uint16

const (
	// layerModal blocks the pointer below the layer, keeps the focus in
	// it, holds the shortcuts made outside it, and hides what is below
	// from assistive technology.
	layerModal layerFlags = 1 << iota
	// layerFill lays the root out over the whole window.
	layerFill
	// layerOutside dismisses the layer for a press outside it.
	layerOutside
	// layerSwallow takes the press that dismissed the layer: it goes no
	// further, as the system's pop-up menus take it.
	layerSwallow
	// layerEscape dismisses the layer for Escape.
	layerEscape
	// layerNoInput lets the pointer through the layer, as a tooltip.
	layerNoInput
	// layerKeepFocus leaves the focus where it is for a press in the
	// layer, as a combobox's options leave it in its field.
	layerKeepFocus
	// layerTop keeps the layer above those opened after it, as the
	// toasts above a dialog.
	layerTop
	// layerWindow lays the layer out in the whole window, the
	// inspector's dock (engine.dock) included, which the others leave to
	// the inspector's panel.
	layerWindow
	// layerUncounted leaves the work of the layer out of Stats: the
	// inspector's, which counts the view's.
	layerUncounted
	// layerNoTab keeps the layer's elements out of Tab's way, as a
	// preview card's, which the pointer alone reaches.
	layerNoTab
)

// Placement places an overlay beside its anchor: on its Side (SideBottom
// by default), lined up with it by Align (Start by default, or Center or
// End), Offset DIPs from it. Where there is not room on that side, it
// goes to the other one if that has more, and it moves along to stay in
// the window, EdgeMargin DIPs from its edges: 4 when it is 0, none when
// it is negative, as the insets CSS anchor positioning keeps a box in. A
// panel that scrolls is no taller than the room it has there.
//
// MatchWidth makes the panel as wide as its anchor, as it follows it: the
// list of a field's suggestions, a menu under a toolbar's full-width
// button.
//
// SwallowOutside takes the press outside the panel that dismisses it, as
// the system's pop-up menus do: it goes no further, to the button under
// it or to the dialog the panel opened in, which stays open. A popover
// lets it through by default, as a web page's does.
type Placement struct {
	Side           Side
	Align          style.Alignment
	Offset         float32
	EdgeMargin     float32
	MatchWidth     bool
	SwallowOutside bool
}

// margin returns how far from the window's edges the placement keeps a
// panel.
func (p Placement) margin() float32 {
	switch {
	case p.EdgeMargin < 0:
		return 0
	case p.EdgeMargin == 0:
		return layerMargin
	}
	return p.EdgeMargin
}

// Side is a side of an overlay's anchor (Placement), or of the window
// (Reserved).
type Side uint8

const (
	SideBottom Side = iota + 1
	SideTop
	SideRight
	SideLeft
)

// layerMargin keeps anchored layers from the window's edges.
const layerMargin = 4

// pushLayer opens l on top of the others, making its elements with fn,
// which gets the layer's root. What fn makes belongs to the layer, and
// goes as popLayer closes it.
func (c *Context) pushLayer(l *layer, fn func(root Element)) {
	e := c.e
	if l.open || e.closed {
		return
	}
	l.open, l.gone, l.mirrored = true, false, [2]bool{}
	l.root = e.alloc(kindBox)
	l.ret, l.retGen = e.focused, e.n(e.focused).gen
	if l.anchor != 0 {
		l.anchorGen = e.n(l.anchor).gen
	}
	at := len(e.layers)
	for l.flags&layerTop == 0 && at > 0 && e.layers[at-1].flags&layerTop != 0 {
		at--
	}
	e.layers = slices.Insert(e.layers, at, l)
	e.restack = true
	if e.tips != nil {
		e.tips.layerOpened(l)
	}
	e.wake()
	l.owner = reactive.NewRoot()
	root := Element{c: c, id: l.root, gen: e.n(l.root).gen}
	l.owner.Run(func() { c.in(l.root, 0, func() { fn(root) }) })
	if l.panel == 0 && l.flags&layerFill == 0 {
		l.panel = l.root
	}
	if e.hiddenFrom(l) {
		// Opened from inside a hidden element: hidden with it.
		e.muteLayer(l, true)
	}
	if l.flags&layerModal != 0 && !e.within(e.focused, l.root) {
		// The focus goes into a modal layer: to its first element that
		// takes it, or else to its panel, which then has the keys.
		to := e.firstFocusable(l.root)
		if to == 0 {
			to = l.panel
		}
		e.setFocus(to, e.focusVisible)
	}
}

// popLayer closes l, disposing what it made. When the focus was in it, it
// goes back to the element that had it as l opened.
func (e *engine) popLayer(l *layer) {
	if !l.open {
		return
	}
	l.open = false
	if l.muted {
		// What it gave up comes back for its next opening.
		l.muted = false
		l.flags = l.flags&^mutable | l.mutedFlags
	}
	if e.closed {
		l.owner.Dispose()
		return
	}
	had := e.focused != 0 && e.within(e.focused, l.root)
	visible := e.focusVisible
	owner, root := l.owner, l.root
	// Its elements leave before the layer's cleanups run, so blur and
	// hover handlers run while what they are made of still works.
	var leaving bool
	func() {
		defer owner.Dispose()
		if slices.Index(e.layers, l) >= 0 && e.motion != nil {
			leaving = e.motion.leaveLayer(e, l)
		}
	}()
	i := slices.Index(e.layers, l)
	if leaving {
		// Its elements go to their Exit in a layer of their own, in its
		// place, which takes no input; l can open again meanwhile.
		// It keeps the side it was on, which its pose grows from, and
		// the theme, the direction and the language it showed in.
		if e.themed {
			if t := e.scopedTheme(root); t != nil {
				e.x(root).moreOf().theme = t
			}
		}
		if by := e.directedBy(root); by != 0 && by != root {
			e.x(root).dir = e.ext[by].dir
			e.dirs++
		}
		if e.langs && e.x(root).acc.lang == "" {
			if lang := e.openerLang(root); lang != "" {
				e.x(root).accOf().lang = lang
			}
		}
		if !l.open && i >= 0 {
			e.layers[i] = &layer{root: root, flags: layerNoInput, ghost: true, at: l.at, side: l.side}
		} else {
			e.retire(root)
		}
	} else {
		if !l.open && i >= 0 {
			e.layers = slices.Delete(e.layers, i, i+1)
		}
		e.retire(root)
	}
	e.restack = true
	e.wake()
	if had || l.flags&layerModal != 0 && e.focused == 0 {
		if e.alive(l.ret, l.retGen) && e.shown(l.ret) {
			e.setFocus(l.ret, visible)
		} else {
			e.setFocus(0, false)
		}
	}
	if !l.open {
		l.root, l.panel = 0, 0
	}
}

// showLayer opens l while show is true, for as long as the component
// calling it lasts.
func (c *Context) showLayer(show func() bool, l *layer, fn func(root Element)) {
	e := c.e
	if l.from == 0 && c.parent != 0 {
		from := e.kept(c.parent)
		l.from, l.fromGen = from, e.n(from).gen
	}
	reactive.NewWatch(show, func(on, _ bool) {
		if on {
			c.pushLayer(l, fn)
			reactive.OnCleanup(func() { e.popLayer(l) })
		}
	}, func(a, b bool) bool { return a == b })
}

// alive reports whether id is the node of generation gen still in the
// window.
func (e *engine) alive(id nodeID, gen uint32) bool {
	return id != 0 && int(id) < len(e.nodes) && e.n(id).gen == gen && e.n(id).flags&flagRemoved == 0
}

// within reports whether id is anc or inside it.
func (e *engine) within(id, anc nodeID) bool {
	for ; id != 0; id = e.n(id).parent {
		if id == anc {
			return true
		}
	}
	return false
}

// topOf returns the root of the tree id is in: the window's root or a
// layer's.
func (e *engine) topOf(id nodeID) nodeID {
	for id != 0 && e.n(id).parent != 0 {
		id = e.n(id).parent
	}
	return id
}

// layerIndex returns the place in the stack of the layer id is in, -1
// for the view.
func (e *engine) layerIndex(id nodeID) int {
	top := e.topOf(id)
	for i, l := range e.layers {
		if l.root == top {
			return i
		}
	}
	return -1
}

// topModal returns the place of the topmost modal layer, -1 for none.
func (e *engine) topModal() int {
	for i := len(e.layers) - 1; i >= 0; i-- {
		if e.layers[i].flags&layerModal != 0 {
			return i
		}
	}
	return -1
}

// firstFocusable returns the first node in id's subtree that takes the
// focus, in tree order.
func (e *engine) firstFocusable(id nodeID) nodeID {
	n := e.n(id)
	// What is inside a disabled element, as a Fieldset's, is disabled too.
	if n.flags&(flagHidden|flagExiting|flagDisabled) != 0 {
		return 0
	}
	if x := e.ext[id]; x != nil && x.ignore || e.style(id).Invisible {
		return 0
	}
	if n.flags&(flagFocusable|flagTextInput) != 0 && n.flags&flagDisabled == 0 {
		return id
	}
	for c := n.first; c != 0; c = e.n(c).next {
		if f := e.firstFocusable(c); f != 0 {
			return f
		}
	}
	return 0
}

// layersDirty reports whether a layer has anything to lay out or paint.
func (e *engine) layersDirty() bool {
	if e.restack {
		return true
	}
	for _, l := range e.layers {
		if !l.waits && e.n(l.root).dirty&workBits != 0 {
			return true
		}
	}
	return false
}

// markAll marks every node of the window, the layers' too.
func (e *engine) markAll(bits uint32) {
	e.markTree(e.root, bits)
	for _, l := range e.layers {
		e.markTree(l.root, bits)
	}
}

// layoutLayer lays a layer out: over the window, or measured and placed
// by its anchor.
func (e *engine) layoutLayer(l *layer) {
	n := e.n(l.root)
	if l.flags&layerFill != 0 {
		e.place(l.root, 0, 0)
		e.layWIndep, e.layHIndep = true, true
		e.arrange(l.root, e.layerWidth(l), e.layerHeight(l))
		e.layWIndep, e.layHIndep = false, false
		return
	}
	a, ok := e.anchorRect(l)
	if l.waits = !ok; !ok {
		return
	}
	margin := l.place.margin()
	maxW := max(e.layerWidth(l)-2*margin, 0)
	w, h := e.measure(l.root, maxW, inf)
	w = min(w, maxW)
	if l.place.MatchWidth && a.W > 0 {
		// As wide as the anchor, and as high as it is at that width.
		w = min(a.W, maxW)
		_, h = e.measure(l.root, w, inf)
	}
	side := l.place.Side
	if side == 0 {
		side = SideBottom
	}
	gap := l.place.Offset
	var x, y float32
	// Right to left, a layer below or above what opens it starts at its
	// right, as a context menu opens to the left of the pointer.
	rtl := e.rtlAt(e.openedFrom(l.root))
	along := func(start, size, length, room float32, mirror bool) float32 {
		var v float32
		align := l.place.Align
		if mirror {
			switch align {
			case style.End:
				align = style.Start
			case style.Center:
			default:
				align = style.End
			}
		}
		switch align {
		case style.Center:
			v = start + size/2 - length/2
		case style.End:
			v = start + size - length
		default:
			v = start
		}
		return max(min(v, room-margin-length), margin)
	}
	switch side {
	case SideBottom, SideTop:
		below := e.height - margin - (a.Y + a.H + gap)
		above := a.Y - gap - margin
		if side == SideBottom && h > below && above > below {
			side = SideTop
		} else if side == SideTop && h > above && below > above {
			side = SideBottom
		}
		room := below
		if side == SideTop {
			room = above
		}
		h = min(h, max(room, 0))
		y = a.Y + a.H + gap
		if side == SideTop {
			y = a.Y - gap - h
		}
		x = along(a.X, a.W, w, e.layerWidth(l), rtl)
		if l.anchor == 0 && a.W == 0 {
			// At a point, as a context menu: after it, or before it
			// right to left, and on the other side where the window has
			// no room, as the system's menus open.
			room := e.layerWidth(l) - margin
			after, before := room-a.X, a.X-margin
			if fits := rtl && w <= before || !rtl && w <= after; !fits && (rtl && after > before || !rtl && before > after) {
				rtl = !rtl
			}
			x = a.X
			if rtl {
				x = a.X - w
			}
			x = max(min(x, room-w), margin)
		}
	default:
		right := e.layerWidth(l) - margin - (a.X + a.W + gap)
		left := a.X - gap - margin
		if side == SideRight && w > right && left > right {
			side = SideLeft
		} else if side == SideLeft && w > left && right > left {
			side = SideRight
		}
		y = along(a.Y, a.H, h, e.height, false)
		h = min(h, max(e.height-2*margin, 0))
		x = a.X + a.W + gap
		if side == SideLeft {
			x = a.X - gap - w
		}
	}
	if l.side != side {
		l.side = side
		if l.placed != nil {
			// The view hears of it after the frame, as it reads the
			// layout's results.
			pl, placed := l.place, l.placed
			pl.Side = side
			e.host.post(func() { e.handle(func() { placed.Set(pl) }) })
		}
	}
	if !n.laid && e.motion != nil {
		e.motion.placed(e, l)
	}
	if n.x != x || n.y != y {
		e.place(l.root, x, y)
	}
	e.arrange(l.root, w, h)
}

// flipped reports whether the layout put l's panel on the other side of
// its anchor from the one asked for: left and right (across), or above
// and below (down).
func (l *layer) flipped() (across, down bool) {
	asked := l.place.Side
	if asked == 0 {
		asked = SideBottom
	}
	if l.side == 0 || l.side == asked {
		return false, false
	}
	return asked >= SideRight, asked <= SideTop
}

// layerWidth returns the width l is laid out in: the window's, less the
// inspector's panel (engine.dock) but for its own layers.
func (e *engine) layerWidth(l *layer) float32 {
	if inspectorBuilt && l.flags&layerWindow == 0 {
		return e.width - e.dock
	}
	return e.width
}

// layerHeight returns the height l is laid out in: the window's, less the
// inspector's panel along a phone's bottom (engine.dockH) but for its own
// layers.
func (e *engine) layerHeight(l *layer) float32 {
	if inspectorBuilt && l.flags&layerWindow == 0 {
		return e.height - e.dockH
	}
	return e.height
}

// anchorRect returns the box l is placed by. When its anchor went, l is
// dismissed, and keeps its place until it closes.
func (e *engine) anchorRect(l *layer) (Rect, bool) {
	gone := func() {
		if !l.gone {
			l.gone = true
			if l.dismiss != nil {
				dismiss := l.dismiss
				e.host.post(func() {
					if l.open && !l.gone {
						// It closed meanwhile and opened again, by another
						// anchor, as the tip of the row a list scrolled
						// under the pointer.
						return
					}
					e.handle(dismiss)
				})
			}
		}
	}
	if l.anchor == 0 {
		if l.byFrom && (!e.alive(l.from, l.fromGen) || !e.anchorShown(l.from) || e.goingAway(l.from)) {
			gone()
		}
		return l.at, true
	}
	a := nodeID(0)
	if e.alive(l.anchor, l.anchorGen) {
		a = l.anchor
		if !e.anchorShown(a) {
			// A menu button a toolbar hid opens its menu below the
			// toolbar's overflow button, which holds it.
			a = e.overflowOf(a)
		}
	}
	if a == 0 {
		gone()
		// Where the anchor was when last seen.
		return l.at, e.n(l.root).laid
	}
	l.at = e.shownBox(a)
	r := l.at
	if l.follow&1 != 0 {
		r.X, r.W = min(max(l.pt.X, r.X), r.X+r.W), 0
	}
	if l.follow&2 != 0 {
		r.Y, r.H = min(max(l.pt.Y, r.Y), r.Y+r.H), 0
	}
	return r, true
}

// anchorShown reports whether an anchor, or what a layer was opened
// from, shows: a run of a RichText, as a Link, and the RichTexts around it
// are hidden nodes whose words their paragraph shows (hides).
func (e *engine) anchorShown(id nodeID) bool {
	for ; id != 0; id = e.n(id).parent {
		if e.hides(id) || e.n(id).flags&(flagRemoved|flagExiting) != 0 {
			return false
		}
	}
	return true
}

// goingAway reports whether id is in an element going away while it
// shows, as a page a Router replaces (inertRoots).
func (e *engine) goingAway(id nodeID) bool {
	for ; id != 0 && len(e.inertRoots) > 0; id = e.n(id).parent {
		if slices.Contains(e.inertRoots, id) {
			return true
		}
	}
	return false
}

// inPanel reports whether p is in l's panel.
func (e *engine) inPanel(l *layer, p Point) bool {
	return l.panel != 0 && e.shown(l.panel) && e.absRect(l.panel).Contains(p)
}

// hitLayers returns the node at p in the layers, and whether the layers
// take p: a modal layer takes every point, another the points in its
// panel.
func (e *engine) hitLayers(p Point) (nodeID, bool) {
	for i := len(e.layers) - 1; i >= 0; i-- {
		l := e.layers[i]
		if l.flags&layerNoInput != 0 {
			continue
		}
		if lift, ok := e.matches.(lifter); ok {
			if h := lift.hitLifted(e, l.root, p); h != 0 {
				return h, true
			}
		}
		if h := e.hitIn(l.root, p, 0, 0); h != 0 {
			return h, true
		}
		if l.flags&layerModal != 0 || e.inPanel(l, p) {
			return e.slopHit, true
		}
	}
	return 0, false
}

// deepHit returns the innermost node at p, whatever it takes, layers
// first: what the wheel scrolls, and what a right-click opens the context
// menu of.
func (e *engine) deepHit(p Point) nodeID {
	for i := len(e.layers) - 1; i >= 0; i-- {
		l := e.layers[i]
		if l.flags&layerNoInput != 0 {
			continue
		}
		h := e.hitAny(l.root, p, 0, 0, false)
		if h != 0 && (h != l.root || l.flags&layerFill == 0) {
			return h
		}
		if l.flags&layerModal != 0 {
			return h
		}
	}
	return e.hitAny(e.root, p, 0, 0, false)
}

// pressHit returns the innermost node a press at p goes to, whatever it
// takes: deepHit's, or the element whose hit slop p is in (slopAt).
func (e *engine) pressHit(p Point) nodeID { return cmp.Or(e.slopAt(p), e.deepHit(p)) }

// pressOutside dismisses the layers a press at p is outside of, from the
// top, and reports whether one of them took the press.
func (e *engine) pressOutside(p Point) bool {
	if len(e.layers) == 0 {
		return false
	}
	layers := slices.Clone(e.layers)
	dismissed := false
	// What p is in the hit slop of is pressed as in its box: the layer
	// holding it, or anchored to it, stays.
	slop := e.slopAt(p)
	for i := len(layers) - 1; i >= 0; i-- {
		l := layers[i]
		if !l.open || l.flags&layerNoInput != 0 {
			continue
		}
		if e.inPanel(l, p) || e.hitIn(l.root, p, 0, 0) != 0 ||
			l.anchor != 0 && e.alive(l.anchor, l.anchorGen) && (e.shownBox(l.anchor).Contains(p) || e.within(slop, l.anchor)) ||
			e.within(slop, l.root) || e.onBarIn(l, p) {
			break
		}
		if l.flags&layerOutside != 0 && l.dismiss != nil {
			dismissed = true
			e.handle(l.dismiss)
		}
		if l.flags&(layerModal|layerSwallow) != 0 || l.flags&layerOutside != 0 && l.place.SwallowOutside {
			return true
		}
	}
	// If dismissing a non-modal layer dirtied layout (for example a Dynamic or
	// custom Placer rebuilding elements in response to open becoming false),
	// settle layout before the caller hit-tests this press so newly created
	// elements have valid bounds.
	if dismissed && !e.closed && !e.closing && e.laidW > 0 && e.laidH > 0 && e.needsLayout() {
		e.layout()
	}
	return false
}

// onBarIn reports whether p is on a scroll bar in l. A bar takes its
// presses though nothing there takes a click, as the bare parts of a
// modal layer's panel do not.
func (e *engine) onBarIn(l *layer, p Point) bool {
	_, under := e.hitUnder(p)
	id, _, _ := e.barAt(under, p)
	return id != 0 && e.within(id, l.root)
}

func (e *engine) needsLayout() bool {
	if layoutDirty(e.n(e.root)) || len(e.tightDirty) > 0 {
		return true
	}
	for _, l := range e.layers {
		if l.open && l.root != 0 && layoutDirty(e.n(l.root)) {
			return true
		}
	}
	return false
}

// escapeLayer dismisses the topmost layer that Escape closes, and
// reports whether there was one. A modal layer holds Escape from the
// layers below it. An inert one (inertTree), as a popover an app still
// draws as it closes, leaves it to the one under it.
func (e *engine) escapeLayer() bool {
	for i := len(e.layers) - 1; i >= 0; i-- {
		l := e.layers[i]
		if l.flags&layerEscape != 0 && l.dismiss != nil && !e.inertTree(l.root) {
			e.handle(l.dismiss)
			return true
		}
		if l.flags&layerModal != 0 {
			return false
		}
	}
	return false
}

// focusOrder returns the nodes the Tab key goes through, in order: those
// of the view, or of the topmost modal layer, with the elements of a
// layer anchored to an element after it (to a link of a RichText, after
// the paragraph's links), and those of the other layers above after them
// all.
func (e *engine) focusOrder() []nodeID {
	order, _, _, _ := e.focusOrderSpan(0)
	return order
}

// focusOrderSpan returns the nodes the Tab key goes through, in order
// (as focusOrder), and when skip != 0 excludes skip itself and returns
// the [start, end) range of order occupied by skip's descendants and
// whether skip was visited in the active focus scope.
func (e *engine) focusOrderSpan(skip nodeID) (order []nodeID, start, end int, found bool) {
	from, layerStart := e.root, 0
	if m := e.topModal(); m >= 0 {
		from, layerStart = e.layers[m].root, m+1
	}
	var anchored map[nodeID][]nodeID
	for _, l := range e.layers[layerStart:] {
		if l.anchor != 0 && l.flags&(layerNoInput|layerNoTab) == 0 {
			if anchored == nil {
				anchored = map[nodeID][]nodeID{}
			}
			anchored[l.anchor] = append(anchored[l.anchor], l.root)
		}
	}
	var walk func(nodeID)
	walk = func(id nodeID) {
		n := e.n(id)
		// A run of a RichText is a hidden node whose links its paragraph
		// takes the focus for: it hides what is anchored on it only when
		// the app hid it (hides), and the order takes nothing in it, as
		// setFocus gives the focus to nothing a hidden node holds.
		if e.hides(id) || n.flags&(flagExiting|flagDisabled) != 0 || len(e.inertRoots) > 0 && slices.Contains(e.inertRoots, id) {
			// What is in a disabled element is too.
			return
		}
		if x := e.ext[id]; x != nil && x.ignore {
			return
		}
		if e.style(id).Invisible {
			return
		}
		if skip != 0 && id == skip {
			start, found = len(order), true
		}
		if id != skip && n.flags&(flagFocusable|flagTextInput) != 0 && e.shown(id) && (id == e.focused || e.skipTab == nil || !e.skipTab(id)) {
			order = append(order, id)
		}
		e.eachChildInOrder(id, walk)
		for _, r := range anchored[id] {
			walk(r)
		}
		if skip != 0 && id == skip {
			end = len(order)
		}
	}
	walk(from)
	for _, l := range e.layers[layerStart:] {
		if l.anchor == 0 && l.flags&(layerNoInput|layerNoTab) == 0 {
			walk(l.root)
		}
	}
	return order, start, end, found
}

// pinnedHeader is a list whose header pinned at the top is linked after
// its rows, to paint over them (virtual.tabPinned).
type pinnedHeader interface{ tabPinned() (pinned, next nodeID) }

// eachChildInOrder calls fn with the children of id in the order Tab and
// focus groups go through them: tree order, but a list's pinned header
// comes where it stands among its rows.
func (e *engine) eachChildInOrder(id nodeID, fn func(nodeID)) {
	var pinned, next nodeID
	if x := e.ext[id]; x != nil {
		if p, ok := x.scroll.virt.(pinnedHeader); ok {
			pinned, next = p.tabPinned()
		}
	}
	walked := pinned == 0
	for c := e.n(id).first; c != 0; c = e.n(c).next {
		if c == next && !walked {
			fn(pinned)
			walked = true
		}
		if c != pinned {
			fn(c)
		} else if !walked {
			fn(c)
			walked = true
		}
	}
}

// shortcutHeld reports whether a window shortcut must wait because its
// element is in an inert subtree, below a modal layer or on a hidden or
// outgoing page of a Router (pageHolds).
func (e *engine) shortcutHeld(at nodeID) bool {
	if e.inertTree(at) {
		return true
	}
	if m := e.topModal(); m >= 0 && e.layerIndex(at) < m {
		return true
	}
	return pageHolds != nil && pageHolds(e, at)
}

// pageHolds reports whether at is in a page a Router keeps out of sight,
// or one going away, whose shortcuts wait. It is set as a router first
// shows, so that apps without one do without it.
var pageHolds func(e *engine, at nodeID) bool

// timer is a function the engine runs at a time; stop stops what the
// host set to wake the engine for it (wakeAt), if anything.
type timer struct {
	at   time.Time
	fn   func()
	stop func()
}

// clock returns the time: the window's, or a Tester's.
func (e *engine) clock() time.Time { return e.host.now() }

// schedule runs fn on the main thread once d has passed, as an event
// handler, and returns a function cancelling it. Cancelled, or with the
// window closed, the host's wake for it is stopped too, which would hold
// the window until it came.
func (e *engine) schedule(d time.Duration, fn func()) (cancel func()) {
	if e.closed {
		return func() {}
	}
	noteTimer(d)
	t := &timer{at: e.clock().Add(d), fn: fn}
	e.timers = append(e.timers, t)
	t.stop = e.host.wakeAt(t.at)
	return func() {
		if i := slices.Index(e.timers, t); i >= 0 {
			e.timers = slices.Delete(e.timers, i, i+1)
			t.halt()
		}
	}
}

// halt stops the host's wake for t.
func (t *timer) halt() {
	if t.stop != nil {
		t.stop()
		t.stop = nil
	}
}

// stopTimers drops the timers set, as the window closes.
func (e *engine) stopTimers() {
	for _, t := range e.timers {
		t.halt()
	}
	e.timers = nil
	e.barFlashes = nil
	e.barFlashStop = nil
	e.barFading = false
}

// runTimers runs the timers due at now.
func (e *engine) runTimers(now time.Time) {
	for {
		i := slices.IndexFunc(e.timers, func(t *timer) bool { return !t.at.After(now) })
		if i < 0 || e.closed {
			return
		}
		t := e.timers[i]
		e.timers = slices.Delete(e.timers, i, i+1)
		// Run with others due, its own wake has not come yet.
		t.halt()
		e.handle(t.fn)
	}
}

// AttachedPlacement returns where the panel of an overlay attached to an
// element (AttachTo, Popover, PopoverBase, a menu's or a select's popup,
// a tooltip) went as the window laid it out: its Placement, with the Side
// it went to where it had no room on the one asked for, as Floating UI's
// placement, for an arrow pointing at the anchor or a motion coming from
// it. The view reads it after the frame that laid the panel out, and a
// binding reading it follows it; Draw reads the frame's own. Elements
// that are no such panel return the zero Placement.
//
// The pose of such a panel scales and turns around the middle of its
// edge facing the anchor (the anchor's middle, along it) unless its
// style sets OriginX or OriginY, so that a panel scaling in grows from
// its anchor, as Radix's popper transform origin.
func (el Element) AttachedPlacement() Placement {
	id := el.node()
	if id == 0 {
		return Placement{}
	}
	e := el.c.e
	for _, l := range e.layers {
		if l.root != id || l.ghost || l.flags&layerFill != 0 {
			continue
		}
		if l.placed == nil {
			pl := l.place
			pl.Side = l.side
			if pl.Side == 0 {
				pl.Side = SideBottom
			}
			l.placed = NewSignal(pl)
		}
		if e.inFrame {
			pl := l.placed.Peek()
			pl.Side = l.side
			return pl
		}
		return l.placed.Get()
	}
	return Placement{}
}

// attachedOrigin returns the origin of the pose of the panel id of an
// attached layer, whose box is r, as fractions of it: the middle of its
// edge facing its anchor, along the anchor's middle.
func (e *engine) attachedOrigin(id nodeID, r Rect) (float32, float32, bool) {
	for _, l := range e.layers {
		if l.root != id || l.side == 0 || r.W <= 0 || r.H <= 0 {
			continue
		}
		a := l.at
		fx := min(max((a.X+a.W/2-r.X)/r.W, 0), 1)
		fy := min(max((a.Y+a.H/2-r.Y)/r.H, 0), 1)
		switch l.side {
		case SideBottom:
			fy = 0
		case SideTop:
			fy = 1
		case SideRight:
			fx = 0
		case SideLeft:
			fx = 1
		}
		return fx, fy, true
	}
	return 0, 0, false
}
