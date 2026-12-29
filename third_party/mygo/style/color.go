package style

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
)

// Color is a color with straight (not premultiplied) alpha, or a color of
// the theme (Palette, LightDark), which follows the window's light or dark
// appearance. The zero Color is "not set": Transparent is set.
type Color struct {
	R, G, B, A uint8
	// token is the index of a color of Palette plus one, or a pair of
	// LightDark from adaptiveBase, 0 for none. Its A is a factor applied
	// to the theme's color.
	token uint8
	set   bool
	// wide is the color outside the sRGB gamut that R, G and B are the
	// nearest of, as Oklch makes (widecolor.go), none for the others.
	wide wideRGB
}

// Transparent is the color of nothing.
var Transparent = Color{set: true}

// RGB returns an opaque color.
func RGB(r, g, b uint8) Color { return Color{R: r, G: g, B: b, A: 255, set: true} }

// RGBA returns a color with alpha between 0 and 1.
func RGBA(r, g, b uint8, alpha float32) Color {
	return Color{R: r, G: g, B: b, A: alphaByte(alpha), set: true}
}

// Hex parses "#rgb", "#rgba", "#rrggbb" or "#rrggbbaa". It panics on other
// input, which is a mistake in the program; ParseHex returns an error.
func Hex(s string) Color {
	c, err := ParseHex(s)
	if err != nil {
		panic(err)
	}
	return c
}

// ParseHex parses "#rgb", "#rgba", "#rrggbb" or "#rrggbbaa", the # being
// optional.
func ParseHex(s string) (Color, error) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	var v [8]uint8
	for i := 0; i < len(h) && i < len(v); i++ {
		d, ok := hexDigit(h[i])
		if !ok {
			return Color{}, fmt.Errorf("style: invalid color %q", s)
		}
		v[i] = d
	}
	switch len(h) {
	case 3, 4:
		a := uint8(15)
		if len(h) == 4 {
			a = v[3]
		}
		return Color{R: v[0] * 17, G: v[1] * 17, B: v[2] * 17, A: a * 17, set: true}, nil
	case 6, 8:
		a := uint8(255)
		if len(h) == 8 {
			a = v[6]<<4 | v[7]
		}
		return Color{R: v[0]<<4 | v[1], G: v[2]<<4 | v[3], B: v[4]<<4 | v[5], A: a, set: true}, nil
	}
	return Color{}, fmt.Errorf("style: invalid color %q", s)
}

func hexDigit(c byte) (uint8, bool) {
	switch {
	case '0' <= c && c <= '9':
		return c - '0', true
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10, true
	case 'A' <= c && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func alphaByte(a float32) uint8 {
	if a <= 0 {
		return 0
	}
	if a >= 1 {
		return 255
	}
	return uint8(a*255 + 0.5)
}

// IsSet reports whether the color was set, Transparent included.
func (c Color) IsSet() bool { return c.set }

// Alpha returns the color with its alpha multiplied by a. A color of the
// theme keeps following it.
func (c Color) Alpha(a float32) Color {
	c.A = alphaByte(float32(c.A) / 255 * a)
	return c
}

// Mix returns the color t of the way from c to o, in sRGB. A color of
// LightDark mixes on each side, light with light and dark with dark, into
// another pair of LightDark (which takes one of the pairs it tells apart:
// mix such colors once, not in each frame). A color of Palette mixes as
// black: resolve it first (ui.Theme.Resolve).
func (c Color) Mix(o Color, t float32) Color {
	t = max(0, min(t, 1))
	if cl, cd, ol, od, ok := sidesOf(c, o); ok {
		return LightDark(cl.Mix(ol, t), cd.Mix(od, t))
	}
	m := func(a, b uint8) uint8 { return uint8(float32(a)*(1-t) + float32(b)*t + 0.5) }
	if c.wide.ok() || o.wide.ok() {
		// The wide colors mix, so that the mix draws the same on every
		// renderer when it is inside the sRGB gamut, and wide only when
		// it is not. (wideMix is set, as a wide color was made.)
		r := wideMix(c, o, t)
		r.A = m(c.A, o.A)
		return r
	}
	return Color{R: m(c.R, o.R), G: m(c.G, o.G), B: m(c.B, o.B), A: m(c.A, o.A), set: true}
}

// Over returns c painted over base, as CSS and the renderers paint one
// color over another (source-over): over an opaque base, the color a
// translucent hover shows as over the surface it tints, opaque itself.
// The result is as opaque as the two together. A color of LightDark
// composites on each side, light over light and dark over dark, into
// another pair of LightDark, as Mix does; a color of Palette composites
// as black: resolve it first (ui.Theme.Resolve).
//
//	hover := s.RGBA(0, 0, 0, 0.06).Over(card) // card's color, a little darker
func (c Color) Over(base Color) Color {
	if cl, cd, bl, bd, ok := sidesOf(c, base); ok {
		return LightDark(cl.Over(bl), cd.Over(bd))
	}
	ca, ba := float32(c.A)/255, float32(base.A)/255
	a := ca + ba*(1-ca)
	if a <= 0 {
		return Transparent
	}
	// What shows of base through c weighs this much of the straight
	// colors.
	o := c.Mix(base, ba*(1-ca)/a)
	o.A = alphaByte(a)
	return o
}

// Themed reports whether the theme decides c: a color of Palette or a
// pair of LightDark.
func (c Color) Themed() bool { return c.token != 0 }

// Token returns which color of Palette c is: its field's index in
// Colors plus one, 0 when c is not one. The theme shows that field's
// color, its alpha multiplied by c.A/255.
func (c Color) Token() int {
	if c.token >= adaptiveBase {
		return 0
	}
	return int(c.token)
}

// sides returns the light and dark colors c shows as, its alpha
// multiplying theirs, and whether it is a pair of LightDark: else c, c.
func (c Color) sides() (light, dark Color, ok bool) {
	l, d, ok := c.Pair()
	if !ok {
		return c, c, false
	}
	a := float32(c.A) / 255
	return l.Alpha(a), d.Alpha(a), true
}

// sidesOf returns the sides of c and of o, and whether either is a pair
// of LightDark, which a mix of them is then.
func sidesOf(c, o Color) (cl, cd, ol, od Color, ok bool) {
	cl, cd, okc := c.sides()
	ol, od, oko := o.sides()
	return cl, cd, ol, od, okc || oko
}

// Pair returns the light and dark colors of a color LightDark made, and
// whether c is one. The theme shows one of them, its alpha multiplied by
// c.A/255.
func (c Color) Pair() (light, dark Color, ok bool) {
	if c.token < adaptiveBase {
		return Color{}, Color{}, false
	}
	i := uint32(c.token - adaptiveBase)
	if i >= adaptive.n.Load() {
		return Color{}, Color{}, false
	}
	p := &adaptive.pairs[i]
	return p[0], p[1], true
}

// Colors are the colors of a theme that styles name through Palette: a
// ui.Theme has one of each.
type Colors struct {
	// Background fills the window.
	Background Color
	// Surface is the face of buttons, inputs and other controls;
	// SurfaceHover and SurfacePressed while hovered or pressed.
	Surface        Color
	SurfaceHover   Color
	SurfacePressed Color
	// Border outlines controls.
	Border Color
	// Text and TextMuted color text.
	Text      Color
	TextMuted Color
	// Accent colors primary buttons, checked controls and focus rings;
	// AccentText is text on it.
	Accent        Color
	AccentHover   Color
	AccentPressed Color
	AccentText    Color
	Danger        Color
	Warning       Color
	Success       Color
	// Selection highlights selected text, Focus rings the control with the
	// keyboard focus.
	Selection Color
	Focus     Color
	// Scrollbar colors the thumbs of scroll bars.
	Scrollbar Color
	// BorderStrong outlines check boxes and radio buttons, which stand
	// out more than the borders of fields.
	BorderStrong Color
	// Inverse fills tooltips and toasts, the theme turned over so that
	// they stand out from what they are over: dark in a light theme,
	// light in a dark one. InverseText is text on it.
	Inverse     Color
	InverseText Color
	// MenuHighlight fills the item highlighted in a menu drawn in the
	// window and the option highlighted in a select or a combobox;
	// MenuHighlightText is text on it.
	MenuHighlight     Color
	MenuHighlightText Color
}

// Palette names the colors of the window's theme: an element given
// s.Background(s.Palette.Surface) shows the theme's Surface, light or dark,
// and follows it as it changes.
var Palette = Colors{
	Background: tok(1), Surface: tok(2), SurfaceHover: tok(3), SurfacePressed: tok(4),
	Border: tok(5), Text: tok(6), TextMuted: tok(7), Accent: tok(8), AccentHover: tok(9),
	AccentPressed: tok(10), AccentText: tok(11), Danger: tok(12), Warning: tok(13),
	Success: tok(14), Selection: tok(15), Focus: tok(16), Scrollbar: tok(17), BorderStrong: tok(18),
	Inverse: tok(19), InverseText: tok(20), MenuHighlight: tok(21), MenuHighlightText: tok(22),
}

func tok(i uint8) Color { return Color{token: i, A: 255, set: true} }

// LightDark returns a color that shows as light while the window's theme
// is light and as dark while it is dark, chosen as it paints, as the
// colors of Palette are: a style or a span holding it follows the theme
// without a binding. Either may be a color of Palette.
//
//	alert := s.LightDark(s.Hex("#9a6700"), s.Hex("#d29922"))
//
// Make such colors once, as package variables or in a theme: a program
// tells apart 224 pairs, and pairs past them show light.
func LightDark(light, dark Color) Color {
	if light == dark {
		return light
	}
	adaptive.Lock()
	defer adaptive.Unlock()
	pair := [2]Color{light, dark}
	if i, ok := adaptive.index[pair]; ok {
		return Color{token: i, A: 255, set: true}
	}
	n := adaptive.n.Load()
	if n >= adaptiveMax {
		return light
	}
	adaptive.pairs[n] = pair
	i := uint8(adaptiveBase + n)
	if adaptive.index == nil {
		adaptive.index = map[[2]Color]uint8{}
	}
	adaptive.index[pair] = i
	adaptive.n.Store(n + 1)
	return Color{token: i, A: 255, set: true}
}

// The tokens of colors LightDark made start after Palette's.
const (
	adaptiveBase = 32
	adaptiveMax  = 256 - adaptiveBase
)

// adaptive holds the pairs of LightDark: pairs[i] is token adaptiveBase+i,
// written before n counts it, so that painting reads it without the lock.
var adaptive struct {
	sync.Mutex
	pairs [adaptiveMax][2]Color
	index map[[2]Color]uint8
	n     atomic.Uint32
}
