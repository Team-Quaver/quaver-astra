package ui

import (
	"math"

	"github.com/egoist/mygo/style"
)

// The bases are the widgets without a look, as Base UI's components: an
// element, or the parts of one (…Parts), with the behavior, the keys and
// what assistive technology reads, which the app styles and fills. The
// built-in widgets are their bases with the theme's look: Button is
// ButtonBase with a background, a border and a text. A base that holds a
// label beside something, as a button, a check box, a trigger, an item or
// a tab, is a row, which the app's Style can make a column.

// ButtonBase returns a button without a look: an element that takes the
// focus, which a click, Enter or Space activates (OnClick), and that
// assistive technology sees as a button, named by the texts inside it
// unless Label names it. It is a row centering what it holds. Give it
// children and style attributes:
//
//	ui.ButtonBase().Label("Close").OnClick(close).
//		Style(s.Padding(6), s.Radius(6), s.Hover(s.Background(s.Palette.SurfaceHover))).
//		Children(func() { ui.Icon(xmark) })
func ButtonBase() Element { return buttonBase(here()) }

func buttonBase(c *Context) Element {
	return c.add(kindBox).baseStyle(centeredRow.get()).Focusable().Role(RoleButton)
}

// The bases of what holds a label beside an icon, a check mark or a
// chevron are rows, as they were before 1.0, and a button's centers what
// it holds; the controls among them keep their size where the room is
// short, as a button, a check box or a tab (keptRow): the style the app
// gives merges over these.
var (
	rowBase = &lazyStyle{make: func() style.Attr { return style.Of(style.Direction(style.Horizontal), style.Align(style.Center)) }}
	keptRow = &lazyStyle{make: func() style.Attr {
		return style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.NoShrink(true))
	}}
	centeredRow = &lazyStyle{make: func() style.Attr {
		return style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true))
	}}
)

// CheckboxBase returns a check box without a look: an element that takes
// the focus, whose click, Enter or Space turns checked on and off, which
// is checked for its Checked style and to assistive technology while
// checked is true. It is a row. Draw its box from checked, and give it a
// Label or a text.
//
//	ui.CheckboxBase(agree).Style(s.Gap(6)).Children(func() {
//		app.box(agree)
//		ui.Text("I agree")
//	})
func CheckboxBase(checked *Signal[bool]) Element {
	c := here()
	el := c.add(kindBox).baseStyle(keptRow.get()).Focusable().Role(RoleCheckBox).control().Checked(checked)
	e, id := c.e, el.id
	el.OnClick(func() { setByUser(e, id, checked, !checked.Peek()) })
	return el
}

// CheckState is the state of a check box that can be mixed
// (CheckboxStateBase).
type CheckState uint8

const (
	CheckOff CheckState = iota
	CheckOn
	// CheckMixed is neither: some of what the box stands for is checked,
	// as rows of a table under a box selecting them all.
	CheckMixed
)

// CheckboxStateBase returns a check box without a look that can be
// mixed, as a box selecting all the rows of a table, checked when every
// row is and mixed when some are: its click, Enter or Space set state to
// CheckOn, or to CheckOff when it is CheckOn, and assistive technology
// sees it checked, unchecked or mixed. Its Checked style shows while it is
// CheckOn. Follow the change with an Effect or Watch on state.
func CheckboxStateBase(state *Signal[CheckState]) Element {
	c := here()
	e := c.e
	el := c.add(kindBox).baseStyle(keptRow.get()).Focusable().Role(RoleCheckBox).control().Checked(func() bool { return state.Get() == CheckOn })
	id := el.id
	el.OnClick(func() {
		if state.Peek() == CheckOn {
			setByUser(e, id, state, CheckOff)
		} else {
			setByUser(e, id, state, CheckOn)
		}
	})
	return el.AccessMixed(func() bool { return state.Get() == CheckMixed })
}

// SwitchBase returns a switch without a look: a CheckboxBase that
// assistive technology sees as a switch, on while on is true. Draw its
// track and knob from on.
func SwitchBase(on *Signal[bool]) Element {
	return CheckboxBase(on).Role(RoleSwitch)
}

// SliderBase returns a slider without a look, setting value between lo
// and hi: a press or a drag of the primary button on it sets the value at
// the pointer, across its width from its start (its right, right to
// left), or up its height from the bottom when it is Vertical; while it
// has the focus, the arrows move it by a step (Left and Down lower it,
// but Left raises it across right to left), Page Up and Page Down by a
// large step,
// Home and End to the ends; and assistive technology sees a slider of its
// range, value, step and orientation, which it can set and step. lo and
// hi take a number, or a function, signal or memo giving one, which the
// slider follows; a value left outside a range that changed stays until
// the slider sets it. Draw it from value, as with Draw:
//
//	sl := ui.SliderBase(volume, 0, 1).Style(s.Height(20), s.Width(160))
//	sl.Draw(func(p *ui.Painter, r ui.Rect) { app.drawTrack(p, r, volume.Peek()) })
//	ui.Effect(func() { volume.Get(); sl.Repaint() })
//
// options, at most one, make it vertical and give it steps:
//
//	ui.SliderBase(app.gain, -12, 12, ui.SliderOptions{Orientation: ui.Vertical, Step: 0.5}).
//		Style(s.Width(24), s.Height(160))
func SliderBase[L, H FloatValue](value *Signal[float64], lo L, hi H, options ...SliderOptions) Element {
	if len(options) > 1 {
		panic("ui: SliderBase takes at most one SliderOptions")
	}
	var o SliderOptions
	if len(options) > 0 {
		o = options[0]
	}
	if o.Step < 0 || o.LargeStep < 0 {
		panic("ui: SliderBase's Step and LargeStep must not be negative")
	}
	c := here()
	el := c.add(kindBox).Focusable().Role(RoleSlider).control()
	e := c.e
	id := el.id
	vertical := o.Orientation == Vertical
	axis := panX
	if vertical {
		el.Orientation(Vertical)
		axis = panY
	}
	// A finger moving along the slider drags it rather than a draggable
	// ancestor, and one moving across it scrolls or drags what is around.
	e.touchOf(id).drags = axis
	if o.Step > 0 {
		el.Step(o.Step)
	}
	// The range, as lo and hi say now.
	var from, to float64
	tell := func() {
		if e.n(id).flags&flagRemoved != 0 {
			return
		}
		x := e.x(id)
		x.accOf().min, x.accOf().max, x.accOf().now = from, to, value.Peek()
		e.mark(id, dirtyAccess)
	}
	bindFloat(lo, func(v float64) { from = v; tell() })
	bindFloat(hi, func(v float64) { to = v; tell() })
	set := func(v float64) { setByUser(e, id, value, snap(max(from, min(v, to)), from, to, o.Step)) }
	e.x(id).accOf().setRange = set
	el.OnPointer(func(ev PointerEvent) {
		if ev.Kind != PointerPress && ev.Kind != PointerMove || ev.Button != 0 {
			// The primary button's alone, as the system's sliders.
			return
		}
		// Across its content box, inside its padding and border, which
		// hold half the knob at the ends.
		n := e.n(id)
		l, t, r, b := e.style(id).edges()
		var f float32
		if vertical {
			// From the bottom up.
			f = 1 - (ev.Y-t)/max(n.h-t-b, 1)
		} else {
			f = (ev.X - l) / max(n.w-l-r, 1)
			if e.rtlAt(id) {
				// Right to left, it runs from the right.
				f = 1 - f
			}
		}
		set(from + float64(max(0, min(f, 1)))*(to-from))
	})
	el.OnKey(func(k KeyEvent) bool {
		if k.Mods != 0 {
			return false
		}
		step := o.Step
		if step <= 0 {
			step = (to - from) / 100
		}
		large := o.LargeStep
		if large <= 0 {
			// A tenth of the range, in steps.
			large = max(step, (to-from)/10)
			if o.Step > 0 {
				large = max(o.Step, math.Round(large/o.Step)*o.Step)
			}
		}
		key := k.Key
		if !vertical {
			// Right to left, Left raises it; up and down it stays.
			key = e.lineKey(id, key)
		}
		v := value.Peek()
		switch key {
		case KeyLeft, KeyDown:
			v -= step
		case KeyRight, KeyUp:
			v += step
		case KeyPageDown:
			v -= large
		case KeyPageUp:
			v += large
		case KeyHome:
			v = from
		case KeyEnd:
			v = to
		default:
			return false
		}
		set(v)
		return true
	})
	Effect(func() {
		value.Get()
		tell()
	})
	return el
}

// SliderOptions are how a SliderBase runs and steps, as Base UI's
// slider's orientation, step and largeStep.
type SliderOptions struct {
	// Orientation is the way it runs: Vertical goes up, from lo at the
	// bottom to hi at the top, the arrows Up and Right raising it, as
	// Base UI's and the system's vertical sliders; zero, as Horizontal,
	// it runs across.
	Orientation Orientation
	// Step, unless 0, makes its values lo and the multiples of Step from
	// it, up to hi, as StepSlider's: a press or a drag snaps to them, and
	// the arrows move by one. When 0, it takes any value, and the arrows
	// move it by a hundredth of the range.
	Step float64
	// LargeStep is how far Page Up and Page Down move it: a tenth of the
	// range, in steps, when 0.
	LargeStep float64
}

// TextInputBase returns a one-line text field without a look, editing
// value as TextInput does: the caret, the selection, the keys, the input
// methods and assistive technology's text field, in an element the app
// styles.
func TextInputBase(value *Signal[string]) *TextInputElement {
	c := here()
	el := c.add(kindBox).baseStyle(style.Cursor(style.CursorText), style.Disabled(style.Cursor(style.CursorDefault))).Role(RoleTextField)
	ed := newTextEdit(c.e, el.id, value, nil, false)
	editMenu(el, ed)
	return &TextInputElement{Element: el, ed: ed}
}

// TextAreaBase returns a text area without a look, editing value over
// many lines as TextArea does.
func TextAreaBase(value *Signal[string]) *TextAreaElement {
	c := here()
	el := c.add(kindBox).baseStyle(style.Cursor(style.CursorText), style.Disabled(style.Cursor(style.CursorDefault))).Role(RoleTextField)
	ed := newTextEdit(c.e, el.id, value, nil, true)
	editMenu(el, ed)
	return &TextAreaElement{Element: el, ed: ed}
}
