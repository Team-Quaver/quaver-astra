package raster

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

// Pixelated sampling lands on a pixel's center, but within one pixel of the
// frame from its edge, where it blends with the next across that pixel.
func TestPixelated(t *testing.T) {
	for _, scale := range []float32{2, 2.5, 3, 4.75} {
		d := 1 / scale
		blended := 0
		for x := range 40 {
			u := (float32(x) + 0.5) * d // the image's coordinate of pixel x
			p := pixelated(u, d)
			// Within rounding of a pixel's center.
			frac := p - 0.5 - float32(math.Round(float64(p-0.5)))
			if math.Abs(float64(frac)) < 1e-4 {
				// The center of the pixel under u.
				if c := float32(math.Floor(float64(u))) + 0.5; math.Abs(float64(p-c)) > 1e-4 {
					t.Errorf("scale %v, pixel %d: %v, want %v", scale, x, p, c)
				}
				continue
			}
			blended++
			// Blending: u is within half a frame pixel of an edge.
			edge := float32(math.Round(float64(u)))
			if math.Abs(float64(u-edge)) > float64(d)/2+1e-4 {
				t.Errorf("scale %v, pixel %d blends %v away from an edge", scale, x, u-edge)
			}
		}
		// Whole scales put no pixel of the frame across an edge.
		if whole := scale == float32(math.Trunc(float64(scale))); whole != (blended == 0) {
			t.Errorf("scale %v blends %d pixels", scale, blended)
		}
	}
	// Shown smaller, it is bilinear.
	if p := pixelated(3.3, 2); p != 3.3 {
		t.Errorf("at half the size: %v", p)
	}
}

func TestPixelatedByteNormalization(t *testing.T) {
	for i := range 256 {
		if a, b := math.Float32bits(unitByte(byte(i))), math.Float32bits(float32(i)/255); a != b {
			t.Fatalf("byte %d: bits %08x, want %08x", i, a, b)
		}
	}
}

func TestPixelatedRGBAEqualsBilinear(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 78))
	img := imagePixelsFixture(41, 29)
	srcs := []scene.Rect{
		{W: 41, H: 29},
		{X: 1.25, Y: 3.625, W: 15.5, H: 18.1},
		unflipped(scene.Rect{X: 28, Y: 22, W: -22, H: -19}),
		{X: -13.7, Y: 2, W: 42, H: 48},
		{X: 500, Y: 900, W: 6, H: 3},
	}
	hits := 0
	for i := range 160000 {
		u, v := float32(rng.IntN(143)-49)+0.5, float32(rng.IntN(99)-32)+0.5
		if i%3 == 1 {
			u = math.Nextafter32(u, float32(math.Inf(1)))
		}
		if i%3 == 2 {
			v += 0.125
		}
		src := srcs[i%len(srcs)]
		if imageCenterTexel(img, u, v, src) != nil {
			hits++
		}
		a, b := samplePixelatedRGBA(img, u, v, src), sample(img, u, v, src)
		for j := range a {
			if math.Float32bits(a[j]) != math.Float32bits(b[j]) {
				t.Fatalf("sample %d: got %v want %v", i, a, b)
			}
		}
	}
	if hits < 1600 {
		t.Fatalf("only %d exact centers used fast path", hits)
	}
}

func TestPixelatedCenterRetainsFallbackRules(t *testing.T) {
	img := imagePixelsFixture(4, 4)
	src := scene.Rect{X: 1.5, Y: 1.5, W: 2, H: 2}
	if imageCenterTexel(img, 2.5, 2.5, src) == nil {
		t.Fatal("eligible center missed")
	}
	for _, p := range [][2]float32{
		{1.5, 2.5},
		{2.25, 2.5},
		{2.5, math.Nextafter32(2.5, float32(math.Inf(1)))},
		{2.5, float32(math.NaN())},
	} {
		if imageCenterTexel(img, p[0], p[1], src) != nil {
			t.Fatalf("unexpected fast path at %v", p)
		}
	}
	img.Pix = img.Pix[:len(img.Pix)-1]
	if imageCenterTexel(img, 2.5, 2.5, src) != nil {
		t.Fatal("short buffer took exact center path")
	}
}

func TestPixelatedCenterOpKeepsTintAndGrayscale(t *testing.T) {
	img := imagePixelsFixture(4, 4)
	src := scene.Rect{W: 4, H: 4}
	tint := scene.Color{R: 115, G: 171, B: 244, A: 167}
	op := scene.Op{Image: img, Src: src, Pixelated: true, Grayscale: true, Color: tint}
	u, v := float32(2.5), float32(1.5)
	if imageCenterTexel(img, u, v, src) == nil {
		t.Fatal("color fixture missed center")
	}
	c := sample(img, u, v, src)
	l := 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
	a := float32(tint.A) / 255
	want := [4]float32{l * (float32(tint.R) / 255 * a), l * (float32(tint.G) / 255 * a), l * (float32(tint.B) / 255 * a), c[3] * a}
	if got := sampleOp(&op, u, v, 1, 1); got != want {
		t.Fatalf("got %v want %v", got, want)
	}
}
