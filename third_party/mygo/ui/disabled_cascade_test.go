package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestDisabledInside: as before 1.0, a disabled element shows at half
// its opacity with what is inside it, and what is inside it is disabled
// too: its Disabled styles apply, it shows no hover, and it takes no
// click, no Tab and no press of assistive technology. An element made
// inside one later is disabled as it mounts; one enabled again comes
// back. A Disabled style with an opacity of its own, DimDisabled(false)
// and the theme's DisableAutoDimming keep the opacity.
func TestDisabledInside(t *testing.T) {
	off, more := NewSignal(true), NewSignal(false)
	clicks := 0
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(4), style.Align(style.Start)).Children(func() {
			Box().Label("Block").Style(style.Width(30), style.Height(20), style.Background(style.RGB(0, 0, 0))).Disabled(true)
			Column().Label("Group").Disabled(off).Children(func() {
				Button("Inner").OnClick(func() { clicks++ }).Style(style.Disabled(style.TextColor(style.Palette.Danger)))
				Show(more, func() { Button("Later") })
			})
			Button("Own").Disabled(true)
			Box().Label("Faint").Style(style.Width(30), style.Height(20), style.Disabled(style.Opacity(0.3))).Disabled(true)
			Box().Label("Undimmed").Style(style.Width(30), style.Height(20)).Disabled(true).DimDisabled(false)
			Button("Enabled")
		})
	}, 300, 300)
	for label, want := range map[string]float32{"Block": 0.5, "Group": 0.5, "Inner": 1, "Own": 0.5, "Faint": 0.3, "Undimmed": 1, "Enabled": 1} {
		if o := opacityOf(tt, tt.find(label)); o != want {
			t.Errorf("%s paints at opacity %v, want %v", label, o, want)
		}
	}
	r := tt.e.windowRect(tt.e.shownBox(tt.find("Block")))
	if px := tt.Image().RGBAAt(int(r.X+5), int(r.Y+5)); px.R < 100 || px.R > 150 {
		t.Errorf("the disabled black block paints %v, want it half faded", px)
	}

	inner := tt.find("Inner")
	if tt.e.n(inner).state&stateDisabled == 0 || tt.e.style(inner).TextColor != style.Palette.Danger {
		t.Errorf("inside a disabled group: disabled %v, text %v", tt.e.n(inner).state&stateDisabled != 0, tt.e.style(inner).TextColor)
	}
	ir := tt.e.windowRect(tt.e.shownBox(inner))
	tt.MoveTo(Point{ir.X + 3, ir.Y + 3})
	if tt.e.n(inner).state&stateHover != 0 || tt.e.style(inner).Background != style.Palette.Surface {
		t.Errorf("inside a disabled group, hovered: background %v", tt.e.style(inner).Background)
	}
	tt.Click("Inner")
	if clicks != 0 || tt.Focused("Inner") {
		t.Errorf("inside a disabled group: clicks %d, focused %v", clicks, tt.Focused("Inner"))
	}
	tt.Key(0, KeyTab)
	if !tt.Focused("Enabled") {
		t.Error("Tab did not pass over the button inside the disabled group")
	}
	n := accessNode(t, tt.Access(), platform.RoleButton, "Inner")
	if n.States&platform.AccessDisabled == 0 {
		t.Error("the button inside the disabled group is not disabled to assistive technology")
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessPress})
	if clicks != 0 {
		t.Error("assistive technology clicked the button inside the disabled group")
	}

	handle(func() { more.Set(true) })
	tt.Frame()
	if later := tt.find("Later"); tt.e.n(later).state&stateDisabled == 0 {
		t.Error("a button made inside the disabled group is not disabled")
	}
	handle(func() { off.Set(false) })
	tt.Frame()
	for _, l := range []string{"Group", "Inner", "Later"} {
		id := tt.find(l)
		if tt.e.n(id).state&stateDisabled != 0 || opacityOf(tt, id) != 1 {
			t.Errorf("enabled again, %s: disabled %v, opacity %v", l, tt.e.n(id).state&stateDisabled != 0, opacityOf(tt, id))
		}
	}
	if tt.e.style(inner).TextColor == style.Palette.Danger {
		t.Error("enabled again, the button keeps its Disabled style")
	}
	tt.Click("Inner")
	if clicks != 1 {
		t.Errorf("enabled again, the button took %d clicks", clicks)
	}
}

// TestDisableAutoDimming: a theme with DisableAutoDimming keeps disabled
// elements at their opacity, in the window or in a Themed, as before 1.0.
func TestDisableAutoDimming(t *testing.T) {
	for _, window := range []bool{false, true} {
		var c *Context
		tt := NewTester(func() {
			c = Current()
			local := *LightTheme()
			local.DisableAutoDimming = !window
			Column().Children(func() {
				Themed(&local).Children(func() {
					Box().Label("Inside").Style(style.Width(20), style.Height(20)).Disabled(true)
				})
				Box().Label("Outside").Style(style.Width(20), style.Height(20)).Disabled(true)
			})
		}, 140, 140)
		th := *LightTheme()
		th.DisableAutoDimming = window
		handle(func() { c.SetTheme(&th) })
		tt.Frame()
		in, out := opacityOf(tt, tt.find("Inside")), opacityOf(tt, tt.find("Outside"))
		if want := map[bool]float32{true: 0.5, false: 1}; in != want[window] || out != want[!window] {
			t.Errorf("window opts out %v: inside the Themed %v, outside %v", window, in, out)
		}
	}
}

// TestDisabledOpacity: a theme's DisabledOpacity is the share of their
// opacity disabled elements show at, in the window or in a Themed; half
// when zero or out of (0, 1].
func TestDisabledOpacity(t *testing.T) {
	for _, c := range []struct{ set, want float32 }{{0, 0.5}, {0.3, 0.3}, {0.64, 0.64}, {1, 1}, {-1, 0.5}, {1.5, 0.5}} {
		var ctx *Context
		tt := NewTester(func() {
			ctx = Current()
			local := *LightTheme()
			local.DisabledOpacity = 0.2
			Column().Children(func() {
				Themed(&local).Children(func() {
					Box().Label("Inside").Style(style.Width(20), style.Height(20)).Disabled(true)
				})
				Box().Label("Outside").Style(style.Width(20), style.Height(20)).Disabled(true)
				Box().Label("Faded").Style(style.Width(20), style.Height(20), style.Opacity(0.5)).Disabled(true)
			})
		}, 140, 140)
		th := *LightTheme()
		th.DisabledOpacity = c.set
		handle(func() { ctx.SetTheme(&th) })
		tt.Frame()
		if o := opacityOf(tt, tt.find("Outside")); o != c.want {
			t.Errorf("DisabledOpacity %v: a disabled box at %v, want %v", c.set, o, c.want)
		}
		if o := opacityOf(tt, tt.find("Faded")); o != 0.5*c.want {
			t.Errorf("DisabledOpacity %v: a disabled box of opacity 0.5 at %v, want %v", c.set, o, 0.5*c.want)
		}
		if o := opacityOf(tt, tt.find("Inside")); o != 0.2 {
			t.Errorf("DisabledOpacity %v: inside a Themed of 0.2, a disabled box at %v", c.set, o)
		}
	}
}
