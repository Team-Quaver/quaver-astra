package ui

import (
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// nodeID is the index of a node in its engine's store; 0 is none.
type nodeID uint32

// kind is what a node is.
type kind uint8

const (
	kindBox kind = iota + 1
	kindText
	// kindGroup holds the nodes of a Show, For or Dynamic: it lays out
	// and paints nothing of its own, its children taking its place in its
	// parent, as CSS's display: contents.
	kindGroup
	// kindRun is a Text, Textf, Link or Spans inside a RichText: a run of
	// its paragraph's words, which the paragraph lays out and paints
	// (richtext_compose.go). It is hidden, taking no room of its own.
	kindRun
)

// node is the hot record of an element, what layout, paint and hit
// testing walk. It holds no Go pointers, so that the collector does not
// scan the tree, and what fewer elements need lives in side tables of the
// engine, by id.
type node struct {
	// Layout-hot fields packed into the first 64 bytes (1 cache line).
	next     nodeID
	first    nodeID
	parent   nodeID
	rstyle   uint32
	dirty    uint32
	dirtyKid nodeID
	// The box layout gave the node, relative to its parent's box.
	x, y, w, h float32
	flags      uint16
	kind       kind
	laid       bool
	// deferred says layout gave the node its box (w×h) while it lay
	// outside an enclosing scroll view's clip, deferring arrangement of
	// its children until it enters view or is queried (realize).
	deferred bool
	// hConst says hh (at hpass) does not depend on the node's width, so
	// naturalHeight hits its cache at any width until invalidated.
	hConst bool
	// tight says the node's outer box (w×h) in its parent did not depend on
	// its own content when last laid out, so a dirty descendant stops layout
	// dirty propagation here (a relayout boundary).
	tight bool
	// lifted says the node flies with a Match (match.go): it paints over
	// the rest of its layer, out of the clips and poses around it, and
	// takes the pointer there, not where its parent paints.
	lifted bool
	// The height of its content when it was hw wide was hh, in layout
	// pass hpass (0 for none); a second measured width, when a flex
	// container measures a child at two widths, lives in engine.altHeight.
	hw, hh float32
	hpass  uint32
	ipass  uint32

	// Intrinsic width cache + tree linkage + style + paint fields.
	// imax and imin are the max-content and min-content widths of its
	// content in layout pass ipass, 0 for none (contentWidths).
	imax, imin float32
	last, prev nodeID
	// gen tells apart the elements that had this id: an Element of an
	// earlier one does nothing.
	gen uint32
	// base is the id of the style a widget gives its element, app that
	// of the app's, its Style calls merged, style that of app merged
	// over base, rstyle that of style with the states' styles merged
	// over it, which layout and paint read.
	base, app, style uint32
	// What the node and its subtree painted in the last scene, and where:
	// where its ops, glyphs and stops start, from where its parent's do,
	// and how many there are, and its origin in window DIPs.
	opA, opN, glA, glN, stA, stN int32
	px, py                       float32
	state                        uint8 // stateHover and the others
	// styled tells what the app's style is made of (appStatic and the
	// others).
	styled uint8
	// grp holds the states of the group around the node that it shows
	// the group styles of (groupHover and the others), and whether it is
	// a group or a group's dependent (groupIs, groupDep: groups.go).
	grp        uint8
	paintFlags uint8
	painted    bool
	// lcd tells that it painted on an opaque background, where its
	// glyphs take subpixels (Painter.opaque): what it painted is copied
	// only on one again.
	lcd bool
	// holes is how many holes of web views were painted before it
	// (Painter.holes), 255 for more.
	holes uint8
	// live says the node has a Pose or an Opacity of its own beyond its
	// style's (Element.Pose, live.go): it paints what its motion state
	// shows (paintStyle).
	live bool
}

// What dirtyKid holds in place of a child's id, above every id.
const (
	// dirtyKidSome marks a node with several children to lay out, each for
	// what is in it (mark): nothing says their places changed.
	dirtyKidSome = ^nodeID(0) - 1
	// dirtyKidMany marks a node whose children all lay out again, as one's
	// place among them may have changed (reslot).
	dirtyKidMany = ^nodeID(0)
)

// Flags of a node.
const (
	flagFocusable uint16 = 1 << iota
	flagClickable
	flagHidden
	flagRemoved
	// flagHovers says the node follows the pointer: it has a Hover style or
	// hover handlers.
	flagHovers
	flagTextInput
	flagDisabled
	// flagTip says the node has a tooltip (desc).
	flagTip
	// flagVirtual says the node lays its children out itself, as a
	// virtual list does its rows: x.virt.
	flagVirtual
	// flagMoving says the node's transition tracks move (motion): it
	// paints what they show (paintStyle).
	flagMoving
	// flagEntering says the node comes in from its Enter style.
	flagEntering
	// flagExiting says the node left the view and goes to its Exit
	// style: it takes no room, input or focus, and goes once there.
	flagExiting
	// flagPosed says the node's style has a Pose.
	flagPosed
	// flagOverflows says a node inside it, as last laid out, reaches out
	// of its box, or is posed: hit testing looks inside it for a point
	// outside it.
	flagOverflows
	// flagDragWindow says the node moves the window (DragWindow).
	flagDragWindow
	// flagCollapsing says a Collapse track moves the node (Style.
	// Collapse): leaving, it still takes the room it collapses from.
	flagCollapsing
)

// Flags of a node's last paint (node.paintFlags).
const (
	// paintWhole says that nothing of what it painted was left out for
	// being out of view, so that it can be replayed translated.
	paintWhole uint8 = 1 << iota
	// paintFleeting says that it painted, itself or inside it, masks the
	// atlas kept for that frame alone, as an icon the first time it shows,
	// which the next frame draws over: it paints anew, not copied.
	paintFleeting
	// paintKids says that it painted its children directly into the scene
	// it painted into, rather than skipping them (invisible, faded out,
	// clipped empty) or painting them into a layer: only then are their
	// recorded ranges in prev under this node's base.
	paintKids
)

// nodeExt is what some nodes have: handlers, names and the state of
// widgets.
type nodeExt struct {
	// layers are the layers of the app's style, a node's Style calls,
	// where it has more than one (appLayers); appPing holds two hashOwn
	// slots that mergeLayers ping-pongs between; layersQueued says a binding
	// set one, which merge as the flush ends (queueLayer).
	layers       []uint64
	appPing      [2]uint32
	layersQueued bool

	// run is what a run of a RichText holds besides its text (kindRun).
	run *runExt

	label string
	// labelBy counts the node's Label calls: a binding of one sets the
	// label only while no later call has named the node.
	labelBy uint32
	// placeholderBy counts the node's Placeholder calls, as labelBy
	// counts its Label calls: a binding of one shows its placeholder only
	// while no later call has set another (#4146).
	placeholderBy uint32
	// named says the app gave label (Label, or a Field around the
	// element), which a text input's placeholder then leaves.
	named bool
	role  platform.AccessRole
	value string
	// onClick runs as the node is clicked, or activated from the
	// keyboard; onKey takes keys while it has the focus; onHover hears the
	// pointer enter and leave it; onPointer hears presses, moves and
	// releases on it; onPress hears a press on it begin and end.
	onClick func()
	onKey   func(KeyEvent) bool
	// choose runs before onClick as the node is clicked: what choosing it
	// does as an option of a combobox.
	choose    func()
	onHover   func(bool)
	onPointer func(PointerEvent)
	onPress   func(bool)
	// fingerPans says onPointer only selects text, as a Selectable text's
	// or container's does, chooses a list/table/grid row on press, or opens
	// a menu button's menu as a mouse presses it: a finger pans over it
	// rather than following it (touch.go), as before 1.0. Any other handler
	// given it (OnPointer, Draggable) clears it.
	fingerPans bool
	// onMove hears the pointer move over it, not pressed.
	onMove   func(x, y float32)
	onFocus  func(bool)
	onScroll func(dx, dy float32) bool
	// onMenu opens the node's context menu at a point of the window;
	// menuPress runs as a click opens one on the node or inside it, as a
	// row of a collection is then chosen.
	onMenu    func(at Point, keys bool)
	menuPress func(target nodeID)
	draw      func(p *Painter, r Rect)
	drawOver  func(p *Painter, r Rect)
	// scroll is the offset of a scroll container, content the size of what
	// it scrolls.
	scrollX, scrollY   float32
	contentW, contentH float32
	// scrollsX and scrollsY say which ways it scrolled as laid out last.
	scrollsX, scrollsY bool
	// scrollRTL says it scrolls sideways from the right, as laid out
	// right to left last; endX is as far as it scrolled then, its start.
	scrollRTL bool
	endX      float32
	// followEnd says it keeps its end in view as what it holds grows or
	// it shrinks, while it shows its end (Element.FollowEnd); endY is as
	// far as it scrolled down as last laid out, its end then.
	followEnd bool
	endY      float32
	// appScroll says onScroll is the app's (OnScroll), in place of a
	// list's own wheel, which the notches of a wheel then do not glide.
	appScroll bool
	// under is how far it goes on under the window's inset at the
	// bottom, past where layout ended it (extendUnderBottom).
	under float32
	// underTop is how far it goes on under the window's inset at the
	// top, past where layout started it (extendUnderTop).
	underTop float32
	// over says its toolbar hid the node, as it did not fit, or the
	// lines of the text it is in cut it (inline.go), with flagHidden:
	// they show it again, unless the app hid it since.
	over bool
	// bars is how its scroll bars show (scrollbar.go), nil as the theme
	// says.
	bars *barConf
	// snap is where it rests, if it snaps (Element.ScrollSnap, snap.go).
	snap *snapState
	// rules are the lines drawn for it (Element.Dividers, Element.Debug,
	// rules.go).
	rules *nodeRules
	// overX and overY move what it holds past its ends, as a finger pulls
	// it there and it springs back (touch.go): its own offset, which
	// clamping to its content leaves alone, and a virtual container's too.
	overX, overY float32
	// touch is what it does with fingers beyond presses (touch.go); fx
	// the effect it paints through (Element.Effect, effect.go).
	touch *touchExt
	fx    any // *effectState, whose type apps without effects lack
	// fading is the layer it paints into, faded with what is inside it
	// (group.go), while that overlaps.
	fading *effectState
	// scales are the scales its text and its layer rasterized at, once
	// a transform scaled them (rasterscale.go).
	scales *scaleWatches
	// mask masks it and what is inside it (Element.Mask, mask.go).
	mask masker // *maskState
	// owner is a Show's, For's or Dynamic's, whose nodes go with it.
	owner *reactive.Owner
	// widget is the state of a widget, as a text input's editor.
	widget any
	// scope is the selection of a Selectable container whose widget is
	// another's, as a list's (a plain container's is its widget).
	scope *selScope
	// dir is the direction given to it (Element.Direction): 0 for that
	// of its parent, 1 left to right, 2 right to left.
	dir uint8
	// checked and the range of a slider, for assistive technology.
	min, max, now float64
	// desc describes the node to assistive technology, as its tooltip;
	// tipCut shows the node's text as its tooltip while it is cut
	// (Element.TooltipTruncated).
	desc   string
	tipCut bool
	// textCut is how its text is cut and spaced beyond its style
	// (Element.TruncateMiddle, TruncateStart, PreserveSpaces).
	textCut uint8
	// flow indexes the children of a large monotonic flex container or
	// group for O(log N) hit testing and paint culling (flowindex.go).
	flow *flowIndex
	// drawInk is what its Draw and DrawOver functions painted last,
	// relative to its corner, and drawnInk tells that they painted it
	// (paint_ink.go).
	drawInk  Rect
	drawnInk bool
	// virt lays out the children of a flagVirtual node.
	virt virtualLayout
	// What assistive technology reads of a row of a collection: its
	// place in its set and the set's size, its level in a tree; and the
	// states a node tells beyond its flags (selected, expanded).
	posInSet, setSize, level int
	states                   platform.AccessStates
	// motion is what the node's transitions show while they move
	// (transition.go).
	motion *motionState
	// content is the element's ContentTransition (content.go).
	content contentNode
	// onTabIn runs as Tab or Shift+Tab (back) moves the focus to the
	// node, as a web view's page then takes the keyboard; accessIn adds
	// the nodes assistive technology finds in it beyond its children, as
	// a web view's page, under the node at parent.
	onTabIn  func(back bool)
	accessIn func(t *platform.AccessTree, parent int)
	// focus wakes what read whether the node has the focus, shows it or
	// holds it (Element.Focused, FocusVisible, FocusWithin) as that
	// changes: made as a binding or a memo first reads it (readFocus).
	focus *reactive.Signal[int]
	// keepFocus leaves the focus where it is for a press on the node, as
	// on a token's remove button beside the field's input, which is no
	// stop of Tab. keepFocusIn leaves it for a press on the node or on
	// what is inside it (Element.KeepFocus). keepOpen leaves a menu open
	// as the node, its item, is chosen (Element.KeepOpen).
	keepFocus, keepFocusIn, keepOpen bool
	// access tells assistive technology more of the node, after what the
	// engine tells (Element.Access).
	access func(n *platform.AccessNode)
	// rel tells what names, describes and invalidates the node
	// (Element.LabelledBy, Description, DescribedBy, Invalid,
	// ErrorMessage: an *accessRel, which apps without them do not link).
	rel accessDescriber
	// props tells the states and properties the app gave it for
	// assistive technology (Element.Expanded, Busy, Value and the others:
	// an *accessProps, which apps without them do not link).
	props propsTeller
	// gone runs as the node leaves the window, for what the platform
	// holds of it (a web view's place).
	gone func()
	// material fills the node in place of its background
	// (Element.Material); paintStates says that what it paints read its
	// hover or press (Painter.Hovered), which then repaint it.
	material    Material
	paintStates bool
	// rove marks a group whose members, the elements inside it that take
	// the focus as they come and go, are one stop of Tab, and stop is the
	// member Tab stops at: Tab passes the others, which take the focus
	// from a press or the arrows, as ARIA's roving tab index (skipsTab).
	rove roveKind
	stop nodeID
	// ignore lets the pointer and the keyboard through the node and what
	// is inside it (IgnoreInput); accessHidden leaves them out of what
	// assistive technology reads (AccessHidden), accessDisabled tells it
	// they are unavailable (AccessDisabled).
	ignore, accessHidden, accessDisabled bool
	// accessFold leaves the node itself out of what assistive technology
	// reads, what is inside it shown in its parent's node, which takes
	// its focus, whether it takes it, and its size of set: a table's
	// rows, the table taking the focus as before 1.0 (accessFolder).
	accessFold bool
	// control marks a control of MyGo's own, a slider or a check box with
	// its behavior, which tells assistive technology whether it is read
	// only itself: ReadOnly given to it says nothing (toldReadOnly).
	// pointerOnly says its presses are a gesture of the pointer alone,
	// which assistive technology has no press of (Scrub).
	control, pointerOnly bool
	// lang is the language of the texts inside it (Lang).
	lang string
	// controls are the elements it controls, for assistive technology
	// (Controls).
	controls []Element
	// inline is what a text holding elements lays out with (inline.go).
	inline *inlineText
	// childExit is where the children leaving go in place of their Exit
	// (Element.ChildExit).
	childExit func() cstyle
	// noTab says Tab passes over the node, which takes the focus
	// otherwise (TabStop(false)); group is how its arrows move the focus
	// among the elements inside it, which are one stop of Tab
	// (FocusGroup).
	noTab bool
	group Orientation
	// in is what fewer nodes do with input: hit tests, presses outside,
	// focus leaving, observing, an *inputExt (inputmore.go) behind an
	// interface, so that apps without them link none of it.
	in inputTaker
	// ring is how its focus ring shows (FocusRing, FocusRingOffset,
	// FocusRingColor); undimmed keeps its opacity while it is disabled
	// (DimDisabled(false)).
	ring     *ringOpts
	undimmed bool
	// theme is the theme it and what is inside it show in (Themed).
	theme *Theme
	// zmode says its children painted in z order last (zorder.go).
	zmode bool
	// baseline says the node's baseline is its parent's, whatever its
	// parent aligns by: a check box's label, beside its box.
	baseline bool
	// ownBaseline, when hasBaseline, is where the element's baseline is
	// below its top (Element.Baseline).
	ownBaseline float32
	hasBaseline bool
	// setPlaceholder shows a placeholder in a field of MyGo's own whose
	// element is not the text input itself (Element.Placeholder): a
	// TokenField, a MultiSelect, a ShortcutRecorder.
	setPlaceholder func(string)
}

// propsTeller is what an element tells assistive technology of what the
// app gave it (accessProps), and the cursor that shows over it for it.
type propsTeller interface {
	describe(n *platform.AccessNode)
	cursor() style.CursorShape
}

// textCache is what a text node shaped.
type textCache struct {
	l *text.Layout
	// width is the width it was shaped at.
	width float32
	// tsGen is engine.textStyleGen when color, plain and l.Params's style
	// fields were resolved for this node.
	tsGen uint32
	color style.Color
	ok    bool
	// owned reports that l is private to this node and reused in place via
	// text.System.LayoutInto rather than shared with the layout cache.
	owned bool
	// plain reports that the resolved textStyle has no decorations, custom
	// text stroke/shadow/background or maxLines clipping.
	plain bool
}

// growNodes doubles the capacity of the parallel node tables at once,
// avoiding Go append's 1.25x growth reallocations across five slices
// when mounting large trees.
func (e *engine) growNodes() {
	n := len(e.nodes)
	c := max(cap(e.nodes)*2, 64)
	nodes := make([]node, n, c)
	copy(nodes, e.nodes)
	e.nodes = nodes

	texts := make([]string, n, c)
	copy(texts, e.texts)
	e.texts = texts

	tcache := make([]textCache, n, c)
	copy(tcache, e.tcache)
	e.tcache = tcache

	ext := make([]*nodeExt, n, c)
	copy(ext, e.ext)
	e.ext = ext

	inks := make([]inkCache, n, c)
	copy(inks, e.inks)
	e.inks = inks
}

// alloc returns a new node of kind k, not yet in the tree.
func (e *engine) alloc(k kind) nodeID {
	var id nodeID
	if n := len(e.free); n > 0 {
		id = e.free[n-1]
		e.free = e.free[:n-1]
	} else {
		n := len(e.nodes)
		if n == cap(e.nodes) {
			e.growNodes()
		}
		e.nodes = e.nodes[:n+1]
		e.texts = e.texts[:n+1]
		e.tcache = e.tcache[:n+1]
		e.ext = e.ext[:n+1]
		e.inks = e.inks[:n+1]
		id = nodeID(n)
	}
	gen := e.nodes[id].gen + 1
	e.nodes[id] = node{gen: gen, kind: k, dirty: dirtyLayout | dirtyPaint | dirtyText}
	e.inks[id] = inkCache{}
	e.stats.Made++
	return id
}

// n returns the node of id.
func (e *engine) n(id nodeID) *node { return &e.nodes[id] }

// x returns the side record of id, made on first use.
// overHidden reports whether id's toolbar hides it (nodeExt.over).
func (e *engine) overHidden(id nodeID) bool {
	x := e.ext[id]
	return x != nil && x.over
}

func (e *engine) x(id nodeID) *nodeExt {
	x := e.ext[id]
	if x == nil {
		x = &nodeExt{}
		e.ext[id] = x
	}
	return x
}

// nodeKey returns the key given to id, or nil for none.
func (e *engine) nodeKey(id nodeID) any {
	if len(e.keys) == 0 {
		return nil
	}
	return e.keys[id]
}

// setNodeKey sets id's key, clearing it when k is nil.
func (e *engine) setNodeKey(id nodeID, k any) {
	if k == nil {
		if len(e.keys) > 0 {
			delete(e.keys, id)
		}
		return
	}
	if e.keys == nil {
		e.keys = make(map[nodeID]any)
	}
	e.keys[id] = k
}

// insert links id into parent before before (0 for at the end).
func (e *engine) insert(parent, id, before nodeID) {
	e.link(parent, id, before)
	if e.inline != nil {
		e.inline.moved(parent)
	}
	if e.groups != nil {
		// What moved may be in another group now.
		e.groups.moved(e, id)
	}
	// Up: the parent lays out again, and paints, and every ancestor paints.
	e.mark(parent, dirtyLayout|dirtyPaint|dirtyAccess)
	if extra := e.n(id).dirty &^ (dirtyLayout | dirtyPaint | dirtyText); extra != 0 {
		e.mark(id, extra)
	}
}

// link links id into parent before before, marking nothing: a virtual
// container, which places its rows itself, links them so.
func (e *engine) link(parent, id, before nodeID) {
	n := e.n(id)
	p := e.n(parent)
	n.parent = parent
	n.tight = false
	if n.kind == kindText {
		e.tcache[id].tsGen = 0
	} else if n.first != 0 {
		e.bumpTextStyle()
	}
	if before == 0 {
		n.prev, n.next = p.last, 0
		if p.last != 0 {
			e.n(p.last).next = id
		} else {
			p.first = id
		}
		p.last = id
	} else {
		b := e.n(before)
		n.prev, n.next = b.prev, before
		if b.prev != 0 {
			e.n(b.prev).next = id
		} else {
			p.first = id
		}
		b.prev = id
	}
	e.invalidateFlow(parent)
	if (n.state|p.state)&stateDisabled != 0 {
		// Into a disabled element or out of one.
		e.inheritDisabled(id)
	}
}

// inheritDisabled gives id the disabled state while it or an element it
// is inside is disabled, as what is inside it: their Disabled styles
// apply, and they show no hover or press, as before 1.0 (IsDisabled).
func (e *engine) inheritDisabled(id nodeID) {
	n := e.n(id)
	on := n.flags&flagDisabled != 0 || n.parent != 0 && e.n(n.parent).state&stateDisabled != 0
	if on == (n.state&stateDisabled != 0) {
		return
	}
	if on {
		e.setState(id, stateHover|statePressed, false)
	}
	e.setState(id, stateDisabled, on)
	for c := n.first; c != 0; c = e.n(c).next {
		e.inheritDisabled(c)
	}
}

// unlink takes id out of its parent.
func (e *engine) unlink(id nodeID) {
	if parent := e.detach(id); parent != 0 {
		if e.inline != nil {
			e.inline.moved(parent)
		}
		e.mark(parent, dirtyLayout|dirtyPaint|dirtyAccess)
	}
}

// detach takes id out of its parent, marking nothing, and returns the
// parent.
func (e *engine) detach(id nodeID) nodeID {
	n := e.n(id)
	parent := n.parent
	if parent == 0 {
		return 0
	}
	p := e.n(parent)
	if n.prev != 0 {
		e.n(n.prev).next = n.next
	} else {
		p.first = n.next
	}
	if n.next != 0 {
		e.n(n.next).prev = n.prev
	} else {
		p.last = n.prev
	}
	n.parent, n.prev, n.next = 0, 0, 0
	e.invalidateFlow(parent)
	if u := e.under; u != 0 && e.inside(u, id) {
		// What the pointer is over goes: until it is hit anew, what held
		// it, so that the scroll containers around keep their bars, as
		// the rows a fast scroll makes anew go from under the pointer.
		e.under = parent
	}
	return parent
}

// remove takes id and its subtree out of the tree. The nodes are freed
// once the frame is over, so that what still reads them this frame reads
// them as they were.
func (e *engine) remove(id nodeID) {
	e.unlink(id)
	e.retire(id)
}

func (e *engine) retire(id nodeID) {
	if e.n(id).flags&flagRemoved != 0 {
		// Retired already: once in the list of those to free.
		return
	}
	if d, ok := e.gesture.(*dragger); ok {
		if d.keep(id) {
			return
		}
		// Its record goes with it, and what its closure holds, as the
		// list of DragRows: no drag looks it up again.
		delete(d.sources, id)
	}
	if dr := e.madeDrops(); dr != nil {
		delete(dr.targets, id)
	}
	for c := e.n(id).first; c != 0; {
		// The next sibling first: the cleanups retire runs may take c
		// out of id, which leaves it none.
		next := e.n(c).next
		e.retire(c)
		c = next
	}
	n := e.n(id)
	n.flags |= flagRemoved
	if len(e.barFlashes) > 0 {
		e.clearBarFlash(id)
	}
	if e.groups != nil {
		e.groups.retired(e, id)
	}
	if x := e.ext[id]; x != nil {
		if x.owner != nil {
			x.owner.Dispose()
		}
		if x.gone != nil {
			x.gone()
		}
	}
	if e.focused == id {
		// What follows the focus hears it went nowhere in the next frame
		// (focusGone), not as what holds it is being taken apart.
		e.focused, e.focusLost = 0, true
		if e.wakeFocus != nil {
			// What read where the focus is hears it went: here, where what
			// held it may be cut off already from what is around it, all
			// of them, which is rare.
			e.handle(func() {
				for f, x := range e.ext {
					if x != nil && x.focus != nil && e.n(nodeID(f)).flags&flagRemoved == 0 {
						x.focus.Notify()
					}
				}
			})
		}
		e.mark(e.root, dirtyAccess)
		e.wake()
	}
	if e.hovered == id {
		// The ancestors it leaves are left as the frame ends (rehover).
		e.hovered, e.hoverLost = 0, true
		e.wake()
	}
	if e.pressed == id {
		e.pressed = 0
	}
	if e.spaceHeld == id {
		e.spaceHeld = 0
	}
	if e.under == id {
		e.under = 0
	}
	if e.barOver == id {
		e.barOver, e.barOverAxis = 0, 0
	}
	if e.barDrag.id == id {
		e.setBarDrag(barDrag{})
	}
	e.retired = append(e.retired, id)
	if !e.inFrame && !e.tidyChecked {
		// The first node retired outside a frame since the last
		// recycle asks once whether the window shows: none comes to
		// free it while nothing of the window shows (windowHost.holds).
		e.tidyChecked = true
		e.askTidy()
	}
}

// tidyHost is a host that has the engine tidy (engine.tidy) soon, on
// the main thread, outside any frame and handler.
type tidyHost interface{ tidyLater() }

// askTidy has the host tidy what was retired, if nothing of the window
// shows: a window that shows frees it at its next frame (recycle).
func (e *engine) askTidy() {
	if e.tidyAsked || len(e.retired) == 0 || !e.outOfSight() {
		return
	}
	if t, ok := e.host.(tidyHost); ok {
		e.tidyAsked = true
		t.tidyLater()
	}
}

// tidy frees what a window out of sight let go of since its last frame,
// as a frame would: the nodes retired, and the styles that only they held,
// which restStyles, run next as the window is idle, sweeps at once rather
// than when due. A window
// whose content is made anew out of sight, as an app's state changes
// behind a locked screen, otherwise keeps every element it made until it
// shows again. While a handler or a Dynamic's remaking runs (a nested run
// loop: a modal, a menu), it waits for the next idle.
func (e *engine) tidy() {
	if !e.tidyAsked || e.closed {
		return
	}
	if e.inFrame || e.handling > 0 || e.replacing != 0 {
		if t, ok := e.host.(tidyHost); ok {
			t.tidyLater()
		}
		return
	}
	e.tidyAsked = false
	e.recycle()
}

// recycle frees the nodes retired.
func (e *engine) recycle() {
	e.tidyChecked = false
	if len(e.retired) == 0 {
		return
	}
	hasWidest := len(e.widest) > 0
	hasClips := len(e.clips) > 0
	hasAltH := len(e.altHeight) > 0
	hasKeys := len(e.keys) > 0
	hasDirSigs := len(e.dirSigs) > 0
	if need := len(e.free) + len(e.retired); need > cap(e.free) {
		f := make([]nodeID, len(e.free), max(cap(e.free)*2, need))
		copy(f, e.free)
		e.free = f
	}
	for _, id := range e.retired {
		// A new generation, and removed until made again: Elements of the
		// node it was are no longer valid, though it is free.
		old := &e.nodes[id]
		isText := old.kind == kindText
		gen := old.gen + 1
		*old = node{gen: gen, flags: flagRemoved}
		if isText {
			e.texts[id] = ""
			e.tcache[id] = textCache{}
			if hasWidest {
				delete(e.widest, id)
			}
		}
		if hasClips {
			delete(e.clips, id)
		}
		if hasAltH {
			delete(e.altHeight, id)
		}
		if hasKeys {
			delete(e.keys, id)
		}
		if hasDirSigs {
			delete(e.dirSigs, id)
		}
		if x := e.ext[id]; x != nil {
			if x.dir != 0 {
				e.dirs--
			}
			letGoOfLayers(x)
		}
		e.ext[id] = nil
		e.free = append(e.free, id)
	}
	e.retired = e.retired[:0]
}

// mark notes that id must do bits again, and that its ancestors have a
// node inside them that must: one word written per ancestor, stopping at
// the first that knows already.
func (e *engine) mark(id nodeID, bits uint32) {
	if id == 0 {
		return
	}
	if e.access {
		// What assistive technology reads of id and of what holds it may
		// have changed with anything marked: the walk of the next tree
		// makes it anew, and takes what is inside nodes marked nothing from
		// the last (accessReuse).
		e.markAccess(id)
	}
	if bits&dirtyAccess != 0 {
		// What assistive technology reads is the window's tree, which
		// the engine makes again and compares with the one it told
		// (tellAccess): it notes it.
		bits &^= dirtyAccess
		e.accessDirty = true
		if bits == 0 {
			if e.access {
				e.wake()
			}
			return
		}
	}
	n := e.n(id)
	if e.painting {
		e.paintMarks = append(e.paintMarks, paintMark{id, n.gen, bits})
	}
	wasLay := n.dirty & (dirtyLayout | dirtyLayout<<16)
	n.dirty |= bits
	// Layout: the ancestors lay out again too, as their size may follow
	// their children's.
	up := bits << 16
	if bits&dirtyRedraw != 0 {
		// The ancestors paint again as for dirtyPaint.
		up = up&^(dirtyRedraw<<16) | dirtyPaint<<16
	}
	lay := bits & dirtyLayout
	if lay != 0 && (n.ipass != 0 || n.hpass != 0) {
		n.ipass, n.hpass, n.hConst = 0, 0, false
		if e.altHeight != nil {
			delete(e.altHeight, id)
		}
	}
	// If id itself is a relayout boundary whose own style/visibility did not
	// change (restyle and hide clear n.tight), its outer box in its parent
	// cannot change: queue id directly and stop layout dirty propagation here.
	if lay != 0 && n.parent != 0 && n.tight && !n.deferred && n.laid && e.insets.Bottom == 0 &&
		n.flags&(flagVirtual|flagHidden|flagExiting|flagMoving|flagEntering|flagCollapsing) == 0 {
		if x := e.ext[id]; x == nil || (x.widget == nil && x.snap == nil) {
			if wasLay == 0 {
				e.tightDirty = append(e.tightDirty, id)
			}
			lay = 0
			up &^= dirtyLayout << 16
			for q := n.parent; q != 0; q = e.nodes[q].parent {
				qn := &e.nodes[q]
				if qn.ipass == 0 && qn.hpass == 0 {
					break
				}
				qn.ipass, qn.hpass, qn.hConst = 0, 0, false
				if e.altHeight != nil {
					delete(e.altHeight, q)
				}
			}
			if up == 0 {
				return
			}
		}
	}
	child := id
	for p := n.parent; p != 0; p = e.nodes[p].parent {
		pn := &e.nodes[p]
		if lay != 0 && pn.flags&flagVirtual != 0 {
			// A virtual container places its rows itself, at sizes that
			// do not follow theirs: a row laid out anew has it place its
			// rows again (dirtyWindow), and its ancestors do not lay out.
			// While it is placing them, it lays out what changes then.
			lay = 0
			up &^= dirtyLayout << 16
			pn.dirty |= up
			if p != e.windowing {
				pn.dirty |= dirtyWindow
				up |= dirtyWindow << 16
			}
			child = p
			continue
		}
		if lay != 0 && (pn.tight && !pn.deferred && pn.laid && pn.dirty&dirtyLayout == 0 && e.insets.Bottom == 0 &&
			pn.flags&(flagVirtual|flagHidden|flagExiting|flagMoving|flagEntering|flagCollapsing) == 0 || e.isTightBoundary(p)) {
			if pn.dirty&(dirtyLayout<<16) == 0 {
				pn.dirtyKid = child
				e.tightDirty = append(e.tightDirty, p)
			} else if pn.dirtyKid != child && pn.dirtyKid != dirtyKidMany {
				pn.dirtyKid = dirtyKidSome
			}
			pn.dirty |= up
			// Clear cached intrinsic/height measurements on this boundary and
			// any ancestors (e.g. fitContent measures e.root at inf).
			pn.ipass, pn.hpass, pn.hConst = 0, 0, false
			if e.altHeight != nil {
				delete(e.altHeight, p)
			}
			for q := pn.parent; q != 0; q = e.nodes[q].parent {
				qn := &e.nodes[q]
				if qn.ipass == 0 && qn.hpass == 0 {
					break
				}
				qn.ipass, qn.hpass, qn.hConst = 0, 0, false
				if e.altHeight != nil {
					delete(e.altHeight, q)
				}
			}
			lay = 0
			up &^= dirtyLayout << 16
			if up == 0 {
				break
			}
			child = p
			continue
		}
		if lay != 0 {
			if pn.ipass != 0 || pn.hpass != 0 {
				pn.ipass, pn.hpass, pn.hConst = 0, 0, false
				if e.altHeight != nil {
					delete(e.altHeight, p)
				}
			}
			if pn.dirty&(dirtyLayout<<16) == 0 {
				pn.dirtyKid = child
			} else if pn.dirtyKid != child && pn.dirtyKid != dirtyKidMany {
				pn.dirtyKid = dirtyKidSome
			}
		}
		// A group (Show, For, Dynamic), an unlaid node, or a deferred node
		// still carries its own dirty bits even while its parent is clean,
		// so its bits tell nothing of what is marked above.
		if pn.dirty&up == up && (lay == 0 || pn.dirtyKid == child || pn.dirtyKid >= dirtyKidSome) && pn.kind != kindGroup && pn.laid && !pn.deferred {
			if lay != 0 {
				for q := pn.parent; q != 0; q = e.nodes[q].parent {
					qn := &e.nodes[q]
					if qn.ipass == 0 && qn.hpass == 0 {
						break
					}
					qn.ipass, qn.hpass, qn.hConst = 0, 0, false
					if e.altHeight != nil {
						delete(e.altHeight, q)
					}
				}
				// Layout deferred a box around p with the bits marked
				// in it, and arranged what holds the box, which forgot
				// them: what holds the box must measure it again.
				if d := e.deferredAround(p); d != 0 {
					p, child = d, d
					continue
				}
			}
			break
		}
		pn.dirty |= up
		child = p
	}
	e.wake()
}

// deferredAround returns the deferred box that holds id within the chain
// of its ancestors marked as holding a node to lay out, or 0. Only layout
// leaves those bits on what it does not arrange.
func (e *engine) deferredAround(id nodeID) nodeID {
	for q := e.nodes[id].parent; q != 0; q = e.nodes[q].parent {
		qn := &e.nodes[q]
		if qn.deferred {
			return q
		}
		if qn.dirty&(dirtyLayout<<16) == 0 {
			return 0
		}
	}
	return 0
}

// markAccess marks id, and the nodes holding it as holding it, for the
// walk of the next tree assistive technology reads (accessReuse).
func (e *engine) markAccess(id nodeID) {
	n := e.n(id)
	n.dirty |= dirtyAccess
	for p := n.parent; p != 0; p = e.nodes[p].parent {
		pn := &e.nodes[p]
		if pn.dirty&(dirtyAccess<<16) != 0 {
			break
		}
		pn.dirty |= dirtyAccess << 16
	}
}

// markTree marks id and every node inside it.
func (e *engine) markTree(id nodeID, bits uint32) {
	e.mark(id, bits)
	bits &^= dirtyAccess
	if e.access {
		bits |= dirtyAccess
	}
	both := bits | bits<<16
	if bits&dirtyLayout != 0 {
		e.markTreeLayout(id, both)
		e.nodes[id].dirty |= bits << 16
		e.nodes[id].dirtyKid = dirtyKidMany
		return
	}
	e.markTreeOther(id, both)
	e.nodes[id].dirty |= bits << 16
}

func (e *engine) markTreeLayout(id nodeID, both uint32) {
	nodes := e.nodes
	hasAlt := e.altHeight != nil
	for c := nodes[id].first; c != 0; c = nodes[c].next {
		cn := &nodes[c]
		cn.dirty |= both
		cn.dirtyKid = dirtyKidMany
		cn.ipass, cn.hpass, cn.hConst, cn.tight = 0, 0, false, false
		if hasAlt {
			delete(e.altHeight, c)
		}
		if cn.first != 0 {
			e.markTreeLayout(c, both)
		}
	}
}

func (e *engine) markTreeOther(id nodeID, both uint32) {
	nodes := e.nodes
	for c := nodes[id].first; c != 0; c = nodes[c].next {
		cn := &nodes[c]
		cn.dirty |= both
		if cn.first != 0 {
			e.markTreeOther(c, both)
		}
	}
}

// setStyle sets the style of id.
func (e *engine) setStyle(id nodeID, s uint32) {
	if inspectorBuilt && e.insp != nil {
		s = e.insp.styled(id, s)
	}
	n := e.n(id)
	if n.style == s {
		return
	}
	n.style = s
	if e.groups != nil {
		// It joins its group's dependents, or leaves them.
		e.groups.restyled(e, id)
	}
	e.restyle(id)
}

// restyle resolves the style of id with its states, and marks what the
// change needs.
func (e *engine) restyle(id nodeID) {
	n := e.n(id)
	if n.kind == kindRun {
		// Its paragraph paints its words.
		e.inline.runChanged(id)
	}
	if n.flags&flagExiting != 0 {
		// Leaving: it goes to its Exit whatever its states.
		return
	}
	states := n.states()
	if inspectorBuilt && e.insp != nil {
		states |= uint16(e.insp.forced(id))
	}
	r := e.styles.resolve(n.style, states, e.styles.logical && e.rtlAt(id))
	if states&uint16(stateDisabled) != 0 {
		if x := e.ext[id]; x != nil && x.undimmed {
			r = e.undim(id, r, states)
		} else if n.flags&flagDisabled != 0 {
			r = e.dimDisabled(id, r)
		}
	}
	if r == n.rstyle {
		return
	}
	e.stats.Restyled++
	was := n.rstyle
	a, b := e.styles.get(was), e.styles.get(r)
	n.rstyle = r
	// A cursor of its own shows over it, over its parent's: the pointer
	// finds it.
	if b.Hover != nil || b.Cursor != 0 || e.styles.get(n.style).Hover != nil {
		n.flags |= flagHovers
	}
	if b.Transition != nil && e.motion == nil {
		// The code that animates, which apps without transitions do not
		// link (TransitionValue).
		e.motion = b.Transition.motion()
	}
	if b.Exit != nil {
		e.hasExit = true
	}
	if e.motion != nil && (b.Transition != nil || n.flags&flagMoving != 0) {
		// What its transition animates paints from what it showed.
		e.motion.restyled(e, id, a, b)
	}
	if n.live && n.flags&flagMoving == 0 {
		// Its own Pose and Opacity go over its new style.
		e.relive(e, id, b)
	}
	if b.ZIndex != 0 || b.Position == style.Sticky {
		e.noteOrder(id, b)
	}
	if e.hasFlow && (b.Shadow != a.Shadow || b.Shadows != a.Shadows || b.Blur != a.Blur || b.ZIndex != a.ZIndex || b.Position != a.Position || b.posed() != a.posed()) {
		e.invalidateFlow(n.parent)
	}
	if b.posed() {
		n.flags |= flagPosed
		if a.Pose != b.Pose || a.Transforms != b.Transforms {
			// Posed, it may reach out of its ancestors' boxes, as laid
			// out last: hit testing looks for it there.
			e.overflowUp(id)
		}
	} else if x := e.ext[id]; x == nil || x.motion == nil || x.motion.drag == nil && (x.motion.live == nil || !x.motion.live.posed) {
		n.flags &^= flagPosed
	}
	if b.Invisible && !a.Invisible && e.focused != 0 && e.within(e.focused, id) {
		// Invisible, it takes the focus no more, as Hidden.
		e.setFocus(0, false)
	}
	if a.Cursor != b.Cursor && (n.state&stateHover != 0 || e.within(e.hovered, id)) {
		// The pointer shows the cursor it set, or no more: as a drag
		// grabs, or a control disables, under the pointer that does not move.
		e.updateCursor()
	}
	d := e.styles.diff(was, r)
	if a.ZIndex != b.ZIndex {
		// What paints over the web views changed: they look again.
		e.moved++
	}
	if reposes(a, b) {
		// What is inside it paints faded or posed anew, and what follows
		// boxes, as web views, looks again.
		e.moved++
		e.repose(id)
	}
	if d&dirtyLayout != 0 {
		// Own layout-affecting style (including inherited text metrics) changed:
		// its box in its parent may change.
		n.tight = false
		defer e.reslot(id)
	}
	if d&(dirtyInherit|dirtyText) != 0 {
		e.bumpTextStyle()
	}
	// A text has none inside it to inherit but the elements in its lines.
	inherited := n.kind != kindText || n.first != 0
	if d&dirtyInherit != 0 && d&dirtyText == 0 {
		// Only colors and lines the texts inside inherit: they paint
		// again, and lay out nothing.
		e.recolor(id)
		if inherited {
			e.markTree(id, dirtyPaint)
			e.mark(id, d&^dirtyInherit)
			return
		}
	} else if d&dirtyInherit != 0 && inherited {
		e.markTree(id, dirtyText|dirtyLayout|dirtyPaint|d&dirtyAccess)
		return
	}
	d &^= dirtyInherit
	if d&dirtyPaint != 0 && e.layered(id) {
		// Its layer renders again as its look changes (paintLayer
		// compares it), and not as its pose or its opacity does.
		d = d&^dirtyPaint | dirtyRedraw
	}
	e.mark(id, d)
}

// reslot has the parent of id, whose style changed what places it
// among its siblings (its margins, its alignment, its offsets), lay out
// all its children as id is laid out next, not id alone in its place
// (tryFastArrange): id's own layout bit tells this from a change of
// what is in it, as a text's words.
func (e *engine) reslot(id nodeID) {
	if p := e.n(id).parent; p != 0 && layoutDirty(e.n(p)) {
		e.n(p).dirtyKid = dirtyKidMany
	}
}

// reposes reports whether a change of style from a to b changes the
// pose or the opacity the element and what is inside it paint with
// (repose), which lays nothing out.
func reposes(a, b *cstyle) bool {
	if a.Opacity != b.Opacity {
		return true
	}
	if (a.set[1]|b.set[1])&poseUnitsMask1 == 0 {
		return false
	}
	return a.Transforms != b.Transforms || a.Pose != b.Pose
}

// repose has id paint anew, with what is inside it, as its pose or its
// opacity, which what is inside it paints with, changed.
func (e *engine) repose(id nodeID) {
	if e.layered(id) {
		// In a layer, which takes its pose and opacity, what is inside
		// it paints the same (effect.go).
		e.mark(id, dirtyRedraw)
	} else {
		e.markTree(id, dirtyPaint)
	}
}

// overflowUp notes on id's ancestors that something inside them may
// reach out of their boxes (flagOverflows), as a pose or a transition
// moves it without laying them out: the next layout of each tells anew.
func (e *engine) overflowUp(id nodeID) {
	for p := e.n(id).parent; p != 0; p = e.n(p).parent {
		e.n(p).flags |= flagOverflows
		if x := e.ext[p]; x != nil && x.flow != nil {
			x.flow.valid = false
		}
	}
}

// layered reports whether id rendered into a layer of its own, which
// keeps what it renders while only how the layer shows changes.
func (e *engine) layered(id nodeID) bool {
	xe := e.ext[id]
	return xe != nil && (xe.fx != nil && layerDrawn(xe.fx) || xe.fading != nil && xe.fading.drawn)
}

// recolor updates the color the texts in id's subtree keep with their
// shaping, after the color they inherit changed.
func (e *engine) recolor(id nodeID) {
	n := e.n(id)
	if n.kind == kindText {
		if tc := &e.tcache[id]; tc.ok {
			tc.color = e.textStyleOf(id).color
		}
		return
	}
	for c := n.first; c != 0; c = e.n(c).next {
		e.recolor(c)
	}
}

// setState turns states of id on or off.
func (e *engine) setState(id nodeID, states uint8, on bool) {
	if id == 0 {
		return
	}
	n := e.n(id)
	s := n.state &^ states
	if on {
		s |= states
	}
	if s == n.state {
		return
	}
	was := n.state
	n.state = s
	if states&(stateHover|statePressed) != 0 {
		e.statesRead(id, states)
	}
	e.restyle(id)
	if e.groups != nil {
		// A group's dependents follow its states.
		e.groups.changed(e, id, was, s)
	}
	if x := e.ext[id]; x != nil && x.onPress != nil && states&statePressed != 0 {
		down := on
		e.handle(func() { x.onPress(down) })
	}
}

// style returns the resolved style of id.
func (e *engine) style(id nodeID) *cstyle { return e.styles.get(e.n(id).rstyle) }

// hides reports whether id hides what is in it: a run of a RichText (a
// Link, or a RichText inside another) is a hidden node whose words its
// paragraph shows, so it hides only when the app hid it (Element.Hidden).
func (e *engine) hides(id nodeID) bool {
	n := e.n(id)
	if n.kind == kindRun {
		x := e.ext[id]
		return x != nil && x.run != nil && x.run.off
	}
	return n.flags&flagHidden != 0
}

// visible reports whether id and its ancestors are not hidden.
func (e *engine) shown(id nodeID) bool {
	for ; id != 0; id = e.n(id).parent {
		if e.n(id).flags&(flagHidden|flagRemoved|flagExiting) != 0 {
			return false
		}
	}
	return true
}

// absRect returns the box of id in window DIPs, scrolls applied.
func (e *engine) absRect(id nodeID) Rect {
	e.realizeAncestors(id)
	n := e.n(id)
	if n.kind == kindRun && e.inline != nil {
		// Around its words, in its paragraph.
		return e.inline.runRect(id)
	}
	x, y := n.x, n.y
	for p := n.parent; p != 0; p = e.n(p).parent {
		pn := e.n(p)
		x += pn.x
		y += pn.y
		if xe := e.ext[p]; xe != nil {
			x -= xe.scrollX + xe.overX
			y -= xe.scrollY + xe.overY
		}
	}
	if len(e.stickies) > 0 {
		// Where the scroll containers around them hold sticky elements.
		for a := id; a != 0; a = e.n(a).parent {
			if e.isSticky(a) {
				dx, dy := e.stickyShift(a)
				x, y = x+dx, y+dy
			}
		}
	}
	return Rect{x, y, n.w, n.h}
}
