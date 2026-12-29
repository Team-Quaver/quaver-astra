package ui

import (
	"fmt"
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// nearPixel checks that the pixel of img at x, y is c, within a unit or
// two of rounding.
func nearPixel(t *testing.T, img *image.RGBA, x, y int, c [3]int) {
	t.Helper()
	p := img.RGBAAt(x, y)
	got := [3]int{int(p.R), int(p.G), int(p.B)}
	for i := range got {
		if d := got[i] - c[i]; d < -2 || d > 2 {
			t.Fatalf("pixel at %d, %d is %v, want %v", x, y, got, c)
		}
	}
}

// layered reports whether the frame's scene draws a layer.
func layered(tt *Tester) bool {
	s := tt.scene()
	for i := range s.Ops {
		if op := &s.Ops[i]; op.Kind == scene.OpImage {
			if img := s.ImageOf(op); img != nil && img.Scene != nil {
				return true
			}
		}
	}
	return false
}

// TestOpacityGroup checks that two boxes overlapping inside a box at half
// opacity show as one, as CSS's group opacity has them, where they
// overlap as where they do not.
func TestOpacityGroup(t *testing.T) {
	red := style.RGB(255, 0, 0)
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Children(func() {
			Box().Style(style.Position(style.Absolute), style.Left(20), style.Top(20), style.Width(60), style.Height(40), style.Opacity(0.5)).Children(func() {
				Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(40), style.Height(40), style.Background(red))
				Box().Style(style.Position(style.Absolute), style.Left(20), style.Top(0), style.Width(40), style.Height(40), style.Background(red))
			})
		})
	}, 100, 80)
	img := tt.Image()
	nearPixel(t, img, 50, 40, [3]int{255, 127, 127}) // where they overlap
	nearPixel(t, img, 25, 40, [3]int{255, 127, 127})
	nearPixel(t, img, 75, 40, [3]int{255, 127, 127})
	nearPixel(t, img, 90, 70, [3]int{255, 255, 255})
	if !layered(tt) {
		t.Fatal("overlapping boxes painted flat")
	}
}

// TestOpacityGroupFlat checks that what fades without overlapping paints
// flat, each thing faded on its own, as it shows the same: after the
// first frame, which tells, no layer; and that it paints into its layer
// at once as it comes to overlap, and flat again as it stops.
func TestOpacityGroupFlat(t *testing.T) {
	red := style.RGB(255, 0, 0)
	x := NewSignal[float32](50)
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(80), style.Opacity(0.5)).Children(func() {
			Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(40), style.Height(40), style.Background(red))
			Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Position(style.Absolute), style.Left(x.Get()), style.Top(0), style.Width(40), style.Height(40), style.Background(red))
			}))
		})
	}, 100, 80)
	nearPixel(t, tt.Image(), 25, 20, [3]int{255, 127, 127})
	tt.Frame()
	if layered(tt) {
		t.Fatal("boxes side by side painted into a layer")
	}
	nearPixel(t, tt.Image(), 25, 20, [3]int{255, 127, 127})
	if tt.FrameRequested() {
		t.Fatal("a group painting flat kept asking for frames")
	}
	// Moved over the other, the box overlaps it: painted flat first, as
	// the frame before was, the group is painted again into its layer.
	x.Set(20)
	tt.Frame()
	if !layered(tt) {
		t.Fatal("overlapping boxes painted flat")
	}
	nearPixel(t, tt.Image(), 25, 20, [3]int{255, 127, 127})
	x.Set(50)
	tt.Frame()
	tt.Frame()
	if layered(tt) {
		t.Fatal("boxes apart again stayed in a layer")
	}
	nearPixel(t, tt.Image(), 25, 20, [3]int{255, 127, 127})
	nearPixel(t, tt.Image(), 70, 20, [3]int{255, 127, 127})
}

// TestOpacityGroupOpaque checks that an element at full opacity, or one
// without children, paints no layer.
func TestOpacityGroupOpaque(t *testing.T) {
	red, blue := style.RGB(255, 0, 0), style.RGB(0, 0, 255)
	tt := NewTester(func() {
		Column().Children(func() {
			Box().Style(style.Width(40), style.Height(40), style.Background(red), style.BorderWidth(4), style.BorderColor(blue), style.Opacity(0.5))
			Column().Style(style.Background(red), style.Opacity(1)).Children(func() {
				Box().Style(style.Width(40), style.Height(40), style.Background(blue))
			})
		})
	}, 100, 100)
	tt.Frame()
	if layered(tt) {
		t.Fatal("painted a layer")
	}
}

// TestOpacityGroupComesBack checks that a group made opaque, then faded
// again, paints what is inside it anew each time, rather than copy what
// it painted into the layer: as it is, at each opacity.
func TestOpacityGroupComesBack(t *testing.T) {
	red, white := style.RGB(255, 0, 0), style.RGB(255, 255, 255)
	faded := NewSignal(true)
	label := NewSignal("a")
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(white)).Children(func() {
			Box().Style(style.Dynamic(func() style.Attr {
				o := float32(1)
				if faded.Get() {
					o = 0.5
				}
				return style.Of(style.Width(80), style.Height(40), style.Background(red), style.Opacity(o))
			})).Children(func() {
				Text(label.Get).Style(style.TextColor(white))
			})
			Box().Style(style.Width(20), style.Height(20), style.Background(red))
		})
	}, 100, 100)
	nearPixel(t, tt.Image(), 70, 30, [3]int{255, 127, 127})
	canvases := tt.scene().Canvases
	if len(canvases) != 1 || canvases[0].Transient {
		t.Fatal("the faded group did not keep its layer")
	}
	layer := canvases[0]
	faded.Set(false)
	tt.Frame()
	if !layer.Transient {
		t.Error("the group kept its layer after becoming opaque")
	}
	nearPixel(t, tt.Image(), 70, 30, [3]int{255, 0, 0})
	label.Set("b")
	tt.Frame()
	faded.Set(true)
	tt.Frame()
	nearPixel(t, tt.Image(), 70, 30, [3]int{255, 127, 127})
	nearPixel(t, tt.Image(), 10, 50, [3]int{255, 0, 0})
	if !tt.HasText("b") {
		t.Fatalf("texts %q", tt.Texts())
	}
}

// painted reports whether some pixel of img in r is other than white.
func painted(img *image.RGBA, r image.Rectangle) bool {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if p := img.RGBAAt(x, y); p.R < 250 || p.G < 250 || p.B < 250 {
				return true
			}
		}
	}
	return false
}

// TestOpacityGroupHoldsBlur checks that a group's layer holds the blur of
// what is inside it, beyond the boxes: it was cut at their edges, which
// showed a square around a word's glow faded with it. Ported from before
// 1.0, which had it; 1.0 lost it, and the square came back.
func TestOpacityGroupHoldsBlur(t *testing.T) {
	white, red := style.RGB(255, 255, 255), style.RGB(255, 0, 0)
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(100), style.Background(white)).Children(func() {
			Box().Style(style.Position(style.Absolute), style.Left(60), style.Top(30), style.Width(80), style.Height(40), style.Opacity(0.5)).Children(func() {
				Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(40), style.Height(40), style.Background(red))
				Box().Style(style.Position(style.Absolute), style.Left(20), style.Top(0), style.Width(40), style.Height(40), style.Background(red))
				Box().Style(style.Position(style.Absolute), style.Left(40), style.Top(0), style.Width(40), style.Height(40), style.Background(red)).Blur(6)
			})
		})
	}, 200, 100)
	for range 2 {
		tt.Frame()
		if !layered(tt) {
			t.Fatal("overlapping boxes painted flat")
		}
		// 8 DIPs right of the boxes, within the blur's 18.
		if !painted(tt.Image(), image.Rect(146, 40, 150, 60)) {
			t.Fatal("the blur was cut at the edge of the boxes")
		}
	}
}

// TestOpacityGroupHoldsTextShadow checks that a group's layer holds a
// text's shadow cast beyond the boxes.
func TestOpacityGroupHoldsTextShadow(t *testing.T) {
	white, red := style.RGB(255, 255, 255), style.RGB(255, 0, 0)
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(100), style.Background(white)).Children(func() {
			Box().Style(style.Position(style.Absolute), style.Left(20), style.Top(30), style.Width(40), style.Height(40), style.Opacity(0.5)).Children(func() {
				Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(40), style.Height(40), style.Background(red))
				Text("Hi").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.FontSize(20), TextShadow(80, 0, 0, style.RGB(0, 0, 255)))
			})
		})
	}, 200, 100)
	tt.Frame()
	if !layered(tt) {
		t.Fatal("the text over the box painted flat")
	}
	if !painted(tt.Image(), image.Rect(100, 30, 140, 70)) {
		t.Fatal("the text's shadow beyond the boxes was cut")
	}
}

// TestCacheHoldsBlur checks that a kept layer (Cache) holds the blur of
// what is inside it, beyond the boxes.
func TestCacheHoldsBlur(t *testing.T) {
	white, red := style.RGB(255, 255, 255), style.RGB(255, 0, 0)
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(100), style.Background(white)).Children(func() {
			Box().Style(style.Position(style.Absolute), style.Left(60), style.Top(30), style.Width(40), style.Height(40)).Cache().Children(func() {
				Box().Style(style.Width(40), style.Height(40), style.Background(red)).Blur(6)
			})
		})
	}, 200, 100)
	for range 2 {
		tt.Frame()
		if !painted(tt.Image(), image.Rect(106, 40, 110, 60)) {
			t.Fatal("the blur was cut at the edge of the boxes")
		}
	}
}

// TestLayerKeepsTransformedChildren checks that a layer (Cache or Blur)
// of an untransformed element keeps what is scaled or rotated inside it
// in its place, as it draws without the layer.
func TestLayerKeepsTransformedChildren(t *testing.T) {
	white, red := style.RGB(255, 255, 255), style.RGB(255, 0, 0)
	layers := map[string]func(e Element) Element{
		"cache": func(e Element) Element { return e.Cache() },
		"blur":  func(e Element) Element { return e.Blur(0.5) },
	}
	turns := map[string]style.Transform{
		"scale":  {Scale: 0.5},
		"rotate": {Rotate: 45},
	}
	for ln, layer := range layers {
		for tn, turn := range turns {
			tt := NewTester(func() {
				Box().Style(style.Width(200), style.Height(100), style.Background(white)).Children(func() {
					layer(Box().Style(style.Position(style.Absolute), style.Left(60), style.Top(30), style.Width(40), style.Height(40))).Children(func() {
						Box().Style(style.Width(40), style.Height(40), style.Background(red), style.Pose(turn))
					})
				})
			}, 200, 100)
			for range 2 {
				tt.Frame()
				img := tt.Image()
				if p := img.RGBAAt(80, 50); p.R != 255 || p.G > 10 {
					t.Errorf("%s, %s: at the center %v, want red", ln, tn, p)
				}
				if tn == "scale" {
					if p := img.RGBAAt(64, 34); p.G < 245 {
						t.Errorf("%s, %s: outside the square %v, want white", ln, tn, p)
					}
				}
			}
		}
	}
}

// TestOpacityGroupCache checks that a kept layer (Cache) fades as one too:
// its opacity goes on the bitmap, not into it.
func TestOpacityGroupCache(t *testing.T) {
	white, red := style.RGB(255, 255, 255), style.RGB(255, 0, 0)
	tt := NewTester(func() {
		Column().Style(style.Width(100), style.Height(80), style.Background(white)).Children(func() {
			Box().Style(style.Width(60), style.Height(40), style.Opacity(0.5)).Cache().Children(func() {
				Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(40), style.Height(40), style.Background(red))
				Box().Style(style.Position(style.Absolute), style.Left(20), style.Top(0), style.Width(40), style.Height(40), style.Background(red))
			})
		})
	}, 100, 80)
	for range 2 {
		img := tt.Image()
		nearPixel(t, img, 25, 20, [3]int{255, 127, 127})
		nearPixel(t, img, 5, 20, [3]int{255, 127, 127})
		tt.Frame()
	}
}

// TestOpacityGroupDraws checks a group whose Draw function paints over
// the element's background: it paints into the layer, and shows as one
// with the background, frame after frame as it asks for them.
func TestOpacityGroupDraws(t *testing.T) {
	white, red := style.RGB(255, 255, 255), style.RGB(255, 0, 0)
	tt := NewTester(func() {
		Column().Style(style.Width(100), style.Height(80), style.Background(white)).Children(func() {
			Box().Style(style.Width(60), style.Height(40), style.Background(red), style.Opacity(0.5)).Children(func() {
				Box().Style(style.Width(40), style.Height(40)).Draw(func(p *Painter, r Rect) {
					p.Fill(r, red, 0)
					p.AnimationFrame()
				})
			})
		})
	}, 100, 80)
	for range 3 {
		tt.Frame()
		if !layered(tt) {
			t.Fatal("a drawing over its background painted flat")
		}
		nearPixel(t, tt.Image(), 20, 20, [3]int{255, 127, 127})
		nearPixel(t, tt.Image(), 50, 20, [3]int{255, 127, 127})
	}
}

// TestOpacityGroupTurned checks a turned group: its layer is drawn turned,
// at its opacity as one.
func TestOpacityGroupTurned(t *testing.T) {
	white, red := style.RGB(255, 255, 255), style.RGB(255, 0, 0)
	tt := NewTester(func() {
		Column().Style(style.Width(200), style.Height(200), style.Background(white)).Children(func() {
			Box().Style(style.Position(style.Absolute), style.Left(50), style.Top(50), style.Width(100), style.Height(100),
				style.Rotate(45), style.Opacity(0.5)).Children(func() {
				Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(100), style.Height(100), style.Background(red))
				Box().Style(style.Position(style.Absolute), style.Left(25), style.Top(25), style.Width(50), style.Height(50), style.Background(red))
			})
		})
	}, 200, 200)
	img := tt.Image()
	nearPixel(t, img, 100, 100, [3]int{255, 127, 127})
	nearPixel(t, img, 100, 60, [3]int{255, 127, 127})
	nearPixel(t, img, 5, 5, [3]int{255, 255, 255})
}

// TestOpacityGroupFadedOut checks that a group painting into its layer
// shows nothing once faded out, as an Exit ends: drawn at an opacity of
// 0, which an op takes for 1, the copy of a popup closing, or a page
// fading away, came back whole at the end.
func TestOpacityGroupFadedOut(t *testing.T) {
	white, red := style.RGB(255, 255, 255), style.RGB(255, 0, 0)
	opacity := NewSignal[float32](0.5)
	tt := NewTester(func() {
		Column().Style(style.Width(100), style.Height(80), style.Background(white)).Children(func() {
			Box().Style(style.Dynamic(func() style.Attr { return style.Of(style.Width(60), style.Height(40), style.Opacity(opacity.Get())) })).Children(func() {
				Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(40), style.Height(40), style.Background(red))
				Box().Style(style.Position(style.Absolute), style.Left(20), style.Top(0), style.Width(40), style.Height(40), style.Background(red))
			})
		})
	}, 100, 80)
	tt.Frame()
	if !layered(tt) {
		t.Fatal("overlapping boxes painted flat")
	}
	opacity.Set(0)
	tt.Frame()
	nearPixel(t, tt.Image(), 25, 20, [3]int{255, 255, 255})
	nearPixel(t, tt.Image(), 5, 20, [3]int{255, 255, 255})
}

// TestOverlapping checks the bounds that tell a group to paint flat.
func TestOverlapping(t *testing.T) {
	s := &scene.Scene{}
	all := scene.Rect{W: 100, H: 100}
	fill := func(x float32) scene.Op { return scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: x, W: 10, H: 10}} }
	if over, flat := overlapping(s, []scene.Op{fill(0), fill(10), fill(20)}, all); over || flat {
		t.Error("boxes side by side overlap")
	}
	if over, _ := overlapping(s, []scene.Op{fill(0), {Kind: scene.OpPushClip, Rect: scene.Rect{W: 100, H: 100}}, fill(5), {Kind: scene.OpPopClip}}, all); !over {
		t.Error("boxes overlapping do not")
	}
	if _, flat := overlapping(s, []scene.Op{fill(0), {Kind: scene.OpHole, Rect: scene.Rect{X: 50, W: 10, H: 10}}}, all); !flat {
		t.Error("a web view's hole goes into a layer")
	}
	many := make([]scene.Op, groupOps+1)
	for i := range many {
		many[i] = fill(float32(i) * 10)
	}
	if over, _ := overlapping(s, many, scene.Rect{W: 1e4, H: 10}); !over {
		t.Errorf("more than %d ops are not taken as overlapping", groupOps)
	}
	// Out of the clips, as painting skips what is out of them, what
	// overlaps counts for nothing.
	clip := scene.Op{Kind: scene.OpPushClip, Rect: scene.Rect{W: 8, H: 10}}
	if over, _ := overlapping(s, []scene.Op{clip, fill(0), fill(9), {Kind: scene.OpPopClip}}, all); over {
		t.Error("boxes overlapping out of their clip overlap")
	}
	if over, _ := overlapping(s, []scene.Op{fill(0), fill(5)}, scene.Rect{W: 4, H: 10}); over {
		t.Error("boxes overlapping out of the clip overlap")
	}
}

// TestOpacityGroupFlatDropsDiscardedCanvas checks that when paintGroup falls
// back to painting flat (nothing overlapping, or a hole), the discarded layer
// canvas does not remain in Scene.Canvases.
func TestOpacityGroupFlatDropsDiscardedCanvas(t *testing.T) {
	white, red := style.RGB(255, 255, 255), style.RGB(255, 0, 0)
	t.Run("apart", func(t *testing.T) {
		tt := NewTester(func() {
			Box().Style(style.Width(100), style.Height(80), style.Background(white)).Children(func() {
				Box().Style(style.Width(100), style.Height(80), style.Opacity(0.5)).Children(func() {
					Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(40), style.Height(40), style.Background(red))
					Box().Style(style.Position(style.Absolute), style.Left(50), style.Top(0), style.Width(40), style.Height(40), style.Background(red))
				})
			})
		}, 100, 80)
		if got := len(tt.scene().Canvases); got != 0 {
			t.Fatalf("first frame left %d discarded canvas(es) in Scene.Canvases", got)
		}
		nearPixel(t, tt.Image(), 20, 20, [3]int{255, 127, 127})
		nearPixel(t, tt.Image(), 70, 20, [3]int{255, 127, 127})
	})
	t.Run("hole", func(t *testing.T) {
		tt := NewTester(func() {
			Box().Style(style.Width(100), style.Height(80), style.Background(white)).Children(func() {
				Box().Style(style.Width(100), style.Height(80), style.Opacity(0.5)).Children(func() {
					Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(40), style.Height(40), style.Background(red))
					Box().Style(style.Position(style.Absolute), style.Left(10), style.Top(0), style.Width(40), style.Height(40)).Draw(func(p *Painter, r Rect) {
						p.add(scene.Op{Kind: scene.OpHole, Rect: scene.Rect{X: r.X * p.scale, Y: r.Y * p.scale, W: r.W * p.scale, H: r.H * p.scale}})
					})
				})
			})
		}, 100, 80)
		if got := len(tt.scene().Canvases); got != 0 {
			t.Fatalf("hole fallback left %d discarded canvas(es) in Scene.Canvases", got)
		}
		nearPixel(t, tt.Image(), 5, 20, [3]int{255, 127, 127})
	})
}

// TestOpacityGroupFlatDropsScaledChildCanvas checks that when a scaled, faded
// group falls back to flat, both the discarded group layer and any child
// ui.Canvas drawn only during the speculative layer pass are removed from
// Scene.Canvases.
func TestOpacityGroupFlatDropsScaledChildCanvas(t *testing.T) {
	white, red := style.RGB(255, 255, 255), style.RGB(255, 0, 0)
	var cur *Canvas
	var curScale float32
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(80), style.Background(white)).Children(func() {
			Box().Style(style.Position(style.Absolute), style.Left(10), style.Top(10), style.Width(40), style.Height(40),
				style.Scale(1.5), style.Opacity(0.5)).Children(func() {
				Box().Style(style.Width(40), style.Height(40)).Draw(func(p *Painter, r Rect) {
					if cur == nil || curScale != p.scale {
						curScale = p.scale
						cur = NewCanvas(int(r.W*p.scale), int(r.H*p.scale))
						cur.Draw(p, func(cp *Painter) {
							cp.Fill(Rect{W: r.W * p.scale, H: r.H * p.scale}, red, 0)
						})
					}
					p.Image(cur.Bitmap(), r, FillBox)
				})
			})
		})
	}, 100, 80)
	if cur == nil {
		t.Fatal("child canvas was never drawn")
	}
	cs := tt.scene().Canvases
	if len(cs) != 1 || cs[0] != cur.img {
		t.Fatalf("Scene.Canvases has %d entries (want only the flat child canvas %p): %v", len(cs), cur.img, cs)
	}
	nearPixel(t, tt.Image(), 30, 30, [3]int{255, 127, 127})
}

// TestOpacityGroupCheckKeepsLayerAndDropsFlatCanvases checks that when
// checkGroup switches a flat group to its layer in the same frame, the new
// group layer stays in Scene.Canvases while canvases created only during the
// discarded flat pass are removed.
func TestOpacityGroupCheckKeepsLayerAndDropsFlatCanvases(t *testing.T) {
	white, red := style.RGB(255, 255, 255), style.RGB(255, 0, 0)
	x := NewSignal[float32](50)
	var flatOnly, layerChild *Canvas
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(80), style.Background(white)).Children(func() {
			Box().Style(style.Width(100), style.Height(80), style.Opacity(0.5)).Children(func() {
				Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(40), style.Height(40), style.Background(red))
				Box().Style(style.Dynamic(func() style.Attr {
					return style.Of(style.Position(style.Absolute), style.Left(x.Get()), style.Top(0), style.Width(40), style.Height(40))
				})).Draw(func(p *Painter, r Rect) {
					// Allocate a fresh canvas on each paint so the flat pass
					// and checkGroup's layer pass produce distinct canvases.
					cv := NewCanvas(40, 40)
					cv.Draw(p, func(cp *Painter) {
						cp.Fill(Rect{W: 40, H: 40}, red, 0)
					})
					if p.s == p.e.painter.s {
						flatOnly = cv
					} else {
						layerChild = cv
					}
					p.Image(cv.Bitmap(), r, FillBox)
				})
			})
		})
	}, 100, 80)
	tt.Frame() // settle flat (st.apart = true)
	s0 := tt.scene()
	for i := range s0.Ops {
		if op := &s0.Ops[i]; op.Kind == scene.OpImage {
			if img := s0.ImageOf(op); img != nil && img.Scene != nil && img != flatOnly.img {
				t.Fatal("non-overlapping boxes painted into a group layer")
			}
		}
	}
	flatOnly, layerChild = nil, nil
	x.Set(20) // now overlaps -> checkGroup upgrades to a layer
	tt.Frame()
	if flatOnly == nil || layerChild == nil {
		t.Fatalf("expected both flat pass (%v) and checkGroup layer pass (%v) to run", flatOnly != nil, layerChild != nil)
	}
	var layerImg *scene.Image
	s1 := tt.scene()
	for i := range s1.Ops {
		if op := &s1.Ops[i]; op.Kind == scene.OpImage {
			if img := s1.ImageOf(op); img != nil && img.Scene != nil && img != flatOnly.img && img != layerChild.img {
				layerImg = img
			}
		}
	}
	if layerImg == nil {
		t.Fatal("group layer op missing from Scene.Ops")
	}
	var hasLayer, hasLayerChild bool
	for _, c := range tt.scene().Canvases {
		if c == layerImg {
			hasLayer = true
		}
		if c == layerChild.img {
			hasLayerChild = true
		}
		if c == flatOnly.img {
			t.Fatal("discarded flat-pass canvas remained in Scene.Canvases")
		}
	}
	if !hasLayer || !hasLayerChild {
		t.Fatalf("checkGroup dropped needed canvases from Scene.Canvases (hasLayer=%v, hasLayerChild=%v)", hasLayer, hasLayerChild)
	}
	nearPixel(t, tt.Image(), 25, 20, [3]int{255, 127, 127})
	nearPixel(t, tt.Image(), 5, 20, [3]int{255, 127, 127})
	nearPixel(t, tt.Image(), 55, 20, [3]int{255, 127, 127})
}

// TestOpacityGroupNestedAndSharedCanvas checks that taking back discarded group
// canvases keeps pre-existing sibling canvases, still renders guarded child
// canvases shown in the flat pass, and handles nested groups without leaking
// discarded layer canvases.
func TestOpacityGroupNestedAndSharedCanvas(t *testing.T) {
	white, red, blue := style.RGB(255, 255, 255), style.RGB(255, 0, 0), style.RGB(0, 0, 255)
	t.Run("shared-and-guarded", func(t *testing.T) {
		shared := NewCanvas(20, 20)
		guarded := NewCanvas(20, 20)
		guardedDrawn := false
		tt := NewTester(func() {
			Box().Style(style.Width(100), style.Height(80), style.Background(white)).Children(func() {
				Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(20), style.Height(20)).Draw(func(p *Painter, r Rect) {
					shared.Draw(p, func(cp *Painter) {
						cp.Fill(Rect{W: 20, H: 20}, blue, 0)
					})
					p.Image(shared.Bitmap(), r, FillBox)
				})
				Box().Style(style.Position(style.Absolute), style.Left(30), style.Top(0), style.Width(60), style.Height(40), style.Opacity(0.5)).Children(func() {
					Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(20), style.Height(20)).Draw(func(p *Painter, r Rect) {
						if !guardedDrawn {
							guardedDrawn = true
							guarded.Draw(p, func(cp *Painter) {
								cp.Fill(Rect{W: 20, H: 20}, red, 0)
							})
						}
						p.Image(guarded.Bitmap(), r, FillBox)
					})
					Box().Style(style.Position(style.Absolute), style.Left(30), style.Top(0), style.Width(20), style.Height(20), style.Background(red))
				})
			})
		}, 100, 80)
		cs := tt.scene().Canvases
		if len(cs) != 1 || cs[0] != shared.img {
			t.Fatalf("Scene.Canvases = %v, want only pre-existing sibling canvas %p", cs, shared.img)
		}
		img := tt.Image()
		nearPixel(t, img, 10, 10, [3]int{0, 0, 255})
		nearPixel(t, img, 40, 10, [3]int{255, 127, 127})
		nearPixel(t, img, 70, 10, [3]int{255, 127, 127})
	})

	t.Run("outer-flat-inner-layered", func(t *testing.T) {
		tt := NewTester(func() {
			Box().Style(style.Width(100), style.Height(80), style.Background(white)).Children(func() {
				Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(100), style.Height(80), style.Opacity(0.5)).Children(func() {
					Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(60), style.Height(40), style.Opacity(0.5)).Children(func() {
						Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(40), style.Height(40), style.Background(red))
						Box().Style(style.Position(style.Absolute), style.Left(20), style.Top(0), style.Width(40), style.Height(40), style.Background(red))
					})
				})
			})
		}, 100, 80)
		var shownLayer *scene.Image
		sc := tt.scene()
		for i := range sc.Ops {
			if op := &sc.Ops[i]; op.Kind == scene.OpImage {
				if img := sc.ImageOf(op); img != nil && img.Scene != nil {
					shownLayer = img
				}
			}
		}
		if shownLayer == nil {
			t.Fatal("inner overlapping group did not paint into a layer")
		}
		for _, c := range tt.scene().Canvases {
			if c != shownLayer {
				t.Fatalf("discarded outer group canvas %p remained in Scene.Canvases (shown=%p)", c, shownLayer)
			}
		}
		// Combined opacity is 0.5 * 0.5 = 0.25 over white -> (255, 191, 191).
		nearPixel(t, tt.Image(), 30, 20, [3]int{255, 191, 191})
	})

	t.Run("outer-layered-inner-flat", func(t *testing.T) {
		var innerCV *Canvas
		var innerScale float32
		tt := NewTester(func() {
			Box().Style(style.Width(100), style.Height(80), style.Background(white)).Children(func() {
				Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(100), style.Height(80), style.Opacity(0.5)).Children(func() {
					Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(60), style.Height(40), style.Background(blue))
					Box().Style(style.Position(style.Absolute), style.Left(20), style.Top(0), style.Width(60), style.Height(40), style.Scale(1.5), style.Opacity(0.5)).Children(func() {
						Box().Style(style.Width(20), style.Height(20)).Draw(func(p *Painter, r Rect) {
							if innerCV == nil || innerScale != p.scale {
								innerScale = p.scale
								innerCV = NewCanvas(int(r.W*p.scale), int(r.H*p.scale))
								innerCV.Draw(p, func(cp *Painter) {
									cp.Fill(Rect{W: r.W * p.scale, H: r.H * p.scale}, red, 0)
								})
							}
							p.Image(innerCV.Bitmap(), r, FillBox)
						})
					})
				})
			})
		}, 100, 80)
		var outerLayer *scene.Image
		sc := tt.scene()
		for i := range sc.Ops {
			if op := &sc.Ops[i]; op.Kind == scene.OpImage {
				if img := sc.ImageOf(op); img != nil && img.Scene != nil {
					outerLayer = img
				}
			}
		}
		if outerLayer == nil {
			t.Fatal("outer overlapping group did not paint into a layer")
		}
		if len(outerLayer.Scene.Canvases) != 0 {
			t.Fatalf("discarded inner group canvas remained in outer layer Scene.Canvases: %d", len(outerLayer.Scene.Canvases))
		}
		for _, c := range tt.scene().Canvases {
			if c != outerLayer && c != innerCV.img {
				t.Fatalf("unexpected discarded canvas %p in root Scene.Canvases", c)
			}
		}
	})
}

// The layers of an element that leaves while it shows in them, as a page
// fading out or one kept in a Cache, are transient: renderers free their
// textures once frames stop showing them, not once they are collected.
func TestLeavingElementLetsGoOfLayers(t *testing.T) {
	red, white := style.RGB(255, 0, 0), style.RGB(255, 255, 255)
	for _, kind := range []string{"group", "cache"} {
		t.Run(kind, func(t *testing.T) {
			open := NewSignal(true)
			tt := NewTester(func() {
				Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(white)).Children(func() {
					Show(open.Get, func() {
						b := Box().Style(style.Width(80), style.Height(40), style.Background(red)).Children(func() {
							Box().Style(style.Width(20), style.Height(20), style.Background(white))
						})
						if kind == "group" {
							b.Style(style.Opacity(0.5))
						} else {
							b.Cache()
						}
					})
				})
			}, 100, 100)
			var layer *scene.Image
			sc := tt.scene()
			for i := range sc.Ops {
				if op := &sc.Ops[i]; op.Kind == scene.OpImage {
					if img := sc.ImageOf(op); img != nil && img.Scene != nil {
						layer = img
					}
				}
			}
			if layer == nil {
				t.Fatal("the element painted no layer")
			}
			if layer.Transient {
				t.Fatal("the layer of an element showing is transient")
			}
			open.Set(false)
			tt.Frame()
			if !layer.Transient {
				t.Error("the layer of an element that left is not transient")
			}
		})
	}
}

// A page that fades out as it leaves keeps its layer while it fades, and
// lets go of it once it has left.
func TestExitFadeLetsGoOfLayerOnceItLeft(t *testing.T) {
	red, white := style.RGB(255, 0, 0), style.RGB(255, 255, 255)
	open := NewSignal(true)
	linear := &Transition{Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}}
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(white)).Children(func() {
			Show(open.Get, func() {
				Box().Style(style.Width(80), style.Height(40), style.Background(red), Animate(linear), style.Exit(style.Opacity(0))).Children(func() {
					Box().Style(style.Width(20), style.Height(20), style.Background(white))
				})
			})
		})
	}, 100, 100)
	layer := func() *scene.Image {
		sc := tt.scene()
		for i := range sc.Ops {
			if op := &sc.Ops[i]; op.Kind == scene.OpImage {
				if img := sc.ImageOf(op); img != nil && img.Scene != nil {
					return img
				}
			}
		}
		return nil
	}
	open.Set(false)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	l := layer()
	if l == nil {
		t.Fatal("the page fading out paints no layer")
	}
	if l.Transient {
		t.Fatal("the layer of a page still fading out is transient")
	}
	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	if layer() != nil {
		t.Fatal("the page still paints its layer after its fade")
	}
	if !l.Transient {
		t.Error("the layer of a page that faded out and left is not transient")
	}
}

// A pane can switch contents while its parent is completely transparent.
// The first frame of the next fade must already contain the replacement.
func TestOpacityGroupUpdatesWhileTransparent(t *testing.T) {
	for _, kind := range []string{"group", "cache", "blur"} {
		t.Run(kind, func(t *testing.T) {
			opacity := NewSignal[float32](.5)
			swap := NewSignal(false)
			white, red, blue := style.RGB(255, 255, 255), style.RGB(255, 0, 0), style.RGB(0, 0, 255)
			tt := NewTester(func() {
				Box().Style(style.Width(80), style.Height(50), style.Background(white)).Children(func() {
					group := Box().Style(style.Width(60), style.Height(40), style.Background(red), LiveOpacity(opacity))
					switch kind {
					case "cache":
						group.Cache()
					case "blur":
						group.Blur(1.0)
					}
					group.Children(func() {
						Box().Style(style.Width(40), style.Height(30), style.Background(red)).Hidden(swap.Get)
						Box().Style(style.Width(40), style.Height(30), style.Background(blue)).Hidden(func() bool { return !swap.Get() })
					})
				})
			}, 80, 50)
			defer tt.Close()
			nearPixel(t, tt.Image(), 15, 15, [3]int{255, 127, 127})
			if !layered(tt) {
				t.Fatal("overlapping children should paint as a layer")
			}
			opacity.Set(0)
			tt.Frame()
			swap.Set(true)
			tt.Frame()
			nearPixel(t, tt.Image(), 15, 15, [3]int{255, 255, 255})
			opacity.Set(.5)
			tt.Frame()
			nearPixel(t, tt.Image(), 15, 15, [3]int{127, 127, 255})
			before := tt.Stats().Layers
			opacity.Set(.75)
			tt.Frame()
			if tt.Stats().Layers != before {
				t.Error("the same contents were redrawn just to change opacity")
			}
		})
	}
}

// A page swapped deep inside a faded pane while it is at opacity 0
// (#4180): fading back in, to a group's half opacity or to a Cache's
// full one, shows the new page, as do later changes. A Cache under a
// parent faded out does the same.
func TestFadedLayerShowsChangesMadeAtOpacityZero(t *testing.T) {
	white := style.Background(style.RGB(255, 255, 255))
	full := []style.Attr{style.Width(60), style.Height(40)}
	colors := []style.Color{style.RGB(255, 0, 0), style.RGB(0, 255, 0), style.RGB(0, 0, 255)}
	for _, kind := range []string{"group", "cache", "cache inside"} {
		for _, to := range []float32{.5, 1} {
			t.Run(fmt.Sprint(kind, " to ", to), func(t *testing.T) {
				opacity := NewSignal[float32](.5)
				page := NewSignal(0)
				var leaf Element
				tt := NewTester(func() {
					pane := Box().Style(append(full, white, LiveOpacity(opacity))...)
					content := func() {
						Box().Style(full...).Children(func() {
							DynamicOn(page.Get, func(i int) {
								Box().Style(full...).Children(func() {
									leaf = Box().Style(append(full, style.Background(colors[i]))...)
								})
							})
						})
					}
					switch kind {
					case "cache":
						pane.Cache().Children(content)
					case "cache inside":
						pane.Children(func() { Box().Style(append(full, white)...).Cache().Children(content) })
					default:
						pane.Children(content)
					}
				}, 60, 40)
				defer tt.Close()
				// Its main color, at whatever opacity it shows.
				shows := func(want int) {
					t.Helper()
					p := tt.Image().RGBAAt(30, 20)
					c := [3]int{255 - int(p.R), 255 - int(p.G), 255 - int(p.B)}
					for i := range c {
						if i != want && c[i] <= c[want] {
							t.Fatalf("pixel %v, want mostly %s", p, [...]string{"red", "green", "blue"}[want])
						}
					}
				}
				shows(0)
				opacity.Set(0)
				tt.Frame()
				page.Set(1)
				tt.Frame()
				tt.Frame()
				page.Set(2)
				tt.Frame()
				opacity.Set(to)
				tt.Frame()
				shows(2)
				leaf.Style(style.Background(colors[1]))
				tt.Frame()
				shows(1)
				opacity.Set(1)
				page.Set(0)
				tt.Frame()
				shows(0)
			})
		}
	}
}

// A row changes in the same frame that scrolling takes it out of view.
// Coming back at the same pixel offset must not bring back the old layer.
func TestLayerChangesWhileScrollingOut(t *testing.T) {
	for _, tc := range []struct {
		name          string
		attr          style.Attr
		before, after [3]int
	}{
		{"group", style.Opacity(.5), [3]int{255, 127, 127}, [3]int{127, 127, 255}},
		{"blur", style.Blur(1), [3]int{255, 0, 0}, [3]int{0, 0, 255}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var child Element
			red := style.Background(style.RGB(255, 0, 0))
			tt := NewTester(func() {
				ScrollView().Style(style.Background(style.RGB(255, 255, 255))).Children(func() {
					For(ints(40), self, func(i int) {
						row := Box().Style(style.Width(80), style.Height(40))
						if i == 0 {
							row.Style(red, tc.attr).Children(func() {
								child = Box().Style(style.Width(40), style.Height(30), red)
							})
						}
					})
				})
			}, 80, 100)
			defer tt.Close()
			nearPixel(t, tt.Image(), 15, 15, tc.before)
			child.Style(style.Background(style.RGB(0, 0, 255)))
			tt.Scroll(Point{30, 50}, 0, 120)
			nearPixel(t, tt.Image(), 15, 15, [3]int{255, 255, 255})
			tt.Scroll(Point{30, 50}, 0, -120)
			nearPixel(t, tt.Image(), 15, 15, tc.after)
		})
	}
}
