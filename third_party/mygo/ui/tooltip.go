package ui

import (
	"time"

	"github.com/egoist/mygo/style"
)

// tipper shows tooltips: the engine tells it when the hover, the focus or
// a press may change which tip shows. It is set once an element has a
// tooltip, so that windows without any do not carry the code.
type tipper interface {
	update()
	pressed()
	opened(id nodeID)
	layerOpened(l *layer)
	keyed(id nodeID)
}

// tooltipDelay is how long the pointer rests on an element before its tip
// shows, unless the theme says otherwise.
const tooltipDelay = 600 * time.Millisecond

// Tooltip shows s by the element once the pointer has rested on it, or the
// keyboard focus comes to it from the keyboard, and describes the element
// to assistive technology: a string, or a function, signal or memo giving
// one.
//
// The tip shows after the theme's TooltipDelay (0.6 seconds by default),
// and at once as the keyboard focus comes; within two thirds of the delay
// after a tip went, the next one shows at once, as the pointer moves
// along a toolbar. It goes above the element, centered, or below it where
// there is no room above. It goes as the pointer leaves, and a press on
// the element or Escape hides it until the pointer leaves and comes
// back. Over elements inside one another, the innermost one's tip shows;
// a disabled element shows its tip too, so that it can say why it is
// disabled.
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
	bindString(v, func(s string) {
		if e.n(id).flags&flagRemoved != 0 {
			return
		}
		e.x(id).desc = s
		e.mark(id, dirtyAccess)
		if t.shown == id && t.link < 0 {
			t.text.Set(s)
		}
	})
	return el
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
	e.x(id).tipCut = true
	return el
}

// truncated reports whether the last layout cut the text of id, or of the
// texts shown inside it.
func (e *engine) truncated(id nodeID) bool {
	n := e.n(id)
	if !n.laid || n.flags&(flagHidden|flagRemoved|flagExiting) != 0 {
		return false
	}
	if n.kind == kindText {
		s := e.style(id)
		l, _, r, _ := s.edges()
		w := max(n.w-l-r, 0)
		tl := e.shape(id, w)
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
		if e.truncated(c) {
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
	t.l = layer{flags: layerNoInput | layerEscape, place: Placement{Side: SideTop, Align: style.Center, Offset: 6}}
	t.l.dismiss = func() {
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
}

// delay returns how long the pointer rests on id before its tip shows,
// and for how long after a tip went the next shows at once: the
// TooltipDelay of id's theme, a Themed's around it too.
func (t *tipState) delay(id nodeID) (time.Duration, time.Duration) {
	d := t.e.themeOf(id).TooltipDelay
	switch {
	case d < 0:
		return 0, 0
	case d == 0:
		d = tooltipDelay
	}
	return d, d * 2 / 3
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
	return x.desc != "" || x.tipCut && t.e.truncated(id), -1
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
	// An element whose menu or popover shows hides its tip, until the
	// pointer and the focus leave it once that closed.
	for _, id := range [2]nodeID{hover, focus} {
		if id != 0 && t.opens(id) {
			t.dismissed = id
		}
	}
	if hover == t.dismissed {
		hover = 0
	}
	if focus == t.dismissed {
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
	warm := shown != 0 || !t.hidden.IsZero() && now.Sub(t.hidden) <= warmFor
	if now0 || warm || delay == 0 {
		t.show(want, link)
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
				t.show(want, link)
			}
		}
	})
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
	if x := t.e.ext[t.hover]; x != nil && x.accessDisabled && x.role != RoleMenuButton && x.onMenu == nil {
		// One read as unavailable keeps its tip, which says why its press
		// does nothing; one opening a menu does not.
		return
	}
	if t.hover != 0 {
		t.dismissed = t.hover
	}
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

// show shows the tip of id, or of its link run link.
func (t *tipState) show(id nodeID, link int) {
	e := t.e
	if id == 0 || e.n(id).flags&flagRemoved != 0 || e.ext[id] == nil {
		return
	}
	t.shown, t.link = id, link
	t.l.anchor = id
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
	} else if s := e.ext[id].desc; s != "" {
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
