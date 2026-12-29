//go:build windows && (amd64 || arm64)

package windows

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

func TestSurfaceCanApplyCursor(t *testing.T) {
	const (
		surf   uintptr = 100
		parent uintptr = 200
		snap   uintptr = 300
		other  uintptr = 400
	)
	inside := point{10, 10}
	outside := point{120, 10}
	client := rect{0, 0, 100, 100}

	for _, tc := range []struct {
		name    string
		s       *surface
		capture uintptr
		under   uintptr
		pt      point
		want    bool
	}{
		{
			name:  "normal hover inside surface",
			s:     &surface{hwnd: surf, w: &window{hwnd: parent}},
			under: surf,
			pt:    inside,
			want:  true,
		},
		{
			name:  "hover over custom maximize snap overlay",
			s:     &surface{hwnd: surf, w: &window{hwnd: parent, caption: &captionBar{snap: snap}}},
			under: snap,
			pt:    inside,
			want:  true,
		},
		{
			name:  "no window under pointer with empty snap handle",
			s:     &surface{hwnd: surf, w: &window{hwnd: parent, caption: &captionBar{}}},
			under: 0,
			pt:    inside,
			want:  false,
		},
		{
			name:  "pointer over overlapping sibling or foreign window",
			s:     &surface{hwnd: surf, w: &window{hwnd: parent}},
			under: other,
			pt:    inside,
			want:  false,
		},
		{
			name:  "pointer outside client rect",
			s:     &surface{hwnd: surf, w: &window{hwnd: parent}},
			under: surf,
			pt:    outside,
			want:  false,
		},
		{
			name:  "native window drag in progress",
			s:     &surface{hwnd: surf, w: &window{hwnd: parent, dragging: true}},
			under: surf,
			pt:    inside,
			want:  false,
		},
		{
			name:  "OLE data drag in progress",
			s:     &surface{hwnd: surf, w: &window{hwnd: parent}, dragSource: &oleDragSource{}},
			under: surf,
			pt:    inside,
			want:  false,
		},
		{
			name:    "parent holds capture during move or resize",
			s:       &surface{hwnd: surf, w: &window{hwnd: parent}},
			capture: parent,
			under:   surf,
			pt:      inside,
			want:    false,
		},
		{
			name:    "surface holds capture even outside client rect",
			s:       &surface{hwnd: surf, w: &window{hwnd: parent}},
			capture: surf,
			under:   other,
			pt:      outside,
			want:    true,
		},
		{
			name:  "zero surface handle",
			s:     &surface{w: &window{hwnd: parent}},
			under: surf,
			pt:    inside,
			want:  false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.s.canApplyCursor(tc.capture, tc.under, tc.pt, client); got != tc.want {
				t.Errorf("canApplyCursor(%d, %d, %+v, %+v) = %v, want %v", tc.capture, tc.under, tc.pt, client, got, tc.want)
			}
		})
	}
}

type cursorLeaveHandler struct {
	platform.WindowHandler
	s      *surface
	leaves int
}

func (h *cursorLeaveHandler) SurfaceEvent(ev platform.SurfaceEvent) bool {
	if ev.Kind == platform.PointerLeave {
		h.leaves++
		h.s.SetCursor(platform.CursorDefault)
	}
	return true
}

// TestSurfaceMouseLeaveDuringDragPreservesOSCursor checks that WM_MOUSELEAVE
// delivered to the child surface while StartDrag runs Windows's modal move loop
// clears s.cursor to CursorDefault without overwriting the live Win32 cursor
// (issue #4790).
func TestSurfaceMouseLeaveDuringDragPreservesOSCursor(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := registerClasses(); err != nil {
		t.Fatal(err)
	}
	registerSurfaceClass()

	parent := createWindow(wsExTopmost, appClass, "", wsPopup, 100, 100, 240, 160, 0)
	if parent == 0 {
		t.Fatal("cannot create parent window")
	}
	defer procDestroyWindow.Call(parent)

	child := createWindow(0, surfaceClass, "", wsChild|wsVisible, 0, 0, 240, 160, parent)
	if child == 0 {
		t.Fatal("cannot create surface window")
	}
	procShowWindow.Call(parent, swShowNoActivate)

	h := &cursorLeaveHandler{}
	w := &window{hwnd: parent, h: h}
	s := &surface{w: w, hwnd: child, tracking: true}
	w.surface = s
	h.s = s

	procGetCursor := user32.NewProc("GetCursor")
	moveCur := cursorHandle(platform.CursorMove)
	defaultCur := cursorHandle(platform.CursorDefault)
	if moveCur == 0 || defaultCur == 0 || moveCur == defaultCur {
		t.Fatalf("unexpected cursor handles: move=%#x default=%#x", moveCur, defaultCur)
	}

	// Simulate hovering a DragWindow handle styled with CursorMove, with the
	// surface owning the cursor.
	procSetCapture.Call(child)
	defer procReleaseCapture.Call()
	s.SetCursor(platform.CursorMove)
	if got, _, _ := procGetCursor.Call(); got != moveCur {
		t.Fatalf("initial OS cursor = %#x, want move cursor %#x", got, moveCur)
	}

	// Simulate StartDrag transferring capture to the parent window and
	// Windows posting WM_MOUSELEAVE to the child surface.
	w.dragging = true
	procSetCapture.Call(parent)
	if _, handled := s.message(child, wmMouseLeave, 0, 0); !handled {
		t.Fatal("WM_MOUSELEAVE was not handled")
	}
	if h.leaves != 1 {
		t.Fatalf("PointerLeave count = %d, want 1", h.leaves)
	}
	if s.cursor != platform.CursorDefault {
		t.Fatalf("s.cursor = %v, want CursorDefault after PointerLeave", s.cursor)
	}
	if got, _, _ := procGetCursor.Call(); got != moveCur {
		t.Fatalf("OS cursor during drag = %#x (default=%#x), want move cursor %#x", got, defaultCur, moveCur)
	}

	// Even if another window holds capture without w.dragging set (e.g. a
	// native resize edge loop), the surface must not overwrite the OS cursor.
	w.dragging = false
	s.SetCursor(platform.CursorDefault)
	if got, _, _ := procGetCursor.Call(); got != moveCur {
		t.Fatalf("OS cursor while parent holds capture = %#x, want move cursor %#x", got, moveCur)
	}

	// Once the drag ends and the surface owns the cursor again, SetCursor
	// updates the OS cursor normally.
	procSetCapture.Call(child)
	s.SetCursor(platform.CursorDefault)
	if got, _, _ := procGetCursor.Call(); got != defaultCur {
		t.Fatalf("OS cursor after drag = %#x, want default cursor %#x", got, defaultCur)
	}
}
