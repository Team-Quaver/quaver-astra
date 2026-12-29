package ui

import (
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// A finger edits text as phones have it: a word chosen by holding it,
// handles at the selection's ends that drag them, with the system's
// magnifier, and the system's menu of what to do with it. The handles
// draw over everything, and take the fingers near them before what is
// under them. All of it is the fingers' (touch.go): apps without touch
// link none of it.

// handleReach is how far from a handle, in DIPs, a finger takes it, and
// caretHandleFor how long Android's caret handle shows after the caret
// moved.
const (
	handleReach    = 22
	caretHandleFor = 4 * time.Second
)

// Which handle a finger holds.
const (
	handleNone = iota
	handleStart
	handleEnd
	handleCaret
)

// touchText is the handles of the focused text input.
type touchText struct {
	// id is the input that fingers last placed the selection or caret
	// of, 0 for none, and gen its generation.
	id  nodeID
	gen uint32
	// caretAt is when the caret handle started showing: keys typed hide
	// it.
	caretAt time.Time
	// held is the handle a finger holds, and scope or alone the
	// Selectable container or text whose selection it ends, nil for an
	// input's: Selecting is true of it until the finger lets go.
	held  int
	scope *selScope
	alone *textNode
	// menu says the system's edit menu shows, which menuFocus had the
	// focus as it came: it goes as a finger lands, keys type, or the
	// focus leaves what it was for, as Android's TextView has it.
	menu      bool
	menuFocus nodeID
	// tap is what had the focus as the finger last went down, with its
	// generation, selection and whether the edit menu was showing.
	tap textTap
	// keyboardShows counts finger taps on an already-focused editable
	// text input, asking mobile hosts to show the on-screen keyboard again.
	keyboardShows uint32
}

type textTap struct {
	focus    nodeID
	focusGen uint32
	sel      platform.TextRange
	menu     bool
}

func (f *fingers) keyboardShows() uint32 { return f.tx.keyboardShows }

// touchSurfaceHost is the side of a host whose surface is a touch
// screen's.
type touchSurfaceHost interface{ touchSurface() platform.TouchSurface }

func (h *windowHost) touchSurface() platform.TouchSurface {
	s, _ := h.conn.Surface.(platform.TouchSurface)
	return s
}

// touchSurface calls fn with the window's touch surface, where it has
// one.
func (f *fingers) touchSurface(fn func(platform.TouchSurface)) {
	if h, ok := f.e.host.(touchSurfaceHost); ok {
		if s := h.touchSurface(); s != nil {
			fn(s)
		}
	}
}

// textClient returns the client of the focused text input for touch
// selection handles, false without one or for a password, whose selection
// shows no handles. Read-only inputs and TextInputClients have no IME
// session, but their selections still show handles.
func (f *fingers) textClient() (contentClient, bool) {
	ed := f.e.editor()
	if ed == nil {
		return contentClient{}, false
	}
	switch ed := ed.(type) {
	case *clientEditor:
		if ed.focused() {
			return contentClient{ed}, true
		}
	case *textEdit:
		if !ed.password {
			return contentClient{ed.client()}, true
		}
	default:
		if a, ok := ed.inputState().Client.(*clientEditor); ok {
			return contentClient{a}, true
		}
	}
	return contentClient{}, false
}

// contentClient is the client of a text input in the content's DIPs,
// where fingers and the handles are, rather than the window's. It reads
// and moves the selection even when the client is read-only.
type contentClient struct{ *clientEditor }

func (c contentClient) Selection() platform.TextSelection {
	return c.selectionOf(c.focusedClient())
}

func (c contentClient) BoundsForRange(r platform.TextRange) (platform.RectF, platform.TextRange, bool) {
	return c.boundsOf(c.focusedClient(), r)
}

func (c contentClient) IndexForPoint(x, y float64) (int, bool) {
	return c.indexOf(c.focusedClient(), x, y)
}

func (c contentClient) setSelection(r platform.TextRange) bool {
	return c.setSelectionOf(c.focusedClient(), r)
}

// selEnds is where the ends of the selection a finger edits are, in the
// content: whether it is a caret, and whether each end shows, as what
// holds the text may scroll or clip one away.
type selEnds struct {
	start, end           platform.RectF
	caret                bool
	startShows, endShows bool
}

// inputHandles returns the client of the focused text input whose handles
// show, the places of its selection's ends in the content, and its range.
func (f *fingers) inputHandles() (c contentClient, s selEnds, sel platform.TextRange, ok bool) {
	e, t := f.e, &f.tx
	if t.id == 0 || t.id != e.focused || e.n(t.id).gen != t.gen || e.n(t.id).flags&flagRemoved != 0 {
		return contentClient{}, selEnds{}, sel, false
	}
	if c, ok = f.textClient(); !ok {
		return contentClient{}, selEnds{}, sel, false
	}
	sel = c.Selection().Range
	if sel.Start == sel.End && c.isReadOnly() {
		// Nothing is typed at a read-only input's caret.
		return contentClient{}, selEnds{}, sel, false
	}
	start, _, startGot := c.BoundsForRange(platform.TextRange{Start: sel.Start, End: sel.Start})
	end, _, endGot := c.BoundsForRange(platform.TextRange{Start: sel.End, End: sel.End})
	clip := e.clipOf(t.id)
	r := e.posedRect(t.id, e.absRect(t.id))
	shows := func(b platform.RectF, got bool) bool {
		if !got {
			return false
		}
		return b.X >= float64(clip.X)-1 && b.X <= float64(clip.X+clip.W)+1 &&
			b.Y+b.H/2 >= float64(clip.Y)-1 && b.Y+b.H/2 <= float64(clip.Y+clip.H)+1 &&
			b.Y+b.H >= float64(r.Y)-1 && b.Y <= float64(r.Y+r.H)+1
	}
	s = selEnds{
		start:      start,
		end:        end,
		caret:      sel.Start == sel.End,
		startShows: shows(start, startGot),
		endShows:   shows(end, endGot),
	}
	if !s.startShows && !s.endShows {
		return contentClient{}, selEnds{}, sel, false
	}
	return c, s, sel, true
}

// handles returns the client of the input whose handles show and the
// places of its selection's ends, in the window.
func (f *fingers) handles() (c platform.TextInputClient, start, end platform.RectF, sel platform.TextRange, ok bool) {
	cc, s, sel, ok := f.inputHandles()
	if !ok {
		return nil, start, end, sel, false
	}
	return cc, s.start, s.end, sel, true
}

// selectableText returns the focused standalone Selectable text whose
// selection a finger made, nil for none.
func (f *fingers) selectableText() *textNode {
	e := f.e
	id := e.focused
	if id == 0 || e.n(id).kind != kindText || e.n(id).flags&flagRemoved != 0 {
		return nil
	}
	tn, ok := e.ext[id].widgetOf().(*textNode)
	if !ok || !tn.selectable || !tn.finger || !e.showsSelection(id) {
		return nil
	}
	return tn
}

// textNodeEnds returns the selection ends of a focused standalone
// Selectable text whose selection a finger made.
func (f *fingers) textNodeEnds() (selEnds, bool) {
	tn := f.selectableText()
	if tn == nil {
		return selEnds{}, false
	}
	e := f.e
	n := utf8.RuneCountInString(e.texts[tn.id])
	a, b := tn.sel()
	a, b = min(a, n), min(b, n)
	if a == b {
		return selEnds{}, false
	}
	lay, l, top := tn.layout()
	box := e.absRect(tn.id)
	ox, oy := box.X+l, box.Y+top
	clip := e.clipOf(tn.id)
	endAt := func(at int) (platform.RectF, bool) {
		x, y, h := lay.Caret(at)
		r := Rect{ox + x, oy + y, 0, h}
		shows := r.X >= clip.X-1 && r.X <= clip.X+clip.W+1 && r.Y+h/2 >= clip.Y-1 && r.Y+h/2 <= clip.Y+clip.H+1
		return rectF(e.posedRect(tn.id, r)), shows
	}
	var s selEnds
	s.start, s.startShows = endAt(a)
	s.end, s.endShows = endAt(b)
	return s, s.startShows || s.endShows
}

// scope returns the Selectable container whose text has the focus,
// while a finger made its selection, nil for none.
func (f *fingers) scope() *selScope {
	if sc := f.e.scopeOfText(f.e.focused); sc != nil && sc.finger && f.e.showsScope(sc.id) {
		return sc
	}
	return nil
}

// scopeEnds returns the selection ends of the focused Selectable
// container whose selection a finger made.
func (f *fingers) scopeEnds() (selEnds, bool) {
	sc := f.scope()
	if sc == nil {
		return selEnds{}, false
	}
	a, b, ok := sc.bounds()
	if !ok {
		return selEnds{}, false
	}
	var s selEnds
	s.start, s.startShows = f.textEnd(sc, a)
	s.end, s.endShows = f.textEnd(sc, b)
	return s, s.startShows || s.endShows
}

// textEnd returns the line of a container's selection's end p, in the
// content, and whether it shows: not scrolled or clipped out of what
// holds its text.
func (f *fingers) textEnd(sc *selScope, p textPoint) (platform.RectF, bool) {
	e := f.e
	lay, ox, oy := sc.layout(p.id)
	x, y, h := lay.Caret(p.at)
	r := Rect{ox + x, oy + y, 0, h}
	clip := e.clipOf(p.id)
	shows := r.X >= clip.X-1 && r.X <= clip.X+clip.W+1 && r.Y+h/2 >= clip.Y-1 && r.Y+h/2 <= clip.Y+clip.H+1
	return rectF(e.posedRect(p.id, r)), shows
}

// ends returns the ends of the selection whose handles show: the focused
// text input's, a Selectable container's, or a focused standalone
// Selectable text's.
func (f *fingers) ends() (selEnds, bool) {
	if _, s, _, ok := f.inputHandles(); ok {
		return s, true
	}
	if s, ok := f.scopeEnds(); ok {
		return s, true
	}
	return f.textNodeEnds()
}

// caretHandle reports whether a caret, with nothing selected, has a
// handle: Android's do, for a while after it moved; iOS has none.
func (f *fingers) caretHandle() bool {
	t := &f.tx
	return overscrollKind == overscrollStretch && !t.caretAt.IsZero() && f.now().Sub(t.caretAt) < caretHandleFor
}

// paintTop draws the selection's handles over what the window shows,
// and takes the edit menu away once what it was for has the focus no
// more.
func (f *fingers) paintTop(p *Painter) {
	t := &f.tx
	if t.menu && (f.e.focused != t.menuFocus || t.id == 0 || f.e.n(t.id).flags&flagRemoved != 0) {
		f.hideEditMenu()
	}
	s, ok := f.ends()
	if !ok {
		return
	}
	a, b := s.start, s.end
	color := f.e.theme.Accent
	if s.caret {
		if f.caretHandle() || t.held == handleCaret {
			drawTeardrop(p, float32(b.X), float32(b.Y+b.H), color, 0)
		}
		return
	}
	if overscrollKind != overscrollStretch {
		// iOS's: a bar along the line, with a knob at its outer end.
		bar := func(r platform.RectF, top bool) {
			x, y0, y1 := float32(r.X), float32(r.Y), float32(r.Y+r.H)
			p.Fill(Rect{x - 1, y0, 2, y1 - y0}, color, 1)
			cy := y1 + 4
			if top {
				cy = y0 - 4
			}
			p.Fill(Rect{x - 5, cy - 5, 10, 10}, color, 5)
		}
		if s.startShows {
			bar(a, true)
		}
		if s.endShows {
			bar(b, false)
		}
		return
	}
	// Android's teardrops under the line, leaning out of the selection.
	if s.startShows {
		drawTeardrop(p, float32(a.X), float32(a.Y+a.H), color, -1)
	}
	if s.endShows {
		drawTeardrop(p, float32(b.X), float32(b.Y+b.H), color, 1)
	}
}

// drawTeardrop draws Android's text handle with its point at x, y:
// straight down from the point (lean 0), or leaning to a side.
func drawTeardrop(p *Painter, x, y float32, c style.Color, lean float32) {
	const r = 9
	cx, cy := x+lean*r, y+r
	p.Fill(Rect{cx - r, cy - r + 2, 2 * r, 2 * r}, c, r)
	var path Path
	if lean == 0 {
		path.MoveTo(x, y).LineTo(x+r*0.8, y+r*0.6).LineTo(x-r*0.8, y+r*0.6).Close()
	} else {
		path.MoveTo(x, y).LineTo(x+lean*r*1.6, y+2).LineTo(x, y+r*1.4).Close()
	}
	p.FillPath(&path, c)
}

// handleAt returns the handle a finger going down at x, y takes.
func (f *fingers) handleAt(x, y float32) int {
	s, ok := f.ends()
	if !ok {
		return handleNone
	}
	a, b := s.start, s.end
	near := func(px, py float64) bool {
		dx, dy := float64(x)-px, float64(y)-py
		return dx*dx+dy*dy < handleReach*handleReach
	}
	if s.caret {
		if f.caretHandle() && near(b.X, b.Y+b.H+9) {
			return handleCaret
		}
		return handleNone
	}
	// The nearer one, as they may touch.
	if s.endShows && (near(b.X, b.Y+b.H) || near(b.X, b.Y+b.H+9)) {
		return handleEnd
	}
	if s.startShows && (near(a.X, a.Y) || near(a.X, a.Y+a.H) || near(a.X, a.Y+a.H+9)) {
		return handleStart
	}
	return handleNone
}

// holdHandle takes the handle h for the finger that went down on it.
func (f *fingers) holdHandle(h int) {
	t := &f.tx
	t.held = h
	f.hideEditMenu()
	if _, _, _, ok := f.inputHandles(); ok {
		return
	}
	if sc := f.scope(); sc != nil {
		t.scope, sc.handle = sc, true
		sc.sync()
	} else if tn := f.selectableText(); tn != nil {
		t.alone, tn.handle = tn, true
		tn.selectingChanged()
	}
}

// dragHandle moves the selection's end a finger holds to under it, with
// the system's magnifier over the finger.
func (f *fingers) dragHandle(x, y float32) {
	c, _, sel, ok := f.inputHandles()
	if !ok {
		if f.dragScopeEnd(x, y) || f.dragTextNodeEnd(x, y) {
			f.magnify(x, y)
		}
		return
	}
	t := &f.tx
	// The line above the finger, which hides what is under it.
	i, found := c.IndexForPoint(float64(x), float64(y-12))
	if !found {
		return
	}
	to := sel
	switch t.held {
	case handleCaret:
		to = platform.TextRange{Start: i, End: i}
	case handleStart:
		to.Start = min(i, sel.End-1)
	case handleEnd:
		to.End = max(i, sel.Start+1)
	}
	if to != sel && c.setSelection(to) {
		f.haptic("selection")
	}
	f.magnify(x, y)
}

// magnify shows the system's magnifier over a finger at x, y, which moves
// what is selected.
func (f *fingers) magnify(x, y float32) {
	// The system's magnifier is in the window's DIPs, which a zoom scales.
	at := f.e.windowPoint(Point{x, y})
	f.touchSurface(func(s platform.TouchSurface) { s.ShowMagnifier(float64(at.X), float64(at.Y)) })
	f.tx.caretAt = f.now()
	f.e.mark(f.e.root, dirtyPaint)
	f.e.wake()
}

// dragScopeEnd moves the end of a Selectable container's selection a
// finger holds to the text above it, short of the other end by a
// grapheme, as an input's, and reports whether it holds one.
func (f *fingers) dragScopeEnd(x, y float32) bool {
	sc := f.scope()
	if sc == nil {
		return false
	}
	a, b, ok := sc.bounds()
	p := sc.textAt(Point{x, y - 12})
	if !ok || p.id == 0 {
		return false
	}
	fixed := a
	switch f.tx.held {
	case handleStart:
		fixed = b
		if sc.compare(p, b) >= 0 {
			p = sc.step(b, false)
		}
	case handleEnd:
		if sc.compare(p, a) <= 0 {
			p = sc.step(a, true)
		}
	default:
		return false
	}
	if sc.anchor != fixed || sc.caret != p {
		sc.anchor, sc.caret, sc.unit, sc.goal = fixed, p, 1, false
		sc.sync()
		f.haptic("selection")
	}
	return true
}

// dragTextNodeEnd moves the end of a standalone Selectable text's
// selection a finger holds to the text above it, short of the other end by
// a grapheme, and reports whether it holds one.
func (f *fingers) dragTextNodeEnd(x, y float32) bool {
	tn := f.selectableText()
	if tn == nil {
		return false
	}
	e := f.e
	runes := []rune(e.texts[tn.id])
	n := len(runes)
	a, b := tn.sel()
	a, b = min(a, n), min(b, n)
	if a == b {
		return false
	}
	lay, l, top := tn.layout()
	box := e.absRect(tn.id)
	p := e.unpose(tn.id, Point{x, y - 12})
	lx, ly := p.X-box.X-l, p.Y-box.Y-top
	var i int
	switch {
	case ly < 0:
		i = 0
	case ly >= lay.Height:
		i = e.ownRune(tn.id, len(lay.Runes))
	default:
		i = e.ownRune(tn.id, lay.IndexAt(lx, ly))
	}
	var bd text.Boundaries
	bd.Reset(runes)
	fixed := a
	switch f.tx.held {
	case handleStart:
		fixed = b
		if i >= b {
			i = bd.PrevGrapheme(b)
		}
	case handleEnd:
		if i <= a {
			i = bd.NextGrapheme(a)
		}
	default:
		return false
	}
	if tn.anchor != fixed || tn.caret != i {
		tn.anchor, tn.caret, tn.unit = fixed, i, 0
		e.mark(tn.id, dirtyPaint)
		if primary := e.primarySelection(); primary != nil {
			lo, hi := min(fixed, i), max(fixed, i)
			s := string(runes[lo:hi])
			if e.inline != nil && e.n(tn.id).first != 0 {
				s = e.inline.plain(tn.id, lo, hi)
			}
			e.publishPrimary(primary, Element{c: e.ctx, id: tn.id, gen: e.n(tn.id).gen}, s)
		}
		f.haptic("selection")
	}
	return true
}

// releaseHandle lets go of the handle a finger held: the magnifier goes,
// and the edit menu shows over the selection.
func (f *fingers) releaseHandle() {
	t := &f.tx
	t.held = handleNone
	if sc := t.scope; sc != nil {
		t.scope = nil
		if sc.handle {
			sc.handle = false
			sc.sync()
		}
	}
	if tn := t.alone; tn != nil {
		t.alone = nil
		if tn.handle {
			tn.handle = false
			tn.selectingChanged()
		}
	}
	f.touchSurface(func(s platform.TouchSurface) { s.HideMagnifier() })
	f.showEditMenu()
	f.e.mark(f.e.root, dirtyPaint)
	f.e.wake()
}

// showEditMenu shows the system's menu of editing commands over the
// selection of the input with the focus.
func (f *fingers) showEditMenu() {
	e := f.e
	var actions []string
	for _, name := range [...]string{"cut", "copy", "paste", "selectAll"} {
		if e.command(name, false) {
			actions = append(actions, name)
		}
	}
	if len(actions) == 0 || e.focused == 0 {
		return
	}
	var x, y float64
	s, ok := f.ends()
	switch a, b := s.start, s.end; {
	case ok && s.startShows && s.endShows:
		x, y = (a.X+b.X)/2, a.Y
	case ok && s.startShows:
		x, y = a.X, a.Y
	case ok:
		// Over the end's line, the start scrolled away.
		x, y = b.X, b.Y
	default:
		r := e.absRect(e.focused)
		x, y = float64(r.X+r.W/2), float64(r.Y)
	}
	// In the window, where the system points it.
	x, y = min(max(x, 0), float64(e.width)), min(max(y, 0), float64(e.height))
	// The system's menu is in the window's DIPs, which a zoom scales.
	at := f.e.windowPoint(Point{float32(x), float32(y)})
	f.touchSurface(func(s platform.TouchSurface) {
		s.ShowEditMenu(float64(at.X), float64(at.Y), actions)
		f.tx.menu, f.tx.menuFocus = true, e.focused
	})
}

// hideEditMenu takes the system's edit menu away, where it shows.
func (f *fingers) hideEditMenu() {
	if !f.tx.menu {
		return
	}
	f.tx.menu = false
	f.touchSurface(func(s platform.TouchSurface) { s.HideEditMenu() })
}

// textDown notes what has the focus as a finger lands, with its
// selection, and takes the edit menu away, as a finger landing does.
func (f *fingers) textDown() {
	e, t := f.e, &f.tx
	tap := textTap{focus: e.focused, menu: t.menu}
	if tap.focus != 0 {
		tap.focusGen = e.n(tap.focus).gen
		if e.n(tap.focus).flags&flagTextInput != 0 {
			if c, ok := f.textClient(); ok {
				tap.sel = c.Selection().Range
			}
		}
	}
	t.tap = tap
	f.hideEditMenu()
}

// textTapped follows a finger's tap, once the window took it: on a text
// input, which it placed the caret of, the caret's handle shows, and
// tapped again on the caret, the menu of what can be done there, unless
// it showed as the finger landed, as on phones.
func (f *fingers) textTapped(tap textTap, pressed, countAt nodeID) {
	e, t := f.e, &f.tx
	id := e.focused
	if id == 0 || e.n(id).flags&flagTextInput == 0 {
		return
	}
	// A decoration lets the press through to the editor. A KeepFocus
	// button takes it even inside the editor.
	sameFocus := id == tap.focus && e.alive(id, tap.focusGen)
	sameField := sameFocus && id == pressed && id == countAt
	if sameFocus && !sameField {
		return
	}
	c, ok := f.textClient()
	if sameField && !e.disabledIn(id, 0) {
		// Password fields and legacy TextClients have no selection handles.
		editable := ok && !c.isReadOnly()
		if !ok {
			switch ed := e.editor().(type) {
			case *textEdit:
				editable = !ed.isReadOnly()
			case textClient:
				editable = true
			}
		}
		if editable {
			t.keyboardShows++
			if !ok {
				e.wake()
			}
		}
	}
	if !ok {
		return
	}
	t.id, t.gen = id, e.n(id).gen
	t.caretAt = f.now()
	sel := c.Selection().Range
	if sameField && !tap.menu && sel == tap.sel && sel.Start == sel.End {
		f.showEditMenu()
	}
	e.mark(e.root, dirtyPaint)
	if overscrollKind == overscrollStretch && !c.isReadOnly() {
		// The caret's handle goes after a while.
		e.schedule(caretHandleFor, func() { e.mark(e.root, dirtyPaint); e.wake() })
	}
	e.wake()
}

// wordChosen follows a long press choosing a word of the input id: its
// handles show, and the edit menu.
func (f *fingers) wordChosen(id nodeID) {
	e, t := f.e, &f.tx
	if e.focused != id {
		return
	}
	t.id, t.gen = id, e.n(id).gen
	t.caretAt = f.now()
	f.showEditMenu()
	e.mark(e.root, dirtyPaint)
}

// selectsWord reports whether id is a text that can be selected, alone
// (Selectable) or in a Selectable container, whose word a finger held on
// it chooses.
func (e *engine) selectsWord(id nodeID) bool {
	if e.n(id).kind != kindText {
		return false
	}
	if tn, ok := e.ext[id].widgetOf().(*textNode); ok && tn.selectable {
		return true
	}
	return e.scopeOfText(id) != nil
}

// typed hides the caret's handle and the edit menu as keys type, or a
// command edits: what they point at moved.
func (f *fingers) typed() {
	if f.tx.id == 0 && !f.tx.menu {
		return
	}
	f.tx.caretAt = time.Time{}
	f.hideEditMenu()
	f.e.mark(f.e.root, dirtyPaint)
}
