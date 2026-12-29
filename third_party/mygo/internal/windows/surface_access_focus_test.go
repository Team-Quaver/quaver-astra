//go:build windows && (amd64 || arm64)

package windows

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

type focusAccessHandler struct {
	platform.WindowHandler
	s *surface
}

func (h *focusAccessHandler) SurfaceEvent(ev platform.SurfaceEvent) bool {
	if ev.Kind == platform.AccessibilityOn {
		h.s.UpdateAccessibility(&platform.AccessTree{Nodes: []platform.AccessNode{
			{ID: 1, Parent: -1, Role: platform.RoleTextField, Label: "Editor"},
		}, Focus: 1})
	}
	return true
}

func TestUIAFirstAccessReportsFocusedElement(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hwnd := createWindow(0, "STATIC", "", wsPopup|wsVisible, -20000, -20000, 100, 100, 0)
	if hwnd == 0 {
		t.Fatal("cannot create a test window")
	}
	defer procDestroyWindow.Call(hwnd)
	oldListening, oldRaise := listening, raiseUIAFocus
	listening = func() bool { return true }
	var notified []uint64
	raiseUIAFocus = func(_ *uiaTree, e *uiaElement) { notified = append(notified, e.n.ID) }
	t.Cleanup(func() { listening, raiseUIAFocus = oldListening, oldRaise })

	procSetFocus.Call(hwnd)
	if got, _, _ := procGetFocus.Call(); got != hwnd {
		t.Fatal("the test surface did not get focus")
	}

	newSurface := func(immediate bool) (*Backend, *surface) {
		b := &Backend{}
		w := &window{b: b, opts: &platform.WindowOptions{}}
		s := &surface{w: w, hwnd: hwnd}
		if immediate {
			w.h = &focusAccessHandler{s: s}
		} else {
			w.h = &recordingWindowHandler{}
		}
		return b, s
	}

	// First access on an already focused surface reports the focused element on its own.
	b, s := newSurface(true)
	s.accessRoot()
	b.runPosted()
	if len(notified) != 1 || notified[0] != 1 {
		t.Fatalf("first access focus notifications = %v, want the editor once", notified)
	}

	// Coalesces first access with an immediate WM_SETFOCUS.
	notified = nil
	b, s = newSurface(true)
	s.accessRoot()
	s.message(hwnd, wmSetFocus, 0, 0)
	b.runPosted()
	if len(notified) != 1 || notified[0] != 1 {
		t.Fatalf("coalesced first access focus notifications = %v, want the editor once", notified)
	}

	// If AccessibilityOn precedes the first frame, the first UpdateAccessibility
	// reports focus once without a duplicate from a pending focusAccess.
	notified = nil
	b, s = newSurface(false)
	s.accessRoot()
	s.UpdateAccessibility(&platform.AccessTree{Nodes: []platform.AccessNode{
		{ID: 1, Parent: -1, Role: platform.RoleTextField, Label: "Editor"},
	}, Focus: 1})
	b.runPosted()
	if len(notified) != 1 || notified[0] != 1 {
		t.Fatalf("deferred first frame focus notifications = %v, want the editor once", notified)
	}
}

func TestUIARefocusReportsFocusedElement(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	create := func() uintptr {
		hwnd := createWindow(0, "STATIC", "", wsPopup|wsVisible, -20000, -20000, 100, 100, 0)
		if hwnd == 0 {
			t.Fatal("cannot create a test window")
		}
		t.Cleanup(func() { procDestroyWindow.Call(hwnd) })
		return hwnd
	}
	hwnd, other := create(), create()
	b := &Backend{}
	w := &window{b: b, h: &recordingWindowHandler{}, opts: &platform.WindowOptions{}}
	s := &surface{w: w, hwnd: hwnd}
	tree := newTestTree(t, true)
	tree.s = s
	tree.quiet = true
	tree.update(&platform.AccessTree{Nodes: []platform.AccessNode{
		{ID: 1, Parent: -1, Role: platform.RoleTextField, Label: "Editor"},
	}, Focus: 1})
	tree.quiet = false
	s.access = tree

	var notified []uint64
	old := raiseUIAFocus
	raiseUIAFocus = func(_ *uiaTree, e *uiaElement) { notified = append(notified, e.n.ID) }
	t.Cleanup(func() { raiseUIAFocus = old })

	procSetFocus.Call(hwnd)
	if got, _, _ := procGetFocus.Call(); got != hwnd {
		t.Fatal("the test surface did not get focus")
	}
	s.message(hwnd, wmSetFocus, 0, 0)
	b.runPosted()
	if len(notified) != 1 || notified[0] != 1 {
		t.Fatalf("focus notifications = %v, want the editor once", notified)
	}

	notified = nil
	s.message(hwnd, wmSetFocus, 0, 0)
	procSetFocus.Call(other)
	b.runPosted()
	if len(notified) != 0 {
		t.Fatalf("stale focus notification = %v", notified)
	}

	procSetFocus.Call(hwnd)
	s.message(hwnd, wmSetFocus, 0, 0)
	s.access = nil
	b.runPosted()
	if len(notified) != 0 {
		t.Fatalf("removed tree sent a notification = %v", notified)
	}

	s.access = tree
	s.message(hwnd, wmSetFocus, 0, 0)
	listening = func() bool { return false }
	b.runPosted()
	if len(notified) != 0 {
		t.Fatalf("notification without listeners = %v", notified)
	}
	listening = func() bool { return true }

	s.message(hwnd, wmSetFocus, 0, 0)
	w.closed = true
	b.runPosted()
	if len(notified) != 0 {
		t.Fatalf("closed window sent a notification = %v", notified)
	}
}
