//go:build windows && (amd64 || arm64)

package windows

import (
	"net/http"
	"testing"
)

// TestStatusText checks every status an app's handler may answer with
// against net/http, which the backend itself does not import.
func TestStatusText(t *testing.T) {
	for status := -1; status < 1000; status++ {
		if got, want := statusText(status), http.StatusText(status); got != want {
			t.Errorf("statusText(%d) = %q, http.StatusText gives %q", status, got, want)
		}
	}
}
