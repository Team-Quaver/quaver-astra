package ui

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
)

// A bitmap far smaller than its pixels shows as smooth, from a level of
// it, not a GPU's samples of some of its pixels.
func TestBitmapShowsSmallerSmoothly(t *testing.T) {
	// Stripes of 4 pixels, whose middles a GPU's samples, one in 8 pixels,
	// fall on: all white.
	bm := NewBitmap(stripedImage(512, 512, 4, 2))
	tt := NewTester(func() {
		Image(bm).Fit(FillBox).Style(style.Width(64), style.Height(64))
	}, 100, 100)
	// Every pixel shows as many black stripes as white: gray, not stripes
	// of its own.
	img := tt.Image()
	lo, hi := uint8(255), uint8(0)
	for y := 4; y < 60; y++ {
		for x := 4; x < 60; x++ {
			v := img.RGBAAt(x, y).R
			lo, hi = min(lo, v), max(hi, v)
		}
	}
	if lo < 100 || hi > 160 {
		t.Errorf("the stripes, 8 times smaller, range from %d to %d", lo, hi)
	}
	if len(bm.levels) != 3 {
		t.Errorf("%d levels made", len(bm.levels))
	}
	// At its size, it is itself.
	if got := bm.smaller(1); got != bm.img {
		t.Error("a level for the bitmap at its size")
	}
}

// A pixelated bitmap shows its pixels as squares where it is larger, and
// smooth where it is smaller.
func TestBitmapPixelated(t *testing.T) {
	// Stripes of one pixel, 8 times as large: a pixelated bitmap shows
	// stripes of 8 pixels, black or white, a smooth one ramps between.
	for _, pixelated := range []bool{false, true} {
		bm := NewBitmap(stripedImage(4, 4, 1, 0))
		if pixelated {
			bm.Pixelated()
		}
		tt := NewTester(func() {
			Image(bm).Fit(FillBox).Style(style.Width(32), style.Height(32))
		}, 40, 40)
		img := tt.Image()
		grays := 0
		for x := range 32 {
			if v := img.RGBAAt(x, 16).R; v > 10 && v < 245 {
				grays++
			}
		}
		if pixelated && grays != 0 {
			t.Errorf("a pixelated bitmap shows %d grays between its pixels", grays)
		}
		if !pixelated && grays < 8 {
			t.Errorf("a smooth bitmap shows %d grays between its pixels", grays)
		}
		if pixelated && (img.RGBAAt(4, 16).R != 0 || img.RGBAAt(12, 16).R != 255) {
			t.Errorf("pixels %d and %d", img.RGBAAt(4, 16).R, img.RGBAAt(12, 16).R)
		}
	}
	// Far smaller, it is as smooth as any bitmap.
	pix := NewBitmap(stripedImage(512, 512, 4, 2)).Pixelated()
	smooth := NewBitmap(stripedImage(512, 512, 4, 2))
	shot := func(bm *Bitmap) []byte {
		return NewTester(func() {
			Image(bm).Fit(FillBox).Style(style.Width(64), style.Height(64))
		}, 64, 64).Image().Pix
	}
	if !bytes.Equal(shot(pix), shot(smooth)) {
		t.Error("a pixelated bitmap far smaller draws other pixels than a smooth one")
	}
}

// ImageRegion draws a part of a bitmap far smaller than it is from a level
// of it, as smooth as Image.
func TestImageRegionSmaller(t *testing.T) {
	bm := NewBitmap(stripedImage(512, 512, 4, 2))
	tt := NewTester(func() {
		Box().Style(style.Width(64), style.Height(64)).Draw(func(p *Painter, r Rect) {
			p.ImageRegion(bm, Rect{W: 512, H: 512}, r)
		})
	}, 64, 64)
	img := tt.Image()
	lo, hi := uint8(255), uint8(0)
	for y := 4; y < 60; y++ {
		for x := 4; x < 60; x++ {
			v := img.RGBAAt(x, y).R
			lo, hi = min(lo, v), max(hi, v)
		}
	}
	if lo < 100 || hi > 160 {
		t.Errorf("the stripes, 8 times smaller, range from %d to %d", lo, hi)
	}
	if len(bm.levels) != 3 {
		t.Errorf("%d levels made", len(bm.levels))
	}
}

// The level a bitmap shows from is of its size, not of where it is: moving
// by parts of a pixel, as a list scrolls or a drawer slides, its edges
// round to a pixel more or less, which flickered between two levels.
func TestBitmapLevelStaysAsItMoves(t *testing.T) {
	// Stripes of 2 pixels, 4 times smaller: gray from the second level,
	// stripes from the first.
	draws := map[string]func(p *Painter, bm *Bitmap, r Rect){
		"Image":       func(p *Painter, bm *Bitmap, r Rect) { p.Image(bm, r, FillBox) },
		"ImageRegion": func(p *Painter, bm *Bitmap, r Rect) { p.ImageRegion(bm, Rect{}, r) },
	}
	for name, draw := range draws {
		for _, c := range []struct {
			scale, size float32
			px          int
		}{
			{1, 46.5, 186},
			{2.625, 88 / 2.625, 352}, // 88 pixels, a little more in float32
		} {
			for i := range 10 {
				var bm *Bitmap
				at := 10 + float32(i)/10
				tt := NewTester(func() {
					Box().Style(style.Width(100), style.Height(100)).Draw(func(p *Painter, _ Rect) {
						if bm != nil {
							draw(p, bm, Rect{X: at, Y: at, W: c.size, H: c.size})
						}
					})
				}, 100, 100)
				bm = NewBitmap(stripedImage(c.px, c.px, 2, 0))
				tt.SetScale(c.scale)
				if len(bm.levels) != 2 {
					t.Errorf("%s: %d pixels shown %v wide at %v, at scale %v, from level %d, want 2", name, c.px, c.size, at, c.scale, len(bm.levels))
				}
			}
		}
	}
}

func TestHalve(t *testing.T) {
	// 3×3 of values 0, 40, 80 by column: an odd column counts twice.
	img := image.NewRGBA(image.Rect(0, 0, 3, 3))
	for y := range 3 {
		for x := range 3 {
			img.Set(x, y, color.RGBA{uint8(40 * x), 0, 0, 255})
		}
	}
	h := halve(NewBitmap(img).img)
	if h.W != 2 || h.H != 2 {
		t.Fatalf("%d×%d", h.W, h.H)
	}
	if r0, r1 := h.Pix[0], h.Pix[4]; r0 != 20 || r1 != 80 {
		t.Errorf("columns %d and %d", r0, r1)
	}
}

// A released bitmap makes again the level a smaller drawing needs from
// its source, while the picture's pixels stay dropped.
func TestReleasedBitmapDrawsSmallerFromRebuiltLevels(t *testing.T) {
	bm := decodedStripes(t, 512, 512, 4, 2)
	tt := NewTester(func() {
		Image(bm).Fit(FillBox).Style(style.Width(64), style.Height(64))
	}, 100, 100)
	if len(bm.levels) != 3 {
		t.Fatalf("%d levels made before releasing", len(bm.levels))
	}
	want := cloneImage(tt.Image())
	bm.ReleasePixels()
	for _, lvl := range bm.levels {
		if lvl.Pix != nil {
			t.Fatal("a level kept its pixels")
		}
	}
	// The CPU renderer draws the level again, from its pixels made again.
	tt.Frame()
	if got := tt.Image(); !bytes.Equal(want.Pix, got.Pix) {
		t.Fatal("a released bitmap draws other pixels smaller")
	}
	if bm.img.Pix != nil {
		t.Error("the picture's pixels came back with the level")
	}
	if len(bm.levels) != 3 {
		t.Errorf("%d levels after releasing", len(bm.levels))
	}
}

// Update redoes the levels of the picture in place, from the new one, as
// they show; a picture of another size makes them anew.
func TestBitmapUpdateRedoesLevels(t *testing.T) {
	solid := func(w, h int, c color.RGBA) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
		}
		return img
	}
	red, blue := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}
	bm := NewBitmap(solid(64, 64, red))
	tt := NewTester(func() {
		Image(bm).Fit(FillBox).Style(style.Width(16), style.Height(16))
	}, 40, 40)
	if got := tt.Image().RGBAAt(8, 8); got != red {
		t.Fatalf("before: %v", got)
	}
	level := bm.smaller(4) // a level, which the new picture redoes
	img, ver, levelVer := bm.img, bm.img.Version(), level.Version()
	next := solid(64, 64, blue)
	bm.Update(next)
	// The same size keeps the image, so the GPU keeps its texture.
	if bm.img != img || bm.img.Version() == ver || &bm.img.Pix[0] != &next.Pix[0] {
		t.Error("an update of the same size made another image, or copied")
	}
	// Its levels too, made again from the new picture as they show.
	if got := bm.smaller(4); got != level || got.Version() == levelVer || got.Pix[2] != 255 || got.Pix[0] != 0 {
		t.Errorf("level after the update: same %v, version %d → %d, pixel %v", got == level, levelVer, got.Version(), got.Pix[:4])
	}
	if v := level.Version(); bm.smaller(4) != level || level.Version() != v {
		t.Error("an unchanged picture's level was made again")
	}
	tt.Frame()
	if got := tt.Image().RGBAAt(8, 8); got != blue {
		t.Errorf("after: %v", got)
	}
	bm.Update(solid(32, 48, red))
	if w, h := bm.Size(); w != 32 || h != 48 || bm.img == img || len(bm.levels) != 0 {
		t.Errorf("resized to %dx%d, %d levels", w, h, len(bm.levels))
	}
}

// Check premultiplied channels independently, including carries at 255,
// half-way rounding and an unmatched last row or column.
func TestHalveChannels(t *testing.T) {
	t.Parallel()
	for _, size := range [][2]int{{1, 1}, {4, 2}, {3, 1}, {1, 6}, {8, 8}, {17, 13}, {91, 48}} {
		w, h := size[0], size[1]
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for i := range img.Pix {
			img.Pix[i] = byte(255 - (i*41+i/9)%256)
		}
		if w == 4 {
			// White and red blocks exercise maximum sums next to zeroes.
			for y := range h {
				for x := range w {
					c := color.RGBA{255, 255, 255, 255}
					if x >= 2 {
						c.G, c.B = 0, 0
					}
					img.SetRGBA(x, y, c)
				}
			}
		}
		level := halve(NewBitmap(img).img)
		for y := range level.H {
			for x := range level.W {
				for ch := range 4 {
					total := 0
					for dy := range 2 {
						for dx := range 2 {
							total += int(img.Pix[img.PixOffset(min(2*x+dx, w-1), min(2*y+dy, h-1))+ch])
						}
					}
					if got, want := level.Pix[(y*level.W+x)*4+ch], byte((total+2)/4); got != want {
						t.Fatalf("%dx%d pixel (%d,%d), channel %d: got %d want %d", w, h, x, y, ch, got, want)
					}
				}
			}
		}
	}
}

func BenchmarkHalve1200(b *testing.B) {
	img := NewBitmap(image.NewRGBA(image.Rect(0, 0, 1200, 1200))).img
	dst := halve(img)
	for b.Loop() {
		halveInto(dst, img)
	}
}
