package ui

import (
	"testing"

	sty "github.com/egoist/mygo/style"
)

// The built-in widgets' metrics follow the theme's Spacing, as an app's
// elements sized with Theme.Space do: compact at 3, roomy at 5, and no
// Spacing is the default 4.
func TestSpacingScalesWidgets(t *testing.T) {
	type sizes struct{ button, check, tab Rect }
	measure := func(spacing float32) sizes {
		on, tab := NewSignal(false), NewSignal(0)
		tt := NewTester(func() {
			c := Current()
			th := *c.Theme()
			th.Spacing = spacing
			c.SetTheme(&th)
			Column().Style(sty.Align(sty.Start)).Children(func() {
				Button("OK").Label("button")
				Checkbox(on, "").Label("check")
				Tabs(tab, "One", "Two")
			})
		}, 400, 300)
		var s sizes
		s.button, _ = tt.Find("button")
		s.check, _ = tt.Find("check")
		s.tab = textBox(tt, "One")
		return s
	}
	compact, normal, roomy, unset := measure(3), measure(4), measure(5), measure(0)
	if normal.check.W != 16 || normal.check.H != 16 {
		t.Errorf("the check box is %vx%v at the default spacing, not 16x16", normal.check.W, normal.check.H)
	}
	if unset != normal {
		t.Errorf("no spacing lays widgets out as %+v, not as the default %+v", unset, normal)
	}
	for name, got := range map[string][3]Rect{
		"button":    {compact.button, normal.button, roomy.button},
		"check box": {compact.check, normal.check, roomy.check},
	} {
		if !(got[0].W < got[1].W && got[1].W < got[2].W && got[0].H < got[1].H && got[1].H < got[2].H) {
			t.Errorf("the %s does not grow with the spacing: %v", name, got)
		}
	}
	// The text of a tab sits in its padding.
	if compact.tab.W <= 0 {
		t.Fatal("no tab")
	}
	if !(compact.tab.X < normal.tab.X && normal.tab.X < roomy.tab.X) {
		t.Errorf("the tabs' padding does not follow the spacing: %v, %v, %v", compact.tab.X, normal.tab.X, roomy.tab.X)
	}
}

// A theme whose Spacing changes as the window shows lays its widgets out
// again in it.
func TestSpacingChangeRestyles(t *testing.T) {
	sp := NewSignal[float32](4)
	tt := NewTester(func() {
		c := Current()
		Effect(func() {
			th := *LightTheme()
			th.Spacing = sp.Get()
			c.SetTheme(&th)
		})
		Column().Style(sty.Align(sty.Start)).Children(func() { Button("OK").Label("button") })
	}, 400, 300)
	before := box(t, tt, "button")
	sp.Set(6)
	tt.Frame()
	after := box(t, tt, "button")
	if after.W <= before.W || after.H <= before.H {
		t.Errorf("at Spacing 6 the button is %v, at 4 %v", after, before)
	}
	sp.Set(4)
	tt.Frame()
	if again := box(t, tt, "button"); again != before {
		t.Errorf("back at Spacing 4 the button is %v, not %v", again, before)
	}
}
