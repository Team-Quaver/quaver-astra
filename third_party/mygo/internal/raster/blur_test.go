package raster

import (
	"bytes"
	"image"
	"math"
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

func TestZeroRadiusImageBlur(t *testing.T) {
	t.Parallel()
	pix := make([]byte, 4*16*8)
	for i := range pix {
		pix[i] = byte(i)
	}
	img := scene.NewImageRGBA(16, 8, pix)
	full := scene.Rect{W: 16, H: 8}
	op := scene.Op{Kind: scene.OpImage, ImageIdx: 1, Rect: scene.Rect{W: 71, H: 83}, Src: full, Blur: .1}
	s := &scene.Scene{Width: 71, Height: 83, Images: []*scene.Image{img}, Ops: []scene.Op{op}}
	area := image.Rect(0, 0, s.Width, s.Height)
	var d drawer
	if got := d.blurImages(s, area, []image.Rectangle{area}); got != nil || len(d.blurCache) != 0 {
		t.Error("made a texture for the whole image")
	}
	// A flipped fractional crop still samples in the cropped texture's
	// coordinates. Shifting them back can change bilinear interpolation.
	src := scene.Rect{X: 12.375, Y: 1.125, W: -9, H: 5}
	box := scene.ImageArea(src, img.W, img.H)
	var crop []byte
	for y := box.Min.Y; y < box.Max.Y; y++ {
		crop = append(crop, pix[4*(y*img.W+box.Min.X):4*(y*img.W+box.Max.X)]...)
	}
	for _, r := range []scene.Rect{full, src} {
		s.Images = []*scene.Image{img}
		s.Ops[0] = op
		s.Ops[0].Src = r
		got, want := NewImage(s.Width, s.Height), NewImage(s.Width, s.Height)
		Render(got, s)
		s.Ops[0].Blur = 0
		if r == src {
			s.SetOpImage(&s.Ops[0], scene.NewImageRGBA(box.Dx(), box.Dy(), crop))
			s.Ops[0].Src = scene.ImageBlur(box, op.Blur).ImageSrc(src)
		}
		Render(want, s)
		if !bytes.Equal(got.Pix, want.Pix) {
			t.Errorf("zero-radius blur changed pixels for %+v", r)
		}
	}
	if b := blurImage(img, src, op.Blur); b == nil || !bytes.Equal(b.img.Pix, crop) {
		t.Error("did not preserve the cropped texels")
	}
	if blurImage(img, full, 1) == nil || blurImage(img, scene.Rect{X: 20, W: 2, H: 2}, op.Blur).img.W != 0 {
		t.Error("skipped a nonzero kernel or sampled an empty crop")
	}
}

// A drawer's blurred images are kept between scenes that blur the same
// image the same way, and made anew when its pixels change version or
// the blur does: a repaint that only overlaps the image again does not
// blur it again.
func TestBlurImagesCaches(t *testing.T) {
	pix := make([]byte, 4*16*16)
	for i := range pix {
		pix[i] = byte(i)
	}
	img := scene.NewImageRGBA(16, 16, pix)
	op := scene.Op{Kind: scene.OpImage, Rect: scene.Rect{W: 16, H: 16}, Src: scene.Rect{W: 16, H: 16}, ImageIdx: 1, Blur: 2}
	s := &scene.Scene{Width: 16, Height: 16, Images: []*scene.Image{img}, Ops: []scene.Op{op}}
	area := image.Rect(0, 0, 16, 16)
	bounds := []image.Rectangle{area}
	d := &drawer{}

	first := d.blurImages(s, area, bounds)
	if first[0] == nil {
		t.Fatal("no blurred image")
	}
	second := d.blurImages(s, area, bounds)
	if second[0] != first[0] {
		t.Error("the same blur was computed again instead of kept")
	}

	img.Pix[0] = 255
	img.Changed()
	third := d.blurImages(s, area, bounds)
	if third[0] == first[0] {
		t.Error("a changed image kept its old blur")
	}

	s.Ops[0].Blur = 4
	fourth := d.blurImages(s, area, bounds)
	if fourth[0] == third[0] {
		t.Error("a different blur kept the old blur")
	}

	// A different source rectangle is a different blur.
	s.Ops[0].Blur = 2
	s.Ops[0].Src = scene.Rect{W: 8, H: 8}
	fifth := d.blurImages(s, area, bounds)
	if fifth[0] == first[0] {
		t.Error("a different source rect kept the old blur")
	}

	// A scene that no longer blurs the image lets its entry go.
	s.Ops[0].Blur = 0
	d.blurImages(s, area, bounds)
	s.Ops[0].Blur = 2
	s.Ops[0].Src = scene.Rect{W: 16, H: 16}
	sixth := d.blurImages(s, area, bounds)
	if sixth[0] == first[0] {
		t.Error("an evicted blur was kept")
	}

	// A NaN blur is no blur: a NaN key could never be found or evicted.
	s.Ops[0].Blur = float32(math.NaN())
	if got := d.blurImages(s, area, bounds); got != nil {
		t.Error("a NaN blur was not skipped")
	}

	// An image too short on pixels blurs to nothing, kept nowhere.
	short := scene.NewImageRGBA(16, 16, make([]byte, 4))
	s2 := &scene.Scene{Width: 16, Height: 16, Images: []*scene.Image{short}, Ops: []scene.Op{{Kind: scene.OpImage, Rect: scene.Rect{W: 16, H: 16}, Src: scene.Rect{W: 16, H: 16}, ImageIdx: 1, Blur: 2}}}
	a := d.blurImages(s2, area, bounds)
	b := d.blurImages(s2, area, bounds)
	if a[0] == nil || a[0].img.W != 0 {
		t.Fatalf("short pixels blurred to %+v", a[0])
	}
	if b[0] == a[0] {
		t.Error("an empty blur was kept")
	}
}
