package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// In a row, an element is as wide as its content, as before 1.0: its
// aspect ratio gives its height from that width, not its width from a
// height, bounded or not.
func TestAspectRatioOfABoundedHeight(t *testing.T) {
	for _, c := range []struct {
		name string
		s    style.Attr
		w, h float32
	}{
		{"max", style.Of(style.Height(style.Fill), style.MaxHeight(100), style.AspectRatio(2)), 0, 100},
		{"min", style.Of(style.Height(20), style.MinHeight(50), style.AspectRatio(2)), 0, 50},
	} {
		t.Run(c.name, func(t *testing.T) {
			var el Element
			tt := NewTester(func() {
				Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
					el = Box().Style(c.s)
				})
			}, 500, 500)
			if r := tt.e.absRect(el.id); r.W != c.w || r.H != c.h {
				t.Errorf("laid out %v×%v, want %v×%v", r.W, r.H, c.w, c.h)
			}
		})
	}
}
