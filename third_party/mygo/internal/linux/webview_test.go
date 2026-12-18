//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestWebViewAt checks where the surface passes the pointer through to the
// web views under it (its contains): over what shows of a page, the last
// placed on top, but where native UI covers it or a rounded corner cuts it
// off, and never over a closed web view.
func TestWebViewAt(t *testing.T) {
	under, over, closed := &window{}, &window{}, &window{closed: true}
	s := &surface{placed: []platform.WebViewPlacement{
		{
			WebView: under,
			Frame:   platform.RectF{X: 10, Y: 20, W: 60, H: 40},
			// Partly scrolled out: the clip is what shows of the frame.
			Clip:   platform.RectF{X: 10.5, Y: 20, W: 59.5, H: 40},
			Covers: []platform.RectF{{X: 30.5, Y: 30, W: 10, H: 5}},
		},
		{
			// A page 120 by 80 shown at half its size, its corners rounded
			// by 20 of its DIPs but the bottom-left one.
			WebView: over,
			Frame:   platform.RectF{X: 60, Y: 20, W: 60, H: 40}, Clip: platform.RectF{X: 60, Y: 20, W: 60, H: 40},
			Width: 120, Height: 80, Radii: [4]float64{20, 20, 20, 0},
		},
		{WebView: closed, Frame: platform.RectF{X: 0, Y: 70, W: 10, H: 10}, Clip: platform.RectF{X: 0, Y: 70, W: 10, H: 10}},
	}}
	for _, c := range []struct {
		x, y float64
		want *window
	}{
		{0, 0, nil},         // the content around the pages
		{10.2, 30, nil},     // scrolled out
		{11, 30, under},     // the page
		{35, 34, nil},       // a cover over it
		{41, 34, under},     // past the cover
		{60.5, 20.5, under}, // cut off by the top-left corner of the page on top
		{65, 25, over},      // inside its curve, over the page under it
		{60.5, 59.5, over},  // the bottom-left corner is square
		{119.5, 59.5, nil},  // the bottom-right is round
		{5, 75, nil},        // a closed web view
	} {
		if got := s.webViewAt(c.x, c.y); got != c.want {
			t.Errorf("webViewAt(%v, %v) = %p, want %p", c.x, c.y, got, c.want)
		}
	}
}
