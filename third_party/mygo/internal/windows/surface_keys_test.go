//go:build windows

package windows

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// recordingHandler takes the first key pressed and stops capturing keys at
// it, as a shortcut recorder does with the shortcut it records.
type recordingHandler struct {
	platform.WindowHandler
	s        *surface
	recorded platform.Key
}

func (h *recordingHandler) SurfaceEvent(ev platform.SurfaceEvent) bool {
	if ev.Kind != platform.KeyPressed || !h.s.capture {
		return false
	}
	h.recorded = ev.Key
	h.s.CaptureKeys(false)
	return true
}

// The key that ends the capture goes to the content alone until it is up:
// DefWindowProc would close the window at Alt+F4 and open the menu bar at
// F10. The next press is the window's again.
func TestCapturedKeyStaysFromWindow(t *testing.T) {
	const alt, repeat, release = 1 << 29, 1 << 30, 1<<31 | 1<<30
	for _, tc := range []struct {
		name string
		vk   uintptr
		lp   uintptr
		char uintptr
		want platform.Key
	}{
		{name: "Alt+F4", vk: 0x73, lp: 1 | alt, want: platform.KeyF4},
		{name: "F10", vk: 0x79, lp: 1, want: platform.KeyF10},
		{name: "Alt+K", vk: 'K', lp: 1 | alt, char: 'k', want: platform.KeyK},
		{name: "Alt+Space", vk: 0x20, lp: 1 | alt, char: ' ', want: platform.KeySpace},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := &recordingHandler{}
			s := &surface{w: &window{h: h}}
			h.s = s
			s.CaptureKeys(true)
			taken := func(what string, m uint32, wp, lp uintptr) {
				t.Helper()
				if _, handled := s.message(0, m, wp, lp); !handled {
					t.Errorf("the window got the %s", what)
				}
			}
			taken("press", wmSysKeyDown, tc.vk, tc.lp)
			if h.recorded != tc.want || s.capture {
				t.Fatalf("recorded key %v, capturing %v; want %v and no longer", h.recorded, s.capture, tc.want)
			}
			if tc.char != 0 {
				taken("character", wmSysChar, tc.char, tc.lp)
			}
			taken("repeat", wmSysKeyDown, tc.vk, tc.lp|repeat)
			if tc.char != 0 {
				taken("repeat's character", wmSysChar, tc.char, tc.lp|repeat)
			}
			taken("release", wmSysKeyUp, tc.vk, tc.lp|release)
			if _, handled := s.message(0, wmSysKeyDown, tc.vk, tc.lp); handled {
				t.Error("the window did not get the next press")
			}
		})
	}
}
