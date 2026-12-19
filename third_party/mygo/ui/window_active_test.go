package ui

import (
	"image/color"
	"math"
	"testing"

	"github.com/egoist/mygo/style"
)

// TestWindowActiveFadesAccent checks that the built-in widgets fade their
// accent to a neutral gray in a window that is not drawn as active, as
// AppKit's do, and keep it with a theme whose InactiveAccent is Accent.
func TestWindowActiveFadesAccent(t *testing.T) {
	icon := MustParseSVG([]byte(`<svg viewBox="0 0 16 16"><rect width="16" height="16" fill="currentColor"/></svg>`))
	theme := NewSignalFunc[*Theme](nil, nil)
	place := NewSignal("mail")
	tt := NewTester(func() {
		c := Current()
		Effect(func() {
			if th := theme.Get(); th != nil {
				c.SetTheme(th)
			}
		})
		Row().Style(style.Grow(1), style.Align(style.Stretch)).Children(func() {
			Sidebar(place, func() {
				SidebarSection("Places", nil, func() {
					SidebarItem("mail", nil, "Mail")
					SidebarItem("notes", icon, "Notes").Label("notes")
				})
			}).Style(style.Width(120))
			Column().Style(style.Padding(10), style.Gap(10)).Children(func() {
				PrimaryButton("Send").Style(style.Width(100)).Label("send")
				Checkbox(NewSignal(true), "Agree").Label("agree")
				Switch(NewSignal(true), "").Label("wifi")
				Slider(NewSignal(1.0), 0, 1).Style(style.Width(100)).Label("volume")
				ProgressBar(1.0).Style(style.Width(100)).Label("copying")
				Box().Style(style.Width(100), style.Height(20)).Selected(true).Label("row")
			})
		})
	}, 400, 300)
	tt.SetPreferences(Preferences{ReduceMotion: true, TextScale: 1})

	// Where each widget fills with the accent, in the window's DIPs.
	spots := map[string]func(r Rect) Point{
		"send":    func(r Rect) Point { return Point{r.X + 3, r.Y + r.H/2} },
		"agree":   func(r Rect) Point { return Point{r.X + 3, r.Y + 4} }, // its box, off the check
		"wifi":    func(r Rect) Point { return Point{r.X + 4, r.Y + r.H/2} },
		"volume":  func(r Rect) Point { return Point{r.X + r.W/2, r.Y + 10} },
		"copying": func(r Rect) Point { return Point{r.X + r.W/2, r.Y + r.H/2} },
		"row":     func(r Rect) Point { return Point{r.X + r.W/2, r.Y + r.H/2} },
		"notes":   func(r Rect) Point { return Point{r.X + 16, r.Y + r.H/2} }, // its icon
	}
	colors := func() map[string]color.RGBA {
		got := map[string]color.RGBA{}
		for name, spot := range spots {
			r, ok := tt.Find(name)
			if !ok {
				t.Fatalf("no %s: %q", name, tt.Texts())
			}
			got[name] = pixel(tt, spot(r))
		}
		return got
	}
	rgba := func(c style.Color) color.RGBA { return color.RGBA{c.R, c.G, c.B, c.A} }
	light := LightTheme()
	for name, c := range colors() {
		if c != rgba(light.Accent) {
			t.Errorf("active: %s shows %v, want the accent %v", name, c, rgba(light.Accent))
		}
	}
	tt.SetWindowActive(false)
	for name, c := range colors() {
		want := rgba(light.InactiveAccent)
		if name == "send" {
			want = rgba(light.Surface) // as other buttons
		}
		if c != want {
			t.Errorf("inactive: %s shows %v, want %v", name, c, want)
		}
	}
	// A theme keeping the accent in every window.
	kept := LightTheme()
	kept.InactiveAccent = kept.Accent
	theme.Set(kept)
	tt.Frame()
	for name, c := range colors() {
		if c != rgba(kept.Accent) {
			t.Errorf("inactive, accent kept: %s shows %v, want the accent %v", name, c, rgba(kept.Accent))
		}
	}
	// The gray stands out under the accent's text, in both appearances.
	for _, th := range []*Theme{LightTheme(), DarkTheme()} {
		if g := th.InactiveAccent; contrast(g, th.AccentText) < 4.5 {
			t.Errorf("dark %v: %v under %v has a contrast of %.2f", th.Dark, g, th.AccentText, contrast(g, th.AccentText))
		}
	}
}

// contrast returns WCAG's contrast ratio of two opaque colors.
func contrast(a, b style.Color) float64 {
	l := func(c style.Color) float64 {
		lin := func(v uint8) float64 {
			s := float64(v) / 255
			if s <= 0.04045 {
				return s / 12.92
			}
			return math.Pow((s+0.055)/1.055, 2.4)
		}
		return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
	}
	x, y := l(a)+0.05, l(b)+0.05
	if x < y {
		x, y = y, x
	}
	return x / y
}

// TestWindowActiveKeepsLayout checks that a primary button, drawn as other
// buttons in a window not drawn as active, keeps its size, so that what is
// around it does not move as the window loses or takes the keyboard.
func TestWindowActiveKeepsLayout(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(10)).Children(func() {
			PrimaryButton("Send").Label("send")
			Text("below").Label("below")
		})
	}, 300, 200)
	boxes := func() (Rect, Rect) {
		b, ok := tt.Find("send")
		if !ok {
			t.Fatalf("no button: %q", tt.Texts())
		}
		l, ok := tt.Find("below")
		if !ok {
			t.Fatalf("no text: %q", tt.Texts())
		}
		return b, l
	}
	b0, l0 := boxes()
	tt.SetWindowActive(false)
	b1, l1 := boxes()
	if b1 != b0 || l1 != l0 {
		t.Errorf("inactive, the button is %v and the text below %v; active, %v and %v", b1, l1, b0, l0)
	}
}
