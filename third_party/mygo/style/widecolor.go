package style

import (
	"math"
	"sync"

	"github.com/egoist/mygo/internal/gamut"
	"github.com/egoist/mygo/internal/widecolor"
)

// wideMix is mixWide once a color outside the sRGB gamut was made, nil
// before: Mix mixes wide colors through it, so that apps that make none
// do not link mixing them (see internal/widecolor). Only fromWide makes
// them, and sets it, before any of them is returned: Mix reads it only
// with one in hand.
var (
	wideMix  func(c, o Color, t float32) Color
	wideOnce sync.Once
)

// enableWide links mixing and painting wide colors, at the first.
func enableWide() {
	wideMix = mixWide
	widecolor.Made()
}

// Oklch returns the color of CSS's oklch(l c h): lightness l from 0 to 1,
// chroma c (about 0 to 0.4) and hue h in degrees. Use Alpha for oklch(l c
// h / a).
//
// A color Display P3 cannot show loses chroma, keeping its lightness and
// hue, as CSS does; a negative chroma is 0. A color outside the sRGB
// gamut is shown as it is by a window that draws a wide gamut (a Mac's
// whose screen shows Display P3), and as the nearest sRGB color, which R,
// G and B hold, by every other.
func Oklch(l, c, h float32) Color {
	r, g, b := gamut.Map(gamut.DisplayP3, float64(l), float64(c), float64(h))
	r, g, b = gamut.LinearP3ToSRGB(r, g, b)
	return fromWide(float32(gamut.Encode(r)), float32(gamut.Encode(g)), float32(gamut.Encode(b)))
}

// P3 returns the opaque color of CSS's color(display-p3 r g b): red,
// green and blue from 0 to 1 in the Display P3 color space, which holds
// more saturated colors than sRGB. It shows as Oklch's colors do, as the
// nearest sRGB color where the window draws no wide gamut.
func P3(r, g, b float32) Color {
	c := func(v float32) float64 { return gamut.Decode(float64(max(0, min(v, 1)))) }
	lr, lg, lb := gamut.LinearP3ToSRGB(c(r), c(g), c(b))
	return fromWide(float32(gamut.Encode(lr)), float32(gamut.Encode(lg)), float32(gamut.Encode(lb)))
}

// wideRGB is the red, green and blue of a color outside the sRGB gamut,
// sRGB-encoded and beyond 0 to 1 (extended sRGB), in fixed point: wideOne
// is 1. They reach ±4, beyond what any display shows, in steps finer than
// those of the float16 targets that show them. The zero value is none,
// which no such color is, as some of its components are outside 0 to 1.
type wideRGB [3]int16

const wideOne = 1 << 13

func (w wideRGB) ok() bool { return w != wideRGB{} }

func (w wideRGB) rgb() (r, g, b float32) {
	return float32(w[0]) / wideOne, float32(w[1]) / wideOne, float32(w[2]) / wideOne
}

func toWide(v float32) int16 {
	return int16(max(-math.MaxInt16, min(math.Round(float64(v)*wideOne), math.MaxInt16)))
}

// fromWide returns the opaque color of the extended sRGB components r, g
// and b: R, G and B are them when they are inside the sRGB gamut, and the
// nearest sRGB color, found as CSS Color 4 does, with the wide color kept,
// when they are not. It only depends on the components as wideRGB holds
// them, so that a color mixed with itself is itself.
func fromWide(r, g, b float32) Color {
	const eps = 1.0 / 512
	num := func(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }
	if !num(r) || !num(g) || !num(b) {
		return Color{A: 255, set: true}
	}
	w := wideRGB{toWide(r), toWide(g), toWide(b)}
	r, g, b = w.rgb()
	in := func(v float32) bool { return v >= -eps && v <= 1+eps }
	if in(r) && in(g) && in(b) {
		byteOf := func(v float32) uint8 { return uint8(max(0, min(v, 1))*255 + 0.5) }
		return Color{R: byteOf(r), G: byteOf(g), B: byteOf(b), A: 255, set: true}
	}
	l, c, h := gamut.Oklch(gamut.Oklab(gamut.Decode(float64(r)), gamut.Decode(float64(g)), gamut.Decode(float64(b))))
	lr, lg, lb := gamut.Map(gamut.SRGB, l, c, h)
	byteOf := func(v float64) uint8 { return uint8(gamut.Encode(v)*255 + 0.5) }
	wideOnce.Do(enableWide)
	return Color{R: byteOf(lr), G: byteOf(lg), B: byteOf(lb), A: 255, set: true, wide: w}
}

// SRGB returns c without its wide color: the nearest sRGB color, which a
// window that draws no wide gamut shows.
func (c Color) SRGB() Color {
	c.wide = wideRGB{}
	return c
}

// IsWide reports whether c is outside the sRGB gamut (Wide).
func (c Color) IsWide() bool { return c.wide.ok() }

// Wide returns the red, green and blue of a color outside the sRGB gamut,
// sRGB-encoded and beyond 0 to 1 (extended sRGB), as a renderer drawing a
// wide gamut takes them, and whether c is one: R, G and B hold its
// nearest sRGB color.
func (c Color) Wide() (r, g, b float32, ok bool) {
	if !c.wide.ok() {
		return 0, 0, 0, false
	}
	r, g, b = c.wide.rgb()
	return r, g, b, true
}

// extended returns the red, green and blue of c, sRGB-encoded: from 0 to 1
// for a color inside the sRGB gamut, and beyond for one outside it
// (extended sRGB).
func (c Color) extended() (r, g, b float32) {
	if c.wide.ok() {
		return c.wide.rgb()
	}
	return float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255
}

// MixOklab returns the color t of the way from c to o, mixed in the Oklab
// color space, as a gradient's Oklab mixes and CSS's color-mix(in oklab)
// does: between two saturated colors, the mix keeps their lightness and
// saturation, where Mix's, in sRGB, is duller and darker. A mix outside
// the sRGB gamut holds its wide color, as a color from Oklch does. As in
// CSS, the colors mix with premultiplied alpha: a color mixed with
// Transparent keeps its hue and fades, rather than darkening. A color of
// LightDark mixes on each side, as Mix's does; a color of Palette mixes
// as black: resolve it first (ui.Theme.Resolve).
func (c Color) MixOklab(o Color, t float32) Color {
	t = max(0, min(t, 1))
	if cl, cd, ol, od, ok := sidesOf(c, o); ok {
		return LightDark(cl.MixOklab(ol, t), cd.MixOklab(od, t))
	}
	return mixPremultiplied(c, o, t, true)
}

// mixPremultiplied returns the color k of the way from a to b, mixed with
// premultiplied alpha, so that a color fading from transparent keeps its
// hue, in Oklab if lab, else in sRGB.
func mixPremultiplied(a, b Color, k float32, lab bool) Color {
	aa, ba := float32(a.A)/255, float32(b.A)/255
	alpha := aa + (ba-aa)*k
	if alpha <= 0 {
		return Transparent
	}
	// Premultiplied, b weighs this much of the straight colors.
	w := k * ba / alpha
	var c Color
	if lab {
		c = mixLab(a, b, w)
	} else {
		c = mixWide(a, b, w)
	}
	c.A = alphaByte(alpha)
	return c
}

// mixWide returns the opaque color t of the way from c to o, mixed in
// extended sRGB.
func mixWide(c, o Color, t float32) Color {
	cr, cg, cb := c.extended()
	or, og, ob := o.extended()
	m := func(a, b float32) float32 { return a*(1-t) + b*t }
	return fromWide(m(cr, or), m(cg, og), m(cb, ob))
}

// mixLab returns the opaque color t of the way from c to o, mixed in
// Oklab, with its wide color if the mix is outside the sRGB gamut.
func mixLab(c, o Color, t float32) Color {
	lab := func(c Color) (float64, float64, float64) {
		r, g, b := c.extended()
		return gamut.Oklab(gamut.Decode(float64(r)), gamut.Decode(float64(g)), gamut.Decode(float64(b)))
	}
	l1, a1, b1 := lab(c)
	l2, a2, b2 := lab(o)
	k := float64(t)
	r, g, b := gamut.LinearSRGB(l1+(l2-l1)*k, a1+(a2-a1)*k, b1+(b2-b1)*k)
	return fromWide(float32(gamut.Encode(r)), float32(gamut.Encode(g)), float32(gamut.Encode(b)))
}
