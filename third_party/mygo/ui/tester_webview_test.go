package ui_test

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// quadrants returns a page of four colors, a quadrant each, in reading
// order: red, green, blue and yellow.
func quadrants(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{255, 0, 0, 255}
			switch {
			case x >= w/2 && y < h/2:
				c = color.RGBA{0, 255, 0, 255}
			case x < w/2 && y >= h/2:
				c = color.RGBA{0, 0, 255, 255}
			case x >= w/2 && y >= h/2:
				c = color.RGBA{255, 255, 0, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// near reports whether c is within a few levels of want.
func near(c, want color.RGBA) bool {
	d := func(a, b uint8) bool { return max(a, b)-min(a, b) < 4 }
	return d(c.R, want.R) && d(c.G, want.G) && d(c.B, want.B) && d(c.A, want.A)
}

// An app's test shows a TestWebView where the app shows its window's web
// view: Tester.Image draws its page in the element's hole, stretched over
// it, under what paints over it, and the page takes the pointer there.
func TestTesterWebViewPage(t *testing.T) {
	page := &ui.TestWebView{Page: quadrants(40, 20)}
	gray := style.RGB(0x80, 0x80, 0x80)
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(gray), style.Padding(20)).Children(func() {
			ui.WebView(page).Style(style.Width(200), style.Height(100)).Children(func() {
				ui.Box().Style(style.Position(style.Absolute), style.Right(0), style.Bottom(0),
					style.Width(20), style.Height(20), style.Background(style.RGB(0, 0, 0))).OnClick(func() {})
			})
		})
	}, 300, 200)
	img := tt.Image()
	for _, c := range []struct {
		x, y int
		want color.RGBA
	}{
		{70, 45, color.RGBA{255, 0, 0, 255}},        // the page's top-left quadrant
		{170, 45, color.RGBA{0, 255, 0, 255}},       // top-right
		{70, 95, color.RGBA{0, 0, 255, 255}},        // bottom-left
		{170, 95, color.RGBA{255, 255, 0, 255}},     // bottom-right
		{10, 10, color.RGBA{0x80, 0x80, 0x80, 255}}, // around the element
		{210, 110, color.RGBA{0, 0, 0, 255}},        // the box over the page
	} {
		if got := img.RGBAAt(c.x, c.y); !near(got, c.want) {
			t.Errorf("at %d,%d: %v, want %v", c.x, c.y, got, c.want)
		}
	}
	if got := tt.WebViewAt(ui.Point{X: 70, Y: 45}); got != page {
		t.Errorf("WebViewAt the page: %v", got)
	}
	if got := tt.WebViewAt(ui.Point{X: 210, Y: 110}); got != nil {
		t.Errorf("WebViewAt the box over it: %v", got)
	}

	// Without a page, the hole shows what is behind the window.
	page.Page = nil
	if got := tt.Image().RGBAAt(70, 45); got.A != 0 {
		t.Errorf("no page: %v", got)
	}
}

// The page is cut to the hole's corners and to the scroll container
// around it, and scales with the screen.
func TestTesterWebViewPageClipped(t *testing.T) {
	blue := image.NewRGBA(image.Rect(0, 0, 1, 1))
	blue.SetRGBA(0, 0, color.RGBA{0, 0, 255, 255})
	page := &ui.TestWebView{Page: blue}
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(100), style.Height(60), style.Overflow(style.Clip)).Children(func() {
			ui.WebView(page).Style(style.Width(100), style.Height(120), style.Radius(20))
		})
	}, 200, 200)
	tt.SetScale(2)
	img := tt.Image()
	if b := img.Bounds(); b.Dx() != 400 || b.Dy() != 400 {
		t.Fatalf("image of %v", b)
	}
	for _, c := range []struct {
		x, y int
		page bool
	}{
		{100, 60, true},  // the middle of what shows
		{2, 2, false},    // outside the rounded corner
		{100, 118, true}, // just above the scroll container's edge
		{100, 122, false},
	} {
		got := img.RGBAAt(c.x, c.y)
		if is := near(got, color.RGBA{0, 0, 255, 255}); is != c.page {
			t.Errorf("at %d,%d: %v, page %v", c.x, c.y, got, c.page)
		}
	}
}
