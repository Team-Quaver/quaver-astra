package ui

import (
	"bytes"
	"fmt"
	"image/color"
	"math"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/raster"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// onGPULines has StrokePolyline draw as on a GPU, its segments as rounded
// rectangles, for the rest of the test, when on: the scene a GPU would
// receive, which the Tester draws on the CPU. It does not exercise a GPU
// driver.
func onGPULines(t *testing.T, on bool) {
	saved := gpuLines
	gpuLines = func(*engine) bool { return on }
	t.Cleanup(func() { gpuLines = saved })
}

// partialImage draws the frames of tt as a window drawing in memory does,
// only what changed of each (raster.Renderer), and returns the pixels of
// the last.
type partialImage struct{ r raster.Renderer }

func (pi *partialImage) frame(tt *Tester) []byte {
	pi.r.Render(tt.scene())
	return pi.r.Image.RGBA()
}

// polylineDrawing is a white window whose drawing draw paints, at scale.
func polylineDrawing(draw func(*Painter), scale float32) (*Tester, *Element) {
	var e Element
	tt := NewTester(func() {
		e = Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(func(p *Painter, _ Rect) { draw(p) })
	}, 200, 100)
	tt.SetScale(scale)
	return tt, &e
}

// A caller may reuse its points as soon as StrokePolyline returns. Both
// another call in the same frame and the next frame must keep earlier
// drawings intact, including masks used by the CPU and translucent lines.
func TestStrokePolylineScratchOwnership(t *testing.T) {
	for _, accelerated := range []bool{false, true} {
		for _, alpha := range []float32{1, .4} {
			for _, scale := range []float32{1, 2} {
				t.Run(fmt.Sprintf("gpu=%v/alpha=%g/scale=%g", accelerated, alpha, scale), func(t *testing.T) {
					onGPULines(t, accelerated)
					frame := 0
					scratch := make([][2]float32, 4)
					draw := func(reuse bool) func(*Painter) {
						return func(p *Painter) {
							lines := [][][2]float32{
								{{10, 20}, {30, 55 + float32(frame)*2}, {55, 15}, {80, 45}},
								{{120, 65}, {145, 25}, {180, 80}},
							}
							for i, points := range lines {
								input := points
								if reuse {
									input = scratch[:len(points)]
									copy(input, points)
								}
								p.StrokePolyline(input, 4, style.RGBA(uint8(20+i*180), 60, 230, alpha))
								if !slices.Equal(input, points) {
									t.Fatal("StrokePolyline changed the caller's points")
								}
								if reuse {
									clear(scratch)
								}
							}
						}
					}
					got, ge := polylineDrawing(draw(true), scale)
					want, we := polylineDrawing(draw(false), scale)
					var shown partialImage
					shown.frame(got)
					for frame = 1; frame < 4; frame++ {
						ge.Repaint()
						got.Frame()
						we.Repaint()
						want.Frame()
						if !bytes.Equal(shown.frame(got), want.Image().Pix) {
							t.Fatalf("frame %d: reusing caller storage changes the pixels", frame)
						}
					}
				})
			}
		}
	}
}

// A narrow spike and a gap occupy little of the image. Check them locally
// so missing either cannot hide in an average pixel error, then compare
// partial redraws after a point edit with a full render, byte for byte.
func TestStrokePolylineSpikeGapAndEdit(t *testing.T) {
	for _, accelerated := range []bool{false, true} {
		for _, scale := range []float32{1, 2} {
			for _, transformed := range []bool{false, true} {
				t.Run(fmt.Sprintf("gpu=%v/scale=%g/transform=%v", accelerated, scale, transformed), func(t *testing.T) {
					onGPULines(t, accelerated)
					points := make([][2]float32, 181)
					for i := range points {
						points[i] = [2]float32{10 + float32(i), 70}
					}
					for i := 75; i <= 105; i++ {
						points[i] = [2]float32{float32(math.NaN()), 0}
					}
					points[90] = [2]float32{100, 25} // isolated, between two breaks
					points[91] = [2]float32{0, float32(math.Inf(1))}
					points[40][1] = 15
					tt, e := polylineDrawing(func(p *Painter) {
						draw := func() { p.StrokePolyline(points, 5, style.RGB(20, 60, 230)) }
						if transformed {
							p.Transform(Scaling(.8, .75).Then(Translation(10, 8)), draw)
						} else {
							draw()
						}
					}, scale)
					var shown partialImage
					shown.frame(tt)
					probe := func(x, y float32, want color.RGBA) {
						t.Helper()
						if transformed {
							x, y = .8*x+10, .75*y+8
						}
						px, py := int(x*scale), int(y*scale)
						if got := tt.Image().RGBAAt(px, py); got != want {
							t.Errorf("at (%d,%d): %v, want %v", px, py, got, want)
						}
					}
					white, blue := color.RGBA{255, 255, 255, 255}, color.RGBA{20, 60, 230, 255}
					for _, tip := range []float32{15, 35, 15} {
						points[40][1] = tip
						e.Repaint()
						tt.Frame()
						probe(50, tip+2, blue)
						probe(100, 70, white) // disconnected runs must not join
						probe(100, 25, white) // an isolated point draws nothing
						if tip == 35 {
							probe(50, 17, white) // the old spike must be erased
						}
						if !bytes.Equal(shown.frame(tt), tt.Image().Pix) {
							t.Fatalf("tip at %g: partial redraw differs from a full render", tip)
						}
					}
				})
			}
		}
	}
}

// The polyline's segments on a GPU take the painter's transform and wide
// colors as fills painted one by one (Painter.add) do, including a
// zero-length segment between two differently oriented segments.
func TestStrokePolylineTransformComposition(t *testing.T) {
	onGPULines(t, true)
	e := NewTester(func() {}, 10, 10).e
	points := [][2]float32{{10, 10}, {13, 14}, {13, 14}, {17, 17}}
	for _, scale := range []float32{1, 1.25, 2} {
		for _, m := range []scene.Affine{
			{}, scene.Translation(.25, 3), scene.Scaling(1.7, .6), scene.Rotation(23),
			scene.Projective(1, .1, .2, 1, 2, 3, .001, -.002),
		} {
			t.Run(fmt.Sprintf("scale=%g/transform=%v", scale, m), func(t *testing.T) {
				var got, want scene.Scene
				p := &Painter{e: e, s: &got, scale: scale, opacity: 1, xf: m, clip: unbounded}
				q := &Painter{e: e, s: &want, scale: scale, opacity: 1, xf: m, clip: unbounded}
				for i, c := range []style.Color{style.RGB(20, 60, 230), style.RGB(230, 40, 20), wideGreen} {
					width := float32(i+1) * 1.5
					p.StrokePolyline(points, width, c)
					w := width * scale
					wide := q.wide(c, style.Color{}, style.Color{})
					for _, segment := range []struct {
						length float32
						m      scene.Affine
					}{
						{5 * scale, scene.Matrix(.6, .8, -.8, .6, 10*scale, 10*scale)},
						{0, scene.Translation(13*scale, 14*scale)},
						{5 * scale, scene.Matrix(.8, .6, -.6, .8, 13*scale, 14*scale)},
					} {
						q.add(scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: -w / 2, Y: -w / 2, W: segment.length + w, H: w},
							Radii: scene.Uniform(w / 2), Color: sceneColor(c), Wide: wide, Opacity: 1, Transform: segment.m})
					}
				}
				if !slices.Equal(got.Ops, want.Ops) || !slices.Equal(got.Wide, want.Wide) {
					t.Fatalf("polyline capsules differ from individually transformed fills:\n%+v\n%+v", got.Ops, want.Ops)
				}
			})
		}
	}
}
