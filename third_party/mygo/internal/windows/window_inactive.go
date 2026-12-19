//go:build windows && (amd64 || arm64)

package windows

import (
	"sync"
	"syscall"
)

const (
	whCBT        = 5
	hcbtActivate = 5
	hcbtSetFocus = 9
	gwOwner      = 4
)

var (
	// Used only on the UI thread. One callback is allocated on demand and reused.
	inactiveShowWindow   uintptr
	inactiveShowOnce     sync.Once
	inactiveShowCallback uintptr
)

func getInactiveShowCallback() uintptr {
	inactiveShowOnce.Do(func() {
		inactiveShowCallback = syscall.NewCallback(func(code, wp, lp uintptr) uintptr {
			if (code == hcbtActivate || code == hcbtSetFocus) && wp == inactiveShowWindow {
				return 1
			}
			r, _, _ := procCallNextHookEx.Call(0, code, wp, lp)
			return r
		})
	})
	return inactiveShowCallback
}

func (w *window) showMaximizedInactive() {
	// ShowWindow has no inactive maximize command. A thread-local CBT hook
	// vetoes activation while Windows keeps its native maximization geometry
	// and restore bounds. The hook comes too late to keep the foreground:
	// when the app may take it, Windows has moved it to this thread before
	// the veto, which leaves no window in the foreground. WS_EX_NOACTIVATE
	// keeps it where it is, and WS_EX_APPWINDOW the taskbar button that
	// WS_EX_NOACTIVATE would take from a window that has one.
	ex := windowLong(w.hwnd, gwlExStyle)
	owner, _, _ := procGetNextWindow.Call(w.hwnd, gwOwner)
	showing := ex | wsExNoActivate
	if ex&wsExAppWindow != 0 || owner == 0 && ex&wsExToolWindow == 0 {
		showing |= wsExAppWindow
	}
	setWindowLong(w.hwnd, gwlExStyle, showing)
	defer setWindowLong(w.hwnd, gwlExStyle, ex)
	hook, _, _ := procSetWindowsHookExW.Call(whCBT, getInactiveShowCallback(), 0, uintptr(currentThreadID()))
	if hook == 0 {
		procShowWindow.Call(w.hwnd, swShowNoActivate)
		return
	}
	previous := inactiveShowWindow
	inactiveShowWindow = w.hwnd
	defer func() {
		inactiveShowWindow = previous
		procUnhookWindowsHookEx.Call(hook)
	}()
	procShowWindow.Call(w.hwnd, swShowMaximized)
}
