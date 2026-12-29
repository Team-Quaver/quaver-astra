package ui

import (
	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/style"
)

// ringOpts is how an element's focus ring shows, where the element
// changes it (FocusRing, FocusRingOffset, FocusRingColor).
type ringOpts struct {
	hide      bool
	offsetSet bool
	offset    float32
	color     style.Color
}

// ringOf returns the ring options of id, made on first use.
func (e *engine) ringOf(id nodeID) *ringOpts {
	x := e.x(id)
	if x.more.ring == nil {
		x.moreOf().ring = &ringOpts{}
	}
	return x.more.ring
}

// FocusRing sets whether MyGo rings the element while it has the
// keyboard focus from the keyboard, as it does by default. A widget that
// rings a part of itself instead, as a check box its box, turns it off
// and draws its own ring with Painter.FocusRing while FocusVisible:
//
//	box := ui.Box().Focusable().FocusRing(false)
//	box.Draw(func(p *ui.Painter, r ui.Rect) {
//		mark := ui.Rect{X: r.X, Y: r.Y, W: 16, H: 16}
//		p.Fill(mark, s.Palette.Surface, 4)
//		if box.FocusVisible() {
//			p.FocusRing(mark, 4)
//		}
//	})
func (el Element) FocusRing(show bool) Element {
	if id := el.node(); id != 0 {
		el.c.e.ringOf(id).hide = !show
		el.c.e.mark(id, dirtyPaint)
	}
	return el
}

// FocusRingOffset sets how far outside the element's edge its focus ring
// goes, in DIPs, in place of the theme's FocusRingOffset: 0 puts it on
// the edge, and a negative offset inside it, as for an element whose
// ancestor clips what goes past it, as a header in an accordion's box.
// Its corners follow the element's, as CSS's outline does. A ring drawn
// with Painter.FocusRing in the element's Draw takes it too.
func (el Element) FocusRingOffset(d float32) Element {
	if id := el.node(); id != 0 {
		r := el.c.e.ringOf(id)
		r.offset, r.offsetSet = d, true
		el.c.e.mark(id, dirtyPaint)
	}
	return el
}

// FocusRingColor sets the color of the element's focus ring, in place of
// the theme's Focus, as for an element on a background the theme's ring
// does not stand out on. A ring drawn with Painter.FocusRing in the
// element's Draw takes it too; an unset color takes the theme's again.
func (el Element) FocusRingColor(c style.Color) Element {
	if id := el.node(); id != 0 {
		el.c.e.ringOf(id).color = c
		el.c.e.mark(id, dirtyPaint)
	}
	return el
}

// FocusVisible reports whether the element has the keyboard focus and
// shows it, the keyboard (or assistive technology) having moved it
// there, as CSS's :focus-visible: a widget drawing its own focus ring
// (FocusRing(false)) draws it then. The element paints again as it
// changes, and it tracks it, as Focused does; s.FocusVisible
// styles it.
func (el Element) FocusVisible() bool {
	id := el.node()
	if id == 0 {
		return false
	}
	el.c.e.readFocus(id)
	return el.c.e.focused == id && el.c.e.focusVisible
}

// DimDisabled sets whether the element shows at half its opacity, with
// what is inside it, while Disabled disables it, as it does by default;
// an element disabled by one around it dims with that one. A widget that
// shows being disabled in a look of its own, as a card that keeps the
// reason it is unavailable readable, turns it off and styles itself with
// a Disabled style of its own, its opacity kept:
//
//	ui.Button("Upgrade").Disabled(locked).DimDisabled(false).
//		Style(s.Disabled(s.TextColor(s.Palette.TextMuted)))
func (el Element) DimDisabled(dim bool) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		if e.x(id).undimmed != !dim {
			e.x(id).undimmed = !dim
			e.restyle(id)
		}
	}
	return el
}

// undim returns the style r, which id resolved disabled, with the
// opacity id has while enabled (DimDisabled(false)).
func (e *engine) undim(id nodeID, r uint32, states uint16) uint32 {
	n := e.n(id)
	s := *e.styles.get(r)
	s.Opacity = e.styles.get(e.styles.resolve(n.style, states&^uint16(stateDisabled), e.styles.logical && e.rtlAt(id))).Opacity
	return e.styles.intern(s)
}

// dimsItself reports whether the theme's dimming of what is disabled
// halves id's opacity (dimDisabled): id is disabled itself, and neither
// its Disabled style's opacity, DimDisabled(false) nor its theme
// (DisableAutoDimming) keep it.
func (e *engine) dimsItself(id nodeID) bool {
	n := e.n(id)
	if n.flags&flagDisabled == 0 || n.states()&uint16(stateDisabled) == 0 {
		return false
	}
	if x := e.ext[id]; x != nil && x.undimmed {
		return false
	}
	d := e.styles.get(n.style).Disabled
	return !(d != nil && d.has(sa.UOpacity)) && !e.themeOf(id).DisableAutoDimming
}

// dimDisabled returns the style r, which id resolved disabled itself, at
// the theme's share of its opacity (DisabledOpacity, half by default),
// with what is inside it: the theme's look of what is
// disabled. It is r when id's Disabled style sets an opacity of its own,
// or its theme turns dimming off (DisableAutoDimming).
func (e *engine) dimDisabled(id nodeID, r uint32) uint32 {
	if !e.dimsItself(id) {
		return r
	}
	s := *e.styles.get(r)
	o, ok := s.Opacity.Value()
	if !ok {
		o = 1
	}
	s.Opacity = style.Frac(o * e.themeOf(id).disabledOpacity())
	s.mark(sa.UOpacity)
	return e.styles.intern(s)
}

// FocusRing draws a focus ring around r, a part of the element painting
// or its box, its corners following radius: in the theme's Focus color,
// FocusRingWidth wide and FocusRingOffset outside r, or with the offset
// and the color the element sets (FocusRingOffset, FocusRingColor). A
// widget that turned its own ring off (FocusRing(false)) draws it so
// while FocusVisible. As every focus ring, it does not show while the
// window is not drawn active (Context.WindowActive).
func (p *Painter) FocusRing(r Rect, radius float32) {
	if p.e.inactive {
		return
	}
	p.ringAround(p.id, r, [4]float32{radius, radius, radius, radius})
}

// ringWidth returns how wide focus rings are, in DIPs.
func (e *engine) ringWidth() float32 {
	if w := e.theme.FocusRingWidth; w > 0 {
		return w
	}
	return 2
}

// ringOutset returns how far the outer edge of id's focus ring is
// outside the edge it rings, in DIPs: negative for a ring inside it.
func (e *engine) ringOutset(id nodeID) float32 {
	off := e.theme.FocusRingOffset
	if x := e.ext[id]; x != nil && x.more.ring != nil && x.more.ring.offsetSet {
		off = x.more.ring.offset
	}
	return off + e.ringWidth()
}

// ringReach returns how far id's focus ring reaches past its box, in
// DIPs, which bringing it into view leaves room for.
func (e *engine) ringReach(id nodeID) float32 {
	return max(e.ringOutset(id), 0)
}

// ringAround draws the focus ring of id around r, a part of it or its
// box, with the radii of its corners in DIPs.
func (p *Painter) ringAround(id nodeID, r Rect, radii [4]float32) {
	t := p.e.theme
	c := t.Focus
	if x := p.e.ext[id]; x != nil && x.more.ring != nil && x.more.ring.color.IsSet() {
		c = x.more.ring.color
	}
	w, d := p.e.ringWidth(), p.e.ringOutset(id)
	o := Rect{r.X - d, r.Y - d, r.W + 2*d, r.H + 2*d}
	if o.W <= 0 || o.H <= 0 {
		return
	}
	for i, v := range radii {
		if v > 0 {
			radii[i] = max(v+d, 0)
		}
	}
	p.fillRadii(o, p.pixelRadii(radii), style.Transparent, w, t.Resolve(c))
}

// partRing draws the focus ring of owner around r, the part of it that
// draws it (a check box's box, a switch's track), while owner shows the
// keyboard focus: owner turns its own ring off (FocusRing(false)), and
// the part repaints as owner's FocusVisible changes.
func (p *Painter) partRing(owner nodeID, r Rect, radius float32) {
	if e := p.e; e.focused == owner && e.focusVisible && !e.inactive {
		p.ringAround(owner, r, [4]float32{radius, radius, radius, radius})
	}
}
