//go:build linux && !android && (amd64 || arm64 || loong64)

package e2e

import (
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestAccessKeyShortcuts reads, as Orca does over AT-SPI, the keys that
// press a toolbar's buttons (aria-keyshortcuts) in their keyshortcuts
// object attribute, and none on a button without. The buttons tell their
// keys through Access, written by ShortcutText.
func TestAccessKeyShortcuts(t *testing.T) {
	var frames atomic.Int32
	view := func() {
		ui.Row().Role(ui.RoleToolbar).Label("Tools").Style(style.Padding(20), style.Gap(10)).Draw(countFrames(&frames)).Children(func() {
			ui.Button("Search").Access(keyShortcuts(ui.Ctrl, ui.KeyK))
			ui.Button("Redo").Access(keyShortcuts(ui.Ctrl|ui.Shift, ui.KeyZ, ui.Ctrl, ui.KeyY))
			ui.Button("Share")
		})
	}
	w := newWindow(t, mygo.WindowOptions{Title: "Key shortcuts", Width: 400, Height: 200, Content: ui.View(view)})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	find := func(label string) (linux.TestAccessNode, bool) { return accessFind(w, label) }
	if _, ok := accessibility(w); !ok {
		t.Skip("accessibility automation not available on this platform")
	}
	for label, want := range map[string]string{"Search": "Ctrl+K", "Redo": "Ctrl+Shift+Z Ctrl+Y"} {
		eventually(t, label+"'s key shortcuts", func() bool {
			n, ok := find(label)
			return ok && n.Role == "button" && n.Attributes["keyshortcuts"] == want
		})
	}
	n, ok := find("Share")
	if _, has := n.Attributes["keyshortcuts"]; !ok || has {
		t.Errorf("Share: %+v, found %v", n, ok)
	}
}
