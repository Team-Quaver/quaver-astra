//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

func TestPhysicalKey(t *testing.T) {
	// GDK's keycodes are X's: evdev's plus 8.
	for _, tc := range []struct {
		code uint32
		want platform.Key
	}{
		{0, platform.KeyUnknown},
		{7, platform.KeyUnknown},
		{31 + 8, platform.KeyS},
		{41 + 8, platform.KeyBackquote},
		{53 + 8, platform.KeySlash},
		{98 + 8, platform.KeyUnknown}, // Keypad slash is not the main slash.
	} {
		if got := physicalKey(tc.code); got != tc.want {
			t.Errorf("keycode=%d: got %v, want %v", tc.code, got, tc.want)
		}
	}
}

func TestCursorNames(t *testing.T) {
	// Every cursor has its CSS name, which cursor themes name theirs by.
	for c := platform.CursorDefault; c <= platform.CursorNoDrop; c++ {
		if cursorNames[c] == "" {
			t.Errorf("cursor %d has no name", c)
		}
	}
}
