package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/style"
)

// testWebView stands for a *mygo.WebView in the tests of ui, whose native
// side is a testNative.
type testWebView struct{ n *testNative }

func newTestWebView() *testWebView { return &testWebView{&testNative{}} }

func (v *testWebView) SurfaceWebView(*surface.Conn) platform.WebView { return v.n }

// testNative is a web view's native side: what the tests of ui call of
// it, the rest of platform.WebView left out.
type testNative struct {
	platform.WebView
	tabbed, back, closed bool
}

func (n *testNative) TabInto(back bool) { n.tabbed, n.back = true, back }
func (n *testNative) Close()            { n.closed = true }

// webPlaced returns where the last frame showed v, if it did.
func webPlaced(tt *Tester, v *testWebView) (platform.WebViewPlacement, bool) {
	for _, p := range tt.h.plat.placed {
		if p.WebView == v.n {
			return p, true
		}
	}
	return platform.WebViewPlacement{}, false
}

// webViewAt returns the web view taking the pointer at p, as the
// platform finds it.
func webViewAt(tt *Tester, p Point) platform.WebView {
	for i := len(tt.h.plat.placed) - 1; i >= 0; i-- {
		if pl := tt.h.plat.placed[i]; pl.At(float64(p.X), float64(p.Y)) {
			return pl.WebView
		}
	}
	return nil
}

// pressWebView presses on the web view at p as the platform does, which
// the content only hears of.
func pressWebView(tt *Tester, p Point) bool {
	if webViewAt(tt, p) == nil {
		return false
	}
	tt.send(platform.SurfaceEvent{Kind: platform.WebViewPress, X: float64(p.X), Y: float64(p.Y)})
	return true
}

var fill = style.Of(style.Width(style.Fill), style.Height(style.Fill))

// A web view shows in its element's content box, under what paints after
// it, which takes the pointer there: a popover over it, its own children.
func TestWebViewPlacement(t *testing.T) {
	page := newTestWebView()
	open := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(fill).Children(func() {
			menu := Button("Menu").OnClick(func() { open.Update(func(b bool) bool { return !b }) })
			Popover(menu, open, func(Element) { Text("Item").Style(style.Padding(4, 8)) })
			WebView(page).Style(style.Grow(1), style.Padding(10), style.BorderWidth(1), style.BorderColor(style.RGB(0, 0, 0))).Children(func() {
				Button("Badge").Style(style.Position(style.Absolute), style.Top(20), style.Right(20))
			})
		})
	}, 400, 300)
	p, ok := webPlaced(tt, page)
	if !ok {
		t.Fatal("the web view does not show")
	}
	if p.Frame != p.Clip || p.Frame.X != 11 || p.Frame.W != 378 || p.Frame.Y+p.Frame.H != 289 {
		t.Errorf("the web view shows at %+v, clipped to %+v: want its content box", p.Frame, p.Clip)
	}
	badge, _ := tt.Find("Badge")
	if len(p.Covers) != 1 || !p.Covers[0].Contains(float64(badge.X+1), float64(badge.Y+1)) {
		t.Errorf("covers %+v: want the badge's box", p.Covers)
	}
	if webViewAt(tt, Point{200, 200}) != page.n || webViewAt(tt, Point{badge.X + 1, badge.Y + 1}) != nil || webViewAt(tt, Point{5, 200}) != nil {
		t.Error("the pointer goes to the web view where it is not, or not where it is")
	}
	if tt.WebViewAt(Point{200, 200}) != page || tt.WebViewAt(Point{badge.X + 1, badge.Y + 1}) != nil {
		t.Error("WebViewAt does not tell the web view under the pointer")
	}

	// The popover's panel takes the pointer over the page.
	if err := tt.Click("Menu"); err != nil {
		t.Fatal(err)
	}
	item, ok := tt.Find("Item")
	if !ok {
		t.Fatal("the popover did not open")
	}
	if webViewAt(tt, Point{item.X + 1, item.Y + 1}) != nil {
		t.Error("the page takes the pointer under the popover")
	}
	// A press on the page closes it, as presses outside a popover do, and
	// gives the web view's element the focus, which the page has.
	if !pressWebView(tt, Point{200, 250}) {
		t.Fatal("no web view at the press")
	}
	tt.Frame()
	if open.Peek() || tt.HasText("Item") {
		t.Error("a press on the page left the popover open")
	}
	if tt.e.focused == 0 || tt.e.n(tt.e.focused).flags&flagFocusable == 0 {
		t.Error("a press on the page left the focus where it was")
	}
}

// The window hears of a web view's place only when it changes, and the
// placements are made again only in frames that moved boxes: a hover that
// repaints makes none.
func TestWebViewPlacedOnlyWhenMoved(t *testing.T) {
	page := newTestWebView()
	width := NewSignal(float32(200))
	tt := NewTester(func() {
		Row().Style(fill).Children(func() {
			Button("Hover me")
			WebView(page).Style(style.Dynamic(func() style.Attr { return style.Width(width.Get()) }))
		})
	}, 400, 300)
	host := &tt.h.plat
	first, _ := webPlaced(tt, page)
	moved := tt.e.webs().moved
	host.placed = nil
	if err := tt.Hover("Hover me"); err != nil {
		t.Fatal(err)
	}
	if host.placed != nil || tt.e.webs().moved != moved {
		t.Error("a hover made the placements again")
	}
	width.Set(250)
	tt.Frame()
	p, ok := webPlaced(tt, page)
	if !ok || p.Frame.W != 250 || p.Frame.X != first.Frame.X {
		t.Errorf("after a resize the web view shows at %+v, before at %+v", p.Frame, first.Frame)
	}
}

// The element paints a hole through what is under it, rounded as its
// corners inside its border, which what paints after it covers.
func TestWebViewHole(t *testing.T) {
	page := newTestWebView()
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Background(style.RGB(255, 255, 255))).Children(func() {
			WebView(page).Style(style.Grow(1), style.Radius(12), style.BorderWidth(2), style.BorderColor(style.RGB(0, 0, 0))).Children(func() {
				Box().Style(style.Position(style.Absolute), style.Top(10), style.Left(10), style.Width(20), style.Height(20), style.Background(style.RGB(255, 0, 0)))
			})
		})
	}, 200, 140)
	var holes []scene.Op
	for _, op := range tt.scene().Ops {
		if op.Kind == scene.OpHole {
			holes = append(holes, op)
		}
	}
	if len(holes) != 1 || holes[0].Rect != (scene.Rect{X: 22, Y: 22, W: 156, H: 96}) || holes[0].Radii[0] != 10 {
		t.Fatalf("holes %+v: want one in the content box, rounded by 10", holes)
	}
	img := tt.Image()
	at := func(x, y int) [4]uint8 {
		o := img.PixOffset(x, y)
		return [4]uint8(img.Pix[o : o+4])
	}
	if c := at(100, 70); c[3] != 0 {
		t.Errorf("the hole is %v: want transparent", c)
	}
	if c := at(22, 22); c[3] != 255 {
		t.Errorf("the hole's rounded corner is %v: want the background", c)
	}
	if c := at(40, 40); c != [4]uint8{255, 0, 0, 255} {
		t.Errorf("the box over the page is %v: want red", c)
	}
	if c := at(10, 10); c != [4]uint8{255, 255, 255, 255} {
		t.Errorf("the window around the web view is %v: want white", c)
	}
	if p, _ := webPlaced(tt, page); p.Radii != [4]float64{10, 10, 10, 10} {
		t.Errorf("the page's corners are %v, want 10", p.Radii)
	}
}

// Tab stops at a web view to give its page the keyboard, from its end
// going back, and moves on from it as Tab leaves the page.
func TestWebViewTab(t *testing.T) {
	page := newTestWebView()
	tt := NewTester(func() {
		Column().Style(fill).Children(func() {
			Button("Before")
			WebView(page).Style(style.Grow(1))
			Button("After")
		})
	}, 300, 300)
	if err := tt.Focus("Before"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyTab)
	if !page.n.tabbed || page.n.back {
		t.Errorf("Tab into the web view: tabbed %v, back %v", page.n.tabbed, page.n.back)
	}
	// Tab leaves the page past its last element: the focus moves on.
	tt.send(platform.SurfaceEvent{Kind: platform.WebViewTabOut, WebView: page.n})
	if !tt.Focused("After") {
		t.Error("Tab out of the page did not move the focus on")
	}
	*page.n = testNative{}
	tt.Key(Shift, KeyTab)
	if !page.n.tabbed || !page.n.back {
		t.Errorf("Shift+Tab into the web view: tabbed %v, back %v", page.n.tabbed, page.n.back)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.WebViewTabOut, WebView: page.n, Mods: platform.ModShift})
	if !tt.Focused("Before") {
		t.Error("Shift+Tab out of the page did not move the focus back")
	}
}

// A web view in a scroll container shows the part of it in view, and none
// once out of view or hidden, keeping its page.
func TestWebViewClipped(t *testing.T) {
	page := newTestWebView()
	hidden := NewSignal(false)
	tt := NewTester(func() {
		ScrollView().Style(style.Width(300), style.Height(200)).Children(func() {
			Box().Style(style.Height(150), style.NoShrink(true))
			WebView(page).Style(style.Height(300), style.NoShrink(true)).Hidden(hidden)
			Box().Style(style.Height(400), style.NoShrink(true))
		})
	}, 300, 200)
	p, ok := webPlaced(tt, page)
	if !ok || p.Frame.Y != 150 || p.Clip.Y != 150 || p.Clip.H != 50 || p.Frame.H != 300 {
		t.Fatalf("placed %+v, %v: want the page from 150, 50 of it in view", p, ok)
	}
	tt.Scroll(Point{100, 100}, 0, 100)
	p, ok = webPlaced(tt, page)
	if !ok || p.Frame.Y != 50 || p.Clip.Y != 50 || p.Clip.H != 150 {
		t.Errorf("scrolled, placed %+v", p)
	}
	tt.Scroll(Point{100, 100}, 0, 500)
	if _, ok := webPlaced(tt, page); ok {
		t.Error("a web view scrolled out of view shows")
	}
	tt.Scroll(Point{100, 100}, 0, -1000)
	hidden.Set(true)
	tt.Frame()
	if _, ok := webPlaced(tt, page); ok || page.n.closed {
		t.Errorf("a hidden web view shows %v, or closed %v", ok, page.n.closed)
	}
	hidden.Set(false)
	tt.Frame()
	if _, ok := webPlaced(tt, page); !ok {
		t.Error("the web view shown again does not show")
	}
}

// A key the page of a web view leaves unhandled acts as if the web view's
// element had the focus: the OnKey handlers around it and the window's
// shortcuts see it, those beside it do not, and a text input that had the
// focus types none of it.
func TestWebViewKey(t *testing.T) {
	page := newTestWebView()
	name := NewSignal("ab")
	show := NewSignal(true)
	var got []string
	tt := NewTester(func() {
		Shortcut(Cmd, KeyK, func() { got = append(got, "window Cmd+K") })
		Shortcut(0, KeyEscape, func() { got = append(got, "window Escape") })
		Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
			Column().Style(style.Width(100)).Children(func() {
				TextInput(name).Label("Name")
			}).OnKey(func(k KeyEvent) bool {
				if k.Key == KeyJ {
					got = append(got, "list J")
					return true
				}
				return false
			})
			Column().Style(style.Grow(1)).Children(func() {
				Show(show, func() { WebView(page).Style(style.Grow(1)) })
			}).OnKey(func(k KeyEvent) bool {
				if k.Key == KeyK && k.Mods == 0 {
					got = append(got, "reader K")
					return true
				}
				return false
			})
		})
	}, 400, 300)
	keys := func(mods platform.Modifiers, key platform.Key) []string {
		t.Helper()
		got = nil
		tt.send(platform.SurfaceEvent{Kind: platform.WebViewKey, Key: key, Mods: mods, WebView: page.n})
		return got
	}
	if g := keys(0, platform.KeyK); len(g) != 1 || g[0] != "reader K" {
		t.Errorf("K the page left: %q, want the handler around the web view", g)
	}
	if g := keys(platform.Modifiers(Cmd), platform.KeyK); len(g) != 1 || g[0] != "window Cmd+K" {
		t.Errorf("Cmd+K the page left: %q, want the window's shortcut", g)
	}
	if g := keys(0, platform.KeyJ); len(g) != 0 {
		t.Errorf("J the page left: %q, want no handler beside the web view", g)
	}
	if g := keys(0, platform.KeyTab); len(g) != 0 {
		t.Errorf("Tab the page left: %q, want it the page's", g)
	}
	// The page took the keyboard while the text input had the focus.
	if err := tt.Focus("Name"); err != nil {
		t.Fatal(err)
	}
	if g := keys(0, platform.KeyBackspace); len(g) != 0 || name.Peek() != "ab" {
		t.Errorf("Backspace the page left: %q, the input holds %q", g, name.Peek())
	}
	if g := keys(0, platform.KeyEscape); len(g) != 1 || g[0] != "window Escape" {
		t.Errorf("Escape the page left: %q, want the window's shortcut", g)
	}
	// A web view the view no longer shows gives the content no key.
	show.Set(false)
	tt.Frame()
	if g := keys(platform.Modifiers(Cmd), platform.KeyK); len(g) != 0 {
		t.Errorf("a key of a page no longer shown: %q", g)
	}
}

// Assistive technology finds the page inside the web view's element.
func TestWebViewAccess(t *testing.T) {
	page := newTestWebView()
	tt := NewTester(func() {
		WebView(page).Style(style.Grow(1)).Label("Docs")
	}, 300, 200)
	tree := tt.accessTree()
	found := false
	for _, n := range tree.Nodes {
		if n.WebView == page.n {
			found = n.Parent >= 0 && tree.Nodes[n.Parent].Label == "Docs"
		}
	}
	if !found {
		t.Error("the page is not in the web view's element")
	}
}

// A nil native view, a module's where it has no implementation, is a
// plain box: it paints its background, and punches no hole.
func TestNativeViewNil(t *testing.T) {
	tt := NewTester(func() {
		NativeView(nil).Style(style.Grow(1), style.Background(style.RGB(0, 128, 0))).Children(func() { Text("No map") })
	}, 200, 100)
	for _, op := range tt.scene().Ops {
		if op.Kind == scene.OpHole {
			t.Fatal("a nil native view punched a hole")
		}
	}
	if !tt.HasText("No map") {
		t.Error("the box does not show its children")
	}
}

// fakeView is a view of the platform, closed once its handle is 0.
type fakeView struct{ h uintptr }

func (v *fakeView) NativeView() uintptr { return v.h }

// A view of the platform is hosted by the window the first time a frame
// shows it, and placed as a web view; once gone, closed or released, it
// leaves the window, which holds no Go value of it.
func TestNativeViewGone(t *testing.T) {
	v := &fakeView{h: 0x1234}
	var gone func()
	native := &testNative{}
	embeds := 0
	show := NewSignal(true)
	tt := NewTester(func() {
		Show(show, func() { NativeView(v).Style(style.Grow(1), style.Radius(8)) })
	}, 200, 100)
	tt.h.plat.embed = func(h uintptr, g func()) platform.WebView {
		if h != 0x1234 {
			t.Errorf("embedded view %#x", h)
		}
		embeds++
		gone = g
		return native
	}
	tt.e.webs().dirty = true
	tt.e.mark(tt.e.root, dirtyPaint)
	tt.Frame()
	if embeds != 1 || len(tt.h.plat.placed) != 1 || tt.h.plat.placed[0].WebView != native {
		t.Fatalf("embedded %d times, placed %+v", embeds, tt.h.plat.placed)
	}
	show.Set(false)
	tt.Frame()
	show.Set(true)
	tt.Frame()
	if embeds != 1 || len(tt.h.plat.placed) != 1 {
		t.Errorf("shown again: embedded %d times, placed %d", embeds, len(tt.h.plat.placed))
	}
	gone()
	tt.Frame()
	if !native.closed || len(tt.h.plat.placed) != 0 || len(tt.e.webs().views) != 0 {
		t.Errorf("a view gone: closed %v, placed %d, kept %d", native.closed, len(tt.h.plat.placed), len(tt.e.webs().views))
	}
}

// TestWebViewScaled shows a web view in a panel scaled by half where the
// panel shows, laid out at its own size, a picture of it.
func TestWebViewScaled(t *testing.T) {
	page := newTestWebView()
	scale := NewSignal(float32(1))
	tt := NewTester(func() {
		Box().Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Position(style.Absolute), style.Left(60), style.Top(50), style.Width(280), style.Height(200),
				style.Pose(style.Transform{Scale: scale.Get(), OriginX: style.Frac(0), OriginY: style.Frac(0)}))
		})).Children(func() {
			WebView(page).Style(style.Grow(1))
		})
	}, 400, 300)
	p, ok := webPlaced(tt, page)
	if !ok || p.Frame != (platform.RectF{X: 60, Y: 50, W: 280, H: 200}) {
		t.Fatalf("unscaled, placed %+v", p)
	}
	scale.Set(0.5)
	tt.Frame()
	p, ok = webPlaced(tt, page)
	if !ok || p.Frame != (platform.RectF{X: 60, Y: 50, W: 140, H: 100}) || p.Width != 280 || p.Height != 200 || p.Clip.W != 140 {
		t.Errorf("scaled by half, placed %+v", p)
	}
}

type testSizedNative struct {
	testNative
	w, h int32
}

func (n *testSizedNative) ContentSize() (int32, int32) { return n.w, n.h }

// When a foreign native view's backing swap chain resizes asynchronously
// after layout, a repaint frame refreshes its placement even when its box
// did not move again.
func TestNativeViewContentSizeChange(t *testing.T) {
	v := &fakeView{h: 0x5678}
	native := &testSizedNative{w: 400, h: 300}
	var el Element
	tt := NewTester(func() {
		el = Box().Style(fill).Children(func() {
			NativeView(v).Style(fill)
		})
	}, 200, 300)
	tt.h.plat.embed = func(h uintptr, _ func()) platform.WebView {
		return native
	}
	tt.e.webs().dirty = true
	tt.e.mark(tt.e.root, dirtyPaint)
	tt.Frame()
	if len(tt.h.plat.placed) != 1 {
		t.Fatalf("initial placed = %d, want 1", len(tt.h.plat.placed))
	}
	tt.h.plat.placed = nil
	// Unchanged ContentSize on repaint does not re-place.
	el.Repaint()
	tt.Frame()
	if tt.h.plat.placed != nil {
		t.Fatalf("unchanged content size re-placed: %+v", tt.h.plat.placed)
	}
	// Resized ContentSize on repaint triggers re-placement.
	native.w, native.h = 200, 300
	el.Repaint()
	tt.Frame()
	if len(tt.h.plat.placed) != 1 || tt.h.plat.placed[0].WebView != native {
		t.Fatalf("after content resize placed = %+v, want 1 placement", tt.h.plat.placed)
	}
}
