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

func numberTester(v *Signal[float64], lo, hi, step float64) *Tester {
	return NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(8), style.Align(style.Start)).Children(func() {
			NumberInput(v, lo, hi, step).Label("Count")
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
