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
	// and restore bounds.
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
