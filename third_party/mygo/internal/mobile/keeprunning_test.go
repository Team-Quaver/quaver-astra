package mobile

import (
	"testing"

	"github.com/egoist/mygo/internal/mobile/wire"
)

// Power.KeepRunning holds one background task or foreground service on
// the host for all of the app's holds: started by the first, stopped by
// the last release, with the first hold's reason.
func TestKeepRunning(t *testing.T) {
	b, h := startBackend(t)
	var first, second func()
	onMain(b, func() {
		first = b.Power().KeepRunning("Uploading photos")
		second = b.Power().KeepRunning("Syncing")
	})
	onMain(b, first)
	h.onUI(func() {})
	if got := keepRunningCalls(h); len(got) != 1 || !got[0].On || got[0].Reason != "Uploading photos" {
		t.Fatalf("after two holds and one release: %+v", got)
	}
	onMain(b, second)
	h.onUI(func() {})
	if got := keepRunningCalls(h); len(got) != 2 || got[1].On {
		t.Fatalf("after the last release: %+v", got)
	}
	// Holding again starts it again.
	onMain(b, func() { b.Power().KeepRunning("Again")() })
	h.onUI(func() {})
	if got := keepRunningCalls(h); len(got) != 4 || !got[2].On || got[3].On {
		t.Fatalf("after another hold and release: %+v", got)
	}
}

func keepRunningCalls(h *fakeHost) []wire.KeepRunning {
	h.mu.Lock()
	defer h.mu.Unlock()
	var got []wire.KeepRunning
	for i, c := range h.calls {
		if c == wire.CallKeepRunning {
			r := wire.Reader{Buf: h.msgs[i]}
			r.Uvarint()
			got = append(got, wire.KeepRunning{On: r.Bool(), Reason: r.String()})
		}
	}
	return got
}
