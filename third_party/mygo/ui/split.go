package ui

import (
	"strconv"

	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// SplitLimits bounds the sizes of a Split's panes, in DIPs, whichever the
// split's unit: the width of each pane in Split and SplitPercent, its
// height in SplitVertical and SplitVerticalPercent. A zero field sets no
// limit, and a minimum under the 40 DIPs every pane keeps changes nothing.
type SplitLimits struct {
	// FirstMin and FirstMax bound the first pane, on the left or on top.
	FirstMin, FirstMax float32
	// SecondMin and SecondMax bound the second pane.
	SecondMin, SecondMax float32
}

// clamped returns l with no limit under zero, which is none.
func (l SplitLimits) clamped() SplitLimits {
	return SplitLimits{FirstMin: max(l.FirstMin, 0), FirstMax: max(l.FirstMax, 0), SecondMin: max(l.SecondMin, 0), SecondMax: max(l.SecondMax, 0)}
}

// swapped returns l with its panes' limits swapped.
func (l SplitLimits) swapped() SplitLimits {
	return SplitLimits{FirstMin: l.SecondMin, FirstMax: l.SecondMax, SecondMin: l.FirstMin, SecondMax: l.FirstMax}
}

// fit clamps v, the size of the pane the split's size measures, to leave
// minPane on either side of the divider, gap long, in total, the room
// (0 for limits that don't depend on it), and to keep both panes within
// l, that pane's first: a minimum wins over a maximum and over the room.
func (l SplitLimits) fit(v, total, gap, minPane float32) float32 {
	firstMin, secondMin := max(l.FirstMin, minPane), max(l.SecondMin, minPane)
	if l.FirstMax > 0 {
		v = min(v, max(l.FirstMax, firstMin))
	}
	if total > 0 {
		room := total - gap
		if l.SecondMax > 0 {
			// It takes the room the other can't, up to its own maximum.
			at := room - max(l.SecondMax, secondMin)
			if l.FirstMax > 0 {
				at = min(at, max(l.FirstMax, firstMin))
			}
			v = max(v, at)
		}
		v = min(v, room-secondMin)
	}
	return max(v, firstMin)
}

// SplitElement is a Split: its methods set how it shares the room.
type SplitElement struct {
	Element
	s *splitState
}

// splitState is a split's: its panes, divider and handle, the size, and
// what its methods set.
type splitState struct {
	e                     *engine
	box, a, div, b, grip  nodeID
	size                  *Signal[float32]
	vertical, percent     bool
	second                bool
	gap                   float32
	gapSet                bool
	handle                float32
	collapsed             bool
	lim                   SplitLimits
	limFn                 func(room float32) SplitLimits
	reset                 float32
	resetSet              bool
	dragFrom, dragPointer float32
	dragging              bool
	hovered               *Signal[bool]
	// room is the room the panes shared as the divider last painted, for
	// which assistive technology last read its range.
	room float32
}

// The room every pane keeps, the handle's thickness unless Handle sets
// another, and how far an arrow moves the divider.
const (
	splitMinPane = 40
	splitGrip    = 6
	splitStep    = 10
)

// Split lays out first and second side by side, with a divider between
// them that the user drags to resize them, or moves with the arrows once
// it has the keyboard focus: size is the width of first, which the
// divider keeps 40 DIPs from either edge. With less room than that, first
// gives way, keeping size for when there is room again. Reset makes a
// double click on the divider put first back at a size the app chooses,
// and Second makes size the width of second instead, as a panel at the
// end of a window takes. Gap spaces the panes apart without drawing the
// divider's line, and Limits and LimitsFunc give either pane a minimum and
// a maximum size; Collapsed hides first, and the divider, while second takes all
// the room. Dragging the divider lays out the two panes, and what in them
// follows their size.
//
//	ui.Split(app.sidebarWidth, app.files, app.editor).Style(s.Width(s.Fill), s.Height(s.Fill))
func Split(size *Signal[float32], first, second func()) *SplitElement {
	return split(cur(), size, first, second, false, false)
}

// SplitVertical is Split with first above second, size its height.
func SplitVertical(size *Signal[float32], first, second func()) *SplitElement {
	return split(cur(), size, first, second, true, false)
}

// SplitPercent is Split with size the percentage of the room first takes,
// from 0 to 100, so that both panes grow and shrink with the room, in
// proportion.
func SplitPercent(size *Signal[float32], first, second func()) *SplitElement {
	return split(cur(), size, first, second, false, true)
}

// SplitVerticalPercent is SplitPercent with first above second.
func SplitVerticalPercent(size *Signal[float32], first, second func()) *SplitElement {
	return split(cur(), size, first, second, true, true)
}

// Reset makes a double click on the divider put the pane the size
// measures at v, in the split's own unit: DIPs, or a percentage for
// SplitPercent and SplitVerticalPercent.
func (sp *SplitElement) Reset(v float32) *SplitElement {
	sp.s.reset, sp.s.resetSet = v, true
	return sp
}

// Second makes the size the size of the second pane rather than the
// first's, as a chat's list of members or an inspector at the end of a
// window: the first pane then takes the rest of the room.
func (sp *SplitElement) Second() *SplitElement {
	sp.s.second = true
	if sp.s.collapsed {
		sp.s.hide(sp.c)
	}
	sp.s.layout()
	return sp
}

// Collapsed hides the pane the size measures, and the divider, while v is
// true, as a sidebar or an inspector the user hides: the other pane takes
// all the room, and the size stays for when it shows again. The pane
// hidden keeps what is in it, as Hidden does: its scroll positions, what
// it measured, its state; the focus inside it moves out. With Second, it
// is the second pane that collapses.
//
//	ui.Split(app.sidebarWidth, app.files, app.editor).Collapsed(app.sidebarHidden)
func (sp *SplitElement) Collapsed[V BoolValue](v V) *SplitElement {
	s := sp.s
	bindBool(v, func(on bool) {
		if sp.node() == 0 || s.collapsed == on {
			return
		}
		s.collapsed = on
		if on {
			// A drag of the divider ends with it: cancel the press on its
			// handle so held moves leave the size as it is, and the pointer
			// leaves the hidden handle (its hover and resize cursor with it).
			s.dragging = false
			if s.e.pressed == s.grip {
				s.e.cancelPress(s.e.pointer)
			}
		}
		s.hide(sp.c)
		s.layout()
	})
	return sp
}

// hide hides the pane the size measures and the divider while the split
// is collapsed, and shows the other pane.
func (s *splitState) hide(c *Context) {
	sized, rest := s.a, s.b
	if s.second {
		sized, rest = s.b, s.a
	}
	el := func(id nodeID) Element { return Element{c: c, id: id, gen: s.e.n(id).gen} }
	el(rest).Hidden(false)
	el(sized).Hidden(s.collapsed)
	el(s.div).Hidden(s.collapsed)
}

// Gap spaces the two panes apart by v DIPs without drawing the 1 DIP line
// between them, as two cards side by side: Gap(0) puts them flush with no
// line, and a positive v leaves that room between them, where the handle
// the pointer drags sits.
func (sp *SplitElement) Gap(v float32) *SplitElement {
	sp.s.gap, sp.s.gapSet = max(v, 0), true
	sp.s.layout()
	return sp
}

// Handle sets how thick the divider's handle is, in DIPs: the band the
// pointer drags it by, centered on it, over either pane. It is 6 DIPs
// when zero, or the gap when that is thicker; the panes keep their room.
// Assistive technology reads the divider where its handle is.
//
//	ui.Split(width, sidebar, content).Handle(12)
func (sp *SplitElement) Handle(v float32) *SplitElement {
	sp.s.handle = max(v, 0)
	sp.s.layout()
	return sp
}

// gripSize returns how thick the divider's handle is.
func (s *splitState) gripSize() float32 {
	g := float32(splitGrip)
	if s.handle > 0 {
		g = s.handle
	}
	return max(g, s.gap)
}

// Limits gives the panes a minimum and a maximum size, in DIPs: the
// divider stops where a pane would leave its limits, as it stops 40 DIPs
// from either edge, both as the user drags it and as the arrows move it,
// and the panes keep within them as the room changes.
func (sp *SplitElement) Limits(l SplitLimits) *SplitElement {
	sp.s.lim, sp.s.limFn = l.clamped(), nil
	sp.s.layout()
	return sp
}

// LimitsFunc gives the panes limits that depend on the room: fn returns
// them for room, the DIPs the panes and the divider share along the split,
// as the split is laid out, so that they hold from its first frame and as
// the room changes, as Limits' would. It runs as the divider moves too:
// keep it a computation of room. After what else it reads changes, call
// LimitsFunc again, as in an Effect. Of Limits and LimitsFunc, the last
// called decides, and a nil fn sets no limits.
//
//	// The first pane takes a fifth of the room at most.
//	sp.LimitsFunc(func(room float32) ui.SplitLimits {
//		return ui.SplitLimits{FirstMax: room / 5}
//	})
func (sp *SplitElement) LimitsFunc(fn func(room float32) SplitLimits) *SplitElement {
	sp.s.lim, sp.s.limFn = SplitLimits{}, fn
	sp.s.layout()
	return sp
}

// Label names the split's divider for assistive technology, and for
// Tester's lookups, in place of the default "Divider" in the window's
// language, as Element.Label does. It takes a string, or a function,
// signal or memo giving one, which it follows.
//
//	ui.Split(app.sidebarWidth, app.files, app.editor).Label("Sidebar width")
func (sp *SplitElement) Label[V StringValue](v V) *SplitElement {
	if sp.node() != 0 {
		Element{c: sp.c, id: sp.s.div, gen: sp.s.e.n(sp.s.div).gen}.Label(v)
	}
	return sp
}

func split(c *Context, size *Signal[float32], first, second func(), vertical, percent bool) *SplitElement {
	e := c.e
	dir := style.Horizontal
	if vertical {
		dir = style.Vertical
	}
	s := &splitState{e: e, size: size, vertical: vertical, percent: percent, gap: 1, hovered: NewSignal(false)}
	el := c.add(kindBox).baseStyle(style.Direction(dir), style.Align(style.Stretch), style.MinWidth(0), style.MinHeight(0))
	s.box = el.id
	// It sizes its panes in the room it is given, as it is laid out.
	e.x(el.id).widget = s
	el.DrawOver(func(p *Painter, r Rect) {
		if s.gapSet && s.lineShown() {
			// The line along the middle of the gap while held, over the
			// panes where there is none.
			d, b := e.absRect(s.div), e.absRect(s.box)
			d.X, d.Y = r.X+d.X-b.X, r.Y+d.Y-b.Y
			line := Rect{d.X + (d.W-1)/2, d.Y, 1, d.H}
			if vertical {
				line = Rect{d.X, d.Y + (d.H-1)/2, d.W, 1}
			}
			p.Fill(line, style.Palette.Accent, 0)
		}
	})
	el.Children(func() {
		s.a = c.add(kindBox).baseStyle(style.Overflow(style.Clip)).Children(first).id
		div := c.add(kindBox).Focusable().Role(RoleSplitter).Label(func() string {
			return l10n.In(c.Locale()).Divider()
		})
		s.div = div.id
		// The handle the pointer drags is the divider's own, a few DIPs
		// over either pane, so that it is where the divider is from the
		// frame the divider is laid out in.
		div.Children(func() {
			grip := c.add(kindBox)
			s.grip = grip.id
			grip.OnHover(func(in bool) { s.hovered.Set(in) })
			grip.OnPointer(s.pointer)
			// A finger moving along the divider's axis drags it rather
			// than a draggable ancestor.
			e.touchOf(grip.id).drags = panX
			if vertical {
				e.touchOf(grip.id).drags = panY
			}
		})
		s.b = c.add(kindBox).baseStyle(style.Overflow(style.Clip)).Children(second).id
		div.OnKey(s.key)
		div.access(s.access)
		div.Draw(func(p *Painter, r Rect) {
			if room := s.total(); room != s.room {
				// The range assistive technology reads is the room's.
				s.room = room
				e.mark(s.div, dirtyAccess)
			}
			if !s.gapSet {
				c := style.Palette.Border
				if s.lineShown() {
					c = style.Palette.Accent
				}
				p.Fill(r, c, 0)
			}
		})
		Effect(func() { s.hovered.Get(); div.Repaint(); el.Repaint() })
	})
	Effect(func() {
		size.Get()
		s.layout()
	})
	return &SplitElement{Element: el, s: s}
}

// access tells assistive technology where the divider is from the start,
// so that increasing it moves it toward the end, within the room the
// panes share as last laid out.
func (s *splitState) access(n *platform.AccessNode) {
	l, total, gap := s.limits(), s.total(), s.gap
	at, lo, hi := s.shown(), l.fit(0, total, gap, splitMinPane), l.fit(total, total, gap, splitMinPane)
	if s.second {
		// The first pane's, which takes what the second leaves.
		at, lo, hi = s.rest(at, total), s.rest(hi, total), s.rest(lo, total)
	}
	n.Min, n.Max, n.Now, n.Step = float64(lo), float64(hi), float64(at), splitStep
	n.Value = strconv.FormatFloat(float64(at), 'f', 0, 64)
	// It is where the pointer drags it, its handle, as thin as it is.
	if grip := float64(s.gripSize()); s.vertical && n.Bounds.H < grip {
		n.Bounds.Y -= (grip - n.Bounds.H) / 2
		n.Bounds.H = grip
	} else if !s.vertical && n.Bounds.W < grip {
		n.Bounds.X -= (grip - n.Bounds.W) / 2
		n.Bounds.W = grip
	}
}

// lineShown reports whether the divider of a split with a gap shows its
// line: while the pointer holds or rests on it, and it shows.
func (s *splitState) lineShown() bool { return !s.collapsed && (s.dragging || s.hovered.Peek()) }

// limits returns the split's limits with the pane its size measures
// first, in the room it has where they depend on it (LimitsFunc).
func (s *splitState) limits() SplitLimits { return s.limitsIn(s.total()) }

// limitsIn is limits in total DIPs of room.
func (s *splitState) limitsIn(total float32) SplitLimits {
	l := s.lim
	if s.limFn != nil {
		l = s.limFn(max(total, 0)).clamped()
	}
	if s.second {
		return l.swapped()
	}
	return l
}

// total returns the room the panes share, as last laid out.
func (s *splitState) total() float32 {
	n := s.e.n(s.box)
	l, t, r, b := s.e.style(s.box).edges()
	if s.vertical {
		return n.h - t - b
	}
	return n.w - l - r
}

// along returns a style sizing a box along the split at v DIPs, which
// it neither grows past nor shrinks under.
func (s *splitState) along(v float32) [2]style.Attr {
	if s.vertical {
		return [2]style.Attr{style.Height(v), style.NoShrink(true)}
	}
	return [2]style.Attr{style.Width(v), style.NoShrink(true)}
}

// layout lays the split out anew for its size, limits or gap: its
// panes are sized in the room it is given (fit).
func (s *splitState) layout() {
	e := s.e
	div := s.along(s.gap)
	e.setStyle(s.div, e.styles.styleID(div[:]...))
	e.mark(s.div, dirtyAccess)
	s.placeGrip()
	e.mark(s.box, dirtyLayout)
}

// measureContent sizes a split by its panes' content: side by side it is
// as high as the taller one at the width fit gives it in maxW, which the
// panes do not have yet as the split is measured.
func (s *splitState) measureContent(maxW, maxH float32) (float32, float32) {
	e := s.e
	sized, rest := s.a, s.b
	if s.second {
		sized, rest = s.b, s.a
	}
	w, _ := e.contentWidths(rest)
	if s.collapsed {
		room := maxW
		if room >= inf {
			room = w
		}
		return min(w, maxW), e.contentHeight(rest, e.style(rest), room)
	}
	sw, _ := e.contentWidths(sized)
	if s.vertical {
		w = max(w, sw)
	} else {
		w += s.gap + sw
	}
	room := maxW
	if room >= inf {
		room = w
	}
	at, left := room, room
	if !s.vertical {
		at = s.shownIn(room)
		left = s.rest(at, room)
	}
	h, sh := e.contentHeight(rest, e.style(rest), left), e.contentHeight(sized, e.style(sized), at)
	if s.vertical {
		h += s.gap + sh
	} else {
		h = max(h, sh)
	}
	return min(w, maxW), h
}

// firstBaseline is the baseline of the first pane that shows, where the
// split is aligned by its baseline.
func (s *splitState) firstBaseline() (float32, bool) {
	pane := s.a
	if s.collapsed && !s.second {
		pane = s.b
	}
	n := s.e.n(pane)
	b, ok := s.e.baselineOf(pane)
	if !ok {
		b = n.h
	}
	return n.y + b, true
}

// fit sizes the panes in the room the split is given, inside its
// padding, as it is laid out: the pane the size measures at that size or
// share, the other with the rest, both within their limits (fit), a
// minimum winning over the room, which they then overflow.
func (s *splitState) fit(iw, ih float32) {
	room := iw
	if s.vertical {
		room = ih
	}
	at := s.shownIn(room)
	sized, rest := s.a, s.b
	if s.second {
		sized, rest = s.b, s.a
	}
	if s.collapsed {
		// The pane shown takes all the room, the other hidden.
		s.size1(rest, s.along(room))
		return
	}
	s.size1(sized, s.along(at))
	s.size1(rest, s.along(s.rest(at, room)))
}

// size1 gives pane its style, a size along the split, as the split is
// laid out, before the pane is: arranging it lays it out at that size,
// and the split's ancestors, being laid out, lay out nothing anew.
func (s *splitState) size1(pane nodeID, along [2]style.Attr) {
	e := s.e
	st := e.styles.styleID(style.Overflow(style.Clip), along[0], along[1])
	if inspectorBuilt && e.insp != nil {
		st = e.insp.styled(pane, st)
	}
	n := e.n(pane)
	if n.style == st {
		return
	}
	n.style = st
	n.rstyle = e.styles.resolve(st, n.states(), e.styles.logical && e.rtlAt(pane))
	n.dirty |= dirtyLayout
	n.ipass, n.hpass, n.hConst = 0, 0, false
	if e.altHeight != nil {
		delete(e.altHeight, pane)
	}
	e.mark(pane, dirtyPaint)
}

// rest returns the size of the pane the size does not measure, the
// other at DIPs, in room: what the other and the gap leave, within its
// limits, a minimum winning over the room.
func (s *splitState) rest(at, room float32) float32 {
	l := s.limitsIn(room)
	lo := max(l.SecondMin, splitMinPane)
	v := max(room-s.gap-at, lo)
	if l.SecondMax > 0 {
		v = min(v, max(l.SecondMax, lo))
	}
	return v
}

// shown returns the size of the pane the size measures, in DIPs, as the
// room shows it.
func (s *splitState) shown() float32 { return s.shownIn(s.total()) }

// shownIn returns the size of the pane the size measures, in DIPs, in
// total DIPs of room.
func (s *splitState) shownIn(total float32) float32 {
	v := s.size.Peek()
	if s.percent {
		if total <= s.gap {
			return 0
		}
		v = min(max(v, 0), 100) / 100 * (total - s.gap)
	}
	if total <= 0 {
		return v
	}
	return s.limitsIn(total).fit(v, total, s.gap, splitMinPane)
}

// set sets the size of the pane the size measures to v DIPs, within the
// room and the limits.
func (s *splitState) set(v float32) {
	total := s.total()
	v = s.limits().fit(v, total, s.gap, splitMinPane)
	if s.percent {
		if total <= s.gap {
			return
		}
		v = v * 100 / (total - s.gap)
	}
	setByUser(s.e, s.box, s.size, v)
}

// toward returns 1 when moving the divider toward the end grows the pane
// the size measures, -1 when it shrinks it.
func (s *splitState) toward() float32 {
	if s.second {
		return -1
	}
	return 1
}

// key moves the divider with the arrows that point along the split.
func (s *splitState) key(k KeyEvent) bool {
	if k.Mods != 0 {
		return false
	}
	back, forth := KeyLeft, KeyRight
	key := k.Key
	if s.vertical {
		back, forth = KeyUp, KeyDown
	} else {
		// Right to left, the first pane is on the right: Left widens it.
		key = s.e.lineKey(s.div, key)
	}
	switch key {
	case back:
		s.set(s.shown() - s.toward()*splitStep)
	case forth:
		s.set(s.shown() + s.toward()*splitStep)
	default:
		return false
	}
	return true
}

// pointer drags the divider, and puts the pane back at Reset's size on a
// double click.
func (s *splitState) pointer(ev PointerEvent) {
	e := s.e
	// Where the panes are laid out, under the poses around them.
	at := e.unpose(s.box, ev.Window)
	along := at.X
	if s.vertical {
		along = at.Y
	}
	if ev.Button != 0 && (ev.Kind == PointerPress || ev.Kind == PointerMove) {
		return
	}
	switch ev.Kind {
	case PointerPress:
		e.setFocus(s.div, false)
		if ev.Clicks == 2 && s.resetSet {
			v := s.reset
			if s.percent {
				v = min(max(v, 0), 100)
			} else {
				v = s.limits().fit(v, 0, s.gap, splitMinPane)
			}
			setByUser(e, s.box, s.size, v)
			return
		}
		s.dragFrom, s.dragPointer, s.dragging = s.shown(), along, true
		e.mark(s.div, dirtyPaint)
	case PointerMove:
		if s.dragging {
			d := along - s.dragPointer
			if !s.vertical && e.rtlAt(s.box) {
				// Right to left, the first pane is on the right.
				d = -d
			}
			s.set(s.dragFrom + d*s.toward())
		}
	case PointerRelease, PointerCancel:
		s.dragging = false
		e.mark(s.div, dirtyPaint)
	}
}

// placeGrip lays the handle over the divider, across the split and
// centered on the divider along it, a few DIPs over either pane: moved
// back by half the DIPs it is thicker than the divider, which a length
// can't be.
func (s *splitState) placeGrip() {
	grip := s.gripSize()
	back := (s.gap - grip) / 2
	st := style.Of(style.Position(style.Absolute), style.Left(0), style.Width(grip), style.Top(0), style.Bottom(0), style.X(back), style.Cursor(style.CursorResizeEW))
	if s.vertical {
		st = style.Of(style.Position(style.Absolute), style.Top(0), style.Height(grip), style.Left(0), style.Right(0), style.Y(back), style.Cursor(style.CursorResizeNS))
	}
	s.e.setStyle(s.grip, s.e.styles.styleID(st))
}
