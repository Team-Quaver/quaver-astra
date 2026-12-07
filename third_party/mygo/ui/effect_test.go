package ui

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// layerSpy is an effect that draws nothing, and counts what it is asked
// to paint.
type layerSpy struct{ paints int }

func (s *layerSpy) EffectMargin() Point { return Point{X: 3, Y: 3} }

func (s *layerSpy) PaintEffect(p *Painter, box Rect, content *Bitmap, inset Point) { s.paints++ }

// The bitmap of an element's effect is drawn anew as it changes, so
// renderers may free its texture once frames stop drawing it; a Repaint
// of the effect alone paints it from the bitmap as it is.
func TestEffectLayerTransient(t *testing.T) {
	fx := &layerSpy{}
	var el Element
	tt := NewTester(func() {
		el = sized(50, 20, style.Background(gBlue)).Effect(fx)
	}, 100, 100)
	st := layerOf(tt, el)
	if st == nil || st.img == nil || !st.img.Transient {
		t.Fatalf("layer %+v, not transient", st)
	}
	before, paints := tt.Stats(), fx.paints
	el.Repaint()
	tt.Frame()
	if d := diff(tt.Stats(), before); d.Layers != 0 || fx.paints != paints+1 {
		t.Errorf("a Repaint rendered the layer %d times and painted the effect %d, want 0 and 1", d.Layers, fx.paints-paints)
	}
	el.Effect(nil)
	tt.Frame()
	if layerOf(tt, el) != nil {
		t.Error("the layer outlived its effect")
	}
}

// imageEffect draws its content as an image, through ImageRegion or
// Image, over the box and its margin.
type imageEffect struct{ region bool }

func (imageEffect) EffectMargin() Point { return Point{X: 3, Y: 3} }

func (fx imageEffect) PaintEffect(p *Painter, box Rect, content *Bitmap, inset Point) {
	s := p.Scale()
	w, h := content.Size()
	area := Rect{X: box.X - inset.X/s, Y: box.Y - inset.Y/s, W: float32(w) / s, H: float32(h) / s}
	if fx.region {
		p.ImageRegion(content, Rect{W: float32(w), H: float32(h)}, area, ImageOptions{})
	} else {
		p.Image(content, area, FillBox)
	}
}

// An effect drawing its content as an image draws the content where it
// lies.
func TestEffectDrawsItsPart(t *testing.T) {
	for _, region := range []bool{true, false} {
		img := NewTester(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(gWhite), style.Padding(10), style.Align(style.Start)).Children(func() {
				sized(70, 20, style.Background(gRed)).Effect(imageEffect{region})
			})
		}, 200, 100).Image()
		for _, x := range []int{12, 45, 77} { // the box spans 10 to 80
			if p := img.RGBAAt(x, 20); p.R != 255 || p.G > 10 {
				t.Errorf("region %v: at x %d %v, want red", region, x, p)
			}
		}
		if p := img.RGBAAt(85, 20); p.G < 245 {
			t.Errorf("region %v: beyond the box %v, want white", region, p)
		}
	}
}

// What an element with an effect paints beyond its box and the effect's
// margin is not drawn into its layer.
func TestEffectLayerClipsOverflow(t *testing.T) {
	img := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(gWhite), style.Padding(10), style.Align(style.Start)).Children(func() {
			sized(70, 20, style.Attr{}).Effect(imageEffect{true}).Children(func() {
				sized(60, 20, style.Of(style.Position(style.Absolute), style.Left(60), style.Background(gRed)))
			})
		})
	}, 300, 100).Image()
	if p := img.RGBAAt(81, 20); p.R != 255 || p.G > 10 { // the margin, from 80 to 83
		t.Errorf("in the margin %v, want red", p)
	}
	if p := img.RGBAAt(100, 20); p.G < 245 {
		t.Errorf("beyond the margin %v, want white", p)
	}
}

// bitmapSpy is an effect that draws nothing, and notes the bitmaps it
// draws from: their canvases, sizes and the part the content takes.
type bitmapSpy struct {
	ids   map[uint64]bool
	sizes [][2]int
	parts [][2]int
}

func (s *bitmapSpy) EffectMargin() Point { return Point{X: 3, Y: 3} }

func (s *bitmapSpy) PaintEffect(p *Painter, box Rect, content *Bitmap, inset Point) {
	s.ids[content.img.ID()] = true
	s.sizes = append(s.sizes, [2]int{content.img.W, content.img.H})
	w, h := content.Size()
	s.parts = append(s.parts, [2]int{w, h})
}

// TestEffectLayerKept moves an element with an effect across pixels, as
// an animation takes it, growing it a little: it keeps the canvas it
// renders into, its texture with it, rather than one a size, and the
// effect reads as much of it as the element and the margin take.
func TestEffectLayerKept(t *testing.T) {
	fx := &bitmapSpy{ids: map[uint64]bool{}}
	moved := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Width(400)).Children(func() {
			Show(moved.Get, func() { Box().Style(style.Height(37)) })
			Box().Style(style.Dynamic(func() style.Attr {
				w := float32(200)
				if moved.Get() {
					w = 230
				}
				return style.Of(style.Width(w), style.Height(30), style.Background(style.RGB(255, 0, 0)),
					Animate(&Transition{Position: true, Size: true, Animation: Animation{Duration: 400 * time.Millisecond, Ease: Linear}}))
			})).Effect(fx)
		})
	}, 400, 200)
	tt.Frame()
	moved.Set(true)
	for range 30 {
		tt.Advance(16 * time.Millisecond)
	}
	if len(fx.ids) != 1 {
		t.Errorf("%d canvases, want 1", len(fx.ids))
	}
	for i, s := range fx.sizes {
		if s[0]%effectLayerStep != 0 || s[1]%effectLayerStep != 0 {
			t.Fatalf("canvas of %v, not in steps of %d", s, effectLayerStep)
		}
		if p := fx.parts[i]; p[0] > s[0] || p[1] > s[1] || p[0] < 200+6 || p[1] < 30+6 {
			t.Fatalf("part of %v of a canvas of %v", p, s)
		}
	}
	if last := fx.parts[len(fx.parts)-1]; last != [2]int{230 + 6, 30 + 6} {
		t.Errorf("last part %v, want the box and its margin", last)
	}
}

// A bitmap showing a new picture (Bitmap.Update, a video's next frame)
// renders the layer of an Image with an effect showing it again: the
// effect draws the new picture, not the one its layer held.
func TestEffectShowsBitmapUpdates(t *testing.T) {
	fill := func(c color.RGBA) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 40, 20))
		draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
		return img
	}
	bmp := NewBitmap(fill(color.RGBA{255, 0, 0, 255}))
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(gWhite), style.Padding(10), style.Align(style.Start)).Children(func() {
			Image(bmp).Style(style.Width(40), style.Height(20)).Effect(imageEffect{true})
		})
	}, 100, 60)
	if p := tt.Image().RGBAAt(30, 20); p.R != 255 || p.B > 10 {
		t.Fatalf("before: %v, want red", p)
	}
	bmp.Update(fill(color.RGBA{0, 0, 255, 255}))
	tt.Frame()
	if p := tt.Image().RGBAAt(30, 20); p.B != 255 || p.R > 10 {
		t.Errorf("after Update: %v, want blue", p)
	}
}
