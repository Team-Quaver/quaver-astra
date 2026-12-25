//go:build windows && (amd64 || arm64)

package video

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
)

// TestMFBackToBackSeekPosition checks that Position does not report 0 while
// Media Foundation is still completing the second of two back-to-back seeks
// after the first seek's eventSeeked cleared seekSince (#4027).
func TestMFBackToBackSeekPosition(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "seconds.mkv", time.Time{}, bytes.NewReader(secondsMKV))
	}))
	t.Cleanup(srv.Close)
	p, tt, shows := played(t, func() (*ui.VideoPlayer, error) { return OpenURL(srv.URL + "/seconds.mkv") })
	p.Pause()
	const first, second = 500 * time.Millisecond, 1500 * time.Millisecond
	p.Seek(first)
	p.Seek(second)
	wait.Until(t, "the picture at 1.5s", func() bool {
		tt.Frame()
		checkErr(t, p)
		if pos := p.Position(); pos < first-100*time.Millisecond {
			t.Fatalf("during back-to-back seek to %v: position dropped to %v", second, pos)
		}
		return near(shows(), green)
	})
	if pos := p.Position(); pos < second-100*time.Millisecond || pos > second+100*time.Millisecond {
		t.Errorf("sought to %v: position %v", second, pos)
	}
}
