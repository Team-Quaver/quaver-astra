package ui

import (
	"math"
	"testing"

	"github.com/egoist/mygo/style"
)

// An element declaring its baseline (Baseline) lines it up with the
// text's, in place of its bottom, and a row centering its children still
// centers it.
func TestBaselineDeclared(t *testing.T) {
	for _, align := range []style.Alignment{style.Baseline, style.Center} {
		var row, icon, label Element
		tt := NewTester(func() {
			row = Row().Style(style.Align(align), style.Gap(4)).Children(func() {
				icon = Box().Style(style.Width(13), style.Height(13)).Baseline(11)
				label = Text("Failed").Style(style.FontSize(13))
			})
		}, 400, 300)
		tt.Frame()
		ib, lr, rr := icon.Bounds(), label.Bounds(), row.Bounds()
		lb, _ := tt.e.baselineOf(label.id)
		if align == style.Center {
			if d := (ib.Y + ib.H/2) - (lr.Y + lr.H/2); math.Abs(float64(d)) > 0.01 {
				t.Errorf("centered, the icon's middle is %v below the text's", d)
			}
			continue
		}
		if d := ib.Y + 11 - (lr.Y + lb); math.Abs(float64(d)) > 0.01 {
			t.Errorf("the icon's baseline is %v below the text's", d)
		}
		if want := max(ib.Y+ib.H, lr.Y+lr.H) - rr.Y; math.Abs(float64(rr.H-want)) > 0.01 {
			t.Errorf("the row is %v high, want %v", rr.H, want)
		}
	}
}

// A font's cap height is its own, below its ascent.
func TestFontCapHeight(t *testing.T) {
	m := Font{Size: 13}.Metrics()
	if m.CapHeight <= 0 || m.CapHeight >= m.Ascent {
		t.Errorf("cap height %v, ascent %v", m.CapHeight, m.Ascent)
	}
}
