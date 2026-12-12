package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// An element faded with what is inside it shows its children each faded
// on its own when none overlaps, from its first frame on: the levels of
// a fill faded alone, not those of a layer drawn faded, which round a
// level apart (0 over white at half: 127, through a layer 128).
func TestFadedGroupFlatFromTheFirstFrame(t *testing.T) {
	for _, gray := range []uint8{0, 2, 244, 245} {
		c := style.RGB(gray, gray, gray)
		alone := NewTester(func() {
			Box().Style(style.Width(40), style.Height(20), style.Background(c), style.Opacity(0.5))
		}, 60, 60)
		want := alone.Image().RGBAAt(10, 10)
		tt := NewTester(func() {
			Column().Style(style.Opacity(0.5)).Children(func() {
				Box().Style(style.Width(40), style.Height(20), style.Background(c))
				Box().Style(style.Width(40), style.Height(20), style.Background(c))
			})
		}, 60, 60)
		for frame := range 3 {
			if got := tt.Image().RGBAAt(10, 10); got != want {
				t.Fatalf("gray %d, frame %d: %v, want %v as the fill faded alone", gray, frame, got, want)
			}
			tt.Frame()
		}
	}
}

// What is disabled dims flat, each thing it paints at half its opacity,
// even where they overlap, as a button's text over its background: not
// through a layer, which shows other levels.
func TestDisabledDimsFlat(t *testing.T) {
	tt := NewTester(func() {
		Button("Save").Disabled(true)
	}, 100, 40)
	tt.Frame()
	faded := false
	for _, op := range tt.scene().Ops {
		switch {
		case op.Kind == scene.OpImage:
			t.Fatalf("a disabled button paints through a layer: %+v", op)
		case op.Kind == scene.OpFill && op.Color.A == 255 && op.Opacity == 0.5 && op.Color != (scene.Color{R: 255, G: 255, B: 255, A: 255}):
			faded = true
		}
	}
	if !faded {
		t.Fatalf("a disabled button's background is not faded on its own: %+v", tt.scene().Ops)
	}
	// An opacity of its own still fades it as a group.
	tt = NewTester(func() {
		Button("Save").Disabled(true).Style(style.Opacity(0.8))
	}, 100, 40)
	tt.Frame()
	layer := false
	for _, op := range tt.scene().Ops {
		layer = layer || op.Kind == scene.OpImage
	}
	if !layer {
		t.Fatal("a disabled button with an opacity of its own paints flat")
	}
}
