package ui

import (
	"time"

	"github.com/egoist/mygo/internal/platform"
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
	// held is the handle a finger holds.
	held int
	// menu says the system's edit menu shows, which menuFocus had the
	// focus as it came: it goes as a finger lands, keys type, or the
	// focus leaves what it was for, as Android's TextView has it.
	menu      bool
	menuFocus nodeID
	// tapFocus had the focus as the finger last went down, with the
	// selection tapSel and the edit menu showing or not (tapMenu).
	tapFocus nodeID
	tapSel   platform.TextRange
	tapMenu  bool
}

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

// textClient returns the input method's client of the focused text
// input, nil without one or for a password, whose selection shows no
// handles.
func (f *fingers) textClient() platform.TextInputClient {
	ed := f.e.editor()
	if ed == nil {
		return nil
	}
	if a, ok := ed.inputState().Client.(*clientEditor); ok {
		return contentClient{a}
	}
	return nil
}

// contentClient is the client of a text input in the content's DIPs,
// where fingers and the handles are, rather than the window's.
type contentClient struct{ *clientEditor }

func (c contentClient) BoundsForRange(r platform.TextRange) (platform.RectF, platform.TextRange, bool) {
	return c.bounds(r)
}

func (c contentClient) IndexForPoint(x, y float64) (int, bool) { return c.index(x, y) }

// handles returns the client of the input whose handles show and the
// places of its selection's ends, in the window.
func (f *fingers) handles() (c platform.TextInputClient, start, end platform.RectF, sel platform.TextRange, ok bool) {
	e, t := f.e, &f.tx
	if t.id == 0 || t.id != e.focused || e.n(t.id).gen != t.gen || e.n(t.id).flags&flagRemoved != 0 {
		return nil, start, end, sel, false
	}
	if c = f.textClient(); c == nil {
		return nil, start, end, sel, false
	}
	sel = c.Selection().Range
	var got bool
	if start, _, got = c.BoundsForRange(platform.TextRange{Start: sel.Start, End: sel.Start}); !got {
		return nil, start, end, sel, false
	}
	if end, _, got = c.BoundsForRange(platform.TextRange{Start: sel.End, End: sel.End}); !got {
		return nil, start, end, sel, false
	}
	// Hidden as what holds the text scrolled it away.
	r := e.absRect(t.id)
	if end.Y+end.H < float64(r.Y)-1 || start.Y > float64(r.Y+r.H)+1 {
		return nil, start, end, sel, false
	}
	return c, start, end, sel, true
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
	_, a, b, sel, ok := f.handles()
	if !ok {
		return
	}
	color := f.e.theme.Accent
	if sel.Start == sel.End {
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
		bar(a, true)
		bar(b, false)
		return
	}
	// Android's teardrops under the line, leaning out of the selection.
	drawTeardrop(p, float32(a.X), float32(a.Y+a.H), color, -1)
	drawTeardrop(p, float32(b.X), float32(b.Y+b.H), color, 1)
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
	_, a, b, sel, ok := f.handles()
	if !ok {
		return handleNone
	}
	near := func(px, py float64) bool {
		dx, dy := float64(x)-px, float64(y)-py
		return dx*dx+dy*dy < handleReach*handleReach
	}
	if sel.Start == sel.End {
		if f.caretHandle() && near(b.X, b.Y+b.H+9) {
			return handleCaret
		}
		return handleNone
	}
	// The nearer one, as they may touch.
	if near(b.X, b.Y+b.H) || near(b.X, b.Y+b.H+9) {
		return handleEnd
	}
	if near(a.X, a.Y) || near(a.X, a.Y+a.H) || near(a.X, a.Y+a.H+9) {
		return handleStart
	}
	return handleNone
}

// dragHandle moves the selection's end a finger holds to under it, with
// the system's magnifier over the finger.
func (f *fingers) dragHandle(x, y float32) {
	c, _, _, sel, ok := f.handles()
	if !ok {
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
	if s, ok := c.(platform.TextSelectionSetter); ok && to != sel {
		f.e.handle(func() { s.SetTextSelection(to) })
		f.haptic("selection")
	}
	// The system's magnifier is in the window's DIPs, which a zoom scales.
	at := f.e.windowPoint(Point{x, y})
	f.touchSurface(func(s platform.TouchSurface) { s.ShowMagnifier(float64(at.X), float64(at.Y)) })
	t.caretAt = f.now()
	f.e.mark(f.e.root, dirtyPaint)
	f.e.wake()
}

// releaseHandle lets go of the handle a finger held: the magnifier goes,
// and the edit menu shows over the selection.
func (f *fingers) releaseHandle() {
	f.tx.held = handleNone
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
	if _, a, b, _, ok := f.handles(); ok {
		x, y = (a.X+b.X)/2, a.Y
	} else {
		r := e.absRect(e.focused)
		x, y = float64(r.X+r.W/2), float64(r.Y)
	}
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
	t := &f.tx
	t.tapFocus, t.tapMenu, t.tapSel = f.e.focused, t.menu, platform.TextRange{}
	if f.e.focused != 0 && f.e.n(f.e.focused).flags&flagTextInput != 0 {
		if c := f.textClient(); c != nil {
			t.tapSel = c.Selection().Range
		}
	}
	f.hideEditMenu()
}

// textTapped follows a finger's tap, once the window took it: on a text
// input, which it placed the caret of, the caret's handle shows, and
// tapped again on the caret, the menu of what can be done there, unless
// it showed as the finger landed, as on phones.
func (f *fingers) textTapped() {
	e, t := f.e, &f.tx
	id := e.focused
	if id == 0 || e.n(id).flags&flagTextInput == 0 {
		return
	}
	c := f.textClient()
	if c == nil {
		return
	}
	t.id, t.gen = id, e.n(id).gen
	t.caretAt = f.now()
	sel := c.Selection().Range
	if id == t.tapFocus && !t.tapMenu && sel == t.tapSel && sel.Start == sel.End {
		f.showEditMenu()
	}
	e.mark(e.root, dirtyPaint)
	if overscrollKind == overscrollStretch {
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
