package ui

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// knobW and knobH are the size of a slider's knob, a capsule like
// AppKit's, which moves across the slider, half of it past the values'
// ends on each side so that it stays on the track.
const knobW, knobH = 20, 16

// sliderStep is the widget of a slider, telling assistive technology the
// step its keys move it by.
type sliderStep float64

func (s sliderStep) describe(n *platform.AccessNode) { n.Step = float64(s) }

// StepSlider returns a slider setting value to lo or a multiple of step
// from it, up to hi, with a tick mark at each while they are few enough
// to tell apart, as AppKit's sliders with tick marks: dragging snaps to
// them, and the arrows step by step, Home and End to the ends.
//
//	ui.StepSlider(app.quality, 0, 100, 25).Label("Quality")
func StepSlider(value *Signal[float64], lo, hi, step float64) Element {
	return slider(cur(), value, lo, hi, step)
}

// slider makes a Slider, or with a step a StepSlider.
func slider(c *Context, value *Signal[float64], lo, hi, step float64) Element {
	e := c.e
	ticks := tickCount(lo, hi, step)
	height := style.Height(20)
	if ticks > 0 {
		height = style.Height(28)
	}
	el := c.add(kindBox).baseStyle(height, style.MinWidth(80), style.Justify(style.Center)).Focusable().Role(RoleSlider).control()
	id := el.id
	e.touchOf(id).drags = panX
	// Held, the knob grows into a lens of glass that the track shows
	// through, as AppKit's does.
	held := newTween(0)
	keyStep := step
	if keyStep <= 0 {
		keyStep = (hi - lo) / 20
	}
	e.x(id).widget = sliderStep(keyStep)
	// Page Up and Page Down move by a fifth of the range, in steps.
	pageStep := (hi - lo) / 5
	if step > 0 {
		pageStep = max(step, math.Round(pageStep/step)*step)
	}
	set := func(v float64) { setByUser(e, id, value, snap(max(lo, min(v, hi)), lo, hi, step)) }
	e.x(id).accOf().setRange = set
	el.OnPointer(func(ev PointerEvent) {
		if ev.Button != 0 && (ev.Kind == PointerPress || ev.Kind == PointerMove) {
			// The primary button's alone, as the system's sliders.
			return
		}
		switch ev.Kind {
		case PointerPress:
			held.set(1)
			el.Repaint()
		case PointerRelease, PointerCancel:
			held.set(0)
			el.Repaint()
		}
		if ev.Kind == PointerPress || ev.Kind == PointerMove {
			x, w := ev.X, e.n(id).w
			if e.rtlAt(id) {
				// Right to left, it fills from the right.
				x = w - x
			}
			set(valueAt(x, w, lo, hi))
		}
	})
	el.OnKey(func(k KeyEvent) bool {
		if k.Mods != 0 {
			return false
		}
		switch e.lineKey(id, k.Key) {
		case KeyLeft, KeyDown:
			set(value.Peek() - keyStep)
		case KeyRight, KeyUp:
			set(value.Peek() + keyStep)
		case KeyPageDown:
			set(value.Peek() - pageStep)
		case KeyPageUp:
			set(value.Peek() + pageStep)
		case KeyHome:
			set(lo)
		case KeyEnd:
			set(hi)
		default:
			return false
		}
		return true
	})
	el.Draw(func(p *Painter, r Rect) {
		f := fraction(value.Peek(), lo, hi)
		h := held.at(p, 150*time.Millisecond)
		// As thick as a progress bar; above the ticks.
		const th = 6
		y := r.Y + 10
		x := r.X + knobW/2 + (r.W-knobW)*f
		fill := Rect{r.X, y - th/2, x - r.X, th}
		if e.rtlAt(id) {
			x = r.X + r.W - (x - r.X)
			fill = Rect{x, y - th/2, r.X + r.W - x, th}
		}
		k := knobRect(x, y, h)
		if h > 0 {
			// The lens lightens what is behind it, under the track.
			p.Fill(k, style.RGBA(255, 255, 255, 0.1*h), k.H/2)
		}
		p.Fill(Rect{r.X, y - th/2, r.W, th}, style.Palette.Border, th/2)
		p.Fill(fill, style.Palette.Accent, th/2)
		paintTicks(p, r, ticks, y+knobH/2+4)
		paintKnob(p, k, h)
	})
	Effect(func() {
		v := value.Get()
		x := e.x(id)
		x.accOf().min, x.accOf().max, x.accOf().now = lo, hi, v
		el.Repaint()
		e.mark(id, dirtyAccess)
	})
	return el
}

// valueAt returns the value from lo to hi under x in a slider w wide,
// whose knob's middle goes from knobW/2 to w-knobW/2.
func valueAt(x, w float32, lo, hi float64) float64 {
	f := float64(max(0, min((x-knobW/2)/max(w-knobW, 1), 1)))
	return lo + f*(hi-lo)
}

// knobRect returns the box of a slider's knob centered at (x, y), held
// from 0 to 1, when it grows into a lens.
func knobRect(x, y, held float32) Rect {
	g := 1 + 0.35*held
	return Rect{x - knobW*g/2, y - knobH*g/2, knobW * g, knobH * g}
}

// paintKnob paints a slider's knob k, held from 0 to 1, over its track:
// a capsule of white, which grows into a lens of glass as it is held, as
// AppKit's does.
func paintKnob(p *Painter, k Rect, held float32) {
	face, rim, drop := style.RGB(255, 255, 255), style.RGBA(0, 0, 0, 0.22), style.RGBA(0, 0, 0, 0.14)
	if p.Theme().Dark {
		face, rim, drop = style.RGB(224, 225, 225), style.RGBA(0, 0, 0, 0.7), style.RGBA(0, 0, 0, 0.3)
	}
	rad := k.H / 2
	if held > 0 {
		p.Shadow(k, rad, 0, 8, 14, -3, drop.Alpha(held))
	}
	if held < 1 {
		// A tight shadow edges the knob, a soft one lifts it.
		p.Shadow(k, rad, 0, 0.5, 1, 0, style.RGBA(0, 0, 0, 0.08*(1-held)))
		p.Shadow(k, rad, 0, 1.5, 7, 0, style.RGBA(0, 0, 0, 0.1*(1-held)))
		p.Fill(k, face.Alpha(1-held), rad)
	}
	if held > 0 {
		// The lens's rim, lit on the inside.
		p.Border(k, rim.Alpha(held), 1, rad)
		p.Border(Rect{k.X + 1, k.Y + 1, k.W - 2, k.H - 2}, style.RGBA(255, 255, 255, 0.25*held), 1, rad-1)
	}
}

// paintTicks paints n tick marks across a slider's values, at y.
func paintTicks(p *Painter, r Rect, n int, y float32) {
	for i := range n {
		x := r.X + knobW/2 + (r.W-knobW)*float32(i)/float32(max(n-1, 1))
		p.Fill(Rect{x - 0.5, y, 1, 6}, style.Palette.TextMuted.Alpha(0.6), 0)
	}
}

// fraction returns where v is from lo to hi, from 0 to 1.
func fraction(v, lo, hi float64) float32 {
	if hi <= lo || math.IsNaN(v) {
		return 0
	}
	return float32(max(0, min(1, (v-lo)/(hi-lo))))
}

// snap returns v rounded to lo or a multiple of step from it, within hi;
// v itself for no step.
func snap(v, lo, hi, step float64) float64 {
	if step <= 0 {
		return v
	}
	v = lo + math.Round((v-lo)/step)*step
	if v > hi+step*1e-9 { // as tickCount, for steps that add up past hi
		v -= step
	}
	// Away from the rounding of floating point, as 0.1 steps add up: to
	// the decimals of the step and of lo, as browsers round the values of
	// their number inputs.
	d := max(decimals(step), decimals(lo))
	if d >= 15 {
		return min(v, hi)
	}
	r, err := strconv.ParseFloat(strconv.FormatFloat(v, 'f', d, 64), 64)
	if err != nil {
		return min(v, hi)
	}
	return min(r, hi)
}

// decimals returns how many digits a number has after the decimal point,
// written as briefly as it reads back the same.
func decimals(v float64) int {
	s := strconv.FormatFloat(math.Abs(v), 'e', -1, 64)
	mant, exp, _ := strings.Cut(s, "e")
	e, _ := strconv.Atoi(exp)
	digits := 0
	if _, frac, ok := strings.Cut(mant, "."); ok {
		digits = len(frac)
	}
	return max(digits-e, 0)
}

// tickCount returns how many tick marks a slider of step shows, 0 for none
// or too many to tell apart.
func tickCount(lo, hi, step float64) int {
	if step <= 0 || hi <= lo {
		return 0
	}
	n := int(math.Floor((hi-lo)/step+1e-9)) + 1
	if n > 61 {
		return 0
	}
	return n
}

// rangeKnob is the widget of a knob of a RangeSlider: the slider whose
// label names it, as "Price minimum", and the step of its keys.
type rangeKnob struct {
	e     *engine
	group nodeID
	step  float64
}

func (k rangeKnob) describe(n *platform.AccessNode) {
	n.Step = k.step
	if x := k.e.ext[k.group]; x != nil && x.label != "" {
		n.Label = x.label + " " + n.Label
	}
}

// RangeSlider returns a slider of two knobs setting low and high between
// lo and hi, as a price range: each knob takes the focus, which Tab moves
// between, and the arrows, Home and End move it while it has the focus,
// up to the other knob; a press on the track moves the knob nearest to
// it, and dragging moves the one pressed. A step above 0 snaps the values
// to lo and multiples of step from it, with tick marks. Assistive
// technology sees a group of two sliders, named by the RangeSlider's
// Label and "minimum" and "maximum".
//
//	ui.RangeSlider(app.min, app.max, 0, 500, 10).Label("Price")
func RangeSlider(low, high *Signal[float64], lo, hi, step float64) Element {
	c := cur()
	e := c.e
	ticks := tickCount(lo, hi, step)
	h := float32(20)
	if ticks > 0 {
		h = 28
	}
	el := c.add(kindBox).baseStyle(style.Height(h), style.MinWidth(100), style.NoShrink(true)).Role(RoleGroup)
	id := el.id
	e.touchOf(id).drags = panX
	keyStep := step
	if keyStep <= 0 {
		keyStep = (hi - lo) / 100
	}
	vals := [2]*Signal[float64]{low, high}
	// bounds returns how far knob k may go: up to the other one.
	bounds := func(k int) (float64, float64) {
		if k == 0 {
			return lo, high.Peek()
		}
		return low.Peek(), hi
	}
	set := func(k int, v float64) {
		// Snapped, then held within the other knob, which a step may
		// pass.
		from, to := bounds(k)
		setByUser(e, id, vals[k], max(from, min(snap(max(lo, min(v, hi)), lo, hi, step), to)))
	}
	// dragging is the knob the pointer drags: -1 for none, -2 while it
	// pressed knobs that meet, until it moves from pressX to pick one.
	dragging := -1
	var pressX float32
	// held is the knob held, which grows into a lens while it is.
	held, heldK := newTween(0), 1
	var knobs [2]Element
	// drag follows the pointer at window x pressing the slider (k -1),
	// knob k, or the knobs where they meet (-2).
	drag := func(kind PointerEventKind, k int, at Point) {
		if e.n(id).flags&flagDisabled != 0 {
			return
		}
		r := e.absRect(id)
		// How far along the slider the pointer is from its start, as it is
		// laid out: right to left, from its right.
		wx := e.unpose(id, at).X - r.X
		if e.rtlAt(id) {
			wx = r.W - wx
		}
		switch kind {
		case PointerRelease, PointerCancel:
			dragging = -1
			held.set(0)
			el.Repaint()
			return
		case PointerPress:
			dragging, pressX = k, wx
			// Pressed where the knobs meet, before the pointer picks one,
			// the high one, on top, is held.
			heldK = 1
			if k == 0 {
				heldK = 0
			}
			held.set(1)
		}
		v := valueAt(wx, r.W, lo, hi)
		switch dragging {
		case -2:
			// The high knob covers the low one, which may be all that can
			// move: the way the pointer goes picks one.
			if wx == pressX {
				knobs[1].Focus()
				return
			}
			dragging = 0
			if wx > pressX {
				dragging = 1
			}
		case -1:
			// The nearest knob, the high one past it.
			l, h := low.Peek(), high.Peek()
			dragging = 0
			if math.Abs(v-h) < math.Abs(v-l) || v > h {
				dragging = 1
			}
		}
		set(dragging, v)
		knobs[dragging].Focus()
		heldK = dragging
		el.Repaint()
	}
	el.OnPointer(func(ev PointerEvent) {
		if ev.Button != 0 && (ev.Kind == PointerPress || ev.Kind == PointerMove) {
			return
		}
		drag(ev.Kind, -1, ev.Window)
	})
	el.Children(func() {
		// The knobs move across a rail as wide as the slider but a knob,
		// from its start, right to left from its right.
		rail := c.add(kindBox).baseStyle(style.Position(style.Absolute), style.InsetStart(0), style.Top(0), style.InsetEnd(knobW), style.Height(20))
		rail.Children(func() {
			for k, name := range [2]string{"minimum", "maximum"} {
				v := vals[k]
				knob := c.add(kindBox).baseStyle(style.Position(style.Absolute), style.Top(0), style.Width(knobW), style.Height(20)).
					Focusable().Role(RoleSlider).control().Label(name)
				knob.Style(style.Dynamic(func() style.Attr {
					return style.InsetStart(style.Percent(fraction(v.Get(), lo, hi) * 100))
				}))
				kid := knob.id
				e.touchOf(kid).drags = panX
				e.x(kid).widget = rangeKnob{e: e, group: id, step: keyStep}
				e.x(kid).accOf().setRange = func(v float64) { set(k, v) }
				knob.OnPointer(func(ev PointerEvent) {
					if ev.Button != 0 && (ev.Kind == PointerPress || ev.Kind == PointerMove) {
						return
					}
					which := k
					if low.Peek() == high.Peek() {
						which = -2
					}
					drag(ev.Kind, which, ev.Window)
				})
				knob.OnKey(func(ke KeyEvent) bool {
					if ke.Mods != 0 {
						return false
					}
					from, to := bounds(k)
					switch e.lineKey(kid, ke.Key) {
					case KeyLeft, KeyDown:
						set(k, v.Peek()-keyStep)
					case KeyRight, KeyUp:
						set(k, v.Peek()+keyStep)
					case KeyHome:
						set(k, from)
					case KeyEnd:
						set(k, to)
					default:
						return false
					}
					return true
				})
				knobs[k] = knob
			}
			// Moving either knob changes the other's accessible range.
			Effect(func() {
				for k, knob := range knobs {
					from, to := bounds(k)
					a := e.x(knob.id).accOf()
					a.min, a.max, a.now = from, to, vals[k].Get()
					e.mark(knob.id, dirtyAccess)
				}
				el.Repaint()
			})
		})
	})
	el.Draw(func(p *Painter, r Rect) {
		const th = 6
		y := r.Y + 10
		x0 := r.X + knobW/2 + (r.W-knobW)*fraction(low.Peek(), lo, hi)
		x1 := r.X + knobW/2 + (r.W-knobW)*fraction(high.Peek(), lo, hi)
		if e.rtlAt(id) {
			// Right to left, from the right.
			x0, x1 = r.X+r.W-(x0-r.X), r.X+r.W-(x1-r.X)
		}
		g := held.at(p, 150*time.Millisecond)
		p.Fill(Rect{r.X, y - th/2, r.W, th}, style.Palette.Border, th/2)
		p.Fill(Rect{min(x0, x1), y - th/2, abs32(x1 - x0), th}, style.Palette.Accent, th/2)
		paintTicks(p, r, ticks, y+knobH/2+4)
		for k, x := range [2]float32{x0, x1} {
			h := float32(0)
			if k == heldK {
				h = g
			}
			paintKnob(p, knobRect(x, y, h), h)
		}
	})
	return el
}
