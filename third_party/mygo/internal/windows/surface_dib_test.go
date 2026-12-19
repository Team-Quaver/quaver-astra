//go:build windows && (amd64 || arm64)

package windows

import (
	"testing"
	"unsafe"
)

// TestSetDIBitsAcrossReservations checks that a frame in memory reserved in
// two pieces, as Go's heap is every 4 MB, is drawn: SetDIBitsToDevice draws
// nothing of it, and a window whose first frame was held in the heap while
// it was hidden showed blank (#3746).
func TestSetDIBitsAcrossReservations(t *testing.T) {
	const width, height, half = 256, 256, 1 << 17 // two halves of a frame
	const commitReserve, release, readWrite = 0x3000, 0x8000, 0x04
	alloc, free := kernel32.NewProc("VirtualAlloc"), kernel32.NewProc("VirtualFree")
	var base uintptr
	for range 16 {
		// Two reservations next to each other, where the system has room.
		at, _, _ := alloc.Call(0, 2*half, commitReserve, readWrite)
		if at == 0 {
			t.Fatal("VirtualAlloc failed")
		}
		free.Call(at, 0, release)
		a, _, _ := alloc.Call(at, half, commitReserve, readWrite)
		b, _, _ := alloc.Call(at+half, half, commitReserve, readWrite)
		for _, p := range []uintptr{a, b} {
			if p != 0 {
				defer free.Call(p, 0, release)
			}
		}
		if a != 0 && b != 0 {
			base = a
			break
		}
	}
	if base == 0 {
		t.Skip("no two reservations next to each other")
	}
	pix := unsafe.Slice((*byte)(native(base)), 4*width*height)
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+1], pix[i+2], pix[i+3] = 30, 60, 90, 255 // BGRA
	}
	screen, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, screen)
	dst := newBitmap(screen, width, height)
	if dst == nil {
		t.Fatal("no bitmap")
	}
	defer dst.free()
	t.Logf("GDI takes the frame as it is: %v", setDIBitsToDevice(dst.dc, unsafe.Pointer(&pix[0]), 4*width, width, height))
	clear(dst.px)
	(&surface{}).setDIBits(dst.dc, pix, 4*width, width, height)
	procGdiFlush.Call()
	for _, i := range []int{0, width*height/2 - 1, width * height / 2, width*height - 1} {
		if got := dst.px[i] & 0xFFFFFF; got != 0x5A3C1E {
			t.Errorf("pixel %d is #%06x, not #5a3c1e", i, got)
		}
	}
}
