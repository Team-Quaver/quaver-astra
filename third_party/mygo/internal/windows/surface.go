//go:build windows && (amd64 || arm64)

package windows

import (
	"log"
	"math"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

// The surface of a window that shows content MyGo draws itself is a child
// window filling its client area, below the caption controls of a hidden
// title bar, as the webview's window is. Renderers draw into it with a
// swap chain, or the backend copies frames drawn in memory onto it.

const surfaceClass = "MyGoSurface"

var (
	imm32 = systemDLL("imm32.dll")

	procGetCapture            = user32.NewProc("GetCapture")
	procSetCapture            = user32.NewProc("SetCapture")
	procSetCursor             = user32.NewProc("SetCursor")
	procBeginPaint            = user32.NewProc("BeginPaint")
	procEndPaint              = user32.NewProc("EndPaint")
	procRedrawWindow          = user32.NewProc("RedrawWindow")
	procSystemParametersInfoW = user32.NewProc("SystemParametersInfoW")
	procGetDoubleClickTime    = user32.NewProc("GetDoubleClickTime")
	procGetMessageTime        = user32.NewProc("GetMessageTime")
	procGetSystemMetrics      = user32.NewProc("GetSystemMetrics")
	procSetDIBitsToDevice     = gdi32.NewProc("SetDIBitsToDevice")
	procImmGetContext         = imm32.NewProc("ImmGetContext")
	procImmReleaseContext     = imm32.NewProc("ImmReleaseContext")
	procImmGetConversion      = imm32.NewProc("ImmGetConversionStatus")
	procImmSetConversion      = imm32.NewProc("ImmSetConversionStatus")
	procSetInputScope         = systemDLL("msctf.dll").NewProc("SetInputScope")
	procImmGetCompositionStrW = imm32.NewProc("ImmGetCompositionStringW")
	procImmSetCompositionWnd  = imm32.NewProc("ImmSetCompositionWindow")
	procImmSetCandidateWindow = imm32.NewProc("ImmSetCandidateWindow")
	procImmAssociateContextEx = imm32.NewProc("ImmAssociateContextEx")
	procImmNotifyIME          = imm32.NewProc("ImmNotifyIME")
	surfaceClassRegistered    bool
	surfaceCursors            = map[platform.Cursor]uintptr{}
	surfaceWheelLines         = 0
	surfaceWheelLinesQueried  = false
)

const (
	wmPaint              = 0x000F
	wmKillFocus          = 0x0008
	wmSetCursor          = 0x0020
	wmGetDlgCode         = 0x0087
	wmKeyDown            = 0x0100
	wmKeyUp              = 0x0101
	wmChar               = 0x0102
	wmSysKeyDown         = 0x0104
	wmSysKeyUp           = 0x0105
	wmSysChar            = 0x0106
	wmImeStartComp       = 0x010D
	wmImeEndComp         = 0x010E
	wmImeComposition     = 0x010F
	wmMouseMove          = 0x0200
	wmLButtonDown        = 0x0201
	wmLButtonDblClk      = 0x0203
	wmRButtonDown        = 0x0204
	wmRButtonDblClk      = 0x0206
	wmMButtonDown        = 0x0207
	wmMButtonUp          = 0x0208
	wmMButtonDblClk      = 0x0209
	wmMouseWheel         = 0x020A
	wmMouseHWheel        = 0x020E
	wmXButtonDown        = 0x020B
	wmXButtonUp          = 0x020C
	wmXButtonDblClk      = 0x020D
	wmAppCommand         = 0x0319
	wmCaptureChanged     = 0x0215
	wmImeSetContext      = 0x0281
	wmImeNotify          = 0x0282
	wmImeChar            = 0x0286
	wmGetObject          = 0x003D
	dlgcWantAllKeys      = 0x0004
	dlgcWantChars        = 0x0080
	iscShowUICompWindow  = 0x80000000
	gcsCompStr           = 0x0008
	gcsCursorPos         = 0x0080
	gcsResultStr         = 0x0800
	cfsPoint             = 0x0002
	cfsExclude           = 0x0080
	iaceDefault          = 0x0010
	imeCModeNative       = 0x0001
	imeCModeFullShape    = 0x0008
	imnCloseCandidate    = 0x0004
	imnOpenCandidate     = 0x0005
	niCompositionStr     = 0x0015
	cpsComplete          = 0x0001
	cpsCancel            = 0x0004
	rdwInvalidate        = 0x0001
	rdwUpdateNow         = 0x0100
	spiGetWheelScrollLns = 0x0068
	tmeLeaveFlag         = 0x0002
)

type paintStruct struct {
	HDC       uintptr
	Erase     int32
	Paint     rect
	Restore   int32
	IncUpdate int32
	Reserved  [32]byte
}

type compositionForm struct {
	Style uint32
	Pos   point
	Area  rect
}

type candidateForm struct {
	Index uint32
	Style uint32
	Pos   point
	Area  rect
}

type surface struct {
	clientComposition platform.InputComposition
	w                 *window
	hwnd              uintptr

	paintDC uintptr
	// paint is what BeginPaint fills for the frame a WM_PAINT draws, on
	// the heap, as the window procedure it calls may grow the stack;
	// painting tells that it is in use.
	paint    paintStruct
	painting bool
	// now tells that a frame draws at once: one a resize draws, or one
	// FrameNow draws for a frame left to draw (platform.PacedSurface).
	now      bool
	tracking bool
	buttons  int
	// sample is the last WM_POINTER input the content heard of, which the
	// mouse messages Windows makes of it carry (mouseSample), and pen the
	// pen's to send (penMessage). penHistory is the memory
	// readPenHistory reads into.
	sample     pointerSample
	pen        []penStep
	penHistory []pointerPenInfo
	clicks     platform.ClickCounter
	cursor     platform.Cursor
	high       uint16 // a high surrogate of WM_CHAR waiting for its pair
	ime        bool
	caret      platform.RectF
	input      platform.TextInputState
	candidates uint32 // the bit set of open candidate lists

	// The default input context is shared by the thread's windows: imeASCII
	// says an ASCII field changed its conversion mode, and imeConversion is
	// the user's mode to put back before the focus leaves.
	imeConversion uint32
	imeASCII      bool

	// touch follows the fingers on the surface (fingerMessage).
	touch touchTracker
	// canceledUp tells that the system took the press of the pen or the
	// finger (cancelPress): the mouse button's release that follows is
	// its, and goes nowhere.
	canceledUp bool
	// ateUp is the mouse button release of an activation press
	// WM_MOUSEACTIVATE ate (MA_ACTIVATEANDEAT), which goes nowhere.
	ateUp uint32

	// capture gives the content every key pressed first (CaptureKeys).
	capture bool
	// captured is the key that went down last while capture was on, until
	// it goes up: a shortcut recorder stops capturing at the press it
	// records, whose repeats and release are not the window's either.
	captured uintptr
	// keyTaken tells that the content took the key down, whose
	// WM_SYSCHAR then opens no menu.
	keyTaken bool
	// menuRan tells that the key down ran a menu item (menuShortcut): its
	// character goes nowhere.
	menuRan bool
	// acted tells that a handler of the content acted on the key down, as
	// an editor's Ctrl+Space opening its completions (SurfaceEvent's
	// Handled): the characters TranslateMessage made of it type nothing,
	// as AppKit's views keep the keys they handle from
	// interpretKeyEvents: and a browser drops the keypress of a keydown
	// whose default was prevented.
	acted bool
	// held are the keys the content got pressed and not yet released,
	// whose releases a menu's loop or an input method may take (liftKeys).
	held platform.HeldKeys

	reconvert  *[2]int // the runes a reconversion replaces
	dropTarget uintptr // IDropTarget
	// dm takes a precision touchpad's scrolling (dmanip.go); nil where
	// DirectManipulation is missing.
	dm                 *dmViewport
	access             *uiaTree
	accessFocusPending bool
	dragSource         *oleDragSource

	// comp shows the frames drawn in memory in a window without a
	// redirection bitmap, where GDI cannot (compositor.go); nil while none
	// shows.
	comp *compositor
	// gdiFailed tells that SetDIBitsToDevice refused a frame, which was
	// logged once.
	gdiFailed bool
	// pixels tells that the frames are drawn in memory and copied onto the
	// window's own pixels with GDI (PresentPixels), rather than presented
	// by a GPU renderer's swap chain.
	pixels bool
	// drawn tells that the content's first frame reached the surface
	// (FirstFrame), and cloaked that DWM keeps the window out of sight
	// until a frame shows in it (cloak). hiddenFrame tells that the first
	// frame of a window hidden, which no WM_PAINT asks for, is posted
	// (drawHidden). revealing tells that the window, cloaked, waits for
	// DWM to compose the first frame that showed in it (reveal).
	drawn, cloaked, hiddenFrame, revealing bool
	// out is what SurfaceHidden and SurfaceShown last told of the window
	// (Occluded): out of sight or not (tellOcclusion).
	out bool
	// hiddenPix is the last frame drawn in memory while the window was hidden,
	// which GDI drew nowhere, to paint into the window as it shows
	// (paintHidden); nil once a frame drew into the window, or the GPU
	// renderer draws.
	hiddenPix *heldFrame
	// showedCloaked tells that the window was cloaked as it last showed,
	// which keeps DWM from playing its open animation (tests read it).
	showedCloaked bool

	// bg is the content's background (SetBackground), and bgBrush a brush
	// of it while it is opaque, which fills what the window shows beyond
	// the surface as it grows (fillUncovered), and the window's own pixels
	// under the surface, which show as it shrinks (fillUnder).
	bg      platform.Color
	bgBrush uintptr

	// layer holds the web views under the frames, once there are some
	// (webview_embed.go): placed are where the content shows them, and
	// stacked those shown, in the order of their visuals. webHover is the
	// web view under the pointer, and webCapture the one a press went to,
	// which gets the mouse until the buttons are let go.
	layer                *webLayer
	placed               []platform.WebViewPlacement
	stacked              []*window
	webHover, webCapture *window
}

func registerSurfaceClass() {
	if surfaceClassRegistered {
		return
	}
	surfaceClassRegistered = true
	wc := wndClassEx{
		WndProc:   wndProcCallback,
		Instance:  instance(),
		ClassName: u16(surfaceClass),
	}
	wc.Size = uint32(unsafe.Sizeof(wc))
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
}

func newSurface(w *window) *surface {
	registerSurfaceClass()
	s := &surface{w: w}
	s.hwnd = createWindow(0, surfaceClass, "", wsChild|wsVisible|wsClipSiblings, 0, 0, 0, 0, w.hwnd)
	if s.hwnd == 0 {
		return nil
	}
	w.b.surfaces[s.hwnd] = s
	s.cloak()
	// Input methods only come to text inputs.
	procImmAssociateContextEx.Call(s.hwnd, 0, 0)
	s.acceptFileDrops()
	s.dm = newDMViewport(s)
	s.fit()
	return s
}

// fit makes the surface fill the client area of its window.
func (s *surface) fit() {
	var r rect
	procGetClientRect.Call(s.w.hwnd, uintptr(unsafe.Pointer(&r)))
	procSetWindowPos.Call(s.hwnd, 0, 0, 0, uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), swpNoZOrder|swpNoActivate)
}

func (s *surface) dpi() int { return dpiOf(s.w.hwnd) }

func (s *surface) toDIP(v int32) float64 { return float64(v) * 96 / float64(s.dpi()) }

// Native returns the surface's window, which a GPU renderer is about to
// draw into: in a window without a redirection bitmap, it composes the
// window from then on, and the frames drawn in memory let go of it.
func (s *surface) Native() platform.SurfaceNative {
	s.freeComp()
	s.pixels = false
	s.hiddenPix = nil
	return platform.SurfaceNative{HWND: s.hwnd, Composed: s.viaComposition()}
}

// viaComposition reports whether the frames show through
// DirectComposition: in a window without a redirection bitmap, and over
// web views.
func (s *surface) viaComposition() bool { return s.w.noRedirect || s.layer != nil }

// ShowsMaterial reports whether the window shows its material behind the
// content: it has one, no redirection bitmap to cover it, and DWM draws
// materials. A flyout has no redirection bitmap before Windows 11 22H2 as
// well, to show what is behind it, but no material there.
func (s *surface) ShowsMaterial() bool {
	return s.w.noRedirect && s.w.vibrancy != "" && systemBackdrops()
}

func (s *surface) freeComp() {
	if s.comp != nil {
		s.comp.free()
		s.comp = nil
	}
}

func (s *surface) Size() (float64, float64, float64) {
	fn := procGetClientRect.Addr()
	var r rect
	callN(fn, s.hwnd, uintptr(unsafe.Pointer(&r)))
	return s.toDIP(r.Right - r.Left), s.toDIP(r.Bottom - r.Top), float64(s.dpi()) / 96
}

func (s *surface) RequestFrame() {
	callN(procInvalidateRectW.Addr(), s.hwnd, 0, 0)
	if !s.hiddenFrame && s.unpainted() {
		s.hiddenFrame = true
		s.w.b.post(s.drawHidden)
	}
}

// unpainted reports whether no WM_PAINT draws the window's next frame: a
// window minimized gets none, nor does one hidden before its first frame.
// One hidden since gets none either, and draws none until it shows: the
// content holds its frames meanwhile (Occluded).
func (s *surface) unpainted() bool {
	return s.w.state == sizeMinimized || !s.drawn && !s.w.IsVisible()
}

// The window of native UI is cloaked, which keeps it out of sight though
// it is visible to Windows, from its creation until a frame of its content
// shows in it: shown before, it would show what it holds until then,
// white, for as long as the GPU renderer takes to start and the first
// frame to draw (#905). Windows sends a cloaked window WM_PAINT as any
// visible one, whose frame then shows it (reveal). A window made hidden
// gets no WM_PAINT: its first frame draws all the same (drawHidden), which
// makes it ready to show (OnReadyToShow) and shows as the window does,
// from the swap chain. Should no frame show in a window shown, it shows
// once timerUncloak fires, uncloakAfter later, which needs the main thread
// to be idle meanwhile: drawing a frame never lets it fire.
const (
	dwmwaCloak   = 13 // DWMWA_CLOAK
	timerUncloak = 3  // the surface's timer that shows a window still cloaked
	// timerIMEASCII starts a focused ASCII field in alphanumeric mode.
	timerIMEASCII    = 6
	userTimerMinimum = 10 // USER_TIMER_MINIMUM, in milliseconds

	isDefault               = 0  // IS_DEFAULT
	isAlphanumericHalfWidth = 40 // IS_ALPHANUMERIC_HALFWIDTH
)

var uncloakAfter = time.Second

// cloak keeps the window out of sight until uncloak.
func (s *surface) cloak() {
	on := int32(1)
	hr, _, _ := procDwmSetWindowAttribute.Call(s.w.hwnd, dwmwaCloak, uintptr(unsafe.Pointer(&on)), unsafe.Sizeof(on))
	s.cloaked = hr == 0
}

// uncloak shows the window, as Windows shows it.
func (s *surface) uncloak() {
	if !s.cloaked {
		return
	}
	off := int32(0)
	hr, _, _ := procDwmSetWindowAttribute.Call(s.w.hwnd, dwmwaCloak, uintptr(unsafe.Pointer(&off)), unsafe.Sizeof(off))
	if !failed(hr) {
		s.cloaked = false
		s.w.b.uncloaked = true
		procKillTimer.Call(s.hwnd, timerUncloak)
	}
}

// showing tells that Windows is about to show the window: while it is
// cloaked, the timer that shows it should no frame show in it starts.
func (s *surface) showing() {
	s.showedCloaked = s.cloaked
	if s.cloaked {
		procSetTimer.Call(s.hwnd, timerUncloak, uintptr(uncloakAfter/time.Millisecond), 0)
	}
}

// reveal shows the window, cloaked until a frame of the content showed in
// it, after the WM_PAINT that drew one, or, for a window that drew its
// first frame while hidden, the first since it is visible. A frame reaches
// DWM a refresh or more after the window, whether it was presented (#1591)
// or painted with GDI (#3746), and DWM would show the window's own pixels
// until then, its background, or black where it has none. So the window
// stays cloaked until DWM composed what was drawn (awaitComposition),
// waited for on another goroutine, as DwmFlush may wait on the main thread
// until something else on the screen changes. The window's pixels under
// the surface, drawn nowhere while it was hidden, are drawn now
// (fillUnder).
func (s *surface) reveal() {
	if s.revealing {
		return
	}
	s.revealing = true
	s.fillUnder()
	b, wait := s.w.b, awaitComposition
	go func() {
		wait()
		b.post(s.revealComposed)
	}()
}

// revealComposed shows the window once DWM composed its first frame
// (reveal), unless it closed meanwhile, or showed already (timerUncloak).
func (s *surface) revealComposed() {
	s.revealing = false
	if s.w.closed || s.w.b.surfaces[s.hwnd] != s {
		return
	}
	s.uncloak()
}

// revealLeast and revealMost bound awaitComposition's wait: DwmFlush may
// return at once when DWM has nothing to compose, and wait until something
// else on the screen changes when it composed the window's frame already.
// Four refreshes at 60 Hz leave a first frame heavy for the GPU the time
// to show.
const (
	revealLeast = time.Second / 120
	revealMost  = 4 * time.Second / 60
)

// awaitComposition returns once DWM composed what was presented until it
// was called (DwmFlush), within revealLeast and revealMost. It is called
// off the main thread; tests replace it.
var awaitComposition = func() {
	start := time.Now()
	done := make(chan struct{})
	go func() {
		procDwmFlush.Call()
		close(done)
	}()
	timer := time.NewTimer(revealMost)
	select {
	case <-done:
	case <-timer.C:
	}
	timer.Stop()
	if d := revealLeast - time.Since(start); d > 0 {
		time.Sleep(d)
	}
}

// showDrawn readies the window, cloaked and hidden though its first frame
// was drawn, to show that frame as Windows shows it, and returns what to do
// once it is shown. The window uncloaks before it shows, as DWM plays its
// open animation only for a window that is not cloaked as it shows: one
// uncloaked later pops in (#3634). The animation fades the window in, and
// by the time anything of it can be seen its frame reached DWM. Where the
// user turned the system's window animations off, there is none to keep,
// and the window would show without its frame for a refresh or more: it
// shows cloaked, and uncloaks once DWM composed the frame (reveal). A frame of the GPU renderer is in the
// swap chain, which shows as the window does, over its own pixels, which
// hold the content's background once it shows (fillUnder). A frame drawn
// in memory, as the first may be while the GPU renderer's device is made
// off the main thread (ui's prepareGPU), went nowhere, as GDI draws
// nothing in a hidden window: the window would show its pixels as Windows
// made them, white, until the next WM_PAINT drew a frame (#3232). That
// frame (hiddenPix) is painted into the window as it becomes visible,
// within ShowWindow (paintHidden).
func (s *surface) showDrawn() (shown func()) {
	if !windowsAnimate() {
		return func() {
			s.paintHidden()
			if s.cloaked && s.w.IsVisible() {
				s.reveal()
			}
		}
	}
	s.uncloak()
	if s.pixels {
		return s.paintHidden
	}
	return s.fillUnder
}

// windowsAnimate reports whether DWM animates windows as they open: the
// system's setting "Animate windows when minimizing and maximizing". Tests
// replace it.
var windowsAnimate = func() bool {
	const spiGetAnimation = 0x0048
	info := struct {
		size    uint32
		animate int32
	}{size: 8} // ANIMATIONINFO
	r, _, _ := procSystemParametersInfoW.Call(spiGetAnimation, uintptr(info.size), uintptr(unsafe.Pointer(&info)), 0)
	return r == 0 || info.animate != 0
}

// paintHidden paints into the window, now visible, the last frame drawn in
// memory while it was hidden (hiddenPix), which GDI drew nowhere. The
// window calls it on WM_WINDOWPOSCHANGED as it shows, before DWM composes
// it, and Show once ShowWindow returned, in case it did not.
func (s *surface) paintHidden() {
	f := s.hiddenPix
	if f == nil || !s.w.IsVisible() {
		// None held: a frame drew into the window as it showed (a
		// maximized one's, at its new size), or WM_PAINT draws one.
		return
	}
	s.hiddenPix = nil
	dc, _, _ := procGetDC.Call(s.hwnd)
	if dc == 0 {
		return
	}
	s.setDIBits(dc, f.pix, f.stride, f.width, f.height)
	procReleaseDC.Call(s.hwnd, dc)
	procGdiFlush.Call()
}

// drawFirst draws the content's first frame now, in a window about to
// show, should it have asked for it (drawHidden) and not drawn it yet, as
// when the window shows on the turn it was made. Shown before, the window
// would show cloaked and uncloak once WM_PAINT drew the frame, which DWM
// does not animate (#3634). Within that frame, as when its view shows the
// window, hiddenFrame is false already, so it is not drawn twice. A window
// whose frames show through DirectComposition is left to show cloaked: its
// frame, presented now, would reach DWM after the window (reveal).
func (s *surface) drawFirst() {
	if !s.drawn && s.hiddenFrame && !s.viaComposition() {
		s.drawHidden()
	}
}

// heldFrame is a frame drawn in memory while the window was hidden (hiddenPix).
type heldFrame struct {
	pix                   []byte
	stride, width, height int
}

// FirstFrame tells that the content's first frame reached the surface
// (platform.FirstFrameSurface). The content takes the window to show until
// then: one that drew its first frame hidden, as an app started into its
// tray icon, is told it does not, once the frame is done.
func (s *surface) FirstFrame() {
	s.drawn = true
	s.w.b.post(s.tellOcclusion)
}

var _ platform.FirstFrameSurface = (*surface)(nil)

// drawHidden draws a frame no WM_PAINT asks for. The content's first frame
// in a window hidden makes it ready to show, and shows from the swap chain
// as the window shows. A frame in a window minimized builds the content as
// it hides, so a view sees that it hides at once, not once it shows again.
// A window shown or restored since gets WM_PAINT.
func (s *surface) drawHidden() {
	s.hiddenFrame = false
	if s.w.closed || s.w.b.surfaces[s.hwnd] != s || !s.unpainted() {
		return
	}
	s.send(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
}

// FramesAtOnce marks that RequestFrame paints at once, not at the display's
// next refresh (platform.ImmediateFrameSurface).
func (s *surface) FramesAtOnce() {}

// FrameNow draws a frame at once, for one the content left to draw until
// the swap chain had room for it.
func (s *surface) FrameNow() {
	if !s.w.closed {
		s.drawNow()
	}
}

// drawNow draws a frame at once, in WM_PAINT.
func (s *surface) drawNow() {
	now := s.now
	s.now = true
	procRedrawWindow.Call(s.hwnd, 0, 0, rdwInvalidate|rdwUpdateNow)
	s.now = now
}

// Occluded reports whether nothing of the window shows on screen: while it
// is minimized or hidden. Windows covered by others, or on another virtual
// desktop, show.
func (s *surface) Occluded() bool { return s.w.state == sizeMinimized || !s.w.IsVisible() }

// tellOcclusion sends SurfaceHidden as nothing of the window shows any
// more, minimized or hidden, and SurfaceShown as some of it does again.
func (s *surface) tellOcclusion() {
	// DestroyWindow hides the window before WM_DESTROY: that tells
	// nothing to content going away.
	if s.w.closed || s.w.destroying {
		return
	}
	out := s.Occluded()
	if out == s.out {
		return
	}
	s.out = out
	ev := platform.SurfaceEvent{Kind: platform.SurfaceShown}
	if out {
		ev.Kind = platform.SurfaceHidden
	}
	s.send(ev)
}

// RefreshRate returns the refresh rate of the monitor showing the window,
// in its current display mode.
func (s *surface) RefreshRate() float64 {
	mi := monitorInfo(s.w.monitor())
	var dm devMode
	dm.Size = uint16(unsafe.Sizeof(dm))
	if ok, _, _ := procEnumDisplaySettingsW.Call(uintptr(unsafe.Pointer(&mi.Device[0])), enumCurrentSettings, uintptr(unsafe.Pointer(&dm))); ok == 0 {
		return 0
	}
	if dm.DisplayFrequency <= 1 {
		return 0 // the hardware's default rate, unknown
	}
	return float64(dm.DisplayFrequency)
}

// AwaitRefresh returns once DWM composes its next frame (DwmFlush): the
// frames drawn in memory show at once, through GDI or DirectComposition,
// and WM_PAINT comes as soon as one is asked for, so the content holds
// them to the refreshes with it (platform.RefreshSurface). It is called
// off the main thread.
func (s *surface) AwaitRefresh() { procDwmFlush.Call() }

var _ platform.RefreshSurface = (*surface)(nil)

// SetBackground keeps a brush of the content's background, for the window
// to show where it grew before the surface's frame of its new size shows
// (platform.BackgroundSurface).
func (s *surface) SetBackground(c platform.Color) {
	if c == s.bg {
		return
	}
	s.bg = c
	if s.bgBrush != 0 {
		procDeleteObject.Call(s.bgBrush)
		s.bgBrush = 0
	}
	if c.A == 255 {
		s.bgBrush, _, _ = procCreateSolidBrush.Call(uintptr(c.R) | uintptr(c.G)<<8 | uintptr(c.B)<<16)
		s.fillUnder()
	}
}

var _ platform.BackgroundSurface = (*surface)(nil)

// fillUncovered paints the part of the window's client area that the
// surface does not cover yet, as the window has just grown, with the
// content's background. Windows resizes the window, and DWM may show it at
// its new size, before WM_SIZE fits the surface to it and the surface
// presents the frame of that size: until then, DWM would show what the
// window's redirection bitmap holds there, black, as the window paints no
// background of its own. Only that part is painted, before the frame of
// the new size: under the surface, the swap chain shows over what GDI
// draws, and the frame is not slowed (fillUnder paints there after it).
func (s *surface) fillUncovered() {
	if s.bgBrush == 0 || s.w.noRedirect {
		// A window without a redirection bitmap shows nothing GDI draws:
		// its material shows there, not black.
		return
	}
	var c, sr rect
	procGetClientRect.Call(s.w.hwnd, uintptr(unsafe.Pointer(&c)))
	procGetClientRect.Call(s.hwnd, uintptr(unsafe.Pointer(&sr))) // the surface is at the client area's origin
	if sr.Right >= c.Right && sr.Bottom >= c.Bottom {
		return // the window did not grow
	}
	dc, _, _ := procGetDC.Call(s.w.hwnd)
	if dc == 0 {
		return
	}
	procExcludeClipRect.Call(dc, 0, 0, uintptr(sr.Right), uintptr(sr.Bottom))
	procFillRect.Call(dc, uintptr(unsafe.Pointer(&c)), s.bgBrush)
	procReleaseDC.Call(s.w.hwnd, dc)
	procGdiFlush.Call()
}

// fillUnder paints the window's whole client area with the content's
// background, under the surface too, once the surface took the window's
// size, and when the background changes. As the window shrinks, WM_SIZE
// fits the surface to the new size, and the surface presents the frame of
// that size, within the window's SetWindowPos, before DWM takes the
// window's new size: for a refresh, DWM shows the window at its last size
// around the smaller surface, and there what the window's redirection
// bitmap holds where the surface was. Nothing painted it there, as the
// swap chain covered it, so it showed black, as an L along the surface's
// new right and bottom edges but where an earlier size had left the
// background. Painting it at each size keeps the background there for the
// next shrink; the swap chain shows over it meanwhile. Frames copied onto
// the window with GDI are in those pixels, which keep the last one where
// the window shrinks: they are left as they are, as in a window without a
// redirection bitmap, or one composing its frames, where GDI shows nothing.
func (s *surface) fillUnder() {
	if s.bgBrush == 0 || s.pixels || s.viaComposition() {
		return
	}
	var c rect
	procGetClientRect.Call(s.w.hwnd, uintptr(unsafe.Pointer(&c)))
	// A DC of the window's client area that does not leave out its child
	// windows, as GetDC does for a window with WS_CLIPCHILDREN.
	const dcxCache = 0x2
	dc, _, _ := procGetDCEx.Call(s.w.hwnd, 0, dcxCache)
	if dc == 0 {
		return
	}
	procFillRect.Call(dc, uintptr(unsafe.Pointer(&c)), s.bgBrush)
	procReleaseDC.Call(s.w.hwnd, dc)
	procGdiFlush.Call()
}

func (s *surface) PresentPixels(pix []byte, stride, width, height int) {
	if len(pix) < stride*height || width == 0 || height == 0 {
		return
	}
	if s.viaComposition() {
		// GDI draws nothing in a window without a redirection bitmap, and
		// would draw under the web views: the frame shows through
		// DirectComposition, with its alpha.
		if s.comp == nil {
			s.comp = newCompositor(s.w.b, s.hwnd)
		}
		px := s.comp.pixels(width * height)
		for y := range height {
			copy(px[y*width:(y+1)*width], unsafe.Slice((*uint32)(unsafe.Pointer(&pix[y*stride])), width))
		}
		s.comp.show(px, int32(width), int32(height))
		return
	}
	s.pixels = true
	if !s.w.IsVisible() {
		// GDI draws nothing in a hidden window: the frame is painted as
		// it shows (paintHidden).
		f := s.hiddenPix
		if f == nil {
			f = &heldFrame{}
			s.hiddenPix = f
		}
		f.pix = append(f.pix[:0], pix[:stride*height]...)
		f.stride, f.width, f.height = stride, width, height
		return
	}
	s.hiddenPix = nil
	dc := s.paintDC
	if dc == 0 {
		dc, _, _ = procGetDC.Call(s.hwnd)
		defer procReleaseDC.Call(s.hwnd, dc)
	}
	s.setDIBits(dc, pix, stride, width, height)
}

// setDIBits copies a frame drawn in memory into the surface's DC dc.
//
// GDI takes no pixels from memory reserved in more than one piece: it draws
// no lines, without an error. Go's heap is, every 4 MB on Windows, so a
// frame there, as one held while the window was hidden (hiddenPix), may
// cross two pieces, the more likely the larger it is, and the window showed
// blank until the GPU renderer's first frame (#3746). The rasterizer's own
// are not in the heap. A frame GDI refuses is drawn from a DIB section.
func (s *surface) setDIBits(dc uintptr, pix []byte, stride, width, height int) {
	if setDIBitsToDevice(dc, unsafe.Pointer(&pix[0]), stride, width, height) {
		return
	}
	if b := newBitmap(dc, int32(width), int32(height)); b != nil {
		defer b.free()
		for y := range height {
			copy(b.px[y*width:(y+1)*width], unsafe.Slice((*uint32)(unsafe.Pointer(&pix[y*stride])), width))
		}
		if setDIBitsToDevice(dc, unsafe.Pointer(&b.px[0]), 4*width, width, height) {
			return
		}
	}
	if !s.gdiFailed {
		s.gdiFailed = true
		log.Printf("mygo: native UI shows nothing: SetDIBitsToDevice drew no lines of a %dx%d frame", width, height)
	}
}

// setDIBitsToDevice draws the pixels at pix into dc, and reports whether GDI
// did.
func setDIBitsToDevice(dc uintptr, pix unsafe.Pointer, stride, width, height int) bool {
	bi := bitmapInfoHeader{Width: int32(stride / 4), Height: -int32(height), Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	lines, _, _ := procSetDIBitsToDevice.Call(dc, 0, 0, uintptr(width), uintptr(height), 0, 0, 0, uintptr(height),
		uintptr(pix), uintptr(unsafe.Pointer(&bi)), 0)
	return lines != 0
}

// CaptureKeys gives the content every key pressed first: the shortcuts of
// the menus run for none, and DefWindowProc gets no system key (Alt
// opening the menu bar, F10, Alt+Space, Alt+F4), nor the rest of the key
// that turns capturing off.
func (s *surface) CaptureKeys(on bool) { s.capture = on }

func (s *surface) SetCursor(c platform.Cursor) {
	s.cursor = c
	if s.ownsCursor() {
		procSetCursor.Call(cursorHandle(c))
	}
}

// ownsCursor reports whether the surface currently controls the OS cursor, so
// SetCursor may apply the new cursor immediately without overwriting one owned
// by a native move loop (StartDrag), OLE drag (DoDragDrop), another capturing
// window, or an overlapping window.
func (s *surface) ownsCursor() bool {
	if s.hwnd == 0 || s.dragSource != nil || s.w != nil && s.w.dragging {
		return false
	}
	if cap, _, _ := procGetCapture.Call(); cap != 0 {
		return cap == s.hwnd
	}
	var pt point
	if ok, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); ok == 0 {
		return false
	}
	under, _, _ := procWindowFromPoint.Call(uintptr(uint32(pt.X)) | uintptr(uint32(pt.Y))<<32)
	procScreenToClient.Call(s.hwnd, uintptr(unsafe.Pointer(&pt)))
	var r rect
	procGetClientRect.Call(s.hwnd, uintptr(unsafe.Pointer(&r)))
	return s.canApplyCursor(0, under, pt, r)
}

// canApplyCursor reports whether the surface may write the OS cursor given the
// thread's capture window, the window under the pointer, the pointer in client
// coordinates, and the surface's client rectangle.
func (s *surface) canApplyCursor(capture, under uintptr, pt point, client rect) bool {
	if s.hwnd == 0 || s.dragSource != nil || s.w != nil && s.w.dragging {
		return false
	}
	if capture != 0 {
		return capture == s.hwnd
	}
	if under == 0 {
		return false
	}
	if under != s.hwnd && (s.w == nil || s.w.caption == nil || under != s.w.caption.snap) {
		return false
	}
	return pt.X >= client.Left && pt.Y >= client.Top && pt.X < client.Right && pt.Y < client.Bottom
}

func cursorHandle(c platform.Cursor) uintptr {
	if h, ok := surfaceCursors[c]; ok {
		return h
	}
	ids := map[platform.Cursor]uintptr{
		platform.CursorDefault: 32512, platform.CursorPointer: 32649, platform.CursorText: 32513,
		platform.CursorMove: 32646, platform.CursorResizeEW: 32644, platform.CursorResizeNS: 32645,
		platform.CursorResizeNWSE: 32642, platform.CursorResizeNESW: 32643, platform.CursorNotAllowed: 32648,
		platform.CursorCrosshair: 32515, platform.CursorGrab: 32649, platform.CursorGrabbing: 32646,
		// Windows has no cursors of one direction, of columns and rows, or
		// for vertical text: those of both directions and the I-beam.
		platform.CursorResizeN: 32645, platform.CursorResizeS: 32645, platform.CursorResizeE: 32644,
		platform.CursorResizeW: 32644, platform.CursorResizeColumn: 32644, platform.CursorResizeRow: 32645,
		platform.CursorVerticalText: 32513,
		platform.CursorProgress:     32650, platform.CursorWait: 32514, platform.CursorHelp: 32651, // IDC_APPSTARTING, IDC_WAIT, IDC_HELP
		platform.CursorAllScroll: 32646, platform.CursorNoDrop: 32648, // IDC_SIZEALL, IDC_NO
	}
	if c == platform.CursorNone {
		surfaceCursors[c] = 0 // SetCursor(NULL) hides it
		return 0
	}
	if h := drawnCursor(c); h != 0 {
		surfaceCursors[c] = h
		return h
	}
	id, ok := ids[c]
	if !ok {
		id = 32512
	}
	h, _, _ := procLoadCursorW.Call(0, id)
	surfaceCursors[c] = h
	return h
}

// imeEnabled reports whether to associate the window's IMM context.
// Without input methods, the window has no input context: keys type the
// layout's characters, as WM_CHAR, as winit's do. A password field
// (Traits.Secure) has none either, so no candidate window shows what is
// typed in it.
func imeEnabled(t platform.TextInputState) bool {
	return t.Active && !t.NoInputMethod && !t.Traits.Secure
}

func (s *surface) SetTextInput(t platform.TextInputState) {
	active, caret := imeEnabled(t), t.Caret
	changedClient := s.input.Client != t.Client
	if s.input.Active && changedClient {
		s.clientComposition.Reset()
		if himc, _, _ := procImmGetContext.Call(s.hwnd); himc != 0 {
			procImmNotifyIME.Call(himc, niCompositionStr, cpsCancel, 0)
			procImmReleaseContext.Call(s.hwnd, himc)
		}
		s.reconvert = nil
	}
	s.input = t
	ascii := active && t.Traits.Keyboard.ASCII()
	if !ascii {
		s.setIMEASCII(false) // restore before disassociating the context
	}
	if active != s.ime {
		s.ime = active
		if active {
			procImmAssociateContextEx.Call(s.hwnd, 0, iaceDefault)
		} else {
			s.reconvert = nil
			if himc, _, _ := procImmGetContext.Call(s.hwnd); himc != 0 {
				procImmNotifyIME.Call(himc, niCompositionStr, cpsComplete, 0)
				procImmReleaseContext.Call(s.hwnd, himc)
			}
			procImmAssociateContextEx.Call(s.hwnd, 0, 0)
		}
	}
	if ascii && (!s.imeASCII || changedClient) {
		// Microsoft Pinyin sets its own mode once it has seen the focus
		// arrive, after this: switch when the queue has gone quiet.
		procSetTimer.Call(s.hwnd, timerIMEASCII, userTimerMinimum, 0)
	}
	s.caret = caret
	if active {
		s.placeIME()
	}
}

// setIMEASCII starts an ASCII field in alphanumeric mode, or puts the
// user's mode back as it leaves. Microsoft Pinyin keeps composing on
// either the input scope or the conversion mode alone; it takes both.
func (s *surface) setIMEASCII(ascii bool) {
	if !ascii {
		procKillTimer.Call(s.hwnd, timerIMEASCII)
		if !s.imeASCII {
			return
		}
		s.imeASCII = false
		if has(procSetInputScope) {
			procSetInputScope.Call(s.hwnd, isDefault)
		}
	} else if focus, _, _ := procGetFocus.Call(); focus != s.hwnd {
		return // the window laid out a focused field before it has the keyboard
	}
	himc, _, _ := procImmGetContext.Call(s.hwnd)
	if himc == 0 {
		return
	}
	defer procImmReleaseContext.Call(s.hwnd, himc)
	var conversion, sentence uint32
	if ok, _, _ := procImmGetConversion.Call(himc, uintptr(unsafe.Pointer(&conversion)), uintptr(unsafe.Pointer(&sentence))); ok == 0 {
		return
	}
	if ascii {
		if !s.imeASCII {
			s.imeConversion, s.imeASCII = conversion, true
		}
		if has(procSetInputScope) {
			procSetInputScope.Call(s.hwnd, isAlphanumericHalfWidth)
		}
		conversion &^= imeCModeNative | imeCModeFullShape
	} else {
		conversion = s.imeConversion
	}
	procImmSetConversion.Call(himc, uintptr(conversion), uintptr(sentence))
}

// placeIME puts the input method's composition and candidate windows at
// the caret.
func (s *surface) placeIME() {
	himc, _, _ := procImmGetContext.Call(s.hwnd)
	if himc == 0 {
		return
	}
	defer procImmReleaseContext.Call(s.hwnd, himc)
	at, h := imeCaretPixels(s.caret, s.dpi())
	x, y := at.X, at.Y
	cf := compositionForm{Style: cfsPoint, Pos: at}
	procImmSetCompositionWnd.Call(himc, uintptr(unsafe.Pointer(&cf)))
	cand := candidateForm{Style: cfsExclude, Pos: point{x, y + h}, Area: rect{x, y, x + 1, y + h}}
	for lists := imeCandidateMask(s.candidates); lists != 0; lists >>= 1 {
		if lists&1 != 0 {
			procImmSetCandidateWindow.Call(himc, uintptr(unsafe.Pointer(&cand)))
		}
		cand.Index++
	}
}

func (s *surface) send(ev platform.SurfaceEvent) bool {
	if ev.Kind == platform.PointerDown || ev.Kind == platform.SurfaceBlur {
		s.clientComposition.Reset()
	}
	if !s.held.Track(ev) {
		return false
	}
	if s.w.closed {
		return false
	}
	return s.w.h.SurfaceEvent(ev)
}

// liftKeys lets go of the keys held, as a menu's loop takes the keyboard,
// and their releases with it: Alt and a letter opening a menu of the bar,
// Alt and Space the window's menu, F10 or Alt the bar. The window keeps
// the focus meanwhile, so no WM_KILLFOCUS lets go of them.
func (s *surface) liftKeys() { s.held.LiftAll(mods(), s.send) }

// modifierKey is whether the virtual key vk is Shift, Ctrl, Alt or a Windows key.
func modifierKey(vk uintptr) bool {
	switch vk {
	case vkShift, vkControl, vkMenu, vkLWin, vkRWin, 0xA0, 0xA1, 0xA2, 0xA3, 0xA4, 0xA5:
		return true
	}
	return false
}

func mods() platform.Modifiers {
	var m platform.Modifiers
	down := func(vk uintptr) bool {
		r, _, _ := procGetKeyState.Call(vk)
		return r&0x8000 != 0
	}
	if down(vkShift) {
		m |= platform.ModShift
	}
	if down(vkControl) {
		m |= platform.ModCtrl
	}
	if down(vkMenu) {
		m |= platform.ModAlt
	}
	if down(vkLWin) || down(vkRWin) {
		m |= platform.ModSuper
	}
	return m
}

// systemMetric is GetSystemMetrics' metric for the DPI of the window hwnd.
func systemMetric(metric, hwnd uintptr) uintptr {
	if has(procGetSystemMetricsForDpi) {
		if n, _, _ := procGetSystemMetricsForDpi.Call(metric, uintptr(dpiOf(hwnd))); n != 0 {
			return n
		}
	}
	n, _, _ := procGetSystemMetrics.Call(metric)
	return n
}

// mouseMoved handles a WM_MOUSEMOVE.
func (s *surface) mouseMoved(lp uintptr) {
	if s.promotedPen() {
		s.penMoved(int32(int16(loword(lp))), int32(int16(hiword(lp))))
		return
	}
	s.pointer(platform.PointerMove, lp, 0)
}

func (s *surface) pointer(kind platform.SurfaceEventKind, lp uintptr, button int) {
	x, y := int16(loword(lp)), int16(hiword(lp))
	at, _, _ := procGetMessageTime.Call()
	clicks := 0
	if kind == platform.PointerDown {
		// A press carries no count: it follows the double-click time and
		// the rectangle centered on the last press, in the window's pixels,
		// as set.
		ms, _, _ := procGetDoubleClickTime.Call()
		w, h := systemMetric(smCxDoubleClk, s.hwnd), systemMetric(smCyDoubleClk, s.hwnd)
		clicks = s.clicks.Press(button, float64(x), float64(y), uint32(at), platform.DoubleClick{Time: time.Duration(ms) * time.Millisecond, DX: float64(w) / 2, DY: float64(h) / 2})
	}
	extra, _, _ := procGetMessageExtraInfo.Call()
	p := s.mouseSample(uint32(extra), uint32(at))
	ev := p.event(kind, s.toDIP(int32(x)), s.toDIP(int32(y)))
	ev.Button, ev.Clicks, ev.Mods = button, clicks, mods()
	s.send(ev)
}

// takeKeyboard gives the surface the keyboard as a press lands on it,
// unless its window is not focusable: SetFocus would activate the window,
// WS_EX_NOACTIVATE or not, and take the keyboard from the active window (#2462).
func (s *surface) takeKeyboard() {
	if !s.w.focusable() {
		return
	}
	procSetFocus.Call(s.hwnd)
}

// eatActivationRelease remembers the release of an activation press
// WM_MOUSEACTIVATE ate (MA_ACTIVATEANDEAT), so the release that follows
// does not reach the content or an embedded web view as half a click.
func (s *surface) eatActivationRelease(down uint16) {
	s.ateUp = releaseMessage(down)
}

func (s *surface) message(hwnd uintptr, m uint32, wp, lp uintptr) (uintptr, bool) {
	switch m {
	case wmLButtonDown, wmLButtonDblClk, wmRButtonDown, wmRButtonDblClk, wmMButtonDown, wmMButtonDblClk, wmXButtonDown, wmXButtonDblClk, wmKillFocus:
		s.ateUp = 0
	case wmCaptureChanged:
		if lp != hwnd {
			s.ateUp = 0
		}
	}
	if m != 0 && m == s.ateUp {
		s.ateUp = 0
		return 0, true
	}
	switch m {
	case wmMouseMove, wmLButtonDown, wmLButtonDblClk, wmLButtonUp, wmRButtonDown, wmRButtonDblClk, wmRButtonUp,
		wmMButtonDown, wmMButtonDblClk, wmMButtonUp, wmXButtonDown, wmXButtonDblClk, wmXButtonUp, wmMouseWheel, wmMouseHWheel:
		if s.forwardMouse(m, wp, lp) {
			return 0, true // the web view under the pointer takes it
		}
	case wmTimer:
		if wp == timerIMEASCII {
			procKillTimer.Call(hwnd, timerIMEASCII)
			if s.ime && s.input.Traits.Keyboard.ASCII() {
				s.setIMEASCII(true)
			}
			return 0, true
		}
		if wp == timerUncloak {
			procKillTimer.Call(hwnd, timerUncloak)
			s.uncloak()
			return 0, true
		}
		if wp == timerWebView {
			procKillTimer.Call(hwnd, timerWebView)
			for _, v := range s.w.webViews {
				if webViewBuilt && v.asksAgain() {
					v.createWebView()
				}
			}
			return 0, true
		}
	}
	switch m {
	case wmPaint:
		ps, nested := &s.paint, s.painting
		var dc uintptr
		if nested {
			// A WM_PAINT within one, as of a modal loop, on memory of its
			// own, which Call moves to the heap.
			ps = new(paintStruct)
			dc, _, _ = procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(ps)))
		} else {
			s.painting = true
			dc = callN(procBeginPaint.Addr(), hwnd, uintptr(unsafe.Pointer(ps)))
		}
		s.paintDC = dc
		// Frames that follow each other as the content asks for them may
		// wait until the swap chain has room for one, or, drawn in memory,
		// until the display's next refresh (AwaitRefresh).
		s.send(platform.SurfaceEvent{Kind: platform.SurfaceFrame, Paced: !s.now})
		s.paintDC = 0
		if nested {
			procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(ps)))
		} else {
			callN(procEndPaint.Addr(), hwnd, uintptr(unsafe.Pointer(ps)))
		}
		s.painting = nested
		if s.cloaked && s.drawn {
			s.reveal()
		}
		return 0, true
	case wmEraseBkgnd:
		return 1, true
	case wmSize:
		if s.layer != nil {
			// The web views keep their place in DIPs, in other pixels after
			// a change of DPI.
			for _, v := range s.w.webViews {
				v.placeEmbedded()
			}
			s.layer.commit()
		}
		s.dm.resize(int32(loword(lp)), int32(hiword(lp)))
		s.send(platform.SurfaceEvent{Kind: platform.SurfaceResize})
		// Draw at once, so the content follows the window while it is
		// resized.
		s.drawNow()
		return 0, true
	case wmPointerHitTest:
		s.dm.hitTest(wp)
		return 0, true
	case wmPointerDown, wmPointerUpdate, wmPointerUp:
		if s.pointerMessage(m, wp) {
			// A finger the gesture follows, of which DefWindowProc makes
			// no mouse.
			return 0, true
		}
		// A pen, or a finger the gesture leaves, whose mouse messages
		// DefWindowProc makes.
		if m == wmPointerUp && pointerCanceled(wp) && s.buttons != 0 {
			// The system took the pen or the finger, as for an edge's
			// gesture: the press ends with no release, and the button
			// up DefWindowProc may make of it goes nowhere. The capture
			// goes after the buttons, so that losing it cancels no more.
			s.cancelPress()
			s.canceledUp = true
			procReleaseCapture.Call()
		}
		if len(s.pen) > 0 && !s.w.closed {
			// The pen's moves, once DefWindowProc had the message: a
			// handler may run a modal loop, as of a drag.
			r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(m), wp, lp)
			s.sendPenMoves()
			return r, true
		}
		return 0, false
	case wmPointerCaptureChanged:
		// A finger another window took: its touch ends there, and the
		// gesture's with no tap.
		s.send(platform.SurfaceEvent{Kind: platform.TouchCancel, ID: uint64(loword(wp))})
		if s.touchCaptureLost(wp) {
			return 0, true
		}
		return 0, false
	case wmMouseMove:
		if !s.tracking {
			tme := trackMouseEvent{Flags: tmeLeaveFlag, Track: hwnd}
			tme.Size = uint32(unsafe.Sizeof(tme))
			procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			s.tracking = true
		}
		s.mouseMoved(lp)
		return 0, true
	case wmMouseLeave:
		s.tracking = false
		if c := s.w.caption; c != nil && c.snap != 0 && cursorOver(c.snap) {
			// Over the maximize button the content draws, whose window
			// gives the content the pointer's moves.
			return 0, true
		}
		s.mouseLeft()
		s.send(platform.SurfaceEvent{Kind: platform.PointerLeave})
		return 0, true
	case wmLButtonDown, wmLButtonDblClk, wmRButtonDown, wmRButtonDblClk, wmMButtonDown, wmMButtonDblClk:
		button := 0
		switch m {
		case wmRButtonDown, wmRButtonDblClk:
			button = 1
		case wmMButtonDown, wmMButtonDblClk:
			button = 2
		}
		s.takeKeyboard()
		if s.buttons == 0 {
			procSetCapture.Call(hwnd)
		}
		s.buttons |= 1 << button
		s.canceledUp = false
		s.pointer(platform.PointerDown, lp, button)
		return 0, true
	case wmLButtonUp, wmRButtonUp, wmMButtonUp:
		button := 0
		switch m {
		case wmRButtonUp:
			button = 1
		case wmMButtonUp:
			button = 2
		}
		if s.canceledUp && s.buttons == 0 {
			// The release of a press the system took (cancelPress),
			// which opens no context menu either.
			s.canceledUp = false
			return 0, true
		}
		s.buttons &^= 1 << button
		if s.buttons == 0 {
			procReleaseCapture.Call()
		}
		s.pointer(platform.PointerUp, lp, button)
		if m == wmRButtonUp {
			return 0, false // WM_CONTEXTMENU
		}
		return 0, true
	case wmXButtonDown, wmXButtonDblClk, wmXButtonUp:
		// The side buttons go back and forward, as keys do, as they are
		// let go: Windows's apps go there then, as DefWindowProc sends
		// WM_APPCOMMAND, which taking them leaves out.
		if m == wmXButtonUp {
			k := platform.KeyBack
			if hiword(wp) == 2 { // XBUTTON2
				k = platform.KeyForward
			}
			s.send(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: k, Mods: mods()})
			s.send(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: k, Mods: mods()})
		}
		return 1, true
	case wmAppCommand:
		// Devices that send commands rather than keys or buttons.
		k := platform.KeyUnknown
		switch hiword(lp) &^ 0xF000 {
		case 1: // APPCOMMAND_BROWSER_BACKWARD
			k = platform.KeyBack
		case 2: // APPCOMMAND_BROWSER_FORWARD
			k = platform.KeyForward
		}
		if k == platform.KeyUnknown {
			return 0, false
		}
		s.send(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: k, Mods: mods()})
		s.send(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: k, Mods: mods()})
		return 1, true
	case wmCaptureChanged:
		// Another window took the mouse while a button was down, as a
		// menu, or WM_CANCELMODE released it: the press ends with no
		// release. OLE's drag loop takes it too (StartDataDrag), and
		// the drag's end ends the press. The capture is gone already:
		// releasing it would take another window's.
		if s.buttons != 0 && lp != hwnd && s.dragSource == nil {
			s.cancelPress()
		}
		s.buttons = 0
		if lp != hwnd {
			s.webCapture = nil
		}
		return 0, true
	case wmMouseWheel, wmMouseHWheel:
		pt := point{int32(int16(loword(lp))), int32(int16(hiword(lp)))}
		procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
		delta := int16(hiword(wp))
		precise := preciseWheel(delta)
		if pinching(m, wp) {
			// A touchpad's pinch, which Windows sends as scrolling with
			// Ctrl held, as it does Ctrl and two fingers: three notches'
			// worth zoom twice as large.
			s.send(platform.SurfaceEvent{Kind: platform.PointerZoom, X: s.toDIP(pt.X), Y: s.toDIP(pt.Y), Scale: math.Exp(float64(delta) / 120 * math.Ln2 / 3), Mods: mods()})
			return 0, true
		}
		// A line of the system's "lines to scroll" is 33 DIPs, as
		// browsers scroll about 100 pixels a notch at the default 3;
		// the terminal plugin scrolls a row a line (wheelRows).
		dist := float64(delta) / 120 * float64(wheelLines()) * 33
		ev := platform.SurfaceEvent{Kind: platform.PointerScroll, X: s.toDIP(pt.X), Y: s.toDIP(pt.Y), Mods: mods(), Precise: precise}
		if m == wmMouseWheel {
			ev.DY = -dist
		} else {
			ev.DX = dist
		}
		s.send(ev)
		return 0, true
	case wmSetCursor:
		if loword(lp) == htClient {
			if s.webCursor() {
				return 1, true // the page's
			}
			procSetCursor.Call(cursorHandle(s.cursor))
			return 1, true
		}
	case wmGetDlgCode:
		return dlgcWantAllKeys | dlgcWantChars, true
	case wmSetFocus:
		s.send(platform.SurfaceEvent{Kind: platform.SurfaceFocus})
		s.focusAccess()
		// A field that took the focus before the window had the keyboard
		// switches now: the content need not tell it again.
		if s.ime && s.input.Traits.Keyboard.ASCII() && !s.imeASCII {
			procSetTimer.Call(hwnd, timerIMEASCII, userTimerMinimum, 0)
		}
		return 0, true
	case wmKillFocus:
		s.setIMEASCII(false)
		s.send(platform.SurfaceEvent{Kind: platform.SurfaceBlur})
		return 0, true
	case wmKeyDown, wmSysKeyDown:
		s.clientComposition.Reset()
		s.keyTaken, s.menuRan, s.acted = false, false, false
		if lp&(1<<30) == 0 {
			s.captured = 0
		}
		if s.capture {
			s.captured = wp
		}
		captured := s.captured == wp
		modifiers := mods()
		if modifierKey(wp) {
			s.send(platform.SurfaceEvent{Kind: platform.ModifiersChanged, Mods: modifiers})
		}
		// The shortcuts of the app's own items run before the content,
		// unless it records the keys pressed (CaptureKeys).
		if !captured && s.menuShortcut(wp, false) {
			return 0, true
		}
		rawTaken := false
		k, physical, ok := keyAndPosition(wp, lp, false, modifiers)
		if ok {
			s.keyTaken = s.send(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: k, PhysicalKey: physical, Code: keyCode(wp, lp), Mods: modifiers, Repeat: lp&(1<<30) != 0, Handled: &s.acted})
		} else {
			rawTaken = s.rawKey(platform.RawKeyPressed, wp, lp, physical, modifiers)
			s.keyTaken = rawTaken
		}
		if !s.keyTaken && !captured && !s.capture && s.menuShortcut(wp, true) {
			return 0, true
		}
		// Alt+F4, Alt+Space and F10 keep working, and Alt the menu bar, unless
		// the content took it as a key of its own, or records the keys.
		return 0, m == wmKeyDown || rawTaken || captured || s.capture
	case wmKeyUp, wmSysKeyUp:
		captured := s.captured == wp
		if captured {
			s.captured = 0
		}
		modifiers := mods()
		if modifierKey(wp) {
			s.send(platform.SurfaceEvent{Kind: platform.ModifiersChanged, Mods: modifiers})
		}
		rawTaken := false
		k, physical, ok := keyAndPosition(wp, lp, true, modifiers)
		if ok {
			s.send(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: k, PhysicalKey: physical, Code: keyCode(wp, lp), Mods: modifiers})
		} else if wp == vkProcessKey && lp&(1<<24) == 0 {
			// The input method took the release of a key the content got
			// pressed, as it began composing while the key was held: the
			// key goes up all the same, by its position.
			s.held.Lift(platform.KeyUnknown, platform.KeyForScancode(uint16(lp>>16&0xFF)), modifiers, s.send)
		} else {
			rawTaken = s.rawKey(platform.RawKeyReleased, wp, lp, physical, modifiers)
		}
		// Alt let go of alone opens the menu bar, unless the content
		// records the keys.
		return 0, m == wmKeyUp || rawTaken || captured || s.capture
	case wmSysChar:
		if s.menuRan {
			return 0, true
		}
		if s.keyTaken || s.capture || s.captured != 0 {
			// The content took Alt and the key, as a terminal does, or
			// records the keys.
			return 0, true
		}
		// Alt and a letter go to the window, which opens the menu of the
		// letter: DefWindowProc would open the window's bar without it.
		if wp > ' ' {
			procSendMessageW.Call(s.w.hwnd, wmSysCommand, scKeyMenu, wp)
			return 0, true
		}
	case wmChar:
		if s.menuRan || s.acted {
			return 0, true
		}
		c := uint16(wp)
		switch {
		case utf16.IsSurrogate(rune(c)) && c < 0xDC00:
			s.high = c
			return 0, true
		case utf16.IsSurrogate(rune(c)):
			r := utf16.DecodeRune(rune(s.high), rune(c))
			s.high = 0
			s.send(platform.SurfaceEvent{Kind: platform.TextInput, Text: string(r)})
			return 0, true
		case c < 0x20 || c == 0x7F:
			return 0, true // control characters come as keys
		}
		s.send(platform.SurfaceEvent{Kind: platform.TextInput, Text: string(rune(c))})
		return 0, true
	case wmImeSetContext:
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(m), wp, lp&^iscShowUICompWindow)
		return r, true
	case wmImeStartComp:
		s.placeIME()
		return 0, true
	case wmImeComposition:
		himc, _, _ := procImmGetContext.Call(hwnd)
		if himc == 0 {
			return 0, true
		}
		if lp&gcsResultStr != 0 {
			if text := imeString(himc, gcsResultStr); text != "" {
				s.composed(platform.SurfaceEvent{Kind: platform.TextInput, Text: text})
			}
		}
		const preedit = gcsCompStr | gcsCursorPos
		if lp&preedit != 0 {
			text := imeString(himc, gcsCompStr)
			pos, _, _ := procImmGetCompositionStrW.Call(himc, gcsCursorPos, 0, 0)
			units := utf16.Encode([]rune(text))
			caret := runeOffset(units, imeCursor(pos, len(units)))
			s.composed(platform.SurfaceEvent{Kind: platform.TextComposition, Text: text, Caret: caret})
		}
		if lp&(gcsResultStr|preedit) == 0 && imeString(himc, gcsCompStr) == "" {
			// Microsoft's Japanese IME gives the composition up (Esc) without
			// an update before WM_IME_ENDCOMPOSITION, which would keep the
			// marked text.
			if c := s.input.Client; c != nil {
				s.clientComposition.Cancel(c)
			} else {
				s.send(platform.SurfaceEvent{Kind: platform.TextComposition})
			}
		}
		procImmReleaseContext.Call(hwnd, himc)
		s.placeIME()
		return 0, true
	case wmImeEndComp:
		s.candidates = 0
		s.reconvert = nil
		if c := s.input.Client; c != nil {
			s.clientComposition.End(c)
			return 0, true
		}
		s.send(platform.SurfaceEvent{Kind: platform.TextComposition})
		return 0, true
	case wmImeChar:
		return 0, true
	case wmImeNotify:
		switch wp {
		case imnOpenCandidate:
			if s.ime {
				s.candidates |= uint32(lp)
				s.placeIME()
			}
		case imnCloseCandidate:
			s.candidates &^= uint32(lp)
		}
		// DefWindowProc still opens and closes the candidate windows.
	case wmImeRequest:
		return s.imeRequest(wp, lp), true
	case wmGetObject:
		return s.getObject(wp, lp)
	case wmDestroy:
		s.setIMEASCII(false)
		s.CancelDataDrag()
		s.destroyAccess()
		s.revokeFileDrops()
		s.dm.close()
		s.dm = nil
		s.freeComp()
		s.SetBackground(platform.Color{})
		delete(s.w.b.surfaces, hwnd)
		return 0, true
	}
	return 0, false
}

// imeString reads a composition string of an input context.
func imeString(himc, which uintptr) string {
	n, _, _ := procImmGetCompositionStrW.Call(himc, which, 0, 0)
	if int32(n) <= 0 {
		return ""
	}
	buf := make([]uint16, n/2)
	procImmGetCompositionStrW.Call(himc, which, uintptr(unsafe.Pointer(&buf[0])), n)
	return string(utf16.Decode(buf))
}

func wheelLines() int {
	if !surfaceWheelLinesQueried {
		surfaceWheelLinesQueried = true
		var n uint32
		if r, _, _ := procSystemParametersInfoW.Call(spiGetWheelScrollLns, 0, uintptr(unsafe.Pointer(&n)), 0); r != 0 && n > 0 && n < 100 {
			surfaceWheelLines = int(n)
		} else {
			surfaceWheelLines = 3
		}
	}
	return surfaceWheelLines
}

// keyCode returns the key by position of a WM_KEYDOWN or WM_KEYUP, from its
// scancode: CodeUnknown for what an input method (VK_PROCESSKEY) or injected
// Unicode text (VK_PACKET) keeps from the application, and for a key the
// system made with no scancode.
func keyCode(vk, lp uintptr) platform.KeyCode {
	if vk == vkProcessKey || vk == vkPacket {
		return platform.CodeUnknown
	}
	return platform.KeyCodeForXT(uint8(lp>>16&0xFF), lp&(1<<24) != 0)
}

// rawKey sends a key shortcuts have no name for, which keyAndPosition leaves
// out, by its position, and reports whether the content took it. kind is
// RawKeyPressed or RawKeyReleased.
func (s *surface) rawKey(kind platform.SurfaceEventKind, wp, lp uintptr, physical platform.Key, modifiers platform.Modifiers) bool {
	code := keyCode(wp, lp)
	if code == platform.CodeUnknown {
		return false
	}
	return s.send(platform.SurfaceEvent{Kind: kind, PhysicalKey: physical, Code: code, Mods: modifiers, Repeat: kind == platform.RawKeyPressed && lp&(1<<30) != 0})
}

// keyAndPosition returns the key of a WM_KEYDOWN or WM_KEYUP by virtual
// key, and by position (the scancode in lp). ok is false for a key to leave
// out: one whose virtual key is unmapped, unless a shortcut modifier is
// held and its position is a US key. Known virtual keys keep their meaning
// (Russian letters already use VK_A through VK_Z). A release
// is sent whatever the modifiers held now, so that a press sent as a chord
// is let go of even after Ctrl was.
func keyAndPosition(vk, lp uintptr, release bool, modifiers platform.Modifiers) (k, physical platform.Key, ok bool) {
	k = vkKey(vk)
	// An input method (VK_PROCESSKEY) or injected Unicode text (VK_PACKET)
	// keeps the key from the application: the scancode is not a shortcut.
	if vk == vkProcessKey || vk == vkPacket {
		return k, platform.KeyUnknown, k != platform.KeyUnknown
	}
	// Bit 24 is the extended flag: the keypad's slash shares the code of /.
	if lp&(1<<24) == 0 {
		physical = platform.KeyForScancode(uint16(lp >> 16 & 0xFF))
	}
	if k == platform.KeyUnknown && !(release && physical != platform.KeyUnknown) && !platform.KeyByPosition(k, physical, modifiers) {
		return k, physical, false
	}
	return k, physical, true
}

// vkKey maps a virtual key code to the key it stands for.
func vkKey(vk uintptr) platform.Key {
	switch {
	case vk >= 'A' && vk <= 'Z':
		return platform.KeyA + platform.Key(vk-'A')
	case vk >= '0' && vk <= '9':
		return platform.Key0 + platform.Key(vk-'0')
	case vk >= 0x60 && vk <= 0x69: // the numeric keypad
		return platform.Key0 + platform.Key(vk-0x60)
	case vk >= 0x70 && vk <= 0x7B:
		return platform.KeyF1 + platform.Key(vk-0x70)
	}
	switch vk {
	case 0x0D:
		return platform.KeyEnter
	case 0x1B:
		return platform.KeyEscape
	case 0x08:
		return platform.KeyBackspace
	case 0x09:
		return platform.KeyTab
	case 0x20:
		return platform.KeySpace
	case 0x2E:
		return platform.KeyDelete
	case 0x2D:
		return platform.KeyInsert
	case 0x24:
		return platform.KeyHome
	case 0x23:
		return platform.KeyEnd
	case 0x21:
		return platform.KeyPageUp
	case 0x22:
		return platform.KeyPageDown
	case 0x25:
		return platform.KeyLeft
	case 0x26:
		return platform.KeyUp
	case 0x27:
		return platform.KeyRight
	case 0x28:
		return platform.KeyDown
	case 0xBD, 0x6D:
		return platform.KeyMinus
	case 0xBB:
		return platform.KeyEqual
	case 0xBC:
		return platform.KeyComma
	case 0xBE, 0x6E:
		return platform.KeyPeriod
	case 0xBF, 0x6F:
		return platform.KeySlash
	case 0xBA:
		return platform.KeySemicolon
	case 0xDE:
		return platform.KeyQuote
	case 0xDB:
		return platform.KeyBracketLeft
	case 0xDD:
		return platform.KeyBracketRight
	case 0xDC:
		return platform.KeyBackslash
	case 0xC0:
		return platform.KeyBackquote
	case 0x5D:
		return platform.KeyContextMenu
	case 0xA6: // VK_BROWSER_BACK
		return platform.KeyBack
	case 0xA7: // VK_BROWSER_FORWARD
		return platform.KeyForward
	}
	return platform.KeyUnknown
}

// Surface returns the surface of a window created with
// WindowOptions.Surface.
func (w *window) Surface() platform.Surface {
	if w.surface == nil {
		return nil
	}
	return w.surface
}

// menuShortcut runs the window's menu item whose shortcut the key down vk
// is, as macOS's menus take their key equivalents, and reports whether it
// ran one. The app's own items take their keys before the content, which
// gets only what they leave; items with a role (roles), only those the
// content leaves: their keys are the content's own too, as Ctrl+C, which
// copies in a field, interrupts in a terminal and is Edit › Copy's.
func (s *surface) menuShortcut(vk uintptr, roles bool) bool {
	w := s.w.top()
	cmd, ok := w.accels[accelKey{vk: uint32(vk), mods: currentModifiers()}]
	if !ok {
		return false
	}
	e := w.b.menus.entries[cmd]
	if e == nil || e.disabled || (e.role != "") != roles {
		return false
	}
	if roles {
		// The items of edit roles are grayed as the content was when their
		// menu last opened, not as it is now.
		w.enableEditItems(e.menu)
	}
	if st, _, _ := procGetMenuState.Call(e.menu, uintptr(cmd), mfByCommand); uint32(st) != 0xFFFFFFFF && st&mfGrayed != 0 {
		return false
	}
	s.keyTaken, s.menuRan = true, true
	w.b.menuCommand(cmd, w)
	return true
}
