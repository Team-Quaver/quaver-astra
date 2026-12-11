package terminal

import (
	"testing"

	"github.com/egoist/mygo/plugins/terminal/internal/vt"
)

func TestWin32InputMode(t *testing.T) {
	for _, tc := range []struct {
		name   string
		writes []string
		on     bool
	}{
		{"set", []string{"\x1b[?9001h"}, true},
		{"split over writes", []string{"hi \x1b[?90", "01h there"}, true},
		{"split after ESC", []string{"\x1b", "[?9001h"}, true},
		{"with other modes", []string{"\x1b[?1004;9001h"}, true},
		{"first of several", []string{"\x1b[?9001;1004h"}, true},
		{"reset", []string{"\x1b[?9001h", "\x1b[?9001l"}, false},
		{"RIS", []string{"\x1b[?9001h", "\x1bc"}, false},
		{"not private", []string{"\x1b[9001h"}, false},
		{"other mode", []string{"\x1b[?1004h"}, false},
		{"inside OSC", []string{"\x1b]0;\x1b[?9001h\x07"}, false},
		{"inside OSC, ST", []string{"\x1b]0;x\x1b\\\x1b[?9001h"}, true},
		{"inside DCS", []string{"\x1bP\x1b[?9001h\x1b\\"}, false},
		{"inside DCS split", []string{"\x1bPq", "\x1b[?9001h", "\x1b\\"}, false},
		{"after DCS", []string{"\x1bPq\x1b\\", "\x1b[?9001h"}, true},
		{"inside APC", []string{"\x1b_\x1b[?9001h\x1b\\"}, false},
		{"cancelled CSI", []string{"\x1b[?90\x1801h"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var m win32InputMode
			for _, w := range tc.writes {
				m.track([]byte(w))
			}
			if m.on != tc.on {
				t.Errorf("on = %v, want %v", m.on, tc.on)
			}
		})
	}
}

func TestEncodeWin32Key(t *testing.T) {
	for _, tc := range []struct {
		name string
		k    vt.KeyEvent
		want string
	}{
		{"shift+enter", vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyEnter, Mods: vt.ModShift, Unshifted: '\r'}, "\x1b[13;0;13;1;16;1_"},
		{"enter released", vt.KeyEvent{Action: vt.KeyRelease, Key: vt.KeyEnter, Unshifted: '\r'}, "\x1b[13;0;13;0;0;1_"},
		{"ctrl+a", vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyA, Mods: vt.ModCtrl, Unshifted: 'a'}, "\x1b[65;0;1;1;8;1_"},
		{"shift+a", vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyA, Mods: vt.ModShift, Unshifted: 'a'}, "\x1b[65;0;65;1;16;1_"},
		{"up", vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyArrowUp}, "\x1b[38;0;0;1;256;1_"},
		{"shift+left", vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyArrowLeft, Mods: vt.ModShift}, "\x1b[37;0;0;1;272;1_"},
		{"escape", vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyEscape}, "\x1b[27;0;27;1;0;1_"},
		{"F5", vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyF1 + 4}, "\x1b[116;0;0;1;0;1_"},
		{"surrogate pair", vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyA, Text: "😀", Unshifted: 'a'}, "\x1b[65;0;55357;1;0;1_\x1b[65;0;56832;1;0;1_"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := string(encodeWin32Key(tc.k)); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
