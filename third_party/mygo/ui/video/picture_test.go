package video

import (
	"bytes"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// onePicture is an engine of a single picture, ready as soon as it gives
// it: a Tester draws the picture through the CPU renderer, which converts
// it from its planes.
type onePicture struct {
	pic  ui.VideoPicture
	gave bool
}

func (e *onePicture) SetWake(func()) {}
func (e *onePicture) Frame(time.Time) (ui.VideoPicture, bool, bool) {
	if e.gave {
		return e.pic, false, true
	}
	e.gave = true
	return e.pic, true, true
}
func (e *onePicture) Interval() time.Duration       { return 0 }
func (e *onePicture) State() (ui.VideoState, error) { return ui.VideoReady, nil }
func (e *onePicture) Size() (int, int)              { return 4, 4 }
func (e *onePicture) Duration() time.Duration       { return 0 }
func (e *onePicture) Position() time.Duration       { return 0 }
func (e *onePicture) Play()                         {}
func (e *onePicture) Pause()                        {}
func (e *onePicture) Seek(time.Duration)            {}
func (e *onePicture) SetLoop(bool)                  {}
func (e *onePicture) SetRate(float64)               {}
func (e *onePicture) SetVolume(float64)             {}
func (e *onePicture) SetMuted(bool)                 {}
func (e *onePicture) Close() error                  { return nil }

// show draws pic in a 16×16 window of a Tester, as a video shows it, and
// returns the pixel in its middle.
func show(t *testing.T, pic ui.VideoPicture) color.RGBA {
	t.Helper()
	p := ui.NewEngineVideoPlayer(&onePicture{pic: pic})
	t.Cleanup(p.Close)
	tt := ui.NewTester(func() {
		ui.Video(p).Fit(ui.FillBox).Style(style.Width(16), style.Height(16))
	}, 16, 16)
	t.Cleanup(tt.Close)
	tt.Frame()
	return tt.Image().RGBAAt(8, 8)
}

// closeColor reports whether two colors are the same within rounding,
// where near allows what the system's decoders' own colors differ by.
func closeColor(a, b color.RGBA) bool {
	d := func(x, y uint8) bool { return x-y <= 1 || y-x <= 1 }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B) && d(a.A, b.A)
}

// TestPictureNV12 checks that a frame in NV12 shows the colors its matrix
// converts its samples to, in video's range or the full one.
func TestPictureNV12(t *testing.T) {
	for _, tc := range []struct {
		name string
		m    ui.YUVMatrix
		y    byte
		want color.RGBA
	}{
		{"full range white", ui.BT709 + FullRange, 255, color.RGBA{255, 255, 255, 255}},
		{"video range black", ui.BT601, 16, color.RGBA{0, 0, 0, 255}},
		{"video range gray", ui.BT709, 180, color.RGBA{191, 191, 191, 255}},
		{"full range gray", ui.BT709 + FullRange, 180, color.RGBA{180, 180, 180, 255}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			y := bytes.Repeat([]byte{tc.y}, 4*4)
			uv := bytes.Repeat([]byte{128}, 2*4) // 4×4 NV12: chroma 2×2, rows of 4 bytes
			if got := show(t, PictureNV12(y, uv, 4, 4, 4, 4, tc.m)); !closeColor(got, tc.want) {
				t.Errorf("shows %v, want %v", got, tc.want)
			}
		})
	}
}

// TestPictureBGRA checks that a frame in BGRA shows the colors its
// samples name.
func TestPictureBGRA(t *testing.T) {
	pix := bytes.Repeat([]byte{0, 0, 255, 255}, 4*4) // blue, opaque
	if got := show(t, PictureBGRA(pix, 4*4, 4, 4)); !closeColor(got, color.RGBA{255, 0, 0, 255}) {
		t.Errorf("shows %v, want red", got)
	}
}
