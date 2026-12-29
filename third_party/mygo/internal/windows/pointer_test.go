//go:build windows && (amd64 || arm64)

package windows

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

// The pointer structs are laid out as Windows's headers lay them out on
// 64-bit Windows.
func TestPointerInfoLayout(t *testing.T) {
	if n := unsafe.Sizeof(pointerInfo{}); n != 96 {
		t.Errorf("POINTER_INFO is %d bytes, want 96", n)
	}
	if n := unsafe.Sizeof(pointerPenInfo{}); n != 120 {
		t.Errorf("POINTER_PEN_INFO is %d bytes, want 120", n)
	}
	if n := unsafe.Sizeof(pointerTouchInfo{}); n != 144 {
		t.Errorf("POINTER_TOUCH_INFO is %d bytes, want 144", n)
	}
	if o := unsafe.Offsetof(pointerInfo{}.PerformanceCount); o != 80 {
		t.Errorf("PerformanceCount at %d, want 80", o)
	}
	if o := unsafe.Offsetof(pointerPenInfo{}.Pressure); o != 104 {
		t.Errorf("POINTER_PEN_INFO's pressure at %d, want 104", o)
	}
	if o := unsafe.Offsetof(pointerTouchInfo{}.Pressure); o != 140 {
		t.Errorf("POINTER_TOUCH_INFO's pressure at %d, want 140", o)
	}
	if o := unsafe.Offsetof(pointerTouchInfo{}.Contact); o != 104 {
		t.Errorf("POINTER_TOUCH_INFO's rcContact at %d, want 104", o)
	}
}

func TestPointerSampleTime(t *testing.T) {
	for _, c := range []struct {
		name      string
		count     uint64
		frequency uint64
		time      uint32
		want      float64
	}{
		{"fractional", 37_500, 10_000_000, 99, 3.75},
		{"older", 12_500, 10_000_000, 99, 1.25},
		{"no counter", 0, 10_000_000, 12345, 12345},
		{"no frequency", 37_500, 0, 12345, 12345},
		{"unavailable", 0, 0, 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			info := pointerInfo{Time: c.time, PerformanceCount: c.count}
			if got := pointerTime(&info, c.frequency); got != c.want {
				t.Errorf("sample time %v ms, want %v ms", got, c.want)
			}
		})
	}
}

func TestPenSampleAxes(t *testing.T) {
	info := pointerPenInfo{Info: pointerInfo{Pixel: point{10, 20}, PerformanceCount: 25_000},
		Pressure: 768, TiltX: -90, TiltY: 90, Rotation: 359}
	for _, mask := range []uint32{0, penMaskPressure, penMaskTiltX, penMaskTiltY, penMaskRotation,
		penMaskPressure | penMaskTiltX | penMaskTiltY | penMaskRotation} {
		info.Mask = mask
		got := penSample(&info, 10_000_000)
		want := pointerSample{kind: platform.PointerPen, at: point{10, 20}, time: 2.5}
		if mask&penMaskPressure != 0 {
			want.pressure = 0.75
			want.pressureKnown = true
		}
		if mask&penMaskTiltX != 0 {
			want.tiltX = -90
		}
		if mask&penMaskTiltY != 0 {
			want.tiltY = 90
		}
		if mask&penMaskRotation != 0 {
			want.twist = 359
		}
		if got != want {
			t.Errorf("mask %#x: %+v, want %+v", mask, got, want)
		}
	}
	zero := pointerPenInfo{Info: pointerInfo{Pixel: point{10, 20}, PerformanceCount: 25_000}, Mask: penMaskPressure, Pressure: 0}
	if got := penSample(&zero, 10_000_000); !got.pressureKnown || got.pressure != 0 {
		t.Errorf("zero pressure with penMaskPressure: %+v, want pressureKnown=true, pressure=0", got)
	}
	if ev := (&pointerSample{kind: platform.PointerPen, pressureKnown: true}).event(platform.PointerMove, 1, 2); !ev.PressureKnown || ev.Pressure != 0 {
		t.Errorf("zero pressure event: %+v, want PressureKnown=true, Pressure=0", ev)
	}
}

type penSampleHandler struct {
	platform.WindowHandler
	events []platform.SurfaceEvent
	onMove func()
}

func (h *penSampleHandler) SurfaceEvent(ev platform.SurfaceEvent) bool {
	h.events = append(h.events, ev)
	if f := h.onMove; f != nil && ev.Kind == platform.PointerMove {
		h.onMove = nil
		f()
	}
	return false
}

// penSurface returns a surface, with no window, for a pen's messages: at
// gives the pen's WM_POINTER message m at x, where it is at time x with a
// tilt and a pressure of x, with those merged into it at older, and mouse
// the mouse message kind Windows makes of it at x.
func penSurface(t *testing.T) (h *penSampleHandler, at func(m uint32, x int32, older ...int32), mouse func(kind platform.SurfaceEventKind, x int32)) {
	// Marks the messages handled as made of a pen's input.
	runtime.LockOSThread()
	previous, _, _ := procSetMessageExtraInfo.Call(miWpSignature)
	t.Cleanup(func() {
		procSetMessageExtraInfo.Call(previous)
		runtime.UnlockOSThread()
	})
	h = &penSampleHandler{}
	s := &surface{w: &window{h: h}}
	info := func(x int32) pointerPenInfo {
		return pointerPenInfo{Info: pointerInfo{Pixel: point{x, 0}, PerformanceCount: uint64(x)},
			Mask: penMaskPressure | penMaskTiltX, Pressure: uint32(x), TiltX: x}
	}
	at = func(m uint32, x int32, older ...int32) {
		p := info(x)
		history := []pointerPenInfo{p}
		for i := len(older) - 1; i >= 0; i-- {
			history = append(history, info(older[i]))
		}
		s.penMessage(m, penSample(&p, 1000), history, 1000)
		s.sendPenMoves()
	}
	mouse = func(kind platform.SurfaceEventKind, x int32) {
		lp := uintptr(uint16(x))
		if kind == platform.PointerMove {
			s.mouseMoved(lp)
			return
		}
		if !s.promotedPen() {
			t.Fatal("a pen's button message reads as a mouse's")
		}
		s.penButton(kind)
		s.buttons = 0
		if kind == penDown {
			s.buttons = 1
		}
		s.pointer(kind, lp, 0)
		s.sendPenMoves()
	}
	return h, at, mouse
}

// checkPen checks the events' kinds and where each is, with the sample
// taken there.
func checkPen(t *testing.T, events []platform.SurfaceEvent, want ...any) {
	t.Helper()
	if len(events) != len(want)/2 {
		t.Fatalf("got %d events, want %d: %+v", len(events), len(want)/2, events)
	}
	for i, ev := range events {
		kind, x := want[i*2].(platform.SurfaceEventKind), want[i*2+1].(int)
		if ev.Kind != kind || ev.Pointer != platform.PointerPen || ev.Time != float64(x) || ev.TiltX != x || ev.Pressure != float64(x)/1024 {
			t.Errorf("event %d: %+v, want kind %v with the sample of %d", i, ev, kind, x)
		}
	}
}

const (
	penMove = platform.PointerMove
	penDown = platform.PointerDown
	penUp   = platform.PointerUp
)

// The mouse messages of a stroke as Windows sends them: the press, held
// back until Windows knows it is no press and hold, comes after the
// messages of the moves that follow it, whose own it merges. The press
// carries where the pen came down, and no move is lost or precedes it.
func TestPenStroke(t *testing.T) {
	h, at, mouse := penSurface(t)
	at(wmPointerUpdate, 5)
	mouse(penMove, 5)
	at(wmPointerDown, 10)
	at(wmPointerUpdate, 11)
	at(wmPointerUpdate, 12)
	at(wmPointerUpdate, 13)
	checkPen(t, h.events, penMove, 5)
	mouse(penMove, 10)
	mouse(penDown, 10)
	mouse(penMove, 12)
	mouse(penMove, 13)
	mouse(penMove, 15) // which Windows may also make before the pen's message
	at(wmPointerUpdate, 14)
	at(wmPointerUpdate, 15)
	at(wmPointerUp, 15)
	mouse(penMove, 15)
	mouse(penUp, 15)
	at(wmPointerUpdate, 16)
	mouse(penMove, 16)
	checkPen(t, h.events, penMove, 5, penDown, 10, penMove, 11, penMove, 12, penMove, 13, penMove, 14, penMove, 15, penUp, 15, penMove, 16)
}

// A tap's mouse messages may all come after the pen's.
func TestPenTap(t *testing.T) {
	h, at, mouse := penSurface(t)
	at(wmPointerDown, 10)
	at(wmPointerUp, 12)
	at(wmPointerUpdate, 14)
	mouse(penMove, 10)
	mouse(penDown, 10)
	mouse(penMove, 12)
	mouse(penUp, 12)
	mouse(penMove, 14)
	checkPen(t, h.events, penDown, 10, penUp, 12, penMove, 14)
}

// The release's mouse message may come before the pen's, whose later moves
// hover.
func TestPenReleaseFirst(t *testing.T) {
	h, at, mouse := penSurface(t)
	at(wmPointerDown, 10)
	mouse(penDown, 10)
	at(wmPointerUpdate, 20)
	mouse(penUp, 20)
	at(wmPointerUp, 20)
	at(wmPointerUpdate, 30)
	checkPen(t, h.events, penDown, 10, penMove, 20, penUp, 20, penMove, 30)
}

// The samples Windows merged into a message come as moves, oldest first.
func TestPenHistorySamples(t *testing.T) {
	h, at, mouse := penSurface(t)
	at(wmPointerDown, 10)
	mouse(penDown, 10)
	at(wmPointerUpdate, 40, 20, 30)
	mouse(penMove, 40)
	checkPen(t, h.events, penDown, 10, penMove, 20, penMove, 30, penMove, 40)
}

// A handler of a move may pump messages: the moves keep their order.
func TestPenHistoryNestedInput(t *testing.T) {
	h, at, _ := penSurface(t)
	h.onMove = func() { at(wmPointerUpdate, 50) }
	at(wmPointerUpdate, 40, 20, 30)
	checkPen(t, h.events, penMove, 20, penMove, 30, penMove, 40, penMove, 50)
}

// A press whose release never comes, as one that started a drag of the
// window, holds back no later move.
func TestPenLostRelease(t *testing.T) {
	h, at, mouse := penSurface(t)
	at(wmPointerDown, 10)
	mouse(penDown, 10)
	at(wmPointerUp, 20)
	at(wmPointerUpdate, 30)
	mouse(penMove, 30)
	at(wmPointerUpdate, 40)
	mouse(penMove, 40)
	checkPen(t, h.events, penDown, 10, penMove, 30, penMove, 40)
}

// A pen that presses or leans otherwise where it stands makes no mouse
// message: the surface moves the pointer, and not for a sample that tells
// nothing new.
func TestPenStandsStill(t *testing.T) {
	h := &penSampleHandler{}
	p := pointerSample{kind: platform.PointerPen, at: point{10, 20}, time: 1, pressure: 0.5}
	s := &surface{w: &window{h: h}, buttons: 1, sample: p}
	for _, change := range []func(){
		func() { p.pressure = 0.75 },
		func() { p.tiltX, p.tiltY = -30, 45 },
		func() {},
		func() { p.twist = 270 },
	} {
		p.time++
		change()
		s.penMessage(wmPointerUpdate, p, nil, 1000)
		s.sendPenMoves()
	}
	if len(h.events) != 3 {
		t.Fatalf("got %d moves, want 3: %+v", len(h.events), h.events)
	}
	for i, want := range []platform.SurfaceEvent{
		{Time: 2, Pressure: 0.75},
		{Time: 3, Pressure: 0.75, TiltX: -30, TiltY: 45},
		{Time: 5, Pressure: 0.75, TiltX: -30, TiltY: 45, Twist: 270},
	} {
		got := h.events[i]
		if got.Kind != penMove || got.Time != want.Time || got.Pressure != want.Pressure || got.TiltX != want.TiltX || got.TiltY != want.TiltY || got.Twist != want.Twist {
			t.Errorf("move %d: %+v, want %+v", i, got, want)
		}
	}
}

// No current pointer owns the history: there is none to read.
func TestPenHistoryUnavailable(t *testing.T) {
	if history := new(surface).readPenHistory(0, 2); len(history) != 0 {
		t.Errorf("read %d samples of no pointer", len(history))
	}
}

func TestMousePointerSampleTime(t *testing.T) {
	s := &surface{sample: pointerSample{kind: platform.PointerPen, time: 3.75,
		pressure: 0.75, tiltX: -30, tiltY: 15, twist: 270}}
	if mouse := s.mouseSample(0, 12345); mouse != (pointerSample{kind: platform.PointerMouse, time: 12345}) {
		t.Errorf("physical mouse retained pen data instead of its message time: %+v", mouse)
	}
	if pen := s.mouseSample(miWpSignature, 99); pen != s.sample {
		t.Errorf("promoted pen lost its sample: %+v", pen)
	}
	if touch := s.mouseSample(miWpSignature|0x80, 100); touch != (pointerSample{kind: platform.PointerTouch, time: 100}) {
		t.Errorf("promoted finger retained the pen's sample: %+v", touch)
	}
}

func TestTouchPointerSampleTime(t *testing.T) {
	h := &penSampleHandler{}
	s := &surface{w: &window{h: h, opts: &platform.WindowOptions{}}, sample: pointerSample{kind: platform.PointerTouch, time: 12.75}}
	const flags = pointerMessageFlagPrimary | pointerMessageFlagInContact
	s.fingerMessage(wmPointerDown, uintptr(flags)<<16|7, 10, 10, 0.5, 123)
	s.fingerMessage(wmPointerUpdate, uintptr(pointerMessageFlagInContact)<<16|7, 20, 10, 0.5, 130)
	s.fingerMessage(wmPointerUp, 7, 20, 10, 0.5, 140)
	var n int
	for _, got := range h.events {
		if got.Kind < platform.PointerMove || got.Kind > platform.PointerUp {
			continue
		}
		n++
		if got.Time != 12.75 || got.TouchTime != 12.75/1000 || got.Pointer != platform.PointerTouch || !got.Touch {
			t.Errorf("touch pointer lost its sample time: %+v", got)
		}
	}
	if n != 4 {
		t.Errorf("got %d touch pointer events, want a move and a press, a move, a release: %+v", n, h.events)
	}
}

// A finger's contact is the size of rcContact, where the touchscreen tells
// it (TOUCH_MASK_CONTACTAREA), as a palm erasing a whiteboard (#1879).
func TestTouchContact(t *testing.T) {
	info := pointerTouchInfo{Contact: rect{Left: 100, Top: 200, Right: 160, Bottom: 290}}
	if w, h := touchContact(&info); w != 0 || h != 0 {
		t.Errorf("no contact area in the mask: %d x %d, want 0 x 0", w, h)
	}
	info.Mask = touchMaskContactArea | touchMaskPressure
	if w, h := touchContact(&info); w != 60 || h != 90 {
		t.Errorf("contact %d x %d, want 60 x 90", w, h)
	}
}

// The cursors Windows lacks are drawn: opaque in the middle, transparent
// at the corners, at the cursor sizes of high DPIs too.
func TestDrawnCursors(t *testing.T) {
	for _, c := range []platform.Cursor{platform.CursorZoomIn, platform.CursorZoomOut, platform.CursorCell} {
		for _, size := range []int{32, 48, 64} {
			and, xor, hx, hy := cursorMasks(c, size)
			if len(and) != size*size/8 || len(xor) != len(and) {
				t.Fatalf("cursor %d at %d: masks of %d and %d bytes", c, size, len(and), len(xor))
			}
			bit := func(m []byte, x, y int) bool { return m[y*size/8+x/8]&(0x80>>(x%8)) != 0 }
			if !bit(and, 0, 0) || !bit(and, size-1, 0) || bit(xor, 0, 0) {
				t.Errorf("cursor %d at %d: a corner is not transparent", c, size)
			}
			if bit(and, hx, hy) {
				t.Errorf("cursor %d at %d: its hot spot %d, %d is transparent", c, size, hx, hy)
			}
		}
	}
	// The zoom glyphs leave room around them, as system cursors do (#2945).
	for _, c := range []platform.Cursor{platform.CursorZoomIn, platform.CursorZoomOut} {
		for _, size := range []int{32, 48, 64} {
			and, xor, _, _ := cursorMasks(c, size)
			ink := 0
			for y := range size {
				for x := range size {
					if and[y*size/8+x/8]&(0x80>>(x%8)) == 0 || xor[y*size/8+x/8]&(0x80>>(x%8)) != 0 {
						ink++
					}
				}
			}
			if frac := float64(ink) / float64(size*size); frac > 0.33 {
				t.Errorf("cursor %d at %d: ink covers %.2f of the cell", c, size, frac)
			}
		}
	}
	// The plus of zooming in crosses the lens, the minus of zooming out
	// does not.
	in, inXor, hx, hy := cursorMasks(platform.CursorZoomIn, 32)
	out, outXor, _, _ := cursorMasks(platform.CursorZoomOut, 32)
	above := (hy-3)*4 + hx/8
	mask := byte(0x80 >> (hx % 8))
	if in[above]&mask != 0 || inXor[above]&mask != 0 || out[above]&mask != 0 || outXor[above]&mask == 0 {
		t.Error("the plus and the minus are not told apart above the lens's center")
	}
}

// A touchpad scrolls precisely even when its driver sends whole notches;
// a mouse wheel's notches do not, while a fraction of one does.
func TestWheelPrecise(t *testing.T) {
	if n := unsafe.Sizeof(inputMessageSource{}); n != 8 {
		t.Errorf("INPUT_MESSAGE_SOURCE is %d bytes, want 8", n)
	}
	const imdtMouse = 0x02
	for _, c := range []struct {
		delta  int16
		device uint32
		want   bool
	}{
		{120, 0, false},
		{-240, imdtMouse, false},
		{40, 0, true},
		{-7, imdtMouse, true},
		{120, imdtTouchpad, true},
		{-360, imdtTouchpad, true},
	} {
		if got := wheelPrecise(c.delta, c.device); got != c.want {
			t.Errorf("wheelPrecise(%d, %#x) = %v, want %v", c.delta, c.device, got, c.want)
		}
	}
}
