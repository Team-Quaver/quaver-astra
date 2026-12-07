package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestDisabledColorsKeepInputAndAccessibilitySemantics: a disabled
// button fades unless DimDisabled(false) keeps its colors, and either
// way takes no click, no focus from Tab and no press of assistive
// technology, which reads it as disabled. (An element of the app's, as a
// base, shows its own Disabled style, as Element.Disabled says.)
func TestDisabledColorsKeepInputAndAccessibilitySemantics(t *testing.T) {
	for _, dim := range []bool{true, false} {
		clicks := 0
		tt := NewTester(func() {
			Column().Style(style.Padding(10), style.Gap(4), style.Align(style.Start)).Children(func() {
				PrimaryButton("Disabled").Disabled(true).DimDisabled(dim).OnClick(func() { clicks++ })
				Button("Enabled")
			})
		}, 140, 140)
		r := box(t, tt, "Disabled")
		if px := tt.Image().RGBAAt(int(r.X+3), int(r.Y+r.H/2)); !sameColor(tt, r.X+3, r.Y+r.H/2, style.Palette.Accent) != dim {
			t.Fatalf("DimDisabled(%v): the disabled button's face is %v", dim, px)
		}
		tt.Click("Disabled")
		if clicks != 0 || tt.Focused("Disabled") {
			t.Fatalf("DimDisabled(%v): the disabled button took the click", dim)
		}
		tt.Key(0, KeyTab)
		if !tt.Focused("Enabled") {
			t.Fatalf("DimDisabled(%v): Tab did not pass over the disabled button", dim)
		}
		n := accessNode(t, tt.Access(), platform.RoleButton, "Disabled")
		if n.States&platform.AccessDisabled == 0 {
			t.Fatalf("DimDisabled(%v): the disabled button is not disabled to assistive technology", dim)
		}
		tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessPress})
		if clicks != 0 {
			t.Fatalf("DimDisabled(%v): assistive technology clicked the disabled button", dim)
		}
	}
}
