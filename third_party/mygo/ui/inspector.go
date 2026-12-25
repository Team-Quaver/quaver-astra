//go:build !mygo_noinspector

package ui

import (
	"fmt"
	"log"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/gridlayout"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// The inspector shows the elements of a window in a panel docked at its
// right, as Chrome's developer tools show a page's: the tree of elements
// as markup, the style of the one chosen in the tree or picked in the
// window, which it outlines over the content, its state styles and the
// text styles it inherits; it edits the style's fields live and writes
// the changes as Go; it shows containers' layouts over the content, the
// work of each frame of the retained engine (bindings run, nodes measured,
// arranged, shaped, painted, reused and moved), and issues: signals read
// outside any binding, keys given twice. Windows whose developer tools
// are on (surface.Conn.DevTools) open it with the Toggle Developer Tools
// menu item, F12, or Alt+Cmd+I (Ctrl+Shift+I outside macOS), and pick
// with Shift+Cmd+C (Ctrl+Shift+C). Builds with mygo_noinspector have none
// of it: the engine reaches it through engine.insp, an interface nothing
// sets there.
//
// The panel and the overlay are layers of the window's own engine, above
// the view's (inspector_panel.go, inspector_overlay.go): the view is laid
// out beside the panel (engine.dock), and what the inspector reads of the
// window skips its own layers. Its own frames, which follow each frame of
// the view, are not counted in the Performance tab.

func init() {
	inspectorAttach = attachInspector
	inspRemakes = func(e *engine) *remakeLog {
		if in, ok := e.insp.(*inspector); ok {
			return in.remakes
		}
		return nil
	}
}

// inspectorBuilt says the build has the inspector: without it
// (inspector_off.go), the engine's calls of it are left out whole.
const inspectorBuilt = true

// inspectorWidth is the width the panel starts at, which holds its
// toolbar in every platform's font (Linux's is the widest); inspectorNarrow
// the width of a window below which it takes half of it.
const (
	inspectorWidth  = 460
	inspectorNarrow = 520
)

// inspHistory is how many frames the Performance tab keeps.
const inspHistory = 120

// The tabs of the panel.
const (
	inspElements = iota
	inspPerformance
	inspIssues
)

// inspKey keys a row of the tree: an element's opening tag, or its
// closing one.
type inspKey struct {
	id    nodeID
	close bool
}

// inspRow is a row of the tree, as it shows.
type inspRow struct {
	key   inspKey
	depth int
	tag   string
	// kids says the element has children, which open says show; badge
	// that it lays out two or more, whose layout layout says shows over
	// the content.
	kids, open    bool
	badge, layout bool
	// grid says it lays out a grid, whose badge says so.
	grid bool
}

// inspEdits are what the Styles tab changed of an element's style.
type inspEdits struct {
	gen uint32
	// orig is the style the view gave the element, under the edits; made
	// caches what the edits made of it.
	orig, made, madeOf uint32
	list               []inspEdit
	bad                []bool
}

// inspEditing is the value being typed in the Styles tab: of field of the
// style sub of the element chosen, or a new one (field -1).
type inspEditing struct {
	on         bool
	sub, field int
}

type inspector struct {
	e *engine
	// open says the panel shows; picking that a click on the content
	// chooses the element under it, and swallow that the release of the
	// press that chose goes nowhere.
	open    bool
	picking *Signal[bool]
	swallow bool
	// panel and overlay are the inspector's layers; panelEl the panel's
	// element, tree the tree's list.
	panel, overlay *layer
	panelEl        Element
	overlayEl      Element
	tree           *ListElement[inspRow, inspKey]
	// tracks are where grids' tracks went, by grid.
	tracks map[nodeID]*inspTracks
	// src are where the app made each element, as the return addresses
	// of the calls on the stack then, by node (made); openable whether
	// the last location shown is a file here.
	src      []inspSrc
	sourceOf func(id nodeID) string
	openable openableSource
	// find is the tree's find bar.
	find inspFind
	// warnings are the inspector's own issues, as an editor that would
	// not start.
	warnings []string
	// width is the panel's width as the user left it, dockW the width it
	// takes in the window, dockH the height it takes along the bottom of
	// a phone instead (inspectorBelow).
	width float32
	dockW *Signal[float32]
	dockH *Signal[float32]
	tab   *Signal[int]

	// rows are the rows of the tree; sel the row chosen, whose element
	// the Styles tab shows; opened the elements the user opened or
	// closed. hovered is the element under the pointer in the tree or,
	// picking, in the window.
	rows    *Signal[[]inspRow]
	sel     *Signal[inspKey]
	opened  map[nodeID]bool
	hovered nodeID
	hovGen  uint32
	// reveal scrolls the tree to the row chosen once it shows.
	reveal bool

	// details is what the Styles tab shows of the element chosen, which
	// detailsVer counts changes of; editing is the value being typed.
	details    inspDetails
	detailsVer *Signal[int]
	editing    *Signal[inspEditing]
	editValue  *Signal[string]
	// editBefore is the element's edits as the typing began, which
	// Escape goes back to.
	editBefore []inspEdit
	editFrom   string

	// edits are the changes of the Styles tab, by element, editOrder the
	// order of the elements first changed; forcedOn the states forced on
	// elements; layoutOn the containers whose layout shows.
	edits     map[nodeID]*inspEdits
	editOrder []nodeID
	forcedOn  map[nodeID]uint8
	layoutOn  map[nodeID]bool

	// The Performance tab: the work of the frames of the view, as
	// counted from base, the counts after the inspector's own work.
	// panelInput says the event being handled is the panel's, whose work,
	// counted from preInput, is not the view's either.
	appFrame   bool
	base       Stats
	panelInput bool
	preInput   Stats
	history    [inspHistory]Stats
	frames     int
	perfVer    *Signal[int]

	// issues are what the Issues tab lists; dupes the keys given twice
	// that the last walk of the tree found; untrackedFrom the first of
	// untrackedReads (a Tester's) that are this window's, and
	// disposedFrom of disposedMemos.
	issues                      *Signal[[]string]
	dupes                       []string
	untrackedFrom, disposedFrom int

	// lit fingerprints what the overlay painted, which it paints again
	// when it changed.
	lit string

	// remakes counts what the view's Dynamics make anew (remakes.go).
	remakes *remakeLog
}

// attachInspector gives a window whose developer tools are on its
// inspector, and reports signals read outside bindings, written in owned
// scopes and used off the main thread.
func attachInspector(h *windowHost) {
	if !h.conn.DevTools {
		return
	}
	in := newInspector(h.e)
	h.conn.ToggleDevTools = func() { h.e.handle(in.toggle) }
	if reactive.UntrackedRead == nil {
		reactive.UntrackedRead = inspectUntracked
	}
	if reactive.WriteInOwnedScope == nil {
		reactive.WriteInOwnedScope = inspectOwnedWrite
	}
	if reactive.StoreWrittenOutside == nil {
		reactive.StoreWrittenOutside = inspectStoreWrite
	}
	if reactive.DisposedRead == nil {
		reactive.DisposedRead = inspectDisposedRead
	}
	if reactive.DisposedDepended == nil {
		reactive.DisposedDepended = inspectDisposedDepended
	}
	if reactive.UsedOffMain == nil && runtime.GOOS != "js" {
		// Not in browsers, whose one thread runs a goroutine only while
		// the main one waits, never in the middle of the graph's work.
		reactive.UsedOffMain = inspectOffMain
	}
	if reportStatic == nil {
		reportStatic = inspectStatic
	}
}

func newInspector(e *engine) *inspector {
	in := &inspector{
		e:          e,
		picking:    NewSignal(false),
		dockW:      NewSignal[float32](0),
		dockH:      NewSignal[float32](0),
		tab:        NewSignal(inspElements),
		rows:       NewSignalFunc[[]inspRow](nil, slices.Equal),
		sel:        NewSignal(inspKey{}),
		detailsVer: NewSignal(0),
		editing:    NewSignal(inspEditing{}),
		editValue:  NewSignal(""),
		perfVer:    NewSignal(0),
		issues:     NewSignalFunc[[]string](nil, slices.Equal),
		width:      inspectorWidth,
	}
	in.sourceOf = in.source
	in.find = inspFind{open: NewSignal(false), query: NewSignal(""), current: NewSignal(0), count: NewSignal(0)}
	e.insp = in
	// A Tester's counts what its Dynamics make anew; a window's logs and
	// lists the places that remake too much.
	if in.remakes = e.remakeLog(); in.remakes == nil {
		in.remakes = newRemakeLog(e)
		in.remakes.warn = logRemake
	}
	in.remakes.mine = in.mine
	return in
}

// toggle opens or closes the panel.
func (in *inspector) toggle() {
	if in.open {
		in.close()
	} else {
		in.show()
	}
}

// show opens the panel.
func (in *inspector) show() {
	e := in.e
	if in.open || e.closed {
		return
	}
	in.open = true
	in.opened = map[nodeID]bool{}
	in.base = in.stats()
	in.updateDock()
	in.overlay = &layer{flags: layerFill | layerNoInput | layerTop | layerUncounted}
	e.ctx.pushLayer(in.overlay, func(root Element) {
		in.overlayEl = root.Draw(in.paintOverlay)
	})
	in.panel = &layer{flags: layerFill | layerTop | layerWindow | layerUncounted}
	e.ctx.pushLayer(in.panel, func(root Element) {
		// At the right, or along the bottom of a phone.
		root.baseStyle(style.Align(style.End), style.Justify(style.End))
		in.buildPanel()
	})
	in.panel.panel = in.panelEl.id
	in.refresh()
}

// close closes the panel. What the Styles tab changed, and the states
// it forced, go with it: the window shows what the view made again.
func (in *inspector) close() {
	e := in.e
	if !in.open {
		return
	}
	in.open = false
	in.picking.Set(false)
	in.hovered = 0
	edits, forced := in.edits, in.forcedOn
	in.edits, in.editOrder, in.forcedOn, in.layoutOn, in.tracks = nil, nil, nil, nil, nil
	for id, ed := range edits {
		if e.alive(id, ed.gen) {
			e.setStyle(id, ed.orig)
		}
	}
	for id := range forced {
		if e.alive(id, e.n(id).gen) {
			e.restyle(id)
			e.mark(id, dirtyPaint)
		}
	}
	e.popLayer(in.panel)
	e.popLayer(in.overlay)
	in.panel, in.overlay = nil, nil
	in.tree = nil
	in.editing.Set(inspEditing{})
	in.sel.Set(inspKey{})
	in.rows.Set(nil)
	in.details = inspDetails{}
	if e.dock != 0 || e.dockH != 0 {
		e.dock, e.dockH = 0, 0
		in.relayoutView()
	}
}

// relayoutView lays the view out again beside the panel, or without it.
func (in *inspector) relayoutView() {
	e := in.e
	e.moved++
	e.mark(e.root, dirtyLayout|dirtyPaint)
	for _, l := range e.layers {
		if !in.ours(l) {
			e.mark(l.root, dirtyLayout|dirtyPaint)
		}
	}
}

// ours reports whether l is one of the inspector's layers.
func (in *inspector) ours(l *layer) bool { return l == in.panel || l == in.overlay }

// mine reports whether id is in the inspector's layers.
func (in *inspector) mine(id nodeID) bool {
	if !in.open {
		return false
	}
	top := in.e.topOf(id)
	return in.panel != nil && top == in.panel.root || in.overlay != nil && top == in.overlay.root
}

// updateDock gives the panel its width in the window.
func (in *inspector) updateDock() {
	e := in.e
	w := e.width
	pw := min(max(in.width, 260), w-160)
	if w < inspectorNarrow {
		pw = w / 2
	}
	pw = max(pw, 0)
	var ph float32
	if inspectorBelow(w) {
		// Along the bottom of a phone, which leaves the content 45% of it.
		pw, ph = 0, max(e.height-max(e.height*0.45, 0), 0)
	}
	if pw != e.dock || ph != e.dockH {
		e.dock, e.dockH = pw, ph
		in.relayoutView()
	}
	in.dockW.Set(pw)
	in.dockH.Set(ph)
}

// inspectorOnPhone says the inspector runs on a phone, where it docks
// along the bottom of a narrow window (inspectorBelow).
var inspectorOnPhone = runtime.GOOS == "ios" || runtime.GOOS == "android"

// inspectorBelow says whether the panel docks along the window's bottom: on
// a phone's narrow screen, where neither half of it side by side would be
// of use.
func inspectorBelow(w float32) bool { return inspectorOnPhone && w < inspectorNarrow }

// event takes the inspector's keys, and the pointer over the content
// while picking.
func (in *inspector) event(ev *platform.SurfaceEvent) bool {
	in.panelInput = in.open && in.toPanel(ev)
	if in.panelInput {
		in.preInput = in.stats()
	}
	switch ev.Kind {
	case platform.KeyPressed:
		took := false
		in.e.handle(func() { took = in.key(Modifiers(ev.Mods), Key(ev.Key)) })
		if took && ev.Handled != nil {
			*ev.Handled = true
		}
		return took
	case platform.PointerMove, platform.PointerDown, platform.PointerUp, platform.PointerCancel:
		return in.pointer(ev)
	}
	return false
}

// toPanel reports whether ev goes to the panel: the pointer over it or
// pressed in it, the keys and text while it has the focus.
func (in *inspector) toPanel(ev *platform.SurfaceEvent) bool {
	e := in.e
	switch ev.Kind {
	case platform.PointerMove, platform.PointerDown, platform.PointerUp, platform.PointerScroll:
		return e.dock > 0 && float32(ev.X) >= e.width-e.dock || e.dockH > 0 && float32(ev.Y) >= e.height-e.dockH ||
			e.pressed != 0 && in.mine(e.pressed)
	case platform.PointerCancel:
		return e.pressed != 0 && in.mine(e.pressed)
	case platform.KeyPressed, platform.TextInput, platform.TextComposition:
		return e.focused != 0 && in.mine(e.focused)
	}
	return false
}

// handled leaves the work of the panel's input out of the view's.
func (in *inspector) handled() {
	if !in.panelInput {
		return
	}
	in.panelInput = false
	now, pre := in.stats(), in.preInput
	in.base.Made += now.Made - pre.Made
	in.base.Bindings += now.Bindings - pre.Bindings
}

// key toggles the inspector for its keys, picks for Shift+Cmd+C, and
// stops picking for Escape.
func (in *inspector) key(mods Modifiers, key Key) bool {
	if in.picking.Peek() && key == KeyEscape && mods == 0 {
		in.stopPicking()
		return true
	}
	mac := platform.MacKeys
	switch {
	case key == KeyF12 && mods == 0, key == KeyI && (mac && mods == Super|Alt || !mac && mods == Ctrl|Shift):
		in.toggle()
		return true
	case key == KeyC && (mac && mods == Super|Shift || !mac && mods == Ctrl|Shift):
		if !in.open {
			in.show()
		}
		in.setPicking(!in.picking.Peek())
		in.tab.Set(inspElements)
		return true
	}
	return false
}

func (in *inspector) setPicking(on bool) {
	in.picking.Set(on)
	if !on {
		in.hover(0)
	}
}

func (in *inspector) stopPicking() { in.setPicking(false) }

// pointer takes the pointer over the content while picking: moving
// outlines the element under it, and a press chooses it.
func (in *inspector) pointer(ev *platform.SurfaceEvent) bool {
	e := in.e
	if in.swallow && (ev.Kind == platform.PointerUp || ev.Kind == platform.PointerCancel) {
		in.swallow = false
		return true
	}
	p := Point{float32(ev.X), float32(ev.Y)}
	if !in.open || !in.picking.Peek() || p.X >= e.width-e.dock || p.Y >= e.height-e.dockH {
		return false
	}
	switch ev.Kind {
	case platform.PointerMove:
		in.hover(in.pickAt(p))
	case platform.PointerDown:
		if id := in.pickAt(p); id != 0 {
			e.handle(func() { in.choose(id) })
		}
		in.swallow = true
		e.handle(in.stopPicking)
	}
	return true
}

// pickAt returns the innermost element of the window at p, the
// inspector's own left out.
func (in *inspector) pickAt(p Point) nodeID {
	e := in.e
	for i := len(e.layers) - 1; i >= 0; i-- {
		l := e.layers[i]
		if in.ours(l) || l.flags&layerNoInput != 0 || l.ghost {
			continue
		}
		h := e.hitAny(l.root, p, 0, 0, true)
		if h != 0 && (h != l.root || l.flags&layerFill == 0) || l.flags&layerModal != 0 {
			return h
		}
	}
	return e.hitAny(e.root, p, 0, 0, true)
}

// hover outlines id over the content, 0 for none.
func (in *inspector) hover(id nodeID) {
	if id == in.hovered {
		return
	}
	in.hovered = id
	if id != 0 {
		in.hovGen = in.e.n(id).gen
	}
	in.overlayEl.Repaint()
}

// selected returns the element chosen, 0 for none or one gone.
func (in *inspector) selected() nodeID {
	k := in.sel.Peek()
	if k.id == 0 || int(k.id) >= len(in.e.nodes) || in.e.n(k.id).flags&flagRemoved != 0 {
		return 0
	}
	return k.id
}

// choose chooses the element id, and shows it in the tree.
func (in *inspector) choose(id nodeID) {
	e := in.e
	for a := e.n(id).parent; a != 0; a = e.n(a).parent {
		in.opened[a] = true
	}
	in.editing.Set(inspEditing{})
	in.sel.Set(inspKey{id: id})
	in.reveal = true
	in.refresh()
}

// stats returns the engine's counts, with the bindings run.
func (in *inspector) stats() Stats {
	s := in.e.stats
	s.Bindings = reactive.ReadStats().Effects
	return s
}

// frameStart notes whether the frame is the view's, or only the
// inspector's own, and gives the panel its width.
func (in *inspector) frameStart() {
	if !in.open {
		return
	}
	e := in.e
	// What lays out or paints: access bits stay while no assistive
	// technology reads the window, and text bits on boxes.
	const bits = (dirtyLayout | dirtyPaint | dirtyWindow) * (1 | 1<<16)
	in.appFrame = e.n(e.root).dirty&bits != 0 || e.width != e.laidW || e.height != e.laidH
	for _, l := range e.layers {
		if !in.ours(l) && e.n(l.root).dirty&bits != 0 {
			in.appFrame = true
		}
	}
	e.handle(in.updateDock)
}

// laidOut paints the overlay again when what it outlines moved.
func (in *inspector) laidOut() {
	if !in.open {
		return
	}
	if lit := in.litPrint(); lit != in.lit {
		in.lit = lit
		in.overlayEl.Repaint()
	}
}

// frameEnd counts the work of a frame of the view, and has the panel
// follow what it changed.
func (in *inspector) frameEnd() {
	if !in.open {
		return
	}
	if in.appFrame {
		in.appFrame = false
		now := in.stats()
		d := now
		d.Frames -= in.base.Frames
		d.Made -= in.base.Made
		d.Measured -= in.base.Measured
		d.Arranged -= in.base.Arranged
		d.Shaped -= in.base.Shaped
		d.Painted -= in.base.Painted
		d.Reused -= in.base.Reused
		d.Moved -= in.base.Moved
		d.Bindings -= in.base.Bindings
		in.history[in.frames%inspHistory] = d
		in.frames++
		in.e.handle(in.refresh)
	}
	in.base = in.stats()
}

// refresh has the panel show the window as it is now.
func (in *inspector) refresh() {
	if !in.open {
		return
	}
	in.rows.Set(in.snapshot())
	if in.reveal && in.tree != nil {
		k := in.sel.Peek()
		for i, r := range in.rows.Peek() {
			if r.key == k {
				in.tree.ScrollTo(i, style.Center)
				in.reveal = false
				break
			}
		}
	}
	if !in.editing.Peek().on {
		if d := in.describe(in.selected()); !reflect.DeepEqual(d, in.details) {
			in.details = d
			in.detailsVer.Set(in.detailsVer.Peek() + 1)
		}
	}
	in.perfVer.Set(in.frames)
	in.issues.Set(in.listIssues())
}

// snapshot returns the rows of the tree: the view's root, then the
// layers above it but the inspector's.
func (in *inspector) snapshot() []inspRow {
	e := in.e
	rows := make([]inspRow, 0, len(in.rows.Peek()))
	in.dupes = in.dupes[:0]
	rows = in.walk(rows, e.root, 0)
	for _, l := range e.layers {
		if !in.ours(l) && !l.ghost {
			rows = in.walk(rows, l.root, 0)
		}
	}
	return rows
}

// walk adds the rows of id and of what is inside it, as far as the tree
// shows.
func (in *inspector) walk(rows []inspRow, id nodeID, depth int) []inspRow {
	e := in.e
	n := e.n(id)
	name := in.tagOf(id)
	attrs := in.attrs(id)
	r := inspRow{key: inspKey{id: id}, depth: depth, kids: n.first != 0}
	r.open = r.kids && in.isOpen(id, depth)
	r.grid = n.kind != kindText && e.style(id).isGrid()
	r.badge = in.flowKids(id) >= 2 || r.grid && n.first != 0
	r.layout = in.layoutOn[id]
	// An element holding a text alone shows it inline, as a button's
	// label, until it is opened.
	if f := n.first; f != 0 && e.n(f).next == 0 && e.n(f).kind == kindText && !in.opened[id] {
		r.kids, r.open = false, false
		r.tag = "<" + name + attrs + ">" + clip(e.texts[f], 40) + "</" + name + ">"
		return append(rows, r)
	}
	switch {
	case n.kind == kindText:
		r.tag = "<" + name + attrs + ">" + clip(e.texts[id], 40) + "</" + name + ">"
	case !r.kids:
		r.tag = "<" + name + attrs + " />"
	case !r.open:
		r.tag = "<" + name + attrs + ">…</" + name + ">"
	default:
		r.tag = "<" + name + attrs + ">"
	}
	rows = append(rows, r)
	if !r.open {
		return rows
	}
	var keys map[any]bool
	for c := n.first; c != 0; c = e.n(c).next {
		if k := e.nodeKey(c); k != nil && reflect.TypeOf(k).Comparable() {
			if keys == nil {
				keys = map[any]bool{}
			}
			if keys[k] {
				in.dupes = append(in.dupes, fmt.Sprintf("Two elements in <%s> have the key %v: one of them is not found by it", name, k))
			}
			keys[k] = true
		}
		rows = in.walk(rows, c, depth+1)
	}
	return append(rows, inspRow{key: inspKey{id: id, close: true}, depth: depth, tag: "</" + name + ">"})
}

// isOpen reports whether the tree shows what is inside id: what the user
// chose, else whether it is near the root.
func (in *inspector) isOpen(id nodeID, depth int) bool {
	if v, ok := in.opened[id]; ok {
		return v
	}
	return depth < 3
}

// flowKids counts the children id lays out.
func (in *inspector) flowKids(id nodeID) int {
	e := in.e
	if e.n(id).kind != kindBox {
		return 0
	}
	n := 0
	for c := e.firstKid(id); c != 0 && n < 2; c = e.nextKid(c, id) {
		if !e.style(c).outOfFlow() {
			n++
		}
	}
	return n
}

// attrs returns the attributes the tree shows of id: its key, its label,
// the states the inspector forces, and whether it is hidden.
func (in *inspector) attrs(id nodeID) string {
	e := in.e
	var b strings.Builder
	if k := e.namedKey(id); k != nil {
		fmt.Fprintf(&b, " key=%q", fmt.Sprint(k))
	}
	if x := e.ext[id]; x != nil {
		if x.label != "" && e.n(id).kind != kindText && !in.labelShown(id, x.label) {
			fmt.Fprintf(&b, " label=%q", clip(x.label, 30))
		}
	}
	if e.n(id).flags&flagHidden != 0 {
		b.WriteString(" hidden")
	}
	if f := in.forcedOn[id]; f != 0 {
		b.WriteString(" " + forcedNames(f))
	}
	return b.String()
}

// labelShown reports whether the label of id is the text of its only
// child, which the tree shows already.
func (in *inspector) labelShown(id nodeID, label string) bool {
	e := in.e
	c := e.n(id).first
	return c != 0 && e.n(c).next == 0 && e.n(c).kind == kindText && e.texts[c] == label
}

// tagOf returns what the tree calls an element: the widget its role says
// it is, else what it lays out as.
func (in *inspector) tagOf(id nodeID) string {
	e := in.e
	n := e.n(id)
	switch {
	case n.kind == kindText:
		return "Text"
	case n.kind == kindGroup:
		return "Group"
	case id == e.root:
		return "Root"
	case n.parent == 0:
		return "Layer"
	}
	if x := e.ext[id]; x != nil && x.role != 0 {
		if s := roleName(x.role); s != "" {
			return s
		}
	}
	switch {
	case n.flags&flagTextInput != 0:
		return "TextInput"
	case n.flags&flagClickable != 0 && n.flags&flagFocusable != 0:
		return "Button"
	}
	st := e.styles.get(n.style)
	switch {
	case st.Overflow >= style.Scroll:
		return "Scroll"
	case st.Direction == style.Horizontal:
		return "Row"
	}
	return "Column"
}

// describeNode names id for the Go code of changes: its tag, key or
// label, and the path of tags to it.
func (in *inspector) describeNode(id nodeID) string {
	e := in.e
	var path []string
	for a := e.n(id).parent; a != 0; a = e.n(a).parent {
		if e.n(a).kind != kindGroup {
			path = append(path, in.tagOf(a))
		}
	}
	slices.Reverse(path)
	s := in.tagOf(id) + in.attrs(id)
	if e.n(id).kind == kindText {
		s += fmt.Sprintf(" %q", clip(e.texts[id], 40))
	} else if x := e.ext[id]; x != nil && x.label != "" && in.labelShown(id, x.label) {
		s += fmt.Sprintf(" %q", clip(x.label, 40))
	}
	if len(path) > 0 {
		s += ", in " + strings.Join(path, " > ")
	}
	return s
}

// The states the inspector forces, as CSS names them.
var inspStates = [...]struct {
	name  string
	state uint8
}{
	{":hover", stateHover},
	{":active", statePressed},
	{":focus", stateFocused},
	{":focus-visible", stateFocused | stateFocusVisible},
	{":disabled", stateDisabled},
	{":checked", stateChecked},
	{":invalid", stateInvalid},
	{":focus-within", stateFocusWithin},
}

func forcedNames(f uint8) string {
	var names []string
	for _, s := range inspStates {
		if f&s.state == s.state {
			names = append(names, s.name)
		}
	}
	return strings.Join(names, " ")
}

// forced returns the states forced on id.
func (in *inspector) forced(id nodeID) uint8 {
	if in.forcedOn == nil {
		return 0
	}
	return in.forcedOn[id]
}

// toggleForced forces states on id, or stops forcing them.
func (in *inspector) toggleForced(id nodeID, states uint8) {
	if in.forcedOn == nil {
		in.forcedOn = map[nodeID]uint8{}
	}
	if in.forcedOn[id]&states == states {
		in.forcedOn[id] &^= states
	} else {
		in.forcedOn[id] |= states
	}
	if in.forcedOn[id] == 0 {
		delete(in.forcedOn, id)
	}
	in.e.restyle(id)
	// Its focus ring, which no style says, shows or goes.
	in.e.mark(id, dirtyPaint)
	in.refresh()
}

// toggleLayout shows the layout of id over the content, or stops.
func (in *inspector) toggleLayout(id nodeID) {
	if in.layoutOn == nil {
		in.layoutOn = map[nodeID]bool{}
	}
	if in.layoutOn[id] {
		delete(in.layoutOn, id)
	} else {
		in.layoutOn[id] = true
		if in.e.style(id).isGrid() {
			// Laid out again, it tells where its tracks go.
			in.e.mark(id, dirtyLayout)
		}
	}
	in.overlayEl.Repaint()
	in.refresh()
}

// styled returns the style id gets for s: s with what the Styles tab
// changed of it.
func (in *inspector) styled(id nodeID, s uint32) uint32 {
	ed := in.edits[id]
	if ed == nil {
		return s
	}
	if ed.gen != in.e.n(id).gen {
		delete(in.edits, id)
		return s
	}
	ed.orig = s
	if ed.madeOf == s && ed.made != 0 {
		return ed.made
	}
	st, bad := applyEdits(*in.e.styles.get(s), ed.list)
	ed.bad = bad
	ed.made, ed.madeOf = in.e.styles.intern(st), s
	return ed.made
}

// keepStyles keeps the styles the edits hold: those under them, and
// those they made.
func (in *inspector) keepStyles(t *styleTable) {
	for _, ed := range in.edits {
		t.keep(&ed.orig)
		t.keep(&ed.made)
		t.keep(&ed.madeOf)
	}
}

// keepsStyles reports whether the inspector keeps ids of styles: those
// of its edits.
func (in *inspector) keepsStyles() bool { return len(in.edits) != 0 }

// setEdits sets the changes of the Styles tab to id's style, and applies
// them.
func (in *inspector) setEdits(id nodeID, list []inspEdit) {
	e := in.e
	if in.edits == nil {
		in.edits = map[nodeID]*inspEdits{}
	}
	ed := in.edits[id]
	if len(list) == 0 {
		// No change left: the element is the view's again.
		if ed != nil {
			delete(in.edits, id)
			in.editOrder = slices.DeleteFunc(in.editOrder, func(x nodeID) bool { return x == id })
			e.setStyle(id, ed.orig)
		}
		return
	}
	if ed == nil {
		ed = &inspEdits{gen: e.n(id).gen, orig: e.n(id).style}
		in.edits[id] = ed
		in.editOrder = append(in.editOrder, id)
	}
	ed.list = list
	ed.made, ed.madeOf = 0, 0
	e.setStyle(id, ed.orig)
}

// edit sets the field of sub of id's style to value, or turns it off. A
// field turned on again, or set back to what the view gives it, is no
// change any more.
func (in *inspector) edit(id nodeID, sub, field int, value string, off bool) {
	e := in.e
	var list []inspEdit
	orig := e.n(id).style
	if ed := in.edits[id]; ed != nil {
		list = slices.Clone(ed.list)
		orig = ed.orig
	}
	i := slices.IndexFunc(list, func(x inspEdit) bool { return x.sub == sub && x.field == field })
	x := inspEdit{sub: sub, field: field, value: value, off: off}
	switch {
	case in.unchanged(orig, x) && i >= 0:
		list = slices.Delete(list, i, i+1)
	case in.unchanged(orig, x):
	case i >= 0:
		list[i] = x
	default:
		list = append(list, x)
	}
	in.setEdits(id, list)
}

// addUnknown notes name: value typed as a field of sub of id's style,
// which Style has not: the Styles tab shows it, marked.
func (in *inspector) addUnknown(id nodeID, sub int, name, value string) {
	var list []inspEdit
	if ed := in.edits[id]; ed != nil {
		list = slices.Clone(ed.list)
	}
	x := inspEdit{sub: sub, field: -1, name: name, value: value}
	if i := slices.IndexFunc(list, func(y inspEdit) bool { return y.sub == sub && y.field < 0 && y.name == name }); i >= 0 {
		list[i] = x
	} else {
		list = append(list, x)
	}
	in.setEdits(id, list)
}

// unchanged reports whether x leaves a field of the style orig as it is:
// turns off one it does not set, or sets one to the value it has.
func (in *inspector) unchanged(orig uint32, x inspEdit) bool {
	s := in.e.styles.get(orig)
	if x.sub != inspOwn {
		s = *subStyle(s, x.sub)
	}
	if x.field < 0 || s == nil {
		return x.off && s == nil
	}
	v, has := styleFields[x.field].get(s)
	return x.off && !has || !x.off && has && v == strings.TrimSpace(x.value)
}

// resetEdits drops every change of the Styles tab.
func (in *inspector) resetEdits() {
	e := in.e
	edits := in.edits
	in.edits, in.editOrder = nil, nil
	for id, ed := range edits {
		if e.alive(id, ed.gen) {
			e.setStyle(id, ed.orig)
		}
	}
	in.refresh()
}

// copyGo puts the Go code of the changes on the clipboard.
func (in *inspector) copyGo() {
	if cb := in.e.host.clipboard(); cb != nil {
		cb.WriteText(in.changesAsGo())
	}
}

// inspUntracked are the places that read signals outside any binding, in
// windows: each once, in order, with how many times.
var inspUntracked struct {
	seen  map[string]int
	order []string
}

// inspectUntracked notes, and logs once, a signal read outside any
// binding in a component's body, which reads it once and never again.
func inspectUntracked() {
	at := untrackedAt()
	if at == "" {
		return
	}
	u := &inspUntracked
	if u.seen == nil {
		u.seen = map[string]int{}
	}
	if u.seen[at] == 0 {
		u.order = append(u.order, at)
		log.Printf("mygo: %s reads a signal outside any binding: it reads it once, as the component is made, and never again (read it in a function given to the element, or with Peek or ui.Untrack on purpose)", at)
	}
	u.seen[at]++
}

// inspStrayPlaces are the places that placed a scroll container's child
// from outside it, each logged once.
var inspStrayPlaces map[string]bool

// inspectStrayPlace logs, once for each place, an Element.Place of a
// scroll container's child by a Placer outside the container.
func inspectStrayPlace() {
	at := untrackedAt()
	if at == "" || inspStrayPlaces[at] {
		return
	}
	if inspStrayPlaces == nil {
		inspStrayPlaces = map[string]bool{}
	}
	inspStrayPlaces[at] = true
	log.Printf("mygo: %s places the child of a scroll container from a Placer outside it: the container does not scroll over it, and lays it out again as its style says (place the scroll container, and give its child a Placer of its own)", at)
}

// inspOwnedWrites are the places that wrote signals in owned scopes, in
// windows: each once, in order, with how many times.
var inspOwnedWrites struct {
	seen  map[string]int
	order []string
}

// inspectOwnedWrite notes, and logs once, a signal written while a
// component's body, a memo or an effect ran.
// inspectStoreWrite logs where an Update found a part of its store
// that a view reads changed with no Update, and lists it with the writes
// in owned scopes.
func inspectStoreWrite() {
	at := untrackedAt()
	if at == "" {
		return
	}
	u := &inspOwnedWrites
	if u.seen == nil {
		u.seen = map[string]int{}
	}
	if u.seen[at] == 0 {
		u.order = append(u.order, at)
		log.Printf("mygo: the Update of a store at %s found a part that a view reads changed outside Update, which told no one: write stores only in Update, and never through what Get, Peek or Select handed out", at)
	}
	u.seen[at]++
}

func inspectOwnedWrite() {
	at := untrackedAt()
	if at == "" {
		return
	}
	u := &inspOwnedWrites
	if u.seen == nil {
		u.seen = map[string]int{}
	}
	if u.seen[at] == 0 {
		u.order = append(u.order, at)
		log.Printf("mygo: %s writes a signal while a component's body, a memo or an effect runs, which should only read (write it in an event handler or a Watch's apply, or derive the value with NewMemo)", at)
	}
	u.seen[at]++
}

// inspOffMain are the places that used signals on goroutines of their own,
// once windows showed: each once, in order. Those goroutines add to it.
var inspOffMain struct {
	sync.Mutex
	seen  map[inspOffMainUse]bool
	order []inspOffMainUse
}

type inspOffMainUse struct {
	at    string
	write bool
}

func (u inspOffMainUse) String() string {
	if u.write {
		return "A signal is written on a goroutine at " + u.at + ": signals belong to the main thread, and the app may panic later, anywhere in MyGo."
	}
	return "A signal is read on a goroutine at " + u.at + ": signals belong to the main thread, and the app may panic later, anywhere in MyGo."
}

// inspectOffMain reports whether a signal is used on another goroutine
// than the main one, and notes, and logs once, where.
func inspectOffMain(write bool) bool {
	h := windowsMain.Load()
	if h == nil || h.isMain() {
		return false
	}
	at := untrackedAt()
	if at == "" {
		return true
	}
	x := inspOffMainUse{at, write}
	u := &inspOffMain
	u.Lock()
	defer u.Unlock()
	if u.seen[x] {
		return true
	}
	if u.seen == nil {
		u.seen = map[inspOffMainUse]bool{}
	}
	u.seen[x] = true
	u.order = append(u.order, x)
	if write {
		log.Printf("mygo: %s writes a signal on a goroutine: signals belong to the main thread, and the app may panic later, anywhere in MyGo (write it in Context.Post, or in Window.Update outside a view)", at)
	} else {
		log.Printf("mygo: %s reads a signal on a goroutine: signals belong to the main thread, and the app may panic later, anywhere in MyGo (read it before the goroutine starts, or in Context.Post)", at)
	}
	return true
}

// inspStatic are the places that made a Watch or Effect reading no
// signal, in windows: each once, in order.
var inspStatic struct {
	seen  map[string]bool
	order []string
}

// inspectStatic notes, and logs once, a Watch or Effect whose first run
// read no signal.
func inspectStatic(what string) {
	at := untrackedAt()
	if at == "" {
		return
	}
	u := &inspStatic
	if u.seen == nil {
		u.seen = map[string]bool{}
	}
	if !u.seen[at] {
		u.seen[at] = true
		u.order = append(u.order, at)
		log.Printf("mygo: %s makes %s whose first run read no signal: it depends on nothing, so it never runs again (a compute that returns early on a plain Go value before reading a signal never sees that signal: read the signal first, or keep the value in a signal)", at, what)
	}
}

// logRemake logs, once for each place, a Dynamic or DynamicOn made anew
// for a key that prints the same, or over the budget time after time.
func logRemake(_ *remakeSite, msg string) { log.Printf("mygo: %s", msg) }

// inspDisposed are the uses of memos disposed with their owners, in
// windows: each once, in order.
var inspDisposed struct {
	seen  map[string]bool
	order []string
}

// inspectDisposedRead notes, and logs once, a read of a memo disposed
// with its owner.
func inspectDisposedRead(memo reactive.Node, peek bool) {
	if at := untrackedAt(); at != "" {
		noteInspDisposed(disposedReadText(memo, peek, at))
	}
}

// inspectDisposedDepended notes, and logs once, a memo disposed with its
// owner that dep still depends on.
func inspectDisposedDepended(memo, dep reactive.Node) {
	noteInspDisposed(disposedDependedText(memo, dep))
}

func noteInspDisposed(s string) {
	u := &inspDisposed
	if u.seen == nil {
		u.seen = map[string]bool{}
	}
	if !u.seen[s] {
		u.seen[s] = true
		u.order = append(u.order, s)
		log.Printf("mygo: %s: %s", s, disposedAdvice)
	}
}

// disposedAdvice says what a use of a disposed memo means, and what to
// do.
const disposedAdvice = "it keeps its last value, and its changes never reach what reads it (make the memo in each view that shows it, or keep the state in signals of the model)"

// listIssues returns what the Issues tab lists.
func (in *inspector) listIssues() []string {
	var out []string
	add := func(at string) {
		s := "A signal is read outside any binding at " + at + ": it is read once, as the component is made, and never again."
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	for _, at := range inspUntracked.order {
		add(at)
	}
	for _, at := range inspOwnedWrites.order {
		if s := "A signal is written at " + at + " while a component's body, a memo or an effect runs, which should only read."; !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	inspOffMain.Lock()
	for _, u := range inspOffMain.order {
		out = append(out, u.String())
	}
	inspOffMain.Unlock()
	for _, at := range inspStatic.order {
		if s := "A Watch or Effect made at " + at + " read no signal in its first run: it depends on nothing, so it never runs again."; !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	if in.untrackedFrom <= len(untrackedReads) {
		for _, at := range untrackedReads[in.untrackedFrom:] {
			add(at)
		}
	}
	disposed := inspDisposed.order
	if in.disposedFrom <= len(disposedMemos) {
		disposed = append(disposed[:len(disposed):len(disposed)], disposedMemos[in.disposedFrom:]...)
	}
	for _, d := range disposed {
		if s := "A memo was used after the component that made it went: " + d + ". It keeps its last value, and its changes never reach what reads it."; !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	out = append(out, in.remakes.issues()...)
	for _, d := range in.dupes {
		if !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return append(out, in.warnings...)
}

// warn lists msg in the Issues tab, the last ten.
func (in *inspector) warn(msg string) {
	if len(in.warnings) == 10 {
		in.warnings = slices.Delete(in.warnings, 0, 1)
	}
	in.warnings = append(in.warnings, msg)
	in.issues.Set(in.listIssues())
}

// inspSrcDepth is how many calls made notes of an element's making:
// enough to reach out of package ui's constructors and helpers.
const inspSrcDepth = 8

// inspSrc is where the app made a node of a generation: the return
// addresses of the calls on the stack, which source reads only for the
// element chosen.
type inspSrc struct {
	gen uint32
	n   uint8
	pc  [inspSrcDepth]uintptr
}

// made notes where the app makes node id, cheaply: the stack's return
// addresses alone, without their functions, files and lines.
func (in *inspector) made(id nodeID) {
	if int(id) >= len(in.src) {
		in.src = slices.Grow(in.src, int(id)+1-len(in.src))[:int(id)+1]
	}
	s := &in.src[id]
	s.gen = in.e.n(id).gen
	s.n = uint8(runtime.Callers(3, s.pc[:]))
}

// uiPackage prefixes the names of the functions of package ui.
const uiPackage = "github.com/egoist/mygo/ui."

// source returns the file and line of the innermost call outside package
// ui that made node id, or "" when it is not known.
func (in *inspector) source(id nodeID) string {
	if int(id) >= len(in.src) || in.src[id].gen != in.e.n(id).gen || in.src[id].n == 0 {
		return ""
	}
	s := &in.src[id]
	frames := runtime.CallersFrames(s.pc[:s.n])
	for {
		f, more := frames.Next()
		if f.Function != "" && !strings.HasPrefix(f.Function, uiPackage) && !strings.HasPrefix(f.Function, "runtime.") &&
			!strings.HasPrefix(f.Function, "testing.") && !strings.HasPrefix(f.Function, "github.com/egoist/mygo/internal/reactive.") {
			return f.File + ":" + strconv.Itoa(f.Line)
		}
		if !more {
			return ""
		}
	}
}

// clip returns s cut to n runes, on one line.
func clip(s string, n int) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i] + "…"
	}
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n]) + "…"
}

// roleName returns the widget a role says an element is.
func roleName(r AccessRole) string {
	switch r {
	case platform.RoleText:
		return "Text"
	case platform.RoleButton:
		return "Button"
	case platform.RoleLink:
		return "Link"
	case platform.RoleCheckBox:
		return "Checkbox"
	case platform.RoleRadio:
		return "Radio"
	case platform.RoleSwitch:
		return "Switch"
	case platform.RoleSlider:
		return "Slider"
	case platform.RoleProgress:
		return "ProgressBar"
	case platform.RoleTextField:
		return "TextInput"
	case platform.RoleImage:
		return "Image"
	case platform.RoleList:
		return "List"
	case platform.RoleListItem:
		return "ListItem"
	case platform.RoleScroll:
		return "ScrollView"
	case platform.RoleDialog:
		return "Dialog"
	case platform.RoleAlertDialog:
		return "AlertDialog"
	case platform.RolePopup:
		return "Popover"
	case platform.RoleTooltip:
		return "Tooltip"
	case platform.RoleMenu:
		return "Menu"
	case platform.RoleMenuItem:
		return "MenuItem"
	case platform.RoleMenuItemCheckBox:
		return "MenuItemCheckbox"
	case platform.RoleMenuItemRadio:
		return "MenuItemRadio"
	case platform.RoleMenuButton:
		return "MenuButton"
	case platform.RolePopUpButton:
		return "Select"
	case platform.RoleComboBox:
		return "Combobox"
	case platform.RoleSeparator:
		return "Divider"
	case platform.RoleStatus:
		return "Status"
	case platform.RoleTable:
		return "Table"
	case platform.RoleRow:
		return "TableRow"
	case platform.RoleCell:
		return "Cell"
	case platform.RoleColumnHeader:
		return "ColumnHeader"
	case platform.RoleTree:
		return "Tree"
	case platform.RoleTreeItem:
		return "TreeItem"
	case platform.RoleGrid:
		return "GridView"
	case platform.RoleTabList:
		return "Tabs"
	case platform.RoleTab:
		return "Tab"
	case platform.RoleTabPanel:
		return "TabPanel"
	case platform.RoleRadioGroup:
		return "RadioGroup"
	case platform.RoleSplitter:
		return "Splitter"
	case platform.RoleToolbar:
		return "Toolbar"
	case platform.RoleDisclosure:
		return "Disclosure"
	case platform.RoleNavigation:
		return "Navigation"
	case platform.RoleMeter:
		return "Meter"
	case platform.RoleStepper:
		return "Stepper"
	case platform.RoleDeletion:
		return "Deletion"
	case platform.RoleInsertion:
		return "Insertion"
	case platform.RoleToggleButton:
		return "ToggleButton"
	case platform.RoleColorWell:
		return "ColorWell"
	case platform.RoleMenuBar:
		return "MenuBar"
	case platform.RoleHeading:
		return "Heading"
	case platform.RoleRegion:
		return "Region"
	case platform.RoleLog:
		return "Log"
	case platform.RoleTimer:
		return "Timer"
	case platform.RoleAlert:
		return "Alert"
	case platform.RoleRowHeader:
		return "RowHeader"
	case platform.RoleSearch:
		return "Search"
	case platform.RoleArticle:
		return "Article"
	case platform.RoleTreeGrid:
		return "TreeGrid"
	case platform.RoleMain:
		return "Main"
	case platform.RoleBanner:
		return "Banner"
	case platform.RoleContentInfo:
		return "ContentInfo"
	case platform.RoleComplementary:
		return "Complementary"
	case platform.RoleForm:
		return "Form"
	}
	return ""
}

// inspTracks is where a grid's tracks went as it was last laid out, from
// its box's origin: the lines its layout overlay draws, from the left as
// they paint, which right to left (rtl) are the last first.
type inspTracks struct {
	gen        uint32
	cols, rows [][2]float32 // start and size
	w, h       float32
	rtl        bool
}

// gridTracks keeps where grid id's tracks went, for its overlay: right to
// left, its columns mirrored across its content box, w wide, as its
// children are.
func (in *inspector) gridTracks(id nodeID, x0, y0, w float32, rtl bool, r gridlayout.Result) {
	if in.tracks == nil {
		in.tracks = map[nodeID]*inspTracks{}
	}
	t := in.tracks[id]
	if t == nil {
		t = &inspTracks{}
		in.tracks[id] = t
	}
	t.gen = in.e.n(id).gen
	t.cols, t.rows = t.cols[:0], t.rows[:0]
	t.rtl = rtl
	for i, at := range r.ColAt {
		if rtl {
			at = w - at - r.Cols[i]
		}
		t.cols = append(t.cols, [2]float32{x0 + at, r.Cols[i]})
	}
	if rtl {
		slices.Reverse(t.cols)
	}
	for i, at := range r.RowAt {
		t.rows = append(t.rows, [2]float32{y0 + at, r.Rows[i]})
	}
	t.w, t.h = r.UsedW, r.UsedH
}
