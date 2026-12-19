package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

// TestRoundFrame: a window whose system keeps square corners has its
// frames cut to the corner radius: a rounded clip around everything the
// frame draws, and no background beyond it, so that the raster renderer
// and the GPU's shader antialias the same arc; none for a frame too small
// for the radius, or a radius of 0.
func TestRoundFrame(t *testing.T) {
	radius := 12.0
	tt := NewTester(func() {}, 100, 100)
	tt.e.corners = func() float64 { return radius }
	tt.Frame()
	s := tt.scene()
	if s.Background.A != 0 {
		t.Fatalf("background beyond the corners: %v", s.Background)
	}
	if len(s.Ops) == 0 || s.Ops[0].Kind != scene.OpPushClip || s.Ops[0].Radii != scene.Uniform(12) {
		t.Fatalf("not rounded: %+v", s.Ops)
	}
	if last := s.Ops[len(s.Ops)-1]; last.Kind != scene.OpPopClip {
		t.Fatalf("the clip is not around all of the frame: %v last", last.Kind)
	}
	for _, r := range []float64{60, 0} {
		radius = r
		tt.Frame()
		if ops := tt.scene().Ops; len(ops) > 0 && ops[0].Kind == scene.OpPushClip && ops[0].Radii != ([4]float32{}) {
			t.Errorf("radius %v: the frame of 100×100 is rounded", r)
		}
	}
}

// TestRoundedFrameCorners: the frames of a window that rounds its own
// corners show nothing beyond the arc, its opaque theme background
// included, and are square again while the radius is 0 (maximized).
func TestRoundedFrameCorners(t *testing.T) {
	radius := 16.0
	tt := NewTester(func() {}, 200, 100)
	tt.SetDark(true)
	tt.e.corners = func() float64 { return radius }
	tt.SetScale(2)
	bg := sceneColor(tt.e.theme.Resolve(tt.e.paintStyle(tt.e.root).Background))
	img := tt.Image()
	for _, p := range [][2]int{{0, 0}, {399, 0}, {0, 199}, {399, 199}, {3, 3}} {
		if c := img.RGBAAt(p[0], p[1]); c.A != 0 {
			t.Errorf("corner %v: %v, want clear", p, c)
		}
	}
	if c := img.RGBAAt(200, 100); c.R != bg.R || c.G != bg.G || c.B != bg.B {
		t.Errorf("middle: %v, want %v", c, bg)
	}
	radius = 0
	tt.Frame()
	if c := tt.Image().RGBAAt(0, 0); c.R != bg.R || c.G != bg.G || c.B != bg.B || c.A != 255 {
		t.Errorf("square corner: %v, want %v", c, bg)
	}
}
