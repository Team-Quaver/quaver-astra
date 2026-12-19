package markdown

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
)

const imageTestURL = "art/diagram.png"
const imageTestSource = "![Diagram](" + imageTestURL + ")"

// An image SetImage gave shows in the first frame of every view sharing
// the options, with no LoadImage, and in none of other options.
func TestSetImageFirstFrame(t *testing.T) {
	red := color.RGBA{R: 240, G: 15, B: 30, A: 255}
	o := &Options{}
	o.SetImage(imageTestURL, markdownTestBitmap(red))
	first := ui.NewTester(func() { View(imageTestSource, o) }, 200, 120)
	second := ui.NewTester(func() { View(imageTestSource, o) }, 200, 120)
	first.Frame()
	second.Frame()
	checkMarkdownImage(t, first, red)
	checkMarkdownImage(t, second, red)

	other := ui.NewTester(func() { View(imageTestSource, &Options{}) }, 200, 120)
	other.Frame()
	if !other.HasText("Diagram") {
		t.Fatal("a view of other options did not show the image's description")
	}
}

// SetImage replaces a load still running, in the views waiting for it,
// and that load doesn't replace it when it ends; a view showing an image
// shows the one SetImage gives next; a nil one has views made after load
// it again.
func TestSetImageReplacesPendingLoad(t *testing.T) {
	red := color.RGBA{R: 240, G: 15, B: 30, A: 255}
	green := color.RGBA{R: 20, G: 200, B: 40, A: 255}
	blue := color.RGBA{R: 15, G: 30, B: 240, A: 255}
	loaded := markdownTestBitmap(blue)
	started := make(chan string, 2)
	release := make(chan struct{})
	ctx := t.Context()
	o := &Options{LoadImage: func(url string) (ui.ImageSource, error) {
		started <- url
		select {
		case <-release:
		case <-ctx.Done():
		}
		return loaded, nil
	}}
	tt := ui.NewTester(func() { View(imageTestSource, o) }, 200, 120)
	tt.Frame()
	if got := wait.For(t, "the image's load", started); got != imageTestURL {
		t.Fatalf("the loader was asked for %q, want %q", got, imageTestURL)
	}
	if !tt.HasText("Diagram") {
		t.Fatal("the image's description did not show while it loaded")
	}
	o.SetImage(imageTestURL, markdownTestBitmap(red))
	tt.Frame()
	checkMarkdownImage(t, tt, red)

	close(release)
	wait.Until(t, "the load to end", func() bool {
		v, _ := o.images.Load(imageTestURL)
		e := v.(*imageEntry)
		e.mu.Lock()
		defer e.mu.Unlock()
		return e.set
	})
	tt.Frame()
	checkMarkdownImage(t, tt, red)

	o.SetImage(imageTestURL, markdownTestBitmap(green))
	tt.Frame()
	checkMarkdownImage(t, tt, green)

	o.SetImage(imageTestURL, nil)
	again := ui.NewTester(func() { View(imageTestSource, o) }, 200, 120)
	again.Frame()
	if got := wait.For(t, "another load once the image was forgotten", started); got != imageTestURL {
		t.Fatalf("the loader was asked for %q, want %q", got, imageTestURL)
	}
	wait.Until(t, "the new load to show", func() bool {
		again.Frame()
		a, ok := again.AccessByRole(ui.RoleImage, "Diagram")
		return ok && a.Bounds.W > 0 && centerOf(again, a) == blue
	})
}

func markdownTestBitmap(fill color.RGBA) *ui.Bitmap {
	img := image.NewRGBA(image.Rect(0, 0, 36, 24))
	draw.Draw(img, img.Bounds(), image.NewUniform(fill), image.Point{}, draw.Src)
	return ui.NewBitmap(img)
}

func centerOf(tt *ui.Tester, a ui.AccessInfo) color.RGBA {
	b := a.Bounds
	img := tt.Image()
	scale := float32(img.Bounds().Dx()) / 200
	return img.RGBAAt(int((float32(b.X)+float32(b.W)/2)*scale), int((float32(b.Y)+float32(b.H)/2)*scale))
}

func checkMarkdownImage(t *testing.T, tt *ui.Tester, want color.RGBA) {
	t.Helper()
	a, ok := tt.AccessByRole(ui.RoleImage, "Diagram")
	if !ok {
		t.Fatal("no image named Diagram")
	}
	if got := centerOf(tt, a); got != want {
		t.Errorf("the image's center is %v, want %v", got, want)
	}
}
