package ui

import (
	"testing"
)

// TestSystemAppearanceAfterOwnTheme: the desktop turns dark while the
// view shows its own light theme, and the view then goes back to
// System — SetTheme(nil) or SetThemes(light, dark). The Tester records
// the system's appearance even while the view has set its own theme,
// and System follows it, as a window follows the desktop's.
func TestSystemAppearanceAfterOwnTheme(t *testing.T) {
	for _, back := range []string{"SetThemes(light, dark)", "SetTheme(nil)"} {
		var ctx *Context
		light, dark := LightTheme(), DarkTheme()
		tt := NewTester(func() {
			ctx = Current()
			Button("Light").OnClick(func() { ctx.SetTheme(light) })
			Button("System").OnClick(func() {
				if back == "SetTheme(nil)" {
					ctx.SetTheme(nil)
				} else {
					ctx.SetThemes(light, dark)
				}
			})
		}, 200, 200)
		if err := tt.Click("Light"); err != nil {
			t.Fatal(err)
		}
		if ctx.Theme() != light {
			t.Fatalf("%s: the view's theme is not the light one", back)
		}
		tt.SetDark(true) // the desktop turns dark while the app shows its own light theme
		if ctx.Theme() != light {
			t.Fatalf("%s: SetDark changed the view's own theme", back)
		}
		if err := tt.Click("System"); err != nil {
			t.Fatal(err)
		}
		if !ctx.Theme().Dark {
			t.Errorf("%s: back to the system's appearance on a dark desktop: dark %v, want true", back, ctx.Theme().Dark)
		}
	}
}

// TestSystemAppearanceRecorded: the system's dark appearance stays
// recorded when the desktop's settings change while the view shows its
// own light theme, and a Tester started dark (TesterOptions.Dark) has
// recorded it, so System goes back to dark in both.
func TestSystemAppearanceRecorded(t *testing.T) {
	for _, name := range []string{"SetPreferences", "TesterOptions.Dark"} {
		var ctx *Context
		light := LightTheme()
		view := func() {
			ctx = Current()
			Button("Light").OnClick(func() { ctx.SetTheme(light) })
			Button("System").OnClick(func() { ctx.SetTheme(nil) })
		}
		var tt *Tester
		if name == "TesterOptions.Dark" {
			tt = NewTesterWith(view, 200, 200, TesterOptions{Dark: true})
		} else {
			tt = NewTester(view, 200, 200)
		}
		if err := tt.Click("Light"); err != nil {
			t.Fatal(err)
		}
		if name == "SetPreferences" {
			tt.SetDark(true)
			tt.SetPreferences(Preferences{HighContrast: true})
			if ctx.Theme() != light {
				t.Fatalf("%s: changed the view's own theme", name)
			}
		}
		if err := tt.Click("System"); err != nil {
			t.Fatal(err)
		}
		if !ctx.Theme().Dark {
			t.Errorf("%s: back to the system's appearance on a dark desktop: dark %v, want true", name, ctx.Theme().Dark)
		}
	}
}

// Asking for the default themes again gives them in a Tester whose
// SetDark recorded no appearance: the one as light or dark as the theme
// the app had set.
func TestTesterThemeResets(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for name, set := range map[string]func(c *Context, th *Theme){
			"SetTheme": func(c *Context, th *Theme) { c.SetTheme(th) },
			"SetThemes": func(c *Context, th *Theme) {
				if th == nil {
					c.SetThemes(nil, nil)
				} else {
					c.SetThemes(th, th)
				}
			},
		} {
			var c *Context
			tt := NewTester(func() { c = Current(); Text("x") }, 300, 300)
			want := LightTheme()
			if dark {
				want = DarkTheme()
			}
			th := *want
			th.Font = "Plain Sans"
			set(c, &th)
			tt.Frame()
			if got := c.Theme().Font; got != "Plain Sans" {
				t.Errorf("%s, dark %v: font %q, want the app's", name, dark, got)
			}
			set(c, nil)
			tt.Frame()
			if got := c.Theme(); got.Font != want.Font || got.Dark != dark {
				t.Errorf("%s(nil), dark %v: font %q, dark %v, want the default theme", name, dark, got.Font, got.Dark)
			}
			tt.Close()
		}
	}
}
