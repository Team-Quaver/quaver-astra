//go:build linux && !android && (amd64 || arm64 || loong64)

package e2e

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/internal/wait"
)

// The title buttons over a page with a hidden title bar are styled as the
// buttons of the window's title bar: Breeze draws hovered ones with rules
// under .titlebar that outrank its rule for hovered buttons in any header
// bar, which clears their backgrounds, the pictures of the buttons, and
// without .titlebar the button under the pointer vanished (#3713). The
// sheet has Breeze's two rules, with colors in place of the pictures,
// and no transitions, which would start the colors where they were.
func TestHoveredTitleButtonsStyledAsTitleBar(t *testing.T) {
	var remove func()
	mygo.RunOnMain(func() {
		remove = linux.TestAddUserCSS(`
headerbar button { transition: none; }
headerbar button:hover:not(:checked):not(:active) { color: rgb(0, 0, 255); }
headerbar windowcontrols button.close:hover, .titlebar windowcontrols button.close:hover,
headerbar windowcontrols button.maximize:hover, .titlebar windowcontrols button.maximize:hover,
headerbar windowcontrols button.minimize:hover, .titlebar windowcontrols button.minimize:hover { color: rgb(255, 0, 0); }`)
	})
	t.Cleanup(func() { mygo.RunOnMain(remove) })
	w := newWindow(t, mygo.WindowOptions{Width: 400, Height: 240, TitleBarStyle: mygo.TitleBarHidden})
	var names []string
	var c linux.TitleBarCompositor
	// The buttons, or a window that heard what its compositor lets it do:
	// a stacking compositor that prefers server-side decorations has the
	// buttons once a window hears it (#4120).
	wait.Poll(func() bool {
		mygo.RunOnMain(func() {
			names = linux.TestTitleButtons(w.NativeHandle())
			c = linux.TestTitleBarCompositor(w.NativeHandle())
		})
		return len(names) > 0 || c.Known
	})
	if len(names) == 0 {
		if c.Tiles {
			t.Skip("a tiling compositor decorates windows itself, without buttons")
		}
		t.Fatal("no title buttons over the page")
	}
	for _, name := range names {
		var c [4]uint8
		var ok bool
		mygo.RunOnMain(func() { c, ok = linux.TestHoveredTitleButtonColor(w.NativeHandle(), name) })
		if !ok {
			t.Fatalf("%s: no color", name)
		}
		if c != [4]uint8{255, 0, 0, 255} {
			t.Errorf("%s: hovered, it is %v, want the title bar's rule's red, not the header bar's blue", name, c)
		}
	}
}
