package ui

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
)

// SelectedText is the part of a paragraph that the selection of a
// Selectable container holds.
type SelectedText struct {
	// Element is the paragraph's: a Text or a RichText.
	Element Element
	// Text is the paragraph's text, and Start and End the runes of it the
	// selection holds.
	Text       string
	Start, End int
}

// textPoint is a place in a text of a selection: the text's node and a
// rune of it.
type textPoint struct {
	id nodeID
	at int
}

// selScope is the widget of a Selectable container, whose texts share
// one selection, or of an Unselectable one (off), whose texts take part
// in none around it.
type selScope struct {
	e   *engine
	el  Element
	id  nodeID
	off bool

	// texts are the texts of the container, in the order they were
	// built, as of frame listed.
	texts  []nodeID
	listed int
	// anchor and caret are the ends of the selection; start what a press
	// selected, unit its unit (a place, a word, a paragraph).
	anchor, caret textPoint
	start         [2]textPoint
	unit          int
	// finger says a finger made the selection: it has handles that drag
	// its ends (touch_text.go), which the mouse's has not.
	finger bool
	// handle says a finger holds one of them.
	handle bool
	// edge is set while the pointer selects. Each press has its own
	// scroller so a pending step cannot follow a later drag.
	edge *edgeScroll
	// goalX is the x Up and Down keep, in the window, while goal says.
	goalX float32
	goal  bool
	// shown are the parts of the texts painting the selection, hooked
	// says check runs after each frame.
	shown    []SelectedText
	hooked   bool
	copyData func(parts []SelectedText) transfer.Data
	// made says Selectable set the container up.
	made bool
	// sig tells SelectedTexts and Selecting the selection changed, once
	// one of them was read.
	sig *reactive.Signal[int]
}

// scopeOf returns the selection scope of the box id, made on first use.
func (e *engine) scopeOf(el Element, id nodeID) *selScope {
	x := e.x(id)
	if sc := x.scoped(); sc != nil {
		return sc
	}
	sc := &selScope{e: e, el: el, id: id, listed: -1}
	switch {
	case x.widget == nil:
		x.widget = sc
	case e.n(id).flags&flagTextInput == 0:
		// A container with a widget of its own, as a list: its texts
		// share a selection as a column's do.
		x.moreOf().scope = sc
	}
	return sc
}

// selecting returns the selection of a Selectable container whose
// widget is another's, nil for none.
func (x *nodeExt) selecting() *selScope {
	if x == nil || x.more.scope == nil || !x.more.scope.made || x.more.scope.off {
		return nil
	}
	return x.more.scope
}

// scoped returns the Selectable or Unselectable container's state of
// the node, nil for none.
func (x *nodeExt) scoped() *selScope {
	if x == nil {
		return nil
	}
	if x.more.scope != nil {
		return x.more.scope
	}
	sc, _ := x.widget.(*selScope)
	return sc
}

// selScopeAround returns the Selectable container whose selection the
// text id takes part in, nil for none: a control around it, or an
// Unselectable container, keeps it out.
func (e *engine) selScopeAround(id nodeID) *selScope {
	for p := e.n(id).parent; p != 0; p = e.n(p).parent {
		if x := e.ext[p]; x != nil {
			if sc := x.scoped(); sc != nil {
				if sc.off {
					return nil
				}
				return sc
			}
		}
		if e.n(p).flags&(flagFocusable|flagTextInput) != 0 {
			return nil
		}
	}
	return nil
}

// scopeOfText returns the Selectable container of text id, which a press
// on it gives the focus (pointer), nil for none or a text that selects
// on its own: the container takes the text's keys and commands, and
// shows its selection while the text has the focus.
func (e *engine) scopeOfText(id nodeID) *selScope {
	if id == 0 || e.n(id).kind != kindText || e.n(id).flags&flagRemoved != 0 {
		return nil
	}
	if tn, ok := e.ext[id].widgetOf().(*textNode); ok && (tn.selectable || tn.unselectable) {
		return nil
	}
	return e.selScopeAround(id)
}

// showsScope reports whether the selection of the Selectable container
// scope shows: as showsSelection, while the focus is on it or on a text
// of its.
func (e *engine) showsScope(scope nodeID) bool {
	if e.showsSelection(scope) {
		return true
	}
	id := e.focused
	if t, _ := e.menuOpen.(*menuTrigger); t != nil && t.dm != nil {
		id = t.dm.l.ret
	}
	if sc := e.scopeOfText(id); sc != nil && sc.id == scope {
		return e.showsSelection(id)
	}
	return false
}

// inScope reports whether the focus is in the Selectable container sc:
// on it, or on a text of its (scopeOfText).
func (sc *selScope) inScope(id nodeID) bool {
	return id == sc.id || id != 0 && sc.e.scopeOfText(id) == sc
}

// list returns the texts of the container in the order they were built:
// not those of controls, of Unselectable or other Selectable containers
// in it, nor those hidden, disabled or inert.
func (sc *selScope) list() []nodeID {
	e := sc.e
	if sc.listed == e.stats.Frames && sc.listed >= 0 {
		return sc.texts
	}
	sc.texts = sc.texts[:0]
	var walk func(id nodeID)
	walk = func(id nodeID) {
		for c := e.n(id).first; c != 0; c = e.n(c).next {
			n := e.n(c)
			if n.flags&(flagHidden|flagRemoved|flagExiting|flagDisabled) != 0 {
				continue
			}
			x := e.ext[c]
			if x != nil && x.ignore && x.accessHidden || e.inertRoot(c) {
				// Inert, as HTML's inert: ignoring input and hidden from
				// assistive technology, or going, as a page a Router
				// leaves. Hidden alone, its text is selected, as
				// aria-hidden's is.
				continue
			}
			if n.kind == kindText {
				if tn, ok := x.widgetOf().(*textNode); ok && (tn.selectable || tn.unselectable) {
					continue
				}
				sc.texts = append(sc.texts, c)
				continue
			}
			if n.flags&(flagFocusable|flagTextInput|flagClickable) != 0 {
				continue // a control's text is the control's
			}
			if x.scoped() != nil {
				continue
			}
			walk(c)
		}
	}
	walk(sc.id)
	sc.listed = e.stats.Frames
	return sc.texts
}

// widgetOf returns the node's widget, nil for a node without ext.
func (x *nodeExt) widgetOf() any {
	if x == nil {
		return nil
	}
	return x.widget
}

// index returns where text id is in the list, -1 for nowhere.
func (sc *selScope) index(id nodeID) int {
	for i, t := range sc.list() {
		if t == id {
			return i
		}
	}
	return -1
}

func (sc *selScope) compare(a, b textPoint) int {
	if i, j := sc.index(a.id), sc.index(b.id); i != j {
		return i - j
	}
	return a.at - b.at
}

// runes returns how many runes text id has.
func (sc *selScope) runes(id nodeID) int { return utf8.RuneCountInString(sc.e.texts[id]) }

// bounds returns the selection's ends in order, and whether it holds
// anything.
func (sc *selScope) bounds() (a, b textPoint, selected bool) {
	a, b = sc.anchor, sc.caret
	if a.id == 0 || sc.index(a.id) < 0 || sc.index(b.id) < 0 {
		return textPoint{}, textPoint{}, false
	}
	a.at, b.at = min(a.at, sc.runes(a.id)), min(b.at, sc.runes(b.id))
	d := sc.compare(a, b)
	if d > 0 {
		a, b = b, a
	}
	return a, b, d != 0
}

// parts returns the parts of the texts the selection holds.
func (sc *selScope) parts() []SelectedText {
	a, b, ok := sc.bounds()
	if !ok {
		return nil
	}
	e := sc.e
	list := sc.list()
	var out []SelectedText
	for i := sc.index(a.id); i <= sc.index(b.id); i++ {
		id := list[i]
		from, to := 0, sc.runes(id)
		if id == a.id {
			from = a.at
		}
		if id == b.id {
			to = b.at
		}
		n := e.n(id)
		out = append(out, SelectedText{Element: Element{c: sc.el.c, id: id, gen: n.gen}, Text: e.texts[id], Start: from, End: to})
	}
	return out
}

// sync shows the selection in the texts it holds, and tells the
// readers of SelectedTexts and Selecting.
func (sc *selScope) sync() {
	e := sc.e
	for _, p := range sc.shown {
		if id := p.Element.node(); id != 0 {
			if tn, ok := e.ext[id].widgetOf().(*textNode); ok {
				tn.sa, tn.sb = 0, 0
				e.mark(id, dirtyPaint)
			}
		}
	}
	sc.shown = sc.parts()
	for _, p := range sc.shown {
		tn := e.textNode(p.Element.id)
		tn.scope = sc.id
		tn.sa, tn.sb = p.Start, p.End
		e.mark(p.Element.id, dirtyPaint)
	}
	if !sc.hooked && len(sc.shown) > 0 {
		sc.hooked = true
		e.afterFrame(sc.check)
	}
	if primary := e.primarySelection(); primary != nil {
		e.publishPrimary(primary, sc.el, sc.plainText(sc.shown))
	}
	if sc.sig != nil {
		sc.sig.Set(sc.sig.Peek() + 1)
	}
}

// check drops the selection, after a frame, as a text it holds is
// removed, hidden or disabled, or changes but for text added at its end,
// as a reply being written.
func (sc *selScope) check() {
	e := sc.e
	if len(sc.shown) == 0 || e.n(sc.id).flags&flagRemoved != 0 {
		return
	}
	for _, p := range sc.shown {
		id := p.Element.node()
		if id == 0 || e.n(id).flags&(flagHidden|flagExiting|flagDisabled) != 0 ||
			e.texts[id] != p.Text && !strings.HasPrefix(e.texts[id], p.Text) {
			sc.anchor, sc.caret, sc.edge, sc.handle = textPoint{}, textPoint{}, nil, false
			sc.listed = -1
			sc.sync()
			return
		}
	}
}

// read tracks the selection, for SelectedTexts and Selecting.
func (sc *selScope) read() {
	if sc.sig == nil {
		sc.sig = reactive.NewSignal(0)
	}
	sc.sig.Get()
}

// textAt returns the place of the texts at p, in the window: in the text
// under it, else in the nearest line that shows.
func (sc *selScope) textAt(p Point) textPoint {
	e := sc.e
	// The text whose box p is in, as to the right of a short line: the
	// last built, drawn on top.
	// A text a Pose moves (its own or a container's) is hit where it
	// shows: p goes into the box the layout gave it, and the clips of
	// the containers around it take p in theirs.
	under := nodeID(0)
	for _, id := range sc.list() {
		if e.absRect(id).Contains(e.unpose(id, p)) && e.clipOf(id).Contains(e.unpose(e.n(id).parent, p)) {
			under = id
		}
	}
	if under != 0 {
		return sc.hit(under, p)
	}
	best, dist := nodeID(0), float32(0)
	for _, id := range sc.list() {
		lay, ox, oy := sc.layout(id)
		clip, q := e.clipOf(id), e.unpose(id, p)
		posed := q != p
		if posed && e.shownBox(id).Intersect(e.shownClip(id)).Empty() {
			continue
		}
		for _, ln := range lay.Lines {
			r := Rect{ox + ln.X, oy + ln.Y, max(ln.Width, 1), ln.Height}
			if !posed {
				r = r.Intersect(clip)
			}
			if r.Empty() {
				continue
			}
			dx, dy := max(r.X-q.X, q.X-r.X-r.W, 0), max(r.Y-q.Y, q.Y-r.Y-r.H, 0)
			if d := dx*dx + dy*dy; best == 0 || d < dist {
				best, dist = id, d
			}
		}
	}
	if best == 0 {
		return textPoint{}
	}
	return sc.hit(best, p)
}

// layout returns the layout of text id, and where it is in the window.
func (sc *selScope) layout(id nodeID) (*text.Layout, float32, float32) {
	e := sc.e
	r := e.absRect(id)
	l, t, rr, _ := e.style(id).edges()
	return e.shape(id, max(r.W-l-rr, 0)), r.X + l, r.Y + t
}

// hit returns the rune of text id closest to p, in the window, where the
// text shows under its poses: above it its start, below it its end.
func (sc *selScope) hit(id nodeID, p Point) textPoint {
	lay, ox, oy := sc.layout(id)
	p = sc.e.unpose(id, p)
	x, y := p.X-ox, p.Y-oy
	switch {
	case y < 0:
		return textPoint{id, 0}
	case y >= lay.Height:
		return textPoint{id, sc.e.ownRune(id, len(lay.Runes))}
	}
	return textPoint{id, sc.e.ownRune(id, lay.IndexAt(x, y))}
}

// unitAt returns what a press at p selects: the place, the word around
// it or the paragraph.
func (sc *selScope) unitAt(p textPoint, unit int) (int, int) {
	s := []rune(sc.e.texts[p.id])
	switch unit {
	case 2:
		if len(s) == 0 {
			return 0, 0
		}
		var b text.Boundaries
		b.Reset(s)
		return b.WordAt(min(p.at, len(s)-1))
	case 3:
		a, z := p.at, p.at
		for a > 0 && s[a-1] != '\n' {
			a--
		}
		for z < len(s) && s[z] != '\n' {
			z++
		}
		if z < len(s) {
			z++ // its newline
		}
		return a, z
	}
	return p.at, p.at
}

// pointer selects as the pointer presses, drags and lets go in the
// container, from its point in the window, which textAt maps under the
// poses of each text and its ancestors to where the layout put it.
func (sc *selScope) pointer(ev PointerEvent) {
	e := sc.e
	p := ev.Window
	switch ev.Kind {
	case PointerPress:
		if ev.Button != 0 {
			return
		}
		at := sc.textAt(p)
		if at.id == 0 {
			return
		}
		// The text pressed takes the focus, as before 1.0, and assistive
		// technology reads it; the container takes its keys (key).
		sc.e.setFocus(at.id, false)
		if ev.Mods&Shift == 0 || sc.index(sc.anchor.id) < 0 {
			sc.anchor = at
		}
		sc.caret, sc.unit, sc.goal = at, max(1, min(ev.Clicks, 3)), false
		sc.finger = ev.Pointer == PointerTouch
		if sc.unit > 1 {
			a, b := sc.unitAt(at, sc.unit)
			sc.anchor, sc.caret = textPoint{at.id, a}, textPoint{at.id, b}
		}
		sc.start = [2]textPoint{sc.anchor, sc.caret}
		sc.edge = &edgeScroll{}
		sc.sync()
	case PointerMove:
		edge := sc.edge
		if edge == nil {
			return
		}
		sc.dragTo(p)
		edge.drag(e, sc.around, sc.id, p, func() bool { return sc.edge == edge }, sc.dragTo)
	case PointerRelease, PointerCancel:
		if sc.edge != nil {
			sc.edge = nil
			sc.sync()
		}
	}
}

// dragTo moves the end of the selection the pointer drags to p, in the
// window.
func (sc *selScope) dragTo(p Point) {
	at := sc.textAt(p)
	if at.id == 0 {
		return
	}
	if sc.unit > 1 {
		a, b := sc.unitAt(at, sc.unit)
		if sc.compare(at, sc.start[0]) < 0 {
			sc.anchor, sc.caret = sc.start[1], textPoint{at.id, a}
		} else {
			sc.anchor, sc.caret = sc.start[0], textPoint{at.id, b}
			if sc.compare(sc.caret, sc.start[1]) < 0 {
				sc.caret = sc.start[1]
			}
		}
	} else {
		sc.caret = at
	}
	sc.sync()
}

func (sc *selScope) around() nodeID {
	return sc.e.common(sc.anchor.id, sc.caret.id, sc.id)
}

// common returns the innermost ancestor of both a and z within box, or box.
func (e *engine) common(a, z, box nodeID) nodeID {
	if !e.inside(a, box) || !e.inside(z, box) {
		return box
	}
	for id := z; id != 0; id = e.n(id).parent {
		if e.inside(a, id) {
			return id
		}
		if id == box {
			break
		}
	}
	return box
}

// edgeScroll scrolls the scroll containers around a text selecting while
// the pointer drags near their edges, or past them, a step every frame,
// the selection following the text coming in.
type edgeScroll struct {
	// at is where the pointer drags, in the window; timer the step to
	// come, nil for none.
	at      Point
	timer   func()
	waiting bool
}

// drag edge-scrolls per axis from from() up through scope, stopping after
// the first scroll container at or outside scope, then runs follow(s.at).
func (s *edgeScroll) drag(e *engine, from func() nodeID, scope nodeID, at Point, on func() bool, follow func(Point)) {
	s.at = at
	if s.timer != nil || !on() {
		return
	}
	gen := e.n(scope).gen
	var took [2]bool
	outer, virt := false, false
	for id := from(); id != 0; id = e.n(id).parent {
		if id == scope {
			outer = true // from scope up, the first scroll container alone
		}
		sx, sy := e.style(id).scrolls()
		if !sx && !sy {
			continue
		}
		b, p := e.absRect(id), e.unpose(id, at)
		if sx && !took[0] {
			if dx := dragScrollSpeed(p.X-b.X, b.W); dx != 0 && e.edgeStep(id, dx, 0) {
				took[0] = true
				virt = virt || e.x(id).scroll.virt != nil
			}
		}
		if sy && !took[1] {
			if dy := dragScrollSpeed(p.Y-b.Y, b.H); dy != 0 && e.edgeStep(id, 0, dy) {
				took[1] = true
				virt = virt || e.x(id).scroll.virt != nil
			}
		}
		if outer || took[0] && took[1] {
			break
		}
	}
	if !took[0] && !took[1] {
		return
	}
	if !virt {
		follow(s.at)
	} else if !s.waiting {
		// Virtual containers position scrolled-in rows on the next layout.
		s.waiting = true
		e.beforeLayout = append(e.beforeLayout, func() {
			if !s.waiting {
				return
			}
			s.waiting = false
			if e.alive(scope, gen) && on() {
				follow(s.at)
			}
		})
		e.wake()
	}
	s.timer = e.schedule(16*time.Millisecond, func() {
		s.timer = nil
		if e.alive(scope, gen) {
			s.drag(e, from, scope, s.at, on, follow)
		}
	})
}

// pointerOver shows the text cursor over the texts of the container.
func (sc *selScope) pointerOver(x, y float32) style.CursorShape {
	e := sc.e
	r := e.absRect(sc.id)
	p := Point{r.X + x, r.Y + y}
	for _, id := range sc.list() {
		if e.absRect(id).Contains(p) {
			return style.CursorText
		}
	}
	return 0
}

// focus repaints the selection as the container takes the focus or
// loses it: it shows while the container has it.
func (sc *selScope) focus(bool) {
	for _, p := range sc.shown {
		if id := p.Element.node(); id != 0 {
			sc.e.mark(id, dirtyPaint)
		}
	}
}

// Command copies the selection, or selects all the texts, as the Edit
// menu asks: the texts cannot be changed.
func (sc *selScope) Command(name string, run bool) bool {
	switch name {
	case "copy":
		if _, _, ok := sc.bounds(); !ok {
			return false
		}
		if run {
			sc.copy()
		}
		return true
	case "selectAll":
		list := sc.list()
		if len(list) == 0 || len(list) == 1 && sc.runes(list[0]) == 0 {
			// Nothing to select: no text, nor a line between two.
			return false
		}
		if run {
			last := list[len(list)-1]
			sc.anchor, sc.caret, sc.goal = textPoint{list[0], 0}, textPoint{last, sc.runes(last)}, false
			sc.sync()
		}
		return true
	}
	return false
}

// copy puts the selection on the clipboard: its texts' parts joined by
// newlines, or what CopyData's function makes of them.
func (sc *selScope) copy() {
	parts := sc.parts()
	if sc.copyData != nil {
		if cb, ok := sc.e.host.clipboard().(dataClipboard); ok {
			cb.WriteData(sc.copyData(parts), false, nil)
			return
		}
	}
	if cb := sc.e.host.clipboard(); cb != nil {
		cb.WriteText(sc.plainText(parts))
	}
}

func (sc *selScope) plainText(parts []SelectedText) string {
	var out strings.Builder
	for i, p := range parts {
		if i > 0 {
			out.WriteByte('\n')
		}
		if e := sc.e; e.inline != nil && e.n(p.Element.id).first != 0 {
			// The elements in its lines, as their text.
			out.WriteString(e.inline.plain(p.Element.id, p.Start, p.End))
			continue
		}
		out.WriteString(string([]rune(p.Text)[p.Start:p.End]))
	}
	return out.String()
}

// key copies, selects all, and moves the selection's caret with Shift
// and the arrows, from text to text.
func (sc *selScope) key(k KeyEvent) bool {
	if !sc.inScope(sc.e.focused) {
		return false // a control's in it
	}
	mac := platform.MacKeys
	switch {
	case k.Key == KeyC && k.Mods == Cmd:
		return sc.Command("copy", true)
	case k.Key == KeyA && k.Mods == Cmd:
		return sc.Command("selectAll", true)
	case k.Mods&Shift == 0:
		return false
	}
	list := sc.list()
	if len(list) == 0 {
		return false
	}
	if sc.index(sc.caret.id) < 0 {
		sc.anchor, sc.caret = textPoint{list[0], 0}, textPoint{list[0], 0}
	}
	c := sc.caret
	c.at = min(c.at, sc.runes(c.id))
	mods := k.Mods &^ Shift
	switch {
	case mac && mods == Cmd && (k.Key == KeyUp || k.Key == KeyDown), mods == Ctrl && (k.Key == KeyHome || k.Key == KeyEnd):
		if k.Key == KeyUp || k.Key == KeyHome {
			c = textPoint{list[0], 0}
		} else {
			last := list[len(list)-1]
			c = textPoint{last, sc.runes(last)}
		}
		sc.goal = false
	case mods == 0 && (k.Key == KeyHome || k.Key == KeyEnd), mac && mods == Cmd && (k.Key == KeyLeft || k.Key == KeyRight):
		lay, _, _ := sc.layout(c.id)
		if len(lay.Lines) > 0 {
			ln := lay.Lines[lay.LineAt(c.at)]
			if k.Key == KeyHome || k.Key == KeyLeft {
				c.at = ln.Start
			} else {
				c.at = ln.End
			}
		}
		sc.goal = false
	case mods == 0 && (k.Key == KeyLeft || k.Key == KeyRight):
		c = sc.step(c, k.Key == KeyRight)
		sc.goal = false
	case mods == 0 && (k.Key == KeyUp || k.Key == KeyDown):
		c = sc.vertical(c, k.Key == KeyDown)
	default:
		return false
	}
	sc.caret = c
	sc.sync()
	return true
}

// step returns the place a grapheme on from c, into the next text or the
// one before past its ends.
func (sc *selScope) step(c textPoint, forward bool) textPoint {
	list := sc.list()
	i := sc.index(c.id)
	s := []rune(sc.e.texts[c.id])
	var b text.Boundaries
	b.Reset(s)
	switch {
	case forward && c.at < len(s):
		return textPoint{c.id, b.NextGrapheme(c.at)}
	case forward && i+1 < len(list):
		return textPoint{list[i+1], 0}
	case !forward && c.at > 0:
		return textPoint{c.id, b.PrevGrapheme(c.at)}
	case !forward && i > 0:
		return textPoint{list[i-1], sc.runes(list[i-1])}
	}
	return c
}

// vertical returns the place a line up or down from c, keeping its x,
// into the next text or the one before past its lines.
func (sc *selScope) vertical(c textPoint, down bool) textPoint {
	list := sc.list()
	lay, ox, _ := sc.layout(c.id)
	x, y, h := lay.Caret(c.at)
	if !sc.goal {
		sc.goalX, sc.goal = ox+x, true
	}
	if down {
		y += h + h/2
	} else {
		y -= h / 2
	}
	if y >= 0 && y < lay.Height {
		return textPoint{c.id, sc.e.ownRune(c.id, lay.IndexAt(sc.goalX-ox, y))}
	}
	i := sc.index(c.id)
	switch {
	case down && i+1 < len(list):
		next := list[i+1]
		l2, ox2, _ := sc.layout(next)
		return textPoint{next, sc.e.ownRune(next, l2.IndexAt(sc.goalX-ox2, 0))}
	case !down && i > 0:
		prev := list[i-1]
		l2, ox2, _ := sc.layout(prev)
		return textPoint{prev, sc.e.ownRune(prev, l2.IndexAt(sc.goalX-ox2, l2.Height-1))}
	case down:
		return textPoint{c.id, sc.e.ownRune(c.id, len(lay.Runes))}
	}
	return textPoint{c.id, 0}
}

// menuAt takes the focus as the context menu opens at p, in the window,
// and puts the caret there unless p is in the selection.
func (sc *selScope) menuAt(p Point, keys bool) {
	if keys {
		if !sc.inScope(sc.e.focused) {
			sc.e.setFocus(sc.id, false)
		}
		return
	}
	at := sc.textAt(p)
	if at.id == 0 {
		sc.e.setFocus(sc.id, false)
		return
	}
	sc.e.setFocus(at.id, false)
	if a, b, ok := sc.bounds(); !ok || sc.compare(at, a) < 0 || sc.compare(at, b) > 0 {
		sc.anchor, sc.caret = at, at
		sc.sync()
	}
}

// selectable makes the box el a container whose texts share one
// selection.
func (e *engine) selectableBox(el Element, id nodeID) {
	sc := e.scopeOf(el, id)
	if sc.off {
		sc.off = false
	}
	x := e.x(id)
	if x.scoped() != sc || sc.made {
		return // a text input's, or made already
	}
	sc.made = true
	// Keep any handlers already on the element alongside the selection's own.
	m := x.moreOf()
	m.onPointer, x.fingerPans = beforePointer(sc.pointer, m.onPointer), m.onPointer == nil || x.fingerPans
	m.onFocus = chainBool(sc.focus, m.onFocus)
	m.onKey = beforeKey(sc.key, m.onKey)
	if !e.scopesHooked {
		// The texts of a container paint its selection as the focus
		// comes to one of them, or leaves; the container takes the
		// focus back as the text with it goes (scopeFocus).
		e.scopesHooked = true
		e.focusMoved = append(e.focusMoved, func(from, to nodeID) {
			e.scopeFocus = 0
			if sc := e.scopeOfText(e.focused); sc != nil {
				e.scopeFocus, e.scopeFocusGen = sc.id, e.n(sc.id).gen
			}
			if a, b := e.scopeOfText(from), e.scopeOfText(to); a != b {
				if a != nil {
					a.focus(false)
				}
				if b != nil {
					b.focus(true)
				}
			}
		})
	}
	e.n(id).flags |= flagClickable
	e.watchActive()
	e.takeCommands()
	if x.more.onMenu == nil {
		el.ContextMenu(func(m *Menu) { m.EditItems() })
	}
	open := x.more.onMenu
	x.moreOf().onMenu = func(p Point, keys bool) {
		sc.menuAt(p, keys)
		open(p, keys)
	}
}

// Unselectable keeps the text, or the texts of the container, out of the
// selection of a Selectable container around it: a label beside a code
// block, the buttons of a message. A Selectable container in it has a
// selection of its own.
func (el Element) Unselectable() Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	if e.n(id).kind == kindText {
		e.textNode(id).unselectable = true
		return el
	}
	// A container already Selectable stays so.
	if sc := e.scopeOf(el, id); e.x(id).scoped() == sc && !sc.made {
		sc.off = true
	}
	return el
}

// CopyData sets what Copy, its shortcut and the context menu put on the
// clipboard for the selection of a Selectable container: fn gets its
// parts, as SelectedTexts returns them, and returns the data, as a
// document copies its paragraphs with blank lines between them as text
// (transfer.TextData), and as HTML too to keep their formatting.
func (el Element) CopyData(fn func(parts []SelectedText) transfer.Data) Element {
	if id := el.node(); id != 0 && el.c.e.n(id).kind != kindText {
		el.c.e.scopeOf(el, id).copyData = fn
	}
	return el
}

// SelectedTexts returns the parts of the texts that the selection of a
// Selectable container holds, in the order they were built, or none: to
// copy them otherwise, as a context menu's item does. It tracks the
// selection, in a binding or an effect.
func (el Element) SelectedTexts() []SelectedText {
	id := el.node()
	if id == 0 {
		return nil
	}
	sc := el.c.e.ext[id].scoped()
	if sc == nil || sc.off {
		return nil
	}
	sc.read()
	return sc.parts()
}

// Selecting reports whether the pointer is selecting text of a
// Selectable container, or of a Selectable text alone: pressed on its
// text and held down, until it lets go, or a finger dragging a handle of
// the selection. It tracks it, in a binding or an effect: once it turns
// false, the selection is the one the user made, as an app that offers
// what to do with the selection shows it as the button goes up.
//
//	ui.Effect(func() {
//		if len(doc.SelectedTexts()) > 0 && !doc.Selecting() {
//			// a button beside the selection
//		}
//	})
func (el Element) Selecting() bool {
	id := el.node()
	if id == 0 {
		return false
	}
	if sc := el.c.e.ext[id].scoped(); sc != nil {
		if sc.off {
			return false
		}
		sc.read()
		return sc.edge != nil || sc.handle
	}
	switch w := el.c.e.ext[id].widgetOf().(type) {
	case *textNode:
		return w.selectable && w.isSelecting()
	}
	return false
}
