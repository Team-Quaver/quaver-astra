package editor

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// An inlay with a Color is painted in it, one without keeps the muted
// default, and setting only another color paints the line again.
func TestInlayColorPaintsTheText(t *testing.T) {
	count := func(tt *tester, match func(r, g, b uint8) bool) int {
		img, n := tt.Image(), 0
		for i := 0; i < len(img.Pix); i += 4 {
			if match(img.Pix[i], img.Pix[i+1], img.Pix[i+2]) {
				n++
			}
		}
		return n
	}
	reddish := func(r, g, b uint8) bool { return r > 150 && g < 90 && b < 90 }
	greenish := func(r, g, b uint8) bool { return g > 150 && r < 90 && b < 90 }
	trailing := func(c style.Color) []Inlay {
		return []Inlay{{Offset: 3, Text: "  error here", Trailing: true, Color: c}}
	}
	st := &State{Buffer: NewBuffer("abc\n")}
	st.SetInlays(trailing(style.RGB(220, 20, 20)))
	tt := newTester(func() { View(st).Style(fillStyle) }, 240, 120)
	tt.Frame()
	if r, g := count(tt, reddish), count(tt, greenish); r == 0 || g != 0 {
		t.Fatalf("red inlay: %d red pixels, %d green", r, g)
	}
	st.SetInlays(trailing(style.RGB(20, 200, 20)))
	tt.Frame()
	if r, g := count(tt, reddish), count(tt, greenish); r != 0 || g == 0 {
		t.Fatalf("inlay set green: %d red pixels, %d green", r, g)
	}
	st.SetInlays(trailing(style.Color{}))
	tt.Frame()
	if r, g := count(tt, reddish), count(tt, greenish); r != 0 || g != 0 {
		t.Fatalf("inlay without a color: %d red pixels, %d green, want the muted default", r, g)
	}
}
