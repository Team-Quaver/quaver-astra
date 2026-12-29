//go:build darwin && !ios

package darwin

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestAccessAtWhatShows: accessAt finds the element showing at a point,
// not a row after it whose box covers the point where its scroll
// container cuts it (#4362).
func TestAccessAtWhatShows(t *testing.T) {
	button := platform.RectF{X: 12, Y: 12, W: 80, H: 36}
	s := &surface{
		access: platform.AccessTree{Nodes: []platform.AccessNode{
			{ID: 1, Parent: -1, Role: platform.RoleButton, Bounds: button, Visible: button},
			{ID: 2, Parent: -1, Role: platform.RoleList, Bounds: platform.RectF{Y: 60, W: 480, H: 420}, Visible: platform.RectF{Y: 60, W: 480, H: 420}},
			// Scrolled up by 130 in rows of 90: half of row 1 shows.
			{ID: 3, Parent: 1, Role: platform.RoleText, Bounds: platform.RectF{Y: 20, W: 480, H: 90}, Visible: platform.RectF{Y: 60, W: 480, H: 50}},
		}},
		elements: map[uint64]*accessElement{1: {obj: 101}, 2: {obj: 102}, 3: {obj: 103}},
	}
	for _, c := range []struct {
		x, y float64
		want id
	}{
		{52, 30, 101},  // the button, under the row's box
		{200, 80, 103}, // what shows of the row
		{200, 200, 102},
		{200, 30, 0}, // under the row's clipped box, nothing shows there
	} {
		if got := s.accessAt(c.x, c.y); got != c.want {
			t.Errorf("accessAt(%v, %v) = %d, want %d", c.x, c.y, got, c.want)
		}
	}
}
