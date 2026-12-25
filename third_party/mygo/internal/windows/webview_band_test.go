//go:build windows && (amd64 || arm64)

package windows

import "testing"

// TestNextBand checks the band a page taller than WebView2 draws is asked
// for, of a page 80000 pixels tall with 600 of it showing: at once for a
// page not kept at one, else as the part shown nears an edge of the band,
// and never again for a band the page is on its way to.
func TestNextBand(t *testing.T) {
	const height, visible = 80000, 600
	for _, c := range []struct {
		name        string
		band, asked float32
		kept        bool
		top         float32
		want        float32
		ask         bool
	}{
		{"a new page", 0, 0, false, 0, 0, true},
		{"the part inside the band", 0, 0, true, 3000, 0, false},
		{"the part near the band's end", 0, 0, true, 7000, 3204, true},
		{"the part near the band's start", 20000, 20000, true, 20400, 16604, true},
		{"the page's end", 71808, 71808, true, 79400, 71808, false},
		{"a page short of the band asked", 51808, 71808, true, 79400, 71808, false},
		{"a page short of it, the part moving on", 51808, 71808, true, 70000, 66204, true},
		{"a page that got shorter", 75000, 75000, true, 79400, 71808, true},
	} {
		want, ask := nextBand(c.band, c.asked, c.kept, height, c.top, visible)
		if want != c.want || ask != c.ask {
			t.Errorf("%s: %v %v, want %v %v", c.name, want, ask, c.want, c.ask)
		}
	}
}
