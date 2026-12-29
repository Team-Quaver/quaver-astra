package ui

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/style"
)

// hsva is a color as its hue, from 0 to 360, saturation, value and alpha,
// from 0 to 1, which a color picker keeps: a color of red, green and blue
// loses the hue of its grays.
type hsva struct{ h, s, v, a float64 }

// toHSVA returns the hue, saturation, value and alpha of c.
func toHSVA(c style.Color) hsva {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	hi, lo := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	d := hi - lo
	var h float64
	switch {
	case d == 0:
	case hi == r:
		h = 60 * math.Mod((g-b)/d, 6)
	case hi == g:
		h = 60 * ((b-r)/d + 2)
	default:
		h = 60 * ((r-g)/d + 4)
	}
	if h < 0 {
		h += 360
	}
	s := 0.0
	if hi > 0 {
		s = d / hi
	}
	return hsva{h, s, hi, float64(c.A) / 255}
}

// color returns the color of x.
func (x hsva) color() style.Color {
	c := x.v * x.s
	h := math.Mod(x.h, 360) / 60
	y := c * (1 - math.Abs(math.Mod(h, 2)-1))
	var r, g, b float64
	switch {
	case h < 1:
		r, g = c, y
	case h < 2:
		r, g = y, c
	case h < 3:
		g, b = c, y
	case h < 4:
		g, b = y, c
	case h < 5:
		r, b = y, c
	default:
		r, b = c, y
	}
	m := x.v - c
	return style.RGBA(byte8(r+m), byte8(g+m), byte8(b+m), float32(x.a))
}

// clamp keeps x's saturation, value and alpha between 0 and 1.
func (x hsva) clamp() hsva {
	x.s, x.v, x.a = max(0, min(1, x.s)), max(0, min(1, x.v)), max(0, min(1, x.a))
	return x
}

func byte8(v float64) uint8 { return uint8(math.Round(math.Max(0, math.Min(1, v)) * 255)) }

// hexOf returns c as #rrggbb, or #rrggbbaa when it is not opaque.
func hexOf(c style.Color) string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

// swatches are the colors a picker offers, by name: the case of the
// message colorName of MyGo's strings.
var swatches = [...]struct {
	name  string
	color string
}{
	{"red", "#ef4444"}, {"orange", "#f97316"}, {"yellow", "#eab308"}, {"green", "#22c55e"},
	{"teal", "#14b8a6"}, {"blue", "#3b82f6"}, {"indigo", "#6366f1"}, {"purple", "#a855f7"},
	{"pink", "#ec4899"}, {"brown", "#92400e"}, {"gray", "#71717a"}, {"black", "#000000"},
}

// colorLook is the look of color pickers and wells, made as the first of them is
// (lazy).
type colorLook struct {
	colorPickerStyle style.Attr
	colorSquareStyle style.Attr
	colorSliderStyle style.Attr
	colorRowStyle    style.Attr
	colorChipStyle   style.Attr
	colorSwatchRow   style.Attr
	colorSwatchStyle style.Attr
	colorWellStyle   style.Attr
}

var colorLookOf lazy[colorLook]

func colorLooks() *colorLook {
	return colorLookOf.get(func() colorLook {
		return colorLook{
			colorPickerStyle: style.Of(style.Gap(10), style.Width(240), style.NoShrink(true)),
			colorSquareStyle: style.Of(style.Height(160), themedRadius(6), style.Cursor(style.CursorCrosshair)),
			colorSliderStyle: style.Of(style.Height(16), style.Padding(0, 6)),
			colorRowStyle:    style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(8)),
			colorChipStyle:   style.Of(style.Width(28), style.Height(28), themedRadius(6), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Overflow(style.Clip), style.NoShrink(true)),
			colorSwatchRow:   style.Of(style.Direction(style.Horizontal), style.Gap(6)),
			colorSwatchStyle: style.Of(style.Grow(1), style.Height(20), themedRadius(6),
				style.Checked(style.BorderWidth(2), style.BorderColor(style.Palette.Text))),
			colorWellStyle: style.Of(
				style.Padding(4), themedRadius(6), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
				style.NoShrink(true), style.AlignSelf(style.Start),
				style.Hover(style.Background(style.Palette.SurfaceHover)),
			),
		}
	})
}

// ColorPicker returns a picker of color, as AppKit's color panel: a
// square choosing the saturation, across, and the brightness, up, of the
// hue its slider chooses below it, a slider of opacity, the color in hex,
// which the user edits, and swatches of common colors. The arrows move
// across the square while it has the focus, Up and Down changing the
// brightness and Left and Right the saturation. The picker keeps the hue
// of the grays and of black, which a color of red, green and blue loses,
// until the app sets another color.
//
//	tint := ui.NewSignal(s.Hex("#e11d48"))
//	ui.ColorPicker(tint)
func ColorPicker(color *Signal[style.Color]) Element {
	c := cur()
	e := c.e
	f := c.formatsOf()
	// hsv is the color as the picker keeps it; set is the color it set
	// last, and typed the color typed in hex, which the text keeps as typed.
	hsv := NewSignal(toHSVA(color.Peek()))
	set, typed := color.Peek(), style.Color{}
	Watch(color.Get, func(v, _ style.Color) {
		if v != set {
			// The app set another color.
			set = v
			hsv.Set(toHSVA(v))
		}
	})
	panel := c.add(kindBox).baseStyle(colorLooks().colorPickerStyle).Role(RoleGroup)
	choose := func(x hsva) {
		x = x.clamp()
		hsv.Set(x)
		was := set
		set = x.color()
		color.Set(set)
		if set != was {
			e.userChanged(panel.id)
		}
	}
	panel.Children(func() {
		// The square of saturation and brightness, left to right in any
		// direction, as its colors are: Right and assistive technology's
		// increment raise the saturation it reads out.
		sq := c.add(kindBox).baseStyle(colorLooks().colorSquareStyle).Focusable().Role(RoleSlider).Direction(LeftToRight).control()
		// Its keys move the saturation it reads out, 0 to 100, by 1.
		sq.Step(1)
		sq.Label(func() string { return f.texts().Saturation() })
		sqID := sq.id
		e.x(sqID).accOf().setRange = func(v float64) {
			x := hsv.Peek()
			x.s = v / 100
			choose(x)
		}
		e.touchOf(sqID).drags = panX | panY
		sq.OnPointer(func(ev PointerEvent) {
			if ev.Kind == PointerCancel || ev.Button != 0 {
				return
			}
			n := e.n(sqID)
			if n.w > 0 && n.h > 0 {
				x := hsv.Peek()
				choose(hsva{x.h, float64(ev.X / n.w), 1 - float64(ev.Y/n.h), x.a})
			}
		})
		sq.OnKey(func(k KeyEvent) bool {
			if k.Mods != 0 {
				return false
			}
			x := hsv.Peek()
			switch k.Key {
			case KeyRight:
				x.s += 0.01
			case KeyLeft:
				x.s -= 0.01
			case KeyUp:
				x.v += 0.01
			case KeyDown:
				x.v -= 0.01
			default:
				return false
			}
			choose(x)
			return true
		})
		sq.Draw(func(p *Painter, r Rect) {
			x := hsv.Peek()
			hue := hsva{x.h, 1, 1, 1}.color()
			// Its corners, the theme's (themedRadius).
			rad := e.style(sqID).Radius
			p.FillGradient(r, LinearGradient{From: style.RGB(255, 255, 255), To: hue, Angle: 90}, rad)
			p.FillGradient(r, LinearGradient{From: style.RGBA(0, 0, 0, 0), To: style.RGB(0, 0, 0), Angle: 180}, rad)
			// The color chosen, ringed.
			cx, cy := r.X+r.W*float32(x.s), r.Y+r.H*float32(1-x.v)
			const d = 14
			p.Border(Rect{cx - d/2, cy - d/2, d, d}, style.RGB(255, 255, 255), 2, d/2)
			p.Border(Rect{cx - d/2 - 1, cy - d/2 - 1, d + 2, d + 2}, style.RGBA(0, 0, 0, 0.3), 1, d/2+1)
		})
		Effect(func() {
			x := hsv.Get()
			_, locale := f.get()
			if e.n(sqID).flags&flagRemoved != 0 {
				return
			}
			sat, bri := math.Round(x.s*100), math.Round(x.v*100)
			ax := e.x(sqID)
			ax.accOf().min, ax.accOf().max, ax.accOf().now = 0, 100, sat
			ax.accOf().value = f.formatted(fmtKey{locale, fmtColorValue, int64(sat)*1000 + int64(bri)}, func() string {
				return f.texts().ColorValue(sat/100, bri/100)
			})
			sq.Repaint()
			e.mark(sqID, dirtyAccess)
		})
		// The hue, and the opacity.
		hues := [...]style.Color{style.RGB(255, 0, 0), style.RGB(255, 255, 0), style.RGB(0, 255, 0), style.RGB(0, 255, 255), style.RGB(0, 0, 255), style.RGB(255, 0, 255), style.RGB(255, 0, 0)}
		channelSlider(c, func() string { return f.texts().Hue() }, 360, func() float64 { return hsv.Get().h }, func(h float64) {
			x := hsv.Peek()
			x.h = h
			choose(x)
		}, func(p *Painter, r Rect) {
			w := r.W / 6
			for i := range 6 {
				p.FillGradient(Rect{r.X + w*float32(i), r.Y, w + 0.5, r.H}, LinearGradient{From: hues[i], To: hues[i+1], Angle: 90}, 0)
			}
		})
		channelSlider(c, func() string { return f.texts().Opacity() }, 1, func() float64 { return hsv.Get().a }, func(a float64) {
			x := hsv.Peek()
			x.a = a
			choose(x)
		}, func(p *Painter, r Rect) {
			x := hsv.Peek()
			opaque := hsva{x.h, x.s, x.v, 1}.color()
			checkers(p, r, 6)
			p.FillGradient(r, LinearGradient{From: opaque.Alpha(0), To: opaque, Angle: 90}, 0)
		})
		// The color, and its hex.
		Row().Style(colorLooks().colorRowStyle).Children(func() {
			chip := Box().Style(colorLooks().colorChipStyle).Draw(func(p *Painter, r Rect) {
				checkers(p, r, 6)
				p.Fill(r, color.Peek(), 0)
			})
			Effect(func() { color.Get(); chip.Repaint() })
			text := NewSignal(hexOf(color.Peek()))
			in := TextInput(text)
			in.Label(func() string { return f.texts().Hex() }).Style(style.Grow(1))
			Watch(text.Get, func(s, _ string) {
				if v, err := style.ParseHex(s); err == nil && v != color.Peek() {
					typed = v
					choose(toHSVA(v))
				}
			})
			Watch(color.Get, func(v, _ style.Color) {
				if v != typed {
					// Not what was typed: the slider's, the square's, the
					// app's.
					text.Set(hexOf(v))
				}
			})
			in.OnFocus(func(on bool) {
				if !on {
					// What was typed, written in full.
					typed = style.Color{}
					text.Set(hexOf(color.Peek()))
				}
			})
		})
		// Swatches.
		chosen := NewSelector[style.Color](color)
		for row := range 2 {
			Row().Style(colorLooks().colorSwatchRow).Children(func() {
				for i := row * 6; i < row*6+6; i++ {
					sw := swatches[i]
					v := style.Hex(sw.color)
					name := func() string {
						_, locale := f.get()
						return f.formatted(fmtKey{locale, fmtColorName, int64(i)}, func() string { return f.texts().ColorName(sw.name) })
					}
					c.add(kindBox).baseStyle(colorLooks().colorSwatchStyle).Style(style.Background(v)).
						Focusable().Role(RoleButton).Label(name).Tooltip(name).
						Checked(func() bool { return chosen.Is(v) }).
						OnClick(func() { choose(toHSVA(v)) })
				}
			})
		}
	})
	return panel
}

// channelSlider makes a slider of a color picker's channel from 0 to top,
// named name, reading its value with get and setting it with set, whose
// track draws.
func channelSlider(c *Context, name func() string, top float64, get func() float64, set func(float64), track func(p *Painter, r Rect)) Element {
	e := c.e
	el := c.add(kindBox).baseStyle(colorLooks().colorSliderStyle).Focusable().Role(RoleSlider).control().Label(name).Step(top / 100)
	id := el.id
	e.x(id).accOf().setRange = set
	e.touchOf(id).drags = panX
	const knob = 12
	el.OnPointer(func(ev PointerEvent) {
		if ev.Kind == PointerCancel || ev.Button != 0 {
			return
		}
		w := e.n(id).w - knob
		set(top * float64(max(0, min((ev.X-knob/2)/max(w, 1), 1))))
	})
	el.OnKey(func(k KeyEvent) bool {
		if k.Mods != 0 {
			return false
		}
		v := get()
		switch k.Key {
		case KeyRight, KeyUp:
			v = min(top, v+top/100)
		case KeyLeft, KeyDown:
			v = max(0, v-top/100)
		default:
			return false
		}
		set(v)
		return true
	})
	var v float64
	el.Draw(func(p *Painter, r Rect) {
		bar := Rect{r.X, r.Y + 2, r.W, r.H - 4}
		p.Clip(bar, bar.H/2, func() { track(p, bar) })
		x := r.X + knob/2 + (r.W-knob)*float32(v/top)
		k := Rect{x - knob/2, r.Y + r.H/2 - knob/2, knob, knob}
		p.Shadow(k, knob/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.3))
		p.Fill(k, style.RGB(255, 255, 255), knob/2)
	})
	Effect(func() {
		v = get()
		if e.n(id).flags&flagRemoved != 0 {
			return
		}
		x := e.x(id)
		x.accOf().min, x.accOf().max, x.accOf().now = 0, top, v
		el.Repaint()
		e.mark(id, dirtyAccess)
	})
	return el
}

// checkers paints r with the gray squares that show transparency.
func checkers(p *Painter, r Rect, size float32) {
	p.Fill(r, style.RGB(255, 255, 255), 0)
	for y, row := r.Y, 0; y < r.Y+r.H; y, row = y+size, row+1 {
		for x, col := r.X, 0; x < r.X+r.W; x, col = x+size, col+1 {
			if (row+col)%2 == 0 {
				p.Fill(Rect{x, y, min(size, r.X+r.W-x), min(size, r.Y+r.H-y)}, style.RGB(204, 204, 204), 0)
			}
		}
	}
}

// ColorWell returns a swatch of color that opens a ColorPicker below it,
// as AppKit's color well: a click, Enter or Space opens it, and Escape or
// a click outside closes it. Assistive technology sees a color well whose
// value is the color in hex; name it with Label, or with a Field.
//
//	ui.Field("Tint", func() { ui.ColorWell(tint) })
func ColorWell(color *Signal[style.Color]) Element {
	c := cur()
	e := c.e
	open := NewSignal(false)
	b := c.add(kindBox).baseStyle(colorLooks().colorWellStyle).Focusable().Role(RoleColorWell)
	id := b.id
	Effect(func() {
		hex := hexOf(color.Get())
		if e.n(id).flags&flagRemoved != 0 {
			return
		}
		x := e.x(id)
		// Read as its value, and as its description where buttons have no
		// value, as on Linux.
		x.accOf().value, x.accOf().desc = hex, hex
		e.mark(id, dirtyAccess)
	})
	b.OnClick(func() { open.Set(!open.Peek()) })
	b.OnKey(func(k KeyEvent) bool {
		if k.Mods == 0 && (k.Key == KeyEnter || k.Key == KeySpace) {
			open.Set(!open.Peek())
			return true
		}
		return false
	})
	b.Children(func() {
		chip := Box().Style(style.Width(36), style.Height(20), style.Radius(4), style.Overflow(style.Clip), style.NoShrink(true)).Draw(func(p *Painter, r Rect) {
			checkers(p, r, 5)
			p.Fill(r, color.Peek(), 0)
		})
		Effect(func() { color.Get(); chip.Repaint() })
	})
	Popover(b, open, func(panel Element) {
		panel.Style(style.Padding(12))
		ColorPicker(color).OnChange(func() { e.userChanged(id) })
	})
	return b
}
