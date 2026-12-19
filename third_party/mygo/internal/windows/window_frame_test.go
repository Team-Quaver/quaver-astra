//go:build windows && (amd64 || arm64)

package windows

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

func TestWindowRedirectionBitmap(t *testing.T) {
	build := windowsBuild
	t.Cleanup(func() { windowsBuild = build })
	for _, test := range []struct {
		name        string
		build       uint32
		opts        platform.WindowOptions
		hiddenTitle bool
		composes    bool
		want        bool
		wantCompose bool
	}{
		{name: "opaque web page", build: 19045},
		{name: "opaque native UI", build: 19045, opts: platform.WindowOptions{Surface: true}},
		{name: "transparent web page on Windows 10", build: 19045, opts: platform.WindowOptions{Transparent: true}, want: true},
		{name: "transparent web page on Windows 11", build: 22621, opts: platform.WindowOptions{Transparent: true}, want: true},
		{name: "transparent hidden title bar", build: 19045, opts: platform.WindowOptions{Transparent: true}, hiddenTitle: true, want: true},
		{name: "native UI without composition", build: 19045, opts: platform.WindowOptions{Transparent: true, Surface: true}, wantCompose: true},
		{name: "native UI with composition", build: 19045, opts: platform.WindowOptions{Transparent: true, Surface: true}, composes: true, want: true, wantCompose: true},
		{name: "flyout without composition", build: 19045, opts: platform.WindowOptions{Flyout: &platform.Flyout{}}, wantCompose: true},
		{name: "flyout with composition", build: 19045, opts: platform.WindowOptions{Flyout: &platform.Flyout{}}, composes: true, want: true, wantCompose: true},
		{name: "material on Windows 10", build: 19045, opts: platform.WindowOptions{Vibrancy: "mica"}},
		{name: "material on Windows 11", build: 22621, opts: platform.WindowOptions{Vibrancy: "mica"}, want: true},
		{name: "material controls without composition", build: 22621, opts: platform.WindowOptions{Vibrancy: "mica"}, hiddenTitle: true, wantCompose: true},
		{name: "material controls with composition", build: 22621, opts: platform.WindowOptions{Vibrancy: "mica"}, hiddenTitle: true, composes: true, want: true, wantCompose: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			windowsBuild = func() uint32 { return test.build }
			w := &window{opts: &test.opts, hiddenTitleBar: test.hiddenTitle}
			calls := 0
			compose := func() *composition {
				calls++
				if test.composes {
					return &composition{}
				}
				return nil
			}
			if got := w.needsNoRedirect(compose); got != test.want {
				t.Errorf("needsNoRedirect = %v, want %v", got, test.want)
			}
			wantCalls := 0
			if test.wantCompose {
				wantCalls = 1
			}
			if calls != wantCalls {
				t.Errorf("composition initialized %d times, want %d", calls, wantCalls)
			}
		})
	}
}

// TestTransparentWindowSuppressesNativeFramePainting checks which windows
// paint no frame of DWM or GDI over their content: transparent, frameless,
// shadowless ones, showing a page or native UI (#3010).
func TestTransparentWindowSuppressesNativeFramePainting(t *testing.T) {
	for _, test := range []struct {
		name        string
		transparent bool
		frameless   bool
		shadow      bool
		surface     bool
		vibrancy    string
		handled     bool
	}{
		{"transparent frameless web page", true, true, false, false, "", true},
		{"opaque frameless window", false, true, false, false, "", false},
		{"transparent framed window", true, false, false, false, "", false},
		{"transparent window with shadow", true, true, true, false, "", false},
		{"transparent native UI", true, true, false, true, "", true},
		{"transparent native UI with shadow", true, true, true, true, "", false},
		{"transparent material window", true, true, false, false, "acrylic", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			w := &window{
				b:         New(),
				opts:      &platform.WindowOptions{Transparent: test.transparent, Surface: test.surface},
				frameless: test.frameless,
				shadow:    test.shadow,
				vibrancy:  test.vibrancy,
				minW:      640,
				minH:      140,
				maxW:      1400,
				maxH:      360,
			}
			for _, message := range []struct {
				id   uint32
				want uintptr
			}{{wmNCPaint, 0}, {wmNCActivate, 1}} {
				result, handled := w.message(message.id, 0, 0)
				if handled != test.handled || handled && result != message.want {
					t.Fatalf("message %#x: result=%d handled=%v", message.id, result, handled)
				}
			}
			if w.minW != 640 || w.minH != 140 || w.maxW != 1400 || w.maxH != 360 {
				t.Fatal("frame painting changed the sizing constraints")
			}
		})
	}
}

// TestFramelessWindowDrawingAll checks which windows are popups, without
// the caption Windows gives overlapped windows and the size it keeps for
// it, and which panels keep Windows 11's rounded corners.
func TestFramelessWindowDrawingAll(t *testing.T) {
	for _, test := range []struct {
		name   string
		opts   platform.WindowOptions
		popup  bool
		rounds bool
	}{
		{name: "frameless, shadowless, fixed", opts: platform.WindowOptions{Frameless: true}, popup: true},
		{name: "panel drawing all", opts: platform.WindowOptions{Frameless: true, Panel: true}, popup: true},
		{name: "panel with a shadow", opts: platform.WindowOptions{Frameless: true, Panel: true, HasShadow: true}, rounds: true},
		{name: "resizable panel", opts: platform.WindowOptions{Frameless: true, Panel: true, Resizable: true}, rounds: true},
		{name: "framed panel", opts: platform.WindowOptions{Panel: true}, rounds: true},
		{name: "frameless with a shadow", opts: platform.WindowOptions{Frameless: true, HasShadow: true}},
		{name: "frameless, resizable", opts: platform.WindowOptions{Frameless: true, Resizable: true}},
		{name: "rounded frameless", opts: platform.WindowOptions{Frameless: true, CornerRadius: 12}, rounds: true},
		{name: "rounded panel", opts: platform.WindowOptions{Frameless: true, Panel: true, CornerRadius: 12}, rounds: true},
		{name: "framed", opts: platform.WindowOptions{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			w := &window{opts: &test.opts, frameless: test.opts.Frameless, shadow: test.opts.HasShadow}
			style, _ := w.styles()
			if popup := style&wsPopup != 0; popup != test.popup || popup && style&wsCaption != 0 {
				t.Errorf("style %#x: popup %v, want %v, without a caption", style, popup, test.popup)
			}
			if rounds := w.roundsCorners(test.opts.Resizable); rounds != test.rounds {
				t.Errorf("rounds corners %v, want %v", rounds, test.rounds)
			}
		})
	}
}

// TestFrameBorder checks which windows give the visible pixel of their
// borders to their client area on Windows 10, where DWM draws it as a
// white line while the window is active: resizable ones without a
// caption, frameless (#916) or with a hidden title bar (#3197).
// TestFrameCalcSize checks the client area frameCalcSize gives a window
// without a caption: on Windows 10 all of a resizable one, borders
// included, whose line DWM draws along their inner edge otherwise (#3528),
// with their width kept for the side edges; on Windows 11 all but the
// borders, which resize it outside, and a pixel at the top of a hidden
// title bar. Flyouts keep their borders, and windows that do not resize
// have none.
func TestFrameCalcSize(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := registerClasses(); err != nil {
		t.Fatal(err)
	}
	build := windowsBuild
	t.Cleanup(func() { windowsBuild = build })
	frame := rect{100, 100, 500, 400}
	for _, test := range []struct {
		name      string
		build     uint32
		w         window
		resizable bool
		whole     bool  // the client area is the whole window
		top       int32 // with sideBorders, how far below the window's top it starts
		inset     bool  // frameInset is set
	}{
		{name: "frameless", build: 19045, w: window{frameless: true}, resizable: true, whole: true, inset: true},
		{name: "hidden title bar", build: 19045, w: window{hiddenTitleBar: true}, resizable: true, whole: true, inset: true},
		{name: "fixed hidden title bar", build: 19045, w: window{hiddenTitleBar: true}, whole: true},
		{name: "flyout", build: 19045, w: window{frameless: true, opts: &platform.WindowOptions{Flyout: &platform.Flyout{}}}, resizable: true},
		{name: "frameless on Windows 11", build: 22621, w: window{frameless: true}, resizable: true},
		{name: "hidden title bar on Windows 11", build: 22621, w: window{hiddenTitleBar: true}, resizable: true, top: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			windowsBuild = func() uint32 { return test.build }
			style := uint32(wsOverlappedWindow)
			if !test.resizable {
				style &^= wsThickFrame
			}
			w := test.w
			if w.opts == nil {
				w.opts = &platform.WindowOptions{}
			}
			if w.hwnd = createWindow(0, appClass, "", style, frame.Left, frame.Top, frame.Right-frame.Left, frame.Bottom-frame.Top, 0); w.hwnd == 0 {
				t.Fatal("cannot create the window")
			}
			defer procDestroyWindow.Call(w.hwnd)
			// As Windows sends it: DefWindowProc leaves the rectangle as it
			// is without the window's position.
			params := ncCalcSizeParams{Pos: &windowPos{}}
			params.Rgrc[0] = frame
			w.frameCalcSize(1, uintptr(unsafe.Pointer(&params)))
			got := params.Rgrc[0]
			if test.whole {
				if got != frame {
					t.Errorf("client area %v, want the whole window %v", got, frame)
				}
			} else if b := got.Left - frame.Left; b <= 0 || got.Right != frame.Right-b || got.Bottom != frame.Bottom-b || got.Top != frame.Top+test.top {
				t.Errorf("client area %v in the window %v, want its borders at the left, right and bottom, and %d pixels at the top", got, frame, test.top)
			}
			if (w.frameInset > 0) != test.inset {
				t.Errorf("frameInset = %d, want it set: %v", w.frameInset, test.inset)
			}
		})
	}
}
