package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A text of one line measured at no width first, as a grid's
// FitContent track measures it, then laid out wider, keeps its alignment there: centered, at its end or
// right to left, it is not where the narrow layout put it.
func TestTextAlignedWiderThanMeasured(t *testing.T) {
	cases := []struct {
		name  string
		align style.Alignment
		rtl   bool
		want  string // where its words are in its box: left, center, right
	}{
		{"start", 0, false, "left"},
		{"center", style.Center, false, "center"},
		{"end", style.End, false, "right"},
		{"rtl", 0, true, "right"},
		{"rtl end", style.End, true, "left"},
	}
	for _, c := range cases {
		for _, in := range []string{"grid"} {
			tt := NewTester(func() {
				text := func() {
					Text("Hi").Label("t").Style(style.TextAlign(c.align), style.FontSize(20))
					// Wider than the text, which stretches as wide.
					Column().Children(func() { sized(200, 10, style.Attr{}) })
				}
				outer := Box().Style(style.Columns(style.Tracks(style.FitContent())))
				if c.rtl {
					outer = outer.Direction(RightToLeft)
				}
				outer.Children(text)
			}, 400, 100)
			r := box(t, tt, "t")
			if r.W < 199 {
				t.Errorf("%s in %s: the text is %v wide", c.name, in, r.W)
				continue
			}
			img := tt.Image()
			isDark := func(r, g, b uint8) bool { return r < 120 && g < 120 && b < 120 }
			third := r.W / 3
			var got []string
			for i, part := range []string{"left", "center", "right"} {
				if n, _ := countPixels(img, Rect{r.X + float32(i)*third, r.Y, third, r.H}, 1, isDark); n > 10 {
					got = append(got, part)
				}
			}
			if len(got) != 1 || got[0] != c.want {
				t.Errorf("%s in %s: its words are in the %v of its box, want %s", c.name, in, got, c.want)
			}
		}
	}
}
