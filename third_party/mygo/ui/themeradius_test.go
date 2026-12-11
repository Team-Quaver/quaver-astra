package ui

import (
	"image"
	"testing"

	"github.com/egoist/mygo/style"
)

// The built-in controls round their corners by the theme's Radius, as
// they did before 1.0 (#3185): drawn, a Button's and a TextInput's top
// left corner differ between Radius 6 and 16, as they do with
// style.Radius(16) on the element.
func TestThemeRadiusRoundsControls(t *testing.T) {
	draw := func(radius float32, control func()) *image.RGBA {
		tt := NewTester(func() {
			th := *LightTheme()
			th.Radius = radius
			Current().SetTheme(&th)
			Box().Style(style.Padding(20)).Children(control)
		}, 240, 80)
		tt.Frame()
		tt.Frame()
		return tt.Image()
	}
	sameCorner := func(a, b *image.RGBA) bool {
		for y := 20; y < 26; y++ {
			for x := 20; x < 26; x++ {
				if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
					return false
				}
			}
		}
		return true
	}
	text := NewSignal("")
	for _, c := range []struct {
		name    string
		control func()
	}{
		{"Button", func() { Button("OK") }},
		{"TextInput", func() { TextInput(text) }},
	} {
		if sameCorner(draw(6, c.control), draw(16, c.control)) {
			t.Errorf("%s: same corner with Theme.Radius 6 and 16", c.name)
		}
	}
	plain := draw(6, func() { Button("OK") })
	styled := draw(6, func() { Button("OK").Style(style.Radius(16)) })
	if sameCorner(plain, styled) {
		t.Errorf("style.Radius(16) not seen either")
	}
}

// A control's corners are made for the default Radius of 6 and move with
// the theme's, to no less than 0: a button's 6 is the theme's Radius, a
// menu's 8 two more, a segment's 4 two less; a radius the app sets stays
// as it is, and the default themes draw as before.
func TestThemeRadiusOfControls(t *testing.T) {
	radius := NewSignal[float32](6)
	sel, tab := NewSignal(1), NewSignal(0)
	text := NewSignal("")
	tt := NewTester(func() {
		c := Current()
		Effect(func() {
			th := *LightTheme()
			th.Radius = radius.Get()
			c.SetTheme(&th)
		})
		Column().Style(style.Align(style.Start)).Children(func() {
			Button("OK").Label("button")
			PrimaryButton("Go").Label("primary")
			Button("Square").Label("styled").Style(style.Radius(0))
			TextInput(text).Label("input")
			Segmented(tab, "One", "Two").Label("segmented")
			Box().Style(style.Height(100), style.Width(200)).Children(func() {
				List(ints(5), self, textRow).RowHeight(20).Select(sel)
			})
		})
	}, 400, 400)
	radii := func() map[string]float32 {
		e := tt.e
		seg := e.n(tt.find("segmented")).first
		return map[string]float32{
			"button":    e.style(tt.find("button")).Radius,
			"primary":   e.style(tt.find("primary")).Radius,
			"styled":    e.style(tt.find("styled")).Radius,
			"input":     e.style(tt.find("input")).Radius,
			"segmented": e.style(tt.find("segmented")).Radius,
			"segment":   e.style(seg).Radius,
			"row":       e.style(nodeOfRowAt(tt, 0)).Radius,
			"chosen":    e.style(nodeOfRowAt(tt, 1)).Radius,
		}
	}
	check := func(want map[string]float32) {
		t.Helper()
		got := radii()
		for k, w := range want {
			if got[k] != w {
				t.Errorf("Theme.Radius %v: the %s's radius is %v, want %v", radius.Peek(), k, got[k], w)
			}
		}
	}
	at6 := map[string]float32{"button": 6, "primary": 6, "styled": 0, "input": 6, "segmented": 6, "segment": 4, "row": 6, "chosen": 6}
	check(at6)
	chosen := tt.e.style(nodeOfRowAt(tt, 1)).Background
	radius.Set(12)
	tt.Frame()
	check(map[string]float32{"button": 12, "primary": 12, "styled": 0, "input": 12, "segmented": 12, "segment": 10, "row": 12, "chosen": 12})
	if bg := tt.e.style(nodeOfRowAt(tt, 1)).Background; bg != chosen {
		t.Errorf("the chosen row's background is %v after the theme changed, not %v", bg, chosen)
	}
	radius.Set(0)
	tt.Frame()
	check(map[string]float32{"button": 0, "primary": 0, "styled": 0, "input": 0, "segmented": 0, "segment": 0, "row": 0, "chosen": 0})
	radius.Set(6)
	tt.Frame()
	check(at6)
}

// A Themed's Radius rounds the controls inside it, and only those.
func TestThemedRadius(t *testing.T) {
	round := *LightTheme()
	round.Radius = 14
	tt := NewTester(func() {
		Button("Out").Label("out")
		Themed(&round).Children(func() { Button("In").Label("in") })
	}, 300, 200)
	if r := tt.e.style(tt.find("out")).Radius; r != 6 {
		t.Errorf("the button outside the Themed has radius %v, want 6", r)
	}
	if r := tt.e.style(tt.find("in")).Radius; r != 14 {
		t.Errorf("the button inside the Themed has radius %v, want 14", r)
	}
}
