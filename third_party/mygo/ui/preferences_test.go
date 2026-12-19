package ui

import (
	"testing"

	sty "github.com/egoist/mygo/style"
)

// luma is how light c is, 0 to 255.
func luma(c sty.Color) int { return (299*int(c.R) + 587*int(c.G) + 114*int(c.B)) / 1000 }

// themeOf returns a Tester's theme, as its view reads it now.
func themeOf(tt *Tester) *Theme { return tt.e.ctx.Theme() }

// The default theme takes the desktop's accent and its shades, text on
// it white or, on a light accent, dark; in the dark too.
func TestThemeFollowsTheAccent(t *testing.T) {
	tt := NewTester(func() {}, 200, 100)
	if themeOf(tt).Accent != LightTheme().Accent {
		t.Fatalf("without an accent of the desktop: %v", themeOf(tt).Accent)
	}
	pink := sty.RGB(219, 39, 119)
	tt.SetPreferences(Preferences{Accent: pink})
	th := themeOf(tt)
	if th.Accent != pink || th.AccentText != sty.RGB(255, 255, 255) || th.AccentHover == pink {
		t.Errorf("pink: accent %v, text %v, hover %v", th.Accent, th.AccentText, th.AccentHover)
	}
	if th.Focus.A == 0 || th.Selection.A == 0 || th.Focus.R != pink.R {
		t.Errorf("pink: focus %v, selection %v", th.Focus, th.Selection)
	}
	yellow := sty.RGB(250, 204, 21)
	tt.SetPreferences(Preferences{Accent: yellow})
	if l := luma(themeOf(tt).AccentText); l > 100 {
		t.Errorf("text on yellow: %v", themeOf(tt).AccentText)
	}
	tt.SetDark(true)
	if th := themeOf(tt); !th.Dark || th.Accent != yellow {
		t.Errorf("dark: dark %v, accent %v", th.Dark, th.Accent)
	}
}

// WithAccent gives a theme of the app's the shades the default theme
// takes from the desktop's accent, in its own appearance.
func TestThemeWithAccent(t *testing.T) {
	pink := sty.RGB(219, 39, 119)
	for _, dark := range []bool{false, true} {
		tt := NewTester(func() {}, 200, 100)
		tt.SetDark(dark)
		tt.SetPreferences(Preferences{Accent: pink})
		followed := themeOf(tt)
		base := LightTheme()
		if dark {
			base = DarkTheme()
		}
		got := base.WithAccent(pink)
		if got.Accent != followed.Accent || got.AccentHover != followed.AccentHover ||
			got.AccentPressed != followed.AccentPressed || got.AccentText != followed.AccentText ||
			got.Selection != followed.Selection || got.Focus != followed.Focus {
			t.Errorf("dark %v: WithAccent %+v, the followed theme %+v", dark, got, followed)
		}
		if base.Accent == pink {
			t.Errorf("dark %v: WithAccent changed the theme it was called on", dark)
		}
	}
	// A translucent accent is made opaque; none keeps the theme's.
	if a := LightTheme().WithAccent(sty.RGBA(219, 39, 119, 0.5)).Accent; a != pink {
		t.Errorf("translucent: %v", a)
	}
	if a := DarkTheme().WithAccent(sty.Color{}); !sameTheme(a, DarkTheme()) {
		t.Errorf("no accent: %+v", a)
	}
}

// sameTheme reports whether a and b look the same, whatever they followed.
func sameTheme(a, b *Theme) bool {
	x, y := *a, *b
	x.followed, y.followed = nil, nil
	return x == y
}

// A theme that follows the desktop follows it again from what it was:
// the same settings twice change nothing, settings turned off go back,
// and what the app set in between stays.
func TestThemeWithPreferencesAgain(t *testing.T) {
	p := Preferences{Accent: sty.RGB(219, 39, 119), HighContrast: true, TextScale: 1.5}
	usual := Preferences{TextScale: 1}
	for _, base := range []*Theme{LightTheme(), DarkTheme()} {
		once := base.WithPreferences(p)
		if twice := once.WithPreferences(p); !sameTheme(twice, once) {
			t.Errorf("dark %v: twice %+v, once %+v", base.Dark, twice, once)
		}
		// Every field following changes goes back.
		if off := once.WithPreferences(usual); !sameTheme(off, base) {
			t.Errorf("dark %v: turned off %+v, not %+v", base.Dark, off, base)
		}
		edited := *once
		edited.Background, edited.Border = sty.Hex("#18181b"), sty.Hex("#3f3f46")
		again := edited.WithPreferences(p)
		if again.Background != edited.Background || again.Border != sty.Hex("#3f3f46").Mix(again.Resolve(again.Text), 0.45) || again.FontSize != once.FontSize {
			t.Errorf("dark %v: edited then followed %+v", base.Dark, again)
		}
	}
	// The default theme, which follows the desktop, follows it again.
	tt := NewTester(func() {}, 200, 100)
	tt.SetPreferences(p)
	followed := themeOf(tt)
	if got := followed.WithPreferences(p); !sameTheme(got, followed) {
		t.Errorf("the default theme followed again: %+v, not %+v", got, followed)
	}
}

// The default theme follows the desktop's high contrast, with stronger
// borders, secondary text and focus ring, and its scale of text.
func TestThemeFollowsContrastAndTextSize(t *testing.T) {
	var prefs Preferences
	tt := NewTester(func() {
		c := Current()
		Effect(func() { prefs = c.Preferences() })
	}, 200, 100)
	if prefs.TextScale != 1 || prefs.HighContrast || prefs.ReduceMotion {
		t.Fatalf("by default: %+v", prefs)
	}
	base := LightTheme()
	tt.SetPreferences(Preferences{HighContrast: true, TextScale: 1.5})
	th := themeOf(tt)
	if !prefs.HighContrast || prefs.TextScale != 1.5 {
		t.Errorf("the view read %+v", prefs)
	}
	if th.FontSize != base.FontSize*1.5 {
		t.Errorf("font size %v, not %v", th.FontSize, base.FontSize*1.5)
	}
	if luma(th.Resolve(th.Border)) >= luma(base.Resolve(base.Border)) || luma(th.Resolve(th.TextMuted)) >= luma(base.Resolve(base.TextMuted)) || th.Focus.A != 255 {
		t.Errorf("high contrast: border %v, muted %v, focus %v", th.Border, th.TextMuted, th.Focus)
	}
}

// A theme of the app's does not take the desktop's accent.
func TestOwnThemeIgnoresPreferences(t *testing.T) {
	tt := NewTester(func() { Current().SetTheme(LightTheme()) }, 200, 100)
	tt.SetPreferences(Preferences{Accent: sty.RGB(219, 39, 119)})
	if a := themeOf(tt).Accent; a != LightTheme().Accent {
		t.Errorf("a theme of the app's took the desktop's accent: %v", a)
	}
}

// A drawing that reads ReduceMotion as it paints is painted again when
// only that preference changes, either way, as on any other's change
// (#3170).
func TestReduceMotionAloneRepaints(t *testing.T) {
	draws, seen := 0, false
	tt := NewTester(func() {
		Box().Style(sty.Width(40), sty.Height(40)).Draw(func(p *Painter, r Rect) {
			draws++
			seen = p.ReduceMotion()
		})
	}, 100, 100)
	tt.Frame()
	for _, on := range []bool{true, false} {
		before := draws
		tt.SetReduceMotion(on)
		tt.Frame()
		if draws == before || seen != on {
			t.Fatalf("ReduceMotion %v: draws %d → %d, the drawing saw %v", on, before, draws, seen)
		}
	}
}
