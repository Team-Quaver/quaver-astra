//go:build windows && (amd64 || arm64)

package windows

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

func TestIMEEnabled(t *testing.T) {
	for _, tc := range []struct {
		name  string
		state platform.TextInputState
		want  bool
	}{
		{"inactive", platform.TextInputState{}, false},
		{"plain", platform.TextInputState{Active: true}, true},
		{"explicitly disabled", platform.TextInputState{Active: true, NoInputMethod: true}, false},
		{"password", platform.TextInputState{Active: true, Traits: platform.TextTraits{Secure: true}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := imeEnabled(tc.state); got != tc.want {
				t.Errorf("imeEnabled = %t, want %t", got, tc.want)
			}
		})
	}
}
