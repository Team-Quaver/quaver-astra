//go:build windows && (amd64 || arm64)

package windows

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

// TestTopEdgeHit checks the codes the top edge of a window without a
// caption answers: the corners near the ends it reaches, the top between,
// and no top-right corner under the window controls of a hidden title bar,
// which end the edge before the window's right.
func TestTopEdgeHit(t *testing.T) {
	const corner = 32 // 16 DIPs at 200%
	for _, c := range []struct {
		name            string
		x, edge, client int32
		want            uintptr
	}{
		{"frameless, left end", 0, 800, 800, htTopLeft},
		{"frameless, left corner", corner - 1, 800, 800, htTopLeft},
		{"frameless, middle", corner, 800, 800, htTop},
		{"frameless, before the right corner", 800 - corner - 1, 800, 800, htTop},
		{"frameless, right corner", 800 - corner, 800, 800, htTopRight},
		{"frameless, right end", 799, 800, 800, htTopRight},
		{"hidden title bar, left corner", 3, 524, 800, htTopLeft},
		{"hidden title bar, before the buttons", 523, 524, 800, htTop},
		{"hidden title bar without buttons, right corner", 790, 800, 800, htTopRight},
		{"narrower than two corners", 20, 30, 30, htTopLeft},
	} {
		if got := topEdgeHit(c.x, c.edge, c.client, corner); got != c.want {
			t.Errorf("%s: topEdgeHit(%d, %d, %d) = %d, want %d", c.name, c.x, c.edge, c.client, got, c.want)
		}
	}
}

// TestSideEdgeHit checks the codes the side edges of a window without a
// caption on Windows 10 answer: the corners near their ends, the side
// between.
func TestSideEdgeHit(t *testing.T) {
	const corner, width, height = 32, 800, 600
	for _, c := range []struct {
		name string
		side int
		x, y int32
		want uintptr
	}{
		{"left, top corner", edgeLeft, 3, corner - 1, htTopLeft},
		{"left, middle", edgeLeft, 3, corner, htLeft},
		{"left, bottom corner", edgeLeft, 3, height - corner, htBottomLeft},
		{"right, top corner", edgeRight, width - 3, 0, htTopRight},
		{"right, middle", edgeRight, width - 3, 300, htRight},
		{"right, bottom corner", edgeRight, width - 3, height - 1, htBottomRight},
		{"bottom, left corner", edgeBottom, corner - 1, height - 3, htBottomLeft},
		{"bottom, middle", edgeBottom, 400, height - 3, htBottom},
		{"bottom, right corner", edgeBottom, width - corner, height - 3, htBottomRight},
	} {
		if got := sideEdgeHit(c.side, c.x, c.y, width, height, corner); got != c.want {
			t.Errorf("%s: sideEdgeHit(%d, %d, %d) = %d, want %d", c.name, c.side, c.x, c.y, got, c.want)
		}
	}
}

// TestSideEdgeLayout checks that a captionless resizable window on Windows 10
// sizes its side edges to half the border inset, leaving the inner half of the
// band to edge-flush content such as a scrollbar while still resizing from the
// outer half.
func TestSideEdgeLayout(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := registerClasses(); err != nil {
		t.Fatal(err)
	}
	build := windowsBuild
	prev := theBackend
	t.Cleanup(func() {
		windowsBuild = build
		theBackend = prev
	})
	windowsBuild = func() uint32 { return 19045 }

	b := New()
	theBackend = b
	frame := rect{100, 100, 500, 400}
	hwnd := createWindow(0, appClass, "", wsOverlappedWindow, frame.Left, frame.Top, frame.Right-frame.Left, frame.Bottom-frame.Top, 0)
	if hwnd == 0 {
		t.Fatal("cannot create the window")
	}
	defer procDestroyWindow.Call(hwnd)

	w := &window{b: b, opts: &platform.WindowOptions{}, frameless: true, hwnd: hwnd}
	b.windows[hwnd] = w
	defer delete(b.windows, hwnd)
	w.newEdges()
	defer w.forgetEdges()

	params := ncCalcSizeParams{Pos: &windowPos{}}
	params.Rgrc[0] = frame
	w.frameCalcSize(1, uintptr(unsafe.Pointer(&params)))
	if w.frameInset < 2 {
		t.Fatalf("frameInset = %d, want at least 2", w.frameInset)
	}
	w.layoutEdges()

	var client rect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&client)))
	want := w.frameInset / 2

	edgeRect := func(e uintptr) rect {
		var r rect
		procGetWindowRect.Call(e, uintptr(unsafe.Pointer(&r)))
		tl := point{r.Left, r.Top}
		br := point{r.Right, r.Bottom}
		procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&tl)))
		procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&br)))
		return rect{tl.X, tl.Y, br.X, br.Y}
	}
	for _, c := range []struct {
		name string
		side int
		want rect
	}{
		{"left", edgeLeft, rect{0, 0, want, client.Bottom}},
		{"right", edgeRight, rect{client.Right - want, 0, client.Right, client.Bottom}},
		{"bottom", edgeBottom, rect{0, client.Bottom - want, client.Right, client.Bottom}},
	} {
		if got := edgeRect(w.sideEdges[c.side]); got != c.want {
			t.Errorf("%s side edge rect = %v, want %v (frameInset=%d)", c.name, got, c.want, w.frameInset)
		}
	}

	// Outer half resizes; inner half of the old border band stays client area.
	for _, c := range []struct {
		name string
		x, y int32
		want uintptr
	}{
		{"left outer", 1, 150, htLeft},
		{"left inner", want, 150, htClient},
		{"right outer", -2, 150, htRight},
		{"right inner", -(want + 1), 150, htClient},
		{"bottom outer", 200, -2, htBottom},
		{"bottom inner", 200, -(want + 1), htClient},
	} {
		if got := TestHitTest(hwnd, c.x, c.y); got != c.want {
			t.Errorf("%s (%d, %d): hit test = %d, want %d (frameInset=%d, band=%d)", c.name, c.x, c.y, got, c.want, w.frameInset, want)
		}
	}
}
