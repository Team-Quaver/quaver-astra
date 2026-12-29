package editor

import (
	"hash/maphash"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// View makes a code editor of st's buffer, as Zed's: syntax
// highlighting, several carets and selections, soft wraps, folding,
// finding and replacing, completions, diagnostics, and the commands and
// key bindings of code editors (Command, DefaultBindings). Give it a
// size, as Fill or Grow; with FitContent it is as high as its lines.
//
// It is retained: each line in view is an element of its own, made as it
// comes into view and removed as it leaves it, which paints again only
// when what it shows changes. A key typed lays out and paints the line
// it is typed in and the carets; scrolling makes the lines coming into
// view and replays what the others painted, moved. A buffer of a million
// lines scrolls and edits as one of ten.
func View(st *State) ui.Element {
	c := ui.Current()
	if st.Buffer == nil {
		st.Buffer = NewBuffer("")
	}
	return st.ed.mount(c, st, st.Buffer, st.options)
}

// rowNode is the element of a line in view.
type rowNode struct {
	el   ui.Element
	line int
	// key is what the row painted last, as rowKey hashes it; pass the
	// layout that last placed it.
	key  uint64
	pass int
}

// hashSeed seeds the hashes of what rows paint.
var hashSeed = maphash.MakeSeed()

// mountHook, in tests, hears of the States mounted.
var mountHook func(st *State)

// mount makes the elements of an editor of buf, whose options opts
// gives as they are: a State's, or a side's of a diff (st nil).
func (ed *editor) mount(c *ui.Context, st *State, buf *Buffer, opts func() options) ui.Element {
	if mountHook != nil && st != nil {
		mountHook(st)
	}
	// The editor of a State made again while it shows, by a Dynamic,
	// whose cleanup runs once the new one is made: it is this one's now.
	ed.detach()
	ed.mounts++
	mount := ed.mounts
	ed.c, ed.st, ed.opts = c, st, opts
	ed.owner = reactive.CurrentOwner()
	ed.view.sys = c.TextSystem()
	ed.texts = l10n.In(c.Locale())
	// The theme as the editor is made, which followOptions follows.
	ed.uiTheme = ui.Untrack(c.Theme)
	ed.windowTheme = ed.uiTheme
	ed.init(buf, opts(), ed.uiTheme)
	ed.sync()
	ed.rows = map[int]*rowNode{}
	ed.frameNow = c.Now()
	ed.blinkStart = ed.frameNow
	label := ed.o.label
	switch {
	case label != "":
	case ed.o.diffSide == diffNewSide:
		label = ed.texts.NewText()
	case ed.o.diffSide == diffOldSide:
		label = ed.texts.OldText()
	default:
		label = ed.texts.CodeEditor()
	}
	root := ui.Box().Style(style.Overflow(style.Clip), style.Cursor(style.CursorText)).Role(ui.RoleTextField).Label(label)
	// A read-only editor is a client too, which input methods leave
	// (ReadOnly), for the pointer's cursor (PointerCursor).
	root.TextInputClient(ed)
	root.Multiline(true).AccessText(ed.accessText)
	if _, diff := opts().decor.(*diffSide); diff {
		// Its lines in view, each read as what it is.
		if ed.accessLinesFn == nil {
			ed.accessLinesFn = ed.accessLines
		}
		root.AccessChildren(ed.accessLinesFn)
	}
	root.OnKey(ed.onKey).OnPointer(ed.onPointer).DragWhere(ed.fingerDrags).
		OnScroll(func(ev ui.ScrollEvent) bool { return ed.onScroll(ev.Distance()) }).
		OnHover(ed.onHover).OnFocus(ed.onFocus).ContextMenu(ed.menu).Draw(ed.paintBackground)
	ed.root = root
	root.Children(func() {
		// The lines and the app's elements, under the carets and the
		// scroll bars, under the parts.
		ed.content = ui.Box().Placer(placedByEditor{}).Draw(ed.paintGutterBorder)
		ed.content.Children(func() {
			ed.lines = ui.Box().Placer(placedByEditor{})
			ed.elemBox = ui.Box().Placer(placedByEditor{})
		})
		ed.overlay = ui.Box().Draw(ed.paintOverlay)
		ed.mountParts(c)
	})
	root.Placer(ed)
	ed.unwatch = buf.watch(ed.watchBuffer(c))
	ui.OnCleanup(func() {
		if ed.mounts == mount {
			ed.detach()
		}
	})
	return root
}

// setBuffer switches a mounted editor to buf in place, keeping its
// elements and moving its watcher to the new buffer.
func (ed *editor) setBuffer(buf *Buffer) {
	if ed.view.buf == buf {
		return
	}
	if ed.unwatch != nil {
		ed.unwatch()
		ed.unwatch = nil
	}
	if ed.view.buf != nil {
		if ed.markedActive {
			ed.UnmarkText()
		}
		ed.resetForBuffer()
	}
	ed.view.setBuffer(buf)
	ed.sync()
	if ed.c != nil && buf != nil {
		ed.unwatch = buf.watch(ed.watchBuffer(ed.c))
	}
}

// detach lets go of the elements the editor was last made of, as they
// go: it stops following its buffer and blinking.
func (ed *editor) detach() {
	if ed.unwatch != nil {
		ed.unwatch()
		ed.unwatch = nil
	}
	ed.stopBlink()
	ed.caretGlide = nil
	ed.gesture = gesture{}
	ed.scrollbar = scrollbarDrag{}
	ed.root, ed.content, ed.overlay, ed.c = ui.Element{}, ui.Element{}, ui.Element{}, nil
	ed.rows = nil
}

// watchBuffer returns what hears of the buffer's edits, from any
// goroutine, and of what its highlighter found: the editor follows them
// in the next frame. It posts to c, the editor's as it starts watching,
// as ed.c changes on the main thread only.
func (ed *editor) watchBuffer(c *ui.Context) func(edit bool) {
	return func(edit bool) {
		ed.followBuffer(c, edit)
	}
}

// followBuffer has the editor follow an edit of its buffer, or what its
// highlighter found, in the next frame of c. A post that comes as the
// editor detaches, or once it is mounted elsewhere, finds ed.c no longer
// c and leaves it.
func (ed *editor) followBuffer(c *ui.Context, edit bool) {
	if c == nil {
		return
	}
	c.Post(func() {
		if ed.c != c {
			return
		}
		if edit && ed.view.buf != nil && ed.view.version == ed.view.buf.Version() {
			// The editor's own edit, which it follows already.
			return
		}
		if !edit {
			// The highlighter found tokens anew: cached lines may have
			// new tokens and brackets may be in strings now, or out.
			ed.view.syncHLRev()
		}
		ed.update()
	})
}

// update has the editor show its state in the next frame: it places its
// lines again, which paint again only where what they show changed.
func (ed *editor) update() {
	for _, m := range ed.minimaps {
		m.el.Relayout()
	}
	if ed.c == nil || !ed.root.Valid() {
		return
	}
	if ed.refocus {
		ed.refocus = false
		// The focus comes back, as the find bar closes: the view stays
		// where the user left it.
		ed.root.Focus(ui.FocusOptions{PreventScroll: true})
	}
	ed.root.Relayout()
	ed.updateParts()
	ed.notifyChanges()
}

// track has a binding reading the editor's text, selections or
// composition follow them (State.Version, CursorPos, Selections,
// Composing). Reading them may notify
// of the app's edit while the binding runs, a write the graph expects.
func (ed *editor) track() {
	if ed.changes == nil {
		ed.changes = reactive.NewSignal(uint64(0)).OwnedWrite()
	}
	ed.changes.Get()
}

// notifyChanges runs the bindings following the editor when its text,
// selections or composition changed: none until one reads them.
func (ed *editor) notifyChanges() {
	if ds, ok := ed.o.decor.(*diffSide); ok {
		// A diff's side: the changes follow its edits.
		ds.d.notifyChanges()
	}
	if ed.view.buf != nil {
		ed.view.buf.notifyEdits()
	}
	if ed.changes == nil || ed.view.buf == nil {
		return
	}
	h := ed.view.buf.Version()
	for _, s := range ed.sels {
		h = h*31 + uint64(s.anchor)
		h = h*31 + uint64(s.head)
	}
	if ed.markedActive {
		// The composition, as State.Composing and MarkedRange read it:
		// committing the text composed leaves the text as it was.
		h = h*31 + 1
		for _, m := range ed.marked {
			h = h*31 + uint64(m.Start)
			h = h*31 + uint64(m.End)
		}
	}
	if h != ed.changedKey {
		ed.changedKey = h
		ed.changes.Set(ed.changes.Peek() + 1)
	}
}

type scrollSnapshot struct {
	scrollY float64
	scrollX float32
	maxX    float32
	shown   [2]int
}

func (ed *editor) scrollState() scrollSnapshot {
	return scrollSnapshot{
		scrollY: ed.scrollY,
		scrollX: ed.scrollX,
		maxX:    ed.laidScrollX(),
		shown:   ed.shown,
	}
}

// trackScroll has a binding reading the editor's scroll offsets or visible
// lines follow them (State.ScrollY, ScrollX, MaxScrollX, VisibleLines).
func (ed *editor) trackScroll() {
	if ed.scrollChanges == nil {
		ed.scrollChanges = reactive.NewSignal(uint64(0)).OwnedWrite()
		ed.scrollKey = ed.scrollState()
	}
	ed.scrollChanges.Get()
}

// notifyScroll runs the bindings following the editor's scroll or viewport
// when ScrollY, ScrollX, MaxScrollX or VisibleLines changed: none until one
// reads them.
func (ed *editor) notifyScroll() {
	if ed.scrollChanges == nil {
		return
	}
	if cur := ed.scrollState(); cur != ed.scrollKey {
		ed.scrollKey = cur
		ed.scrollChanges.Set(ed.scrollChanges.Peek() + 1)
	}
}

// ContentSize is the editor's as a Placer: as high as its lines for an
// editor that fits them, else nothing of its own.
func (ed *editor) ContentSize() (float32, float32) {
	if !ed.o.fitContent {
		return 0, 0
	}
	ed.sync()
	ed.layout(ed.fitWidth(), ed.viewH, ed.scaleOr1())
	if _, diff := ed.o.decor.(*diffSide); !diff {
		ed.view.measureWraps(0, time.Second)
	}
	return 0, float32(ed.view.heights.total())
}

func (ed *editor) scaleOr1() float32 {
	if ed.view.scale > 0 {
		return ed.view.scale
	}
	return 1
}

// Place lays the lines in view out, makes the rows of those coming into
// view and removes those leaving it, and has the rows whose look changed
// paint again: the editor as a Placer.
func (ed *editor) Place(w, h float32) {
	if ed.c == nil {
		return
	}
	ed.followOptions()
	ed.sync()
	ed.syncGitDiff()
	ed.frameNow = ed.c.Now()
	if ed.popup.shown && ed.popup.version != ed.view.version {
		ed.closePopup()
	}
	if ed.find.open {
		ed.find.update(ed)
	}
	if ed.blinkAgain {
		ed.blinkAgain = false
		ed.caretsOn = true
		ed.startBlink()
	}
	v := &ed.view
	// Where the editor is in the window, as tests and a diff read it.
	ed.r = ed.root.Bounds()
	ed.r.W, ed.r.H = w, h
	ed.layout(w, h, ed.scaleOr1())
	if ed.beforePlace != nil {
		// A diff's side: the diff lays itself out around it.
		ed.beforePlace(w, h)
	}
	more := !v.measureWraps(ed.anchorLine, 4*time.Millisecond)
	if ed.goTo.open {
		ed.previewGoTo()
	}
	if ed.o.fitContent {
		ed.scrollY = 0
	} else if ed.o.sharedScroll == nil {
		ed.restoreScroll()
		ed.doReveal()
	}
	y0, y1 := ed.scrollY, ed.scrollY+float64(h)
	ed.hbarY = h - ed.barWidth()
	if at := ed.revealAt; at >= 0 {
		ed.revealAt = -1
		// As high as its lines, it has no scroll of its own: the
		// containers around it bring the text into view.
		if cr, ok := ed.caretRect(min(at, ed.view.text.Len())); ok && ed.o.fitContent {
			ed.root.Reveal(ui.Rect{X: ed.textX + cr.X - ed.scrollX, Y: float32(float64(cr.Y) - ed.scrollY), W: 1, H: cr.H})
		}
	}
	if ed.o.fitContent {
		// As high as its lines, in a scroll container: the lines the
		// window shows of it, and the horizontal scroll bar at the bottom
		// of what shows. It places again as that part changes.
		s := ed.root.Shown()
		y0, y1 = float64(s.Y), float64(s.Y+s.H)
		ed.hbarY = max(0, min(h, s.Y+s.H)) - ed.barWidth()
		ed.shownY = [2]float64{y0, y1}
		ed.pad = float64(max(s.H, 400))
	}
	first, last := ed.visibleLines(y0, y1)
	ed.shown = [2]int{first, last}
	if !v.advanceSyntax(last+1, 4*time.Millisecond) {
		more = true
	}
	v.approx = false
	for line := first; line <= last; line++ {
		if !v.heights.isHidden(line) {
			v.line(line)
		}
	}
	ed.paintedW = v.measured.widest()
	if ed.unclampedX > 0 {
		ed.scrollX, ed.unclampedX = ed.unclampedX, 0
	}
	ed.scrollX = max(0, min(ed.scrollX, ed.maxScrollX()))
	ed.followSticky()
	ed.frame = frame{}
	ed.frame.first, ed.frame.last = first, last
	ed.prepare(&ed.frame)

	// The rows of the lines in view. Those leaving it show the lines
	// coming into it, as a list's cells are reused, and the rest go.
	ed.pass++
	h64 := &v.heights
	coming := ed.coming[:0]
	for line := first; line <= last && line < h64.n; line++ {
		g := h64.geometry(line)
		if g.hidden && g.bottom <= g.top {
			continue
		}
		r := ed.rows[line]
		if r == nil {
			coming = append(coming, line)
			continue
		}
		ed.placeRow(r, line, g, w)
	}
	free := ed.free[:0]
	for line, r := range ed.rows {
		if r.pass != ed.pass {
			free = append(free, r)
			delete(ed.rows, line)
		}
	}
	for _, line := range coming {
		var r *rowNode
		if n := len(free); n > 0 {
			r, free = free[n-1], free[:n-1]
			r.line, r.key = line, 0
			ed.rows[line] = r
		} else {
			r = ed.makeRow(line)
		}
		ed.placeRow(r, line, h64.geometry(line), w)
	}
	for i, r := range free {
		r.el.Remove()
		free[i] = nil
	}
	ed.coming, ed.free = coming, free[:0]
	for _, line := range ed.repaintLines {
		if r := ed.rows[line]; r != nil {
			r.el.Repaint()
		}
	}
	ed.repaintLines = ed.repaintLines[:0]
	ed.placeElements(w, h)
	ed.lines.Place(0, 0, w, h)
	ed.elemBox.Place(0, 0, w, h)
	ed.content.Place(0, 0, w, h)
	ed.overlay.Place(0, 0, w, h)
	if k := ed.overlayKey(); k != ed.overlayPainted {
		ed.overlayPainted = k
		ed.overlay.Repaint()
	}
	if k := ed.backgroundKey(w, h); k != ed.bgPainted {
		ed.bgPainted = k
		ed.root.Repaint()
		ed.content.Repaint()
	}
	ed.placeParts(w, h)
	ed.syncParts()
	ed.followMinimaps()
	if ed.afterPlace != nil {
		ed.afterPlace()
	}
	ed.notifyScroll()
	if v.approx || more {
		// The highlighter or the wraps have more to do: another frame
		// shows what they find.
		ed.nextFrame()
	}
	if ed.gesture.active && ed.autoscrolling() {
		ed.later(16*time.Millisecond, ed.autoscrollTick)
	} else {
		ed.autoAt = time.Time{}
	}
	ed.keepShapes(first, last)
	v.endFrame()
	if ds, ok := ed.o.decor.(*diffSide); ok && ds.unified {
		ds.d.oldView.endFrame()
	}
}

// keepShapes keeps the shapes of the rows in view, and of their numbers,
// which rows painted in an earlier frame show still: the shape cache
// keeps what a frame used, and the rows that did not change paint
// nothing.
func (ed *editor) keepShapes(first, last int) {
	v := &ed.view
	h := &v.heights
	numbers := ed.numbersOn() && ed.gutterW > 0
	cur := v.text.LineOf(ed.primary().head)
	for line := first; line <= last && line < h.n; line++ {
		g := h.geometry(line)
		if g.hidden {
			continue
		}
		l := v.line(line)
		for ri := range l.rows {
			y := g.rows + float64(ri)*float64(l.rowHeight) - ed.scrollY
			if y+float64(l.rowHeight) < 0 || y > float64(ed.r.H) {
				continue
			}
			for pi := range l.rows[ri].pieces {
				if pc := &l.rows[ri].pieces[pi]; pc.l != nil {
					l.owner.shaped.keep(pc.l)
				}
			}
		}
		if numbers {
			n := line + 1
			if ed.o.decor != nil {
				n = ed.o.decor.number(line)
			}
			if ed.o.lineNumbers == LineNumbersRelative && line != cur {
				n = max(line-cur, cur-line)
			}
			if n >= 0 {
				v.shaped.get(strconv.Itoa(n), v.style)
			}
		}
	}
}

// placedByEditor is the Placer of the element holding the lines, which
// the editor's own places (Place).
type placedByEditor struct{}

func (placedByEditor) ContentSize() (float32, float32) { return 0, 0 }
func (placedByEditor) Place(w, h float32)              {}

// nextFrame has the editor placed again in the next frame, as work
// left for it, the highlighter's or the wraps', goes on.
func (ed *editor) nextFrame() {
	if ed.c == nil || ed.nextSet {
		return
	}
	ed.nextSet = true
	ed.c.Post(func() {
		ed.nextSet = false
		ed.update()
	})
}

// later runs fn after d, once: a second asking before it ran waits for
// the first.
func (ed *editor) later(d time.Duration, fn func()) {
	if ed.c == nil || ed.laterSet {
		return
	}
	ed.laterSet = true
	ed.c.After(d, func() {
		ed.laterSet = false
		fn()
	})
}

// autoscrollTick scrolls a drag held past the edges, and goes on while it
// is held there.
func (ed *editor) autoscrollTick() {
	if ed.autoscroll() {
		ed.update()
	}
}

// autoscrolling reports whether a drag is held past the edges.
func (ed *editor) autoscrolling() bool {
	if past(ed.pointer.Y, 0, ed.viewH) != 0 {
		return true
	}
	return !ed.view.wrap && ed.gesture.drag == nil && past(ed.pointer.X, ed.textX, ed.r.W-ed.trackWidth()) != 0
}

// placeRow places the row of a line in view, and has it paint again when
// what it paints changed.
func (ed *editor) placeRow(r *rowNode, line int, g lineGeometry, w float32) {
	r.pass = ed.pass
	r.el.Place(0, ed.lineY(g), w, float32(g.bottom-g.top))
	if k := ed.rowKey(line, g); k != r.key {
		r.key = k
		r.el.Repaint()
	}
}

// makeRow makes the element of a line.
func (ed *editor) makeRow(line int) *rowNode {
	r := &rowNode{line: line}
	ed.lines.Children(func() {
		r.el = ui.Box().Draw(func(p *ui.Painter, box ui.Rect) { ed.paintRow(p, box, r.line) })
	})
	ed.rows[line] = r
	return r
}

// lineY returns where a line's top shows in the editor: on a whole
// device pixel, where lines that stay in view as it scrolls replay what
// they painted, moved.
func (ed *editor) lineY(g lineGeometry) float32 {
	s := float64(ed.scaleOr1())
	return float32(math.Round((g.top-ed.scrollY)*s) / s)
}

// followOptions takes the options of the State as they are now, and the
// window's theme: a change of how the editor looks has every row and the
// overlay paint again (lookGen).
func (ed *editor) followOptions() {
	if ed.opts != nil {
		ed.o = ed.opts()
	}
	ed.view.semantic.set(ed.o.semantic)
	ed.view.bracketColors = ed.o.bracketColors
	if ed.view.invisibles == ed.o.noInvisibles {
		// The boxes take room: the lines are laid out anew, and paint again.
		ed.view.setInvisibles(!ed.o.noInvisibles)
		ed.lookGen++
	}
	if ed.c == nil {
		return
	}
	// uiTheme is not the window's while it is drawn inactive, but the copy
	// of it with its accent faded (followTheme).
	t := ed.c.Theme()
	if t != ed.windowTheme || ed.o.theme != ed.themeOpt || ed.theme == nil {
		if t != ed.windowTheme {
			ed.windowTheme, ed.uiTheme = t, t
		}
		ed.themeOpt = ed.o.theme
		ed.theme = ed.o.theme.resolve(ed.uiTheme)
		ed.view.setTheme(ed.theme)
		ed.lookGen++
	}
	ed.barStyle = barStyle(ed.o.scrollbar, ed.uiTheme)
	if ed.o.hideScrollbars {
		// Bars taken away while a thumb is dragged let it go.
		ed.scrollbar = scrollbarDrag{}
	}
	if k := ed.optionsKey(); k != ed.optsKey {
		ed.optsKey = k
		ed.lookGen++
	}
	if (ed.o.cursorShape == CursorNone) != ed.noCursor {
		// The carets go or come back: their blinking with them.
		ed.noCursor = ed.o.cursorShape == CursorNone
		if ed.noCursor {
			ed.stopBlink()
		} else if ed.focused {
			ed.caretsOn = true
			ed.startBlink()
		}
	}
}

// optionsKey hashes the options that change how every row looks.
func (ed *editor) optionsKey() uint64 {
	h := ed.hash
	if h == nil {
		h = newHasher()
		ed.hash = h
	}
	o := &ed.o
	h.h.Reset()
	h.bool(o.readOnly)
	h.str(o.font.Family)
	h.f32(o.font.Size)
	h.int(o.font.Weight)
	h.bool(o.font.Italic)
	h.str(o.font.Features)
	h.f32(o.lineHeight)
	h.int(o.tabSize)
	h.int(int(o.indent))
	h.bool(o.wrap)
	h.int(o.wrapColumn)
	h.int(int(o.textAlign))
	h.int(int(o.lineNumbers))
	h.int(int(o.whitespace))
	h.int(len(o.wrapGuides))
	for _, g := range o.wrapGuides {
		h.int(g)
	}
	h.bool(o.indentGuides)
	h.bool(o.bracketColors)
	h.bool(o.folding)
	h.bool(o.activeLine)
	h.int(int(o.cursorShape))
	h.str(o.placeholder)
	h.bool(o.markColumn)
	h.color(o.markHint.Color)
	h.int(int(o.markHint.Icon))
	for _, ms := range [2][]GutterMark{o.gutterMarks, o.outerMarks} {
		h.int(len(ms))
		for _, m := range ms {
			h.int(m.Line)
			h.color(m.Color)
			h.int(int(m.Icon))
		}
	}
	h.int(len(o.backgrounds))
	for _, b := range o.backgrounds {
		h.int(b.First)
		h.int(b.Last)
		h.color(b.Color)
	}
	h.int(len(o.textBgs))
	for _, b := range o.textBgs {
		h.int(b.Start)
		h.int(b.End)
		h.color(b.Color)
	}
	h.bool(o.keepScrollbars)
	h.bool(o.hideScrollbars)
	h.bool(o.noScrollbar)
	h.bool(o.noScrollbarCarets)
	bs := ed.barStyle
	h.f32(bs.TrackWidth)
	h.f32(bs.ThumbWidth)
	h.f32(bs.Radius)
	h.bool(bs.Square)
	h.bool(bs.Flush)
	h.f32(bs.MinLength)
	h.f32(bs.MaxLengthRatio)
	h.color(bs.Track)
	h.color(bs.Thumb)
	h.color(bs.Hover)
	h.color(bs.Active)
	h.int(o.minDigits)
	h.f32(o.gutterPad)
	h.int(int(o.wrapIndent))
	h.bool(o.signs)
	h.bool(o.diffBase != nil || o.changeColumn)
	h.bool(ed.toggledWrap)
	h.bool(ed.toggledNumbers)
	return h.sum()
}

// hasher hashes what a row or the overlay paints.
type hasher struct{ h maphash.Hash }

func newHasher() *hasher {
	h := &hasher{}
	h.h.SetSeed(hashSeed)
	return h
}

func (h *hasher) int(v int) {
	var b [8]byte
	for i := range b {
		b[i] = byte(v >> (8 * i))
	}
	h.h.Write(b[:])
}

func (h *hasher) f32(v float32) { h.int(int(math.Float32bits(v))) }
func (h *hasher) f64(v float64) { h.int(int(math.Float64bits(v))) }
func (h *hasher) str(s string)  { h.int(len(s)); h.h.WriteString(s) }
func (h *hasher) bool(b bool) {
	if b {
		h.int(1)
	} else {
		h.int(0)
	}
}
func (h *hasher) color(c style.Color) { h.int(int(c.R) | int(c.G)<<8 | int(c.B)<<16 | int(c.A)<<24) }
func (h *hasher) sum() uint64         { return h.h.Sum64() }

// hashInlayColors adds the colors of l's inlays to h: a color set
// alone repaints the same displayed text.
func (v *view) hashInlayColors(h *hasher, l *lineLayout) {
	for _, in := range v.inlaysIn(l.start, l.start+len(l.text)) {
		h.color(in.color)
	}
}

// rowKey hashes what the row of line paints: its text and tokens, the
// look of the editor, and what of the selections, matches, brackets,
// diagnostics and gutter falls on it. A row whose key is unchanged keeps
// what it painted.
func (ed *editor) rowKey(line int, g lineGeometry) uint64 {
	v := &ed.view
	f := &ed.frame
	h := ed.hash
	if h == nil {
		h = newHasher()
		ed.hash = h
	}
	h.h.Reset()
	h.int(ed.lookGen)
	h.f32(ed.r.W)
	h.f32(ed.textX)
	h.f32(ed.gutterW)
	h.f32(ed.scrollX)
	h.f64(g.below - g.top)
	h.f64(g.rows - g.top)
	if g.bottom-g.top > float64(ed.r.H) {
		// Taller than the view: it paints what of it shows.
		h.f64(max(g.top, ed.scrollY) - g.top)
		h.f64(min(g.bottom, ed.scrollY+float64(ed.r.H)) - g.top)
	}
	h.int(int(ed.o.cursorShape))
	h.bool(ed.focused)
	h.int(int(ed.o.whitespace))
	l := v.line(line)
	h.str(l.disp)
	// What its spaces show: a tab, an invisible character in its box or
	// plain ones can show the same text.
	for _, s := range l.segs {
		h.int(s.disp)
		h.int(int(s.kind))
	}
	h.int(len(l.rows))
	for _, r := range l.rows {
		h.int(r.from)
		h.int(r.to)
		h.f32(r.indent)
	}
	for _, t := range l.toks {
		h.int(t.End)
		h.int(int(t.Kind))
	}
	v.hashInlayColors(h, l)
	h.f32(l.rowHeight)
	if v.bracketColors {
		depth, known := ed.bracketDepth(line)
		h.int(depth)
		h.bool(known)
	}
	// Offsets relative to the line's start, which an edit above moves.
	a, z := l.start, l.start+len(l.text)
	for _, t := range v.semantic.between(a, z) {
		if t.Start < z && t.End > a {
			h.int(max(t.Start, a) - a)
			h.int(min(t.End, z) - a)
			h.int(int(t.Kind))
		}
	}
	// The gutter: the number, the caret's line, marks, folds, changes.
	cur := f.primaryLine
	n := line + 1
	if ed.o.decor != nil {
		n = ed.o.decor.number(line)
	}
	if ed.o.lineNumbers == LineNumbersRelative && line != cur {
		n = max(line-cur, cur-line)
	}
	h.int(n)
	h.bool(f.activeLines[line])
	for _, m := range ed.o.gutterMarks {
		if m.Line == line {
			h.color(m.Color)
			h.int(int(m.Icon))
		}
	}
	h.bool(ed.markHintLine(line))
	folded, visible := ed.foldMarker(line)
	h.bool(visible)
	if visible {
		h.bool(folded)
		h.bool(line == ed.hoverLine)
	}
	if ed.gitDiff != nil {
		h.int(ed.gitDiff.status(line))
	}
	if ed.o.decor != nil {
		s := ed.o.decor.lineStyle(line)
		h.color(s.bg)
		h.color(s.gutter)
		h.color(s.number)
		h.color(s.bar)
		h.bool(s.stripes)
		h.str(s.sign)
		h.color(s.edgeTop)
		h.color(s.edgeBottom)
		for _, w := range ed.o.decor.words(line) {
			h.int(w.start)
			h.int(w.end)
		}
		if ds, ok := ed.o.decor.(*diffSide); ok {
			above, below := v.heights.blocksOf(line)
			for _, blks := range [][]block{above, below} {
				for i := range blks {
					b := &blks[i]
					h.int(int(b.kind))
					h.f32(b.height)
					switch b.kind {
					case blockSpacer:
						// Blank or hatched.
						h.int(b.from)
					case blockDeleted:
						ds.hashDeleted(h, b)
					}
				}
			}
		}
	}
	// The selections, compositions, matches, brackets, diagnostics and the
	// link on the line.
	for _, s := range selectionsIn(ed.sels, a, z) {
		if !s.empty() && s.end() >= a && s.start() <= z {
			h.int(max(s.start(), a-1) - a)
			h.int(min(s.end(), z+1) - a)
			// The selected rows of the lines above and below, which
			// round the corners they leave uncovered (paintLine).
			if len(l.rows) > 0 {
				left, right, ok := ed.selectionNeighbor(line, 0, s, f, false)
				h.bool(ok)
				h.f32(left)
				h.f32(right)
				left, right, ok = ed.selectionNeighbor(line, len(l.rows)-1, s, f, true)
				h.bool(ok)
				h.f32(left)
				h.f32(right)
			}
		}
	}
	if ed.markedActive {
		for _, m := range ed.marked {
			if m.End > a && m.Start < z {
				h.int(m.Start - a)
				h.int(m.End - a)
			}
		}
	}
	for _, m := range f.matches {
		if m.end >= a && m.start <= z {
			h.int(m.start - a)
			h.int(m.end - a)
			h.bool(m == f.current)
		}
	}
	h.str(f.occurrence)
	if f.bracketsOK {
		for _, b := range f.brackets {
			if b.Start >= a && b.Start < z {
				h.int(b.Start - a)
				h.int(b.End - a)
			}
		}
	}
	for _, d := range ed.diags {
		if d.End >= a && d.Start <= z {
			h.int(d.Start - a)
			h.int(d.End - a)
			h.int(int(d.Severity))
		}
	}
	for _, b := range f.texts {
		if b.End > a && b.Start < z {
			h.int(b.Start - a)
			h.int(b.End - a)
			h.color(b.Color)
		}
	}
	if ed.link[1] > ed.link[0] && ed.link[0] >= a && ed.link[1] <= z {
		h.int(ed.link[0] - a)
		h.int(ed.link[1] - a)
	}
	if ed.o.indentGuides {
		h.int(ed.lineIndent(line))
		if ag := f.activeGuide; ag.level >= 0 && line >= ag.from && line <= ag.to {
			h.int(ag.level)
		}
	}
	if ed.view.text.Len() == 0 {
		h.str(ed.o.placeholder)
	}
	return h.sum()
}

// resolveColor resolves a theme or adaptive color for hashing so changes
// between Palette tokens or LightDark colors produce distinct overlay keys.
func (ed *editor) resolveColor(c style.Color) style.Color {
	if ed.uiTheme != nil {
		return ed.uiTheme.Resolve(c)
	}
	return c
}

// overlayKey hashes what the overlay paints: the carets and the scroll bars.
func (ed *editor) overlayKey() uint64 {
	h := ed.hash
	if h == nil {
		h = newHasher()
		ed.hash = h
	}
	sticky := ed.stickyKeys()
	h.h.Reset()
	h.int(ed.lookGen)
	h.bool(ed.caretsOn)
	h.bool(ed.focused)
	h.int(int(ed.o.cursorShape))
	if ed.o.smoothCaret {
		h.bool(true)
		h.bool(ed.gesture.active)
		h.bool(ed.markedActive)
	}
	h.f32(ed.r.W)
	h.f32(ed.r.H)
	h.f64(ed.scrollY)
	h.f32(ed.scrollX)
	h.f32(ed.textX)
	if ed.caretsOn || ed.o.cursorShape == CursorBlock {
		var a, z int
		visibleOnly := len(ed.sels) > maxScrollbarCarets
		if visibleOnly {
			a, z = ed.view.text.LineStart(ed.shown[0]), ed.view.text.LineEnd(ed.shown[1])
		}
		for _, s := range ed.sels {
			if visibleOnly && (s.head < a || s.head > z) {
				// These carets neither paint nor mark the scrollbar.
				// Keep their line and shape measurements, but do not
				// calculate geometry just to hash an invisible caret.
				ed.keepOffscreenCaret(s.head)
				continue
			}
			cr, ok := ed.caretRect(s.head)
			if ed.o.smoothCaret {
				h.int(s.id)
				h.int(s.head)
				h.bool(s.empty())
			}
			h.bool(ok)
			h.f32(cr.X)
			h.f32(cr.Y)
			h.f32(cr.H)
			h.bool(s.head > s.anchor)
		}
	}
	h.f64(ed.scrollMax())
	h.f32(ed.contentWidth())
	for i := range ed.sticky {
		h.int(int(sticky[i]))
	}
	h.bool(ed.pointerIn)
	h.bool(ed.barsHovered())
	h.int(int(ed.region))
	h.bool(ed.scrollbar.active)
	h.bool(ed.scrollbar.horizontal)
	h.bool(ed.find.open)
	h.int(len(ed.find.matches))
	h.int(len(ed.sels))
	if ed.view.buf != nil {
		h.int(int(ed.view.version))
	}
	vBar, hBar := ed.scrollbars()
	h.bool(vBar)
	h.bool(hBar)
	if vBar {
		h.int(int(ed.view.heights.version))
		h.int(int(ed.view.heights.wraps.version))
		if ds, isDiff := ed.o.decor.(*diffSide); isDiff {
			h.int(int(ds.d.model.version))
			h.int(ds.d.blocksV)
			h.int(int(ds.d.Layout))
			h.bool(ds.d.Connectors)
			h.bool(ds.d.Editable)
			oldH := &ds.d.eds[0].view.heights
			if ds.d.Layout == DiffUnified {
				oldH = &ds.d.oldView.heights
			}
			h.int(int(oldH.version))
			h.int(int(oldH.wraps.version))
			marks := ds.d.ScrollMarks[:min(len(ds.d.ScrollMarks), maxScrollMarks)]
			h.int(len(marks))
			for _, m := range marks {
				h.int(int(m.Side))
				h.int(m.Start)
				h.int(m.End)
				h.color(ed.resolveColor(m.Color))
			}
		} else if gd := ed.gitDiff; gd != nil {
			h.bool(true)
			h.int(int(gd.d.version))
		} else {
			h.bool(false)
		}
		marks := ed.o.scrollMarks[:min(len(ed.o.scrollMarks), maxScrollMarks)]
		h.int(len(marks))
		for _, m := range marks {
			h.int(m.Start)
			h.int(m.End)
			h.color(ed.resolveColor(m.Color))
		}
		diags := ed.diags[:min(len(ed.diags), 2001)]
		h.int(len(diags))
		for _, d := range diags {
			h.int(d.Start)
			h.int(int(d.Severity))
		}
	}
	return h.sum()
}

// backgroundKey hashes the background and gutter border under the lines.
func (ed *editor) backgroundKey(w, h float32) uint64 {
	hs := ed.hash
	hs.h.Reset()
	hs.int(ed.lookGen)
	hs.f32(w)
	hs.f32(h)
	hs.f32(ed.gutterW)
	hs.color(ed.theme.Background)
	hs.bool(ed.theme.Transparent)
	return hs.sum()
}

// The editor's handlers of the element's input, as InputEvents.

func (ed *editor) onKey(k ui.KeyEvent) bool {
	ed.followOptions()
	if !ed.root.Focused() && !ed.takesInnerKey(k) {
		return false
	}
	if ed.markedActive && k.Mods&^ui.Shift == 0 && k.Key != ui.KeyUnknown {
		// What an input method composes takes its keys, as Enter
		// choosing a candidate.
		return false
	}
	took := ed.input(InputEvent{Kind: InputKeyDown, Key: k.Key, Code: k.Code, Mods: k.Mods, Repeat: k.Repeat, Time: ed.now()})
	ed.afterInput()
	return took
}

func (ed *editor) onPointer(ev ui.PointerEvent) {
	ed.followOptions()
	in := InputEvent{X: ev.X, Y: ev.Y, Button: ev.Button, Clicks: ev.Clicks, Mods: ev.Mods, Time: ed.now()}
	switch ev.Kind {
	case ui.PointerPress:
		in.Kind = InputPointerDown
	case ui.PointerMove:
		in.Kind = InputPointerMove
	case ui.PointerRelease:
		in.Kind = InputPointerUp
	case ui.PointerCancel:
		in.Kind, in.Canceled = InputPointerUp, true
	}
	ed.input(in)
	ed.afterInput()
}

// Viewer returns the diff viewer the editor is a side of, whose context
// menu, if the app gave it one, replaces the editor's (ui.TextInputClient).
func (ed *editor) Viewer() ui.Element {
	if ds, ok := ed.o.decor.(*diffSide); ok {
		return ds.d.root
	}
	return ui.Element{}
}

// PointerCursor hears the pointer move over the editor unpressed, and
// tells the cursor to show there (ui.TextInputClient).
func (ed *editor) PointerCursor(x, y float32) style.CursorShape {
	if ed.c == nil {
		// Unmounted, as a diff's side its layout no longer shows.
		return 0
	}
	ed.followOptions()
	if ed.input(InputEvent{Kind: InputPointerMove, X: x, Y: y, Button: -1, Mods: ed.c.Modifiers(), Time: ed.now()}) {
		ed.afterInput()
	}
	ed.armHover()
	switch {
	case ed.link[1] > ed.link[0], y < ed.stickyHeight():
		return style.CursorPointer
	case ed.region == regionText:
		// A fold's placeholder unfolds when clicked (pointerDown).
		if _, ok := ed.foldPlaceholderAt(ed.toContent(x, y)); ok {
			return style.CursorPointer
		}
		return style.CursorText
	}
	return style.CursorDefault
}

func (ed *editor) onScroll(dx, dy float32) bool {
	ed.followOptions()
	took := ed.input(InputEvent{Kind: InputScroll, DX: dx, DY: dy, Mods: ed.c.Modifiers(), Time: ed.now()})
	ed.afterInput()
	return took
}

func (ed *editor) onHover(in bool) {
	if in {
		return
	}
	// The pointer left: the scroll bars' thumbs go, and what rested.
	ed.pointerIn = false
	ed.markTip = ""
	ed.hoverLine = -1
	ed.link = [2]int{}
	h := &ed.hover
	h.pending, h.restOff = false, -1
	if h.shown && h.byPointer && !h.over {
		ed.scheduleHoverHide()
	}
	ed.update()
}

func (ed *editor) onFocus(on bool) {
	if on == ed.focused {
		return
	}
	ed.focused = on
	if ed.focusHook != nil {
		ed.focusHook(on)
	}
	if on {
		ed.caretsOn = true
		ed.startBlink()
	} else {
		ed.stopBlink()
		ed.caretsOn = false
		ed.caretGlide = nil
		// A press on a completion takes the focus as it chooses it: the
		// list closes after, if the editor has not the keyboard again.
		if ed.c != nil {
			ed.c.Post(func() {
				if !ed.focused && ed.complete.open() {
					ed.complete.close()
					ed.update()
				}
			})
		} else if ed.complete.open() {
			ed.complete.close()
		}
		ed.gesture.active = false
		if ed.markedActive {
			ed.UnmarkText()
		}
	}
	ed.update()
}

// afterInput shows what an event changed.
func (ed *editor) afterInput() {
	if ed.blinkAgain {
		ed.caretsOn = true
		ed.startBlink()
	}
	ed.update()
}

// now is the window's time, as Testers advance it.
func (ed *editor) now() time.Time {
	if ed.c != nil {
		return ed.c.Now()
	}
	return time.Now()
}

// blinkInterval is how long the caret shows and hides, as Zed's.
const blinkInterval = 500 * time.Millisecond

// blinkFor is how long the carets blink after a key typed, a move of the
// caret or the focus coming: then they stay shown, and the window sleeps.
const blinkFor = 30 * time.Second

// startBlink shows the carets, and blinks them from now on for blinkFor
// while the editor has the keyboard, then leaves them shown so the window
// sleeps.
func (ed *editor) startBlink() {
	ed.stopBlink()
	if ed.c == nil || !ed.focused || ed.o.cursorShape == CursorNone {
		return
	}
	ed.blinkStart = ed.now()
	ed.blinkGen++
	gen := ed.blinkGen
	var tick func()
	tick = func() {
		if gen != ed.blinkGen || ed.c == nil {
			return
		}
		ed.blinkCancel = nil
		if !ed.focused || ed.o.cursorShape == CursorNone {
			return
		}
		if ed.now().Sub(ed.blinkStart) >= blinkFor {
			// It has blinked long enough: the carets stay shown, asking
			// for no frames until a key or a move starts them again.
			if !ed.caretsOn {
				ed.caretsOn = true
				ed.overlayPainted = 0
				if ed.overlay.Valid() {
					ed.overlay.Repaint()
				}
			}
			return
		}
		on := ed.gesture.active || !ed.caretsOn
		if on != ed.caretsOn {
			ed.caretsOn = on
			ed.overlayPainted = 0
			if ed.overlay.Valid() {
				ed.overlay.Repaint()
			}
		}
		ed.blinkCancel = ed.c.After(blinkInterval, tick)
	}
	ed.blinkCancel = ed.c.After(blinkInterval, tick)
}

func (ed *editor) stopBlink() {
	ed.blinkGen++
	if ed.blinkCancel != nil {
		ed.blinkCancel()
		ed.blinkCancel = nil
	}
}

// menu is the editor's context menu: the editing commands, folding, and
// the app's items.
func (ed *editor) menu(m *ui.Menu) {
	tx := ed.texts
	has := slices.ContainsFunc(ed.sels, func(s sel) bool { return !s.empty() })
	ro := ed.o.readOnly
	run := func(cmd Command) func() {
		return func() {
			ed.runRetried(cmd)
			ed.afterInput()
		}
	}
	if ed.o.onDefinition != nil {
		m.Item(tx.GoToDefinition()).Shortcut(0, ui.KeyF12).OnClick(run(GoToDefinition))
		m.Separator()
	}
	m.Item(tx.Cut()).Shortcut(ui.Cmd, ui.KeyX).Disabled(ro).OnClick(run(Cut))
	m.Item(tx.Copy()).Shortcut(ui.Cmd, ui.KeyC).OnClick(run(Copy))
	m.Item(tx.Paste()).Shortcut(ui.Cmd, ui.KeyV).Disabled(ro).OnClick(run(Paste))
	m.Separator()
	m.Item(tx.SelectAll()).Shortcut(ui.Cmd, ui.KeyA).OnClick(run(SelectAll))
	if !ro {
		m.Item(tx.ToggleComment()).Shortcut(ui.Cmd, ui.KeySlash).OnClick(run(ToggleComment))
	}
	m.Submenu(tx.Selection(), func(m *ui.Menu) {
		m.Item(tx.SelectNextOccurrence()).Shortcut(ui.Cmd, ui.KeyD).OnClick(run(SelectNext))
		m.Item(tx.SelectAllOccurrences()).Shortcut(ui.Cmd|ui.Shift, ui.KeyL).OnClick(run(SelectAllMatches))
		m.Item(tx.ExpandSelection()).OnClick(run(SelectLarger))
		m.Item(tx.SplitIntoLines()).Disabled(!has).OnClick(run(SplitSelectionIntoLines))
	})
	if !ro {
		m.Submenu(tx.Transform(), func(m *ui.Menu) {
			for _, it := range []struct {
				label string
				cmd   Command
			}{{tx.UpperCase(), Uppercase}, {tx.LowerCase(), Lowercase}, {tx.TitleCase(), TitleCase},
				{tx.SnakeCase(), SnakeCase}, {tx.KebabCase(), KebabCase}, {tx.CamelCase(), CamelCase}, {tx.PascalCase(), PascalCase},
				{"", NoCommand}, {tx.SortLines(), SortLines}, {tx.ReverseLines(), ReverseLines}, {tx.UniqueLines(), UniqueLines},
				{tx.JoinLines(), JoinLines}, {tx.TrimTrailingWhitespace(), TrimTrailingWhitespace}} {
				if it.cmd == NoCommand {
					m.Separator()
					continue
				}
				m.Item(it.label).OnClick(run(it.cmd))
			}
		})
	}
	if ed.o.folding {
		m.Submenu(tx.Folding(), func(m *ui.Menu) {
			m.Item(tx.Fold()).OnClick(run(Fold))
			m.Item(tx.Unfold()).OnClick(run(Unfold))
			m.Item(tx.FoldAll()).OnClick(run(FoldAll))
			m.Item(tx.UnfoldAll()).OnClick(run(UnfoldAll))
		})
	}
	if ed.o.contextMenu != nil {
		m.Separator()
		ed.o.contextMenu(m)
	}
}

// The editor's own options as the input methods read them.

func (ed *editor) NoInputMethod() bool { return ed.o.noInputMethod }
func (ed *editor) ReadOnly() bool      { return ed.o.readOnly }
