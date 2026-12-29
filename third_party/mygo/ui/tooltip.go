package ui

import (
	"slices"
	"time"
	"unsafe"

	"github.com/egoist/mygo/internal/reactive"
	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// tipper shows tooltips: the engine tells it when the hover, the focus or
// a press may change which tip shows. It is set once an element has a
// tooltip, so that windows without any do not carry the code.
type tipper interface {
	update()
	pressed()
	menuAsked()
	scrolled(id nodeID)
	opened(id nodeID)
	layerOpened(l *layer)
	keyed(id nodeID)
	pointerMoved()
}

// tooltipDelay is how long the pointer rests on an element before its tip
// shows, unless the theme says otherwise.
const tooltipDelay = 600 * time.Millisecond

// Tooltip shows s by the element once the pointer has rested on it, or the
// keyboard focus comes to it from the keyboard, and describes the element
// to assistive technology, unless s only repeats the element's name,
// which would be read twice: a string, or a function, signal or memo giving
// one.
//
// The tip shows after the theme's TooltipDelay (0.6 seconds by default),
// and at once as the keyboard focus comes; within two thirds of the delay
// after a tip went, the next one shows at once, as the pointer moves
// along a toolbar, unless the theme's TooltipWarm says otherwise. It goes
// above the element, centered, or below it where there is no room above,
// unless TooltipPlacement, TooltipFollowsPointer or TooltipAtPointer
// place it otherwise. It goes as the pointer leaves, and as the wheel or a
// touchpad scrolls the element, until the pointer moves again; a press on
// the element or Escape hides it until the pointer leaves and comes back.
// Over elements inside one another, the innermost one's tip shows; a
// disabled element shows its tip too, so that it can say why it is
// disabled.
func (t *tipState) setTip(e *engine, id nodeID, s string) {
	if e.n(id).flags&flagRemoved != 0 {
		return
	}
	if x := e.x(id); s != "" || x.acc != &emptyAcc {
		x.accOf().desc = s
	}
	e.mark(id, dirtyAccess)
	if t.shown == id && t.link < 0 {
		t.text.Set(s)
	}
}

type tooltipBinding struct {
	eff   reactive.RunnerEffect
	e     *engine
	t     *tipState
	src   unsafe.Pointer
	last  string
	id    nodeID
	srcK  uint8
	wrote bool
}

func bindTooltip(e *engine, t *tipState, id nodeID, srcK uint8, src unsafe.Pointer) {
	b := &tooltipBinding{e: e, t: t, id: id, srcK: srcK, src: src}
	reactive.InitRunnerEffect(&b.eff, b)
}

func (b *tooltipBinding) RunEffect() {
	s := readStringSrc(b.srcK, b.src)
	if b.wrote && s == b.last {
		return
	}
	u := reactive.EnterUntrack()
	defer reactive.ExitUntrack(u)
	b.t.setTip(b.e, b.id, s)
	b.last, b.wrote = s, true
}

func (el Element) Tooltip[V StringValue](v V) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	t, _ := e.tips.(*tipState)
	if t == nil {
		t = newTips(el.c)
	}
	e.n(id).flags |= flagTip | flagHovers
	e.hitDirty = true
	if _, ok := any((*V)(nil)).(*string); ok {
		s := *(*string)(unsafe.Pointer(&v))
		if sayAgain != nil {
			if say := sayAgain(s); say != nil {
				bindTooltip(e, t, id, strSrcFunc, sa.FuncPtr(say))
				return el
			}
		}
		t.setTip(e, id, s)
		return el
	}
	bindTooltipAny(e, t, id, v)
	return el
}

func bindTooltipAny(e *engine, t *tipState, id nodeID, v any) {
	if k, p, ok := stringSrc(v); ok {
		bindTooltip(e, t, id, k, p)
		return
	}
	if !bindAsync(v, func(s string) { t.setTip(e, id, s) }) {
		t.setTip(e, id, anyString(v))
	}
}

// TooltipTruncated shows the element's text by it, as Tooltip does, only
// while the layout cuts it: a label ending in "…" (s.MaxLines), or text
// on one line (s.NoWrap) wider than its box. It is the text of the
// element or of the texts inside it, as a button's label, which assistive
// technology reads whole already:
//
//	ui.Text(file.Name).Style(s.MaxLines(1)).TooltipTruncated()
//	ui.Button(title).Style(s.MaxWidth(160), s.NoWrap(true)).TooltipTruncated()
func (el Element) TooltipTruncated() Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	if _, ok := e.tips.(*tipState); !ok {
		newTips(el.c)
	}
	e.n(id).flags |= flagTip | flagHovers
	e.hitDirty = true
	e.x(id).tipCut = true
	return el
}

// tipPlacement is where a tip goes by its element, unless
// TooltipPlacement says otherwise.
var tipPlacement = Placement{Side: SideTop, Align: style.Center, Offset: 6}

// TooltipPlacement places the element's tip, that of Tooltip or
// TooltipBase, as p says, beside the element: above it, centered, 6 DIPs
// from it, by default. As any overlay's, it goes to the other side where
// there is no room, and stays in the window:
//
//	row.Tooltip(file.Path).TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4})
func (el Element) TooltipPlacement(p Placement) Element {
	return el.tipPlace(func(tp *tipPlace) { tp.place, tp.set = p, true })
}

// TooltipFollowsPointer has the element's tip, that of Tooltip or
// TooltipBase, follow the pointer while it is on the element: along
// s.Horizontal, its x, beside the element as TooltipPlacement places it;
// along s.Vertical, its y; or with no axis, along both, by the pointer
// itself. A wide row's tip so shows where the pointer is, and a chart's
// follows it along its axis. A tip shown for the keyboard focus goes by
// the element as it would:
//
//	row.Tooltip(preview).TooltipFollowsPointer()
//	chart.Tooltip(value).TooltipFollowsPointer(s.Horizontal)
func (el Element) TooltipFollowsPointer(axes ...style.Axis) Element {
	f := tipAxes(axes)
	return el.tipPlace(func(tp *tipPlace) { tp.follow, tp.still = f, false })
}

// TooltipAtPointer has the element's tip, that of Tooltip or TooltipBase,
// show by the pointer where it is as the tip shows, and stay there while
// the pointer moves on the element, as the system's tips do: the next
// tip, on the element again or on another, shows by the pointer where it
// is then. Its axes are TooltipFollowsPointer's: along s.Horizontal, the
// pointer's x, beside the element as TooltipPlacement places it; along
// s.Vertical, its y; or with no axis, by the pointer itself. A wide row's
// preview so shows where the pointer came to it, and does not slide
// while it is read. A tip shown for the keyboard focus goes by the
// element as it would. Of TooltipFollowsPointer and TooltipAtPointer, the
// one called last places the tip:
//
//	row.Tooltip(preview).TooltipAtPointer()
//	row.Tooltip(path).TooltipAtPointer(s.Horizontal).TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4})
func (el Element) TooltipAtPointer(axes ...style.Axis) Element {
	f := tipAxes(axes)
	return el.tipPlace(func(tp *tipPlace) { tp.follow, tp.still = f, true })
}

// tipAxes returns the axes of TooltipFollowsPointer and TooltipAtPointer
// as a layer's follow: across (1), down (2), or both (3) for none.
func tipAxes(axes []style.Axis) uint8 {
	var f uint8
	for _, a := range axes {
		switch a {
		case style.Horizontal:
			f |= 1
		case style.Vertical:
			f |= 2
		}
	}
	if f == 0 {
		f = 3
	}
	return f
}

// tipPlace is how TooltipPlacement, TooltipFollowsPointer and
// TooltipAtPointer place the tip of an element made gen: still, it stays
// where the pointer was as it showed.
type tipPlace struct {
	gen    uint32
	place  Placement
	set    bool
	follow uint8
	still  bool
}

// tipPlace changes how the element's tip is placed with fn.
func (el Element) tipPlace(fn func(tp *tipPlace)) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	t, _ := e.tips.(*tipState)
	if t == nil {
		t = newTips(el.c)
	}
	if t.places == nil {
		t.places = map[nodeID]tipPlace{}
	}
	gen := e.n(id).gen
	tp, ok := t.places[id]
	if !ok || tp.gen != gen {
		tp = tipPlace{gen: gen}
		OnCleanup(func() {
			if p, ok := t.places[id]; ok && p.gen == gen {
				delete(t.places, id)
			}
		})
	}
	fn(&tp)
	t.places[id] = tp
	return el
}

// truncated reports whether the last layout cut the text of id, or of the
// texts shown inside it.
func (e *engine) truncated(id nodeID) bool { return e.cutText(id, false) }

// truncatedDrawn is truncated from what the last frame shaped alone,
// between frames: a text changed since, which the frame after shapes,
// counts as not cut, rather than shaped now, at its old width.
func (e *engine) truncatedDrawn(id nodeID) bool { return e.cutText(id, true) }

func (e *engine) cutText(id nodeID, drawn bool) bool {
	n := e.n(id)
	if !n.laid || n.flags&(flagHidden|flagRemoved|flagExiting) != 0 {
		return false
	}
	if n.kind == kindText {
		s := e.style(id)
		l, _, r, _ := s.edges()
		w := max(n.w-l-r, 0)
		var tl *text.Layout
		if !drawn {
			tl = e.shape(id, w)
		} else if tc := &e.tcache[id]; tc.fits(w) {
			tl = tc.l
		}
		if tl == nil || tl.Truncated {
			return tl != nil
		}
		if !tl.Params.NoWrap {
			return false
		}
		// Text that does not wrap is cut past its width, or where its
		// width is its content's, past its parent's content, unless that
		// scrolls.
		if tl.Width > w+0.5 {
			return true
		}
		if _, set := s.Width.Resolve(inf); set {
			return false
		}
		x0, x1 := n.x+l, n.x+l+tl.Width
		if p := n.parent; p != 0 {
			ps := e.style(p)
			if sx, _ := ps.scrolls(); !sx {
				pl, _, pr, _ := ps.edges()
				return x0 < pl-0.5 || x1 > e.n(p).w-pr+0.5
			}
		}
		return false
	}
	for c := n.first; c != 0; c = e.n(c).next {
		if e.cutText(c, drawn) {
			return true
		}
	}
	return false
}

// fullText returns the texts of id and of those inside it, joined by
// spaces.
func (e *engine) fullText(id nodeID) string {
	n := e.n(id)
	if n.kind == kindText {
		return e.readText(id)
	}
	s := ""
	for c := n.first; c != 0; c = e.n(c).next {
		if t := e.fullText(c); t != "" {
			if s != "" {
				s += " "
			}
			s += t
		}
	}
	return s
}

// TooltipBase gives anchor a tooltip without a look, as Element.Tooltip
// does: text describes anchor to assistive technology, and shows by it as
// Tooltip's tip does, which fn makes, styling the tip and filling it, each
// time it shows. The tip takes no pointer. A tip fn makes nothing in, as
// one with nothing of its own to show for now, has the theme's look
// around text, and does not show while text is empty. Element.Tooltip is
// TooltipBase with the theme's look, a dark box around the text:
//
//	ui.TooltipBase(save, "Save (⌘S)", func(tip ui.Element) {
//		tip.Style(s.Direction(s.Horizontal), s.Gap(6), s.Padding(4, 8), s.Radius(8), s.Background(s.Palette.Surface))
//		ui.Text("Save")
//		ui.Text("⌘S").Style(s.TextColor(s.Palette.TextMuted))
//	})
func TooltipBase[V StringValue](anchor Element, text V, fn func(tip Element)) {
	id := anchor.node()
	if id == 0 {
		return
	}
	anchor.Tooltip(text)
	e := anchor.c.e
	t := e.tips.(*tipState)
	if t.looks == nil {
		t.looks = map[nodeID]func(Element){}
	}
	t.looks[id] = fn
	gen := e.n(id).gen
	OnCleanup(func() {
		if e.n(id).gen == gen {
			delete(t.looks, id)
		}
	})
}

// newTips has the window show tooltips.
func newTips(c *Context) *tipState {
	t := &tipState{e: c.e, c: c, link: -1, waitLink: -1}
	t.l = layer{flags: layerNoInput | layerEscape, place: tipPlacement}
	t.l.dismiss = func() {
		if t.shown == 0 {
			// It went already with its element, and another's may wait.
			return
		}
		t.dismissed = t.shown
		t.hide()
	}
	c.e.tips = t
	return t
}

// tipState decides which tooltip shows, and shows it in a layer.
type tipState struct {
	e *engine
	c *Context
	// hover is the innermost element with a tip under the pointer, focus
	// the one with the keyboard focus, and since when.
	hover, focus           nodeID
	hoverSince, focusSince time.Time
	// shown is the element whose tip shows, waiting the one whose tip
	// shows once the delay is over, and dismissed one whose tip a press
	// or Escape hid, until the pointer and the focus leave it.
	shown, waiting, dismissed nodeID
	// away is the element whose tip went as the wheel scrolled it, until
	// the pointer moves on it, or the pointer and the focus leave it.
	away nodeID
	// muted says no tip shows: a right click opened a context menu, and the
	// pointer has not moved off the spot, mutedAt, since it closed. What the
	// click rebuilt under the pointer, or the menu took away and gave back,
	// would otherwise show its tip as if newly hovered.
	muted   bool
	mutedAt Point
	// link and waitLink are the runs of a RichText whose tips show and
	// wait (a run's Tooltip), -1 for the element's own.
	link, waitLink int
	// hidden is when the last tip went.
	hidden time.Time
	cancel func()
	l      layer
	text   *Signal[string]
	// looks make the tips of TooltipBase, by their anchors; style is the
	// app's look of the others' (SetTooltipStyle).
	looks map[nodeID]func(tip Element)
	style style.Attr
	// places place the tips of TooltipPlacement, TooltipFollowsPointer
	// and TooltipAtPointer, by their elements; still is whether the tip
	// shown stays where the pointer was as it showed (TooltipAtPointer).
	places map[nodeID]tipPlace
	still  bool
}

// delay returns how long the pointer rests on id before its tip shows,
// and for how long after a tip went id's shows at once, negative for
// never: the TooltipDelay and the TooltipWarm of id's theme, a Themed's
// around it too.
func (t *tipState) delay(id nodeID) (delay, warm time.Duration) {
	th := t.e.themeOf(id)
	delay, warm = th.TooltipDelay, th.TooltipWarm
	switch {
	case delay < 0:
		delay = 0
	case delay == 0:
		delay = tooltipDelay
	}
	if warm == 0 {
		warm = delay * 2 / 3
	}
	return delay, warm
}

// tipped reports whether id has a tooltip, and which of its links' it
// is, -1 for its own: the link the pointer is on, or with focus, the one
// with the focus.
func (t *tipState) tipped(id nodeID, focus bool) (bool, int) {
	if id == 0 || t.e.n(id).flags&flagTip == 0 {
		return false, -1
	}
	x := t.e.ext[id]
	if x == nil {
		return false, -1
	}
	if tn, ok := x.widget.(*textNode); ok && tn.tips {
		if k := tn.tipLink(focus); k >= 0 {
			return true, k
		}
	}
	return x.acc.desc != "" || x.tipCut && t.e.truncated(id), -1
}

func (t *tipState) update() {
	e := t.e
	now := e.clock()
	var hover nodeID
	hoverLink, focusLink := -1, -1
	e.chain(e.hovered, func(a nodeID) bool {
		if ok, k := t.tipped(a, false); ok {
			hover, hoverLink = a, k
			return true
		}
		return false
	})
	var focus nodeID
	if ok, k := t.tipped(e.focused, true); ok && e.focusVisible && e.n(e.focused).flags&flagDisabled == 0 {
		focus, focusLink = e.focused, k
	}
	if hover != t.hover {
		t.hover, t.hoverSince = hover, now
	}
	if focus != t.focus {
		t.focus, t.focusSince = focus, now
	}
	if t.dismissed != 0 && t.dismissed != hover && t.dismissed != focus && !t.opens(t.dismissed) {
		t.dismissed = 0
	}
	if t.away != hover && t.away != focus {
		t.away = 0
	}
	// An element whose menu or popover shows hides its tip, until the
	// pointer and the focus leave it once that closed.
	for _, id := range [2]nodeID{hover, focus} {
		if id != 0 && t.opens(id) {
			t.dismissed = id
		}
	}
	if hover == t.dismissed || hover == t.away {
		hover = 0
	}
	if focus == t.dismissed || focus == t.away {
		focus = 0
	}
	var want nodeID
	link := -1
	now0 := false
	switch {
	case focus != 0 && (hover == 0 || !t.focusSince.Before(t.hoverSince)):
		want, link, now0 = focus, focusLink, true
	case hover != 0:
		want, link = hover, hoverLink
	}
	pointer := !now0
	if pointer && !t.inMenuLayer(want) && (t.muted || t.menuOpen()) {
		want, link = 0, -1
	}
	// Nothing changed, unless a tip waits that is no longer wanted, as
	// the pointer left its element before the delay was over.
	if want == t.shown && link == t.link && t.waiting == 0 || want != 0 && want == t.waiting && link == t.waitLink {
		return
	}
	shown := t.shown
	t.hide()
	if want == 0 {
		return
	}
	delay, warmFor := t.delay(want)
	warm := warmFor >= 0 && (shown != 0 || !t.hidden.IsZero() && now.Sub(t.hidden) <= warmFor)
	if now0 || warm || delay == 0 {
		t.show(want, link, pointer)
		return
	}
	t.waiting, t.waitLink = want, link
	gen := e.n(want).gen
	t.cancel = e.schedule(delay, func() {
		t.cancel = nil
		if t.waiting == want && t.waitLink == link {
			t.waiting = 0
			// The element it waited for may have gone, and its node made
			// another since.
			if e.alive(want, gen) {
				t.show(want, link, true)
			}
		}
	})
}

// pressSlop is how far the pointer moves after a right click before tips show
// again, past the tremor of a hand on the button.
const pressSlop = 4

// isMenuLayer reports whether l is a live drawn menu layer (PopoverMenu,
// MenuButton, MenuBase, ContextMenuBase, or a submenu of one).
func (t *tipState) isMenuLayer(l *layer) bool {
	if l == &t.l || l.ghost || l.root == 0 {
		return false
	}
	x := t.e.ext[l.root]
	return x != nil && x.role == RoleMenu
}

// menuOpen reports whether a drawn menu shows.
func (t *tipState) menuOpen() bool {
	return t.e.menuOpen != nil || slices.ContainsFunc(t.e.layers, t.isMenuLayer)
}

// inMenuLayer reports whether id is inside a live drawn menu layer.
func (t *tipState) inMenuLayer(id nodeID) bool {
	if id == 0 {
		return false
	}
	for _, l := range t.e.layers {
		if t.isMenuLayer(l) && t.e.within(id, l.root) {
			return true
		}
	}
	return false
}

// opens reports whether a layer opened by id shows: its menu, popover
// or popup, placed by it or opened from it.
func (t *tipState) opens(id nodeID) bool {
	for _, l := range t.e.layers {
		if l != &t.l && !l.ghost && (l.anchor == id || l.byFrom && l.from == id) {
			return true
		}
	}
	return false
}

// opened hides the tip of id, whose menu or popover opens, until the
// pointer and the focus leave it once that closed.
func (t *tipState) opened(id nodeID) {
	if id != t.hover && id != t.focus {
		// Opened by the app, the pointer and the focus elsewhere.
		return
	}
	t.dismissed = id
	if t.shown == id || t.waiting == id {
		t.hide()
	}
}

// layerOpened hides the tip of the element l is placed by or opened
// from, as its menu, popover or popup opens.
func (t *tipState) layerOpened(l *layer) {
	switch {
	case l == &t.l:
	case l.anchor != 0:
		t.opened(l.anchor)
	case l.byFrom && l.from != 0:
		t.opened(l.from)
	}
}

func (t *tipState) pressed() {
	if x := t.e.ext[t.hover]; x != nil && x.accessDisabled && x.role != RoleMenuButton && x.more.onMenu == nil {
		// One read as unavailable keeps its tip, which says why its press
		// does nothing; one opening a menu does not.
		return
	}
	if t.hover != 0 {
		t.dismissed = t.hover
	}
	t.hide()
}

// menuAsked mutes the tips as the pointer opens a context menu.
func (t *tipState) menuAsked() {
	t.muted, t.mutedAt = true, t.e.pointer
	t.hide()
}

// keyed hides the tip of id, which the keys clicked, as a press does,
// until the pointer and the focus leave it.
func (t *tipState) keyed(id nodeID) {
	if id != t.focus && id != t.hover {
		return
	}
	t.dismissed = id
	if t.shown == id || t.waiting == id {
		t.hide()
	}
}

// show shows the tip of id, or of its link run link, for the pointer or
// the focus.
func (t *tipState) show(id nodeID, link int, pointer bool) {
	e := t.e
	if id == 0 || e.n(id).flags&flagRemoved != 0 || e.ext[id] == nil {
		return
	}
	t.shown, t.link = id, link
	t.l.anchor = id
	t.l.place, t.l.follow, t.still = tipPlacement, 0, false
	if tp, ok := t.places[id]; ok && tp.gen == e.n(id).gen && link < 0 {
		if tp.set {
			t.l.place = tp.place
		}
		if pointer {
			t.l.follow, t.l.pt, t.still = tp.follow, e.pointer, tp.still
		}
	}
	if t.text == nil {
		t.text = NewSignal("")
	}
	look := t.looks[id]
	if tn, ok := e.ext[id].widget.(*textNode); ok && link >= 0 {
		// By the link's first line, which it describes.
		s, fill, box := tn.linkTip(link)
		t.l.anchor, t.l.at = 0, box
		t.text.Set(s)
		look = fill
	} else if s := e.ext[id].acc.desc; s != "" {
		t.text.Set(s)
	} else {
		t.text.Set(e.fullText(id))
	}
	c := t.c
	c.pushLayer(&t.l, func(tip Element) {
		if look != nil {
			tip.Role(RoleTooltip)
			look(tip)
			if e.n(tip.id).first != 0 {
				return
			}
			// Nothing of its own: the theme's tip, or none.
			if t.text.Peek() == "" {
				tip.Hidden(true)
				return
			}
		}
		tip.baseStyle(
			style.MaxWidth(320), style.Padding(4, 8), style.Radius(5),
			style.Background(style.Palette.Inverse), style.TextColor(style.Palette.InverseText),
			style.FontSize(e.themeOf(id).FontSize-1),
			style.Shadow(style.BoxShadow{Y: 2, Blur: 8, Color: style.RGBA(0, 0, 0, 0.2)}), t.style,
		).Role(RoleTooltip)
		Text(t.text)
	})
}

// scrolled hides the tip of an element in container id, which the wheel or
// a touchpad scrolls away from under the pointer, until the pointer moves
// again. What the scroll brings under the pointer shows its tip after the
// whole delay, over once the scrolling is, so that the tips of a list's
// rows do not flash by.
func (t *tipState) scrolled(id nodeID) {
	waits := t.waiting != 0 && t.e.within(t.waiting, id)
	if t.shown != 0 && t.e.within(t.shown, id) {
		t.away = t.shown
		t.hide()
	}
	t.hidden = time.Time{}
	if waits {
		t.hide()
		t.update()
	}
}

// pointerMoved moves the tip that follows the pointer with it, but for
// one staying where it showed (TooltipAtPointer), and waits to show the
// one that went as its element scrolled.
func (t *tipState) pointerMoved() {
	if d, p := t.mutedAt, t.e.pointer; t.muted && !t.menuOpen() &&
		max(p.X-d.X, d.X-p.X, p.Y-d.Y, d.Y-p.Y) > pressSlop {
		t.muted = false
		t.update()
	}
	if t.away != 0 && t.away == t.hover {
		t.away = 0
		t.update()
	}
	if t.shown != 0 && t.l.follow != 0 && !t.still && t.l.pt != t.e.pointer {
		t.l.pt = t.e.pointer
		t.e.mark(t.l.root, dirtyLayout)
	}
}

// hide hides the tip showing, and stops waiting to show one.
func (t *tipState) hide() {
	if t.cancel != nil {
		t.cancel()
		t.cancel = nil
	}
	t.waiting = 0
	if t.shown != 0 {
		t.shown, t.link = 0, -1
		t.hidden = t.e.clock()
		t.e.popLayer(&t.l)
	}
}

// SetTooltipStyle styles the tips of the window's Element.Tooltip, over
// the theme's look: their colors, radius and size, or the motion they
// show and go with (Animate, Enter and Exit; without them they show and
// go at once). TooltipBase's tips are styled by their own function.
//
//	c.SetTooltipStyle(s.Of(s.Radius(8), s.Background(s.Palette.Surface), s.TextColor(s.Palette.Text)))
func (c *Context) SetTooltipStyle(st style.Attr) {
	e := c.e
	t, _ := e.tips.(*tipState)
	if t == nil {
		t = newTips(c)
	}
	t.style = st
}
