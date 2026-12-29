package mobile

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/platform"
)

// What the content announces is read out after what the screen reader is
// reading, and what an alert shows at once: the host is told which.
func TestAlertsInterruptAnnouncementsDoNot(t *testing.T) {
	b, h := startBackend(t)
	w, _ := surfaceWindow(t, b, h)
	onMain(b, func() {
		w.s.accessOn = true
		w.s.UpdateAccessibility(&platform.AccessTree{Announcements: []string{"Saved"}})
		w.s.UpdateAccessibility(&platform.AccessTree{Alerts: []string{"No connection"}})
		w.s.UpdateAccessibility(&platform.AccessTree{})
	})
	settle(h)
	h.mu.Lock()
	defer h.mu.Unlock()
	var got []wire.Announce
	for i, op := range h.calls {
		if op == wire.CallAnnounce {
			r := wire.Reader{Buf: h.msgs[i]}
			r.Uvarint()
			got = append(got, wire.Announce{Text: r.String(), Interrupt: r.Bool()})
		}
	}
	if want := []wire.Announce{{Text: "Saved"}, {Text: "No connection", Interrupt: true}}; !slices.Equal(got, want) {
		t.Errorf("read out: %+v, want %+v", got, want)
	}
}
