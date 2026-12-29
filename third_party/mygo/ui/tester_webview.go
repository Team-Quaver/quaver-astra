package ui

import (
	"image"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/raster"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/surface"
)

// TestWebView is a web view that a Tester shows, in place of the
// *mygo.WebView a window makes (mygo.Window.NewWebView), which a Tester,
// having no window, cannot hold. An app's tests pass it to WebView where
// the app passes its window's, and the element lays out, paints its
// hole, takes the pointer (Tester.WebViewAt) and Tab as with a real one.
//
// Page is what the page shows: Tester.Image draws it in the hole,
// stretched over the size the page lays out at, cut to the hole's corners
// and to the scroll containers around it, and faded and scaled as the
// window shows the page, so that a picture of a page takes part in an
// app's comparisons of images. Nil leaves the hole empty, as a page not
// loaded yet. It runs no page: a test that needs one runs in a window.
//
// The zero value is ready to use. A TestWebView shows in a Tester only:
// a window shows nothing of it.
//
//	page := &ui.TestWebView{Page: snapshot}
//	tt := ui.NewTester(func() { ui.WebView(page).Style(s.Width(400), s.Height(225)) }, 400, 225)
//	img := tt.Image() // the snapshot where the page shows
type TestWebView struct {
	Page image.Image

	native testWebNative
}

// SurfaceWebView returns the web view's side in the window of conn: a
// Tester's only.
func (v *TestWebView) SurfaceWebView(conn *surface.Conn) platform.WebView {
	if conn != nil {
		return nil
	}
	v.native.v = v
	return &v.native
}

// testWebNative is a TestWebView's native side, of which package ui calls
// only what it implements.
type testWebNative struct {
	platform.WebView
	v *TestWebView
}

func (n *testWebNative) Focus()                            {}
func (n *testWebNative) TabInto(back bool)                 {}
func (n *testWebNative) SetBackgroundColor(platform.Color) {}
func (n *testWebNative) Close()                            {}

// drawPages draws the pages of the TestWebViews the last frame showed
// under img, the frame s rendered, as the window shows them under its
// content: through the holes of their elements, and wherever else the
// frame left transparent within their placements.
func (t *Tester) drawPages(img *image.RGBA, s *scene.Scene) {
	// The placements are in the window's DIPs, unscaled by the zoom.
	scale := s.Scale
	if scale == 0 {
		scale = 1
	}
	if s.Zoom != 0 {
		scale /= s.Zoom
	}
	px := func(r platform.RectF) scene.Rect {
		return scene.Rect{X: float32(r.X) * scale, Y: float32(r.Y) * scale, W: float32(r.W) * scale, H: float32(r.H) * scale}
	}
	var ops []scene.Op
	var images []*scene.Image
	for _, p := range t.h.plat.placed {
		n, ok := p.WebView.(*testWebNative)
		if !ok || p.Opacity <= 0 {
			continue
		}
		if n.v.Page == nil || n.v.Page.Bounds().Empty() {
			continue
		}
		// Anew each time, as the app may have drawn into it since.
		page := scene.NewImage(n.v.Page)
		// The radii are in the page's DIPs, negative for continuous
		// corners, as the hole's.
		sx, _ := p.Scale()
		var radii [4]float32
		for i, r := range p.Radii {
			radii[i] = float32(r*sx) * scale
		}
		images = append(images, page)
		ops = append(ops,
			scene.Op{Kind: scene.OpPushClip, Rect: px(p.Clip)},
			scene.Op{Kind: scene.OpImage, Rect: px(p.Frame), Radii: radii, Continuous: continuousCorners,
				ImageIdx: int32(len(images)), Src: scene.Rect{W: float32(page.W), H: float32(page.H)}, Opacity: float32(p.Opacity)},
			scene.Op{Kind: scene.OpPopClip})
	}
	if len(ops) == 0 {
		return
	}
	var under raster.Image
	under.Resize(s.Width, s.Height)
	raster.Render(&under, &scene.Scene{Width: s.Width, Height: s.Height, Scale: s.Scale, Zoom: s.Zoom, Images: images, Ops: ops})
	// The frame over the pages, premultiplied.
	pages := under.RGBA()
	for i := 0; i+3 < len(img.Pix) && i+3 < len(pages); i += 4 {
		a := img.Pix[i+3]
		if a == 255 {
			continue
		}
		for c := range 4 {
			img.Pix[i+c] += uint8((uint32(pages[i+c])*uint32(255-a) + 127) / 255)
		}
	}
}
