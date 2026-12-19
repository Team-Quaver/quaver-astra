package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestPainterDisabled: a drawing reads whether it, or an element it is
// inside, is disabled, and paints again as that changes, as a widget that
// keeps its opacity draws its disabled look.
func TestPainterDisabled(t *testing.T) {
	off := NewSignal(false)
	var drawn []bool
	tt := NewTester(func() {
		Column().Disabled(off).Children(func() {
			Row().Children(func() {
				Box().Style(style.Width(40), style.Height(20)).DimDisabled(false).Draw(func(p *Painter, r Rect) {
					drawn = append(drawn, p.Disabled())
				})
			})
		})
	}, 200, 100)
	tt.Frame()
	if len(drawn) == 0 || drawn[len(drawn)-1] {
		t.Fatalf("drawn %v, want a last draw not disabled", drawn)
	}
	handle(func() { off.Set(true) })
	tt.Frame()
	if !drawn[len(drawn)-1] {
		t.Fatalf("drawn %v after its ancestor was disabled, want disabled", drawn)
	}
	handle(func() { off.Set(false) })
	tt.Frame()
	if drawn[len(drawn)-1] {
		t.Fatalf("drawn %v after its ancestor was enabled, want enabled", drawn)
	}
}
