package video

import (
	"image/color"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/ui"
)

// TestPicturePixelBuffer checks that a pixel buffer in NV12 or BGRA shows
// its colors, and that one in a format the renderers do not draw, as the
// 10-bit frames of HDR video, gives an empty picture rather than its bytes
// read as NV12.
func TestPicturePixelBuffer(t *testing.T) {
	if err := loadCoreVideo(); err != nil {
		t.Fatal(err)
	}
	cv, err := purego.Dlopen("/System/Library/Frameworks/CoreVideo.framework/CoreVideo", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		t.Fatal(err)
	}
	var create func(alloc uintptr, w, h uint, format uint32, attrs uintptr, out *uintptr) int32
	purego.RegisterLibFunc(&create, cv, "CVPixelBufferCreate")
	for _, tc := range []struct {
		name   string
		format uint32
		planes []byte // what each plane is filled with, white
		empty  bool
	}{
		{"BGRA", cvPixelFormatBGRA, []byte{255}, false},
		{"420v", cvPixelFormat420v, []byte{235, 128}, false},
		{"420f", cvPixelFormat420f, []byte{255, 128}, false},
		{"x420, 10 bits", 0x78343230, nil, true},
		{"2vuy", 0x32767579, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf uintptr
			if create(0, 4, 4, tc.format, 0, &buf) != 0 {
				t.Fatal("cannot create a CVPixelBuffer")
			}
			defer cvBufferRelease(buf)
			cvPixelBufferLock(buf, 0)
			for p, v := range tc.planes {
				rows := 4 >> p
				pix := unsafe.Slice((*byte)(cvPixelBufferPlaneBase(buf, uint(p))), rows*int(cvPixelBufferPlaneStride(buf, uint(p))))
				for i := range pix {
					pix[i] = v
				}
			}
			cvPixelBufferUnlock(buf, 0)
			pic := PicturePixelBuffer(buf)
			if empty := pic == (ui.VideoPicture{}); empty != tc.empty {
				t.Fatalf("empty %v, want %v", empty, tc.empty)
			}
			if tc.empty {
				return
			}
			if got, want := show(t, pic), (color.RGBA{255, 255, 255, 255}); !closeColor(got, want) {
				t.Errorf("shows %v, want %v", got, want)
			}
		})
	}
}
