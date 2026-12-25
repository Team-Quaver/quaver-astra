package ui

import (
	"math"
	"testing"

	"github.com/egoist/mygo/style"
)

// inputIn returns the text input inside the element labeled s.
func inputIn(t *testing.T, tt *Tester, s string) *textEdit {
	t.Helper()
	var found *textEdit
	var walk func(nodeID)
	walk = func(id nodeID) {
		for c := tt.e.n(id).first; c != 0 && found == nil; c = tt.e.n(c).next {
			if x := tt.e.ext[c]; x != nil {
				if ed, ok := x.widget.(*textEdit); ok {
					found = ed
					return
				}
			}
			walk(c)
		}
	}
	id := tt.find(s)
	if id == 0 {
		t.Fatalf("no element labeled %q", s)
	}
	walk(id)
	if found == nil {
		t.Fatalf("no text input in %q", s)
	}
	return found
}

// retype focuses the input in the element labeled s and replaces its text
// with text.
func retype(t *testing.T, tt *Tester, s, text string) {
	t.Helper()
	ed := inputIn(t, tt, s)
	tt.e.setFocus(ed.id, false)
	tt.Frame()
	tt.Key(Cmd, KeyA)
	if text == "" {
		tt.Key(0, KeyBackspace)
		return
	}
	tt.Type(text)
}

// disabled reports whether the element labeled s is disabled.
func disabled(tt *Tester, s string) bool {
	id := tt.find(s)
	return id != 0 && tt.e.n(id).flags&flagDisabled != 0
}

func numberTester(v *Signal[float64], lo, hi, step float64, options ...NumberInputOptions) *Tester {
	return NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(8), style.Align(style.Start)).Children(func() {
			NumberInput(v, lo, hi, step, options...).Label("Count")
			TextInput(NewSignal("")).Label("Note")
		})
	}, 400, 120)
}

func TestNumberInput(t *testing.T) {
	v := NewSignal(5.0)
	tt := numberTester(v, 0, 10, 0.5)
	if err := tt.Click("Increase"); err != nil {
		t.Fatal(err)
	}
	tt.Click("Decrease")
	tt.Click("Decrease")
	if v.Peek() != 4.5 {
		t.Errorf("one step up and two down from 5: %v", v.Peek())
	}
	retype(t, tt, "Count", "7.5")
	if v.Peek() != 7.5 {
		t.Errorf("typed 7.5: %v", v.Peek())
	}
	tt.Key(Cmd, KeyA)
	tt.Type("12")
	if v.Peek() != 7.5 {
		t.Errorf("12 is out of range, yet the value is %v", v.Peek())
	}
	tt.Key(0, KeyUp)
	if v.Peek() != 8 {
		t.Errorf("Up from 7.5: %v", v.Peek())
	}
	for range 5 {
		tt.Key(0, KeyUp)
	}
	if v.Peek() != 10 || !disabled(tt, "Increase") {
		t.Errorf("Up past the top: %v, Increase disabled %v", v.Peek(), disabled(tt, "Increase"))
	}
}

// A bound with more decimals than step's keeps the value in range:
// rounded to the step's decimals, 2.5 would be 3.
func TestNumberInputKeepsInsideFractionalBounds(t *testing.T) {
	v := NewSignal(2.0)
	tt := numberTester(v, -2.5, 2.5, 1)
	ed := inputIn(t, tt, "Count")
	retype(t, tt, "Count", "2")
	tt.Key(0, KeyUp)
	if v.Peek() != 2 || ed.text != "2" || !disabled(tt, "Increase") {
		t.Errorf("Up from 2 below 2.5: %v, showing %q, Increase disabled %v", v.Peek(), ed.text, disabled(tt, "Increase"))
	}
	tt.Key(Cmd, KeyA)
	tt.Type("2.5")
	if v.Peek() != 2 {
		t.Errorf("typed 2.5 below 2.5: %v", v.Peek())
	}
	v.Set(-2)
	tt.Frame()
	tt.Key(0, KeyDown)
	if v.Peek() != -2 || ed.text != "-2" || !disabled(tt, "Decrease") {
		t.Errorf("Down from -2 above -2.5: %v, showing %q", v.Peek(), ed.text)
	}
}

// Bounds on step's decimals that floating point puts a hair off, as 0.29
// times 100 (28.999…), keep the buttons stepping to them.
func TestNumberInputButtonsReachBoundsOnStep(t *testing.T) {
	v := NewSignal(0.28)
	tt := numberTester(v, 0.07, 0.29, 0.01)
	if disabled(tt, "Increase") {
		t.Errorf("Increase at 0.28 below 0.29 is disabled")
	}
	tt.Click("Increase")
	if v.Peek() != 0.29 {
		t.Errorf("Increase from 0.28: %v", v.Peek())
	}
	v.Set(0.08)
	tt.Frame()
	tt.Click("Decrease")
	if v.Peek() != 0.07 {
		t.Errorf("Decrease from 0.08: %v", v.Peek())
	}
}

// A value the app sets replaces what was typed; one typed shows as typed
// until the focus goes.
func TestNumberInputShowsWhatTheAppSets(t *testing.T) {
	v := NewSignal(300.0)
	tt := numberTester(v, 0, 1000, 0.5)
	ed := inputIn(t, tt, "Count")
	if ed.text != "300.0" {
		t.Fatalf("300 shows as %q", ed.text)
	}
	v.Set(512)
	tt.Frame()
	if ed.text != "512.0" {
		t.Errorf("the app set 512, the input shows %q", ed.text)
	}
	retype(t, tt, "Count", "7.")
	if v.Peek() != 7 || ed.text != "7." {
		t.Fatalf("typed 7.: %v, showing %q", v.Peek(), ed.text)
	}
	tt.Type("5")
	if v.Peek() != 7.5 || ed.text != "7.5" {
		t.Errorf("typed 5 after 7.: %v, showing %q", v.Peek(), ed.text)
	}
	v.Set(128)
	tt.Frame()
	if ed.text != "128.0" || tt.e.focused != ed.id {
		t.Errorf("the app set 128 as the input is typed in: it shows %q", ed.text)
	}
	tt.Key(Cmd, KeyA)
	tt.Type("3.25")
	tt.Click("Note")
	// Rounded to step's decimals.
	if v.Peek() != 3.3 || ed.text != "3.3" {
		t.Errorf("typed 3.25, then the focus went: %v, showing %q", v.Peek(), ed.text)
	}
}

// KeepPrecision keeps what is typed as the float64 it parses to, instead
// of rounding it to the step's decimals, while the step still moves it.
func TestNumberInputKeepPrecision(t *testing.T) {
	v := NewSignal(2.0)
	tt := numberTester(v, 0, 10, 0.1, NumberInputOptions{KeepPrecision: true})
	ed := inputIn(t, tt, "Count")
	if ed.text != "2.0" {
		t.Fatalf("2 shows as %q", ed.text)
	}
	retype(t, tt, "Count", "0.375")
	if v.Peek() != 0.375 || ed.text != "0.375" {
		t.Fatalf("typed 0.375: %v, showing %q", v.Peek(), ed.text)
	}
	tt.Key(0, KeyUp)
	if v.Peek() != 0.475 || ed.text != "0.475" {
		t.Errorf("Up from 0.375: %v, showing %q", v.Peek(), ed.text)
	}
	tt.Click("Decrease")
	if v.Peek() != 0.375 || ed.text != "0.375" {
		t.Errorf("Decrease from 0.475: %v, showing %q", v.Peek(), ed.text)
	}
	tt.Click("Note")
	if v.Peek() != 0.375 || ed.text != "0.375" {
		t.Errorf("0.375 once the focus went: %v, showing %q", v.Peek(), ed.text)
	}
	retype(t, tt, "Count", "1.625")
	if v.Peek() != 1.625 {
		t.Fatalf("typed 1.625: %v", v.Peek())
	}
	tt.Click("Increase")
	if v.Peek() != 1.725 || ed.text != "1.725" {
		t.Errorf("Increase from 1.625: %v, showing %q", v.Peek(), ed.text)
	}
	// An app-set value shows in full, padded to at least the step's decimals.
	v.Set(512)
	tt.Frame()
	if ed.text != "512.0" {
		t.Errorf("the app set 512, the input shows %q", ed.text)
	}
	// Out of range leaves the value as it was, shown again once the focus goes.
	retype(t, tt, "Count", "-5")
	if v.Peek() != 512 {
		t.Errorf("-5 is out of range, yet the value is %v", v.Peek())
	}
	tt.Click("Note")
	if ed.text != "512.0" {
		t.Errorf("after -5 and blur, showing %q", ed.text)
	}
	// Steps smaller than a billionth keep their decimals too.
	tiny := NewSignal(1e-13)
	small := numberTester(tiny, 0, 1e-11, 1e-13, NumberInputOptions{KeepPrecision: true})
	retype(t, small, "Count", "0.0000000000001")
	small.Key(0, KeyUp)
	if tiny.Peek() != 2e-13 || inputIn(t, small, "Count").text != "0.0000000000002" {
		t.Errorf("Up from 1e-13 by 1e-13: %v, showing %q", tiny.Peek(), inputIn(t, small, "Count").text)
	}
	// Stepping past 10^22 decimals or with high-precision floats still rounds off float noise.
	f := newNumberFit(0, 1e6, 0.1)
	f.keep = true
	if got := f.step(1e-25, 3e-25); got != 4e-25 {
		t.Errorf("step(1e-25, 3e-25) = %v, want 4e-25", got)
	}
	if got := f.step(1000.000000000001, 0.1); got != 1000.100000000001 {
		t.Errorf("step(1000.000000000001, 0.1) = %v, want 1000.100000000001", got)
	}
	// Non-finite values format without trailing decimal padding.
	if got := f.format(math.NaN()); got != "NaN" {
		t.Errorf("format(NaN) = %q", got)
	}
	if got := f.format(math.Inf(1)); got != "+Inf" {
		t.Errorf("format(+Inf) = %q", got)
	}
	if got := f.format(math.Copysign(0, -1)); got != "0.0" {
		t.Errorf("format(-0) = %q", got)
	}
	// Two-decimal step pads shorter values on blur while keeping finer ones.
	two := NewSignal(2.5)
	twoTT := numberTester(two, 0, 10, 0.05, NumberInputOptions{KeepPrecision: true})
	twoEd := inputIn(t, twoTT, "Count")
	if twoEd.text != "2.50" {
		t.Errorf("initial 2.5 with step 0.05 shows as %q", twoEd.text)
	}
	retype(t, twoTT, "Count", "2.512")
	twoTT.Click("Note")
	if two.Peek() != 2.512 || twoEd.text != "2.512" {
		t.Errorf("typed 2.512 and blur: %v, showing %q", two.Peek(), twoEd.text)
	}
	retype(t, twoTT, "Count", "2.5")
	twoTT.Click("Note")
	if two.Peek() != 2.5 || twoEd.text != "2.50" {
		t.Errorf("typed 2.5 and blur: %v, showing %q", two.Peek(), twoEd.text)
	}
}

// KeepPrecision bounds keep their own decimals: 2.5 with a step of 1 is
// reachable, and a step past a bound stops at the bound itself.
func TestNumberInputKeepPrecisionBounds(t *testing.T) {
	v := NewSignal(2.0)
	tt := numberTester(v, -2.5, 2.5, 1, NumberInputOptions{KeepPrecision: true})
	retype(t, tt, "Count", "2.5")
	if v.Peek() != 2.5 || !disabled(tt, "Increase") {
		t.Errorf("typed 2.5 at the top: %v, Increase disabled %v", v.Peek(), disabled(tt, "Increase"))
	}
	tt.Key(0, KeyUp)
	if v.Peek() != 2.5 {
		t.Errorf("Up at 2.5: %v", v.Peek())
	}
	retype(t, tt, "Count", "-2.5")
	if v.Peek() != -2.5 || !disabled(tt, "Decrease") {
		t.Errorf("typed -2.5 at the bottom: %v, Decrease disabled %v", v.Peek(), disabled(tt, "Decrease"))
	}
	retype(t, tt, "Count", "2")
	tt.Key(0, KeyUp)
	if v.Peek() != 2.5 || !disabled(tt, "Increase") {
		t.Errorf("Up from 2 with step 1: %v, Increase disabled %v", v.Peek(), disabled(tt, "Increase"))
	}
}

func decimalTester(v *Signal[string], lo, hi, step string) *Tester {
	return NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(8), style.Align(style.Start)).Children(func() {
			DecimalInput(v, lo, hi, step).Label("Amount")
			TextInput(NewSignal("")).Label("Note")
		})
	}, 400, 120)
}

// invalid reports whether the decimal input labeled s shows its text is
// wrong.
func invalid(t *testing.T, tt *Tester, s string) bool {
	ed := inputIn(t, tt, s)
	return tt.e.style(ed.id).BorderColor == style.Palette.Danger
}

func TestDecimalInputExact(t *testing.T) {
	// A float64 holds 90071992547409.94 here.
	v := NewSignal("0.00")
	tt := decimalTester(v, "0", "1000000000000000", "0.01")
	retype(t, tt, "Amount", "90071992547409.93")
	if v.Peek() != "90071992547409.93" {
		t.Fatalf("typed 90071992547409.93: %q", v.Peek())
	}
	tt.Key(0, KeyUp)
	if v.Peek() != "90071992547409.94" {
		t.Errorf("Up: %q", v.Peek())
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyDown)
	if v.Peek() != "90071992547409.92" {
		t.Errorf("Down twice: %q", v.Peek())
	}
	// Assistive technology reads the value as its text, exactly, and the
	// step the keys move it by.
	if n := decimalNode(t, tt, "Amount"); n.Value != "90071992547409.92" || n.Step != 0.01 || n.Min != 0 || n.Max != 1e15 {
		t.Errorf("the input: %+v", n)
	}
}

func TestDecimalInputDecimals(t *testing.T) {
	v := NewSignal("1.00")
	tt := decimalTester(v, "", "", "0.01")
	ed := inputIn(t, tt, "Amount")
	// Zeros past the step's decimals round nothing.
	retype(t, tt, "Amount", "1.500")
	if v.Peek() != "1.50" || ed.text != "1.500" || invalid(t, tt, "Amount") {
		t.Fatalf("typed 1.500: %q, showing %q", v.Peek(), ed.text)
	}
	tt.Click("Note")
	if ed.text != "1.50" {
		t.Errorf("once the focus went: %q", ed.text)
	}
	for _, c := range []struct{ typed, want string }{
		{"1,234.5", "1234.50"},
		{"-12,345,678", "-12345678.00"},
		{"+.5", "0.50"},
		{" 7 ", "7.00"},
	} {
		retype(t, tt, "Amount", c.typed)
		if v.Peek() != c.want {
			t.Errorf("typed %q: %q", c.typed, v.Peek())
		}
	}
	// A third decimal would round: the value stays, and the input shows
	// it is wrong until it is corrected, after the focus went too.
	retype(t, tt, "Amount", "1.005")
	if v.Peek() != "7.00" || !invalid(t, tt, "Amount") {
		t.Errorf("1.005: %q, invalid %v", v.Peek(), invalid(t, tt, "Amount"))
	}
	tt.Click("Note")
	if ed.text != "1.005" || !invalid(t, tt, "Amount") {
		t.Errorf("once the focus went: %q, invalid %v", ed.text, invalid(t, tt, "Amount"))
	}
	retype(t, tt, "Amount", "1.01")
	if v.Peek() != "1.01" || invalid(t, tt, "Amount") {
		t.Errorf("corrected: %q", v.Peek())
	}
	for _, s := range []string{"abc", "1,2", "1.2.3", "1e3", "-", "12,34.5", "1 000"} {
		retype(t, tt, "Amount", s)
		if v.Peek() != "1.01" || !invalid(t, tt, "Amount") {
			t.Errorf("typed %q: %q, invalid %v", s, v.Peek(), invalid(t, tt, "Amount"))
		}
	}
	// Nothing typed leaves the value, shown again once the focus goes.
	retype(t, tt, "Amount", "")
	if v.Peek() != "1.01" || invalid(t, tt, "Amount") {
		t.Errorf("emptied: %q", v.Peek())
	}
	tt.Click("Note")
	if ed.text != "1.01" {
		t.Errorf("emptied, then the focus went: %q", ed.text)
	}
}

func TestDecimalInputBounds(t *testing.T) {
	v := NewSignal("50.00")
	tt := decimalTester(v, "0", "100", "0.01")
	for _, c := range []struct{ typed, msg string }{
		{"100.01", "Enter 100.00 or less"},
		{"-0.01", "Enter 0.00 or more"},
	} {
		retype(t, tt, "Amount", c.typed)
		if n := decimalNode(t, tt, "Amount"); v.Peek() != "50.00" || !invalid(t, tt, "Amount") || n.Description != c.msg {
			t.Errorf("typed %q: %q, %+v", c.typed, v.Peek(), n)
		}
	}
	v.Set("99.99")
	tt.Frame()
	tt.Click("Increase")
	if v.Peek() != "100.00" || !disabled(tt, "Increase") {
		t.Errorf("Increase from 99.99: %q, disabled %v", v.Peek(), disabled(tt, "Increase"))
	}
	// "" is no limit, which assistive technology reads as infinite.
	w := NewSignal("0")
	tt = decimalTester(w, "", "", "1")
	retype(t, tt, "Amount", "-123456789012345678901234567890")
	if w.Peek() != "-123456789012345678901234567890" {
		t.Errorf("no limits: %q", w.Peek())
	}
	if n := decimalNode(t, tt, "Amount"); !math.IsInf(n.Min, -1) || !math.IsInf(n.Max, 1) || n.Step != 1 {
		t.Errorf("no limits: %+v", n)
	}
	// One limit.
	x := NewSignal("5.0")
	tt = decimalTester(x, "", "10.0", "0.5")
	retype(t, tt, "Amount", "10.5")
	if n := decimalNode(t, tt, "Amount"); x.Peek() != "5.0" || n.Description != "Enter 10.0 or less" {
		t.Errorf("above the top: %q, %+v", x.Peek(), n)
	}
	retype(t, tt, "Amount", "-1000000000.5")
	if x.Peek() != "-1000000000.5" {
		t.Errorf("no bottom: %q", x.Peek())
	}
}

func TestDecimalInputWholeNumbers(t *testing.T) {
	v := NewSignal("3")
	tt := decimalTester(v, "1", "99", "1")
	retype(t, tt, "Amount", "4.0")
	if v.Peek() != "4" {
		t.Errorf("typed 4.0: %q", v.Peek())
	}
	retype(t, tt, "Amount", "4.5")
	if v.Peek() != "4" || !invalid(t, tt, "Amount") {
		t.Errorf("typed 4.5: %q", v.Peek())
	}
}

// The field and the step buttons are as tall as the row, whatever height the
// app gives it, even one below the field's own.
func TestNumberInputPartsMatchTheRowHeight(t *testing.T) {
	v := NewSignal(5.0)
	for _, h := range []float32{26, 40, 60} {
		tt := NewTester(func() {
			Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
				NumberInput(v, 0, 10, 1).Label("Count").Style(style.Height(h))
			})
		}, 400, 160)
		row := tt.find("Count")
		for child := tt.e.n(row).first; child != 0; child = tt.e.n(child).next {
			if got := tt.e.windowRect(tt.e.shownBox(child)).H; got != h {
				t.Fatalf("row height %v: a part is %v tall", h, got)
			}
		}
	}
}

// NumberInput and DecimalInput expose their text input and step buttons
// so callers can style, relabel, hide, remove, or focus them.
func TestNumberInputParts(t *testing.T) {
	cases := []struct {
		name  string
		build func(onSubmit func()) (*NumberInputElement, func() string)
		typed string
		want  string
		up    string
		down  string
	}{
		{
			name: "NumberInput",
			build: func(onSubmit func()) (*NumberInputElement, func() string) {
				v := NewSignal(5.0)
				n := NumberInput(v, 0, 10, 1)
				n.Input().OnSubmit(onSubmit)
				return n, func() string { return formatNum(v.Peek()) }
			},
			typed: "7",
			want:  "7",
			up:    "8",
			down:  "7",
		},
		{
			name: "DecimalInput",
			build: func(onSubmit func()) (*NumberInputElement, func() string) {
				v := NewSignal("5.00")
				n := DecimalInput(v, "0", "10", "1.00")
				n.Input().OnSubmit(onSubmit)
				return n, v.Peek
			},
			typed: "7",
			want:  "7.00",
			up:    "8.00",
			down:  "7.00",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			submits := 0
			var ctrl *NumberInputElement
			var read func() string
			tt := NewTester(func() {
				Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
					ctrl, read = tc.build(func() { submits++ })
					ctrl.Label("Qty").Style(style.Gap(12)).AutoFocus()
					ctrl.Input().Style(style.Width(120), style.Height(36))
					ctrl.Decrease().Label("Less").Style(style.Width(40))
					ctrl.Increase().Label("More").Style(style.Width(44))
				})
			}, 400, 120)

			// AutoFocus focuses the inner input.
			if tt.e.focused != ctrl.Input().id {
				t.Fatalf("AutoFocus did not focus the inner input: focused=%v want=%v", tt.e.focused, ctrl.Input().id)
			}
			tt.Key(Cmd, KeyA)
			tt.Type(tc.typed)
			if got := read(); got != tc.want {
				t.Fatalf("typed %q: value = %q, want %q", tc.typed, got, tc.want)
			}
			tt.Key(0, KeyEnter)
			if submits != 1 {
				t.Fatalf("OnSubmit ran %d times, want 1", submits)
			}

			// Custom widths and row gap apply cleanly over the base styles.
			inBox := ctrl.Input().Bounds()
			decBox := ctrl.Decrease().Bounds()
			incBox := ctrl.Increase().Bounds()
			if inBox.W != 120 || inBox.H != 36 {
				t.Errorf("input bounds = %gx%g, want 120x36", inBox.W, inBox.H)
			}
			if decBox.W != 40 || incBox.W != 44 {
				t.Errorf("step button widths = %g, %g, want 40, 44", decBox.W, incBox.W)
			}
			if gap := decBox.X - (inBox.X + inBox.W); gap != 12 {
				t.Errorf("row gap = %g, want 12", gap)
			}

			// Relabeled buttons still step the value.
			if err := tt.Click("More"); err != nil {
				t.Fatal(err)
			}
			if got := read(); got != tc.up {
				t.Errorf("after More: %q, want %q", got, tc.up)
			}
			if err := tt.Click("Less"); err != nil {
				t.Fatal(err)
			}
			if got := read(); got != tc.down {
				t.Errorf("after Less: %q, want %q", got, tc.down)
			}

			// Focus() focuses the inner input after focus moved away.
			tt.e.setFocus(0, false)
			ctrl.Focus()
			tt.Frame()
			if tt.e.focused != ctrl.Input().id {
				t.Errorf("Focus() did not focus the inner input")
			}

			// Step buttons can be hidden or removed.
			ctrl.Decrease().Hidden(true)
			ctrl.Increase().Remove()
			tt.Frame()
			if tt.find("More") != 0 {
				t.Errorf("removed Increase button still present")
			}
			if err := tt.Click("Less"); err == nil {
				t.Errorf("hidden Decrease button was still clickable")
			}
			if got := ctrl.Bounds().W; got != inBox.W {
				t.Errorf("row width with both step buttons gone = %g, want %g", got, inBox.W)
			}
		})
	}
}

func formatNum(v float64) string {
	return newNumberFit(0, 10, 1).format(v)
}

// Disabling a NumberInput or DecimalInput switches the inner input's
// cursor from CursorText to CursorDefault, even while the pointer rests
// over it, and an explicit Disabled cursor style on Input overrides it.
func TestNumberInputDisabledCursor(t *testing.T) {
	for _, tc := range []struct {
		name  string
		build func(disabled *Signal[bool], custom bool) *NumberInputElement
	}{
		{
			name: "NumberInput",
			build: func(disabled *Signal[bool], custom bool) *NumberInputElement {
				n := NumberInput(NewSignal(5.0), 0, 10, 1).Label("Count").Disabled(disabled)
				if custom {
					n.Input().Style(style.Disabled(style.Cursor(style.CursorNotAllowed)))
				}
				return n
			},
		},
		{
			name: "DecimalInput",
			build: func(disabled *Signal[bool], custom bool) *NumberInputElement {
				n := DecimalInput(NewSignal("5.00"), "0", "10", "0.01").Label("Price").Disabled(disabled)
				if custom {
					n.Input().Style(style.Disabled(style.Cursor(style.CursorNotAllowed)))
				}
				return n
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dis := NewSignal(false)
			var ctrl *NumberInputElement
			tt := NewTester(func() {
				Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
					ctrl = tc.build(dis, false)
				})
			}, 300, 100)
			r := ctrl.Input().Bounds()
			center := Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
			tt.MoveTo(center)
			if got := tt.Cursor(); got != style.CursorText {
				t.Fatalf("enabled input cursor = %v, want CursorText", got)
			}
			// Disabling while hovered updates the cursor immediately.
			dis.Set(true)
			tt.Frame()
			if got := tt.Cursor(); got != style.CursorDefault {
				t.Fatalf("disabled input cursor while resting = %v, want CursorDefault", got)
			}
			// Moving away and back keeps CursorDefault.
			tt.MoveTo(Point{X: 290, Y: 90})
			tt.MoveTo(center)
			if got := tt.Cursor(); got != style.CursorDefault {
				t.Fatalf("disabled input cursor on re-hover = %v, want CursorDefault", got)
			}
			// Re-enabling while hovered restores CursorText.
			dis.Set(false)
			tt.Frame()
			if got := tt.Cursor(); got != style.CursorText {
				t.Fatalf("re-enabled input cursor = %v, want CursorText", got)
			}

			// A custom Disabled cursor on Input overrides the default.
			disCustom := NewSignal(true)
			tt2 := NewTester(func() {
				Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
					ctrl = tc.build(disCustom, true)
				})
			}, 300, 100)
			r2 := ctrl.Input().Bounds()
			tt2.MoveTo(Point{X: r2.X + r2.W/2, Y: r2.Y + r2.H/2})
			if got := tt2.Cursor(); got != style.CursorNotAllowed {
				t.Fatalf("custom disabled cursor = %v, want CursorNotAllowed", got)
			}
		})
	}
}

// TestNumberInputNoNegativeZero: a number typed just below zero rounds to
// 0, not -0, so the input shows "0" or "0.0" once it loses the focus, as
// it does with KeepPrecision. Clamping to a fractional negative bound that
// rounds to zero and formatting an app-set -0 avoid "-0" too.
func TestNumberInputNoNegativeZero(t *testing.T) {
	for _, c := range []struct {
		lo    float64
		step  float64
		typed string
		want  string
	}{
		{-5, 0.1, "-0.01", "0.0"},
		{-5, 1, "-0.4", "0"},
		{-5, 1, "-0", "0"},
		{-0.5, 1, "-0.5", "0"},
	} {
		v := NewSignal(3.0)
		tt := numberTester(v, c.lo, 5, c.step)
		ed := inputIn(t, tt, "Count")
		retype(t, tt, "Count", c.typed)
		tt.Focus("Note")
		tt.Frame()
		if math.Signbit(v.Peek()) || ed.text != c.want {
			t.Errorf("lo %v, step %v, typed %q: value %v (sign bit %v), shows %q, want 0 shown as %q",
				c.lo, c.step, c.typed, v.Peek(), math.Signbit(v.Peek()), ed.text, c.want)
		}
	}
	v := NewSignal(math.Copysign(0, -1))
	tt := numberTester(v, -5, 5, 0.1)
	if got := inputIn(t, tt, "Count").text; got != "0.0" {
		t.Errorf("initial -0 with step 0.1 shows %q, want \"0.0\"", got)
	}
}
