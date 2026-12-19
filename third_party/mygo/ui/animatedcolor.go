package ui

import (
	"github.com/egoist/mygo/style"
)

// AnimatedColor is a color that goes to the colors it is given along a
// curve or with a spring, as an Animated number does, mixed as
// transitions mix colors: with premultiplied alpha, so that a color
// fading in from transparent keeps its hue, in sRGB or, with the
// Animation's Oklab, in Oklab. It is for a color a style cannot say, as
// one a Draw paints with; a style's colors animate with its Transition.
//
//	ink := ui.NewAnimatedColor(s.Palette.Text, ui.Animation{Duration: 200 * time.Millisecond})
//	chart := ui.Box().Draw(func(p *ui.Painter, r ui.Rect) { p.Fill(r, ink.Peek(), 4) })
//	ui.Watch(ink.Get, func(_, _ s.Color) { chart.Repaint() })
//	ui.Button("Alert").OnClick(func() { ink.Set(s.Palette.Danger) })
//
// As changing a color moves nothing, it still changes smoothly while the
// desktop asks for less motion; DisableAnimations shows the change at
// once. At rest it is the color it was given, a color of the theme
// following the theme; on the way, its mix is of the colors the theme
// showed as it set off.
type AnimatedColor struct {
	// k goes from 0 to 1 as the color goes from from to to.
	k        *Animated
	from, to style.Color
	oklab    bool
	// colors counts the changes of from and to that k does not tell.
	colors *Signal[uint32]
}

// NewAnimatedColor returns a color at c, at rest, which Set moves to new
// colors as a says. It belongs to the window whose view, handler or
// effect makes it, as an Animated does.
func NewAnimatedColor(c style.Color, a Animation) *AnimatedColor {
	a.NonMotion = true
	return &AnimatedColor{k: NewAnimated(1, a), from: c, to: c, oklab: a.Oklab, colors: NewSignal(uint32(0))}
}

// AnimateColorTo returns a color that follows target as a says, as
// AnimateTo does for a number: it starts at target's color and heads for
// each new one.
func AnimateColorTo(target func() style.Color, a Animation) *AnimatedColor {
	x := NewAnimatedColor(Untrack(target), a)
	Watch(target, func(c, _ style.Color) { x.Animate(c, a) })
	return x
}

// Get returns the color as it is in this frame, and subscribes what is
// being bound or computed, which then follows it as it changes.
func (x *AnimatedColor) Get() style.Color {
	x.colors.Get()
	return x.at(x.k.Get())
}

// Peek returns the color without subscribing.
func (x *AnimatedColor) Peek() style.Color { return x.at(x.k.Peek()) }

// Target returns the color it is headed for.
func (x *AnimatedColor) Target() style.Color { return x.to }

// Settled reports whether the color rests at its target, and subscribes
// what reads it.
func (x *AnimatedColor) Settled() bool { return x.k.Settled() }

// Set heads the color for target with its Animation.
func (x *AnimatedColor) Set(target style.Color) { x.Animate(target, x.k.a) }

// Animate heads the color for target as a says, from the color it
// shows.
func (x *AnimatedColor) Animate(target style.Color, a Animation) {
	if target == x.to {
		return
	}
	checkAnimation(a)
	e := x.k.e
	if e.instant {
		x.Jump(target)
		return
	}
	x.from = e.theme.Resolve(x.Peek())
	x.to, x.oklab = target, a.Oklab
	a.NonMotion = true
	x.k.settle(0, e.time())
	x.k.Animate(1, a)
	x.colors.Set(x.colors.Peek() + 1)
}

// Jump sets the color at once.
func (x *AnimatedColor) Jump(c style.Color) {
	x.from, x.to = c, c
	x.k.settle(1, x.k.e.time())
	x.colors.Set(x.colors.Peek() + 1)
}

// Stop stops the color where it is.
func (x *AnimatedColor) Stop() { x.Jump(x.Peek()) }

// at returns the color k of the way from from to to.
func (x *AnimatedColor) at(k float32) style.Color {
	if k >= 1 || x.from == x.to {
		return x.to
	}
	th := x.k.e.theme
	return mixColors(th.Resolve(x.from), th.Resolve(x.to), max(k, 0), x.oklab)
}

// mixColors returns the color k of the way from a to b, as a transition
// mixes them: premultiplied, in Oklab with oklab.
func mixColors(a, b style.Color, k float32, oklab bool) style.Color {
	var va, vb [4]float64
	premultiplied(a, va[:], oklab)
	premultiplied(b, vb[:], oklab)
	for i := range va {
		va[i] += (vb[i] - va[i]) * float64(k)
	}
	return colorOf(va[:], oklab)
}

// premultiplied puts the channels of c, premultiplied, from 0 to 1, into
// out, in Oklab with oklab, as a transition's track holds them.
func premultiplied(c style.Color, out []float64, oklab bool) {
	if !c.IsSet() {
		out[0], out[1], out[2], out[3] = 0, 0, 0, 0
		return
	}
	a := float64(c.A) / 255
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	if oklab {
		r, g, b = toOklab(r, g, b)
	}
	out[0], out[1], out[2], out[3] = r*a, g*a, b*a, a
}
