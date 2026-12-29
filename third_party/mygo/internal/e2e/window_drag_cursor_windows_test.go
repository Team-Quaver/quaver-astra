//go:build windows && (amd64 || arm64)

package e2e

import (
	"sync/atomic"
	"syscall"
	"testing"
	"unsafe"

	"github.com/egoist/mygo"
	win "github.com/egoist/mygo/internal/windows"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type winCursorInfo struct {
	cbSize  uint32
	flags   uint32
	hCursor uintptr
	ptX     int32
	ptY     int32
}

type winPoint struct {
	x, y int32
}

type winGUIThreadInfo struct {
	cbSize        uint32
	flags         uint32
	hwndActive    uintptr
	hwndFocus     uintptr
	hwndCapture   uintptr
	hwndMenuOwner uintptr
	hwndMoveSize  uintptr
	hwndCaret     uintptr
	rcCaret       [4]int32
}

func currentWinCursor() uintptr {
	var ci winCursorInfo
	ci.cbSize = uint32(unsafe.Sizeof(ci))
	syscall.NewLazyDLL("user32.dll").NewProc("GetCursorInfo").Call(uintptr(unsafe.Pointer(&ci)))
	return ci.hCursor
}

func loadWinCursor(id uintptr) uintptr {
	h, _, _ := syscall.NewLazyDLL("user32.dll").NewProc("LoadCursorW").Call(0, id)
	return h
}

func guiThreadInfoFor(hwnd uintptr) winGUIThreadInfo {
	user32 := syscall.NewLazyDLL("user32.dll")
	tid, _, _ := user32.NewProc("GetWindowThreadProcessId").Call(hwnd, 0)
	var info winGUIThreadInfo
	info.cbSize = uint32(unsafe.Sizeof(info))
	user32.NewProc("GetGUIThreadInfo").Call(tid, uintptr(unsafe.Pointer(&info)))
	return info
}

func dragFullWindowsEnabled() bool {
	const spiGetDragFullWindows = 0x0026
	var on int32
	syscall.NewLazyDLL("user32.dll").NewProc("SystemParametersInfoW").Call(spiGetDragFullWindows, 0, uintptr(unsafe.Pointer(&on)), 0)
	return on != 0
}

// TestDragWindowKeepsCursor verifies that dragging a frameless native UI
// window by a DragWindow handle styled with CursorMove preserves the move
// cursor throughout Windows's modal move loop, restores hover on release, and
// returns to the default arrow when moving off the handle (issue #4790).
func TestDragWindowKeepsCursor(t *testing.T) {
	const (
		idcArrow      = 32512
		idcSizeAll    = 32646
		guiInMoveSize = 0x0002
		mouseMove     = 0x0001
		leftDown      = 0x0002
		leftUp        = 0x0004
		mouseAbsolute = 0x8000
	)
	arrowCur := loadWinCursor(idcArrow)
	moveCur := loadWinCursor(idcSizeAll)
	if arrowCur == 0 || moveCur == 0 || arrowCur == moveCur {
		t.Fatalf("unexpected standard cursor handles: arrow=%#x move=%#x", arrowCur, moveCur)
	}

	var frames, hovered atomic.Int32
	w := newWindow(t, mygo.WindowOptions{
		Title: "Drag cursor", X: 120, Y: 120, Width: 340, Height: 170,
		Frameless: true, Panel: true,
		DisableMaximize: true, DisableResize: true,
		Content: ui.View(func() {
			ui.Column().Style(s.Width(340), s.Height(170)).Draw(countFrames(&frames)).Children(func() {
				ui.Box().Style(s.Width(340), s.Height(54), s.Cursor(s.CursorMove)).
					DragWindow().
					OnHover(func(in bool) {
						if in {
							hovered.Store(1)
						} else {
							hovered.Store(0)
						}
					}).
					Children(func() {
						ui.Text("Drag this area")
					})
				ui.Text("Ordinary content")
			})
		}),
	})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	w.Focus()
	requireForeground(t, w)
	eventually(t, "the window focused", w.IsFocused)

	eventually(t, "move cursor on hover over drag handle", func() bool {
		mygo.RunOnMain(func() { win.TestInputMove(w.NativeHandle(), 170, 27) })
		return hovered.Load() == 1 && currentWinCursor() == moveCur
	})

	var moves atomic.Int32
	var wrongCursor atomic.Uintptr
	w.OnMove(func() {
		if c := currentWinCursor(); c != moveCur {
			wrongCursor.CompareAndSwap(0, c)
		}
		moves.Add(1)
	})

	hwnd := w.NativeHandle()
	start := w.Bounds()
	fullDrag := dragFullWindowsEnabled()

	user32 := syscall.NewLazyDLL("user32.dll")
	mouseEvent := user32.NewProc("mouse_event")
	getCursorPos := user32.NewProc("GetCursorPos")
	getSystemMetrics := user32.NewProc("GetSystemMetrics")

	var base winPoint
	getCursorPos.Call(uintptr(unsafe.Pointer(&base)))
	moveAbs := func(x, y int32) {
		sw, _, _ := getSystemMetrics.Call(0) // SM_CXSCREEN
		sh, _, _ := getSystemMetrics.Call(1) // SM_CYSCREEN
		if sw < 2 || sh < 2 {
			return
		}
		nx := (int64(x)*65535 + int64(sw)/2) / int64(sw-1)
		ny := (int64(y)*65535 + int64(sh)/2) / int64(sh-1)
		mouseEvent.Call(mouseMove|mouseAbsolute, uintptr(nx), uintptr(ny), 0, 0)
	}

	released := false
	defer func() {
		if t.Failed() {
			info := guiThreadInfoFor(hwnd)
			t.Logf("dragFull=%v moves=%d hovered=%d cursor=%#x (move=%#x arrow=%#x) guiFlags=%#x capture=%#x moveSize=%#x hwnd=%#x start=%+v",
				fullDrag, moves.Load(), hovered.Load(), currentWinCursor(), moveCur, arrowCur, info.flags, info.hwndCapture, info.hwndMoveSize, hwnd, start)
		}
		if !released {
			mouseEvent.Call(leftUp, 0, 0, 0, 0)
		}
	}()

	mouseEvent.Call(leftDown, 0, 0, 0, 0)
	// Move right by 36 px and then oscillate between +24 and +36 px using
	// absolute coordinates so the pointer reliably crosses the drag threshold
	// and drives Windows's modal move loop without leaving the handle.
	offsets := [...]int32{12, 24, 36}
	step := 0
	eventually(t, "window entered native drag loop and processed leave", func() bool {
		info := guiThreadInfoFor(hwnd)
		inLoop := info.flags&guiInMoveSize != 0 || info.hwndMoveSize == hwnd
		if inLoop && hovered.Load() == 0 && (!fullDrag || moves.Load() >= 2) {
			return true
		}
		var off int32
		if step < len(offsets) {
			off = offsets[step]
		} else if (step-len(offsets))%2 == 0 {
			off = 24
		} else {
			off = 36
		}
		moveAbs(base.x+off, base.y)
		step++
		return false
	})

	if wrong := wrongCursor.Load(); wrong != 0 {
		t.Fatalf("cursor changed during WM_MOVING: got %#x (arrow=%#x), want move cursor %#x", wrong, arrowCur, moveCur)
	}
	if cur := currentWinCursor(); cur != moveCur {
		t.Fatalf("cursor while paused mid-drag = %#x (arrow=%#x), want move cursor %#x", cur, arrowCur, moveCur)
	}

	mouseEvent.Call(leftUp, 0, 0, 0, 0)
	released = true

	// Release over the same handle restores hover and keeps the move cursor.
	eventually(t, "move cursor after release over drag handle", func() bool {
		return hovered.Load() == 1 && currentWinCursor() == moveCur
	})
	if end := w.Bounds(); end.X == start.X && end.Y == start.Y {
		t.Fatalf("window did not move during drag: bounds stayed %+v", end)
	}

	// Moving off the drag handle onto ordinary content restores the arrow.
	eventually(t, "default arrow cursor off drag handle", func() bool {
		mygo.RunOnMain(func() { win.TestInputMove(w.NativeHandle(), 170, 120) })
		return hovered.Load() == 0 && currentWinCursor() == arrowCur
	})
}
