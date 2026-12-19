package editor

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWrappedOccurrences(t *testing.T) {
	for _, tc := range []struct {
		text, word string
		breaks     []int
		want       [][2]int
	}{
		// The first row is offscreen. Don't restart the pattern at byte 3.
		{".......", "..", []int{3, 5, 7}, [][2]int{{2, 4}, {4, 6}, {4, 6}}},
		{"ab abc ab", "ab", []int{0, 2, 5, 8, 9}, [][2]int{{0, 2}, {7, 9}, {7, 9}}},
		{"a界面 b 界面", "界面", []int{0, 4, 7, 13, 16}, [][2]int{{10, 16}, {10, 16}}},
		{"!?!", "!?!", []int{0, 1, 2, 3}, [][2]int{{0, 3}, {0, 3}, {0, 3}}},
	} {
		l := lineLayout{text: tc.text}
		var got [][2]int
		at := 0
		for i, from := range tc.breaks[:len(tc.breaks)-1] {
			row := rowLayout{from: from, to: tc.breaks[i+1]}
			at = l.occurrences(tc.word, at, &row, func(a, b int) { got = append(got, [2]int{a, b}) })
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%q in %q: got %v, want %v", tc.word, tc.text, got, tc.want)
		}
	}
}

// A deletion bar's stripes keep to the content: those of lines whose
// height isn't a multiple of 4 continue one another's, a stripe across
// a join split between the two, and scrolling moves them with the lines.
func TestBarStripes(t *testing.T) {
	// spans returns the stripes, as [top, bottom) in the content, of
	// lines of heights hs from top, at screenY on the screen.
	spans := func(top float64, screenY float32, hs ...float32) [][2]float32 {
		var out [][2]float32
		y := screenY
		for _, h := range hs {
			barStripes(ui.Rect{X: 0, Y: y, W: 4, H: h}, top+float64(y-screenY), func(r ui.Rect) {
				a, b := r.Y-screenY+float32(top), r.Y+r.H-screenY+float32(top)
				if n := len(out); n > 0 && out[n-1][1] == a {
					out[n-1][1] = b // a stripe split at a join
					return
				}
				out = append(out, [2]float32{a, b})
			})
			y += h
		}
		return out
	}
	check := func(name string, got [][2]float32, from, to float32) {
		t.Helper()
		var want [][2]float32
		for y := float32(0); y < to; y += 4 {
			if a, b := max(y, from), min(y+2, to); b > a {
				want = append(want, [2]float32{a, b})
			}
		}
		if len(got) != len(want) {
			t.Fatalf("%s: stripes %v, want %v", name, got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("%s: stripes %v, want %v", name, got, want)
			}
		}
	}
	check("18", spans(0, 10, 18, 18, 18), 0, 54)
	check("19.5", spans(0, 10, 19.5, 19.5, 19.5), 0, 58.5)
	// Lines from 37 in the content, scrolled by 11.25 and by 12.
	check("scrolled", spans(37, 25.75, 19.5, 19.5), 37, 76)
	check("scrolled more", spans(37, 25, 19.5, 19.5), 37, 76)
}
