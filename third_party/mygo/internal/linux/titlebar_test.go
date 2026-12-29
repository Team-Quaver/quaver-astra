//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"strings"
	"testing"
)

// GNOME's button layouts become GTK's as GTK 3 turned them, which MyGo had
// before GTK 4 where the settings portal names none.
func TestGTKButtonLayout(t *testing.T) {
	for _, c := range []struct{ wm, want string }{
		{"appmenu:minimize,maximize,close", "menu:minimize,maximize,close"},
		{"close,minimize,maximize:appmenu", "close,minimize,maximize:menu"},
		{"menu:minimize,maximize,close", "icon:minimize,maximize,close"},
		{"appmenu:close", "menu:close"},
		{"close:", "close:"},
		{":", ":"},
		{"", ""},
	} {
		if got := gtkButtonLayout(c.wm); got != c.want {
			t.Errorf("gtkButtonLayout(%q) = %q, want %q", c.wm, got, c.want)
		}
	}
}

// A custom TitleBarHeight scales the theme's title button icons with it:
// GTK stretches the buttons' boxes with the bar but draws their icons at
// the theme's size, so the CSS sizes the icons themselves (#4402). The base
// is the theme's own title bar and icon, here Default's 47 and 16 DIPs
// (with a 30 DIP hover circle): 52 scales them to 18 and 33, and 28 scales
// them down to 10 and 18. Breeze measures 48 and 18 DIPs, which 52 scales
// to 20 (growing the button's min size too so the background image is not
// clipped).
func TestControlsCSSForHeight(t *testing.T) {
	plain := controlsBase{bar: 47, icon: 16}
	css := controlsCSSForHeight(52, plain)
	for _, want := range []string{
		"headerbar.mygo-window-controls.mygo-height-52 { min-height: 0; }",
		"windowcontrols button > image { -gtk-icon-size: 18px; }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("controlsCSSForHeight(52) does not contain %q:\n%s", want, css)
		}
	}
	for _, unwanted := range []string{"min-width", "min-height: 18px", "background-size"} {
		if strings.Contains(css, unwanted) {
			t.Errorf("controlsCSSForHeight(52) contains %q for a theme without a padded face:\n%s", unwanted, css)
		}
	}

	padded := controlsBase{bar: 47, icon: 16, face: 30}
	for _, tc := range []struct {
		height int
		want   []string
	}{
		{52, []string{
			"headerbar.mygo-window-controls.mygo-height-52 { min-height: 0; }",
			"windowcontrols button > image { -gtk-icon-size: 18px; min-width: 33px; min-height: 33px; }",
		}},
		{28, []string{
			"headerbar.mygo-window-controls.mygo-height-28 { min-height: 0; }",
			"windowcontrols button > image { -gtk-icon-size: 10px; min-width: 18px; min-height: 18px; }",
		}},
	} {
		got := controlsCSSForHeight(tc.height, padded)
		for _, want := range tc.want {
			if !strings.Contains(got, want) {
				t.Errorf("controlsCSSForHeight(%d, padded) does not contain %q:\n%s", tc.height, want, got)
			}
		}
	}

	breeze := controlsCSSForHeight(52, controlsBase{bar: 48, icon: 18, background: true})
	for _, want := range []string{
		"headerbar.mygo-window-controls.mygo-height-52 { min-height: 0; }",
		"windowcontrols button { min-width: 20px; min-height: 20px; background-size: 20px 20px; }",
	} {
		if !strings.Contains(breeze, want) {
			t.Errorf("controlsCSSForHeight(52) for Breeze does not contain %q:\n%s", want, breeze)
		}
	}
	if strings.Contains(breeze, "-gtk-icon-size") {
		t.Errorf("controlsCSSForHeight(52) for Breeze sizes an image it draws transparent:\n%s", breeze)
	}
	if got := controlsClassForHeight(52); got != "mygo-height-52" {
		t.Errorf("controlsClassForHeight(52) = %q, want mygo-height-52", got)
	}
	if width, height := controlsSizeRequest(52); width != -1 || height != 52 {
		t.Errorf("controlsSizeRequest(52) = %d, %d; want -1, 52", width, height)
	}
	// TitleBarHeight 0 keeps the theme's title bar as it is.
	if css := controlsCSSForHeight(0, plain); css != "" {
		t.Errorf("controlsCSSForHeight(0) = %q, want no CSS", css)
	}
	// A theme that cannot be measured leaves the theme's icon size alone.
	if css := controlsCSSForHeight(52, controlsBase{}); !strings.Contains(css, "min-height: 0;") || strings.Contains(css, "-gtk-icon-size") {
		t.Errorf("controlsCSSForHeight with no theme metrics = %q, want only min-height", css)
	}
}

func TestFilterWindowButtons(t *testing.T) {
	for _, tc := range []struct {
		buttons string
		minOK   bool
		maxOK   bool
		want    string
	}{
		{"minimize,maximize,close", true, true, "minimize,maximize,close"},
		{"minimize,maximize,close", true, false, "minimize,close"},
		{"minimize,maximize,close", false, true, "maximize,close"},
		{"minimize,maximize,close", false, false, "close"},
		{"minimize", false, true, ""},
		{"maximize", true, false, ""},
		{"", false, false, ""},
	} {
		if got := filterWindowButtons(tc.buttons, tc.minOK, tc.maxOK); got != tc.want {
			t.Errorf("filterWindowButtons(%q, %v, %v) = %q, want %q", tc.buttons, tc.minOK, tc.maxOK, got, tc.want)
		}
	}
}
