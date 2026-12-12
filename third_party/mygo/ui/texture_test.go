package ui

import (
	"image/color"
	"sync"
	"testing"

	"github.com/egoist/mygo/internal/imagesrc"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/texture"

	"github.com/egoist/mygo/style"
)

// fakeTexture is a native module's texture, whose frames are solid
// colors: as internal/texture's, a new frame asks the windows that drew
// it for a frame.
type fakeTexture struct {
	imagesrc.Mark
	mu    sync.Mutex
	img   *scene.Image
	watch map[any]func()
}

func newFakeTexture() *fakeTexture {
	imagesrc.Enable()
	return &fakeTexture{watch: map[any]func(){}}
}

// present shows a w×h frame of c, from any goroutine.
func (t *fakeTexture) present(w, h int, c color.RGBA) {
	pix := make([]byte, 4*w*h)
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+1], pix[i+2], pix[i+3] = c.R, c.G, c.B, c.A
	}
	t.mu.Lock()
	t.img = scene.NewImageRGBA(w, h, pix)
	var calls []func()
	for _, f := range t.watch {
		calls = append(calls, f)
	}
	t.mu.Unlock()
	for _, f := range calls {
		f()
	}
}

func (t *fakeTexture) Size() (float32, float32) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.img == nil {
		return 0, 0
	}
	return float32(t.img.W), float32(t.img.H)
}

func (t *fakeTexture) Frame(key any, invalidate func()) *scene.Image {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.watch[key] = invalidate
	return t.img
}

// An Image shows a texture's frames as they come, painting itself again
// and nothing else.
func TestImageShowsTexture(t *testing.T) {
	tex := newFakeTexture()
	tex.present(8, 8, color.RGBA{255, 0, 0, 255})
	var img Element
	tt := NewTester(func() {
		Column().Children(func() {
			Text("caption")
			img = Image(func() ImageSource { return tex }).Fit(FillBox).Style(style.Width(20), style.Height(20))
		})
	}, 40, 60)
	b := img.Bounds()
	at := func() color.RGBA { return tt.Image().RGBAAt(int(b.X+b.W/2), int(b.Y+b.H/2)) }
	if got := at(); got != (color.RGBA{255, 0, 0, 255}) {
		t.Fatalf("the first frame shows %v", got)
	}
	before := tt.Stats()
	tex.present(8, 8, color.RGBA{0, 0, 255, 255})
	if !tt.FrameRequested() {
		t.Error("a new frame asked for no frame")
	}
	tt.Frame()
	if got := at(); got != (color.RGBA{0, 0, 255, 255}) {
		t.Errorf("the next frame shows %v", got)
	}
	s := tt.Stats()
	if d := s.Bindings - before.Bindings + s.Measured - before.Measured; d != 0 {
		t.Errorf("a frame of the texture ran %d bindings and measures", d)
	}
	// The image and its ancestors (the root, the column), which copy the
	// caption.
	if d := s.Painted - before.Painted; d != 3 {
		t.Errorf("a frame of the texture painted %d nodes", d)
	}
}

// Without a style's size, an Image of a texture takes its frame's size, as
// a bitmap's does.
func TestImageOfTextureSize(t *testing.T) {
	tex := newFakeTexture()
	tex.present(30, 10, color.RGBA{0, 255, 0, 255})
	var el Element
	tt := NewTester(func() {
		el = Image(func() ImageSource { return tex }).Element
	}, 100, 100)
	if b := el.LayoutBounds(); b.W != 30 || b.H != 10 {
		t.Errorf("laid out %v×%v", b.W, b.H)
	}
	if got := tt.Image().RGBAAt(15, 5); got != (color.RGBA{0, 255, 0, 255}) {
		t.Errorf("shows %v", got)
	}
}

// Image takes a *native.Texture as it is, which shows nothing before its
// first frame.
func TestImageOfNativeTexture(t *testing.T) {
	tex := texture.New()
	var el Element
	tt := NewTester(func() {
		el = Image(tex).Style(style.Width(12), style.Height(10))
	}, 40, 40)
	if b := el.LayoutBounds(); b.W != 12 || b.H != 10 {
		t.Errorf("laid out %v×%v", b.W, b.H)
	}
	if got := tt.Image().RGBAAt(5, 5); got != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("a texture without a frame shows %v", got)
	}
}
