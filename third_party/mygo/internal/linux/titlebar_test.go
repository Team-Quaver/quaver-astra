//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import "testing"

// GNOME's button layouts become GTK's as GTK 3 turned them, which MyGo had
// before GTK 4 where the settings portal names none.
func TestGTKButtonLayout(t *testing.T) {
	for _, c := range []struct{ wm, want string }{
		{":minimize,maximize,close", ":minimize,maximize,close"},
		{"appmenu:close", "menu:close"},
		{"menu:minimize,maximize,close", "icon:minimize,maximize,close"},
		{"close,minimize,maximize:", "close,minimize,maximize:"},
		{"close,spacer,minimize:appmenu", "close,minimize:menu"},
		{"close", "close"},
		{"", ""},
		{":", ":"},
	} {
		if got := gtkButtonLayout(c.wm); got != c.want {
			t.Errorf("gtkButtonLayout(%q) = %q, want %q", c.wm, got, c.want)
		}
	}
}
