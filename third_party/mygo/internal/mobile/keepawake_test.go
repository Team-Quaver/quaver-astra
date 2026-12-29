package mobile

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/mobile/wire"
)

// Power.KeepAwake keeps the screen on for all of the app's holds: from the
// first until the last is released, in whatever order they are.
func TestKeepAwake(t *testing.T) {
	b, h := startBackend(t)
	var video, export func()
	onMain(b, func() {
		video = b.Power().KeepAwake(true, "Playing a video")
		export = b.Power().KeepAwake(false, "Exporting")
	})
	onMain(b, video)
	h.onUI(func() {})
	if got := keepAwakeCalls(h); !slices.Equal(got, []bool{true}) {
		t.Fatalf("after two holds and one release the host was told %v", got)
	}
	onMain(b, export)
	onMain(b, func() { b.Power().KeepAwake(true, "Again") })
	h.onUI(func() {})
	if got := keepAwakeCalls(h); !slices.Equal(got, []bool{true, false, true}) {
		t.Fatalf("after the last release and another hold the host was told %v", got)
	}
}

func keepAwakeCalls(h *fakeHost) []bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	var got []bool
	for i, c := range h.calls {
		if c == wire.CallKeepAwake {
			r := wire.Reader{Buf: h.msgs[i]}
			r.Uvarint()
			got = append(got, r.Bool())
		}
	}
	return got
}
