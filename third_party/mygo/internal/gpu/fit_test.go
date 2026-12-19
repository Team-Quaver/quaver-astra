package gpu

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

func TestTextureSize(t *testing.T) {
	for _, c := range []struct{ w, h, tw, th int }{
		{100, 50, 100, 50},
		{16384, 16384, 16384, 16384},
		{1392, 20214, 1128, 16384}, // #3343's page
		{20214, 1392, 16384, 1128},
		{1, 100000, 1, 16384},
		{32768, 32768, 16384, 16384},
	} {
		if tw, th := TextureSize(c.w, c.h, 16384); tw != c.tw || th != c.th {
			t.Errorf("TextureSize(%d, %d) = %d×%d, want %d×%d", c.w, c.h, tw, th, c.tw, c.th)
		}
	}
}

func TestScalePixels(t *testing.T) {
	// A 4×6 bitmap of 2×3 boxes, each of one color, scales down to a 2×2
	// bitmap of those colors.
	colors := [][4]byte{{255, 0, 0, 255}, {0, 128, 0, 128}, {0, 0, 40, 40}, {10, 20, 30, 40}}
	pix := make([]byte, 4*4*6)
	for y := range 6 {
		for x := range 4 {
			copy(pix[4*(y*4+x):], colors[(y/3)*2+x/2][:])
		}
	}
	want := make([]byte, 0, 16)
	for _, c := range colors {
		want = append(want, c[:]...)
	}
	if got := ScalePixels(pix, 4, 6, 2, 2); !bytes.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	// Boxes of uneven sizes average what each covers: 3 pixels of one
	// row into 2, rounding.
	got := ScalePixels([]byte{0, 0, 0, 0, 100, 100, 100, 100, 201, 201, 201, 201}, 3, 1, 2, 1)
	if want := []byte{0, 0, 0, 0, 151, 151, 151, 151}; !bytes.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestTexturePixels(t *testing.T) {
	img := scene.NewImageRGBA(2, 1, []byte{255, 0, 0, 255, 0, 0, 255, 255})
	if got := TexturePixels(img, 2, 1); &got[0] != &img.Pix[0] {
		t.Error("an image that fits is copied")
	}
	if got := TexturePixels(img, 1, 1); !bytes.Equal(got, []byte{128, 0, 128, 255}) {
		t.Errorf("got %v", got)
	}
	restored := scene.NewImageRGBA(2, 1, nil)
	if TexturePixels(restored, 1, 1) != nil {
		t.Error("an image without pixels gives some")
	}
}
