//go:build windows && (amd64 || arm64)

package windows

import (
	"math"
	"slices"
	"time"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

// Pens and fingers come as WM_POINTER messages. The surface leaves a
// pen's to DefWindowProc to make mouse messages of, as it does for windows
// that handle none: the surface reads its samples from them, which the
// mouse messages that follow deliver (penMessage). A finger's it
// takes (fingerMessage), so that DefWindowProc makes no mouse of the first
// finger, and forwards PointerDown/Move/Up/Leave with Touch: true (as
// mobile and web do) so ui's touch engine handles taps, panning, flings,
// long presses, and interactive controls like sliders directly; two
// fingers send PointerZoom. A finger landing on a web view embedded in
// the content is left to DefWindowProc, whose mouse messages the web view
// gets (forwardMouse), as is one landing on a drag region of a title bar
// the content draws, whose press moves the window. Every finger is also
// sent on its own (sendFinger), for the views that follow each.
var (
	procGetCurrentInputMessageSource = user32.NewProc("GetCurrentInputMessageSource")
	procGetMessageExtraInfo          = user32.NewProc("GetMessageExtraInfo")
	procSetMessageExtraInfo          = user32.NewProc("SetMessageExtraInfo")
	procGetPointerType               = user32.NewProc("GetPointerType")
	procGetPointerPenInfo            = user32.NewProc("GetPointerPenInfo")
	procGetPointerPenInfoHistory     = user32.NewProc("GetPointerPenInfoHistory")
	procGetPointerTouchInfo          = user32.NewProc("GetPointerTouchInfo")
	procQueryPerformanceFrequency    = kernel32.NewProc("QueryPerformanceFrequency")
)

const (
	wmPointerUpdate = 0x0245
	wmPointerDown   = 0x0246
	wmPointerUp     = 0x0247
	// wmPointerCaptureChanged is WM_POINTERCAPTURECHANGED: another window
	// took the pointer, whose WM_POINTERUP comes there.
	wmPointerCaptureChanged = 0x024C

	// pointerMessageFlagPrimary and pointerMessageFlagCanceled are
	// POINTER_MESSAGE_FLAG_PRIMARY and _CANCELED, in the high word of a
	// WM_POINTER message's wParam.
	pointerMessageFlagPrimary  = 0x2000
	pointerMessageFlagCanceled = 0x8000
	// pointerMessageFlagInContact is POINTER_MESSAGE_FLAG_INCONTACT.
	pointerMessageFlagInContact = 0x0004

	ptTouch = 2
	ptPen   = 3

	penMaskPressure      = 0x1
	penMaskRotation      = 0x2
	penMaskTiltX         = 0x4
	penMaskTiltY         = 0x8
	touchMaskContactArea = 0x1
	touchMaskPressure    = 0x4

	// miWpSignature marks the extra information of mouse messages that
	// Windows makes of a pen's or a finger's (MI_WP_SIGNATURE), with
	// 0x80 set for a finger's.
	miWpSignature = 0xFF515700
	signatureMask = 0xFFFFFF00
)

// pointerInfo is POINTER_INFO.
type pointerInfo struct {
	Type, ID, FrameID, Flags uint32
	SourceDevice, Target     uintptr
	Pixel, Himetric          point
	PixelRaw, HimetricRaw    point
	Time, HistoryCount       uint32
	InputData                int32
	KeyStates                uint32
	PerformanceCount         uint64
	ButtonChangeType         uint32
}

// pointerPenInfo is POINTER_PEN_INFO.
type pointerPenInfo struct {
	Info                  pointerInfo
	Flags, Mask, Pressure uint32
	Rotation              uint32
	TiltX, TiltY          int32
}

// pointerTouchInfo is POINTER_TOUCH_INFO.
type pointerTouchInfo struct {
	Info                  pointerInfo
	Flags, Mask           uint32
	Contact, ContactRaw   rect
	Orientation, Pressure uint32
}

// The pointer messages' information, read on the main thread into these
// rather than into values of each message, which would go to the heap.
var (
	pointerType uint32
	penInfo     pointerPenInfo
	touchInfo   pointerTouchInfo
)

// pointerSample is one WM_POINTER input, before its screen pixels become
// surface DIPs. History belongs to the current message, not to a frame.
type pointerSample struct {
	kind                platform.PointerKind
	at                  point
	pressure, time      float64
	pressureKnown       bool
	tiltX, tiltY, twist int
	history             uint32
}

func (p *pointerSample) event(kind platform.SurfaceEventKind, x, y float64) platform.SurfaceEvent {
	return platform.SurfaceEvent{Kind: kind, X: x, Y: y, Pointer: p.kind, Pressure: p.pressure,
		PressureKnown: p.pressureKnown, Time: p.time, TiltX: p.tiltX, TiltY: p.tiltY, Twist: p.twist}
}

// same reports whether q is the same sample but for when it was taken.
func (p pointerSample) same(q *pointerSample) bool {
	p.time, p.history = q.time, q.history
	return p == *q
}

// The frequency is fixed for the boot. Query it only when pointer input
// first needs it, on the main thread, without adding startup work.
var pointerClock struct {
	read      bool
	frequency uint64
}

func pointerFrequency() uint64 {
	if !pointerClock.read {
		pointerClock.read = true
		procQueryPerformanceFrequency.Call(uintptr(unsafe.Pointer(&pointerClock.frequency)))
	}
	return pointerClock.frequency
}

func pointerTime(info *pointerInfo, frequency uint64) float64 {
	if info.PerformanceCount != 0 && frequency != 0 {
		return float64(info.PerformanceCount) * 1000 / float64(frequency)
	}
	return float64(info.Time)
}

func penSample(info *pointerPenInfo, frequency uint64) pointerSample {
	p := pointerSample{kind: platform.PointerPen, at: info.Info.Pixel,
		time: pointerTime(&info.Info, frequency), history: info.Info.HistoryCount}
	if info.Mask&penMaskPressure != 0 {
		p.pressure = float64(info.Pressure) / 1024
		p.pressureKnown = true
	}
	if info.Mask&penMaskTiltX != 0 {
		p.tiltX = int(info.TiltX)
	}
	if info.Mask&penMaskTiltY != 0 {
		p.tiltY = int(info.TiltY)
	}
	if info.Mask&penMaskRotation != 0 {
		p.twist = int(info.Rotation)
	}
	return p
}

// readPointer reads the current message's sample while Windows still
// owns its data. A failed read must not reuse the preceding sample.
func readPointer(id uint32) (pointerSample, bool) {
	if !has(procGetPointerType) {
		return pointerSample{}, false
	}
	if r, _, _ := procGetPointerType.Call(uintptr(id), uintptr(unsafe.Pointer(&pointerType))); r == 0 {
		return pointerSample{}, false
	}
	switch pointerType {
	case ptPen:
		if r, _, _ := procGetPointerPenInfo.Call(uintptr(id), uintptr(unsafe.Pointer(&penInfo))); r != 0 {
			return penSample(&penInfo, pointerFrequency()), true
		}
	case ptTouch:
		if r, _, _ := procGetPointerTouchInfo.Call(uintptr(id), uintptr(unsafe.Pointer(&touchInfo))); r != 0 {
			p := pointerSample{kind: platform.PointerTouch, at: touchInfo.Info.Pixel,
				time: pointerTime(&touchInfo.Info, pointerFrequency())}
			if touchInfo.Mask&touchMaskPressure != 0 {
				p.pressure = float64(touchInfo.Pressure) / 1024
				p.pressureKnown = true
			}
			return p, true
		}
	}
	return pointerSample{}, false
}

// readPenHistory reads before another native message can invalidate the
// history. Windows returns newest first, including the current sample.
func (s *surface) readPenHistory(id, count uint32) []pointerPenInfo {
	if count <= 1 || !has(procGetPointerPenInfoHistory) {
		return nil
	}
	s.penHistory = slices.Grow(s.penHistory[:0], int(count))[:count]
	if r, _, _ := procGetPointerPenInfoHistory.Call(uintptr(id), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&s.penHistory[0]))); r == 0 {
		return nil
	}
	return s.penHistory[:min(int(count), len(s.penHistory))]
}

// penStep is a pen's WM_POINTER input that waits for the mouse message
// Windows makes of it: a move, the press or the release.
type penStep struct {
	pointerSample
	kind platform.SurfaceEventKind
}

// penMessage notes a pen's WM_POINTER message m, with the samples Windows
// merged into it (history, newest first, its own included). sendPenMoves
// sends its moves once DefWindowProc had the message. A press and a release
// are the content's as the mouse message Windows makes of them comes
// (penButton), and what follows them waits until then: Windows holds a press
// back until it knows that it is no press and hold, several moves after the
// pen came down.
func (s *surface) penMessage(m uint32, p pointerSample, history []pointerPenInfo, frequency uint64) {
	waiting := slices.ContainsFunc(s.pen, func(step penStep) bool { return step.kind == platform.PointerDown })
	pressed := s.buttons != 0 || s.webCapture != nil
	switch {
	case m == wmPointerDown && !pressed:
		s.pen = append(s.pen, penStep{p, platform.PointerDown})
		return
	case m == wmPointerUp:
		if pressed || waiting { // or its mouse message came before it
			s.pen = append(s.pen, penStep{p, platform.PointerUp})
		}
		return
	}
	last := s.sample
	if n := len(s.pen); n > 0 {
		last = s.pen[n-1].pointerSample
	}
	add := func(p pointerSample) {
		// As Pointer Events, which fire pointermove for what changed.
		if !p.same(&last) {
			s.pen = append(s.pen, penStep{p, platform.PointerMove})
			last = p
		}
	}
	for i := len(history) - 1; i > 0; i-- {
		add(penSample(&history[i], frequency))
	}
	add(p)
}

// sendPenMoves sends the pen's moves that wait for no press or release.
// Each leaves s.pen before its handler runs, which may pump messages and
// so come here again.
func (s *surface) sendPenMoves() {
	for len(s.pen) > 0 && s.pen[0].kind == platform.PointerMove && !s.w.closed {
		s.sample = s.pen[0].pointerSample
		s.pen = slices.Delete(s.pen, 0, 1)
		at := s.sample.at
		procScreenToClient.Call(s.hwnd, uintptr(unsafe.Pointer(&at)))
		ev := s.sample.event(platform.PointerMove, s.toDIP(at.X), s.toDIP(at.Y))
		ev.Mods = mods()
		s.send(ev)
	}
}

// penMoved handles a WM_MOUSEMOVE Windows made of the pen, at x, y in the
// surface's pixels, whose moves the content heard of already, but for those
// that wait for a press or a release. Mouse messages keep their order: one
// of a move after these tells that theirs never comes, as that of the
// release of a press that started a drag of the window.
func (s *surface) penMoved(x, y int32) {
	at := point{x, y}
	procClientToScreen.Call(s.hwnd, uintptr(unsafe.Pointer(&at)))
	buttons, passed := 0, 0
	for i := range s.pen {
		switch step := &s.pen[i]; {
		case step.kind == platform.PointerMove:
			if step.at == at {
				passed = buttons
			}
		case step.at == at:
			return // the move to where the pen came down or went up
		default:
			buttons = i + 1
		}
	}
	s.pen = slices.Delete(s.pen, 0, passed)
	s.sendPenMoves()
}

// penButton makes the sample of the pen's press or release that a mouse
// message was made of the one the message's event carries. The message may
// come before the pen's own, which are then handled first. The moves after
// it wait for sendPenMoves.
func (s *surface) penButton(kind platform.SurfaceEventKind) {
	extra, _, _ := procGetMessageExtraInfo.Call()
	for !s.w.closed {
		if i := slices.IndexFunc(s.pen, func(step penStep) bool { return step.kind == kind }); i >= 0 {
			s.sample = s.pen[i].pointerSample
			s.pen = slices.Delete(s.pen, 0, i+1)
			return
		}
		var m msg
		if r, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), s.hwnd, wmPointerUpdate, wmPointerUp, pmRemove); r == 0 {
			return
		}
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		procSetMessageExtraInfo.Call(extra) // the mouse message's, still at hand
	}
}

// penOrMessage handles a message, and around one of a button that Windows
// made of the pen's press or release, the pen's samples.
func (s *surface) penOrMessage(hwnd uintptr, m uint32, wp, lp uintptr) (uintptr, bool) {
	kind := platform.PointerDown
	switch m {
	case wmLButtonDown, wmLButtonDblClk, wmRButtonDown, wmRButtonDblClk, wmMButtonDown, wmMButtonDblClk:
	case wmLButtonUp, wmRButtonUp, wmMButtonUp:
		kind = platform.PointerUp
	default:
		return s.message(hwnd, m, wp, lp)
	}
	if !s.promotedPen() {
		return s.message(hwnd, m, wp, lp)
	}
	s.penButton(kind)
	r, ok := s.message(hwnd, m, wp, lp)
	s.sendPenMoves()
	return r, ok
}

// promotedPen reports whether Windows made the mouse message being handled
// of a pen's input the surface read.
func (s *surface) promotedPen() bool {
	if s.sample.kind != platform.PointerPen && len(s.pen) == 0 {
		return false
	}
	extra, _, _ := procGetMessageExtraInfo.Call()
	return uint32(extra)&signatureMask == miWpSignature && extra&0x80 == 0
}

// mouseSample returns the sample of the mouse message being handled, of
// extra info extra at time t in milliseconds: the pen's or the finger's
// Windows made it of, or a mouse's, which has a time alone.
func (s *surface) mouseSample(extra, t uint32) pointerSample {
	kind := platform.PointerMouse
	if extra&signatureMask == miWpSignature {
		kind = platform.PointerPen
		if extra&0x80 != 0 {
			kind = platform.PointerTouch
		}
		if s.sample.kind == kind {
			return s.sample
		}
	}
	return pointerSample{kind: kind, time: float64(t)}
}

// pointerMessage handles a WM_POINTER message, and reports whether it
// took it, of which DefWindowProc then makes no mouse: a finger's goes to
// the gesture (fingerMessage). Of a pen's, or a finger's the gesture
// leaves, it notes the samples, which the mouse messages Windows makes of
// it carry. A finger pressing harder or softer where it stands makes no
// mouse message: the surface moves the pointer where it is, with the new
// pressure, as Pointer Events fire pointermove.
func (s *surface) pointerMessage(m uint32, wp uintptr) bool {
	p, ok := readPointer(uint32(loword(wp)))
	if !ok {
		s.sample, s.pen = pointerSample{}, s.pen[:0]
		return false
	}
	if p.kind == platform.PointerPen {
		if m == wmPointerUp && pointerCanceled(wp) {
			s.sample, s.pen = p, s.pen[:0] // cancelPress ends the press
			return false
		}
		var history []pointerPenInfo
		if m == wmPointerUpdate {
			history = s.readPenHistory(uint32(loword(wp)), p.history)
		}
		s.penMessage(m, p, history, pointerFrequency())
		return false
	}
	previous := s.sample
	s.sample, s.pen = p, s.pen[:0]
	pt := p.at
	procScreenToClient.Call(s.hwnd, uintptr(unsafe.Pointer(&pt)))
	x, y := s.toDIP(pt.X), s.toDIP(pt.Y)
	t, _, _ := procGetMessageTime.Call()
	if s.fingerMessage(m, wp, x, y, p.pressure, uint32(t)) {
		return true
	}
	s.sendFinger(m, wp, x, y, p.pressure)
	if m == wmPointerUpdate && s.buttons != 0 && p.at == previous.at && p.pressure != previous.pressure {
		ev := p.event(platform.PointerMove, x, y)
		ev.Mods = mods()
		s.send(ev)
	}
	return false
}

// sendFinger sends a finger's WM_POINTER message, at x, y in DIPs, with
// the contact of the touchInfo readPointer read, as a touch, for the
// views that follow each finger (platform.TouchDown): its pointer ID stays
// with the finger until it lifts. They come besides the taps, scrolls and
// pinches of the gesture, or the mouse messages Windows makes of a finger
// the gesture leaves.
func (s *surface) sendFinger(m uint32, wp uintptr, x, y, pressure float64) {
	kind := platform.TouchMove
	switch {
	case m == wmPointerDown:
		kind = platform.TouchDown
	case m == wmPointerUp && pointerCanceled(wp):
		kind = platform.TouchCancel
	case m == wmPointerUp:
		kind = platform.TouchUp
	case hiword(wp)&pointerMessageFlagInContact == 0:
		return // hovering over the screen, as some can tell
	}
	w, h := touchContact(&touchInfo)
	s.send(platform.SurfaceEvent{Kind: kind, ID: uint64(loword(wp)), X: x, Y: y, Mods: mods(), Pressure: pressure, PressureKnown: s.sample.pressureKnown, Width: s.toDIP(w), Height: s.toDIP(h)})
}

// touchTracker tracks active fingers on a Windows surface so the primary
// finger forwards real Touch: true PointerDown/Move/Up/Leave events (matching
// mobile and web) while two fingers emit PointerZoom.
type touchTracker struct {
	fingers   []touchPoint
	primary   uintptr
	touching  bool
	clicks    int
	pinchDist float64
}

type touchPoint struct {
	id   uintptr
	x, y float64
}

func (tr *touchTracker) find(id uintptr) int {
	return slices.IndexFunc(tr.fingers, func(f touchPoint) bool { return f.id == id })
}

func (tr *touchTracker) holds(id uintptr) bool { return tr.find(id) >= 0 }

func (tr *touchTracker) reset() {
	tr.fingers = tr.fingers[:0]
	tr.primary, tr.touching, tr.clicks, tr.pinchDist = 0, false, 0, 0
}

func (tr *touchTracker) spread() float64 {
	if len(tr.fingers) < 2 {
		return 0
	}
	a, b := tr.fingers[0], tr.fingers[1]
	return math.Hypot(a.x-b.x, a.y-b.y)
}

func (tr *touchTracker) center() (float64, float64) {
	a, b := tr.fingers[0], tr.fingers[1]
	return (a.x + b.x) / 2, (a.y + b.y) / 2
}

// fingerMessage forwards a finger's WM_POINTERDOWN, UPDATE or UP, at x, y
// in DIPs, pressing with pressure at time t, as both raw Touch events
// (sendFinger) and Touch: true pointer events matching mobile and web.
// Two fingers cancel an active press and emit PointerZoom. It reports
// whether it took the message: a finger landing on an embedded web view,
// or on a drag region of the content (platform.DragRegionAt), is left to
// DefWindowProc.
func (s *surface) fingerMessage(m uint32, wp uintptr, x, y, pressure float64, t uint32) bool {
	sampleTime := s.sample.time
	pressureKnown := s.sample.pressureKnown
	id := uintptr(loword(wp))
	tr := &s.touch
	switch {
	case m == wmPointerDown:
		if hiword(wp)&pointerMessageFlagPrimary != 0 {
			// The first finger of new touches: no other is down,
			// whatever ended unseen.
			if tr.touching {
				s.cancelTouchPointer()
			}
			tr.reset()
		}
		if !tr.holds(id) && s.leavesFinger(x, y) {
			return false
		}
		if i := tr.find(id); i >= 0 {
			tr.fingers[i].x, tr.fingers[i].y = x, y
		} else {
			tr.fingers = append(tr.fingers, touchPoint{id: id, x: x, y: y})
		}
		s.sendFinger(m, wp, x, y, pressure)
		if len(tr.fingers) == 2 {
			if tr.touching {
				s.cancelTouchPointer()
			}
			tr.pinchDist = tr.spread()
			return true
		}
		if len(tr.fingers) > 2 {
			return true
		}
		tr.primary, tr.touching = id, true
		// A press focuses the surface, as a click does, and counts its
		// presses as a mouse's, in the window's pixels, though taps land
		// further apart.
		scale := float64(s.dpi()) / 96
		ms, _, _ := procGetDoubleClickTime.Call()
		w, h := systemMetric(smCxDoubleClk, s.hwnd), systemMetric(smCyDoubleClk, s.hwnd)
		dc := platform.DoubleClick{Time: time.Duration(ms) * time.Millisecond, DX: max(float64(w)/2, platform.TouchSlop*scale), DY: max(float64(h)/2, platform.TouchSlop*scale)}
		tr.clicks = s.clicks.Press(0, x*scale, y*scale, t, dc)
		s.takeKeyboard()
		mod := mods()
		s.send(platform.SurfaceEvent{Kind: platform.PointerMove, X: x, Y: y, Mods: mod, Touch: true, Pointer: platform.PointerTouch, Pressure: pressure, PressureKnown: pressureKnown, Time: sampleTime, TouchTime: sampleTime / 1000})
		s.send(platform.SurfaceEvent{Kind: platform.PointerDown, X: x, Y: y, Button: 0, Clicks: tr.clicks, Mods: mod, Touch: true, Pointer: platform.PointerTouch, Pressure: pressure, PressureKnown: pressureKnown, Time: sampleTime, TouchTime: sampleTime / 1000})
		return true

	case !tr.holds(id):
		return false

	case m == wmPointerUpdate:
		if hiword(wp)&pointerMessageFlagInContact == 0 {
			return true
		}
		f := &tr.fingers[tr.find(id)]
		f.x, f.y = x, y
		s.sendFinger(m, wp, x, y, pressure)
		if len(tr.fingers) == 2 {
			d := tr.spread()
			if tr.pinchDist > 0 && d > 0 && d != tr.pinchDist {
				cx, cy := tr.center()
				mod := mods()
				s.send(platform.SurfaceEvent{Kind: platform.PointerMove, X: cx, Y: cy, Mods: mod, Touch: true, Pointer: platform.PointerTouch, Pressure: pressure, PressureKnown: pressureKnown, Time: sampleTime, TouchTime: sampleTime / 1000})
				s.send(platform.SurfaceEvent{Kind: platform.PointerZoom, X: cx, Y: cy, Scale: d / tr.pinchDist, Mods: mod, Touch: true, Pointer: platform.PointerTouch})
			}
			tr.pinchDist = d
			return true
		}
		if tr.touching && id == tr.primary {
			s.send(platform.SurfaceEvent{Kind: platform.PointerMove, X: x, Y: y, Mods: mods(), Touch: true, Pointer: platform.PointerTouch, Pressure: pressure, PressureKnown: pressureKnown, Time: sampleTime, TouchTime: sampleTime / 1000})
		}
		return true

	default:
		s.sendFinger(m, wp, x, y, pressure)
		i := tr.find(id)
		tr.fingers = slices.Delete(tr.fingers, i, i+1)
		if len(tr.fingers) == 2 {
			tr.pinchDist = tr.spread()
		} else if len(tr.fingers) < 2 {
			tr.pinchDist = 0
		}
		if !tr.touching || id != tr.primary {
			return true
		}
		if pointerCanceled(wp) {
			s.cancelTouchPointer()
			return true
		}
		clicks := tr.clicks
		tr.touching, tr.clicks = false, 0
		s.send(platform.SurfaceEvent{Kind: platform.PointerUp, X: x, Y: y, Button: 0, Clicks: clicks, Mods: mods(), Touch: true, Pointer: platform.PointerTouch, Pressure: pressure, PressureKnown: pressureKnown, Time: sampleTime, TouchTime: sampleTime / 1000})
		s.send(platform.SurfaceEvent{Kind: platform.PointerLeave, Touch: true})
		return true
	}
}

func (s *surface) cancelTouchPointer() {
	s.touch.touching = false
	s.touch.clicks = 0
	s.send(platform.SurfaceEvent{Kind: platform.PointerUp, X: -1e6, Y: -1e6, Touch: true, Pointer: platform.PointerTouch, Canceled: true})
	s.send(platform.SurfaceEvent{Kind: platform.PointerLeave, Touch: true})
}

// leavesFinger reports whether a finger landing at x, y is left to
// DefWindowProc's mouse: on an embedded web view, or on an element of a
// title bar the content draws that moves the window, whose press
// StartDrag makes the system's move, which a tap, pressing only as the
// finger lifts, could not start.
func (s *surface) leavesFinger(x, y float64) bool {
	if s.layer != nil && s.webViewAt(x, y) != nil {
		return true
	}
	return s.send(platform.SurfaceEvent{Kind: platform.DragRegionAt, X: x, Y: y})
}

// touchCaptureLost ends without a click the finger of a
// WM_POINTERCAPTURECHANGED, whose window took it, and reports whether it
// was tracked.
func (s *surface) touchCaptureLost(wp uintptr) bool {
	id := uintptr(loword(wp))
	tr := &s.touch
	i := tr.find(id)
	if i < 0 {
		return false
	}
	tr.fingers = slices.Delete(tr.fingers, i, i+1)
	if len(tr.fingers) == 2 {
		tr.pinchDist = tr.spread()
	} else if len(tr.fingers) < 2 {
		tr.pinchDist = 0
	}
	if tr.touching && id == tr.primary {
		s.cancelTouchPointer()
	}
	return true
}

// touchContact returns the size of a finger's contact with the screen,
// in pixels, from its POINTER_TOUCH_INFO: 0 where the touchscreen does
// not tell it (TOUCH_MASK_CONTACTAREA).
func touchContact(info *pointerTouchInfo) (w, h int32) {
	if info.Mask&touchMaskContactArea == 0 {
		return 0, 0
	}
	c := info.Contact
	return max(c.Right-c.Left, 0), max(c.Bottom-c.Top, 0)
}

// pointerCanceled reports whether a WM_POINTER message's pointer was
// canceled (IS_POINTER_CANCELED_WPARAM): the system took it, and it ends
// with no release.
func pointerCanceled(wp uintptr) bool { return hiword(wp)&pointerMessageFlagCanceled != 0 }

// cancelPress ends the press of the buttons held with no release
// (platform.PointerCancel).
func (s *surface) cancelPress() {
	s.buttons = 0
	s.send(platform.SurfaceEvent{Kind: platform.PointerCancel, Mods: mods()})
}

// inputMessageSource is INPUT_MESSAGE_SOURCE.
type inputMessageSource struct{ device, origin uint32 }

// imdtTouchpad is IMDT_TOUCHPAD, the device of a touchpad's input.
const imdtTouchpad = 0x10

// preciseWheel tells whether the wheel message being handled scrolls by
// pixels, as a touchpad does, rather than by a mouse wheel's notches.
func preciseWheel(delta int16) bool {
	var source inputMessageSource
	if has(procGetCurrentInputMessageSource) {
		if ok, _, _ := procGetCurrentInputMessageSource.Call(uintptr(unsafe.Pointer(&source))); ok == 0 {
			source = inputMessageSource{}
		}
	}
	return wheelPrecise(delta, source.device)
}

// wheelPrecise is preciseWheel for a delta from device. Some touchpad
// drivers send whole notches (multiples of WHEEL_DELTA) as a mouse wheel
// would: Windows still names the touchpad as the message's source.
func wheelPrecise(delta int16, device uint32) bool {
	return device == imdtTouchpad || delta%120 != 0
}
