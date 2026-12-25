//go:build windows && (amd64 || arm64)

package e2e

import (
	"testing"

	"github.com/egoist/mygo"
)

// A page clicked as soon as its script ran gets the click, though it
// showed no frame yet (takeEarlyInput): the other tests click pages then.
// This one is at an https URL and has nothing to paint, for which Chromium
// holds its first frame back for half a second on a fast machine too.
func TestClickBeforeFirstFrame(t *testing.T) {
	w := newWindow(t, mygo.WindowOptions{Width: 400, Height: 300})
	w.Page().LoadHTML(`<!doctype html><body style="margin:0;height:100vh" onclick="window.clicked = true"><script>window.ready = true</script></body>`, "https://example.com/")
	waitFor(t, w, "window.ready")
	if !clickPage(w, 100, 50) {
		t.Fatal("clicking the page failed")
	}
	waitFor(t, w, "window.clicked")
}
