//go:build linux && !android && (amd64 || arm64 || loong64)

package e2e

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
)

// A hidden title bar has GTK's buttons, as the desktop's layout puts them,
// unless a tiling Wayland compositor decorates windows itself, as Sway and
// Hyprland do: one that prefers server-side decorations and offers windows
// neither a window menu nor minimizing (xdg_toplevel's wm_capabilities).
// Stacking compositors that prefer them too, as Xfce's xfwl4 and labwc,
// decorate only the windows that ask for it, and GTK 4 asks nothing for a
// window without decorations: there the window had no buttons at all
// (#4120).
func TestHiddenTitleBarButtonsUnlessCompositorTiles(t *testing.T) {
	w := newWindow(t, mygo.WindowOptions{Width: 480, Height: 220,
		TitleBarStyle: mygo.TitleBarHiddenInset,
		Content:       ui.View(func() { ui.Text("buttons") }),
	})
	var c linux.TitleBarCompositor
	read := func() {
		mygo.RunOnMain(func() { c = linux.TestTitleBarCompositor(w.NativeHandle()) })
	}
	if !wait.Poll(func() bool { read(); return c.Known }) {
		t.Skip("GTK tells no window capabilities (GTK 4.20 and later)")
	}
	if c.Start == "" && c.End == "" {
		t.Skip("this desktop's button layout names no window buttons")
	}
	const windowMenu, minimize = 1 << 3, 1 << 6
	stacks := c.Capabilities&(windowMenu|minimize) != 0
	buttons := func() (names []string) {
		mygo.RunOnMain(func() { names = linux.TestTitleButtons(w.NativeHandle()) })
		return names
	}
	if c.PrefersServer && !stacks {
		// A tiling compositor: no buttons, whatever the layout says.
		if b := buttons(); len(b) > 0 {
			t.Errorf("a tiling compositor (capabilities %#x) has title buttons %v", c.Capabilities, b)
		}
		if b := mygo.Theme.WindowButtons(); !b.Empty() {
			t.Errorf("Theme.WindowButtons() = %+v under a tiling compositor, want none", b)
		}
		return
	}
	var names []string
	if !wait.Poll(func() bool { names = buttons(); return len(names) > 0 }) {
		read()
		t.Fatalf("no title buttons over the page for the layout %q:%q (compositor prefers server-side decorations: %v, capabilities %#x)",
			c.Start, c.End, c.PrefersServer, c.Capabilities)
	}
	if b := mygo.Theme.WindowButtons(); b.Empty() {
		t.Errorf("Theme.WindowButtons() is empty, but the window has %v", names)
	}
	read()
	if c.Tiles {
		t.Errorf("the compositor is taken for a tiling one, though its windows have capabilities %#x", c.Capabilities)
	}
}
