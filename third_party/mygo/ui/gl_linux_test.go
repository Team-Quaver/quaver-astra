//go:build linux && !android && (amd64 || arm64 || loong64)

package ui

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/internal/gpu/gl"
	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/style"
)

// TestNestedClipKeepsRoundedCornersGPU draws, with OpenGL, a rounded card
// that clips, holding a column that clips too and fills its bottom (#1418),
// at scale 1 and 2: the card's corners cut the column, as the CPU renderer
// draws them.
func TestNestedClipKeepsRoundedCornersGPU(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, scale := range []float32{1, 2} {
		tt := NewTester(func() {
			Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20)).Children(func() {
				Column().Style(style.Width(320), style.Height(120), style.Radius(10),
					style.Background(style.RGB(255, 255, 255)), style.BorderWidth(1), style.BorderColor(style.RGB(180, 180, 180)), style.Overflow(style.Clip)).Children(func() {
					Box().Style(style.Height(40), style.Width(style.Fill), style.NoShrink(true))
					Column().Style(style.Grow(1), style.Width(style.Fill), style.Overflow(style.Clip)).Children(func() {
						Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(0, 122, 255)))
					})
				})
			})
		}, 400, 220)
		tt.SetScale(scale)
		s := tt.scene()
		o, err := gl.NewOffscreen(false, s.Width, s.Height)
		if err != nil {
			t.Skip(err)
		}
		t.Log(o.Info())
		pix, err := o.Render(s)
		o.Release()
		if err != nil {
			t.Fatal(err)
		}
		gputest.Compare(t, "nested-clip", pix, s.Width*4, s)
	}
}

// TestStrokePolylineGPU draws StrokePolyline's segments with OpenGL, and
// OpenGL ES, as the CPU renderer draws them: an opaque line of rounded
// segments and a translucent single segment, twice each.
func TestStrokePolylineGPU(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	points := [][2]float32{{-10, 20}, {30, 70}, {60, 20}, {80, 60}, {100, 10}, {110, 25}, {170, 60}, {210, 20}}
	for _, es := range []bool{false, true} {
		for _, scale := range []float32{1, 2} {
			for _, tt := range []*Tester{
				polylineTester(points, true, style.RGB(20, 60, 230), scale),
				polylineTester(points[:2], true, style.RGBA(20, 60, 230, .4), scale),
			} {
				s := tt.scene()
				o, err := gl.NewOffscreen(es, s.Width, s.Height)
				if err != nil {
					t.Skip(err)
				}
				t.Log(o.Info())
				for range 2 {
					pix, err := o.Render(s)
					if err != nil {
						o.Release()
						t.Fatal(err)
					}
					gputest.Compare(t, "polyline", pix, s.Width*4, s)
				}
				o.Release()
			}
		}
	}
}
