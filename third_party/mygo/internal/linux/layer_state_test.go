//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

type fullScreenEvents struct {
	platform.WindowHandler
	entered, left int
}

func (h *fullScreenEvents) EnteredFullScreen() { h.entered++ }
func (h *fullScreenEvents) LeftFullScreen()    { h.left++ }

// Layer surfaces (panels and overlays) ignore the full screen state that
// gtk4-layer-shell reports for them; other windows keep it.
func TestLayerPanelFullScreenState(t *testing.T) {
	for _, tc := range []struct {
		name         string
		panel, layer bool
		wantEvents   int
	}{
		{"layer panel", true, true, 0},
		{"fallback panel", true, false, 1},
		{"layer overlay", false, true, 0},
		{"ordinary window", false, false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := &fullScreenEvents{}
			w := window{h: h, opts: &platform.WindowOptions{Panel: tc.panel}, layer: tc.layer}
			w.stateChanged(gdkStateFocused | gdkStateFullscreen)
			if w.IsFullScreen() != (tc.wantEvents != 0) || w.state&gdkStateFocused == 0 {
				t.Errorf("unexpected window state: %#x", w.state)
			}
			w.stateChanged(gdkStateFocused)
			if h.entered != tc.wantEvents || h.left != tc.wantEvents {
				t.Errorf("full screen events: entered=%d left=%d, want %d each", h.entered, h.left, tc.wantEvents)
			}
		})
	}
}
