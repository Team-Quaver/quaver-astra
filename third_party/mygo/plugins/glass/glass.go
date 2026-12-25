// Package glass draws Liquid Glass in native UI, as macOS 26 and later
// draw it (AppKit's NSGlassEffectView), on every platform: what the
// elements under it painted shows through, blurred, bent near its edges as
// through the rim of a lens, and lit along its hairline rim.
// MyGo's renderers draw it with shaders of this package, on the GPU or the
// CPU, so it looks the same everywhere.
//
//	ui.Row().Style(s.Padding(8, 16), s.Radius(22)).Material(glass.Glass{})
//
// ScrollEdge is macOS's scroll edge effect, which content scrolling under
// a bar fades or frosts under, and Blur blurs what is under an element
// without the glass, evenly or fading along a gradient.
package glass

//go:generate go run ./internal/gen

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Glass is Liquid Glass, a ui.Material: Element.Material fills an element
// with it, in place of a background, shaped by its Radius. What was
// painted under the element shows through it, as content that scrolls
// under a bar placed over it with Position Absolute, and other glass.
type Glass struct {
	// Style is the glass's material.
	Style Style
	// Tint colors the glass, by its alpha, as for a prominent button: an
	// opaque tint lets a little of the glass show, as AppKit's does.
	// Updating Tint on an interactive pane keeps its press and hover
	// animations in progress while Native and Interactive stay the same.
	Tint style.Color
	// Interactive makes the glass grow a little while the element, or
	// what is inside it, is pressed, and light its rim while the pointer
	// is over it, as AppKit's interactive glass does. A finger or pen
	// press also lights the glass at the press point, as UIKit's
	// interactive glass does. A press reaches an element that takes it,
	// as one with OnClick.
	Interactive bool
	// Native asks for the system's glass where the window has it (macOS
	// 26 and later), drawn under the content (Element.NativeGlass, which
	// paints the element with Draw): it samples what is under the
	// window's surface, as a ui.WebView's page, not the elements the frame
	// painted. Elsewhere the shader draws it.
	Native bool
	// Clarity, from 0 to 1, makes panes as large as sidebars clearer,
	// the content under them reading through: 0, the default, is
	// macOS's material, as frosty as a control's; 0.5 blurs half as much
	// and lightens (or darkens) less; 1 is nearly clear. Panes up to 100
	// DIPs keep their material whatever it is; it takes full effect from
	// 200. On Clear glass, which barely tones already, it only lights the
	// rim and curves the bezel.
	Clarity float32
	// hover follows the pointer over an interactive glass, from 0 to 1.
	hover float32
}

// AttachMaterial gives an interactive glass the state it animates for
// el, and asks for the system's glass for a Native one: Element.Material
// calls it.
func (g Glass) AttachMaterial(el ui.Element) ui.Material {
	g.attachNative(el)
	if !g.Interactive {
		return g
	}
	return &interactive{Glass: g}
}

func (g Glass) attachNative(el ui.Element) {
	if g.Native {
		style := 0
		if g.Style == Clear {
			style = 1
		}
		el.NativeGlass(ui.NativeGlassSpec{Style: style, Tint: g.Tint})
	}
}

// Style is the material of Glass.
type Style uint8

const (
	// Regular frosts what shows through and lightens it, or darkens it in
	// dark mode, so that what is on the glass reads over anything: for
	// bars, buttons and panels. Larger panes are frostier.
	Regular Style = iota
	// Clear barely blurs nor tones what shows through, for glass over
	// photos and video, where what is on it brings its own contrast.
	Clear
)

// PaintMaterial paints the glass over box, rounded by radii.
func (g Glass) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	if g.Native && p.NativeGlassSupported() {
		// The system's glass, under the surface, shows through the hole
		// the element paints (Element.NativeGlass).
		return
	}
	paint(p, box, radii, g)
}

// interactive is an interactive glass on its element: how far it has
// grown, from 0 to 1, and how far the pointer hovers it, each going to
// where the element's states put it within 150 and 120 ms, as AppKit's
// does. A finger or pen press lights the glass at the press point, as
// UIKit's _UIFlexInteraction does, and fades and spreads after release.
type interactive struct {
	Glass
	grow, hover tween
	glow        spring
	spread      spring
	// pressAt is the pointer's location in the element's layout box when the
	// press began, in DIPs. It stays there while the pointer moves.
	pressAt ui.Point
	// touchDown is whether a finger or pen is pressing the glass.
	touchDown bool
}

// UpdateMaterial keeps this element's press and hover tweens while
// updating its appearance. A change of renderer starts a new attachment.
func (g *interactive) UpdateMaterial(el ui.Element, next ui.Material) bool {
	var glass Glass
	switch v := next.(type) {
	case Glass:
		glass = v
	case *Glass:
		if v == nil {
			return false
		}
		glass = *v
	default:
		return false
	}
	if !glass.Interactive || glass.Native != g.Native {
		return false
	}
	glass.attachNative(el)
	g.Glass = glass
	return true
}

// PaintMaterial paints the glass grown by how far it is pressed: as
// macOS 27's, measured from NSGlassEffectView, by about 1.1 DIPs left and
// right and 0.45 DIPs above and below, whatever its size. AppKit stretches
// the content too, a pixel or so, which the children here are not. Finger
// and pen presses also light the glass at the press point, as UIKit's
// interactive glass does; mouse presses grow the glass without a light.
func (g *interactive) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	press, hover := float32(0), float32(0)
	if p.Pressed() {
		press = 1
	}
	if p.Hovered() {
		hover = 1
	}
	at, hasAt := p.PressedAt()
	by := p.PressedBy()
	touch := hasAt && (by == ui.PointerTouch || by == ui.PointerPen)
	now, jump := p.Now(), p.Preferences().ReduceMotion
	if touch && !g.touchDown {
		// Each press lights its own point, unspread, as UIKit places a
		// new glow under the finger; the glow fades in from where it is.
		g.pressAt = at
		if !g.glow.set {
			g.glow.init(0, now)
		}
		g.spread.init(0, now)
	}
	g.touchDown = touch
	grow := g.grow.at(press, 150*time.Millisecond, now, jump)
	lit := g.hover.at(hover, 120*time.Millisecond, now, jump)

	glow := float32(0)
	switch {
	case p.Preferences().ReduceTransparency:
		g.glow, g.spread = spring{}, spring{}
	case g.touchDown:
		glow = g.glow.at(1, 0.1, now, jump)
		g.spread.at(0, 0.1, now, jump)
	case g.glow.set:
		glow = g.glow.at(0, 0.5, now, jump)
		g.spread.at(1, 0.5, now, jump)
	}
	if g.grow.moving() || g.hover.moving() || g.glow.moving || g.spread.moving {
		p.RepaintNext()
	}

	short := min(box.W, box.H)
	dx, dy := 1.1*grow, 0.45*grow
	box = ui.Rect{X: box.X - dx, Y: box.Y - dy, W: box.W + 2*dx, H: box.H + 2*dy}
	for i := range radii {
		if radii[i] > 0 {
			radii[i] += dy
		}
	}
	gl := g.Glass
	gl.hover = lit
	paint(p, box, radii, gl)
	if glow > .002 {
		// UIKit's big glow lifts the whole of a small glass a little.
		if big := bigGlowOpacity(short); big > 0 {
			p.FillRadii(box, radii, style.RGBA(255, 255, 255, 0.05*big*glow))
		}
		alpha := pressLightAlpha(short, p.Theme().Dark) * glow
		// The press point was measured in the element's layout box; the
		// interactive material paints the slightly grown box around it.
		cx := min(max((g.pressAt.X+dx)/max(box.W, 1), .0001), .9999)
		cy := min(max((g.pressAt.Y+dy)/max(box.H, 1), .0001), .9999)
		r := pressLightRadius(short, g.spread.x)
		p.FillRadialGradientRadii(box, ui.RadialGradient{
			Center: ui.Point{X: cx, Y: cy},
			Radius: r,
			Stops: []ui.GradientStop{
				{Color: style.RGBA(255, 255, 255, alpha), At: 0},
				{Color: style.RGBA(255, 255, 255, alpha*.80), At: .25},
				{Color: style.RGBA(255, 255, 255, alpha*.50), At: .5},
				{Color: style.RGBA(255, 255, 255, alpha*.20), At: .75},
				{Color: style.Transparent, At: 1},
			},
		}, radii)
	}
}

// pressLightAlpha is the peak opacity of UIKit's touch press light: its
// white dodge is 0.75 in dark mode and 0.40 in light, scaled by the same
// size rule as the glow: 0.3 at a 44-point short side, falling linearly to
// 0.2 at 160 points. It returns 0 for an empty box.
func pressLightAlpha(short float32, dark bool) float32 {
	if short <= 0 {
		return 0
	}
	t := min(max((short-44)/116, 0), 1)
	opacity := 0.3 - 0.1*t
	if dark {
		return 0.75 * opacity
	}
	return 0.40 * opacity
}

// bigGlowOpacity is the opacity of UIKit's big glow, which lifts the
// whole glass by 0.05 while a finger presses it: 1 at a 44-point short
// side, falling linearly to 0 at 160 points, so large glass has none.
func bigGlowOpacity(short float32) float32 {
	if short <= 0 {
		return 0
	}
	return 1 - min(max((short-44)/116, 0), 1)
}

// pressLightRadius is the reach of UIKit's touch press light in DIPs.
// UIKit draws a disc min(1.5 × the short side, 160) across, centered on
// the press and blurred by half that (a shadow radius), so it reaches
// about its diameter from the press point, half lit at its edge; the
// gradient's stops follow that blurred disc. It spreads to four times
// that while fading after release.
func pressLightRadius(short, spread float32) float32 {
	if short <= 0 {
		return 0
	}
	r := min(1.5*short, 160)
	return r * (1 + 3*spread)
}

// spring is a unit-mass critically damped spring moving a value to its
// target. response is the period of the corresponding undamped spring, so
// a shorter response rises or falls faster.
type spring struct {
	x, v, target, omega float32
	last                time.Time
	set, moving         bool
}

func abs32(v float32) float32 { return max(v, -v) }

func (s *spring) init(x float32, now time.Time) {
	s.x, s.v, s.target, s.omega = x, 0, x, 0
	s.last, s.set, s.moving = now, true, false
}

// at advances s to now, retargeting it to target with the given response
// and returning its value. jump moves it straight to the target.
func (s *spring) at(target, response float32, now time.Time, jump bool) float32 {
	w := float32(2 * math.Pi / response)
	if !s.set || jump {
		s.x, s.v, s.target, s.omega = target, 0, target, w
		s.last, s.set, s.moving = now, true, false
		return target
	}
	dt := max(float32(now.Sub(s.last).Seconds()), 0)
	s.last = now
	if target != s.target {
		// Advance under the old target first, so an idle gap does not
		// become time spent moving toward the new one.
		s.advance(dt)
		s.target, s.omega = target, w
		dt = 0
	} else {
		s.omega = w
	}
	s.advance(dt)
	if abs32(s.x-target) < .002 && abs32(s.v) < .02 {
		s.x, s.v, s.moving = target, 0, false
	} else {
		s.moving = true
	}
	return s.x
}

func (s *spring) advance(dt float32) {
	if dt <= 0 {
		return
	}
	y := s.x - s.target
	b := s.v + s.omega*y
	e := float32(math.Exp(-float64(s.omega * dt)))
	s.x = s.target + (y+b*dt)*e
	s.v = (b - s.omega*(y+b*dt)) * e
}

// tween is a value going to its target along ui.EaseOut, from where it
// was as the target changed.
type tween struct {
	from, to, v float32
	start       time.Time
	set         bool
}

// at returns the value at now, going to target within d, or at once with
// jump.
func (t *tween) at(target float32, d time.Duration, now time.Time, jump bool) float32 {
	if !t.set || jump {
		t.from, t.to, t.v, t.start, t.set = target, target, target, now, true
		return target
	}
	if target != t.to {
		t.from, t.to, t.start = t.v, target, now
	}
	k := float32(1)
	if d > 0 {
		k = min(max(float32(now.Sub(t.start))/float32(d), 0), 1)
	}
	t.v = t.from + (t.to-t.from)*ui.EaseOut(k)
	if k >= 1 {
		t.from, t.v = t.to, t.to
	}
	return t.v
}

// moving reports whether the value is on its way.
func (t *tween) moving() bool { return t.v != t.to }

// String describes the glass, as the inspector shows it.
func (g Glass) String() string {
	s := "glass"
	if g.Style == Clear {
		s += " clear"
	}
	if g.Tint.A > 0 {
		s += fmt.Sprintf(" tint(#%02x%02x%02x%02x)", g.Tint.R, g.Tint.G, g.Tint.B, g.Tint.A)
	}
	if g.Native {
		s += " native"
	}
	if g.Interactive {
		s += " interactive"
	}
	if g.Clarity > 0 {
		s += fmt.Sprintf(" clarity(%g)", g.Clarity)
	}
	return s
}

// Paint paints a pane of glass shaped as r rounded by radius, in a
// drawing (Element.Draw), over what the painter painted before it.
func Paint(p *ui.Painter, r ui.Rect, radius float32, g Glass) {
	paint(p, r, [4]float32{radius, radius, radius, radius}, g)
}

// paint paints a pane of glass over box, rounded by radii.
//
// Its material follows macOS 27's, measured from NSGlassEffectView: the
// regular one maps black to 54% and white to 100% in light mode, and to
// 15% and 51% in dark mode, the clear one adds an eighth; larger panes
// blur more, up to 10 DIPs; the bezel curves the last 36 DIPs of the
// pane, at most half of it, and bends what shows through by up to 1.6
// times that, mirroring what is inside it, as AppKit's do; light comes
// from above and below, along a rim a pixel wide, and the pane casts no
// shadow, as NSGlassEffectView's and the glass bezel's do not. Panes
// large as sidebars and inspectors are clearer by the glass's Clarity
// (paneMaterial).
func paint(p *ui.Painter, box ui.Rect, radii [4]float32, g Glass) {
	if box.W <= 0 || box.H <= 0 {
		return
	}
	if p.Preferences().ReduceTransparency {
		paintOpaque(p, box, radii, g)
		return
	}
	mat := paneMaterial(min(box.W, box.H), p.Scale(), g.Clarity, g.Style == Clear, p.Theme().Dark)
	if p.Preferences().HighContrast {
		mat.rim = min(mat.rim+0.15, 1)
		mat.rimWidth = max(mat.rimWidth, 1.5)
	}
	if g.hover > 0 {
		// As the pointer enters an interactive glass, its rim lights and
		// its surface lifts a little.
		mat.rim = min(mat.rim+0.18*g.hover, 1)
		mat.low = min(mat.low+0.02*g.hover, 1)
		mat.high = min(mat.high+0.02*g.hover, 1)
	}
	if g.Tint.A > 0 {
		mat.tint, mat.wideTint = p.EffectColor(g.Tint)
		a := 0.88 * (1 + 0.1*g.hover)
		mat.tint[3] = min(mat.tint[3]*a, 1)
		mat.wideTint[3] = min(mat.wideTint[3]*a, 1)
	}
	p.Effect(Effect, box, radii, mat.blur, mat.params())
}

// paintOpaque paints g as the opaque surface that the desktop asks for
// with Reduce Transparency: the theme's surface, or its background for
// clear glass, tinted as g is, without blur, refraction or a rim.
func paintOpaque(p *ui.Painter, box ui.Rect, radii [4]float32, g Glass) {
	t := p.Theme()
	c := t.Surface
	if g.Style == Clear {
		c = t.Background
	}
	if g.Tint.A > 0 {
		c = c.Mix(g.Tint, float32(g.Tint.A)/255*0.88)
	}
	p.FillRadii(box, radii, c)
	if p.Preferences().HighContrast {
		p.Border(box, t.Border, 1, max(radii[0], radii[1], radii[2], radii[3]))
	}
}

// paneMaterial is the material of a pane whose shorter side is m DIPs,
// at scale s, of clarity k from 0 to 1, clear or regular, in dark mode or
// light. Panes up to 100 DIPs, as controls, keep the measured material;
// from 200, as sidebars and inspectors, theirs is clarity's; between, it
// eases from one to the other. Clarity goes in two straight steps, each
// half of it, from the measured material (frost) to a clearer one (mid),
// the content under the pane reading through, and on to one nearly clear
// (clear): see paneTone.
func paneMaterial(m, s, k float32, clear, dark bool) material {
	f := min(max((m-100)/100, 0), 1)
	f = f * f * (3 - 2*f) // smoothstep
	k = min(max(k, 0), 1)
	if k != k { // NaN
		k = 0
	}
	at := func(v paneTone) float32 { return v.frost + (v.at(k)-v.frost)*f }
	bezel := min(at(paneBezel), m/2)
	mat := material{
		bezel:      bezel * s,
		refraction: 1.6 * bezel * s,
		rim:        at(paneRim),
		rimWidth:   1,
		light:      math.Pi / 2,
	}
	switch {
	case clear:
		mat.blur = s
		mat.low, mat.high, mat.curve, mat.saturation = 0.125, 1.082, 1, 1
	case dark:
		mat.blur = min(max(m*0.035, 1), at(paneBlur)) * s
		mat.low, mat.high, mat.curve, mat.saturation = at(paneDarkLow), at(paneDarkHigh), 2, 2.2
	default:
		mat.blur = min(max(m*0.035, 1), at(paneBlur)) * s
		mat.low, mat.high, mat.curve, mat.saturation = at(paneLightLow), 1, 1.2, 1
	}
	return mat
}

// paneTone is a parameter of a large pane's material at clarity 0
// (frost, the measured material's), 0.5 (mid) and 1 (clear).
type paneTone struct{ frost, mid, clear float32 }

// at is the parameter at clarity k, from 0 to 1.
func (v paneTone) at(k float32) float32 {
	if k <= 0.5 {
		return v.frost + (v.mid-v.frost)*k*2
	}
	return v.mid + (v.clear-v.mid)*(k-0.5)*2
}

var (
	// paneBlur is the most the pane blurs, in DIPs.
	paneBlur = paneTone{10, 5, 2}
	// paneLightLow is what black maps to in light mode, white to 1.
	paneLightLow = paneTone{0.541, 0.35, 0.2}
	// paneDarkLow and paneDarkHigh are what black and white map to in
	// dark mode.
	paneDarkLow  = paneTone{0.15, 0.15, 0.1}
	paneDarkHigh = paneTone{0.51, 0.6, 0.85}
	// paneRim is how bright the rim is lit.
	paneRim = paneTone{0.35, 0.5, 0.5}
	// paneBezel is how wide the bezel curves, in DIPs.
	paneBezel = paneTone{36, 48, 48}
)
