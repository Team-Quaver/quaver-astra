package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// Assistive technology learns how far the keys move the value of the
// color picker's square and sliders, a number input, the segments of a
// time input and a split's divider, as of the other ranges
// (TestRangeSteps).
func TestValueControlSteps(t *testing.T) {
	color := NewSignal(style.RGB(200, 100, 50))
	num, dec := NewSignal(5.0), NewSignal("1.50")
	tm := NewSignal(time.Date(2026, 1, 2, 9, 30, 0, 0, time.UTC))
	size := NewSignal[float32](120)
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start), style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ColorPicker(color)
			NumberInput(num, 0, 10, 0.5).Label("count")
			DecimalInput(dec, "0", "", "0.05").Label("amount")
			TimeInput(tm)
			Split(size, func() { Text("left") }, func() { Text("right") }).Style(style.Width(300), style.Height(60))
		})
	}, 500, 900)
	tree := tt.accessTree()
	steps := map[string]float64{}
	for _, n := range tree.Nodes {
		if n.Max > n.Min {
			steps[n.Label] = n.Step
		}
	}
	for label, want := range map[string]float64{
		"Saturation and brightness": 1, // its saturation, 0 to 100
		"Hue":                       3.6,
		"Opacity":                   0.01,
		"count":                     0.5,
		"amount":                    0.05,
		"hours":                     1,
		"minutes":                   1,
		"Divider":                   splitStep,
	} {
		if got, ok := steps[label]; !ok || got != want {
			t.Errorf("%s: step %v (shown %v), want %v", label, got, ok, want)
		}
	}
}
