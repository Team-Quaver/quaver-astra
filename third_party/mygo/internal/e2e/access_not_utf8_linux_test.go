//go:build linux && !android && (amd64 || arm64 || loong64)

package e2e

import (
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestAccessNotUTF8 reads, as Orca does over AT-SPI, a button whose label is
// cut inside a character: GTK makes a D-Bus string of the name, which text
// that is not UTF-8 is none of.
func TestAccessNotUTF8(t *testing.T) {
	var frames atomic.Int32
	cut := "会议纪要"[:4]
	view := func() {
		ui.Column().Style(style.Padding(20)).Draw(countFrames(&frames)).Children(func() {
			ui.Button(cut)
		})
	}
	w := newWindow(t, mygo.WindowOptions{Title: cut, Width: 400, Height: 200, Content: ui.View(view)})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	if _, ok := accessibility(w); !ok {
		t.Skip("accessibility automation not available on this platform")
	}
	eventually(t, "the button", func() bool {
		_, ok := accessFind(w, "会\uFFFD", roleButton)
		return ok
	})
}
