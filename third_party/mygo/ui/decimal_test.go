package ui

import (
	"math/big"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// decimalNode returns the access node of the text input of the decimal
// input labeled s.
func decimalNode(t *testing.T, tt *Tester, s string) platform.AccessNode {
	t.Helper()
	return accessNode(t, tt.accessTree(), RoleTextField, s)
}

func TestDecimalInputSteps(t *testing.T) {
	v := NewSignal("0.75")
	tt := decimalTester(v, "0", "1", "0.25")
	accessOn(tt)
	retype(t, tt, "Amount", "0.75")
	tt.Key(0, KeyUp)
	if v.Peek() != "1.00" {
		t.Errorf("Up from 0.75: %q", v.Peek())
	}
	tt.Key(0, KeyUp)
	if v.Peek() != "1.00" {
		t.Errorf("Up past the top: %q", v.Peek())
	}
	// At the top, the button stepping up is disabled.
	if !disabled(tt, "Increase") {
		t.Error("Increase is enabled at the top")
	}
	for range 5 {
		tt.Key(0, KeyDown)
	}
	if v.Peek() != "0.00" {
		t.Errorf("Down past the bottom: %q", v.Peek())
	}
	if n := decimalNode(t, tt, "Amount"); n.Value != "0.00" || n.Now != 0 || n.Min != 0 || n.Max != 1 {
		t.Errorf("at the bottom: %+v", n)
	}
	if err := tt.Click("Increase"); err != nil {
		t.Fatal(err)
	}
	tt.Click("Increase")
	tt.Click("Decrease")
	if v.Peek() != "0.25" {
		t.Errorf("two steps up and one down from 0: %q", v.Peek())
	}
	// A step replaces what is wrong with the value stepped.
	retype(t, tt, "Amount", "0.333")
	tt.Key(0, KeyUp)
	if ed := inputIn(t, tt, "Amount"); v.Peek() != "0.50" || ed.text != "0.50" || invalid(t, tt, "Amount") {
		t.Errorf("Up from 0.333 mistyped: %q, showing %q", v.Peek(), ed.text)
	}
	// Steps from nothing start at 0.
	e := NewSignal("")
	tt = decimalTester(e, "", "", "0.1")
	tt.Click("Increase")
	if e.Peek() != "0.1" {
		t.Errorf("Increase from nothing: %q", e.Peek())
	}
}

// What the app sets replaces what was typed, and is never rounded:
// shown as it is, and marked when it is wrong.
func TestDecimalInputAppSets(t *testing.T) {
	v := NewSignal("1.00")
	tt := decimalTester(v, "0", "", "0.01")
	accessOn(tt)
	ed := inputIn(t, tt, "Amount")
	retype(t, tt, "Amount", "1.005")
	// The app sets the value while the mistyped text has the focus.
	tt.e.handle(func() { v.Set("2.5") })
	tt.Frame()
	if n := decimalNode(t, tt, "Amount"); ed.text != "2.50" || n.States&platform.AccessInvalid != 0 || invalid(t, tt, "Amount") {
		t.Errorf("the app set 2.5: showing %q, %+v", ed.text, n)
	}
	if v.Peek() != "2.5" {
		t.Errorf("showing the app's value changed it: %q", v.Peek())
	}
	tt.e.handle(func() { v.Set("3.141") })
	tt.Frame()
	if n := decimalNode(t, tt, "Amount"); ed.text != "3.141" || n.States&platform.AccessInvalid == 0 || v.Peek() != "3.141" {
		t.Errorf("the app set 3.141: showing %q, value %q, %+v", ed.text, v.Peek(), n)
	}
	tt.e.handle(func() { v.Set("-1.00") })
	tt.Frame()
	if n := decimalNode(t, tt, "Amount"); ed.text != "-1.00" || n.Description != "Enter 0.00 or more" {
		t.Errorf("the app set -1.00: showing %q, %+v", ed.text, n)
	}
	tt.e.handle(func() { v.Set("") })
	tt.Frame()
	if n := decimalNode(t, tt, "Amount"); ed.text != "" || n.States&platform.AccessInvalid != 0 {
		t.Errorf("the app set nothing: showing %q, %+v", ed.text, n)
	}
}

// The value changes once for each number typed or stepped to: not for the
// same number written another way, nor one out of range.
func TestDecimalInputChanged(t *testing.T) {
	v := NewSignal("1.00")
	var changes []string
	tt := NewTester(func() {
		Watch(v.Get, func(s, _ string) { changes = append(changes, s) })
		Field("Amount", func() { DecimalInput(v, "0", "10", "0.01") })
	}, 300, 150)
	accessOn(tt)
	changes = nil
	retype := func(_ *testing.T, tt *Tester, _, s string) {
		tt.e.setFocus(nodeID(decimalNode(t, tt, "Amount").ID), false)
		tt.Frame()
		tt.Key(Cmd, KeyA)
		tt.Type(s)
	}
	retype(t, tt, "Amount", "2.5")
	if v.Peek() != "2.50" || len(changes) != 1 {
		t.Fatalf("typed 2.5: %q, changes %q", v.Peek(), changes)
	}
	tt.Frame()
	retype(t, tt, "Amount", "2.500")
	retype(t, tt, "Amount", "20")
	if v.Peek() != "2.50" || len(changes) != 1 {
		t.Errorf("2.500 and 20: %q, changes %q", v.Peek(), changes)
	}
	tt.Key(0, KeyUp)
	if v.Peek() != "2.51" || len(changes) != 2 {
		t.Errorf("Up: %q, changes %q", v.Peek(), changes)
	}
	tt.Click("Increase")
	if v.Peek() != "2.52" || len(changes) != 3 {
		t.Errorf("Increase: %q, changes %q", v.Peek(), changes)
	}
}

// A step that is not a positive decimal, or a bound with more decimals
// than it or not a decimal, panics.
func TestDecimalInputLimits(t *testing.T) {
	for _, c := range []struct{ lo, hi, step string }{
		{"0", "", "0"},
		{"0", "", "-0.01"},
		{"0", "", "a"},
		{"0.001", "", "0.01"},
		{"", "x", "1"},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%q, %q, %q did not panic", c.lo, c.hi, c.step)
				}
			}()
			NewTester(func() { DecimalInput(NewSignal(""), c.lo, c.hi, c.step) }, 200, 100)
		}()
	}
}

func TestParseDecimal(t *testing.T) {
	for _, c := range []struct {
		s     string
		scale int
		want  string // the units, "" for a fault
		fault decimalFault
	}{
		{"0", 2, "0", decimalFine},
		{"1.", 2, "100", decimalFine},
		{".5", 2, "50", decimalFine},
		{"-0.00", 2, "0", decimalFine},
		{"123,456.7", 1, "1234567", decimalFine},
		{"1.230000", 2, "123", decimalFine},
		{"1.231", 2, "", decimalTooExact},
		{"1.5", 0, "", decimalTooExact},
		{"", 2, "", decimalInvalid},
		{".", 2, "", decimalInvalid},
		{"-.", 2, "", decimalInvalid},
		{",123", 0, "", decimalInvalid},
		{"1234,567", 0, "", decimalInvalid},
		{"1,234,", 0, "", decimalInvalid},
		{"1.2,3", 2, "", decimalInvalid},
		{"--1", 0, "", decimalInvalid},
		{"١٢", 0, "", decimalInvalid},
	} {
		v, f := parseDecimal(c.s, c.scale)
		if f != c.fault || f == decimalFine && v.String() != c.want {
			t.Errorf("parseDecimal(%q, %d) = %v, %d; want %s, %d", c.s, c.scale, v, f, c.want, c.fault)
		}
	}
	for _, c := range []struct {
		v     int64
		scale int
		want  string
	}{{0, 2, "0.00"}, {5, 2, "0.05"}, {-5, 2, "-0.05"}, {-150, 2, "-1.50"}, {42, 0, "42"}, {123456, 3, "123.456"}} {
		if s := formatDecimal(big.NewInt(c.v), c.scale); s != c.want {
			t.Errorf("formatDecimal(%d, %d) = %q, want %q", c.v, c.scale, s, c.want)
		}
	}
}

// Outside a Field, what is wrong is marked, and said to assistive
// technology alone, with nowhere to show it.
func TestDecimalInputOutsideField(t *testing.T) {
	v := NewSignal("1.00")
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			DecimalInput(v, "0", "", "0.01").Label("Price")
		})
	}, 300, 100)
	accessOn(tt)
	retype(t, tt, "Price", "1.001")
	if n := decimalNode(t, tt, "Price"); v.Peek() != "1.00" || n.States&platform.AccessInvalid == 0 ||
		n.Description != "Use at most 2 decimal places" || tt.HasText("decimal places") {
		t.Errorf("typed 1.001: %q, %+v", v.Peek(), n)
	}
}
