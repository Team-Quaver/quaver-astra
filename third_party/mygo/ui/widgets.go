package ui

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
)

// The padding of a button, above and below and on its sides.
const buttonPadY, buttonPadX = 6, 14

// The widgets' own styles, under the app's.
var (
	// A button keeps its content whole, as native ones do: it does not
	// shrink below it, unless the app gives it a MinWidth, and a label
	// stays on one line, ending in "…" in a button the app made narrower.
	buttonStyle = &lazyStyle{make: func() style.Attr {
		return style.Of(
			style.Direction(style.Horizontal), style.Align(style.Center), style.Justify(style.Center), style.Gap(6), style.NoShrink(true),
			style.Padding(buttonPadY, buttonPadX), themedRadius(6),
			style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
			style.Hover(style.Background(style.Palette.SurfaceHover)),
			style.Pressed(style.Background(style.Palette.SurfacePressed)),
		)
	}}
	// A primary button is filled in the accent, without a border: as high
	// as its label and its padding.
	primaryStyle = &lazyStyle{make: func() style.Attr {
		return style.Of(buttonStyle.get(),
			style.Background(style.Palette.Accent), style.BorderWidth(0), style.TextColor(style.Palette.AccentText),
			style.Hover(style.Background(style.Palette.AccentHover)),
			style.Pressed(style.Background(style.Palette.AccentPressed)))
	}}
	// In a window whose accent fades (accentFaded), a primary button is
	// drawn as a plain one, its border inside the padding so that it is as
	// large as in an active window and nothing around it moves.
	primaryFadedStyle = &lazyStyle{make: func() style.Attr {
		return style.Of(buttonStyle.get(), style.Padding(buttonPadY-1, buttonPadX-1))
	}}
)

// Button returns a button showing label. Set what it does with OnClick.
func Button[V StringValue](label V) Element {
	return button(here(), label, buttonStyle.get())
}

// PrimaryButton returns a button for the main action of a view, in the
// theme's accent.
func PrimaryButton[V StringValue](label V) Element {
	c := here()
	el := button(c, label, primaryStyle.get())
	accentFaded(c, el.id, func(off bool) {
		if off {
			el.baseStyle(primaryFadedStyle.get())
		} else {
			el.baseStyle(primaryStyle.get())
		}
	})
	return el
}

func button[V StringValue](c *Context, label V, st style.Attr) Element {
	el := buttonBase(c).baseStyle(st)
	// Button("") holds what its children make instead.
	if s, ok := any(label).(string); !ok || s != "" {
		el.Children(func() { Text(label).baseStyle(style.NoWrap(true), style.MaxLines(1)) })
	}
	return el.Label(label)
}

// Checkbox returns a check box showing label, which turns checked on and
// off.
func Checkbox(checked *Signal[bool], label string) Element {
	c := here()
	el := CheckboxBase(checked).baseStyle(style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(8), style.Cursor(style.CursorDefault), style.NoShrink(true)).
		Label(label)
	// What a CheckboxGroup around it checks.
	c.e.x(el.id).widget = checked
	if checkboxMade != nil {
		checkboxMade(c.e, el.id)
	}
	checkboxLook(c, el, func() CheckState {
		if checked.Get() {
			return CheckOn
		}
		return CheckOff
	}, label)
	return el
}

// CheckboxState returns a check box that can be mixed, with a label, as
// Checkbox looks: checked, empty, or with a dash while state is
// CheckMixed, as a box selecting all the rows of a table while some are.
// A click sets it to CheckOn, or to CheckOff when it is CheckOn
// (CheckboxStateBase).
func CheckboxState(state *Signal[CheckState], label string) Element {
	c := here()
	el := CheckboxStateBase(state).baseStyle(style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(8), style.Cursor(style.CursorDefault), style.NoShrink(true)).
		Label(label)
	checkboxLook(c, el, state.Get, label)
	return el
}

// checkboxLook gives a check box its box, drawn as state says, and its
// label.
func checkboxLook(c *Context, el Element, state func() CheckState, label string) {
	// The box lights up as the pointer comes over the check box, its label
	// too: the box follows the check box's hover, a group. It rings the
	// check box's focus.
	el.Group().FocusRing(false)
	id := el.id
	el.Children(func() {
		box := c.add(kindBox).baseStyle(checkBoxStyle.get())
		box.Style(style.Dynamic(func() style.Attr {
			if state() != CheckOff {
				return checkedBoxStyle.get()
			}
			return style.Attr{}
		}))
		box.Draw(func(p *Painter, r Rect) {
			if s := Untrack(state); s != CheckOff {
				paintCheck(p, r, s == CheckMixed)
			}
			p.partRing(id, r, 4)
		})
		Effect(func() { state(); el.FocusVisible(); box.Repaint() })
		if label != "" {
			// The check box's baseline is its label's.
			c.e.x(Text(label).id).baseline = true
		}
	})
}

// The box of a check box, whose border takes the accent as the pointer
// comes over the check box (a group), and its look while it is checked or
// mixed: a fill in the accent, without a border, even as the pointer
// comes over it. The border is clear, not gone, so that checking a box
// lays nothing out.
var (
	checkBoxStyle = &lazyStyle{make: func() style.Attr {
		return style.Of(
			style.Width(16), style.Height(16), style.Radius(4), style.BorderWidth(1), style.BorderColor(style.Palette.BorderStrong),
			style.Background(style.Palette.Background), style.NoShrink(true),
			style.GroupHover(style.BorderColor(style.Palette.Accent)),
		)
	}}
	checkedBoxStyle = &lazyStyle{make: func() style.Attr {
		return style.Of(style.Background(style.Palette.Accent), style.BorderColor(style.Transparent), style.GroupHover(style.BorderColor(style.Transparent)))
	}}
)

// paintCheck paints the check of a check box's box r, or its dash when
// it is mixed.
func paintCheck(p *Painter, r Rect, mixed bool) {
	ink := p.Theme().AccentText
	if mixed {
		p.Fill(Rect{r.X + r.W*0.25, r.Y + r.H/2 - 1, r.W * 0.5, 2}, ink, 1)
		return
	}
	var path Path
	path.MoveTo(r.X+r.W*0.22, r.Y+r.H*0.52).LineTo(r.X+r.W*0.42, r.Y+r.H*0.71).LineTo(r.X+r.W*0.78, r.Y+r.H*0.31)
	p.StrokePath(&path, 2, ink)
}

// The look of a switch's row; without a label, it is as large as its
// track, as a Switch was before it took one.
var (
	switchStyle = &lazyStyle{make: func() style.Attr {
		return style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(8), style.NoShrink(true))
	}}
	switchAloneStyle = &lazyStyle{make: func() style.Attr {
		return style.Of(switchStyle.get(), style.Width(36), style.Height(20))
	}}
)

// Switch returns a switch, which turns on on and off.
func Switch(on *Signal[bool], label string) Element {
	c := here()
	// Its track rings its focus. Without a label, it is as large as its
	// track.
	st := switchStyle.get()
	if label == "" {
		st = switchAloneStyle.get()
	}
	el := SwitchBase(on).baseStyle(st).Label(label).FocusRing(false)
	el.Children(func() {
		// A track of 36 by 20 and a knob that slides across it in 140
		// ms, painted as one: on at the end, the left right to left, as
		// UISwitch mirrors.
		track := c.add(kindBox).baseStyle(style.Width(36), style.Height(20), style.NoShrink(true))
		e, tid := c.e, track.id
		k := newTween(b2f(on.Peek()))
		track.Draw(func(p *Painter, r Rect) {
			t := p.Theme()
			pos := k.at(p, 140*time.Millisecond)
			off := t.Resolve(t.Border).Mix(t.Resolve(t.Text), 0.15)
			p.Fill(r, off.Mix(t.Resolve(t.Accent), pos), r.H/2)
			if e.rtlAt(tid) {
				// The direction where it is, as it changes.
				pos = 1 - pos
			}
			const in = 2
			d := r.H - 2*in
			knob := Rect{r.X + in + pos*(r.W-r.H), r.Y + in, d, d}
			p.Shadow(knob, d/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.25))
			p.Fill(knob, style.RGB(255, 255, 255), d/2)
			p.partRing(el.id, r, r.H/2)
		})
		Effect(func() {
			k.set(b2f(on.Get()))
			el.FocusVisible()
			track.Repaint()
		})
		if label != "" {
			Text(label)
		}
	})
	return el
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// tween is a value easing from where it shows to where it goes, as a
// switch's knob sliding in 140 ms, painted by a Draw function that asks
// for the frames it moves in.
type tween struct {
	from, to, shown float32
	start           time.Time
	turned          bool
}

// newTween returns a tween resting at v.
func newTween(v float32) *tween { return &tween{from: v, to: v, shown: v} }

// set sets where the tween goes, from where it shows; the element
// painting it must repaint.
func (k *tween) set(to float32) {
	if to == k.to {
		return
	}
	k.from, k.to, k.turned = k.shown, to, true
}

// at returns the value in the frame p paints, over d, asking for the
// next frame while it moves.
func (k *tween) at(p *Painter, d time.Duration) float32 {
	if k.turned {
		// It starts moving in the first frame painted after it was set.
		k.turned, k.start = false, p.Now()
	}
	el := p.Now().Sub(k.start)
	if k.from == k.to || el >= d || p.ReduceMotion() {
		k.from, k.shown = k.to, k.to
		return k.to
	}
	f := float32(el) / float32(d)
	f = 1 - (1-f)*(1-f)*(1-f) // ease out
	p.AnimationFrame()
	k.shown = k.from + (k.to-k.from)*f
	return k.shown
}

// Slider returns a slider setting value between lo and hi: a press or a
// drag on it sets the value under the pointer, and the arrows step it by
// a twentieth of the range while it has the focus, Page Up and Page Down
// by a fifth, Home and End to lo and hi. Assistive technology sees a
// slider of that range; name it with
// Label. StepSlider snaps to steps.
func Slider(value *Signal[float64], lo, hi float64) Element {
	return slider(cur(), value, lo, hi, 0)
}

// fromEnd reports whether the bar id fills from its right: right to
// left, or left to right with s.Reverse, as a bar counting down.
func fromEnd(e *engine, id nodeID) bool {
	return e.rtlAt(id) != e.style(id).Reverse
}

// ProgressBar returns a bar showing value, from 0 to 1; a negative value
// shows activity of unknown length, a segment sliding across, which moves
// only while the bar shows and costs only its painting: the window paints
// it again at the display's rate without running a binding or laying
// anything out. It fills from its start, the right right to left, or
// from its end with Reverse in its style. It fills in its TextColor, the
// accent's unless the app gives it one, as a quota bar in a product's own
// color, over a track in its Background, the theme's Border.
func ProgressBar[V FloatValue](value V) Element {
	c := here()
	el := c.add(kindBox).baseStyle(style.Height(6), style.Radius(3), style.Background(style.Palette.Border), style.MinWidth(40), style.TextColor(style.Palette.Accent)).
		Role(RoleProgress)
	e := c.e
	id := el.id
	var v float64
	el.Draw(func(p *Painter, r Rect) {
		if v < 0 {
			p.AnimationFrame()
			phase := float32(p.Now().UnixMilli()%1400) / 1400
			w := r.W * 0.3
			x := r.X - w + (r.W+w)*phase
			if fromEnd(e, id) {
				x = r.X + r.W - (r.W+w)*phase
			}
			fill := e.textStyleOf(id).color
			p.Clip(r, r.H/2, func() { p.Fill(Rect{x, r.Y, w, r.H}, fill, r.H/2) })
			return
		}
		f := float32(max(0, min(v, 1)))
		if f > 0 {
			w := max(r.W*f, r.H)
			x := r.X
			if fromEnd(e, id) {
				// Right to left, or reversed, it fills from the right.
				x = r.X + r.W - w
			}
			p.Fill(Rect{x, r.Y, w, r.H}, e.textStyleOf(id).color, r.H/2)
		}
	})
	bindFloat(value, func(f float64) {
		if math.IsNaN(f) {
			f = 0
		}
		v = f
		x := e.x(id)
		x.accOf().min, x.accOf().max, x.accOf().now = 0, 1, f
		if f < 0 {
			x.accOf().now = -1 // of unknown length
		}
		el.Repaint()
		e.mark(id, dirtyAccess)
	})
	return el
}

// Divider returns a thin line between parts of a view, across its
// parent's direction, which assistive technology reads as a separator.
func Divider() Element {
	return here().add(kindBox).baseStyle(style.MinHeight(1), style.MinWidth(1), style.Background(style.Palette.Border), style.AlignSelf(style.Stretch)).
		Role(RoleSeparator)
}

// ScrollView returns an element that scrolls its children vertically: as
// high as they are, where its parent has the room, and scrolling them
// where it has less. Grow it to fill the room its parent leaves.
func ScrollView() Element {
	return here().add(kindBox).baseStyle(style.Overflow(style.Scroll)).Role(RoleScroll)
}
