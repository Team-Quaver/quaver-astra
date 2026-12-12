package ui

import (
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
)

// TestWindowActive: a view follows whether its window is drawn active,
// and the accent fades to the theme's InactiveAccent while it is not,
// painting again and laying out nothing.
func TestWindowActive(t *testing.T) {
	var seen []bool
	var accent style.Color
	tt := NewTester(func() {
		c := Current()
		active := c.WindowActive()
		Effect(func() { seen = append(seen, active.Get()) })
		Box().Style(style.Width(20), style.Height(20), style.Background(style.Palette.Accent)).Draw(func(p *Painter, _ Rect) {
			accent = p.Theme().Accent
		})
	}, 200, 100)
	lit := tt.e.lit.Accent
	before := tt.Stats()
	tt.SetWindowActive(false)
	if len(seen) != 2 || seen[1] {
		t.Errorf("the view saw %v", seen)
	}
	if accent != tt.e.lit.InactiveAccent || tt.e.ctx.Theme().Accent != lit {
		t.Errorf("drawn inactive, the accent is %v, the app's theme's %v", accent, tt.e.ctx.Theme().Accent)
	}
	if d := tt.Stats(); d.Measured != before.Measured || d.Painted == before.Painted {
		t.Errorf("drawn inactive: measured %d, painted %d", d.Measured-before.Measured, d.Painted-before.Painted)
	}
	tt.SetWindowActive(true)
	if accent != lit || len(seen) != 3 || !seen[2] {
		t.Errorf("active again: the accent %v, the view saw %v", accent, seen)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
}

// TestWindowHidden: a view follows whether its window shows, without
// frames.
func TestWindowHidden(t *testing.T) {
	var seen []bool
	tt := NewTester(func() {
		hidden := Current().WindowHidden()
		Effect(func() { seen = append(seen, hidden.Get()) })
	}, 200, 100)
	tt.SetWindowHidden(true)
	tt.SetWindowHidden(false)
	if len(seen) != 3 || seen[0] || !seen[1] || seen[2] {
		t.Errorf("the view saw %v", seen)
	}
}

// TestRegion: a view follows the user's regional formats.
func TestRegion(t *testing.T) {
	var seen i18n.Region
	tt := NewTester(func() {
		r := Current().Region()
		Effect(func() { seen = r.Get() })
	}, 200, 100)
	tt.SetRegion(i18n.Region{Locale: "ja-JP", HourCycle: 24})
	if seen.Locale != "ja-JP" || seen.HourCycle != 24 {
		t.Errorf("the view saw %+v", seen)
	}
}

// TestThemeWithPreferences: a theme follows the desktop's accent, its
// contrast and its scale of text.
func TestThemeWithPreferences(t *testing.T) {
	th := LightTheme()
	u := th.WithPreferences(Preferences{Accent: style.RGB(255, 128, 0), TextScale: 1.25, HighContrast: true})
	if u.Accent != style.RGB(255, 128, 0) || u.FontSize != th.FontSize*1.25 || u.Border == th.Border || th.Accent == u.Accent {
		t.Errorf("followed: accent %v, font size %v, border %v", u.Accent, u.FontSize, u.Border)
	}
	if y := th.WithAccent(style.RGB(250, 220, 40)); y.AccentText == style.RGB(255, 255, 255) {
		t.Error("white text on a yellow accent")
	}
}
