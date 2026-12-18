//go:build linux && !android && (amd64 || arm64 || loong64)

package e2e

import (
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestAccessDisabled reads, as Orca does over AT-SPI, a button that is
// only unavailable (AccessDisabled, aria-disabled): not sensitive, yet
// focusable, where a button Disabled is neither. GTK 4 never gives the
// enabled state, and lets assistive technology focus and press only
// widgets: the keyboard reaches the button (accessCan).
func TestAccessDisabled(t *testing.T) {
	var frames atomic.Int32
	var focused atomic.Bool
	view := func() {
		ui.Column().Style(style.Padding(20), style.Gap(10)).Draw(countFrames(&frames)).Children(func() {
			ui.Button("Delete project").AccessDisabled(true).OnFocus(focused.Store)
			ui.Button("Close").Disabled(true)
		})
	}
	w := newWindow(t, mygo.WindowOptions{Title: "Unavailable", Width: 400, Height: 200, Content: ui.View(view)})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	if _, ok := accessibility(w); !ok {
		t.Skip("accessibility automation not available on this platform")
	}
	states := func(label string) (enabled, focusable, ok bool) {
		n, ok := accessFind(w, label, roleButton)
		return n.Is("sensitive"), n.Is("focusable"), ok
	}
	eventually(t, "the unavailable button", func() bool {
		enabled, focusable, ok := states("Delete project")
		return ok && !enabled && focusable
	})
	if enabled, focusable, ok := states("Close"); !ok || enabled || focusable {
		t.Errorf("Close: enabled %v, focusable %v, found %v", enabled, focusable, ok)
	}
	if !accessCan("focus") {
		return
	}
	if accessPerform(w, "Delete project", "press", "") {
		t.Error("assistive technology pressed the unavailable button")
	}
	if accessPerform(w, "Close", "focus", "") {
		t.Error("assistive technology focused the disabled button")
	}
	if !accessPerform(w, "Delete project", "focus", "") {
		t.Fatal("cannot focus the unavailable button")
	}
	eventually(t, "the unavailable button focused", focused.Load)
}
