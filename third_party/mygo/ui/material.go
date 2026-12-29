package ui

import (
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// Preferences are the desktop's settings that controls and materials
// follow: macOS's Reduce Motion, Reduce Transparency and Increase
// Contrast, and their kin elsewhere. A window reads them from the system,
// and paints again as they change; a Tester and a Recorder take them.
type Preferences struct {
	// ReduceMotion asks for less motion: transitions jump to their ends.
	ReduceMotion bool
	// ReduceTransparency asks for opaque surfaces in place of
	// translucent ones, as glass.
	ReduceTransparency bool
	// HighContrast asks for more contrast: the default themes then draw
	// borders and secondary text stronger, and the focus ring opaque.
	HighContrast bool
	// AlwaysShowScrollbars reports that the desktop prefers scroll bars to
	// stay visible rather than hide until scrolling: macOS's "Show scroll
	// bars: Always" (or an external mouse under "Automatically based on
	// mouse or trackpad"), Windows's "Always show scrollbars", and Linux's
	// gtk-overlay-scrolling or GNOME's overlay-scrolling turned off.
	AlwaysShowScrollbars bool
	// Accent is the accent color the user chose, which the default themes
	// take (Theme.WithAccent); unset where the desktop has none.
	Accent style.Color
	// TextScale is how many times larger than usual text should be, as
	// Windows's and GNOME's text size settings say, 1 for usual: the
	// default themes' FontSize is that much larger.
	TextScale float32
	// Pointer is how accurately the primary pointing device points, and
	// AnyPointer the most accurate of all, as Media Queries 4's pointer
	// and any-pointer: PointerFine for a mouse, a touchpad or a pen,
	// PointerCoarse for a touch screen alone. A touch-first layout, with
	// larger targets, reads Pointer.
	Pointer, AnyPointer PointerAccuracy
	// NoHover tells that the primary pointing device cannot hover, as a
	// finger on a touch screen, and NoAnyHover that none can: Media
	// Queries 4's hover: none and any-hover: none. Tooltips and what shows
	// on hover alone want a pointer that hovers.
	NoHover, NoAnyHover bool
}

// PointerAccuracy is how accurately a pointing device points.
type PointerAccuracy uint8

const (
	// PointerFine is a mouse's, a touchpad's or a pen's: the default.
	PointerFine PointerAccuracy = iota
	// PointerCoarse is a finger's on a touch screen, which wants larger
	// targets.
	PointerCoarse
	// PointerNone is that of no pointing device, as a keyboard alone.
	PointerNone
)

// Hover reports whether the primary pointing device can hover, as Media
// Queries 4's hover: hover.
func (p Preferences) Hover() bool { return !p.NoHover }

// AnyHover reports whether any pointing device can hover, as Media
// Queries 4's any-hover: hover.
func (p Preferences) AnyHover() bool { return !p.NoAnyHover }

// Preferences returns the desktop's settings the window follows, as they
// are now: a binding, memo or effect reading them runs again when they
// change, and a material reads them as it paints (Painter.Preferences),
// which a change of them repaints. The default themes follow them
// (Theme.WithPreferences); a theme of the app's can too:
//
//	c.SetTheme(myTheme.WithPreferences(c.Preferences()))
func (c *Context) Preferences() Preferences {
	readWindowValue(&c.e.prefsSig)
	return c.e.preferences()
}

// Preferences returns the desktop's settings, as Context.Preferences
// does: a material that reduces its translucency or strengthens its
// contrast reads them here.
func (p *Painter) Preferences() Preferences { return p.e.preferences() }

func (e *engine) preferences() Preferences {
	pr := e.prefs
	pr.ReduceMotion = e.reduceMotion
	return pr
}

// MotionSetting is how much a window moves, as an app's own setting of
// it asks (Context.SetMotion).
type MotionSetting uint8

const (
	// MotionSystem moves as the desktop asks: less where it asks for less
	// motion (Preferences.ReduceMotion).
	MotionSystem MotionSetting = iota
	// MotionReduced moves less, as where the desktop asks for less motion.
	MotionReduced
	// MotionFull moves fully, even where the desktop asks for less motion.
	MotionFull
)

// SetMotion sets how much the window moves, as an app's own setting of
// it asks: as the desktop asks (MotionSystem, as by default), less
// (MotionReduced) or fully (MotionFull). Preferences().ReduceMotion then
// tells what the window does, and every animation that follows it, as
// transitions, scrolls, lists' moves, routers and Markdown's reveal, does
// as it says. It lasts until set again; the desktop's own setting still
// shows while it is MotionSystem.
//
//	ui.Current().SetMotion(app.settings.Motion) // a "Reduce motion: System, On, Off" choice
func (c *Context) SetMotion(m MotionSetting) {
	e := c.e
	if e.motionSetting == m {
		return
	}
	e.motionSetting = m
	pr := e.preferences()
	pr.ReduceMotion = e.desktopReduce
	e.setPreferences(pr)
}

// reduce returns whether the window moves less, the desktop asking for it
// or not.
func (m MotionSetting) reduce(desktop bool) bool {
	switch m {
	case MotionReduced:
		return true
	case MotionFull:
		return false
	}
	return desktop
}

// setPreferences follows the desktop's settings: what they change of the
// window's looks paints again.
func (e *engine) setPreferences(pr Preferences) {
	e.desktopReduce = pr.ReduceMotion
	pr.ReduceMotion = e.motionSetting.reduce(pr.ReduceMotion)
	if pr == e.preferences() {
		return
	}
	motion := e.reduceMotion != pr.ReduceMotion
	e.reduceMotion = pr.ReduceMotion
	pr.ReduceMotion = false
	// A drawing reads ReduceMotion as it paints (Painter.ReduceMotion), so
	// a change of it alone paints again too, as any change did in 0.x.
	if motion {
		e.markAll(dirtyPaint)
	}
	if pr != e.prefs {
		e.prefs = pr
		if pr.AlwaysShowScrollbars && len(e.barFlashes) > 0 {
			e.clearBarFlash(0)
		}
		e.markAll(dirtyPaint)
		e.systemTheme()
	}
	if motion && e.reduceChanged != nil {
		e.reduceChanged()
	}
	if motion && !e.reduceMotion && e.loops != nil {
		// What rested while it asked for less motion and plays for ever
		// plays again.
		e.loops.moveAgain()
	}
	e.changed(e.prefsSig)
}

// SetPreferences sets the desktop's settings the window follows, as a
// change of the system's does: the default themes follow them, and the
// next frame paints with them.
func (t *Tester) SetPreferences(pr Preferences) {
	e := t.e
	e.setPreferences(pr)
	switch {
	case e.systemDarkSet:
		t.SetDark(e.systemDark)
	case e.themeSet:
		// The view shows its own theme, and nothing recorded the
		// system's appearance, which the view's theme does not say.
		t.Frame()
	default:
		t.SetDark(e.theme.Dark)
	}
}

// Material is what Element.Material fills an element with in place of a
// background: a look a package paints, as the glass plugin's Liquid Glass
// (github.com/egoist/mygo/plugins/glass), commonly with Painter.Effect,
// over what the elements under it painted.
//
// A material that keeps state for each element it fills, as glass that
// grows while pressed, has a method AttachMaterial(el Element) Material,
// which Element.Material calls, painting the material it returns.
// To keep that state when the parameters change, the attached material
// may implement UpdateMaterial(el Element, next Material) bool. Return
// true after applying next in place, or false to attach next as usual.
// The element marks its contents for painting on either path. Clearing
// the material with Material(nil) discards the attached instance.
type Material interface {
	// PaintMaterial paints the material over box, rounded by radii (from
	// the top-left corner clockwise), in DIPs, under the element's border
	// and children.
	PaintMaterial(p *Painter, box Rect, radii [4]float32)
}

// materialAttacher is a Material with state for each element.
type materialAttacher interface {
	AttachMaterial(el Element) Material
}

// materialUpdater updates an attached material without losing its state.
type materialUpdater interface {
	UpdateMaterial(el Element, next Material) bool
}

// Material fills the element with m in place of a background, shaped by
// its Radius; nil paints its Background again:
//
//	ui.Row().Style(bar).Material(glass.Glass{})
//
// What the element and its children read of it paints, and lays out
// nothing.
func (el Element) Material(m Material) Element {
	if id := el.node(); id != 0 {
		el.c.e.setMaterial(id, el.attach(m))
	}
	return el
}

// MaterialFunc fills the element with the material fn returns, as
// Material does, and again whenever what fn read changes, as a glass's
// tint following a signal: a change paints the element alone. The
// materials fn returns are compared with ==: their types must be
// comparable, as glass's are.
func (el Element) MaterialFunc(fn func() Material) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		reactive.Bind(fn, func(m Material) {
			if el.node() != 0 {
				e.setMaterial(id, el.attach(m))
			}
		})
	}
	return el
}

func (el Element) attach(m Material) Material {
	if x := el.c.e.ext[el.id]; x != nil && m != nil {
		if u, ok := x.more.material.(materialUpdater); ok && u.UpdateMaterial(el, m) {
			return x.more.material
		}
	}
	if a, ok := m.(materialAttacher); ok {
		return a.AttachMaterial(el)
	}
	return m
}

func (e *engine) setMaterial(id nodeID, m Material) {
	if e.n(id).flags&flagRemoved != 0 {
		return
	}
	x := e.ext[id]
	if x == nil && m == nil {
		return
	}
	e.x(id).moreOf().material = m
	e.mark(id, dirtyPaint)
}

// Hovered reports whether the pointer is over the element being painted,
// or over what is inside it; Pressed whether it, or what is inside it, is
// pressed. An element that read either paints again as it changes.
func (p *Painter) Hovered() bool {
	if !p.reads() {
		return false
	}
	// The pointer's moves find it, as an element with OnHover.
	n := p.e.n(p.id)
	if n.flags&flagHovers == 0 {
		n.flags |= flagHovers
		p.e.hitDirty = true
	}
	return n.state&stateHover != 0
}

// Pressed: see Hovered.
func (p *Painter) Pressed() bool {
	if !p.reads() {
		return false
	}
	return p.e.pressed != 0 && p.e.within(p.e.pressed, p.id)
}

// PressedAt reports whether the element, or something inside it, is pressed,
// and where the pointer pressed it in DIPs from the element's top-left
// corner. It remains fixed while the pointer moves. The press reaches
// materials on ancestors of the element that took it.
func (p *Painter) PressedAt() (Point, bool) {
	if !p.reads() || p.e.pressed == 0 || !p.e.within(p.e.pressed, p.id) {
		return Point{}, false
	}
	r := p.e.absRect(p.id)
	at := p.e.unpose(p.id, p.e.pressAt)
	return Point{X: at.X - r.X, Y: at.Y - r.Y}, true
}

// PressedBy reports the kind of pointer pressing the element, or what is
// inside it: PointerTouch for a finger, PointerPen for a pen, and
// PointerMouse for a mouse or touchpad. Without a press it reports
// PointerMouse. An element that reads it paints again as the press changes.
func (p *Painter) PressedBy() PointerType {
	if !p.reads() || p.e.pressed == 0 || !p.e.within(p.e.pressed, p.id) {
		return PointerMouse
	}
	return p.e.pressBy
}

// Disabled reports whether the element being painted, or an element it
// is inside, is disabled: a widget that keeps its opacity
// (Element.DimDisabled(false)) draws its disabled look while it does. An
// element that read it paints again as it changes.
func (p *Painter) Disabled() bool {
	if !p.reads() {
		return false
	}
	p.e.readsDisabled = true
	return p.e.disabledIn(p.id, 0)
}

// disabledRead paints again the elements in id that read Disabled, as
// id's Disabled changed.
func (e *engine) disabledRead(id nodeID) {
	if !e.readsDisabled {
		return
	}
	for c := e.n(id).first; c != 0; c = e.n(c).next {
		if x := e.ext[c]; x != nil && x.paintStates {
			e.mark(c, dirtyPaint)
		}
		e.disabledRead(c)
	}
}

// reads notes that the element being painted reads its states.
func (p *Painter) reads() bool {
	if p.id == 0 || p.copying {
		return p.id != 0
	}
	p.e.x(p.id).paintStates = true
	return true
}

// statesRead paints again the elements that read the pointer's states as
// id's change: id and, for a press, those it is inside.
func (e *engine) statesRead(id nodeID, states uint8) {
	for a := id; a != 0; a = e.n(a).parent {
		if x := e.ext[a]; x != nil && x.paintStates {
			e.mark(a, dirtyPaint)
		}
		if states&statePressed == 0 {
			return
		}
	}
}

// RepaintNext paints the element being painted again in the next frame,
// which it asks for: a drawing that animates calls it until it comes to
// rest.
func (p *Painter) RepaintNext() {
	if p.id == 0 || p.copying {
		return
	}
	e := p.e
	e.again = append(e.again, movingRef{p.id, e.n(p.id).gen})
}

// repaintAgain marks what painted asking for the next frame
// (RepaintNext).
func (e *engine) repaintAgain() {
	again := e.again
	e.again = e.againBuf[:0]
	for _, r := range again {
		if e.alive(r.id, r.gen) {
			e.mark(r.id, dirtyRedraw)
		}
	}
	e.againBuf = again[:0]
}

// Effect paints the rectangle r rounded by radii, in DIPs, with an effect:
// shaders the renderers draw it with (see scene.Effect), which only this
// module's packages define, as the official plugins do. params are the
// effect's own, in device pixels (Scale), and blur the standard deviation
// of the blur of its backdrop, in device pixels, for an effect reading
// one. What it reads of the backdrop is what painted under it in the
// frame: the renderers draw it again where that changes.
func (p *Painter) Effect(fx *scene.Effect, r Rect, radii [4]float32, blur float32, params [5][4]float32) {
	if fx == nil || r.W <= 0 || r.H <= 0 {
		return
	}
	enableEffects() // the copy of effects into frames reusing them
	s := p.scale
	p.add(scene.Op{Kind: scene.OpEffect, Rect: p.snap(r), Radii: [4]float32{radii[0] * s, radii[1] * s, radii[2] * s, radii[3] * s},
		Continuous: continuousCorners, Start: int32(len(p.s.Effects))})
	p.s.Effects = append(p.s.Effects, scene.EffectOp{Effect: fx, Blur: blur, Params: params})
}

// FillRadii paints r in c, each corner rounded by its radius, from the
// top-left clockwise.
func (p *Painter) FillRadii(r Rect, radii [4]float32, c style.Color) {
	p.fillRadii(r, p.pixelRadii(radii), p.e.theme.Resolve(c), 0, style.Color{})
}
