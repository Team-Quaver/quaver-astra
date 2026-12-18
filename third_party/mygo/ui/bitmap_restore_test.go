package ui

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"runtime"
	"testing"
	"weak"

	"github.com/egoist/mygo/style"
)

// stripesView shows bm at its size and 8 times smaller, from a level.
func stripesView(bm *Bitmap) func() {
	return func() {
		Row().Children(func() {
			Image(bm).Fit(FillBox).Style(style.Width(64), style.Height(64))
			Image(bm).Style(style.Width(100), style.Height(100))
		})
	}
}

// A bitmap NewBitmap made of an image the app decoded and lets go drops
// its pixels with ReleasePixelsWith, and keeps neither them nor the
// image: restore makes them again, which draw as before.
func TestReleasePixelsWithAnImageTheAppDecoded(t *testing.T) {
	bm := NewBitmap(stripedImage(512, 512, 4, 2)) // takes its pixels without a copy
	tt := NewTester(stripesView(bm), 200, 100)
	want := cloneImage(tt.Image())
	gone := weak.Make(&bm.img.Pix[0])
	restores := 0
	bm.ReleasePixelsWith(func() (image.Image, error) {
		restores++
		return stripedImage(512, 512, 4, 2), nil
	})
	if bm.img.Pix != nil {
		t.Error("the bitmap kept its pixels")
	}
	for range 3 {
		runtime.GC()
	}
	if gone.Value() != nil {
		t.Error("the pixels of the image it was made of are still in memory")
	}
	if got := tt.Image(); !bytes.Equal(want.Pix, got.Pix) {
		t.Fatal("a bitmap released with a restore draws other pixels")
	}
	if restores == 0 {
		t.Error("the CPU renderer drew without restoring the pixels")
	}
	bm.img.Uploaded()
	if bm.img.Pix != nil {
		t.Error("the pixels did not go again after the upload")
	}

	// Update gives it a picture of its own, which it keeps from then on.
	next := stripedImage(512, 512, 4, 3)
	bm.Update(next)
	n := restores
	tt.Frame()
	if restores != n {
		t.Error("an updated bitmap restored the old picture")
	}
	bm.ReleasePixelsWith(func() (image.Image, error) { return next, nil })
	if bm.img.Pix == nil || bm.img.Restore != nil {
		t.Error("an updated bitmap dropped its pixels")
	}
}

// A bitmap DecodeBitmapScaled made drops its pixels with
// ReleasePixelsWith, whose restore decodes the whole image again: the
// bitmap shrinks it to its size, to the same pixels.
func TestReleasePixelsWithAScaledDecode(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, stripedImage(1024, 600, 3, 1)); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	bm, err := DecodeBitmapScaled(data, 256)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := bm.Size(); w != 256 || h != 150 {
		t.Fatalf("scaled to %d×%d", w, h)
	}
	want := cloneImage(NewTester(stripesView(bm), 200, 100).Image())
	pix := append([]byte(nil), bm.img.Pix...)

	bm.ReleasePixelsWith(func() (image.Image, error) {
		return png.Decode(bytes.NewReader(data))
	})
	if bm.img.Pix != nil {
		t.Fatal("the bitmap kept its pixels")
	}
	if got := bm.img.Pixels(); !bytes.Equal(got, pix) {
		t.Error("the whole image decoded again does not shrink to the bitmap's pixels")
	}
	bm.img.Uploaded()
	if got := NewTester(stripesView(bm), 200, 100).Image(); !bytes.Equal(want.Pix, got.Pix) {
		t.Fatal("a released scaled bitmap draws other pixels")
	}
}

// A restore that fails, returns nothing, or returns an image of another
// shape or smaller gives no pixels for that time, and the next try asks
// again.
func TestReleasePixelsWithARestoreThatFails(t *testing.T) {
	for _, tc := range []struct {
		name string
		img  image.Image
		err  error
	}{
		{"error", nil, errors.New("gone")},
		{"no image", nil, nil},
		{"another shape", stripedImage(200, 100, 2, 0), nil},
		{"smaller", stripedImage(50, 50, 2, 0), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bm := NewBitmap(stripedImage(100, 100, 2, 0))
			tries := 0
			bm.ReleasePixelsWith(func() (image.Image, error) {
				tries++
				return tc.img, tc.err
			})
			if pix := bm.img.Pixels(); pix != nil {
				t.Errorf("%d bytes of pixels", len(pix))
			}
			bm.img.Pixels()
			if tries != 2 {
				t.Errorf("restore ran %d times for 2 tries", tries)
			}
		})
	}
	// Larger by the same shape to a pixel is shrunk to fit.
	bm := NewBitmap(stripedImage(100, 33, 2, 0))
	bm.ReleasePixelsWith(func() (image.Image, error) { return stripedImage(1000, 335, 20, 0), nil })
	if pix := bm.img.Pixels(); len(pix) != 4*100*33 {
		t.Errorf("%d bytes of pixels for 100×33", len(pix))
	}
}

// A canvas's bitmap keeps its pixels, which its scene draws, and a nil
// restore changes nothing.
func TestReleasePixelsWithLeavesWhatItCannot(t *testing.T) {
	cv := NewCanvas(8, 8)
	cv.Bitmap().ReleasePixelsWith(func() (image.Image, error) { return stripedImage(8, 8, 1, 0), nil })
	if cv.Bitmap().img.Restore != nil {
		t.Error("a canvas's bitmap dropped its pixels")
	}
	bm := NewBitmap(stripedImage(8, 8, 1, 0))
	bm.ReleasePixelsWith(nil)
	if bm.img.Pix == nil || bm.img.Restore != nil {
		t.Error("a nil restore dropped the pixels")
	}
}
