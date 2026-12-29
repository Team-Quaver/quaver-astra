package ui

import (
	"slices"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// hoverer hears the hover and the focus move: the preview cards of a
// window, set once an element has one, so that windows without any do
// not carry the code.
type hoverer interface{ moved() }

// How long the pointer rests on a preview card's trigger before the card
// opens, and how long the card waits as the pointer leaves it before it
// closes, unless the options say otherwise: Base UI's PreviewCard's.
const (
	previewCardDelay      = 600 * time.Millisecond
	previewCardCloseDelay = 300 * time.Millisecond
)

// PreviewCardOptions are how a preview card (PreviewCard,
// PreviewCardBase) opens and where it shows. The zero options show it
// below its trigger, centered, after the pointer rested on the trigger
// for 0.6 seconds, and close it 0.3 seconds after the pointer left both.
type PreviewCardOptions struct {
	// Placement places the card by its trigger as a Popover's panel is
	// placed, centered on it unless Align says otherwise. Where the
	// window has no room on its side, it goes to the other side.
	// PreviewCard keeps it 8 DIPs from the trigger when Offset is 0.
	Placement Placement
	// Delay is how long the pointer rests on the trigger, or the
	// keyboard's focus stays on it, before the card opens: 0.6 seconds
	// when it is 0, at once when it is negative.
	Delay time.Duration
	// CloseDelay is how long the card stays as the pointer leaves the
	// trigger and the card before it closes: 0.3 seconds when it is 0,
	// none when it is negative.
	CloseDelay time.Duration
	// Open, when set, is whether the card shows: the card sets it as it
	// opens and closes, and the app opens it by setting it to true, or
	// closes it by setting it to false, as after a click in it.
	Open *Signal[bool]
}

// previewCardStyle is the look of a preview card, over a popover's.
func previewCardStyle() style.Attr {
	return style.Of(style.Padding(12), style.Gap(8), style.MaxWidth(320), style.Radius(10))
}

// previewCardMotion is how a preview card comes and goes: fading in and
// out as it grows from and shrinks to 96%, from its trigger, in 150 ms.
// While the system asks for less motion it only fades. The same pointer
// each time, so that the looks made with it are one style.
var previewCardMotionMade *style.Attr

func previewCardMotion() style.Attr {
	return *looks(&previewCardMotionMade, func() *style.Attr {
		gone := style.Of(style.Opacity(0), style.Scale(0.96))
		a := style.Of(
			Animate(&Transition{Animation: Animation{Duration: 150 * time.Millisecond}, Opacity: true, Pose: true}),
			style.Enter(gone), style.Exit(gone),
		)
		return &a
	})
}

// PreviewCard shows a card by trigger, below it, once the pointer has
// rested on it, or the keyboard's focus has stayed on it: a preview of
// what a link or a mention points to, as a user's profile, a page or an
// issue. fn gets the card's panel, to style (Element.Style merges over
// its look), and makes its content each time it opens; its elements go
// as it closes.
//
//	author := ui.Link("@ada", "https://example.com/ada")
//	ui.PreviewCard(author, func(panel ui.Element) {
//		ui.Text("Ada Lovelace").Style(s.FontWeight(s.Bold))
//		ui.Text("Writes the notes on the Analytical Engine.")
//	})
//
// The card opens after the pointer rested on the trigger for 0.6
// seconds, or the focus came to it from the keyboard and stayed as long,
// and closes 0.3 seconds after the pointer left the trigger and the
// card. The pointer can move from the trigger into the card: on its way
// across the gap and the triangle from where it left to the card's
// facing edge, the card waits for it, and in the card it stays, its
// links and buttons taking clicks. Escape, a press outside it, or the
// focus leaving the trigger close it; a finger opens none.
//
// The card is extra, not the way to what it shows: the trigger stays
// what assistive technology reads, the card is hidden from it, Tab
// passes it by, and opening it leaves the focus where it is. Show what
// it says where the trigger leads too. PreviewCardBase is PreviewCard
// without its look.
func PreviewCard(trigger Element, fn func(panel Element), options ...PreviewCardOptions) {
	var o PreviewCardOptions
	if len(options) > 0 {
		o = options[0]
	}
	if o.Placement.Offset == 0 {
		o.Placement.Offset = 8
	}
	makePreviewCard(cur(), trigger, o, func(panel Element) {
		panel.baseStyle(popoverStyle(), previewCardStyle(), previewCardMotion())
		fn(panel)
	})
}

// PreviewCardBase shows a card without a look by trigger, as PreviewCard
// does: fn gets the card's panel, to style, and makes its content each
// time it opens. It opens and closes as PreviewCard's, below the trigger
// and centered on it unless the options place it otherwise, touching it
// unless Placement's Offset keeps it away. PreviewCard is PreviewCardBase
// with the theme's look:
//
//	ui.PreviewCardBase(avatar, func(panel ui.Element) {
//		panel.Style(s.Width(280), s.Padding(16), s.Radius(16), s.Background(s.Palette.Surface))
//		ui.Text(user.Name)
//	}, ui.PreviewCardOptions{Placement: ui.Placement{Side: ui.SideRight, Offset: 6}})
//
// The panel's AttachedPlacement says which side the card went to, for an
// arrow pointing at the trigger.
func PreviewCardBase(trigger Element, fn func(panel Element), options ...PreviewCardOptions) {
	var o PreviewCardOptions
	if len(options) > 0 {
		o = options[0]
	}
	makePreviewCard(cur(), trigger, o, fn)
}

func makePreviewCard(c *Context, trigger Element, o PreviewCardOptions, fn func(panel Element)) {
	id := trigger.node()
	if id == 0 {
		return
	}
	e := c.e
	s, _ := e.cards.(*cardSet)
	if s == nil {
		s = newCardSet(e)
	}
	open := o.Open
	if open == nil {
		open = NewSignal(false)
	}
	if o.Placement.Align == 0 {
		o.Placement.Align = style.Center
	}
	pc := &previewCard{s: s, trigger: id, gen: e.n(id).gen, open: open,
		delay: pickDelay(o.Delay, previewCardDelay), closeDelay: pickDelay(o.CloseDelay, previewCardCloseDelay)}
	// A press outside it and Escape close it; a press in it leaves the
	// focus where it is, and Tab passes it by.
	pc.l = layer{flags: layerOutside | layerEscape | layerKeepFocus | layerNoTab, anchor: id, place: o.Placement,
		dismiss: func() { open.Set(false) }}
	if e.n(id).kind == kindRun {
		// A run of a RichText the pointer is on, as one with a tooltip.
		e.n(id).flags |= flagTip
	} else {
		e.n(id).flags |= flagHovers
		e.hitDirty = true
	}
	s.cards[id] = pc
	OnCleanup(func() {
		pc.stopTimer()
		pc.stopBridge()
		if s.cards[id] == pc {
			delete(s.cards, id)
		}
		// Its layer closes with it.
		if i := slices.Index(s.live, pc); i >= 0 {
			s.live = slices.Delete(s.live, i, i+1)
		}
	})
	reactive.NewWatch(open.Get, func(on, _ bool) {
		if !on {
			pc.closed()
		}
	}, func(a, b bool) bool { return a == b })
	c.showLayer(open.Get, &pc.l, func(panel Element) {
		s.wake(pc)
		// The pointer hovers it all, where nothing in it takes it too.
		e.n(panel.id).flags |= flagHovers
		panel.AccessHidden(true)
		fn(panel)
	})
}

// pickDelay returns d, def for 0, and none for a negative d.
func pickDelay(d, def time.Duration) time.Duration {
	switch {
	case d == 0:
		return def
	case d < 0:
		return 0
	}
	return d
}

// cardSet opens and closes the preview cards of a window, as the hover
// and the focus move.
type cardSet struct {
	e *engine
	// cards are the cards by their triggers, and live those hovered,
	// focused, open or waiting, which the hover and the focus moving
	// update.
	cards map[nodeID]*previewCard
	live  []*previewCard
	// bridges counts the cards waiting for the pointer on its way to
	// them, which its moves tell.
	bridges int
}

func newCardSet(e *engine) *cardSet {
	s := &cardSet{e: e, cards: map[nodeID]*previewCard{}}
	e.cards = s
	e.focusMoved = append(e.focusMoved, func(_, _ nodeID) { s.moved() })
	e.watch(s.pointer)
	return s
}

// wake has the hover and the focus moving update pc.
func (s *cardSet) wake(pc *previewCard) {
	if !slices.Contains(s.live, pc) {
		s.live = append(s.live, pc)
	}
}

// settle stops updating pc once nothing is going on with it.
func (s *cardSet) settle(pc *previewCard) {
	if pc.hover || pc.focus || pc.l.open || pc.timer != nil {
		return
	}
	if i := slices.Index(s.live, pc); i >= 0 {
		s.live = slices.Delete(s.live, i, i+1)
	}
}

// moved updates the cards as the hover or the focus moved: those whose
// triggers or panels they are on, or were.
func (s *cardSet) moved() {
	e := s.e
	near := func(id nodeID) {
		for a := id; a != 0; a = e.n(a).parent {
			if pc := s.cards[a]; pc != nil {
				s.wake(pc)
			}
		}
	}
	near(e.hovered)
	near(s.runOf(e.hovered, false))
	near(e.focused)
	near(s.runOf(e.focused, true))
	for _, pc := range slices.Clone(s.live) {
		pc.update()
	}
}

// runOf returns the run of the RichText id that the pointer is on, or
// with focus, the link with the keyboard's focus; 0 for none.
func (s *cardSet) runOf(id nodeID, focus bool) nodeID {
	x := s.e.ext[id]
	if id == 0 || x == nil {
		return 0
	}
	tn, ok := x.widget.(*textNode)
	if !ok {
		return 0
	}
	k := tn.hover
	if focus {
		k = tn.fl
	}
	if k < 0 || k >= len(tn.runs) {
		return 0
	}
	return tn.runs[k]
}

// pointer follows the pointer on its way from a trigger to its card, or
// back: the card waits while it moves there, and closes once it leaves.
func (s *cardSet) pointer(ev *platform.SurfaceEvent) {
	if s.bridges == 0 || ev.Kind != platform.PointerMove || ev.Touch {
		return
	}
	p := Point{float32(ev.X), float32(ev.Y)}
	for _, pc := range slices.Clone(s.live) {
		if !pc.bridging {
			continue
		}
		if pc.bridges(p) {
			pc.wait(false, pc.closeDelay)
		} else {
			pc.stopBridge()
		}
	}
}

// previewCard is a card and its trigger.
type previewCard struct {
	s       *cardSet
	trigger nodeID
	gen     uint32
	l       layer
	open    *Signal[bool]

	delay, closeDelay time.Duration
	// hover and focus say the pointer is on the trigger or the card, and
	// the keyboard's focus; landed that the pointer was on the card last.
	hover, focus, landed bool
	// timer stops the wait to open the card (opens) or close it.
	timer func()
	opens bool
	// bridging says the card waits for the pointer on its way to it from
	// where it left the trigger, from, by the trigger's and the card's
	// boxes then.
	bridging   bool
	from       Point
	trig, card Rect
}

// update follows the hover and the focus.
func (pc *previewCard) update() {
	e := pc.s.e
	if !e.alive(pc.trigger, pc.gen) {
		return
	}
	if f := pc.focused(); f != pc.focus {
		pc.focus = f
		if f {
			pc.focusIn()
		} else {
			pc.focusOut()
		}
	}
	if h := pc.over(); h != pc.hover {
		pc.hover = h
		if h {
			pc.hoverIn()
		} else {
			pc.hoverOut()
		}
	}
	pc.s.settle(pc)
}

// onTrigger reports whether the pointer, on id, is on the trigger.
func (pc *previewCard) onTrigger(id nodeID) bool {
	e := pc.s.e
	if e.n(pc.trigger).kind == kindRun {
		return pc.s.runOf(id, false) == pc.trigger
	}
	return id != 0 && e.within(id, pc.trigger)
}

// over reports whether the pointer is on the trigger, the card, or a
// card open from it, as a mention's in it.
func (pc *previewCard) over() bool {
	e := pc.s.e
	h := e.hovered
	if h == 0 {
		return false
	}
	if pc.l.open && pc.l.root != 0 && e.within(h, pc.l.root) {
		pc.landed = true
		return true
	}
	if pc.onTrigger(h) {
		pc.landed = false
		return true
	}
	if pc.l.open && pc.l.root != 0 {
		for _, d := range pc.s.live {
			if d != pc && d.l.open && e.within(d.trigger, pc.l.root) && d.over() {
				return true
			}
		}
	}
	return false
}

// focused reports whether the keyboard's focus is on the trigger, or in
// the card, shown: not one a press gave.
func (pc *previewCard) focused() bool {
	e := pc.s.e
	f := e.focused
	if f == 0 || !e.focusVisible {
		return false
	}
	if pc.l.open && pc.l.root != 0 && e.within(f, pc.l.root) {
		return true
	}
	if e.n(pc.trigger).kind == kindRun {
		return pc.s.runOf(f, true) == pc.trigger
	}
	return e.within(f, pc.trigger)
}

func (pc *previewCard) hoverIn() {
	if pc.timer != nil && !pc.opens {
		// Back before it closed: it stays.
		pc.stopTimer()
	}
	pc.stopBridge()
	if pc.open.Peek() || pc.timer != nil || pc.s.e.lastTouch {
		// A finger hovers nothing: it opens none, as Base UI's.
		return
	}
	pc.wait(true, pc.delay)
}

func (pc *previewCard) hoverOut() {
	if !pc.open.Peek() {
		if pc.timer != nil && !pc.focus {
			pc.stopTimer()
		}
		return
	}
	if pc.focus {
		// Opened for the keyboard's focus, it stays while that does.
		return
	}
	if pc.closeDelay == 0 {
		pc.set(false)
		return
	}
	pc.wait(false, pc.closeDelay)
	pc.startBridge()
}

func (pc *previewCard) focusIn() {
	if pc.open.Peek() {
		if pc.timer != nil && !pc.opens {
			pc.stopTimer()
		}
		return
	}
	if pc.timer == nil {
		pc.wait(true, pc.delay)
	}
}

func (pc *previewCard) focusOut() {
	if pc.hover {
		return
	}
	pc.stopTimer()
	if pc.open.Peek() {
		// As Base UI's, the focus leaving closes it at once.
		pc.set(false)
	}
}

// wait opens the card (opens) or closes it once d has passed, at once
// for none.
func (pc *previewCard) wait(opens bool, d time.Duration) {
	pc.stopTimer()
	if d <= 0 {
		pc.set(opens)
		return
	}
	pc.opens = opens
	pc.timer = pc.s.e.schedule(d, func() {
		pc.timer = nil
		pc.set(opens)
		pc.s.settle(pc)
	})
}

// set opens or closes the card: one opens while its trigger shows.
func (pc *previewCard) set(on bool) {
	e := pc.s.e
	if on && (!e.alive(pc.trigger, pc.gen) || !e.anchorShown(pc.trigger)) {
		return
	}
	if !on {
		pc.stopBridge()
	}
	e.handle(func() { pc.open.Set(on) })
}

func (pc *previewCard) stopTimer() {
	if pc.timer != nil {
		pc.timer()
		pc.timer = nil
	}
}

// closed forgets the waits of a card that closed, and has a card it
// opened from close in turn, the pointer elsewhere.
func (pc *previewCard) closed() {
	pc.stopTimer()
	pc.stopBridge()
	s := pc.s
	for _, p := range slices.Clone(s.live) {
		if p != pc && p.l.open && p.l.root != 0 && s.e.within(pc.trigger, p.l.root) {
			p.update()
		}
	}
	s.settle(pc)
}

// startBridge has the card wait while the pointer, which just left the
// trigger or the card, is on its way between them.
func (pc *previewCard) startBridge() {
	e := pc.s.e
	if pc.l.root == 0 || !e.n(pc.l.root).laid || e.lastTouch {
		return
	}
	pc.from = e.pointer
	pc.trig, pc.card = pc.l.at, e.absRect(pc.l.root)
	if !pc.bridges(pc.from) {
		return
	}
	if !pc.bridging {
		pc.bridging = true
		pc.s.bridges++
	}
}

func (pc *previewCard) stopBridge() {
	if pc.bridging {
		pc.bridging = false
		pc.s.bridges--
	}
}

// bridges reports whether p is on the pointer's way between the trigger
// and the card.
func (pc *previewCard) bridges(p Point) bool {
	side := pc.l.side
	if side == 0 {
		side = SideBottom
	}
	return safeArea(side, pc.trig, pc.card, pc.from, p, pc.landed)
}

// safeArea reports whether p is on the pointer's way between trig, a
// trigger, and card, its card on side of it, after the pointer left one
// of them at from (the card when landed), as Base UI's safePolygon: in
// the trough between the two, across the narrower, or, from the
// trigger, in the polygon from where it left to the card's facing edge.
func safeArea(side Side, trig, card Rect, from, p Point, landed bool) bool {
	x, y := from.X, from.Y
	tr, tb := trig.X+trig.W, trig.Y+trig.H
	// Leaving on the side away from the card: not on its way.
	switch side {
	case SideTop:
		if y >= tb-1 {
			return false
		}
	case SideBottom:
		if y <= trig.Y+1 {
			return false
		}
	case SideLeft:
		if x >= tr-1 {
			return false
		}
	case SideRight:
		if x <= trig.X+1 {
			return false
		}
	}
	wider, taller := card.W > trig.W, card.H > trig.H
	narrow, short := card, card
	if wider {
		narrow = trig
	}
	if taller {
		short = trig
	}
	left, right := narrow.X, narrow.X+narrow.W
	top, bottom := short.Y, short.Y+short.H
	in := func(x1, y1, x2, y2 float32) bool {
		return p.X >= min(x1, x2) && p.X <= max(x1, x2) && p.Y >= min(y1, y2) && p.Y <= max(y1, y2)
	}
	var trough bool
	switch side {
	case SideTop:
		trough = in(left, trig.Y+1, right, card.Y+card.H-1)
	case SideBottom:
		trough = in(left, card.Y+1, right, tb-1)
	case SideLeft:
		trough = in(card.X+card.W-1, bottom, trig.X+1, top)
	case SideRight:
		trough = in(tr-1, bottom, card.X+1, top)
	}
	if trough {
		return true
	}
	if landed {
		return false
	}
	// From two points beside where it left the trigger to the card's
	// edge facing it, along the side the card is on.
	const buf = 0.5
	vertical := side == SideTop || side == SideBottom
	before := side == SideTop || side == SideLeft
	larger, fromEnd := taller, y > card.Y+card.H/2
	cross, main := y, x
	if vertical {
		larger, fromEnd = wider, x > card.X+card.W/2
		cross, main = x, y
	}
	off := float32(buf * 4)
	if larger {
		off = buf / 2
	}
	one, two := cross-off, cross-off
	if larger || fromEnd {
		one = cross + off
	}
	if !larger && fromEnd {
		two = cross + off
	}
	at := main - buf
	if before {
		at = main + buf + 1
	}
	start, end := card.Y, card.Y+card.H
	if !vertical {
		start, end = card.X, card.X+card.W
	}
	near, far := start+buf, end
	if before {
		near, far = end-buf, start
	}
	first, last := far, near
	if fromEnd || larger {
		first = near
	}
	if fromEnd && !larger {
		last = far
	}
	if vertical {
		return inQuad(p, Point{one, at}, Point{two, at}, Point{card.X, first}, Point{card.X + card.W, last})
	}
	return inQuad(p, Point{at, one}, Point{at, two}, Point{first, card.Y}, Point{last, card.Y + card.H})
}

// inQuad reports whether p is in the quadrilateral a b c d: a ray from it
// crosses an odd number of its edges.
func inQuad(p, a, b, c, d Point) bool {
	crosses := func(i, j Point) bool {
		return (i.Y >= p.Y) != (j.Y >= p.Y) && p.X <= (j.X-i.X)*(p.Y-i.Y)/(j.Y-i.Y)+i.X
	}
	return crosses(a, b) != crosses(b, c) != crosses(c, d) != crosses(d, a)
}
