package ui

import (
	"image"
	"math"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// Only a change of the window's scale wakes the binding, even when the
// content zooms or the window moves between displays of the same scale.
func TestContextScale(t *testing.T) {
	var made int
	var seen []float32
	tt := NewTester(func() {
		made++
		scale := Current().Scale()
		Effect(func() { seen = append(seen, scale.Get()) })
	}, 200, 100)
	tt.SetScale(1.25)
	tt.SetScale(1.25)
	tt.Resize(300, 200)
	tt.SetZoom(2)
	tt.SetScale(1.5)
	tt.SetZoom(1)
	tt.SetScale(1.75)
	tt.SetScale(2)
	tt.SetScale(1)
	if made != 1 || !slices.Equal(seen, []float32{1, 1.25, 1.5, 1.75, 2, 1}) {
		t.Fatalf("view ran %d times, scales %v", made, seen)
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

// The first read after zooming sees the window's own scale. A change
// that cancels the zoom still changes that scale.
func TestContextScaleAfterZoom(t *testing.T) {
	read := NewSignal(false)
	var seen []float32
	tt := NewTester(func() {
		c := Current()
		Effect(func() {
			if read.Get() {
				seen = append(seen, c.Scale().Get())
			}
		})
	}, 200, 100)
	tt.SetScale(1.5)
	tt.SetZoom(2)
	if tt.e.scaleSig != nil {
		t.Fatal("scale signal made before the first read")
	}
	read.Set(true)
	tt.e.handle(func() {
		tt.e.setZoom(1.5)
		tt.e.setSize(200, 100, 2)
	})
	if !slices.Equal(seen, []float32{1.5, 2}) || tt.e.scale != 3 {
		t.Fatalf("window scales %v, drawing scale %v, want [1.5 2] and 3", seen, tt.e.scale)
	}

	// At this zoom two adjacent window scales round to the same drawing scale.
	tt.SetZoom(1.7)
	tt.SetScale(1.5)
	before := tt.e.scale
	next := math.Nextafter32(1.5, 2)
	tt.SetScale(next)
	if tt.e.scale != before || !slices.Equal(seen, []float32{1.5, 2, 1.5, next}) {
		t.Fatalf("window scales %v, drawing scale %v (was %v)", seen, tt.e.scale, before)
	}
}

// zoomText is a line of text, laid out in a box of fixed size.
func zoomText() {
	Column().Style(style.Width(160), style.Height(30), style.Padding(6)).Children(func() {
		Text("Hamburgefonstiv 0123").Style(style.FontSize(13))
	})
}

// identicalImage reports whether a and b have the same size and pixels.
func identicalImage(a, b *image.RGBA) bool {
	if a.Bounds() != b.Bounds() {
		return false
	}
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			return false
		}
	}
	return true
}

// Text zoomed 2 times draws as text at twice the scale does, pixel for
// pixel: at the screen's resolution times the zoom, not a picture of the
// window scaled up.
func TestZoomDrawsAtTheScreensResolutionTimesTheZoom(t *testing.T) {
	native := NewTester(zoomText, 160, 30)
	native.SetScale(2)
	zoomed := NewTester(zoomText, 320, 60)
	zoomed.SetZoom(2)
	a, b := native.Image(), zoomed.Image()
	if a.Bounds() != b.Bounds() || a.Bounds().Dx() != 320 {
		t.Fatalf("frames of %v and %v, want 320×60", a.Bounds(), b.Bounds())
	}
	if !identicalImage(a, b) {
		t.Error("zoomed 2 times, the frame differs from scale 2's")
	}
	// Zoom 1 draws as no zoom does.
	once := NewTester(zoomText, 160, 30)
	once.SetZoom(1)
	if !identicalImage(once.Image(), NewTester(zoomText, 160, 30).Image()) {
		t.Error("zoom 1 draws otherwise than no zoom")
	}
}

// The pointer hits, in the window, the elements as the zoom shows them,
// and the view sees the content's size and title bar.
func TestZoomHitTesting(t *testing.T) {
	var (
		clicked  string
		size     Reader[Size]
		bar      Reader[TitleBar]
		zoom     float32
		scrolled float32
	)
	tt := NewTester(func() {
		c := Current()
		size, bar = c.Size(), c.TitleBar()
		Column().Style(style.Align(style.Start)).Children(func() {
			Row().Children(func() {
				Box().Style(style.Width(50), style.Height(50)).Label("A").OnClick(func() { clicked = "A"; zoom = c.Zoom() })
				Box().Style(style.Width(10), style.Height(50))
				Box().Style(style.Width(50), style.Height(50)).Label("B").OnClick(func() { clicked = "B"; zoom = c.Zoom() })
			})
			Box().Style(style.Width(100), style.Height(40)).OnScroll(func(ev ScrollEvent) bool {
				scrolled += ev.DY
				return true
			})
		})
	}, 400, 200)
	tt.SetTitleBar(TitleBar{Height: 28, Left: 72, Right: 10, Bottom: 20})
	tt.SetZoom(2)
	if got := size.Get(); got != (Size{200, 100}) {
		t.Errorf("zoomed 2 times, the view sees %v, want 200×100", got)
	}
	if got := bar.Get(); got != (TitleBar{Height: 14, Left: 36, Right: 5, Bottom: 10}) {
		t.Errorf("TitleBar = %+v, want the window's halved", got)
	}
	if r, _ := tt.Find("B"); r != (Rect{120, 0, 100, 100}) {
		t.Errorf("Find(B) = %v, want the window's box {120 0 100 100}", r)
	}
	// (170, 50) is past both boxes in the content, and on B zoomed.
	tt.ClickAt(Point{170, 50})
	if clicked != "B" || zoom != 2 {
		t.Fatalf("a click at (170, 50) hit %q at zoom %v, want B at 2", clicked, zoom)
	}
	tt.ClickAt(Point{90, 90})
	if clicked != "A" {
		t.Fatalf("a click at (90, 90) hit %q, want A", clicked)
	}
	if err := tt.Click("B"); err != nil || clicked != "B" {
		t.Fatalf("Click(B): %v, hit %q", err, clicked)
	}
	// A touchpad scrolls the content as far as the fingers move in the
	// window: 40 DIPs of it are 20 of the content.
	tt.Scroll(Point{100, 160}, 0, 40)
	if scrolled != 20 {
		t.Errorf("40 DIPs of a touchpad scrolled the content %v, want 20", scrolled)
	}
	tt.SetZoom(1)
	if got := size.Get(); got != (Size{400, 200}) {
		t.Errorf("back at 1, the view sees %v", got)
	}
	clicked = ""
	tt.ClickAt(Point{170, 50})
	if clicked != "" {
		t.Errorf("unzoomed, a click at (170, 50) hit %q", clicked)
	}
	// The window resizing while zoomed resizes the content by the zoom.
	tt.SetZoom(4)
	tt.Resize(800, 400)
	if got := size.Get(); got != (Size{200, 100}) {
		t.Errorf("zoomed 4 times in 800×400, the view sees %v", got)
	}
	if b := tt.Image().Bounds(); b.Dx() != 800 || b.Dy() != 400 {
		t.Errorf("the frame is %v, want the window's 800×400 pixels", b)
	}
}

// A zoom set while the view builds lays the frame out at the new size,
// in the window's pixels; zooms out of range are clamped.
func TestZoomSetByTheView(t *testing.T) {
	z := NewSignal(float32(1))
	var box Element
	tt := NewTester(func() {
		c := Current()
		Effect(func() { c.SetZoom(z.Get()) })
		box = Box().Style(style.Width(s100), style.Height(s100))
	}, 300, 200)
	z.Set(1.5)
	tt.Frame()
	if b := box.Bounds(); b.W != 200 || math.Abs(float64(b.H-200/1.5)) > 0.01 {
		t.Errorf("zoomed 1.5 times, the box filling the content is %v", b)
	}
	if b := tt.Image().Bounds(); b.Dx() != 300 || b.Dy() != 200 {
		t.Errorf("the zoomed frame is %v, want the window's 300×200 pixels", b)
	}
	for _, tc := range []struct{ set, want float32 }{{0, 1}, {100, 5}, {0.1, 0.25}, {float32(math.NaN()), 1}} {
		z.Set(tc.set)
		tt.Frame()
		if got := tt.e.zoomFactor(); got != tc.want {
			t.Errorf("SetZoom(%v) left zoom %v, want %v", tc.set, got, tc.want)
		}
	}
}

// s100 fills the content: 100% of it.
var s100 = style.Percent(100)

// What goes to the window is in its DIPs: the input method's caret,
// assistive technology's boxes, context menus' places and the maximize
// button.
func TestZoomTellsTheWindowsCoordinates(t *testing.T) {
	view := func() {
		Column().Style(style.Padding(10), style.Gap(10), style.Align(style.Start)).Children(func() {
			TextInput(NewSignal("Ada")).Style(style.Width(120)).Label("Name")
			Row().Style(style.Padding(8)).Children(func() { Text("Report") }).ContextMenu(func(m *Menu) { m.Item("Open") })
			Box().Style(style.Width(30), style.Height(20)).MaximizeButton()
		})
	}
	type told struct {
		caret, field platform.RectF
		menu         Point
		max          Rect
	}
	at := func(z float32) told {
		tt := NewTester(view, 400, 400)
		tt.SetZoom(z)
		tt.UseScreenReader()
		if err := tt.Focus("Name"); err != nil {
			t.Fatal(err)
		}
		var w told
		w.caret = tt.TextInputState().Caret
		for _, n := range tt.accessTree().Nodes {
			if n.Role == platform.RoleTextField {
				w.field = n.Bounds
			}
		}
		w.max = tt.MaximizeButton()
		if err := tt.RightClick("Report"); err != nil {
			t.Fatal(err)
		}
		w.menu = tt.h.menuAt
		return w
	}
	a, b := at(1), at(2)
	near := func(z, r float64) bool { return math.Abs(z-2*r) < 0.01 }
	doubled := func(z, r platform.RectF) bool {
		return r.W > 0 && near(z.X, r.X) && near(z.Y, r.Y) && near(z.W, r.W) && near(z.H, r.H)
	}
	if !doubled(b.caret, a.caret) {
		t.Errorf("caret %+v zoomed 2 times, %+v unzoomed", b.caret, a.caret)
	}
	if !doubled(b.field, a.field) {
		t.Errorf("text field's accessibility box %+v zoomed 2 times, %+v unzoomed", b.field, a.field)
	}
	if a.menu == (Point{}) || !near(float64(b.menu.X), float64(a.menu.X)) || !near(float64(b.menu.Y), float64(a.menu.Y)) {
		t.Errorf("context menu at %v zoomed 2 times, %v unzoomed", b.menu, a.menu)
	}
	if a.max.W == 0 || b.max != (Rect{2 * a.max.X, 2 * a.max.Y, 2 * a.max.W, 2 * a.max.H}) {
		t.Errorf("maximize button at %v zoomed 2 times, %v unzoomed", b.max, a.max)
	}
}

// The frames ui draws have the size in device pixels the backends show,
// which both compute with platform.FramePixels from the surface's size, as
// a surface reports it, at fractional scales too: a frame a pixel off is
// drawn again on each of GTK's paints and stretched. In float64, 336
// widths of 1 to 4000 DIPs at 1.2 would round up to another pixel.
func TestFramePixelsMatchTheSurfaces(t *testing.T) {
	e := newEngine(&testHost{native: true})
	defer e.close()
	for _, scale := range []float64{1, 1.2, 1.25, 1.5, 1.75, 2, 2.25, 2.4, 2.5, 3} {
		var float64Rule int
		for w := 1; w <= 4000; w++ {
			h := 4001 - w
			// What a surface's Size reports, as windowHost.size reads it.
			e.setSize(float32(float64(w)), float32(float64(h)), float32(scale))
			pw, ph := e.pixels()
			if sw, sh := platform.FramePixels(float32(float64(w)), float32(float64(h)), float32(scale)); pw != sw || ph != sh {
				t.Fatalf("%dx%d DIPs at %v: ui draws %dx%d device pixels, the surface shows %dx%d", w, h, scale, pw, ph, sw, sh)
			}
			if exact := float64(w) * scale; float64(pw) < exact-1e-3 || float64(pw) > exact+1+1e-3 {
				t.Fatalf("%d DIPs at %v: %d device pixels", w, scale, pw)
			}
			if int(math.Ceil(float64(w)*scale)) != pw {
				float64Rule++
			}
		}
		if scale == 1.2 && float64Rule == 0 {
			t.Error("at 1.2, rounding in float64 agrees with ui everywhere: the test no longer tells the rules apart")
		}
	}
}
