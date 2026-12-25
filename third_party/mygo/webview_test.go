//go:build !js

package mygo

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/fake"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type pageService struct{}

func (pageService) Where(ctx context.Context) string {
	p := CallerPage(ctx)
	id := 0
	if v := p.WebView(); v != nil {
		id = v.w.id
	}
	return fmt.Sprintf("%d %d", CallerWindow(ctx).ID(), id)
}

// webViewWindow creates a window of native UI and a web view in it, which
// the view shows while show is true, and returns them with the fake web
// view, its page loaded.
func webViewWindow(t *testing.T, show *ui.Signal[bool]) (*Window, *WebView, *fake.Surface, *fake.WebView) {
	t.Helper()
	return webViewWindowOpts(t, show, WebViewOptions{})
}

// webViewWindowOpts is webViewWindow for a web view made with opts.
func webViewWindowOpts(t *testing.T, show *ui.Signal[bool], opts WebViewOptions) (*Window, *WebView, *fake.Surface, *fake.WebView) {
	t.Helper()
	view := ui.NewSignalFunc[*WebView](nil, nil)
	w, _, s := contentWindow(t, func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
			ui.Text("Toolbar").Style(style.Height(40))
			ui.Dynamic(func() {
				if v := view.Get(); v != nil && show.Get() {
					ui.WebView(v).Style(style.Grow(1))
				}
			})
		})
	})
	v, err := w.NewWebView(opts)
	if err != nil {
		t.Fatal(err)
	}
	w.Update(func() { view.Set(v) })
	views := s.WebViews()
	if len(views) != 1 {
		t.Fatalf("%d web views", len(views))
	}
	fv := views[0]
	onMain(func() { fv.H.NavigationCommitted("about:blank") })
	page(fv.Window, `{"t":"dom-ready"}`)
	frame(s)
	return w, v, s, fv
}

// setShow shows the web view of webViewWindow or hides it, and draws the
// frame that follows.
func setShow(w *Window, s *fake.Surface, show *ui.Signal[bool], on bool) {
	w.Update(func() { show.Set(on) })
	frame(s)
}

func TestWebViewThemePreferences(t *testing.T) {
	onMain(func() { fb.SetPreferences(platform.Preferences{TextScale: 1.5}) })
	defer onMain(func() { fb.SetPreferences(platform.Preferences{}) })
	show := ui.NewSignal(true)
	_, _, _, fv := webViewWindow(t, show)
	if len(fv.Opts.UserScripts) != 2 || !strings.Contains(fv.Opts.UserScripts[1].Source, `"textScale":1.5`) {
		t.Fatal("web view does not install initial preferences")
	}
	onMain(func() { fb.SetPreferences(platform.Preferences{TextScale: 2}) })
	received(t, fv.Window, func(m map[string]any) bool {
		p, _ := m["p"].(map[string]any)
		return m["n"] == "mygo:preferences" && p["textScale"] == float64(2)
	})
	// The web view's next documents start with the new ones.
	src := onMainValue(func() string { return fv.Opts.UserScripts[1].Source })
	if !strings.Contains(src, `"textScale":2`) {
		t.Errorf("web view's preferences script after a change = %s", src)
	}
}

// TestWebViewTabFocus passes the page's Tab behavior to a web view: every
// control by default, Safari's text fields only when asked for.
func TestWebViewTabFocus(t *testing.T) {
	w, _, s := contentWindow(t, func() {})
	if _, err := w.NewWebView(WebViewOptions{Page: PageOptions{SafariTabFocus: true}}); err != nil {
		t.Fatal(err)
	}
	if views := s.WebViews(); len(views) != 1 || views[0].Opts.TabFocusesLinks {
		t.Errorf("web views %d: SafariTabFocus not applied", len(views))
	}
	if _, err := w.NewWebView(WebViewOptions{}); err != nil {
		t.Fatal(err)
	}
	if views := s.WebViews(); len(views) != 2 || !views[1].Opts.TabFocusesLinks {
		t.Error("Tab reaches every control by default")
	}
}

// TestWebViewFocusBeforeShown focuses a web view that does not show yet,
// which takes the keyboard once it does, that time alone, and not when
// another web view was focused since.
func TestWebViewFocusBeforeShown(t *testing.T) {
	show := ui.NewSignal(false)
	w, v, s, fv := webViewWindow(t, show)
	focused := func() bool {
		onMain(func() {}) // what the frame posted ran
		return fv.Focused
	}
	v.Focus()
	frame(s)
	if focused() {
		t.Fatal("a web view that does not show took the keyboard")
	}
	setShow(w, s, show, true)
	if !focused() {
		t.Error("a web view focused before it showed has no keyboard once it shows")
	}
	setShow(w, s, show, false)
	setShow(w, s, show, true)
	if focused() {
		t.Error("the web view took the keyboard again as it came back")
	}

	setShow(w, s, show, false)
	v.Focus()
	other, err := w.NewWebView(WebViewOptions{})
	if err != nil {
		t.Fatal(err)
	}
	other.Focus()
	setShow(w, s, show, true)
	if focused() {
		t.Error("the web view took the keyboard, though another was focused after it")
	}
}

// TestWebViewScrollToContainer passes ScrollToContainer to the backend,
// off unless asked for.
func TestWebViewScrollToContainer(t *testing.T) {
	w, _, s := contentWindow(t, func() {})
	for _, on := range []bool{true, false} {
		if _, err := w.NewWebView(WebViewOptions{ScrollToContainer: on}); err != nil {
			t.Fatal(err)
		}
	}
	if views := s.WebViews(); len(views) != 2 || !views[0].Opts.ScrollToContainer || views[1].Opts.ScrollToContainer {
		t.Error("ScrollToContainer did not reach the backend as asked")
	}
}

// TestWebViewPictureInPicture passes PictureInPicture to a web view, whose
// page moves its video into picture in picture.
func TestWebViewPictureInPicture(t *testing.T) {
	w, _, s := contentWindow(t, func() {})
	v, err := w.NewWebView(WebViewOptions{Page: PageOptions{PictureInPicture: true}})
	if err != nil {
		t.Fatal(err)
	}
	if views := s.WebViews(); len(views) != 1 || !views[0].Opts.PictureInPicture {
		t.Fatalf("web views %d: PictureInPicture not applied", len(views))
	}
	v.Page().TogglePictureInPicture()
	if !v.Page().IsPictureInPictureActive() {
		t.Error("TogglePictureInPicture did not reach the web view")
	}
}

// TestPageGestures passes SwipeNavigation and PinchZoom to the backend for
// a window's page and a web view's, both off unless asked for.
func TestPageGestures(t *testing.T) {
	gestures := PageOptions{SwipeNavigation: true, PinchZoom: true}
	_, fw := testWindow(t, WindowOptions{})
	if o := fw.Opts; o.SwipeNavigation || o.PinchZoom {
		t.Errorf("a window's page swipes %v and pinches %v by default", o.SwipeNavigation, o.PinchZoom)
	}
	_, fw = testWindow(t, WindowOptions{Page: gestures})
	if o := fw.Opts; !o.SwipeNavigation || !o.PinchZoom {
		t.Errorf("a window's page asked to swipes %v and pinches %v", o.SwipeNavigation, o.PinchZoom)
	}
	_, fw = testWindow(t, WindowOptions{Page: PageOptions{PinchZoom: true}})
	if o := fw.Opts; o.SwipeNavigation || !o.PinchZoom {
		t.Errorf("a window's page asked to pinch swipes %v and pinches %v", o.SwipeNavigation, o.PinchZoom)
	}

	w, _, s := contentWindow(t, func() {})
	if _, err := w.NewWebView(WebViewOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.NewWebView(WebViewOptions{Page: gestures}); err != nil {
		t.Fatal(err)
	}
	views := s.WebViews()
	if len(views) != 2 {
		t.Fatalf("%d web views", len(views))
	}
	if o := views[0].Opts; o.SwipeNavigation || o.PinchZoom {
		t.Errorf("a web view swipes %v and pinches %v by default", o.SwipeNavigation, o.PinchZoom)
	}
	if o := views[1].Opts; !o.SwipeNavigation || !o.PinchZoom {
		t.Errorf("a web view asked to swipes %v and pinches %v", o.SwipeNavigation, o.PinchZoom)
	}
}

// TestPageZoomControl passes ZoomControl to the backend for a window's
// page and a web view's, off unless asked for.
func TestPageZoomControl(t *testing.T) {
	_, fw := testWindow(t, WindowOptions{})
	if fw.Opts.ZoomControl {
		t.Error("the user zooms a window's page by default")
	}
	_, fw = testWindow(t, WindowOptions{Page: PageOptions{ZoomControl: true}})
	if !fw.Opts.ZoomControl {
		t.Error("a window's page asked for ZoomControl, which the backend did not get")
	}

	w, _, s := contentWindow(t, func() {})
	if _, err := w.NewWebView(WebViewOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.NewWebView(WebViewOptions{Page: PageOptions{ZoomControl: true}}); err != nil {
		t.Fatal(err)
	}
	views := s.WebViews()
	if len(views) != 2 {
		t.Fatalf("%d web views", len(views))
	}
	if views[0].Opts.ZoomControl {
		t.Error("the user zooms a web view by default")
	}
	if !views[1].Opts.ZoomControl {
		t.Error("a web view asked for ZoomControl, which the backend did not get")
	}
}

func TestWebViewNeedsContent(t *testing.T) {
	w, _ := testWindow(t, WindowOptions{})
	if _, err := w.NewWebView(WebViewOptions{}); !errors.Is(err, errNoContent) {
		t.Errorf("a web view in a window showing a page: %v", err)
	}
	c, _, _ := contentWindow(t, func() {})
	if _, err := c.NewWebView(WebViewOptions{BackgroundColor: "nope"}); err == nil {
		t.Error("a bad background color made a web view")
	}
}

// The view places the web view, which hides when not built and keeps its
// page; Destroy and closing the window close it.
func TestWebViewPlaced(t *testing.T) {
	show := ui.NewSignal(true)
	w, v, s, fv := webViewWindow(t, show)
	if v.Window() != w || v.Page().Window() != w || v.Page().WebView() != v || w.Page() != nil {
		t.Error("the web view's window or page")
	}
	if !fv.Shown || fv.Placement.Frame.Y != 40 || fv.Placement.Frame.H != 160 || fv.Placement.Frame.W != 300 {
		t.Fatalf("placed %+v, shown %v", fv.Placement, fv.Shown)
	}
	if s.WebViewAt(150, 100) != fv || s.WebViewAt(150, 20) != nil {
		t.Error("the pointer goes to the web view where it is not, or not where it is")
	}
	setShow(w, s, show, false)
	if fv.Shown || fv.IsClosed() {
		t.Errorf("a web view not built: shown %v, closed %v", fv.Shown, fv.IsClosed())
	}
	setShow(w, s, show, true)
	if !fv.Shown {
		t.Error("the web view built again does not show")
	}
	v.Destroy()
	if !v.IsDestroyed() || !fv.IsClosed() || len(s.WebViews()) != 0 {
		t.Error("Destroy left the web view")
	}
	frame(s)
	if fv.Shown {
		t.Error("a destroyed web view shows")
	}

	// Closing the window closes its web views.
	w2, v2, _, fv2 := webViewWindow(t, show)
	w2.Destroy()
	if !v2.IsDestroyed() || !fv2.IsClosed() {
		t.Error("closing the window left its web view")
	}
}

func TestWebViewLocalClosesOnUnmount(t *testing.T) {
	owner := ui.NewSignalFunc[*Window](nil, nil)
	mounted, hidden := ui.NewSignal(true), ui.NewSignal(false)
	var view *WebView
	var createErr error
	w, _, s := contentWindow(t, func() {
		ui.Dynamic(func() {
			win := owner.Get()
			if win == nil || !mounted.Get() {
				return
			}
			// The component makes its web view, and destroys it as it goes.
			view, createErr = win.NewWebView(WebViewOptions{})
			v := view
			ui.OnCleanup(func() { v.Destroy() })
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Hidden(hidden).Children(func() {
				ui.WebView(v).Style(style.Grow(1))
			})
		})
	})
	draw := func(change func()) {
		w.Update(change)
		frame(s)
	}
	draw(func() { owner.Set(w) })
	if createErr != nil {
		t.Fatal(createErr)
	}
	views := s.WebViews()
	if len(views) != 1 || !views[0].Shown {
		t.Fatalf("want a visible web view, got %d web views", len(views))
	}
	native := views[0]

	draw(func() { hidden.Set(true) })
	if native.Shown || native.IsClosed() || view.IsDestroyed() {
		t.Fatal("a hidden web view should keep its page")
	}
	draw(func() { hidden.Set(false) })
	if views := s.WebViews(); len(views) != 1 || views[0] != native || !native.Shown {
		t.Fatal("showing the element again should reuse the web view")
	}
	draw(func() { mounted.Set(false) })
	if !native.IsClosed() || !view.IsDestroyed() || len(s.WebViews()) != 0 {
		t.Fatal("removing the element should close its local web view")
	}
}

func TestWebViewRuntimeName(t *testing.T) {
	w := NewWindow(WindowOptions{Hidden: true})
	t.Cleanup(w.Destroy)
	_, _, _, view := webViewWindowOpts(t, ui.NewSignal(true), WebViewOptions{
		Page: PageOptions{RuntimeName: "desktop"},
	})
	if !strings.Contains(view.Opts.UserScripts[0].Source, `"runtimeName":"desktop"`) {
		t.Error("the web view did not get its own runtime name")
	}
	if strings.Contains(fakeWindow(w).Opts.UserScripts[0].Source, `"runtimeName":`) {
		t.Error("the default bridge should omit the runtime name")
	}
}

// The web view's page calls Go as a window's does, with its window and its
// page as callers, and hears events emitted to its window.
func TestWebViewPage(t *testing.T) {
	bindForTest(t, "Pages", pageService{})
	ev := newEventForTest[string](t, "webview-test")
	show := ui.NewSignal(true)
	w, v, _, fv := webViewWindow(t, show)
	if src := fv.Opts.UserScripts[0].Source; !strings.Contains(src, fmt.Sprintf(`"windowId":%d`, w.ID())) {
		t.Errorf("the bridge does not have the window's id: %s", src)
	}
	m := call(t, fv.Window, 1, "Pages.Where")
	if m["ok"] != true || m["v"] != fmt.Sprintf("%d %d", w.ID(), v.w.id) {
		t.Errorf("Pages.Where: %v", m)
	}
	if err := ev.Emit(w, "to the window"); err != nil {
		t.Fatal(err)
	}
	received(t, fv.Window, func(m map[string]any) bool { return m["t"] == "event" && m["p"] == "to the window" })
	if err := ev.EmitPage(v.Page(), "to the page"); err != nil {
		t.Fatal(err)
	}
	received(t, fv.Window, func(m map[string]any) bool { return m["t"] == "event" && m["p"] == "to the page" })
	if err := ev.Broadcast("to all"); err != nil {
		t.Fatal(err)
	}
	received(t, fv.Window, func(m map[string]any) bool { return m["t"] == "event" && m["p"] == "to all" })
	// window.close() in the page leaves the window open.
	onMain(func() { fv.H.ClosedByPage() })
	if w.IsDestroyed() {
		t.Error("the page of a web view closed its window")
	}
	// The page's methods reach the web view.
	if err := v.Page().LoadURL("https://example.com/"); err != nil {
		t.Fatal(err)
	}
	if got := v.Page().URL(); got != "https://example.com/" {
		t.Errorf("URL %q", got)
	}
	fv.SetProcessID(31)
	if got := v.Page().ProcessID(); got != 31 {
		t.Errorf("ProcessID %d, want 31", got)
	}
	fv.SetGPUProcessID(32)
	if got := v.Page().GPUProcessID(); got != 32 {
		t.Errorf("GPUProcessID %d, want 32", got)
	}
	v.Page().SetAudioMuted(true)
	if !fv.IsAudioMuted() || !v.Page().IsAudioMuted() {
		t.Errorf("SetAudioMuted: the web view's %v, the page's %v", fv.IsAudioMuted(), v.Page().IsAudioMuted())
	}
	var audible []bool
	v.Page().OnAudibleChanged(func(a bool) { audible = append(audible, a) })
	onMain(func() { fv.SetAudible(true) })
	if !v.Page().IsAudible() || !slices.Equal(audible, []bool{true}) {
		t.Errorf("a web view playing: IsAudible %v, changes %v", v.Page().IsAudible(), audible)
	}
	var muted []CaptureState
	v.Page().OnCaptureStateChanged(func(_ CaptureKind, s CaptureState) { muted = append(muted, s) })
	onMain(func() { fv.SetCapture(platform.CaptureMicrophone, platform.CaptureActive) })
	v.Page().SetCaptureState(CaptureMicrophone, CaptureMuted)
	if got := v.Page().CaptureState(CaptureMicrophone); got != CaptureMuted || !slices.Equal(muted, []CaptureState{CaptureActive, CaptureMuted}) {
		t.Errorf("a web view's microphone muted: CaptureState %d, changes %v", got, muted)
	}
}

// SetBackgroundColor fills the web view, not its window, and one in
// light-dark follows the appearance.
func TestWebViewSetBackgroundColor(t *testing.T) {
	show := ui.NewSignal(true)
	_, v, _, fv := webViewWindow(t, show)
	fw := fb.Windows()[len(fb.Windows())-1]
	background := func() (web, win platform.Color) {
		onMain(func() { web, win = fv.Background, fw.Background })
		return
	}
	if err := v.SetBackgroundColor("#102030"); err != nil {
		t.Fatal(err)
	}
	if web, win := background(); web != (platform.Color{R: 0x10, G: 0x20, B: 0x30, A: 0xff}) || win != (platform.Color{}) {
		t.Errorf("background %v, window's %v", web, win)
	}
	if err := v.SetBackgroundColor("light-dark(#fff, #000)"); err != nil {
		t.Fatal(err)
	}
	Theme.SetSource(ThemeDark)
	defer Theme.SetSource(ThemeSystem)
	if web, _ := background(); web != (platform.Color{A: 0xff}) {
		t.Errorf("dark background %v", web)
	}
	if err := v.SetBackgroundColor("nope"); err == nil {
		t.Error("SetBackgroundColor accepted an invalid color")
	}
	v.Destroy()
	if err := v.SetBackgroundColor("#fff"); err != nil {
		t.Errorf("SetBackgroundColor of a destroyed web view: %v", err)
	}
}

// A press on the web view takes the focus from the content, which hears
// of it as a press outside its popovers.
func TestWebViewPress(t *testing.T) {
	view := ui.NewSignalFunc[*WebView](nil, nil)
	open := ui.NewSignal(false)
	typed := ui.NewSignal("")
	w, _, s := contentWindow(t, func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
			menu := ui.Button("Menu").Style(style.Height(30)).OnClick(func() { open.Set(true) })
			ui.Popover(menu, open, func(ui.Element) { ui.Text("Item") })
			ui.TextInput(typed).Label("Name")
			ui.Dynamic(func() {
				if v := view.Get(); v != nil {
					ui.WebView(v).Style(style.Grow(1))
				}
			})
		})
	})
	v, err := w.NewWebView(WebViewOptions{})
	if err != nil {
		t.Fatal(err)
	}
	fv := s.WebViews()[0]
	w.Update(func() { view.Set(v) })
	frame(s)
	onMain(func() {
		s.Press(30, 15) // the menu button
		s.Frame()
	})
	if !onMainValue(open.Peek) {
		t.Fatal("the popover did not open")
	}
	var pressed *fake.WebView
	onMain(func() {
		pressed = s.Press(150, 180)
		s.Frame()
	})
	if pressed != fv || !fv.Focused || onMainValue(open.Peek) {
		t.Errorf("a press on the page: web view %v, focused %v, popover open %v", pressed, fv.Focused, onMainValue(open.Peek))
	}
}

// A rounded web view in a scaled panel: the backend gets the page's
// corners and the size it lays out at, scaled as the panel is, and the
// page takes no press where its corners cut it off.
func TestWebViewRoundedScaled(t *testing.T) {
	view := ui.NewSignalFunc[*WebView](nil, nil)
	scale := ui.NewSignal(float32(1))
	w, _, s := contentWindow(t, func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Position(style.Absolute), style.Left(30), style.Top(20), style.Width(240), style.Height(160), style.Scale(scale.Get()))
			})).Children(func() {
				ui.Dynamic(func() {
					if v := view.Get(); v != nil {
						ui.WebView(v).Style(style.Grow(1), style.Radius(20))
					}
				})
			})
		})
	})
	v, err := w.NewWebView(WebViewOptions{})
	if err != nil {
		t.Fatal(err)
	}
	fv := s.WebViews()[0]
	w.Update(func() { view.Set(v) })
	for _, k := range []float32{1, 0.9, 0.75, 0.6} {
		w.Update(func() { scale.Set(k) })
		frame(s)
		p := fv.Placement
		if !fv.Shown || p.Width != 240 || p.Height != 160 || p.Radii != [4]float64{20, 20, 20, 20} {
			t.Fatalf("scaled %v: placed %+v: want the page 240 by 160, its corners 20", k, p)
		}
		if sx, sy := p.Scale(); math.Abs(sx-float64(k)) > 1e-2 || math.Abs(sy-float64(k)) > 1e-2 {
			t.Errorf("scaled %v: the backend scales the page by %v, %v", k, sx, sy)
		}
		f := p.Frame
		if s.WebViewAt(150, 100) != fv || s.WebViewAt(f.X+2, f.Y+2) != nil || s.WebViewAt(f.X+f.W-2, f.Y+f.H-2) != nil {
			t.Errorf("scaled %v: the page takes the pointer outside its corners, or not inside them", k)
		}
		var pressed *fake.WebView
		onMain(func() { pressed = s.Press(f.X+2, f.Y+f.H-2) })
		if pressed != nil {
			t.Errorf("scaled %v: a press in a corner cut off went to the page", k)
		}
	}
}

// TestWebViewUnhandledKeys passes the keys a web view's page leaves
// unhandled to the native UI, as if the web view's element had the focus:
// the key handlers of the elements around it and the window's shortcuts
// see them, those of other elements do not, and a native text input that
// had the focus types none of them.
func TestWebViewUnhandledKeys(t *testing.T) {
	view := ui.NewSignalFunc[*WebView](nil, nil)
	var got []string
	name := ui.NewSignal("ab")
	w, _, s := contentWindow(t, func() {
		ui.Shortcut(ui.Cmd, ui.KeyK, func() { got = append(got, "window Cmd+K") })
		ui.Shortcut(0, ui.KeyEscape, func() { got = append(got, "window Escape") })
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
			ui.Column().Style(style.Width(100)).Children(func() {
				ui.TextInput(name).Label("Name")
			}).OnKey(func(k ui.KeyEvent) bool {
				if k.Key == ui.KeyJ && k.Mods == 0 {
					got = append(got, "list J")
					return true
				}
				return false
			})
			ui.Column().Style(style.Grow(1)).Children(func() {
				ui.Dynamic(func() {
					if v := view.Get(); v != nil {
						ui.WebView(v).Style(style.Grow(1))
					}
				})
			}).OnKey(func(k ui.KeyEvent) bool {
				if k.Key == ui.KeyK && k.Mods == 0 {
					got = append(got, "reader K")
					return true
				}
				return false
			})
		})
	})
	v, err := w.NewWebView(WebViewOptions{})
	if err != nil {
		t.Fatal(err)
	}
	fv := s.WebViews()[0]
	w.Update(func() { view.Set(v) })
	frame(s)
	keys := func(press func()) []string {
		t.Helper()
		got = nil
		onMain(press)
		frame(s)
		return got
	}
	if pressed := onMainValue(func() *fake.WebView { return s.Press(200, 100) }); pressed != fv {
		t.Fatal("the press did not reach the page")
	}
	if g := keys(func() { fv.UnhandledKey(0, platform.KeyK) }); !slices.Equal(g, []string{"reader K"}) {
		t.Errorf("K the page left: %q, want the handler of the element around the web view", g)
	}
	if g := keys(func() { fv.UnhandledKey(platform.Modifiers(ui.Cmd), platform.KeyK) }); !slices.Equal(g, []string{"window Cmd+K"}) {
		t.Errorf("Cmd+K the page left: %q, want the window's shortcut", g)
	}
	if g := keys(func() { fv.UnhandledKey(0, platform.KeyJ) }); len(g) != 0 {
		t.Errorf("J the page left: %q, want no handler of an element beside the web view", g)
	}
	if g := keys(func() { fv.UnhandledKey(0, platform.KeyTab) }); len(g) != 0 {
		t.Errorf("Tab the page left: %q, want it the page's", g)
	}

	// The page took the keyboard without a press, as WebView.Focus gives
	// it, while a native text input had the focus: the input takes none
	// of the page's keys.
	onMain(func() {
		s.Press(50, 10)
		s.Frame()
	})
	v.Focus()
	if g := keys(func() { fv.UnhandledKey(0, platform.KeyBackspace) }); len(g) != 0 || onMainValue(name.Peek) != "ab" {
		t.Errorf("Backspace the page left: shortcuts %q, the native input holds %q", g, onMainValue(name.Peek))
	}
	if g := keys(func() { fv.UnhandledKey(0, platform.KeyEscape) }); !slices.Equal(g, []string{"window Escape"}) {
		t.Errorf("Escape the page left: %q, want the window's shortcut", g)
	}
	// A web view the view no longer shows gives the content no key.
	v.Destroy()
	frame(s)
	if g := keys(func() { fv.UnhandledKey(platform.Modifiers(ui.Cmd), platform.KeyK) }); len(g) != 0 {
		t.Errorf("a key of a destroyed web view's page: %q", g)
	}
}
