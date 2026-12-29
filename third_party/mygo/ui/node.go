package ui

import (
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	sa "github.com/egoist/mygo/internal/styleattr"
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
	// dirtyKidSome marks a node with several children to lay out (tracked in
	// engine.dirtyLists, up to maxDirtyKids), each for what is in it (mark):
	// nothing says their places changed.
	dirtyKidSome = ^nodeID(0) - 1
	// dirtyKidMany marks a node whose children all lay out again, as one's
	// place among them may have changed (reslot).
	dirtyKidMany = ^nodeID(0)
	// paintDirtyMany marks that multiple nodes or an unknown set became
	// paint-dirty since the last paint, disqualifying single-node paint patch.
	paintDirtyMany = ^nodeID(0)
	maxDirtyKids   = 16
)

// dirtyKidList records up to maxDirtyKids distinct layout-dirty direct
// children of parent when parent's dirtyKid == dirtyKidSome.
type dirtyKidList struct {
	parent nodeID
	n      uint8
	kids   [maxDirtyKids]nodeID
}

func (e *engine) notePaintDirty(id nodeID) {
	if e.paintDirty == 0 {
		e.paintDirty = id
	} else if e.paintDirty != id {
		e.paintDirty = paintDirtyMany
	}
}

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

// nodeExt is the compact hot side-record for interactive, labelled, layered or
// stateful nodes (128 bytes, ptrdata 88 bytes). Cold/rare groups live in lazy
// sub-structs (scroll, acc, more) so common elements such as Button, Row and
// layered-style boxes pay only 128 bytes instead of 704+.
type nodeExt struct {
	// layers are the layers of the app's style, a node's Style calls,
	// where it has more than one (appLayers).
	layers []uint64
	label  string
	// onClick runs as the node is clicked, or activated from the keyboard.
	onClick func()
	// widget is the state of a widget, as a text input's editor.
	widget any
	// scroll holds scroll container and virtual layout state, allocated lazily.
	scroll *scrollExt
	// acc holds cold accessibility, ARIA, range, tooltip and placeholder state,
	// allocated lazily.
	acc *accessExt
	// more holds rare handlers, draw callbacks, effects, motion, focus, inline
	// text, themes and layout metadata, allocated lazily.
	more *moreExt

	// --- Non-pointer scalar fields (not scanned by GC) ---

	// appPing holds two hashOwn slots that mergeLayers ping-pongs between.
	appPing [2]uint32
	// labelBy counts the node's Label calls: a binding of one sets the
	// label only while no later call has named the node.
	labelBy uint32
	// states are the states a node tells beyond its flags (selected, expanded).
	states platform.AccessStates
	role   platform.AccessRole
	// dir is the direction given to it (Element.Direction): 0 for that
	// of its parent, 1 left to right, 2 right to left.
	dir uint8
	// layersQueued says a binding set one, which merge as the flush ends
	// (queueLayer).
	layersQueued bool
	// named says the app gave label (Label, or a Field around the
	// element), which a text input's placeholder then leaves.
	named bool
	// fingerPans says onPointer only selects text, as a Selectable text's
	// or container's does, chooses a list/table/grid row on press, or opens
	// a menu button's menu as a mouse presses it: a finger pans over it
	// rather than following it (touch.go), as before 1.0. Any other handler
	// given it (OnPointer, Draggable) clears it.
	fingerPans bool
	// over says its toolbar hid the node, as it did not fit, or the
	// lines of the text it is in cut it (inline.go), with flagHidden:
	// they show it again, unless the app hid it since.
	over bool
	// tipCut shows the node's text as its tooltip while it is cut
	// (Element.TooltipTruncated).
	tipCut bool
	// keepFocus leaves the focus where it is for a press on the node, as
	// on a token's remove button beside the field's input, which is no
	// stop of Tab. keepFocusIn leaves it for a press on the node or on
	// what is inside it (Element.KeepFocus). keepOpen leaves a menu open
	// as the node, its item, is chosen (Element.KeepOpen).
	keepFocus, keepFocusIn, keepOpen bool
	// paintStates says that what it paints read its hover or press
	// (Painter.Hovered), which then repaint it.
	paintStates bool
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
	// noTab says Tab passes over the node, which takes the focus
	// otherwise (TabStop(false)).
	noTab bool
	// undimmed keeps its opacity while it is disabled (DimDisabled(false)).
	undimmed bool
	// zmode says its children painted in z order last (zorder.go).
	zmode bool
	// baseline says the node's baseline is its parent's, whatever its
	// parent aligns by: a check box's label, beside its box.
	baseline bool
}

// scrollExt holds scroll container and virtual layout state (lazily allocated).
type scrollExt struct {
	// bars is how its scroll bars show (scrollbar.go), nil as the theme
	// says.
	bars *barConf
	// snap is where it rests, if it snaps (Element.ScrollSnap, snap.go).
	snap     *snapState
	onScroll func(dx, dy float32) bool
	// virt lays out the children of a flagVirtual node.
	virt virtualLayout

	// scroll is the offset of a scroll container, content the size of what
	// it scrolls.
	scrollX, scrollY   float32
	contentW, contentH float32
	// endX is as far as it scrolled sideways from the right last; endY is
	// as far as it scrolled down as last laid out, its end then.
	endX, endY float32
	// under is how far it goes on under the window's inset at the
	// bottom, past where layout ended it (extendUnderBottom).
	under float32
	// underTop is how far it goes on under the window's inset at the
	// top, past where layout started it (extendUnderTop).
	underTop float32
	// overX and overY move what it holds past its ends, as a finger pulls
	// it there and it springs back (touch.go): its own offset, which
	// clamping to its content leaves alone, and a virtual container's too.
	overX, overY float32
	// scrollsX and scrollsY say which ways it scrolled as laid out last.
	scrollsX, scrollsY bool
	// scrollRTL says it scrolls sideways from the right, as laid out
	// right to left last.
	scrollRTL bool
	// followEnd says it keeps its end in view as what it holds grows or
	// it shrinks, while it shows its end (Element.FollowEnd).
	followEnd bool
	// appScroll says onScroll is the app's (OnScroll), in place of a
	// list's own wheel, which the notches of a wheel then do not glide.
	appScroll bool
}

// accessExt holds cold accessibility, ARIA, range, tooltip and placeholder
// state (lazily allocated).
type accessExt struct {
	value string
	// desc describes the node to assistive technology, as its tooltip.
	desc string
	// lang is the language of the texts inside it (Lang).
	lang string
	// controls are the elements it controls, for assistive technology
	// (Controls).
	controls []Element
	// accessIn adds the nodes assistive technology finds in it beyond its
	// children, as a web view's page, under the node at parent.
	accessIn func(t *platform.AccessTree, parent int)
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
	// setPlaceholder shows a placeholder in a field of MyGo's own whose
	// element is not the text input itself (Element.Placeholder): a
	// TokenField, a MultiSelect, a ShortcutRecorder.
	setPlaceholder func(string)

	// checked and the range of a slider, for assistive technology.
	min, max, now float64
	// setRange sets an absolute value from assistive technology.
	setRange func(float64)
	// What assistive technology reads of a row of a collection: its
	// place in its set and the set's size, its level in a tree.
	posInSet, setSize, level int
	// placeholderBy counts the node's Placeholder calls, as labelBy
	// counts its Label calls.
	placeholderBy uint32
}

// moreExt holds secondary handlers, custom draw, visual effects, motion,
// focus, inline text, themes and rare layout metadata (lazily allocated).
type moreExt struct {
	// run is what a run of a RichText holds besides its text (kindRun).
	run   *runExt
	onKey func(KeyEvent) bool
	// choose runs before onClick as the node is clicked: what choosing it
	// does as an option of a combobox.
	choose    func()
	onHover   func(bool)
	onPointer func(PointerEvent)
	onPress   func(bool)
	// onMove hears the pointer move over it, not pressed.
	onMove  func(x, y float32)
	onFocus func(bool)
	// onMenu opens the node's context menu at a point of the window;
	// menuPress runs as a click opens one on the node or inside it, as a
	// row of a collection is then chosen.
	onMenu    func(at Point, keys bool)
	menuPress func(target nodeID)
	draw      func(p *Painter, r Rect)
	drawOver  func(p *Painter, r Rect)
	// rules are the lines drawn for it (Element.Dividers, Element.Debug,
	// rules.go).
	rules *nodeRules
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
	// scope is the selection of a Selectable container whose widget is
	// another's, as a list's (a plain container's is its widget).
	scope *selScope
	// flow indexes the children of a large monotonic flex container or
	// group for O(log N) hit testing and paint culling (flowindex.go).
	flow *flowIndex
	// motion is what the node's transitions show while they move
	// (transition.go).
	motion *motionState
	// content is the element's ContentTransition (content.go).
	content contentNode
	// onTabIn runs as Tab or Shift+Tab (back) moves the focus to the
	// node, as a web view's page then takes the keyboard.
	onTabIn func(back bool)
	// focus wakes what read whether the node has the focus, shows it or
	// holds it (Element.Focused, FocusVisible, FocusWithin) as that
	// changes: made as a binding or a memo first reads it (readFocus).
	focus *reactive.Signal[int]
	// gone runs as the node leaves the window, for what the platform
	// holds of it (a web view's place).
	gone func()
	// material fills the node in place of its background
	// (Element.Material).
	material Material
	// inline is what a text holding elements lays out with (inline.go).
	inline *inlineText
	// childExit is where the children leaving go in place of their Exit
	// (Element.ChildExit).
	childExit func() cstyle
	// in is what fewer nodes do with input: hit tests, presses outside,
	// focus leaving, observing, an *inputExt (inputmore.go) behind an
	// interface, so that apps without them link none of it.
	in inputTaker
	// ring is how its focus ring shows (FocusRing, FocusRingOffset,
	// FocusRingColor).
	ring *ringOpts
	// theme is the theme it and what is inside it show in (Themed).
	theme *Theme

	// drawInk is what its Draw and DrawOver functions painted last,
	// relative to its corner (paint_ink.go).
	drawInk Rect
	// ownBaseline, when hasBaseline, is where the element's baseline is
	// below its top (Element.Baseline).
	ownBaseline float32
	// stop is the member of a roving tab index group that Tab stops at.
	stop nodeID
	// textCut is how its text is cut and spaced beyond its style
	// (Element.TruncateMiddle, TruncateStart, PreserveSpaces).
	textCut uint8
	// rove marks a group whose members, the elements inside it that take
	// the focus as they come and go, are one stop of Tab (skipsTab).
	rove roveKind
	// group is how its arrows move the focus among the elements inside it,
	// which are one stop of Tab (FocusGroup).
	group Orientation
	// drawnInk tells that Draw and DrawOver painted drawInk (paint_ink.go).
	drawnInk bool
	// hasBaseline says ownBaseline is set (Element.Baseline).
	hasBaseline bool
}

// Read-only zero sentinels for nodeExt's lazy sub-structs. Every nodeExt starts
// pointing to these sentinels so reads across ui/ dereference x.scroll.field,
// x.acc.field and x.more.field directly with no nil check and no getter call.
// Writes MUST go through scrollOf, accOf or moreOf (or guard against != &empty*).
var (
	emptyScroll scrollExt
	emptyAcc    accessExt
	emptyMore   moreExt
)

//go:noinline
func (x *nodeExt) scrollOf() *scrollExt {
	if x.scroll == &emptyScroll {
		x.scroll = &scrollExt{}
	}
	return x.scroll
}

//go:noinline
func (x *nodeExt) accOf() *accessExt {
	if x.acc == &emptyAcc {
		x.acc = &accessExt{}
	}
	return x.acc
}

//go:noinline
func (x *nodeExt) moreOf() *moreExt {
	if x.more == &emptyMore {
		x.more = &moreExt{}
	}
	return x.more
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
	e.treeGen++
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

// maxFreeExt bounds the pooled 128-byte nodeExt records kept per engine so
// steady virtual list scrolling and jumps recycle them with at most 8 KB of
// retention while active; idle windows and closed engines release freeExt
// completely.
const maxFreeExt = 64

func (e *engine) x(id nodeID) *nodeExt {
	x := e.ext[id]
	if x == nil {
		if n := len(e.freeExt); n > 0 {
			x = e.freeExt[n-1]
			e.freeExt[n-1] = nil
			e.freeExt = e.freeExt[:n-1]
		} else {
			x = &nodeExt{scroll: &emptyScroll, acc: &emptyAcc, more: &emptyMore}
		}
		e.ext[id] = x
	}
	return x
}

// nodeKey returns the key given to id, or nil for none.
func (e *engine) nodeKey(id nodeID) any {
	if id == 0 {
		return nil
	}
	if len(e.keys) > 0 {
		if k := e.keys[id]; k != nil {
			return k
		}
	}
	if p := e.n(id).parent; p != 0 && e.n(p).flags&flagVirtual != 0 {
		if px := e.ext[p]; px != nil {
			if h, ok := px.scroll.virt.(virtualRowHost); ok {
				return h.rowKey(id)
			}
		}
	}
	return nil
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
	e.hitDirty = true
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
	if n.kind == kindText {
		e.tcache[id].tsGen = 0
	} else if n.first != 0 {
		e.bumpTextStyle()
	}
	e.relink(parent, id, before)
}

// relink links id into parent before before without bumping textStyleGen:
// for reordering siblings within the same parent.
func (e *engine) relink(parent, id, before nodeID) {
	n := e.n(id)
	p := e.n(parent)
	n.parent = parent
	n.tight = false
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
		e.hitDirty = true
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
	if n.dirtyKid == dirtyKidSome {
		e.dropDirtyKids(id)
		n.dirtyKid = 0
	}
	e.hitDirty = true
	if len(e.barFlashes) > 0 {
		e.clearBarFlash(id)
	}
	if e.groups != nil {
		e.groups.retired(e, id)
	}
	if x := e.ext[id]; x != nil && x.more != &emptyMore {
		if x.more.owner != nil {
			x.more.owner.Dispose()
		}
		if x.more.gone != nil {
			x.more.gone()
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
					if x != nil && x.more.focus != nil && e.n(nodeID(f)).flags&flagRemoved == 0 {
						x.more.focus.Notify()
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
	e.treeGen++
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
	clear(e.freeExt)
	e.freeExt = nil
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
			if len(e.freeExt) < maxFreeExt {
				*x = nodeExt{scroll: &emptyScroll, acc: &emptyAcc, more: &emptyMore}
				e.freeExt = append(e.freeExt, x)
			}
			e.ext[id] = nil
		}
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
	if bits&(dirtyPaint|dirtyRedraw) != 0 {
		e.notePaintDirty(id)
	}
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
		if x := e.ext[id]; x == nil || (x.widget == nil && x.scroll.snap == nil) {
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
				if pn.dirtyKid == dirtyKidSome {
					e.dropDirtyKids(p)
				}
				pn.dirtyKid = child
				e.tightDirty = append(e.tightDirty, p)
			} else if pn.dirtyKid != child && pn.dirtyKid != dirtyKidMany {
				e.addDirtyKid(p, pn, child)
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
				if pn.dirtyKid == dirtyKidSome {
					e.dropDirtyKids(p)
				}
				pn.dirtyKid = child
			} else if pn.dirtyKid != child && pn.dirtyKid != dirtyKidMany {
				e.addDirtyKid(p, pn, child)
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

// addDirtyKid records child as an additional dirty direct child of parent,
// promoting parent.dirtyKid from a single id to dirtyKidSome (tracking up to
// maxDirtyKids ids in e.dirtyLists) and to dirtyKidMany once exceeded.
func (e *engine) addDirtyKid(parent nodeID, pn *node, child nodeID) {
	if pn.dirtyKid != dirtyKidSome {
		first := pn.dirtyKid
		pn.dirtyKid = dirtyKidSome
		for i := range e.dirtyLists {
			if e.dirtyLists[i].parent == parent {
				e.dirtyLists[i] = dirtyKidList{parent: parent, n: 2, kids: [maxDirtyKids]nodeID{first, child}}
				return
			}
		}
		e.dirtyLists = append(e.dirtyLists, dirtyKidList{parent: parent, n: 2, kids: [maxDirtyKids]nodeID{first, child}})
		return
	}
	for i := range e.dirtyLists {
		dl := &e.dirtyLists[i]
		if dl.parent != parent {
			continue
		}
		for j := range int(dl.n) {
			if dl.kids[j] == child {
				return
			}
		}
		if int(dl.n) < maxDirtyKids {
			dl.kids[dl.n] = child
			dl.n++
			return
		}
		last := len(e.dirtyLists) - 1
		e.dirtyLists[i] = e.dirtyLists[last]
		e.dirtyLists = e.dirtyLists[:last]
		pn.dirtyKid = dirtyKidMany
		return
	}
	pn.dirtyKid = dirtyKidMany
}

// dropDirtyKids removes any multi-dirty child list tracked for parent.
func (e *engine) dropDirtyKids(parent nodeID) {
	for i := range e.dirtyLists {
		if e.dirtyLists[i].parent == parent {
			last := len(e.dirtyLists) - 1
			e.dirtyLists[i] = e.dirtyLists[last]
			e.dirtyLists = e.dirtyLists[:last]
			return
		}
	}
}

// markTree marks id and every node inside it.
func (e *engine) markTree(id nodeID, bits uint32) {
	e.mark(id, bits)
	if bits&(dirtyPaint|dirtyRedraw) != 0 {
		e.paintDirty = paintDirtyMany
	}
	bits &^= dirtyAccess
	if e.access {
		bits |= dirtyAccess
	}
	both := bits | bits<<16
	if bits&dirtyLayout != 0 {
		e.markTreeLayout(id, both)
		e.nodes[id].dirty |= bits << 16
		if e.nodes[id].dirtyKid == dirtyKidSome {
			e.dropDirtyKids(id)
		}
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
		if cn.dirtyKid == dirtyKidSome {
			e.dropDirtyKids(c)
		}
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

// setStyleDiff sets the style of id when the caller already computed the exact
// set-unit diff from prev to s (for example a single-layer Dynamic ping-pong
// update), bypassing styleDiff and pair cache lookups when neither style was
// altered by states, RTL, or disabled dimming.
// Kept apart from setStyle/restyle so apps without reactive styles do not link
// diffToDirty or its unit masks.
func (e *engine) setStyleDiff(id nodeID, s, prev uint32, diff [sa.MaskWords]uint64, hasDiff bool) {
	if !hasDiff || (inspectorBuilt && e.insp != nil) {
		e.setStyle(id, s)
		return
	}
	n := e.n(id)
	if n.style == s {
		return
	}
	n.style = s
	if e.groups != nil {
		e.groups.restyled(e, id)
	}
	e.restyleWithDiff(id, prev, diff)
}

func (e *engine) restyleWithDiff(id nodeID, prev uint32, diff [sa.MaskWords]uint64) {
	n := e.n(id)
	if n.kind == kindRun || n.flags&flagExiting != 0 || n.states() != 0 || e.styles.logical {
		e.restyle(id)
		return
	}
	r := n.style
	if r == n.rstyle {
		return
	}
	was := n.rstyle
	if was != prev {
		e.restyle(id)
		return
	}
	e.stats.Restyled++
	n.rstyle = r
	ma := &e.styles.meta[was&styleSlotMask]
	mb := &e.styles.meta[r&styleSlotMask]
	fa, fb := ma.restyle, mb.restyle
	both := fa | fb
	if fb&(rfHasHover|rfHasCursor) != 0 {
		n.flags |= flagHovers
	}
	if fb&rfHasTransition != 0 && e.motion == nil {
		e.motion = e.styles.get(r).Transition.motion()
	}
	if fb&rfHasExit != 0 {
		e.hasExit = true
	}
	if e.motion != nil && (fb&rfHasTransition != 0 || n.flags&flagMoving != 0) {
		e.motion.restyled(e, id, e.styles.get(was), e.styles.get(r))
	}
	if n.live && n.flags&flagMoving == 0 {
		e.relive(e, id, e.styles.get(r))
	}
	if mb.extra&lmeStickyOrZ != 0 {
		e.noteOrder(id, e.styles.get(r))
	}
	if e.hasFlow && diffHasAny(diff, diffFlowMask) {
		e.invalidateFlow(n.parent)
	}
	if fb&rfHasPosed != 0 {
		n.flags |= flagPosed
		if diffHasAny(diff, poseUnitsMask) {
			a, b := e.styles.get(was), e.styles.get(r)
			if a.Pose != b.Pose || a.Transforms != b.Transforms {
				e.overflowUp(id)
			}
		}
	} else if n.flags&flagPosed != 0 {
		if x := e.ext[id]; x == nil || x.more.motion == nil || x.more.motion.drag == nil && (x.more.motion.live == nil || !x.more.motion.live.posed) {
			n.flags &^= flagPosed
		}
	}
	if fb&rfHasInvisible != 0 && fa&rfHasInvisible == 0 && e.focused != 0 && e.within(e.focused, id) {
		e.setFocus(0, false)
	}
	if both&rfHasCursor != 0 && diffHasUnit(diff, sa.UCursor) && (n.state&stateHover != 0 || e.within(e.hovered, id)) {
		if e.styles.get(was).Cursor != e.styles.get(r).Cursor {
			e.updateCursor()
		}
	}
	if diffHasAny(diff, diffHitMask) {
		e.hitDirty = true
	}
	d := diffToDirty(diff)
	if both&rfHasZIndex != 0 && diffHasUnit(diff, sa.UZIndex) && e.styles.get(was).ZIndex != e.styles.get(r).ZIndex {
		e.moved++
	}
	if both&(rfHasOpacity|rfHasPosed) != 0 && diffHasAny(diff, diffReposeMask) && reposes(e.styles.get(was), e.styles.get(r)) {
		e.moved++
		e.repose(id)
	}
	e.finishRestyle(id, n, d)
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
	n.rstyle = r
	ma := &e.styles.meta[was&styleSlotMask]
	mb := &e.styles.meta[r&styleSlotMask]
	fa, fb := ma.restyle, mb.restyle
	both := fa | fb
	// A cursor of its own shows over it, over its parent's: the pointer
	// finds it.
	if n.flags&flagHovers == 0 && (fb&(rfHasHover|rfHasCursor) != 0 || (n.style != r && e.styles.meta[n.style&styleSlotMask].restyle&rfHasHover != 0)) {
		n.flags |= flagHovers
		e.hitDirty = true
	}
	if fb&rfHasTransition != 0 && e.motion == nil {
		// The code that animates, which apps without transitions do not
		// link (TransitionValue).
		e.motion = e.styles.get(r).Transition.motion()
	}
	if fb&rfHasExit != 0 {
		e.hasExit = true
	}
	if e.motion != nil && (fb&rfHasTransition != 0 || n.flags&flagMoving != 0) {
		// What its transition animates paints from what it showed.
		e.motion.restyled(e, id, e.styles.get(was), e.styles.get(r))
	}
	if n.live && n.flags&flagMoving == 0 {
		// Its own Pose and Opacity go over its new style.
		e.relive(e, id, e.styles.get(r))
	}
	if mb.extra&lmeStickyOrZ != 0 {
		e.noteOrder(id, e.styles.get(r))
	}
	if e.hasFlow && both&(rfHasShadow|rfHasBlur|rfHasZIndex|rfHasPosition|rfHasPosed) != 0 {
		if (fa^fb)&(rfHasShadow|rfHasBlur|rfHasZIndex|rfHasPosition|rfHasPosed) != 0 {
			e.invalidateFlow(n.parent)
		} else {
			a, b := e.styles.get(was), e.styles.get(r)
			if (both&rfHasShadow != 0 && (b.Shadow != a.Shadow || b.Shadows != a.Shadows)) ||
				(both&rfHasBlur != 0 && b.Blur != a.Blur) ||
				(both&rfHasZIndex != 0 && b.ZIndex != a.ZIndex) ||
				(both&rfHasPosition != 0 && b.Position != a.Position) {
				e.invalidateFlow(n.parent)
			}
		}
	}
	if fb&rfHasPosed != 0 {
		n.flags |= flagPosed
		a, b := e.styles.get(was), e.styles.get(r)
		if a.Pose != b.Pose || a.Transforms != b.Transforms {
			// Posed, it may reach out of its ancestors' boxes, as laid
			// out last: hit testing looks for it there.
			e.overflowUp(id)
		}
	} else if n.flags&flagPosed != 0 {
		if x := e.ext[id]; x == nil || x.more.motion == nil || x.more.motion.drag == nil && (x.more.motion.live == nil || !x.more.motion.live.posed) {
			n.flags &^= flagPosed
		}
	}
	if fb&rfHasInvisible != 0 && fa&rfHasInvisible == 0 && e.focused != 0 && e.within(e.focused, id) {
		// Invisible, it takes the focus no more, as Hidden.
		e.setFocus(0, false)
	}
	if both&rfHasCursor != 0 && (n.state&stateHover != 0 || e.within(e.hovered, id)) && e.styles.get(was).Cursor != e.styles.get(r).Cursor {
		// The pointer shows the cursor it set, or no more: as a drag
		// grabs, or a control disables, under the pointer that does not move.
		e.updateCursor()
	}
	if !e.hitDirty {
		const rfHitCheck = rfHasCursor | rfHasZIndex | rfHasPosition | rfHasPosed | rfHasInvisible | rfHasHitShape
		const lmHitCheck = lmHasCollapse | lmScrollX | lmScrollY | lmClips
		if both&rfHitCheck != 0 || (ma.flags|mb.flags)&lmHitCheck != 0 {
			if (fa^fb)&rfHitCheck != 0 || (ma.flags^mb.flags)&lmHitCheck != 0 {
				e.hitDirty = true
			} else {
				a, b := e.styles.get(was), e.styles.get(r)
				if a.Invisible != b.Invisible || a.ClipInset != b.ClipInset || a.BackfaceHidden != b.BackfaceHidden ||
					a.Collapse != b.Collapse || a.Overflow != b.Overflow ||
					a.HitSlop != b.HitSlop || a.Cursor != b.Cursor ||
					a.Position != b.Position || a.Pose != b.Pose || a.Transforms != b.Transforms || a.ZIndex != b.ZIndex {
					e.hitDirty = true
				}
			}
		}
	}
	d := e.styles.diff(was, r)
	if both&rfHasZIndex != 0 && e.styles.get(was).ZIndex != e.styles.get(r).ZIndex {
		// What paints over the web views changed: they look again.
		e.moved++
	}
	if both&(rfHasOpacity|rfHasPosed) != 0 && reposes(e.styles.get(was), e.styles.get(r)) {
		// What is inside it paints faded or posed anew, and what follows
		// boxes, as web views, looks again.
		e.moved++
		e.repose(id)
	}
	e.finishRestyle(id, n, d)
}

func (e *engine) finishRestyle(id nodeID, n *node, d uint32) {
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
		if e.n(p).dirtyKid == dirtyKidSome {
			e.dropDirtyKids(p)
		}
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
	if (a.set[0]|b.set[0])&poseUnitsMask[0]|(a.set[1]|b.set[1])&poseUnitsMask[1]|(a.set[2]|b.set[2])&poseUnitsMask[2] == 0 {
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
		if x := e.ext[p]; x != nil && x.more.flow != nil {
			x.more.flow.valid = false
		}
	}
}

// layered reports whether id rendered into a layer of its own, which
// keeps what it renders while only how the layer shows changes.
func (e *engine) layered(id nodeID) bool {
	xe := e.ext[id]
	return xe != nil && (xe.more.fx != nil && layerDrawn(xe.more.fx) || xe.more.fading != nil && xe.more.fading.drawn)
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
	if x := e.ext[id]; x != nil && x.more.onPress != nil && states&statePressed != 0 {
		down := on
		fn := x.more.onPress
		e.handle(func() { fn(down) })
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
		return x != nil && x.more.run != nil && x.more.run.off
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
			x -= xe.scroll.scrollX + xe.scroll.overX
			y -= xe.scroll.scrollY + xe.scroll.overY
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
