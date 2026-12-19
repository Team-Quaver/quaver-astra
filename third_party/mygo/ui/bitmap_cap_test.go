package ui

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"testing"
)

// shortPNG is a PNG of 75 bytes whose header claims 16384×16384 RGBA
// pixels: image/png would allocate a gigabyte for them before finding
// its pixel data short.
func shortPNG(interlace byte) []byte {
	var idat bytes.Buffer
	zw := zlib.NewWriter(&idat)
	zw.Write([]byte{0, 0, 0, 0, 255})
	zw.Close()

	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr, 16384)
	binary.BigEndian.PutUint32(ihdr[4:], 16384)
	ihdr[8], ihdr[9], ihdr[12] = 8, 6, interlace

	var b bytes.Buffer
	b.Write(pngSignature)
	writeChunk(&b, "IHDR", ihdr)
	writeChunk(&b, "IDAT", idat.Bytes())
	writeChunk(&b, "IEND", nil)
	return b.Bytes()
}

// A PNG whose header claims more pixels than its bytes could inflate to
// fails as image/png fails it, without allocating the picture: neither a
// thumbnail, whose streaming path leaves interlaced PNGs and short ones
// to the full decode, nor a full decode.
func TestDecodePNGShortOfItsHeader(t *testing.T) {
	decoders := map[string]func([]byte) error{
		"DecodeBitmap":       func(d []byte) error { _, err := DecodeBitmap(d); return err },
		"DecodeBitmapScaled": func(d []byte) error { _, err := DecodeBitmapScaled(d, 200); return err },
		"DecodeImage":        func(d []byte) error { _, err := DecodeImage(d); return err },
	}
	for name, decode := range decoders {
		for _, interlace := range []byte{0, 1} {
			data := shortPNG(interlace)
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			err := decode(data)
			runtime.ReadMemStats(&after)
			if want := png.FormatError("not enough pixel data"); err != want {
				t.Errorf("%s(interlace %d) err = %v, want %v", name, interlace, err, want)
			}
			if n := after.TotalAlloc - before.TotalAlloc; n > 1<<20 {
				t.Errorf("%s(interlace %d) allocated %d bytes, want under 1 MiB", name, interlace, n)
			}
		}
	}
}

// PNGs that compress as well as deflate can still decode.
func TestDecodeCompressiblePNG(t *testing.T) {
	gray := image.NewGray(image.Rect(0, 0, 3000, 2000))
	pal := image.NewPaletted(image.Rect(0, 0, 4000, 3000), color.Palette{color.Black, color.White})
	rgba := image.NewNRGBA64(image.Rect(0, 0, 1500, 1000))
	for _, img := range []image.Image{gray, pal, rgba} {
		var b bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		if err := enc.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		if pngTooShort(b.Bytes()) {
			t.Errorf("%T of %v in %d bytes: pngTooShort", img, img.Bounds().Size(), b.Len())
		}
		bm, err := DecodeBitmap(b.Bytes())
		if err != nil {
			t.Fatalf("DecodeBitmap(%T): %v", img, err)
		}
		if w, h := ImageSize(bm); int(w) != img.Bounds().Dx() || int(h) != img.Bounds().Dy() {
			t.Errorf("DecodeBitmap(%T) is %v×%v, want %v", img, w, h, img.Bounds().Size())
		}
	}
}
