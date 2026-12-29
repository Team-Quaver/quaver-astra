package ui

import (
	"bytes"
	"image"
	"runtime"
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

// Shrinking a decoded picture a few rows at a time makes the same pixels as
// converting all of it first.
func TestShrinkDecodedMatchesShrinkImage(t *testing.T) {
	photo := image.NewYCbCr(image.Rect(0, 0, 701, 403), image.YCbCrSubsampleRatio420)
	for i := range photo.Y {
		photo.Y[i] = byte(i * 7)
	}
	for i := range photo.Cb {
		photo.Cb[i], photo.Cr[i] = byte(i*3), byte(i*5)
	}
	clear := image.NewNRGBA(image.Rect(0, 0, 300, 512))
	for i := range clear.Pix {
		clear.Pix[i] = byte(i * 11)
	}
	images := map[string]image.Image{
		"photo": photo, "part of a photo": photo.SubImage(image.Rect(32, 16, 640, 390)),
		"see-through": clear, "RGBA": stripedImage(640, 480, 3, 1),
	}
	for name, img := range images {
		for _, side := range []int{0, 1, 97, 256, 511, 4000} {
			want, got := shrinkImage(scene.NewImage(img), side), shrinkDecoded(img, side)
			if want.W != got.W || want.H != got.H || !bytes.Equal(want.Pix, got.Pix) {
				t.Errorf("%s to %d: %dx%d, want %dx%d, or other pixels", name, side, got.W, got.H, want.W, want.H)
			}
		}
	}
}

// A large photo costs little more than its decoder makes to shrink.
func TestDecodeBitmapScaledNeverHoldsTheWholePicture(t *testing.T) {
	photo := image.NewYCbCr(image.Rect(0, 0, 3000, 2000), image.YCbCrSubsampleRatio420)
	var from, to runtime.MemStats
	runtime.ReadMemStats(&from)
	shrinkDecoded(photo, 500)
	runtime.ReadMemStats(&to)
	if took := to.TotalAlloc - from.TotalAlloc; took > 3000*2000*4/8 {
		t.Errorf("shrinking took %d KB, and the picture has %d", took>>10, 3000*2000*4>>10)
	}
}
