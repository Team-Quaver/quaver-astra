package markdown

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A finger dragging over a reply pans the ScrollView it is in rather
// than selecting its text, whether the view keeps its own selection or
// shares one around it (#3450).
func TestFingerPansOverView(t *testing.T) {
	md := strings.Repeat("A paragraph to drag a finger over.\n\n", 200)
	for _, share := range []bool{false, true} {
		st := ui.NewScrollState()
		tt := ui.NewTester(func() {
			ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).TrackScroll(st).Children(func() {
				View(md, &Options{ShareSelection: share})
			})
		}, 390, 760)
		tt.Frame()
		tt.FingerDown(ui.Point{X: 200, Y: 500})
		for i := 1; i <= 20; i++ {
			tt.FingerMove(ui.Point{X: 200, Y: 500 - float32(i)*15})
			tt.Advance(16 * time.Millisecond)
		}
		tt.FingerUp(ui.Point{X: 200, Y: 200})
		tt.Advance(16 * time.Millisecond)
		if y := st.Y(); y < 250 {
			t.Errorf("ShareSelection %v: scrolled %v", share, y)
		}
		tt.Close()
	}
}
