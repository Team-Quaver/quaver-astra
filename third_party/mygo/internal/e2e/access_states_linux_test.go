//go:build linux && !android && (amd64 || arm64 || loong64)

package e2e

import (
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestAccessBusyAndCurrent reads, as Orca does over AT-SPI, a region
// loading, busy until it loads, and a breadcrumb trail, whose last crumb,
// the current page, is active (GTK 4 has no attribute of which current it
// is, and presents navigation as a filler).
func TestAccessBusyAndCurrent(t *testing.T) {
	var frames atomic.Int32
	var loading atomic.Bool
	loading.Store(true)
	var finish func() // what loading does, set on the main thread
	view := func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Gap(10)).Draw(countFrames(&frames)).Children(func() {
			ui.Breadcrumbs([]string{"Home", "Settings"}, func(int) {}).Label("Path")
			load := ui.Button("Load")
			messages := ui.Column().Label("Messages").Access(func(n *platform.AccessNode) {
				if loading.Load() {
					n.States |= platform.AccessBusy
				}
			}).Children(func() {
				ui.Text("Inbox")
			})
			finish = func() {
				loading.Store(false)
				messages.Repaint() // what it tells changed
			}
			load.OnClick(finish)
		})
	}
	w := newWindow(t, mygo.WindowOptions{Title: "Busy and current", Width: 400, Height: 300, Content: ui.View(view)})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	find := func(label string) (linux.TestAccessNode, bool) { return accessFind(w, label) }
	if _, ok := accessibility(w); !ok {
		t.Skip("accessibility automation not available on this platform")
	}
	eventually(t, "the navigation landmark", func() bool {
		n, ok := find("Path")
		return ok && n.Role == "filler"
	})
	eventually(t, "the current page", func() bool {
		n, ok := find("Settings")
		return ok && n.Is("active")
	})
	if n, _ := find("Home"); n.Is("active") {
		t.Errorf("the link home is current: %+v", n)
	}
	eventually(t, "the busy region", func() bool {
		n, ok := find("Messages")
		return ok && n.Is("busy")
	})
	mygo.RunOnMain(func() { finish() }) // GTK presses through the keyboard alone
	eventually(t, "the region loaded", func() bool {
		n, ok := find("Messages")
		return ok && !n.Is("busy")
	})
}
