package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"

	"github.com/egoist/mygo/style"
)

// TestRangesNameNoValueText checks that the ranges of ui leave their
// value text (aria-valuetext, AccessNode.Value) empty, which every
// backend reads beside the number as a text the app gave (macOS's
// AXValueDescription, UIA's Value pattern): the number is Now, and an
// app gives a text with Access.
func TestRangesNameNoValueText(t *testing.T) {
	v, n := NewSignal(3.0), NewSignal(2)
	tt := NewTester(func() {
		Column().Children(func() {
			Slider(v, 0, 10).Label("Slider")
			SliderBase(v, 0, 10).Label("Base").Style(style.Width(100), style.Height(20))
			Stepper(v, 0, 10, 1).Label("Stepper")
			Meter(v, 0, 10, nil).Label("Meter")
			Rating(n, 5).Label("Rating")
			Slider(v, 0, 10).Label("Volume").access(func(n *platform.AccessNode) { n.Value = "3 percent" })
		})
	}, 400, 400)
	tt.Frame()
	want := map[string]string{"Slider": "", "Base": "", "Stepper": "", "Meter": "", "Rating": "", "Volume": "3 percent"}
	found := 0
	for _, an := range tt.accessTree().Nodes {
		w, ok := want[an.Label]
		if !ok || !an.Role.Ranged() {
			continue
		}
		found++
		if an.Value != w {
			t.Errorf("%s's value text is %q, want %q", an.Label, an.Value, w)
		}
		if an.Label != "Rating" && an.Now != 3 {
			t.Errorf("%s's value is %v, want 3", an.Label, an.Now)
		}
	}
	if found != len(want) {
		t.Fatalf("found %d of the %d ranges", found, len(want))
	}
}
