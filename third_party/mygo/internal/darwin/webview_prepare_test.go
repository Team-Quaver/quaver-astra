//go:build darwin && !ios

package darwin

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestPreparedRect checks the part of a page as tall as its content that
// WebKit paints (#3344): what the scroll container shows of it and its
// height again above and below, within the page, in the page's units.
func TestPreparedRect(t *testing.T) {
	for _, c := range []struct {
		name    string
		c, f    platform.RectF
		pw, ph  float64
		want    NSRect
		visible bool
	}{
		{"the top of the page", platform.RectF{X: 0, Y: 50, W: 400, H: 300}, platform.RectF{X: 0, Y: 50, W: 400, H: 10000}, 400, 10000,
			NSRect{Size: NSSize{400, 600}}, true},
		{"scrolled down", platform.RectF{X: 0, Y: 50, W: 400, H: 300}, platform.RectF{X: 0, Y: -2950, W: 400, H: 10000}, 400, 10000,
			NSRect{Origin: NSPoint{0, 2700}, Size: NSSize{400, 900}}, true},
		{"its end", platform.RectF{X: 0, Y: 50, W: 400, H: 300}, platform.RectF{X: 0, Y: -9650, W: 400, H: 10000}, 400, 10000,
			NSRect{Origin: NSPoint{0, 9400}, Size: NSSize{400, 600}}, true},
		{"half shown and scaled", platform.RectF{X: 100, Y: 0, W: 200, H: 100}, platform.RectF{X: 0, Y: 0, W: 200, H: 5000}, 400, 10000,
			NSRect{Origin: NSPoint{200, 0}, Size: NSSize{200, 400}}, true},
		{"none of it shows", platform.RectF{X: 0, Y: 0, W: 400, H: 300}, platform.RectF{X: 0, Y: 400, W: 400, H: 10000}, 400, 10000,
			NSRect{}, false},
	} {
		got, ok := preparedRect(c.c, c.f, c.pw, c.ph)
		if got != c.want || ok != c.visible {
			t.Errorf("%s: %+v %v, want %+v %v", c.name, got, ok, c.want, c.visible)
		}
	}
}
