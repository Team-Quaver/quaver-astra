//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// A session window's schemes are its store's, a default window's are
// the backend's: response decisions consult the same set registration
// wrote to, or downloads from a store's schemes are missed.
func TestWindowSchemesFor(t *testing.T) {
	b := &Backend{schemes: map[string]bool{"myapp": true}}
	store := &dataStore{b: b, schemes: map[string]bool{"files": true}}

	def := &window{b: b, opts: &platform.WindowOptions{}}
	if got := def.schemesFor(); !got["myapp"] || got["files"] {
		t.Errorf("default window schemes = %v, want only myapp", got)
	}

	sess := &window{b: b, opts: &platform.WindowOptions{DataStore: store}}
	if got := sess.schemesFor(); !got["files"] || got["myapp"] {
		t.Errorf("session window schemes = %v, want only files", got)
	}
}
