package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A text kept on one line is as high as what of it shows: cutting off its
// tallest words, or showing them again, as its width changes, changes its
// height, and what is under it moves.
func TestCutLineHeightFollowsWidth(t *testing.T) {
	for _, c := range []struct {
		name string
		// taller says that the line is taller with what a narrow view cuts.
		taller bool
		make   func()
	}{
		{"spans", true, func() {
			RichText(func() {
				Text("A title on one line, then ")
				Text("large").Style(style.FontSize(40))
			}).Style(style.MaxLines(1))
		}},
		{"spans, single line", true, func() {
			RichText(func() {
				Text("A title on one line, then ")
				Text("large").Style(style.FontSize(40))
			}).Style(style.SingleLine(true))
		}},
		{"another font", false, func() { Text("A title on one line, then မြန်မာ").Style(style.MaxLines(1)) }},
		{"plain", false, func() { Text("A title on one line, then more").Style(style.MaxLines(1)) }},
		{"not cut", false, func() { Text("A title on one line, then မြန်မာ").Style(style.NoWrap(true)) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			below := func(widths ...float32) float32 {
				tt := NewTester(func() {
					Column().Style(style.Width(style.Fill)).Children(func() {
						Box().Children(c.make)
						Text("below").Label("below")
					})
				}, widths[0], 200)
				defer tt.Close()
				for _, w := range widths[1:] {
					tt.Resize(w, 200)
				}
				return box(t, tt, "below").Y
			}
			wide, narrow := below(500), below(80)
			if c.taller && wide <= narrow {
				t.Fatalf("a line with the large word is %v high, without it %v", wide, narrow)
			}
			if got := below(500, 80); got != narrow {
				t.Errorf("narrowed, what is under it is at %v, want %v", got, narrow)
			}
			if got := below(80, 500); got != wide {
				t.Errorf("widened, what is under it is at %v, want %v", got, wide)
			}
			if got := below(500, 80, 500, 80); got != narrow {
				t.Errorf("narrowed again, what is under it is at %v, want %v", got, narrow)
			}
		})
	}
}
