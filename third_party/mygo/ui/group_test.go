package ui

import (
	"image"
	"testing"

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
	for _, op := range tt.scene().Ops {
		if op.Kind == scene.OpImage && op.Image != nil && op.Image.Scene != nil {
			return true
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
	faded.Set(false)
	tt.Frame()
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
