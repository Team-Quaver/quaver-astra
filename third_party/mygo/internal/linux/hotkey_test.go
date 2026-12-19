//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"testing"

	"github.com/egoist/mygo/internal/accelerator"
)

// TestPortalOnX11 binds global shortcuts through the portal under XWayland,
// where the desktop offers it, and grabs keys on a real X server.
func TestPortalOnX11(t *testing.T) {
	for _, c := range []struct {
		name            string
		wayland         string
		offered, portal bool
	}{
		{"X11 session", "", true, false},
		{"XWayland with the portal", "wayland-0", true, true},
		{"XWayland without the portal", "wayland-0", false, false},
	} {
		asked := false
		got := portalOnX11(func(k string) string {
			if k == "WAYLAND_DISPLAY" {
				return c.wayland
			}
			return ""
		}, func() bool { asked = true; return c.offered })
		if got != c.portal {
			t.Errorf("%s: through the portal %v, want %v", c.name, got, c.portal)
		}
		if c.wayland == "" && asked {
			t.Errorf("%s: asked the desktop for the portal", c.name)
		}
	}
}

// The portal knows a shortcut by the app's ID for it, else by its
// accelerator (#3158).
func TestPortalShortcutID(t *testing.T) {
	a, err := accelerator.Parse("Super+Q", "linux")
	if err != nil {
		t.Fatal(err)
	}
	if got := (portalShortcut{Accelerator: a}).id(); got != a.String() {
		t.Errorf("without an ID: %q, want %q", got, a.String())
	}
	if got := (portalShortcut{Accelerator: a, name: "quit"}).id(); got != "quit" {
		t.Errorf("with an ID: %q", got)
	}
}
