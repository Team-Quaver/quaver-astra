package mobile

import (
	"testing"

	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/platform"
)

// scroller is the content of a surface that shows more below alone.
type scroller struct {
	platform.WindowHandler
}

func (scroller) SurfaceEvent(ev platform.SurfaceEvent) bool {
	return ev.Kind == platform.AccessAction && ev.ID == 7 && ev.Action == platform.AccessScrollDown
}

// The host hears whether a page was scrolled, for VoiceOver to tell that
// the end is reached, and that the other actions are done (#4574).
func TestAccessibilityScrollAnswers(t *testing.T) {
	b, h := startBackend(t)
	w, _ := surfaceWindow(t, b, h)
	onMain(b, func() { w.h = scroller{} })
	for _, tc := range []struct {
		action  string
		handled bool
	}{
		{"scrollDown", true}, {"scrollUp", false}, {"scrollLeft", false}, {"scrollRight", false},
		{"press", true}, {"scrollIntoView", true}, {"fly", false},
	} {
		var handled bool
		h.onUI(func() {
			out := deliver(encodeEvent(func(wr *wire.Writer) {
				wr.Uvarint(wire.EventAccessibilityAction)
				wr.Int(w.id)
				wr.Int(7)
				wr.String(tc.action)
			}), true)
			r := wire.Reader{Buf: out}
			handled = r.Bool()
		})
		if handled != tc.handled {
			t.Errorf("%s: handled %v, want %v", tc.action, handled, tc.handled)
		}
	}
}
