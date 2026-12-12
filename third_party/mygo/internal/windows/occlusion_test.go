//go:build windows && (amd64 || arm64)

package windows

import (
	"runtime"
	"slices"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

// TestHiddenWindowOccluded checks that nothing of a hidden window shows
// (Surface.Occluded), and that the content hears as the window hides and
// shows again, by ShowWindow or SetWindowPos, and as one hidden draws its
// first frame, as an app started into its tray icon does.
func TestHiddenWindowOccluded(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hwnd := createWindow(0, "Static", "", wsPopup, -20000, -20000, 100, 100, 0)
	if hwnd == 0 {
		t.Fatal("cannot create a window")
	}
	defer procDestroyWindow.Call(hwnd)
	h := &recordingWindowHandler{}
	b := &Backend{windows: map[uintptr]*window{}, surfaces: map[uintptr]*surface{}}
	w := &window{b: b, h: h, hwnd: hwnd, opts: &platform.WindowOptions{}}
	s := &surface{w: w}
	w.surface = s
	show := func(cmd, flag uintptr) {
		procShowWindow.Call(hwnd, cmd)
		w.message(wmWindowPosChanged, 0, uintptr(unsafe.Pointer(&windowPos{HWnd: hwnd, Flags: uint32(flag)})))
	}
	told := func(want ...platform.SurfaceEventKind) {
		t.Helper()
		var got []platform.SurfaceEventKind
		for _, ev := range h.events {
			got = append(got, ev.Kind)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("events %v, want %v", got, want)
		}
		h.events = nil
	}

	if !s.Occluded() {
		t.Fatal("a window never shown is not occluded")
	}
	s.FirstFrame()
	b.runPosted()
	told(platform.SurfaceHidden)
	if s.unpainted() {
		t.Fatal("a hidden window that drew its first frame draws one more without WM_PAINT")
	}

	show(swShowNoActivate, swpShowWindow)
	told(platform.SurfaceShown)
	if s.Occluded() {
		t.Fatal("a window shown is occluded")
	}
	show(swHide, swpHideWindow)
	told(platform.SurfaceHidden)
	if !s.Occluded() {
		t.Fatal("a window hidden is not occluded")
	}
	show(swHide, swpHideWindow)
	told()
	show(swShowNoActivate, swpShowWindow)
	told(platform.SurfaceShown)
}
