//go:build !linux || android

package ui

import (
	"math"
	"testing"

	"github.com/egoist/mygo/style"
)

// TestOtherPlatformUnderlineUnchanged checks that non-Linux platforms keep
// decorateAs's size-based underline position and thickness unchanged.
func TestOtherPlatformUnderlineUnchanged(t *testing.T) {
	red := style.RGB(255, 0, 0)
	tt := NewTester(func() {
		Text("Hello").Label("t").Style(
			style.FontSize(20), style.Underline(true), style.DecorationColor(red),
		)
	}, 300, 80)
	tt.SetScale(2)
	fills := fillsIn(tt, red)
	if len(fills) != 1 {
		t.Fatalf("%d red fills, want 1", len(fills))
	}
	r, _ := tt.Find("t")
	l := layoutOf(t, tt, "t")
	wantY := float32(math.Round(float64((r.Y + l.Lines[0].Baseline + max(float32(1), float32(20)*0.09)) * 2)))
	wantH := float32(math.Max(1, math.Round(float64(float32(20)/14*2))))
	if fills[0].Rect.Y != wantY || fills[0].Rect.H != wantH {
		t.Errorf("underline Y=%v H=%v, want Y=%v H=%v", fills[0].Rect.Y, fills[0].Rect.H, wantY, wantH)
	}
}
