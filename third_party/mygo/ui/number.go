package ui

import (
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/style"
)

// numberInputStyle and stepStyle are the looks of a number input's text
// field and stepping buttons, under the app's.
var (
	numberInputStyle = &lazyStyle{make: func() style.Attr {
		return style.Of(inputStyle.get(), style.Width(80), style.MinWidth(0), style.MinHeight(0))
	}}
	stepStyle = &lazyStyle{make: func() style.Attr {
		return style.Of(buttonStyle.get(), style.Padding(4, 8))
	}}
)

// NumberInputElement is a NumberInput or a DecimalInput: the row holding
// its text input and step buttons, which Style lays out and Disabled
// disables, with methods to reach its parts.
type NumberInputElement struct {
	Element
	input    *TextInputElement
	decrease Element
	increase Element
}

// Input returns the text input inside the control, to style it, focus
// it, or configure its editing options.
func (n *NumberInputElement) Input() *TextInputElement { return n.input }

// Decrease returns the button stepping the value down, to style it or
// set its label.
func (n *NumberInputElement) Decrease() Element { return n.decrease }

// Increase returns the button stepping the value up, to style it or set
// its label.
func (n *NumberInputElement) Increase() Element { return n.increase }

// Focus gives the text input the keyboard focus, as Element.Focus does.
func (n *NumberInputElement) Focus(options ...FocusOptions) { n.input.Focus(options...) }

// AutoFocus gives the text input the keyboard focus as the frame that
// first shows it lays out, as Element.AutoFocus does.
func (n *NumberInputElement) AutoFocus(options ...FocusOptions) *NumberInputElement {
	n.input.AutoFocus(options...)
	return n
}

// Style sets the row's style, as Element.Style does.
func (n *NumberInputElement) Style(attrs ...style.Attr) *NumberInputElement {
	n.Element.Style(attrs...)
	return n
}

// Label names the control for assistive technology, as Element.Label
// does.
func (n *NumberInputElement) Label[V StringValue](v V) *NumberInputElement {
	n.Element.Label(v)
	return n
}

// Disabled turns the control off while v is true, as Element.Disabled
// does.
func (n *NumberInputElement) Disabled[V BoolValue](v V) *NumberInputElement {
	n.Element.Disabled(v)
	return n
}

// NumberInputOptions are how a NumberInput holds a number.
type NumberInputOptions struct {
	// KeepPrecision keeps what is typed as the float64 it parses to, between
	// lo and hi, instead of rounding it to the step's decimals. The step
	// still sets how far Up and Down, and the buttons, move the value: 0.375
	// with a step of 0.1 steps to 0.475. Values show in full, padded to at
	// least the step's decimals, and the bounds keep their own decimals.
	KeepPrecision bool
}

// NumberInput returns a text input editing value as a number between lo
// and hi, which Up and Down, and the buttons beside it, step by step. What
// is typed applies as soon as it is a number in range, rounded to step's
// decimals, and shows so once the input loses the focus; with
// NumberInputOptions.KeepPrecision it applies as the float64 it parses to.
// A value the app sets replaces what was typed. A label beside it that the
// pointer drags across changes it too, with Scrub of the same value, lo, hi
// and step.
//
//	ui.NumberInput(copies, 1, 99, 1)
func NumberInput(value *Signal[float64], lo, hi, step float64, options ...NumberInputOptions) *NumberInputElement {
	c := cur()
	var o NumberInputOptions
	if len(options) > 0 {
		o = options[0]
	}
	f := newNumberFit(lo, hi, step)
	if o.KeepPrecision {
		f.keep = true
		f.bottom, f.top = lo, hi
	}
	format := f.format
	bottom, top, fit := f.bottom, f.top, f.fit
	text := NewSignal(format(value.Peek()))
	// shown is the value the text was last made from, or that typing set.
	shown := value.Peek()
	row := c.add(kindBox).baseStyle(style.Direction(style.Horizontal), style.Align(style.Stretch), style.Gap(4), style.NoShrink(true)).Role(RoleGroup)
	set := func(v float64) {
		shown = v
		setByUser(c.e, row.id, value, v)
	}
	stepBy := func(d float64) {
		v := f.step(value.Peek(), d)
		set(v)
		text.Set(format(v))
	}
	row.OnKey(func(k KeyEvent) bool {
		switch {
		case k.Key == KeyUp && k.Mods == 0:
			stepBy(step)
		case k.Key == KeyDown && k.Mods == 0:
			stepBy(-step)
		default:
			return false
		}
		return true
	})
	el := &NumberInputElement{Element: row}
	row.Children(func() {
		in := TextInput(text)
		// Assistive technology learns the step Up and Down move it by.
		in.baseStyle(numberInputStyle.get()).Step(step)
		el.input = in
		// Named by the row's Label.
		r := c.e.relOf(in.id)
		r.label, r.labelOwn = row, true
		in.OnFocus(func(in bool) {
			if !in {
				// What the app set, or what was typed, shown in full.
				text.Set(format(value.Peek()))
			}
		})
		e, id := c.e, in.id
		// What is typed sets the value, and a value set shows: watches,
		// which write in their apply.
		Watch(text.Get, func(s, _ string) {
			s = strings.TrimSpace(s)
			if v, err := strconv.ParseFloat(s, 64); err == nil && v >= lo && v <= hi {
				if v = fit(v); v != value.Peek() {
					set(v)
				}
			}
		})
		Watch(value.Get, func(v, _ float64) {
			x := e.x(id)
			x.accOf().min, x.accOf().max, x.accOf().now = lo, hi, v
			e.mark(id, dirtyAccess)
			if v != shown {
				shown = v
				text.Set(format(v))
			}
		})
		el.decrease = Button("−").Label(func() string { return l10n.In(c.Locale()).Decrease() }).baseStyle(stepStyle.get()).
			Disabled(func() bool { return value.Get() <= bottom }).OnClick(func() { stepBy(-step) })
		el.increase = Button("+").Label(func() string { return l10n.In(c.Locale()).Increase() }).baseStyle(stepStyle.get()).
			Disabled(func() bool { return value.Get() >= top }).OnClick(func() { stepBy(step) })
	})
	return el
}

// numberFit is how a NumberInput, and a Scrub of its value, hold a
// number: between lo and hi, rounded to the decimals of the step.
type numberFit struct {
	lo, hi, p float64
	// bottom and top are the lowest and highest values shown with the
	// step's decimals: a bound with more, as 2.5 with a step of 1, rounds
	// to inside it.
	bottom, top float64
	decimals    int
	// keep is whether values keep their precision instead of rounding to
	// the step's decimals (NumberInputOptions.KeepPrecision).
	keep bool
}

// decimalsOf is how many decimal places v takes in its shortest decimal
// form.
func decimalsOf(v float64) int {
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if i := strings.IndexByte(s, '.'); i >= 0 {
		return len(s) - i - 1
	}
	return 0
}

// newNumberFit returns how a number between lo and hi, stepped by step,
// is held.
func newNumberFit(lo, hi, step float64) numberFit {
	decimals := decimalsOf(step)
	p := math.Pow(10, float64(decimals))
	bottom, top := math.Round(lo*p)/p, math.Round(hi*p)/p
	if bottom < lo {
		bottom = math.Ceil(lo*p) / p
	}
	if top > hi {
		top = math.Floor(hi*p) / p
	}
	return numberFit{lo: lo, hi: hi, p: p, bottom: bottom, top: top, decimals: decimals}
}

// format writes v as the input shows it: to the step's decimals, or with
// keep, in full and with at least the step's decimals.
func (f numberFit) format(v float64) string {
	if v == 0 {
		v = 0
	}
	if !f.keep || math.IsNaN(v) || math.IsInf(v, 0) {
		return strconv.FormatFloat(v, 'f', f.decimals, 64)
	}
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if i := strings.IndexByte(s, '.'); i < 0 {
		if f.decimals > 0 {
			s += "." + strings.Repeat("0", f.decimals)
		}
	} else if n := len(s) - i - 1; n < f.decimals {
		s += strings.Repeat("0", f.decimals-n)
	}
	return s
}

// fit returns v held between the bounds and rounded to the step's
// decimals, or with keep held between the bounds as it is.
func (f numberFit) fit(v float64) float64 {
	if f.keep {
		v = math.Max(f.lo, math.Min(f.hi, v))
	} else {
		v = math.Round(math.Max(f.lo, math.Min(f.hi, v))*f.p) / f.p
		if v > f.hi {
			v = f.top
		} else if v < f.lo {
			v = f.bottom
		}
	}
	if v == 0 {
		// A number just below zero rounds or clamps to -0, which shows as "-0".
		v = 0
	}
	return v
}

// step returns v moved by delta: held between the bounds and rounded to the
// step's decimals, or with keep held between the bounds after rounding off
// the float noise of adding delta to v.
func (f numberFit) step(v, delta float64) float64 {
	if f.keep {
		next := v + delta
		if d := max(decimalsOf(v), decimalsOf(delta)); d > 0 && !math.IsNaN(next) && !math.IsInf(next, 0) {
			if r, err := strconv.ParseFloat(strconv.FormatFloat(next, 'f', d, 64), 64); err == nil {
				next = r
			}
		}
		return f.fit(next)
	}
	return f.fit(v + delta)
}

// DecimalInput returns a text input editing value as an exact decimal
// between lo and hi, which Up and Down, and the buttons beside it, step by
// step: a NumberInput for amounts of money, which it never rounds. value
// is written with exactly the decimals of step, as "1234.50"; lo and hi
// are written the same way, "" for no limit. What is typed applies as
// soon as it is a number in range, with '.' before its decimals and ','
// between groups of three digits: "1,234.5" sets "1234.50", and shows so
// once the input loses the focus. Text with more decimals than step's
// (other than zeros), out of range or not a number leaves value as it was
// and shows the input in the theme's Danger color until it is corrected.
// A value the app sets replaces what was typed. It panics when step is
// not a positive decimal, or a bound not a decimal with at most step's
// decimals.
//
//	ui.DecimalInput(amount, "0", "", "0.01")
func DecimalInput(value *Signal[string], lo, hi, step string) *NumberInputElement {
	c := cur()
	d := newDecimalLimits(lo, hi, step)
	// display returns a value as the input shows it: in full, or as it is
	// when it is not a number of the scale.
	display := func(s string) string {
		if v, f := parseDecimal(s, d.scale); f == decimalFine && strings.TrimSpace(s) != "" {
			return formatDecimal(v, d.scale)
		}
		return s
	}
	text := NewSignal(display(value.Peek()))
	fault := NewSignal(decimalFine)
	shown := value.Peek()
	row := c.add(kindBox).baseStyle(style.Direction(style.Horizontal), style.Align(style.Stretch), style.Gap(4), style.NoShrink(true)).Role(RoleGroup)
	set := func(v *big.Int) {
		if d.min != nil && v.Cmp(d.min) < 0 {
			v = d.min
		}
		if d.max != nil && v.Cmp(d.max) > 0 {
			v = d.max
		}
		shown = formatDecimal(v, d.scale)
		setByUser(c.e, row.id, value, shown)
	}
	stepBy := func(sign int) {
		v := new(big.Int)
		if cur, f := parseDecimal(value.Peek(), d.scale); f == decimalFine {
			v.Set(cur)
		}
		if sign > 0 {
			v.Add(v, d.unit)
		} else {
			v.Sub(v, d.unit)
		}
		set(v)
		text.Set(shown)
		fault.Set(decimalFine)
	}
	// at reports whether the value is at a bound, past which sign steps.
	at := func(sign int) bool {
		v, f := parseDecimal(value.Get(), d.scale)
		if f != decimalFine {
			return false
		}
		return sign < 0 && d.min != nil && v.Cmp(d.min) <= 0 || sign > 0 && d.max != nil && v.Cmp(d.max) >= 0
	}
	row.OnKey(func(k KeyEvent) bool {
		switch {
		case k.Key == KeyUp && k.Mods == 0:
			stepBy(1)
		case k.Key == KeyDown && k.Mods == 0:
			stepBy(-1)
		default:
			return false
		}
		return true
	})
	el := &NumberInputElement{Element: row}
	row.Children(func() {
		in := TextInput(text)
		in.baseStyle(numberInputStyle.get()).Step(decimalFloat(d.unit, d.scale))
		el.input = in
		// What is wrong marks the input invalid, which shows its border
		// in the Danger color, and says why: assistive technology reads
		// it, and a Field shows it below the input.
		r := c.e.relOf(in.id)
		r.label, r.labelOwn = row, true
		r.check = NewSignal("")
		type check struct {
			f   decimalFault
			msg string
		}
		Watch(func() check {
			f := fault.Get()
			return check{f, d.message(c.Locale(), f)}
		}, func(k, _ check) {
			r.setInvalid(invalidCheck, k.f != decimalFine)
			r.check.Set(k.msg)
		})

		in.OnFocus(func(in bool) {
			if !in && fault.Peek() == decimalFine {
				// What the app set, or what was typed, in full; what is
				// wrong stays until it is corrected.
				text.Set(display(value.Peek()))
			}
		})
		e, id := c.e, in.id
		Watch(text.Get, func(s, _ string) {
			if strings.TrimSpace(s) == "" {
				// Nothing yet: the value stays, and shows again once the
				// focus goes.
				fault.Set(decimalFine)
				return
			}
			v, f := parseDecimal(s, d.scale)
			if f == decimalFine {
				f = d.inRange(v)
			}
			if f == decimalFine {
				// The number the value is already, written another way,
				// as the app's "2.5" shown as "2.50", leaves it as it is.
				if cur, cf := parseDecimal(value.Peek(), d.scale); cf != decimalFine || cur.Cmp(v) != 0 {
					set(v)
				}
			}
			fault.Set(f)
		})
		Watch(value.Get, func(s, _ string) {
			x := e.x(id)
			x.accOf().min, x.accOf().max = d.minF, d.maxF
			if v, f := parseDecimal(s, d.scale); f == decimalFine {
				x.accOf().now = decimalFloat(v, d.scale)
			}
			e.mark(id, dirtyAccess)
			if s != shown {
				shown = s
				text.Set(display(s))
			}
		})
		el.decrease = Button("−").Label(func() string { return l10n.In(c.Locale()).Decrease() }).baseStyle(stepStyle.get()).
			Disabled(func() bool { return at(-1) }).OnClick(func() { stepBy(-1) })
		el.increase = Button("+").Label(func() string { return l10n.In(c.Locale()).Increase() }).baseStyle(stepStyle.get()).
			Disabled(func() bool { return at(1) }).OnClick(func() { stepBy(1) })
	})
	return el
}

// decimalLimits are a DecimalInput's bounds and step: min and max, nil
// for none, and unit, the step, in units of 10^-scale, where scale is the
// number of decimals of the step; minF, maxF their floats, for assistive
// technology.
type decimalLimits struct {
	scale          int
	min, max, unit *big.Int
	minF, maxF     float64
}

// newDecimalLimits parses the bounds and the step of a DecimalInput. It
// panics for one that is not a decimal, and for lo or hi with more
// decimals than step.
func newDecimalLimits(lo, hi, step string) *decimalLimits {
	d := &decimalLimits{}
	_, frac, _ := strings.Cut(strings.TrimSpace(step), ".")
	d.scale = len(frac)
	u, f := parseDecimal(step, d.scale)
	if f != decimalFine || u.Sign() <= 0 {
		panic("ui: DecimalInput's step " + strconv.Quote(step) + " is not a positive decimal")
	}
	d.unit = u
	bound := func(s string, inf float64) (*big.Int, float64) {
		if s == "" {
			return nil, inf
		}
		v, f := parseDecimal(s, d.scale)
		if f != decimalFine {
			panic("ui: DecimalInput's bound " + strconv.Quote(s) + " is not a decimal with at most the decimals of its step " + strconv.Quote(step))
		}
		return v, decimalFloat(v, d.scale)
	}
	d.min, d.minF = bound(lo, math.Inf(-1))
	d.max, d.maxF = bound(hi, math.Inf(1))
	return d
}

// decimalFault is what is wrong with a decimal typed.
type decimalFault uint8

const (
	decimalFine     decimalFault = iota
	decimalInvalid               // not a number
	decimalTooExact              // more decimals than the step's, not zeros
	decimalBelow                 // below lo
	decimalAbove                 // above hi
)

// message returns what a DecimalInput says of fault, in the language
// locale, "" for none.
func (d *decimalLimits) message(locale string, fault decimalFault) string {
	texts := l10n.In(locale)
	switch fault {
	case decimalFine:
		return ""
	case decimalTooExact:
		if d.scale == 0 {
			return texts.DecimalWhole()
		}
		return texts.DecimalPlaces(d.scale)
	case decimalBelow:
		return texts.DecimalAtLeast(formatDecimal(d.min, d.scale))
	case decimalAbove:
		return texts.DecimalAtMost(formatDecimal(d.max, d.scale))
	}
	return texts.DecimalInvalid()
}

// inRange reports whether v is below lo or above hi.
func (d *decimalLimits) inRange(v *big.Int) decimalFault {
	switch {
	case d.min != nil && v.Cmp(d.min) < 0:
		return decimalBelow
	case d.max != nil && v.Cmp(d.max) > 0:
		return decimalAbove
	}
	return decimalFine
}

// parseDecimal parses s, a decimal as "-1,234.50", into units of
// 10^-scale: digits, with '.' before the decimals and ',' between groups
// of three digits before it, after a sign. Decimals past scale must be
// zeros, which it never rounds.
func parseDecimal(s string, scale int) (*big.Int, decimalFault) {
	s = strings.TrimSpace(s)
	neg := strings.HasPrefix(s, "-")
	if neg || strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" && frac == "" {
		return nil, decimalInvalid
	}
	if strings.Contains(whole, ",") {
		for i, g := range strings.Split(whole, ",") {
			if g == "" || len(g) > 3 || i > 0 && len(g) != 3 {
				return nil, decimalInvalid
			}
		}
		whole = strings.ReplaceAll(whole, ",", "")
	}
	for _, r := range whole + frac {
		if r < '0' || r > '9' {
			return nil, decimalInvalid
		}
	}
	if len(frac) > scale {
		if strings.TrimRight(frac[scale:], "0") != "" {
			return nil, decimalTooExact
		}
		frac = frac[:scale]
	}
	v, _ := new(big.Int).SetString("0"+whole+frac+strings.Repeat("0", scale-len(frac)), 10)
	if neg {
		v.Neg(v)
	}
	return v, decimalFine
}

// formatDecimal writes v, in units of 10^-scale, with scale decimals.
func formatDecimal(v *big.Int, scale int) string {
	s := v.Text(10)
	sign := ""
	if v.Sign() < 0 {
		sign, s = "-", s[1:]
	}
	if scale == 0 {
		return sign + s
	}
	if len(s) <= scale {
		s = strings.Repeat("0", scale-len(s)+1) + s
	}
	return sign + s[:len(s)-scale] + "." + s[len(s)-scale:]
}

// decimalFloat returns v, in units of 10^-scale, as the nearest float.
func decimalFloat(v *big.Int, scale int) float64 {
	f, _ := strconv.ParseFloat(formatDecimal(v, scale), 64)
	return f
}
