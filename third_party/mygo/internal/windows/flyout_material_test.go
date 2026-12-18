//go:build windows && (amd64 || arm64)

package windows

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

var procGetWindowInfo = user32.NewProc("GetWindowInfo")

// framedActive reports whether Windows frames hwnd active (WS_ACTIVECAPTION),
// which is what DWM draws the system backdrop of a window in.
func framedActive(t *testing.T, hwnd uintptr) bool {
	var info struct {
		Size             uint32
		Window, Client   rect
		Style, ExStyle   uint32
		Status           uint32
		BorderX, BorderY uint32
		Atom, Version    uint16
	}
	info.Size = uint32(unsafe.Sizeof(info))
	if r, _, err := procGetWindowInfo.Call(hwnd, uintptr(unsafe.Pointer(&info))); r == 0 {
		t.Fatalf("GetWindowInfo: %v", err)
	}
	return info.Status&1 != 0
}

// TestFlyoutMaterialFramedActive checks that a flyout with a material is
// framed active as it shows, when it is told it is inactive and when its
// material is set, focusable or not, so that DWM draws its backdrop rather
// than the solid fallback (#3555); and that one without stays as told.
func TestFlyoutMaterialFramedActive(t *testing.T) {
	// Windows handles a message sent to a window on the thread that made
	// it: sent from another thread, which a goroutine moves to, it waits
	// for that thread to pump messages, and an idle thread of Go's never
	// does.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	class, _ := syscall.UTF16PtrFromString("STATIC")
	for _, test := range []struct {
		name      string
		material  string
		focusable bool
		framed    bool
	}{
		{"acrylic", "acrylic", true, true},
		{"acrylic, not focusable", "acrylic", false, true},
		{"popover", "popover", false, true},
		{"mica", "mica", true, true},
		{"no material", "", true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			h, _, err := procCreateWindowExW.Call(wsExNoActivate|wsExToolWindow, uintptr(unsafe.Pointer(class)), 0, wsPopup, 0, 0, 100, 100, 0, 0, 0, 0)
			if h == 0 {
				t.Fatalf("CreateWindowEx: %v", err)
			}
			defer procDestroyWindow.Call(h)
			w := &window{hwnd: h, vibrancy: test.material, flyout: platform.Flyout{Focusable: test.focusable},
				opts: &platform.WindowOptions{Flyout: &platform.Flyout{Focusable: test.focusable}}}
			if framedActive(t, h) {
				t.Fatal("a window never activated is framed active")
			}
			shown := windowPos{HWnd: h, Flags: swpShowWindow}
			w.flyoutMessage(wmWindowPosChanged, 0, uintptr(unsafe.Pointer(&shown)))
			if got := framedActive(t, h); got != test.framed {
				t.Errorf("shown: framed active %v, want %v", got, test.framed)
			}
			r, handled := w.flyoutMessage(wmNCActivate, 0, 0)
			if handled != test.framed || handled && r == 0 {
				t.Errorf("WM_NCACTIVATE(FALSE): result %d, handled %v; want it handled %v and to let the activation go", r, handled, test.framed)
			}
			if got := framedActive(t, h); got != test.framed {
				t.Errorf("told inactive: framed active %v, want %v", got, test.framed)
			}
		})
	}

	// SetVibrancy on a flyout shown without a material frames it active.
	h, _, err := procCreateWindowExW.Call(wsExNoActivate|wsExToolWindow, uintptr(unsafe.Pointer(class)), 0, wsPopup, 0, 0, 100, 100, 0, 0, 0, 0)
	if h == 0 {
		t.Fatalf("CreateWindowEx: %v", err)
	}
	defer procDestroyWindow.Call(h)
	w := &window{b: New(), hwnd: h, opts: &platform.WindowOptions{Flyout: &platform.Flyout{}}}
	w.SetVibrancy("acrylic")
	if !framedActive(t, h) {
		t.Error("SetVibrancy(acrylic) left the flyout framed inactive")
	}
}
