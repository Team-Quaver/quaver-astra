package platform

import "testing"

func TestKeyboardKindASCII(t *testing.T) {
	for _, tc := range []struct {
		kind KeyboardKind
		want bool
	}{
		{KeyboardDefault, false},
		{KeyboardEmail, true},
		{KeyboardNumber, true},
		{KeyboardDecimal, true},
		{KeyboardPhone, true},
		{KeyboardURL, true},
		{KeyboardSearch, false},
		{KeyboardASCII, true},
	} {
		if got := tc.kind.ASCII(); got != tc.want {
			t.Errorf("KeyboardKind(%d).ASCII() = %t, want %t", tc.kind, got, tc.want)
		}
	}
}
