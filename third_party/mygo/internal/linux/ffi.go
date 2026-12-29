//go:build linux && !android && (amd64 || arm64 || loong64)

// Package linux implements the Linux backend (GTK 4 + WebKitGTK 6.0) in pure Go:
// the libraries are loaded at run time with purego, no cgo.
package linux

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"
	"unsafe"

	"github.com/ebitengine/purego"
)

type ptr = uintptr

// Library handles.
var (
	libGLib, libGObject, libGIO, libGDK, libGTK, libWebKit, libJSC, libSoup, libCairo, libPixbuf ptr
)

// cs returns a NUL terminated copy of s for C functions.
func cs(s string) *byte {
	b := make([]byte, len(s)+1)
	copy(b, s)
	return &b[0]
}

// textCS is cs for text people read, in which bytes that are not UTF-8, as
// in a title cut inside a character, become U+FFFD: GTK makes D-Bus strings
// of the text of its widgets for assistive technology, which then end the
// app (see gVariantNewString).
func textCS(s string) *byte { return cs(strings.ToValidUTF8(s, "\uFFFD")) }

// gVariantNewString makes a string of s, with U+FFFD for what is not UTF-8:
// GLib gives NULL for such text, and what is made of a NULL ends the app
// (a variable, for tests).
var gVariantNewString = func(s *byte) ptr {
	if b := unsafe.Slice(s, cStrlen(unsafe.Pointer(s))); !utf8.Valid(b) {
		s = textCS(string(b))
	}
	return gVariantNewUTF8(s)
}

// optCS is textCS that maps "" to NULL.
func optCS(s string) *byte {
	if s == "" {
		return nil
	}
	return textCS(s)
}

// goStr copies a C string.
func goStr(p ptr) string {
	if p == 0 {
		return ""
	}
	base := *(*unsafe.Pointer)(unsafe.Pointer(&p))
	return string(unsafe.Slice((*byte)(base), cStrlen(base)))
}

// strlenFn is libc's strlen, which measures long strings, such as the
// messages of pages, much faster than a loop.
var strlenFn, _ = purego.Dlsym(purego.RTLD_DEFAULT, "strlen")

func cStrlen(s unsafe.Pointer) int {
	for n := 0; n < 64 || strlenFn == 0; n++ {
		if *(*byte)(unsafe.Add(s, n)) == 0 {
			return n
		}
	}
	n, _, _ := purego.SyscallN(strlenFn, uintptr(s))
	return int(n)
}

// takeStr copies and frees a C string allocated by GLib.
func takeStr(p ptr) string {
	s := goStr(p)
	if p != 0 {
		gFree(p)
	}
	return s
}

// gErr converts and frees a GError.
func gErr(e ptr) error {
	if e == 0 {
		return nil
	}
	// struct GError { GQuark domain; gint code; gchar *message; }
	msg := goStr(*(*ptr)(unsafe.Add(*(*unsafe.Pointer)(unsafe.Pointer(&e)), 8)))
	gErrorFree(e)
	return errors.New(msg)
}

func open(names ...string) (ptr, error) {
	var errs []string
	for _, n := range names {
		h, err := purego.Dlopen(n, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err == nil {
			return h, nil
		}
		errs = append(errs, err.Error())
	}
	return 0, fmt.Errorf("cannot load %s: %s", names[0], strings.Join(errs, "; "))
}

// bind registers fn from lib; missing symbols leave fn nil.
func bind(lib ptr, fn any, name string) bool {
	sym, err := purego.Dlsym(lib, name)
	if err != nil || sym == 0 {
		return false
	}
	purego.RegisterFunc(fn, sym)
	return true
}

// mustBind is bind for required symbols.
func mustBind(lib ptr, fn any, name string) {
	if !bind(lib, fn, name) {
		panic("mygo: missing symbol " + name)
	}
}

// GLib, GObject and GIO.
var (
	gFree                          func(p ptr)
	gErrorFree                     func(e ptr)
	gStrfreev                      func(v ptr)
	gFilenameFromURI               func(uri string, hostname, gerr ptr) ptr
	gErrorNewLiteral               func(domain uint32, code int32, msg *byte) ptr
	gQuarkFromString               func(s *byte) uint32
	gSetPrgname                    func(name *byte)
	gGetPrgname                    func() ptr
	gIdleAddFull                   func(priority int32, fn ptr, data ptr, notify ptr) uint32
	gTimeoutAdd                    func(ms uint32, fn ptr, data ptr) uint32
	gMainContextIteration          func(ctx ptr, mayBlock bool) bool
	gMainContextWakeup             func(ctx ptr)
	gMainLoopNew                   func(ctx ptr, running bool) ptr
	gMainLoopRun                   func(loop ptr)
	gMainLoopQuit                  func(loop ptr)
	gMainLoopUnref                 func(loop ptr)
	gSignalConnectData             func(instance ptr, signal *byte, handler ptr, data ptr, destroy ptr, flags int32) uint64
	gSignalHandlerDisconnect       func(instance ptr, id uint64)
	gObjectRef                     func(obj ptr) ptr
	gObjectRefSink                 func(obj ptr) ptr
	gObjectUnref                   func(obj ptr)
	gObjectSetBool                 func(obj ptr, name *byte, v bool, end ptr)
	gObjectSetInt                  func(obj ptr, name *byte, v int32, end ptr)
	gObjectSetStr                  func(obj ptr, name *byte, v *byte, end ptr)
	gObjectGetPtr                  func(obj ptr, name *byte, out unsafe.Pointer, end ptr)
	gSlistFree                     func(list ptr)
	gListAppend                    func(list, data ptr) ptr
	gListFree                      func(list ptr)
	gUnixInputStreamNew            func(fd int32, closeFD bool) ptr
	gInputStreamReadAll            func(stream ptr, buf unsafe.Pointer, count uintptr, read *uintptr, cancellable ptr, err *ptr) bool
	gAppInfoLaunchDefaultForURI    func(uri *byte, ctx ptr, err *ptr) bool
	gAppInfoGetDefaultForURIScheme func(scheme *byte) ptr
	gAppInfoGetID                  func(info ptr) ptr
	gAppInfoGetDefaultForType      func(contentType *byte, mustSupportURIs bool) ptr
	gFileNewForPath                func(path *byte) ptr
	gFileGetURI                    func(file ptr) ptr
	gFileTrash                     func(file ptr, cancellable ptr, err *ptr) bool
	gBusGet                        func(busType int32, cancellable, cb, data ptr)
	gBusGetFinish                  func(res ptr, err *ptr) ptr
	gBusGetSync                    func(busType int32, cancellable ptr, err *ptr) ptr
	gDBusConnectionCallSync        func(conn ptr, name, path, iface, method *byte, params ptr, replyType ptr, flags int32, timeout int32, cancellable ptr, err *ptr) ptr
	gDBusConnectionSignalSubscribe func(conn ptr, sender, iface, member, path, arg0 *byte, flags int32, cb ptr, data ptr, free ptr) uint32
	gVariantNewUTF8                func(s *byte) ptr // gVariantNewString calls it
	gVariantNewUint32              func(v uint32) ptr
	gVariantNewInt32               func(v int32) ptr
	gVariantNewTuple               func(children unsafe.Pointer, n uintptr) ptr
	gVariantNewArray               func(typ ptr, children unsafe.Pointer, n uintptr) ptr
	gVariantTypeNew                func(s *byte) ptr
	gVariantTypeFree               func(typ ptr)
	gVariantGetChildValue          func(v ptr, i uintptr) ptr
	gVariantGetUint32              func(v ptr) uint32
	gVariantGetUint64              func(v ptr) uint64
	gVariantGetBoolean             func(v ptr) bool
	gVariantGetDouble              func(v ptr) float64
	gVariantGetString              func(v ptr, length *uintptr) ptr
	gVariantRef                    func(v ptr) ptr
	gVariantUnref                  func(v ptr)
	gVariantGetVariant             func(v ptr) ptr
	gVariantGetTypeString          func(v ptr) ptr
	gVariantNewBoolean             func(v bool) ptr
	gVariantNewDictEntry           func(key, value ptr) ptr
	gVariantNewVariant             func(v ptr) ptr
	gVariantNewDouble              func(v float64) ptr
	gVariantNewInt64               func(v int64) ptr
	gVariantNewObjectPath          func(s *byte) ptr
	gVariantLookupValue            func(dict ptr, key *byte, typ ptr) ptr
	gVariantNChildren              func(v ptr) uintptr
	gDBusConnectionEmitSignal      func(conn ptr, dest, path, iface, signal *byte, params ptr, err *ptr) bool
	gDBusConnectionGetUniqueName   func(conn ptr) ptr
)

// GIO's network monitor (network.go).
var (
	gNetworkMonitorGetDefault          func() ptr
	gNetworkMonitorGetNetworkAvailable func(monitor ptr) bool
	gNetworkMonitorGetNetworkMetered   func(monitor ptr) bool
)

// GDK 4 and GdkPixbuf. GDK is part of libgtk-4.
var (
	gdkDisplayGetDefault            func() ptr
	gdkDisplayGetMonitors           func(d ptr) ptr // GListModel
	gdkDisplayGetMonitorAtSurface   func(d, s ptr) ptr
	gdkDisplayGetDefaultSeat        func(d ptr) ptr
	gdkDisplayGetClipboard          func(d ptr) ptr
	gdkDisplayIsComposited          func(d ptr) bool
	gdkDisplayIsRGBA                func(d ptr) bool
	gdkDisplayBeep                  func(d ptr)
	gdkDisplayMapKeyval             func(d ptr, keyval uint32, keys *ptr, n *int32) bool
	gdkDisplayTranslateKey          func(d ptr, keycode, state uint32, group int32, keyval *uint32, effGroup, level *int32, consumed *uint32) bool
	gdkMonitorGetGeometry           func(m ptr, r *gdkRectangle)
	gdkMonitorGetScaleFactor        func(m ptr) int32
	gdkMonitorGetScale              func(m ptr) float64 // 4.14
	gdkMonitorGetRefreshRate        func(m ptr) int32
	gdkMonitorGetModel              func(m ptr) ptr
	gdkMonitorGetConnector          func(m ptr) ptr
	gdkMonitorIsValid               func(m ptr) bool
	gdkSeatGetPointer               func(s ptr) ptr
	gdkSeatGetKeyboard              func(s ptr) ptr
	gdkSeatGetDevices               func(s ptr, caps int32) ptr // GList
	gdkDeviceGetSource              func(dev ptr) int32
	gdkSurfaceGetDevicePosition     func(s, dev ptr, x, y *float64, mask *uint32) bool
	gdkSurfaceGetDisplay            func(s ptr) ptr
	gdkSurfaceGetWidth              func(s ptr) int32
	gdkSurfaceGetHeight             func(s ptr) int32
	gdkSurfaceGetScaleFactor        func(s ptr) int32
	gdkSurfaceGetScale              func(s ptr) float64 // 4.12
	gdkSurfaceGetFrameClock         func(s ptr) ptr
	gdkSurfaceSetInputRegion        func(s, region ptr)
	gdkSurfaceGetMapped             func(s ptr) bool
	gdkToplevelGetState             func(t ptr) uint32
	gdkToplevelBeginMove            func(t, dev ptr, button int32, x, y float64, timestamp uint32)
	gdkToplevelBeginResize          func(t ptr, edge int32, dev ptr, button int32, x, y float64, timestamp uint32)
	gdkToplevelSetIconList          func(t, list ptr)
	gdkToplevelSetStartupID         func(t ptr, id *byte)
	gdkCursorNewFromName            func(name *byte, fallback ptr) ptr
	gdkKeyvalFromName               func(name *byte) uint32
	gdkKeyvalName                   func(keyval uint32) ptr
	gdkKeyvalToLower                func(keyval uint32) uint32
	gdkKeyvalToUnicode              func(keyval uint32) uint32
	gdkUnicodeToKeyval              func(r uint32) uint32
	gdkTextureNewForPixbuf          func(pixbuf ptr) ptr
	gdkTextureNewFromBytes          func(bytes ptr, err *ptr) ptr
	gdkTextureSaveToPNGBytes        func(t ptr) ptr
	gdkTextureDownload              func(t ptr, data unsafe.Pointer, stride uintptr)
	gdkMemoryTextureNew             func(width, height int32, format int32, bytes ptr, stride uintptr) ptr
	gdkFrameClockGetFrameTime       func(c ptr) int64
	gdkFrameClockGetRefreshInfo     func(c ptr, base int64, interval, presentation *int64)
	gdkFrameClockGetFPS             func(c ptr) float64
	gdkEventRef                     func(e ptr) ptr
	gdkDisplayPutEvent              func(display, event ptr)
	gdkEventUnref                   func(e ptr)
	gdkEventGetEventType            func(e ptr) int32
	gdkEventGetSurface              func(e ptr) ptr
	gdkEventGetDevice               func(e ptr) ptr
	gdkEventGetDeviceTool           func(e ptr) ptr
	gdkEventGetTime                 func(e ptr) uint32
	gdkEventGetModifierState        func(e ptr) uint32
	gdkEventGetPosition             func(e ptr, x, y *float64) bool
	gdkEventGetAxis                 func(e ptr, use int32, value *float64) bool
	gdkEventGetEventSequence        func(e ptr) ptr
	gdkEventGetPointerEmulated      func(e ptr) bool
	gdkButtonEventGetButton         func(e ptr) uint32
	gdkKeyEventGetKeyval            func(e ptr) uint32
	gdkKeyEventGetKeycode           func(e ptr) uint32
	gdkKeyEventGetLevel             func(e ptr) uint32
	gdkKeyEventGetLayout            func(e ptr) uint32
	gdkKeyEventIsModifier           func(e ptr) bool
	gdkKeyEventGetConsumedMods      func(e ptr) uint32
	gdkScrollEventGetDeltas         func(e ptr, dx, dy *float64)
	gdkScrollEventGetDirection      func(e ptr) int32
	gdkScrollEventGetUnit           func(e ptr) int32 // 4.8
	gdkScrollEventIsStop            func(e ptr) bool
	gdkCrossingEventGetMode         func(e ptr) int32
	gdkTouchpadEventGetGesturePhase func(e ptr) int32
	gdkTouchpadEventGetPinchScale   func(e ptr) float64
	gdkDeviceToolGetToolType        func(t ptr) int32
	gdkPixbufScaleSimple            func(src ptr, w, h int32, interp int32) ptr
	gdkPixbufGetWidth               func(p ptr) int32
	gdkPixbufGetHeight              func(p ptr) int32
	gdkPixbufLoaderNew              func() ptr
	gdkPixbufLoaderWrite            func(l ptr, buf unsafe.Pointer, n uintptr, err *ptr) bool
	gdkPixbufLoaderClose            func(l ptr, err *ptr) bool
	gdkPixbufLoaderGetPixbuf        func(l ptr) ptr
	gdkPixbufSaveToBufferv          func(p ptr, buf *ptr, size *uintptr, typ *byte, keys, values ptr, err *ptr) bool

	gListModelGetNItems   func(m ptr) uint32
	gListModelGetItem     func(m ptr, i uint32) ptr
	gBytesNew             func(data unsafe.Pointer, size uintptr) ptr
	gBytesNewTake         func(data unsafe.Pointer, size uintptr) ptr
	gBytesNewWithFreeFunc func(data unsafe.Pointer, size uintptr, free, user ptr) ptr
	gBytesUnref           func(b ptr)
	gBytesGetData         func(b ptr, size *uintptr) unsafe.Pointer
	gMalloc               func(size uintptr) unsafe.Pointer
)

type gdkRectangle struct{ X, Y, Width, Height int32 }

type gdkRGBA struct{ R, G, B, A float32 }

// graphene_rect_t and graphene_point_t.
type (
	grapheneRect  struct{ X, Y, Width, Height float32 }
	graphenePoint struct{ X, Y float32 }
)

// GdkSurface's and GdkToplevel's state (GdkToplevelState).
const (
	gdkStateMinimized  = 1 << 0
	gdkStateMaximized  = 1 << 1
	gdkStateSticky     = 1 << 2
	gdkStateFullscreen = 1 << 3
	gdkStateAbove      = 1 << 4
	gdkStateFocused    = 1 << 6
	gdkStateTiled      = 1 << 7
	gdkStateSuspended  = 1 << 16
)

// GTK 4.
var (
	gtkInitCheck                            func() bool
	gtkWindowNew                            func() ptr
	gtkWindowSetTitle                       func(w ptr, title *byte)
	gtkWindowGetTitle                       func(w ptr) ptr
	gtkWindowSetDefaultSize                 func(w ptr, width, height int32)
	gtkWindowGetDefaultSize                 func(w ptr, width, height *int32)
	gtkWindowSetResizable                   func(w ptr, v bool)
	gtkWindowGetResizable                   func(w ptr) bool
	gtkWindowSetDecorated                   func(w ptr, v bool)
	gtkWindowSetTitlebar                    func(w, titlebar ptr)
	gtkWindowSetDeletable                   func(w ptr, v bool)
	gtkWindowGetDeletable                   func(w ptr) bool
	gtkWindowSetTransientFor                func(w, parent ptr)
	gtkWindowSetModal                       func(w ptr, v bool)
	gtkWindowSetChild                       func(w, child ptr)
	gtkWindowSetHideOnClose                 func(w ptr, v bool)
	gtkWindowSetHandleMenubarAccel          func(w ptr, v bool)
	gtkWindowPresent                        func(w ptr)
	gtkWindowPresentWithTime                func(w ptr, timestamp uint32)
	gtkWindowClose                          func(w ptr)
	gtkWindowDestroy                        func(w ptr)
	gtkWindowMinimize                       func(w ptr)
	gtkWindowUnminimize                     func(w ptr)
	gtkWindowMaximize                       func(w ptr)
	gtkWindowUnmaximize                     func(w ptr)
	gtkWindowFullscreen                     func(w ptr)
	gtkWindowUnfullscreen                   func(w ptr)
	gtkWindowIsActive                       func(w ptr) bool
	gtkWindowIsMaximized                    func(w ptr) bool
	gtkWindowIsFullscreen                   func(w ptr) bool
	gtkWindowIsSuspended                    func(w ptr) bool // 4.12
	gtkWindowGetFocus                       func(w ptr) ptr
	gtkWindowSetFocus                       func(w, focus ptr)
	gtkWindowGetToplevels                   func() ptr
	gtkWidgetSetDirection                   func(w ptr, dir int32)
	gtkWidgetSetDefaultDirection            func(dir int32)
	gtkWidgetSetVisible                     func(w ptr, v bool)
	gtkWidgetGetVisible                     func(w ptr) bool
	gtkWidgetGetMapped                      func(w ptr) bool
	gtkWidgetGetRealized                    func(w ptr) bool
	gtkWidgetRealize                        func(w ptr)
	gtkWidgetSetOpacity                     func(w ptr, v float64)
	gtkWidgetGetOpacity                     func(w ptr) float64
	gtkWidgetGrabFocus                      func(w ptr) bool
	gtkWidgetHasFocus                       func(w ptr) bool
	gtkWidgetIsFocus                        func(w ptr) bool
	gtkWidgetSetFocusable                   func(w ptr, v bool)
	gtkWidgetSetCanFocus                    func(w ptr, v bool)
	gtkWidgetSetFocusOnClick                func(w ptr, v bool)
	gtkWidgetSetCanTarget                   func(w ptr, v bool)
	gtkWidgetSetSensitive                   func(w ptr, v bool)
	gtkWidgetIsSensitive                    func(w ptr) bool
	gtkWidgetSetTooltipText                 func(w ptr, s *byte)
	gtkWidgetSetHalign                      func(w ptr, align int32)
	gtkWidgetSetValign                      func(w ptr, align int32)
	gtkWidgetSetHexpand                     func(w ptr, v bool)
	gtkWidgetSetVexpand                     func(w ptr, v bool)
	gtkWidgetSetSizeRequest                 func(w ptr, width, height int32)
	gtkWidgetMeasure                        func(w ptr, orientation, forSize int32, min, natural, minBaseline, naturalBaseline *int32)
	gtkWidgetGetWidth                       func(w ptr) int32
	gtkWidgetGetHeight                      func(w ptr) int32
	gtkWidgetGetNative                      func(w ptr) ptr
	gtkWidgetGetRoot                        func(w ptr) ptr
	gtkWidgetGetParent                      func(w ptr) ptr
	gtkWidgetGetDisplay                     func(w ptr) ptr
	gtkWidgetGetScaleFactor                 func(w ptr) int32
	gtkWidgetAddCSSClass                    func(w ptr, name *byte)
	gtkWidgetRemoveCSSClass                 func(w ptr, name *byte)
	gtkWidgetSetName                        func(w ptr, name *byte)
	gtkWidgetSetCursor                      func(w, cursor ptr)
	gtkWidgetSetCursorFromName              func(w ptr, name *byte)
	gtkWidgetAddController                  func(w, c ptr)
	gtkWidgetRemoveController               func(w, c ptr)
	gtkWidgetInsertActionGroup              func(w ptr, prefix *byte, group ptr)
	gtkWidgetActivateAction                 func(w ptr, name *byte, format *byte) bool
	gtkWidgetComputePoint                   func(w, target ptr, p, out *graphenePoint) bool
	gtkWidgetComputeBounds                  func(w, target ptr, out *grapheneRect) bool
	gtkWidgetSetParent                      func(w, parent ptr)
	gtkWidgetUnparent                       func(w ptr)
	gtkWidgetQueueDraw                      func(w ptr)
	gtkWidgetQueueResize                    func(w ptr)
	gtkWidgetQueueAllocate                  func(w ptr)
	gtkWidgetSetOverflow                    func(w ptr, overflow int32)
	gtkWidgetGetFirstChild                  func(w ptr) ptr
	gtkWidgetGetChildVisible                func(w ptr) bool
	gtkWidgetGetNextSibling                 func(w ptr) ptr
	gtkWidgetAddTickCallback                func(w ptr, cb, data, destroy ptr) uint32
	gtkWidgetRemoveTickCallback             func(w ptr, id uint32)
	gtkWidgetMnemonicActivate               func(w ptr, groupCycling bool) bool
	gtkWidgetGetFocusChild                  func(w ptr) ptr
	gtkWidgetPick                           func(w ptr, x, y float64, flags int32) ptr
	gtkWidgetIsAncestor                     func(w, ancestor ptr) bool
	gtkWidgetSetReceivesDefault             func(w ptr, v bool)
	gtkNativeGetSurface                     func(n ptr) ptr
	gtkNativeGetSurfaceTransform            func(n ptr, x, y *float64)
	gtkBoxNew                               func(orientation int32, spacing int32) ptr
	gtkBoxAppend                            func(box, child ptr)
	gtkBoxPrepend                           func(box, child ptr)
	gtkBoxRemove                            func(box, child ptr)
	gtkBoxInsertChildAfter                  func(box, child, sibling ptr)
	gtkOverlayNew                           func() ptr
	gtkOverlaySetChild                      func(o, w ptr)
	gtkOverlayAddOverlay                    func(o, w ptr)
	gtkOverlayRemoveOverlay                 func(o, w ptr)
	gtkOverlaySetMeasureOverlay             func(o, w ptr, v bool)
	gtkOverlaySetClipOverlay                func(o, w ptr, v bool)
	gtkFixedNew                             func() ptr
	gtkFixedPut                             func(f, w ptr, x, y float64)
	gtkFixedMove                            func(f, w ptr, x, y float64)
	gtkFixedRemove                          func(f, w ptr)
	gtkHeaderBarNew                         func() ptr
	gtkHeaderBarSetShowTitleButtons         func(b ptr, v bool)
	gtkHeaderBarSetDecorationLayout         func(b ptr, layout *byte)
	gtkWindowControlsNew                    func(side int32) ptr
	gtkWindowControlsSetDecorationLayout    func(c ptr, layout *byte)
	gtkHeaderBarSetTitleWidget              func(b, w ptr)
	gtkWindowHandleNew                      func() ptr
	gtkWindowHandleSetChild                 func(h, w ptr)
	gtkCSSProviderNew                       func() ptr
	gtkCSSProviderLoadFromString            func(p ptr, css *byte) // 4.12
	gtkStyleContextAddProviderForDisplay    func(d, provider ptr, priority uint32)
	gtkStyleContextRemoveProviderForDisplay func(d, provider ptr)
	gtkSettingsGetDefault                   func() ptr
	gtkSettingsResetProperty                func(settings ptr, name *byte)
	gtkEventControllerSetPropagationPhase   func(c ptr, phase int32)
	gtkEventControllerGetPropagationPhase   func(c ptr) int32
	gtkEventControllerGetCurrentEvent       func(c ptr) ptr
	gtkEventControllerGetCurrentEventTime   func(c ptr) uint32
	gtkEventControllerGetWidget             func(c ptr) ptr
	gtkEventControllerSetName               func(c ptr, name *byte)
	gtkEventControllerKeyNew                func() ptr
	gtkEventControllerKeySetIMContext       func(c, im ptr)
	gtkEventControllerMotionNew             func() ptr
	gtkEventControllerFocusNew              func() ptr
	gtkEventControllerScrollNew             func(flags int32) ptr
	gtkEventControllerLegacyNew             func() ptr
	gtkGestureClickNew                      func() ptr
	gtkGestureSingleSetButton               func(g ptr, button uint32)
	gtkGestureSingleGetCurrentButton        func(g ptr) uint32
	gtkGestureSetState                      func(g ptr, state int32) bool
	gtkGestureZoomNew                       func() ptr
	gtkGestureZoomGetScaleDelta             func(g ptr) float64
	gtkGetCurrentEventTime                  func() uint32 // gone in GTK 4: always 0 (GDK_CURRENT_TIME)
	gtkWidgetHasCSSClass                    func(w ptr, name *byte) bool
	gtkWidgetInsertAfter                    func(w, parent, previous ptr)
	gtkPopoverNew                           func() ptr
	gtkPopoverSetChild                      func(p, child ptr)
	gtkPopoverSetHasArrow                   func(p ptr, v bool)
	gtkPopoverSetAutohide                   func(p ptr, v bool)
	gtkPopoverGetAutohide                   func(p ptr) bool
	gtkPopoverSetPointingTo                 func(p ptr, r *gdkRectangle)
	gtkPopoverSetPosition                   func(p ptr, pos int32)
	gtkPopoverSetOffset                     func(p ptr, x, y int32)
	gtkPopoverPopup                         func(p ptr)
	gtkPopoverPopdown                       func(p ptr)
	gtkPopoverPresent                       func(p ptr)
	gdkToplevelSizeSetSize                  func(s ptr, w, h int32)
	gtkWidgetGetCursor                      func(w ptr) ptr
	gdkDNDEventGetDrop                      func(e ptr) ptr
	gdkDropGetFormats                       func(d ptr) ptr
	gdkDropGetDrag                          func(d ptr) ptr
	gdkContentFormatsContainMimeType        func(f ptr, mime *byte) bool
	gtkAboutDialogNew                       func() ptr
	gtkAboutDialogSetProgramName            func(d ptr, s *byte)
	gtkAboutDialogSetVersion                func(d ptr, s *byte)
	gtkAboutDialogSetCopyright              func(d ptr, s *byte)
	gtkAboutDialogSetComments               func(d ptr, s *byte)
	gtkAboutDialogSetLogo                   func(d, paintable ptr)
)

// WebKitGTK, JavaScriptCore, libsoup and cairo.
var (
	webkitWebContextGetDefault                        func() ptr
	webkitWebContextRegisterURIScheme                 func(ctx ptr, scheme *byte, cb ptr, data ptr, destroy ptr)
	webkitWebContextGetSecurityManager                func(ctx ptr) ptr
	webkitNetworkSessionGetDefault                    func() ptr
	webkitNetworkSessionNew                           func(dataDir, cacheDir *byte) ptr
	webkitNetworkSessionNewEphemeral                  func() ptr
	webkitNetworkSessionGetWebsiteDataManager         func(s ptr) ptr
	webkitNetworkSessionGetCookieManager              func(s ptr) ptr
	webkitNetworkSessionAllowTLSCertificateForHost    func(s, cert ptr, host *byte)
	webkitWebContextSetPreferredLanguages             func(ctx ptr, languages **byte)
	webkitWebsiteDataManagerClear                     func(m ptr, types uint32, timespan int64, cancellable ptr, cb ptr, data ptr)
	webkitWebsiteDataManagerClearFinish               func(m, res ptr, err *ptr) bool
	webkitDownloadGetWebView                          func(d ptr) ptr
	webkitDownloadGetRequest                          func(d ptr) ptr
	webkitDownloadSetDestination                      func(d ptr, uri *byte)
	webkitDownloadSetAllowOverwrite                   func(d ptr, v bool)
	webkitDownloadCancel                              func(d ptr)
	webkitResponsePolicyDecisionGetResponse           func(d ptr) ptr
	webkitResponsePolicyDecisionIsMIMETypeSupported   func(d ptr) bool
	webkitPolicyDecisionDownload                      func(d ptr)
	webkitURIResponseGetURI                           func(r ptr) ptr
	webkitURIResponseGetHTTPHeaders                   func(r ptr) ptr
	webkitSecurityManagerRegisterSecure               func(m ptr, scheme *byte)
	webkitSecurityManagerRegisterCORS                 func(m ptr, scheme *byte)
	webkitUserContentManagerNew                       func() ptr
	webkitUserContentManagerRegisterHandler           func(ucm ptr, name, world *byte) bool
	webkitUserContentManagerUnregisterHandler         func(ucm ptr, name, world *byte)
	webkitUserContentManagerAddScript                 func(ucm, script ptr)
	webkitUserContentManagerRemoveAllScripts          func(ucm ptr)
	webkitUserScriptNew                               func(src *byte, frames, time int32, allow, block ptr) ptr
	webkitUserScriptUnref                             func(s ptr)
	webkitWebViewGetSettings                          func(wv ptr) ptr
	webkitSettingsSetEnableDeveloperExtras            func(s ptr, v bool)
	webkitSettingsSetUserAgent                        func(s ptr, ua *byte)
	webkitSettingsGetUserAgent                        func(s ptr) ptr
	webkitSettingsSetAllowFileAccessFromFileURLs      func(s ptr, v bool)
	webkitSettingsSetJavascriptCanAccessClipboard     func(s ptr, v bool)
	webkitWebViewLoadURI                              func(wv ptr, uri *byte)
	webkitWebViewLoadHTML                             func(wv ptr, html *byte, base *byte)
	webkitWebViewReload                               func(wv ptr)
	webkitWebViewReloadBypassCache                    func(wv ptr)
	webkitWebViewStopLoading                          func(wv ptr)
	webkitWebViewGoBack                               func(wv ptr)
	webkitWebViewGoForward                            func(wv ptr)
	webkitWebViewCanGoBack                            func(wv ptr) bool
	webkitWebViewCanGoForward                         func(wv ptr) bool
	webkitWebViewIsLoading                            func(wv ptr) bool
	webkitWebViewGetURI                               func(wv ptr) ptr
	webkitWebViewGetTitle                             func(wv ptr) ptr
	webkitWebViewSetZoomLevel                         func(wv ptr, z float64)
	webkitWebViewGetZoomLevel                         func(wv ptr) float64
	webkitWebViewSetBackgroundColor                   func(wv ptr, rgba *gdkRGBA)
	webkitWebViewIsPlayingAudio                       func(wv ptr) bool
	webkitWebViewSetIsMuted                           func(wv ptr, muted bool) // 2.30+
	webkitWebViewGetIsMuted                           func(wv ptr) bool        // 2.30+
	webkitWebViewGetCaptureState                      [3]func(wv ptr) int32
	webkitWebViewSetCaptureState                      [3]func(wv ptr, state int32)
	webkitWebViewEvaluateJavascript                   func(wv ptr, script *byte, length int, world, sourceURI *byte, cancellable, cb, data ptr)
	webkitWebViewCallAsyncJavascriptFunction          func(wv ptr, body *byte, length int, args ptr, world, sourceURI *byte, cancellable, cb, data ptr)
	webkitWebViewCallAsyncJavascriptFunctionFinish    func(wv, res ptr, err *ptr) ptr
	webkitWebViewGetInspector                         func(wv ptr) ptr
	webkitWebInspectorShow                            func(i ptr)
	webkitWebInspectorClose                           func(i ptr)
	webkitWebInspectorGetWebView                      func(i ptr) ptr
	webkitWebViewGetSnapshot                          func(wv ptr, region, options int32, cancellable, cb, data ptr)
	webkitWebViewGetSnapshotFinish                    func(wv, res ptr, err *ptr) ptr
	webkitWebViewExecuteEditingCommand                func(wv ptr, cmd *byte)
	webkitPrintOperationNew                           func(wv ptr) ptr
	webkitPrintOperationRunDialog                     func(op, parent ptr) int32
	webkitPrintOperationSetPrintSettings              func(op, settings ptr)
	webkitPrintOperationSetPageSetup                  func(op, setup ptr)
	webkitPrintOperationPrint                         func(op ptr)
	webkitSettingsGetPrintBackgrounds                 func(s ptr) bool
	gObjectGetData                                    func(obj ptr, key *byte) ptr
	webkitSettingsSetPrintBackgrounds                 func(s ptr, v bool)
	webkitUserMediaPermissionRequestGetType           func() uintptr
	webkitGeolocationPermissionRequestGetType         func() uintptr
	webkitNotificationPermissionRequestGetType        func() uintptr
	webkitUserMediaPermissionIsForAudioDevice         func(req ptr) bool
	webkitUserMediaPermissionIsForVideoDevice         func(req ptr) bool
	webkitPermissionRequestAllow                      func(req ptr)
	webkitPermissionRequestDeny                       func(req ptr)
	gTypeCheckInstanceIsA                             func(instance ptr, typ uintptr) bool
	gtkPrintSettingsNew                               func() ptr
	gtkPrintSettingsSet                               func(s ptr, key, value *byte)
	gtkPageSetupNew                                   func() ptr
	gtkPageSetupSetPaperSize                          func(setup, size ptr)
	gtkPageSetupSetOrientation                        func(setup ptr, orientation int32)
	gtkPageSetupSetTopMargin                          func(setup ptr, margin float64, unit int32)
	gtkPageSetupSetBottomMargin                       func(setup ptr, margin float64, unit int32)
	gtkPageSetupSetLeftMargin                         func(setup ptr, margin float64, unit int32)
	gtkPageSetupSetRightMargin                        func(setup ptr, margin float64, unit int32)
	gtkPaperSizeNewCustom                             func(name, displayName *byte, width, height float64, unit int32) ptr
	gtkPaperSizeFree                                  func(size ptr)
	gtkRecentManagerGetDefault                        func() ptr
	gtkRecentManagerAddItem                           func(manager ptr, uri *byte) bool
	gtkRecentManagerGetItems                          func(manager ptr) ptr
	gtkRecentInfoGetURI                               func(info ptr) ptr
	gtkRecentInfoHasApplication                       func(info, app ptr) bool
	gtkRecentInfoUnref                                func(info ptr)
	gGetApplicationName                               func() ptr
	gtkRecentManagerRemoveItem                        func(manager ptr, uri *byte, gerr ptr) bool
	gtkRecentManagerHasItem                           func(manager ptr, uri *byte) bool
	webkitNavigationPolicyDecisionGetNavigationAction func(d ptr) ptr
	webkitNavigationActionGetTargetFrameInfo          func(a ptr) ptr  // 2.56+
	webkitFrameInfoIsMainFrame                        func(f ptr) bool // 2.56+
	webkitNavigationActionGetRequest                  func(a ptr) ptr
	webkitNavigationActionGetNavigationType           func(a ptr) int32
	webkitNavigationActionIsUserGesture               func(a ptr) bool
	webkitURIRequestGetURI                            func(r ptr) ptr
	webkitPolicyDecisionUse                           func(d ptr)
	webkitPolicyDecisionUseWithPolicies               func(d ptr, p ptr)
	webkitWebsitePoliciesNewWithPolicies              func(name *byte, value int32, end ptr) ptr
	webkitPolicyDecisionIgnore                        func(d ptr)
	webkitURISchemeRequestGetURI                      func(r ptr) ptr
	webkitURISchemeRequestGetHTTPMethod               func(r ptr) ptr
	webkitURISchemeRequestGetHTTPHeaders              func(r ptr) ptr
	webkitURISchemeRequestGetHTTPBody                 func(r ptr) ptr
	webkitURISchemeRequestGetWebView                  func(r ptr) ptr
	webkitURISchemeRequestFinishWithResponse          func(r, resp ptr)
	webkitURISchemeRequestFinishError                 func(r, gerr ptr)
	webkitURISchemeRequestFinish                      func(r ptr, stream ptr, length int64, contentType *byte)
	webkitURISchemeResponseNew                        func(stream ptr, length int64) ptr
	webkitURISchemeResponseSetStatus                  func(resp ptr, status uint32, reason *byte)
	webkitURISchemeResponseSetContentType             func(resp ptr, ct *byte)
	webkitURISchemeResponseSetHTTPHeaders             func(resp, headers ptr)

	jscValueToString func(v ptr) ptr

	soupMessageHeadersNew     func(typ int32) ptr
	soupMessageHeadersAppend  func(h ptr, name, value *byte)
	soupMessageHeadersForeach func(h ptr, fn ptr, data ptr)
	soupMessageHeadersGetOne  func(h ptr, name *byte) ptr

	cairoSurfaceWriteToPNGStream func(surface ptr, write ptr, closure ptr) int32
	cairoSurfaceDestroy          func(s ptr)
)

var webkitVersion string

func load() error {
	var err error
	if libGLib, err = open("libglib-2.0.so.0"); err != nil {
		return err
	}
	if libGObject, err = open("libgobject-2.0.so.0"); err != nil {
		return err
	}
	if libGIO, err = open("libgio-2.0.so.0"); err != nil {
		return err
	}
	// gtk4-layer-shell takes over some functions of libwayland-client,
	// which it must come before: it is loaded first, where it may serve.
	preloadLayerShell()
	if libGTK, err = open("libgtk-4.so.1"); err != nil {
		return fmt.Errorf("%w (install GTK 4.14 or later: libgtk-4-1 on Debian/Ubuntu, gtk4 on Fedora and Arch)", err)
	}
	libGDK = libGTK // GDK is part of libgtk-4
	if err := checkGTKVersion(); err != nil {
		return err
	}
	if libCairo, err = open("libcairo.so.2"); err != nil {
		return err
	}
	if libPixbuf, err = open("libgdk_pixbuf-2.0.so.0"); err != nil {
		return err
	}

	g := libGLib
	mustBind(g, &gFree, "g_free")
	mustBind(g, &gErrorFree, "g_error_free")
	mustBind(g, &gStrfreev, "g_strfreev")
	mustBind(g, &gFilenameFromURI, "g_filename_from_uri")
	mustBind(g, &gErrorNewLiteral, "g_error_new_literal")
	mustBind(g, &gQuarkFromString, "g_quark_from_string")
	mustBind(g, &gSetPrgname, "g_set_prgname")
	mustBind(g, &gGetPrgname, "g_get_prgname")
	mustBind(g, &gIdleAddFull, "g_idle_add_full")
	mustBind(g, &gTimeoutAdd, "g_timeout_add")
	mustBind(g, &gMainContextIteration, "g_main_context_iteration")
	mustBind(g, &gMainContextWakeup, "g_main_context_wakeup")
	mustBind(g, &gMainLoopNew, "g_main_loop_new")
	mustBind(g, &gMainLoopRun, "g_main_loop_run")
	mustBind(g, &gMainLoopQuit, "g_main_loop_quit")
	mustBind(g, &gMainLoopUnref, "g_main_loop_unref")
	mustBind(g, &gSlistFree, "g_slist_free")
	mustBind(g, &gListAppend, "g_list_append")
	mustBind(g, &gListFree, "g_list_free")
	mustBind(g, &gGetApplicationName, "g_get_application_name")
	mustBind(g, &gVariantNewUTF8, "g_variant_new_string")
	mustBind(g, &gVariantNewUint32, "g_variant_new_uint32")
	mustBind(g, &gVariantNewInt32, "g_variant_new_int32")
	mustBind(g, &gVariantNewTuple, "g_variant_new_tuple")
	mustBind(g, &gVariantNewArray, "g_variant_new_array")
	mustBind(g, &gVariantTypeNew, "g_variant_type_new")
	mustBind(g, &gVariantTypeFree, "g_variant_type_free")
	mustBind(g, &gVariantGetChildValue, "g_variant_get_child_value")
	mustBind(g, &gVariantGetUint32, "g_variant_get_uint32")
	mustBind(g, &gVariantGetUint64, "g_variant_get_uint64")
	mustBind(g, &gVariantGetBoolean, "g_variant_get_boolean")
	mustBind(g, &gVariantGetDouble, "g_variant_get_double")
	mustBind(g, &gVariantGetString, "g_variant_get_string")
	mustBind(g, &gVariantRef, "g_variant_ref")
	mustBind(g, &gVariantUnref, "g_variant_unref")
	mustBind(g, &gVariantGetVariant, "g_variant_get_variant")
	mustBind(g, &gVariantGetTypeString, "g_variant_get_type_string")
	mustBind(g, &gVariantNewBoolean, "g_variant_new_boolean")
	mustBind(g, &gVariantNewDictEntry, "g_variant_new_dict_entry")
	mustBind(g, &gVariantNewVariant, "g_variant_new_variant")
	mustBind(g, &gVariantNewDouble, "g_variant_new_double")
	mustBind(g, &gVariantNewInt64, "g_variant_new_int64")
	mustBind(g, &gVariantNewObjectPath, "g_variant_new_object_path")
	mustBind(g, &gVariantLookupValue, "g_variant_lookup_value")
	mustBind(g, &gVariantNChildren, "g_variant_n_children")

	o := libGObject
	mustBind(o, &gSignalConnectData, "g_signal_connect_data")
	mustBind(o, &gSignalHandlerDisconnect, "g_signal_handler_disconnect")
	mustBind(o, &gObjectRef, "g_object_ref")
	mustBind(o, &gObjectRefSink, "g_object_ref_sink")
	mustBind(o, &gObjectUnref, "g_object_unref")
	mustBind(o, &gObjectSetBool, "g_object_set")
	mustBind(o, &gObjectSetInt, "g_object_set")
	mustBind(o, &gObjectSetStr, "g_object_set")
	mustBind(o, &gObjectGetPtr, "g_object_get")

	i := libGIO
	mustBind(i, &gUnixInputStreamNew, "g_unix_input_stream_new")
	mustBind(i, &gInputStreamReadAll, "g_input_stream_read_all")
	mustBind(i, &gAppInfoLaunchDefaultForURI, "g_app_info_launch_default_for_uri")
	mustBind(i, &gAppInfoGetDefaultForURIScheme, "g_app_info_get_default_for_uri_scheme")
	mustBind(i, &gAppInfoGetID, "g_app_info_get_id")
	mustBind(i, &gAppInfoGetDefaultForType, "g_app_info_get_default_for_type")
	mustBind(i, &gFileNewForPath, "g_file_new_for_path")
	mustBind(i, &gFileGetURI, "g_file_get_uri")
	mustBind(i, &gFileTrash, "g_file_trash")
	mustBind(i, &gBusGet, "g_bus_get")
	mustBind(i, &gBusGetFinish, "g_bus_get_finish")
	mustBind(i, &gBusGetSync, "g_bus_get_sync")
	mustBind(i, &gDBusConnectionEmitSignal, "g_dbus_connection_emit_signal")
	mustBind(i, &gDBusConnectionCallSync, "g_dbus_connection_call_sync")
	mustBind(i, &gDBusConnectionSignalSubscribe, "g_dbus_connection_signal_subscribe")
	mustBind(i, &gDBusConnectionGetUniqueName, "g_dbus_connection_get_unique_name")
	mustBind(i, &gNetworkMonitorGetDefault, "g_network_monitor_get_default")
	mustBind(i, &gNetworkMonitorGetNetworkAvailable, "g_network_monitor_get_network_available")
	mustBind(i, &gNetworkMonitorGetNetworkMetered, "g_network_monitor_get_network_metered")

	p := libPixbuf
	t := libGTK
	mustBind(t, &gdkDisplayGetDefault, "gdk_display_get_default")
	mustBind(t, &gdkDisplayGetMonitors, "gdk_display_get_monitors")
	mustBind(t, &gdkDisplayGetMonitorAtSurface, "gdk_display_get_monitor_at_surface")
	mustBind(t, &gdkDisplayGetDefaultSeat, "gdk_display_get_default_seat")
	mustBind(t, &gdkDisplayGetClipboard, "gdk_display_get_clipboard")
	mustBind(t, &gdkDisplayIsComposited, "gdk_display_is_composited")
	mustBind(t, &gdkDisplayIsRGBA, "gdk_display_is_rgba")
	mustBind(t, &gdkDisplayBeep, "gdk_display_beep")
	mustBind(t, &gdkDisplayMapKeyval, "gdk_display_map_keyval")
	mustBind(t, &gdkDisplayTranslateKey, "gdk_display_translate_key")
	mustBind(t, &gdkMonitorGetGeometry, "gdk_monitor_get_geometry")
	mustBind(t, &gdkMonitorGetScaleFactor, "gdk_monitor_get_scale_factor")
	mustBind(t, &gdkMonitorGetScale, "gdk_monitor_get_scale")
	mustBind(t, &gdkMonitorGetRefreshRate, "gdk_monitor_get_refresh_rate")
	mustBind(t, &gdkMonitorGetModel, "gdk_monitor_get_model")
	mustBind(t, &gdkMonitorGetConnector, "gdk_monitor_get_connector")
	mustBind(t, &gdkMonitorIsValid, "gdk_monitor_is_valid")
	mustBind(t, &gdkSeatGetPointer, "gdk_seat_get_pointer")
	mustBind(t, &gdkSeatGetKeyboard, "gdk_seat_get_keyboard")
	mustBind(t, &gdkSeatGetDevices, "gdk_seat_get_devices")
	mustBind(t, &gdkDeviceGetSource, "gdk_device_get_source")
	mustBind(t, &gdkSurfaceGetDevicePosition, "gdk_surface_get_device_position")
	mustBind(t, &gdkSurfaceGetDisplay, "gdk_surface_get_display")
	mustBind(t, &gdkSurfaceGetWidth, "gdk_surface_get_width")
	mustBind(t, &gdkSurfaceGetHeight, "gdk_surface_get_height")
	mustBind(t, &gdkSurfaceGetScaleFactor, "gdk_surface_get_scale_factor")
	mustBind(t, &gdkSurfaceGetScale, "gdk_surface_get_scale")
	mustBind(t, &gdkSurfaceGetFrameClock, "gdk_surface_get_frame_clock")
	mustBind(t, &gdkSurfaceSetInputRegion, "gdk_surface_set_input_region")
	mustBind(t, &gdkSurfaceGetMapped, "gdk_surface_get_mapped")
	mustBind(t, &gdkToplevelGetState, "gdk_toplevel_get_state")
	mustBind(t, &gdkToplevelBeginMove, "gdk_toplevel_begin_move")
	mustBind(t, &gdkToplevelBeginResize, "gdk_toplevel_begin_resize")
	mustBind(t, &gdkToplevelSetIconList, "gdk_toplevel_set_icon_list")
	mustBind(t, &gdkToplevelSetStartupID, "gdk_toplevel_set_startup_id")
	mustBind(t, &gdkCursorNewFromName, "gdk_cursor_new_from_name")
	mustBind(t, &gdkKeyvalFromName, "gdk_keyval_from_name")
	mustBind(t, &gdkKeyvalName, "gdk_keyval_name")
	mustBind(t, &gdkKeyvalToLower, "gdk_keyval_to_lower")
	mustBind(t, &gdkKeyvalToUnicode, "gdk_keyval_to_unicode")
	mustBind(t, &gdkUnicodeToKeyval, "gdk_unicode_to_keyval")
	mustBind(t, &gdkTextureNewForPixbuf, "gdk_texture_new_for_pixbuf")
	mustBind(t, &gdkTextureNewFromBytes, "gdk_texture_new_from_bytes")
	mustBind(t, &gdkTextureSaveToPNGBytes, "gdk_texture_save_to_png_bytes")
	mustBind(t, &gdkTextureDownload, "gdk_texture_download")
	mustBind(t, &gdkMemoryTextureNew, "gdk_memory_texture_new")
	mustBind(t, &gdkFrameClockGetFrameTime, "gdk_frame_clock_get_frame_time")
	mustBind(t, &gdkFrameClockGetRefreshInfo, "gdk_frame_clock_get_refresh_info")
	mustBind(t, &gdkFrameClockGetFPS, "gdk_frame_clock_get_fps")
	mustBind(t, &gdkEventRef, "gdk_event_ref")
	mustBind(t, &gdkDisplayPutEvent, "gdk_display_put_event")
	mustBind(t, &gdkEventUnref, "gdk_event_unref")
	mustBind(t, &gdkEventGetEventType, "gdk_event_get_event_type")
	mustBind(t, &gdkEventGetSurface, "gdk_event_get_surface")
	mustBind(t, &gdkEventGetDevice, "gdk_event_get_device")
	mustBind(t, &gdkEventGetDeviceTool, "gdk_event_get_device_tool")
	mustBind(t, &gdkEventGetTime, "gdk_event_get_time")
	mustBind(t, &gdkEventGetModifierState, "gdk_event_get_modifier_state")
	mustBind(t, &gdkEventGetPosition, "gdk_event_get_position")
	mustBind(t, &gdkEventGetAxis, "gdk_event_get_axis")
	mustBind(t, &gdkEventGetEventSequence, "gdk_event_get_event_sequence")
	mustBind(t, &gdkEventGetPointerEmulated, "gdk_event_get_pointer_emulated")
	mustBind(t, &gdkButtonEventGetButton, "gdk_button_event_get_button")
	mustBind(t, &gdkKeyEventGetKeyval, "gdk_key_event_get_keyval")
	mustBind(t, &gdkKeyEventGetKeycode, "gdk_key_event_get_keycode")
	mustBind(t, &gdkKeyEventGetLevel, "gdk_key_event_get_level")
	mustBind(t, &gdkKeyEventGetLayout, "gdk_key_event_get_layout")
	mustBind(t, &gdkKeyEventIsModifier, "gdk_key_event_is_modifier")
	mustBind(t, &gdkKeyEventGetConsumedMods, "gdk_key_event_get_consumed_modifiers")
	mustBind(t, &gdkScrollEventGetDeltas, "gdk_scroll_event_get_deltas")
	mustBind(t, &gdkScrollEventGetDirection, "gdk_scroll_event_get_direction")
	mustBind(t, &gdkScrollEventGetUnit, "gdk_scroll_event_get_unit")
	mustBind(t, &gdkScrollEventIsStop, "gdk_scroll_event_is_stop")
	mustBind(t, &gdkCrossingEventGetMode, "gdk_crossing_event_get_mode")
	mustBind(t, &gdkTouchpadEventGetGesturePhase, "gdk_touchpad_event_get_gesture_phase")
	mustBind(t, &gdkTouchpadEventGetPinchScale, "gdk_touchpad_event_get_pinch_scale")
	mustBind(t, &gdkDeviceToolGetToolType, "gdk_device_tool_get_tool_type")
	mustBind(p, &gdkPixbufScaleSimple, "gdk_pixbuf_scale_simple")
	mustBind(p, &gdkPixbufGetWidth, "gdk_pixbuf_get_width")
	mustBind(p, &gdkPixbufGetHeight, "gdk_pixbuf_get_height")
	mustBind(p, &gdkPixbufLoaderNew, "gdk_pixbuf_loader_new")
	mustBind(p, &gdkPixbufLoaderWrite, "gdk_pixbuf_loader_write")
	mustBind(p, &gdkPixbufLoaderClose, "gdk_pixbuf_loader_close")
	mustBind(p, &gdkPixbufLoaderGetPixbuf, "gdk_pixbuf_loader_get_pixbuf")
	mustBind(p, &gdkPixbufSaveToBufferv, "gdk_pixbuf_save_to_bufferv")
	mustBind(i, &gListModelGetNItems, "g_list_model_get_n_items")
	mustBind(i, &gListModelGetItem, "g_list_model_get_item")
	mustBind(g, &gBytesNew, "g_bytes_new")
	mustBind(g, &gBytesNewTake, "g_bytes_new_take")
	mustBind(g, &gBytesNewWithFreeFunc, "g_bytes_new_with_free_func")
	mustBind(g, &gBytesUnref, "g_bytes_unref")
	mustBind(g, &gBytesGetData, "g_bytes_get_data")
	mustBind(g, &gMalloc, "g_malloc")
	mustBind(t, &gtkInitCheck, "gtk_init_check")
	mustBind(t, &gtkWindowNew, "gtk_window_new")
	mustBind(t, &gtkWindowSetTitle, "gtk_window_set_title")
	mustBind(t, &gtkWindowGetTitle, "gtk_window_get_title")
	mustBind(t, &gtkWindowSetDefaultSize, "gtk_window_set_default_size")
	mustBind(t, &gtkWindowGetDefaultSize, "gtk_window_get_default_size")
	mustBind(t, &gtkWindowSetResizable, "gtk_window_set_resizable")
	mustBind(t, &gtkWindowGetResizable, "gtk_window_get_resizable")
	mustBind(t, &gtkWindowSetDecorated, "gtk_window_set_decorated")
	mustBind(t, &gtkWindowSetTitlebar, "gtk_window_set_titlebar")
	mustBind(t, &gtkWindowSetDeletable, "gtk_window_set_deletable")
	mustBind(t, &gtkWindowGetDeletable, "gtk_window_get_deletable")
	mustBind(t, &gtkWindowSetTransientFor, "gtk_window_set_transient_for")
	mustBind(t, &gtkWindowSetModal, "gtk_window_set_modal")
	mustBind(t, &gtkWindowSetChild, "gtk_window_set_child")
	mustBind(t, &gtkWindowSetHideOnClose, "gtk_window_set_hide_on_close")
	mustBind(t, &gtkWindowSetHandleMenubarAccel, "gtk_window_set_handle_menubar_accel")
	mustBind(t, &gtkWindowPresent, "gtk_window_present")
	mustBind(t, &gtkWindowPresentWithTime, "gtk_window_present_with_time")
	mustBind(t, &gtkWindowClose, "gtk_window_close")
	mustBind(t, &gtkWindowDestroy, "gtk_window_destroy")
	mustBind(t, &gtkWindowMinimize, "gtk_window_minimize")
	mustBind(t, &gtkWindowUnminimize, "gtk_window_unminimize")
	mustBind(t, &gtkWindowMaximize, "gtk_window_maximize")
	mustBind(t, &gtkWindowUnmaximize, "gtk_window_unmaximize")
	mustBind(t, &gtkWindowFullscreen, "gtk_window_fullscreen")
	mustBind(t, &gtkWindowUnfullscreen, "gtk_window_unfullscreen")
	mustBind(t, &gtkWindowIsActive, "gtk_window_is_active")
	mustBind(t, &gtkWindowIsMaximized, "gtk_window_is_maximized")
	mustBind(t, &gtkWindowIsFullscreen, "gtk_window_is_fullscreen")
	mustBind(t, &gtkWindowIsSuspended, "gtk_window_is_suspended")
	mustBind(t, &gtkWindowGetFocus, "gtk_window_get_focus")
	mustBind(t, &gtkWindowSetFocus, "gtk_window_set_focus")
	mustBind(t, &gtkWindowGetToplevels, "gtk_window_get_toplevels")
	mustBind(t, &gtkWidgetSetDirection, "gtk_widget_set_direction")
	mustBind(t, &gtkWidgetSetDefaultDirection, "gtk_widget_set_default_direction")
	mustBind(t, &gtkWidgetSetVisible, "gtk_widget_set_visible")
	mustBind(t, &gtkWidgetGetVisible, "gtk_widget_get_visible")
	mustBind(t, &gtkWidgetGetMapped, "gtk_widget_get_mapped")
	mustBind(t, &gtkWidgetGetRealized, "gtk_widget_get_realized")
	mustBind(t, &gtkWidgetRealize, "gtk_widget_realize")
	mustBind(t, &gtkWidgetSetOpacity, "gtk_widget_set_opacity")
	mustBind(t, &gtkWidgetGetOpacity, "gtk_widget_get_opacity")
	mustBind(t, &gtkWidgetGrabFocus, "gtk_widget_grab_focus")
	mustBind(t, &gtkWidgetHasFocus, "gtk_widget_has_focus")
	mustBind(t, &gtkWidgetIsFocus, "gtk_widget_is_focus")
	mustBind(t, &gtkWidgetSetFocusable, "gtk_widget_set_focusable")
	mustBind(t, &gtkWidgetSetCanFocus, "gtk_widget_set_can_focus")
	mustBind(t, &gtkWidgetSetFocusOnClick, "gtk_widget_set_focus_on_click")
	mustBind(t, &gtkWidgetSetCanTarget, "gtk_widget_set_can_target")
	mustBind(t, &gtkWidgetSetSensitive, "gtk_widget_set_sensitive")
	mustBind(t, &gtkWidgetIsSensitive, "gtk_widget_is_sensitive")
	mustBind(t, &gtkWidgetSetTooltipText, "gtk_widget_set_tooltip_text")
	mustBind(t, &gtkWidgetSetHalign, "gtk_widget_set_halign")
	mustBind(t, &gtkWidgetSetValign, "gtk_widget_set_valign")
	mustBind(t, &gtkWidgetSetHexpand, "gtk_widget_set_hexpand")
	mustBind(t, &gtkWidgetSetVexpand, "gtk_widget_set_vexpand")
	mustBind(t, &gtkWidgetSetSizeRequest, "gtk_widget_set_size_request")
	mustBind(t, &gtkWidgetMeasure, "gtk_widget_measure")
	mustBind(t, &gtkWidgetGetWidth, "gtk_widget_get_width")
	mustBind(t, &gtkWidgetGetHeight, "gtk_widget_get_height")
	mustBind(t, &gtkWidgetGetNative, "gtk_widget_get_native")
	mustBind(t, &gtkWidgetGetRoot, "gtk_widget_get_root")
	mustBind(t, &gtkWidgetGetParent, "gtk_widget_get_parent")
	mustBind(t, &gtkWidgetGetDisplay, "gtk_widget_get_display")
	mustBind(t, &gtkWidgetGetScaleFactor, "gtk_widget_get_scale_factor")
	mustBind(t, &gtkWidgetAddCSSClass, "gtk_widget_add_css_class")
	mustBind(t, &gtkWidgetRemoveCSSClass, "gtk_widget_remove_css_class")
	mustBind(t, &gtkWidgetSetName, "gtk_widget_set_name")
	mustBind(t, &gtkWidgetSetCursor, "gtk_widget_set_cursor")
	mustBind(t, &gtkWidgetSetCursorFromName, "gtk_widget_set_cursor_from_name")
	mustBind(t, &gtkWidgetAddController, "gtk_widget_add_controller")
	mustBind(t, &gtkWidgetRemoveController, "gtk_widget_remove_controller")
	mustBind(t, &gtkWidgetInsertActionGroup, "gtk_widget_insert_action_group")
	mustBind(t, &gtkWidgetActivateAction, "gtk_widget_activate_action")
	mustBind(t, &gtkWidgetComputePoint, "gtk_widget_compute_point")
	mustBind(t, &gtkWidgetComputeBounds, "gtk_widget_compute_bounds")
	mustBind(t, &gtkWidgetSetParent, "gtk_widget_set_parent")
	mustBind(t, &gtkWidgetUnparent, "gtk_widget_unparent")
	mustBind(t, &gtkWidgetQueueDraw, "gtk_widget_queue_draw")
	mustBind(t, &gtkWidgetQueueResize, "gtk_widget_queue_resize")
	mustBind(t, &gtkWidgetQueueAllocate, "gtk_widget_queue_allocate")
	mustBind(t, &gtkWidgetSetOverflow, "gtk_widget_set_overflow")
	mustBind(t, &gtkWidgetGetFirstChild, "gtk_widget_get_first_child")
	mustBind(t, &gtkWidgetGetChildVisible, "gtk_widget_get_child_visible")
	mustBind(t, &gtkWidgetGetNextSibling, "gtk_widget_get_next_sibling")
	mustBind(t, &gtkWidgetAddTickCallback, "gtk_widget_add_tick_callback")
	mustBind(t, &gtkWidgetRemoveTickCallback, "gtk_widget_remove_tick_callback")
	mustBind(t, &gtkWidgetMnemonicActivate, "gtk_widget_mnemonic_activate")
	mustBind(t, &gtkWidgetGetFocusChild, "gtk_widget_get_focus_child")
	mustBind(t, &gtkWidgetPick, "gtk_widget_pick")
	mustBind(t, &gtkWidgetIsAncestor, "gtk_widget_is_ancestor")
	mustBind(t, &gtkWidgetSetReceivesDefault, "gtk_widget_set_receives_default")
	mustBind(t, &gtkNativeGetSurface, "gtk_native_get_surface")
	mustBind(t, &gtkNativeGetSurfaceTransform, "gtk_native_get_surface_transform")
	mustBind(t, &gtkBoxNew, "gtk_box_new")
	mustBind(t, &gtkBoxAppend, "gtk_box_append")
	mustBind(t, &gtkBoxPrepend, "gtk_box_prepend")
	mustBind(t, &gtkBoxRemove, "gtk_box_remove")
	mustBind(t, &gtkBoxInsertChildAfter, "gtk_box_insert_child_after")
	mustBind(t, &gtkOverlayNew, "gtk_overlay_new")
	mustBind(t, &gtkOverlaySetChild, "gtk_overlay_set_child")
	mustBind(t, &gtkOverlayAddOverlay, "gtk_overlay_add_overlay")
	mustBind(t, &gtkOverlayRemoveOverlay, "gtk_overlay_remove_overlay")
	mustBind(t, &gtkOverlaySetMeasureOverlay, "gtk_overlay_set_measure_overlay")
	mustBind(t, &gtkOverlaySetClipOverlay, "gtk_overlay_set_clip_overlay")
	mustBind(t, &gtkFixedNew, "gtk_fixed_new")
	mustBind(t, &gtkFixedPut, "gtk_fixed_put")
	mustBind(t, &gtkFixedMove, "gtk_fixed_move")
	mustBind(t, &gtkFixedRemove, "gtk_fixed_remove")
	mustBind(t, &gtkHeaderBarNew, "gtk_header_bar_new")
	mustBind(t, &gtkHeaderBarSetShowTitleButtons, "gtk_header_bar_set_show_title_buttons")
	mustBind(t, &gtkHeaderBarSetDecorationLayout, "gtk_header_bar_set_decoration_layout")
	mustBind(t, &gtkWindowControlsNew, "gtk_window_controls_new")
	mustBind(t, &gtkWindowControlsSetDecorationLayout, "gtk_window_controls_set_decoration_layout")
	mustBind(t, &gtkHeaderBarSetTitleWidget, "gtk_header_bar_set_title_widget")
	mustBind(t, &gtkWindowHandleNew, "gtk_window_handle_new")
	mustBind(t, &gtkWindowHandleSetChild, "gtk_window_handle_set_child")
	mustBind(t, &gtkCSSProviderNew, "gtk_css_provider_new")
	mustBind(t, &gtkCSSProviderLoadFromString, "gtk_css_provider_load_from_string")
	mustBind(t, &gtkStyleContextAddProviderForDisplay, "gtk_style_context_add_provider_for_display")
	mustBind(t, &gtkStyleContextRemoveProviderForDisplay, "gtk_style_context_remove_provider_for_display")
	mustBind(t, &gtkSettingsGetDefault, "gtk_settings_get_default")
	mustBind(t, &gtkSettingsResetProperty, "gtk_settings_reset_property")
	mustBind(t, &gtkEventControllerSetPropagationPhase, "gtk_event_controller_set_propagation_phase")
	mustBind(t, &gtkEventControllerGetPropagationPhase, "gtk_event_controller_get_propagation_phase")
	mustBind(t, &gtkEventControllerGetCurrentEvent, "gtk_event_controller_get_current_event")
	mustBind(t, &gtkEventControllerGetCurrentEventTime, "gtk_event_controller_get_current_event_time")
	mustBind(t, &gtkEventControllerGetWidget, "gtk_event_controller_get_widget")
	mustBind(t, &gtkEventControllerSetName, "gtk_event_controller_set_name")
	mustBind(t, &gtkEventControllerKeyNew, "gtk_event_controller_key_new")
	mustBind(t, &gtkEventControllerKeySetIMContext, "gtk_event_controller_key_set_im_context")
	mustBind(t, &gtkEventControllerMotionNew, "gtk_event_controller_motion_new")
	mustBind(t, &gtkEventControllerFocusNew, "gtk_event_controller_focus_new")
	mustBind(t, &gtkEventControllerScrollNew, "gtk_event_controller_scroll_new")
	mustBind(t, &gtkEventControllerLegacyNew, "gtk_event_controller_legacy_new")
	mustBind(t, &gtkGestureClickNew, "gtk_gesture_click_new")
	mustBind(t, &gtkGestureSingleSetButton, "gtk_gesture_single_set_button")
	mustBind(t, &gtkGestureSingleGetCurrentButton, "gtk_gesture_single_get_current_button")
	mustBind(t, &gtkGestureSetState, "gtk_gesture_set_state")
	mustBind(t, &gtkGestureZoomNew, "gtk_gesture_zoom_new")
	mustBind(t, &gtkGestureZoomGetScaleDelta, "gtk_gesture_zoom_get_scale_delta")
	mustBind(t, &gtkWidgetHasCSSClass, "gtk_widget_has_css_class")
	mustBind(t, &gtkWidgetInsertAfter, "gtk_widget_insert_after")
	mustBind(t, &gtkPopoverNew, "gtk_popover_new")
	mustBind(t, &gtkPopoverSetChild, "gtk_popover_set_child")
	mustBind(t, &gtkPopoverSetHasArrow, "gtk_popover_set_has_arrow")
	mustBind(t, &gtkPopoverSetAutohide, "gtk_popover_set_autohide")
	mustBind(t, &gtkPopoverGetAutohide, "gtk_popover_get_autohide")
	mustBind(t, &gtkPopoverSetPointingTo, "gtk_popover_set_pointing_to")
	mustBind(t, &gtkPopoverSetPosition, "gtk_popover_set_position")
	mustBind(t, &gtkPopoverSetOffset, "gtk_popover_set_offset")
	mustBind(t, &gtkPopoverPopup, "gtk_popover_popup")
	mustBind(t, &gtkPopoverPopdown, "gtk_popover_popdown")
	mustBind(t, &gtkPopoverPresent, "gtk_popover_present")
	mustBind(t, &gdkToplevelSizeSetSize, "gdk_toplevel_size_set_size")
	mustBind(t, &gtkWidgetGetCursor, "gtk_widget_get_cursor")
	mustBind(t, &gdkDNDEventGetDrop, "gdk_dnd_event_get_drop")
	mustBind(t, &gdkDropGetFormats, "gdk_drop_get_formats")
	mustBind(t, &gdkDropGetDrag, "gdk_drop_get_drag")
	mustBind(t, &gdkContentFormatsContainMimeType, "gdk_content_formats_contain_mime_type")
	mustBind(t, &gtkAboutDialogNew, "gtk_about_dialog_new")
	mustBind(t, &gtkAboutDialogSetProgramName, "gtk_about_dialog_set_program_name")
	mustBind(t, &gtkAboutDialogSetVersion, "gtk_about_dialog_set_version")
	mustBind(t, &gtkAboutDialogSetCopyright, "gtk_about_dialog_set_copyright")
	mustBind(t, &gtkAboutDialogSetComments, "gtk_about_dialog_set_comments")
	mustBind(t, &gtkAboutDialogSetLogo, "gtk_about_dialog_set_logo")
	mustBind(libGObject, &gTypeCheckInstanceIsA, "g_type_check_instance_is_a")
	mustBind(t, &gtkPrintSettingsNew, "gtk_print_settings_new")
	mustBind(t, &gtkPrintSettingsSet, "gtk_print_settings_set")
	mustBind(t, &gtkPageSetupNew, "gtk_page_setup_new")
	mustBind(t, &gtkPageSetupSetPaperSize, "gtk_page_setup_set_paper_size")
	mustBind(t, &gtkPageSetupSetOrientation, "gtk_page_setup_set_orientation")
	mustBind(t, &gtkPageSetupSetTopMargin, "gtk_page_setup_set_top_margin")
	mustBind(t, &gtkPageSetupSetBottomMargin, "gtk_page_setup_set_bottom_margin")
	mustBind(t, &gtkPageSetupSetLeftMargin, "gtk_page_setup_set_left_margin")
	mustBind(t, &gtkPageSetupSetRightMargin, "gtk_page_setup_set_right_margin")
	mustBind(t, &gtkPaperSizeNewCustom, "gtk_paper_size_new_custom")
	mustBind(t, &gtkPaperSizeFree, "gtk_paper_size_free")
	mustBind(t, &gtkRecentManagerGetDefault, "gtk_recent_manager_get_default")
	mustBind(t, &gtkRecentManagerAddItem, "gtk_recent_manager_add_item")
	mustBind(t, &gtkRecentManagerGetItems, "gtk_recent_manager_get_items")
	mustBind(t, &gtkRecentInfoGetURI, "gtk_recent_info_get_uri")
	mustBind(t, &gtkRecentInfoHasApplication, "gtk_recent_info_has_application")
	mustBind(t, &gtkRecentInfoUnref, "gtk_recent_info_unref")
	mustBind(t, &gtkRecentManagerRemoveItem, "gtk_recent_manager_remove_item")
	mustBind(t, &gtkRecentManagerHasItem, "gtk_recent_manager_has_item")
	mustBind(libCairo, &cairoSurfaceWriteToPNGStream, "cairo_surface_write_to_png_stream")
	mustBind(libCairo, &cairoSurfaceDestroy, "cairo_surface_destroy")

	gtkGetCurrentEventTime = func() uint32 { return 0 } // GDK_CURRENT_TIME: GTK 4 has no current event
	return nil
}

// gtkMinor is GTK's minor version, 14 or more: functions of later
// versions are bound where it has them.
var gtkMinor uint32

// checkGTKVersion says when libgtk-4 is older than 4.14, the first with
// what the backend needs (GtkGraphicsOffload, GdkDmabufTexture,
// fractional scales everywhere).
func checkGTKVersion() error {
	var major, minor, micro func() uint32
	if !bind(libGTK, &major, "gtk_get_major_version") || !bind(libGTK, &minor, "gtk_get_minor_version") ||
		!bind(libGTK, &micro, "gtk_get_micro_version") {
		return errors.New("libgtk-4.so.1 has no version")
	}
	gtkMinor = minor()
	if major() != 4 || gtkMinor < 14 {
		return fmt.Errorf("GTK %d.%d.%d is too old: MyGo needs GTK 4.14 or later", major(), gtkMinor, micro())
	}
	return nil
}

var (
	webKitOnce sync.Once
	errWebKit  error
	// webKitLoaded reports, from any thread, that webKit loaded the
	// libraries and bound their functions.
	webKitLoaded atomic.Bool
)

// schemeOnce gives WebKitGTK the appearance the app set before it loaded
// (colorSchemeToWebKit).
var schemeOnce sync.Once

// webKit loads WebKitGTK, JavaScriptCore and libsoup, the first time a
// window shows a web page or browsing data is cleared, and returns why they
// did not load. Windows that show Content need GTK alone: an app whose
// windows all do never loads them, which saves it some 75 libraries, 7 MB
// and 20 ms of startup.
//
// Loading only opens the libraries and binds functions, which any thread
// may do (WebViewAvailable). WebKitGTK takes the first thread that calls
// into it for its UI thread, and aborts when another calls later: the
// first call, persistCookies, waits for the main thread, whose users of
// WebKit all call webKit first.
func webKit() error {
	if !webViewBuilt {
		return errBuiltWithoutWebView
	}
	webKitOnce.Do(func() {
		errWebKit = loadWebKit()
		webKitLoaded.Store(errWebKit == nil)
	})
	if errWebKit == nil && theBackend != nil && libGIO != 0 && theBackend.IsMainThread() {
		flatpakAppOnce.Do(ensureFlatpakApp)
		cookiesOnce.Do(persistCookies)
		schemeOnce.Do(colorSchemeToWebKit)
	}
	return errWebKit
}

func loadWebKit() error {
	var err error
	if libWebKit, err = open("libwebkitgtk-6.0.so.4"); err != nil {
		return fmt.Errorf("%w (install WebKitGTK 6.0: libwebkitgtk-6.0-4 on Debian/Ubuntu, webkitgtk6.0 on Fedora, webkitgtk-6.0 on Arch)", err)
	}
	if libJSC, err = open("libjavascriptcoregtk-6.0.so.1"); err != nil {
		return err
	}
	configureJSCSignal(libJSC)
	if libSoup, err = open("libsoup-3.0.so.0"); err != nil {
		return err
	}
	bindCookies()
	bindAuth()

	w := libWebKit
	mustBind(w, &webkitWebContextGetDefault, "webkit_web_context_get_default")
	mustBind(w, &webkitWebContextRegisterURIScheme, "webkit_web_context_register_uri_scheme")
	mustBind(w, &webkitWebContextGetSecurityManager, "webkit_web_context_get_security_manager")
	mustBind(w, &webkitNetworkSessionGetDefault, "webkit_network_session_get_default")
	mustBind(w, &webkitNetworkSessionNew, "webkit_network_session_new")
	mustBind(w, &webkitNetworkSessionNewEphemeral, "webkit_network_session_new_ephemeral")
	mustBind(w, &webkitNetworkSessionGetWebsiteDataManager, "webkit_network_session_get_website_data_manager")
	mustBind(w, &webkitNetworkSessionGetCookieManager, "webkit_network_session_get_cookie_manager")
	mustBind(w, &webkitCookieManagerGetAcceptPolicy, "webkit_cookie_manager_get_accept_policy")
	mustBind(w, &webkitNetworkSessionAllowTLSCertificateForHost, "webkit_network_session_allow_tls_certificate_for_host")
	bind(w, &webkitWebContextSetPreferredLanguages, "webkit_web_context_set_preferred_languages")
	mustBind(w, &webkitWebsiteDataManagerClear, "webkit_website_data_manager_clear")
	mustBind(w, &webkitWebsiteDataManagerClearFinish, "webkit_website_data_manager_clear_finish")
	mustBind(w, &webkitDownloadGetWebView, "webkit_download_get_web_view")
	mustBind(w, &webkitDownloadGetRequest, "webkit_download_get_request")
	mustBind(w, &webkitDownloadSetDestination, "webkit_download_set_destination")
	mustBind(w, &webkitDownloadSetAllowOverwrite, "webkit_download_set_allow_overwrite")
	mustBind(w, &webkitDownloadCancel, "webkit_download_cancel")
	mustBind(w, &webkitResponsePolicyDecisionGetResponse, "webkit_response_policy_decision_get_response")
	mustBind(w, &webkitResponsePolicyDecisionIsMIMETypeSupported, "webkit_response_policy_decision_is_mime_type_supported")
	mustBind(w, &webkitPolicyDecisionDownload, "webkit_policy_decision_download")
	mustBind(w, &webkitURIResponseGetURI, "webkit_uri_response_get_uri")
	mustBind(w, &webkitURIResponseGetHTTPHeaders, "webkit_uri_response_get_http_headers")
	mustBind(w, &webkitSecurityManagerRegisterSecure, "webkit_security_manager_register_uri_scheme_as_secure")
	mustBind(w, &webkitSecurityManagerRegisterCORS, "webkit_security_manager_register_uri_scheme_as_cors_enabled")
	mustBind(w, &webkitUserContentManagerNew, "webkit_user_content_manager_new")
	mustBind(w, &webkitUserContentManagerRegisterHandler, "webkit_user_content_manager_register_script_message_handler")
	mustBind(w, &webkitUserContentManagerUnregisterHandler, "webkit_user_content_manager_unregister_script_message_handler")
	mustBind(w, &webkitUserContentManagerAddScript, "webkit_user_content_manager_add_script")
	mustBind(w, &webkitUserContentManagerRemoveAllScripts, "webkit_user_content_manager_remove_all_scripts")
	mustBind(w, &webkitUserScriptNew, "webkit_user_script_new")
	mustBind(w, &webkitUserScriptUnref, "webkit_user_script_unref")
	mustBind(w, &webkitWebViewGetSettings, "webkit_web_view_get_settings")
	mustBind(w, &webkitSettingsSetEnableDeveloperExtras, "webkit_settings_set_enable_developer_extras")
	mustBind(w, &webkitSettingsSetUserAgent, "webkit_settings_set_user_agent")
	mustBind(w, &webkitSettingsGetUserAgent, "webkit_settings_get_user_agent")
	mustBind(w, &webkitSettingsSetAllowFileAccessFromFileURLs, "webkit_settings_set_allow_file_access_from_file_urls")
	mustBind(w, &webkitSettingsSetJavascriptCanAccessClipboard, "webkit_settings_set_javascript_can_access_clipboard")
	mustBind(w, &webkitWebViewLoadURI, "webkit_web_view_load_uri")
	mustBind(w, &webkitWebViewLoadHTML, "webkit_web_view_load_html")
	mustBind(w, &webkitWebViewReload, "webkit_web_view_reload")
	mustBind(w, &webkitWebViewReloadBypassCache, "webkit_web_view_reload_bypass_cache")
	mustBind(w, &webkitWebViewStopLoading, "webkit_web_view_stop_loading")
	mustBind(w, &webkitWebViewGoBack, "webkit_web_view_go_back")
	mustBind(w, &webkitWebViewGoForward, "webkit_web_view_go_forward")
	mustBind(w, &webkitWebViewCanGoBack, "webkit_web_view_can_go_back")
	mustBind(w, &webkitWebViewCanGoForward, "webkit_web_view_can_go_forward")
	mustBind(w, &webkitWebViewIsLoading, "webkit_web_view_is_loading")
	mustBind(w, &webkitWebViewGetURI, "webkit_web_view_get_uri")
	mustBind(w, &webkitWebViewGetTitle, "webkit_web_view_get_title")
	mustBind(w, &webkitWebViewSetZoomLevel, "webkit_web_view_set_zoom_level")
	mustBind(w, &webkitWebViewGetZoomLevel, "webkit_web_view_get_zoom_level")
	mustBind(w, &webkitWebViewSetBackgroundColor, "webkit_web_view_set_background_color")
	bind(w, &webkitWebViewIsPlayingAudio, "webkit_web_view_is_playing_audio")
	// To turn WebKit's zoom gesture off (stopPinchZoom).
	bind(libGObject, &gObjectGetData, "g_object_get_data")
	if bind(w, &webkitWebViewSetIsMuted, "webkit_web_view_set_is_muted") {
		mustBind(w, &webkitWebViewGetIsMuted, "webkit_web_view_get_is_muted")
	}
	// The capture states of the camera, the microphone and the display
	// (2.34+), in the order of platform.CaptureKind.
	for kind, device := range [...]string{"camera", "microphone", "display"} {
		if bind(w, &webkitWebViewGetCaptureState[kind], "webkit_web_view_get_"+device+"_capture_state") {
			mustBind(w, &webkitWebViewSetCaptureState[kind], "webkit_web_view_set_"+device+"_capture_state")
		}
	}
	mustBind(w, &webkitWebViewEvaluateJavascript, "webkit_web_view_evaluate_javascript")
	bind(w, &webkitWebViewCallAsyncJavascriptFunction, "webkit_web_view_call_async_javascript_function")
	bind(w, &webkitWebViewCallAsyncJavascriptFunctionFinish, "webkit_web_view_call_async_javascript_function_finish")
	mustBind(w, &webkitWebViewGetInspector, "webkit_web_view_get_inspector")
	mustBind(w, &webkitWebInspectorShow, "webkit_web_inspector_show")
	mustBind(w, &webkitWebInspectorClose, "webkit_web_inspector_close")
	mustBind(w, &webkitWebInspectorGetWebView, "webkit_web_inspector_get_web_view")
	mustBind(w, &webkitWebViewGetSnapshot, "webkit_web_view_get_snapshot")
	mustBind(w, &webkitWebViewGetSnapshotFinish, "webkit_web_view_get_snapshot_finish")
	mustBind(w, &webkitWebViewExecuteEditingCommand, "webkit_web_view_execute_editing_command")
	mustBind(w, &webkitPrintOperationNew, "webkit_print_operation_new")
	mustBind(w, &webkitPrintOperationRunDialog, "webkit_print_operation_run_dialog")
	mustBind(w, &webkitPrintOperationSetPrintSettings, "webkit_print_operation_set_print_settings")
	mustBind(w, &webkitPrintOperationSetPageSetup, "webkit_print_operation_set_page_setup")
	mustBind(w, &webkitPrintOperationPrint, "webkit_print_operation_print")
	mustBind(w, &webkitSettingsGetPrintBackgrounds, "webkit_settings_get_print_backgrounds")
	mustBind(w, &webkitSettingsSetPrintBackgrounds, "webkit_settings_set_print_backgrounds")
	mustBind(w, &webkitUserMediaPermissionRequestGetType, "webkit_user_media_permission_request_get_type")
	mustBind(w, &webkitGeolocationPermissionRequestGetType, "webkit_geolocation_permission_request_get_type")
	mustBind(w, &webkitNotificationPermissionRequestGetType, "webkit_notification_permission_request_get_type")
	mustBind(w, &webkitUserMediaPermissionIsForAudioDevice, "webkit_user_media_permission_is_for_audio_device")
	mustBind(w, &webkitUserMediaPermissionIsForVideoDevice, "webkit_user_media_permission_is_for_video_device")
	mustBind(w, &webkitPermissionRequestAllow, "webkit_permission_request_allow")
	mustBind(w, &webkitPermissionRequestDeny, "webkit_permission_request_deny")
	mustBind(w, &webkitNavigationPolicyDecisionGetNavigationAction, "webkit_navigation_policy_decision_get_navigation_action")
	bind(w, &webkitNavigationActionGetTargetFrameInfo, "webkit_navigation_action_get_target_frame_info")
	bind(w, &webkitFrameInfoIsMainFrame, "webkit_frame_info_is_main_frame")
	mustBind(w, &webkitNavigationActionGetRequest, "webkit_navigation_action_get_request")
	mustBind(w, &webkitNavigationActionGetNavigationType, "webkit_navigation_action_get_navigation_type")
	mustBind(w, &webkitNavigationActionIsUserGesture, "webkit_navigation_action_is_user_gesture")
	mustBind(w, &webkitURIRequestGetURI, "webkit_uri_request_get_uri")
	mustBind(w, &webkitPolicyDecisionUse, "webkit_policy_decision_use")
	bind(w, &webkitPolicyDecisionUseWithPolicies, "webkit_policy_decision_use_with_policies")
	bind(w, &webkitWebsitePoliciesNewWithPolicies, "webkit_website_policies_new_with_policies")
	mustBind(w, &webkitPolicyDecisionIgnore, "webkit_policy_decision_ignore")
	mustBind(w, &webkitURISchemeRequestGetURI, "webkit_uri_scheme_request_get_uri")
	mustBind(w, &webkitURISchemeRequestGetWebView, "webkit_uri_scheme_request_get_web_view")
	mustBind(w, &webkitURISchemeRequestFinishError, "webkit_uri_scheme_request_finish_error")
	mustBind(w, &webkitURISchemeRequestFinish, "webkit_uri_scheme_request_finish")
	bind(w, &webkitURISchemeRequestGetHTTPMethod, "webkit_uri_scheme_request_get_http_method")
	bind(w, &webkitURISchemeRequestGetHTTPHeaders, "webkit_uri_scheme_request_get_http_headers")
	bind(w, &webkitURISchemeRequestGetHTTPBody, "webkit_uri_scheme_request_get_http_body")
	bind(w, &webkitURISchemeRequestFinishWithResponse, "webkit_uri_scheme_request_finish_with_response")
	bind(w, &webkitURISchemeResponseNew, "webkit_uri_scheme_response_new")
	bind(w, &webkitURISchemeResponseSetStatus, "webkit_uri_scheme_response_set_status")
	bind(w, &webkitURISchemeResponseSetContentType, "webkit_uri_scheme_response_set_content_type")
	bind(w, &webkitURISchemeResponseSetHTTPHeaders, "webkit_uri_scheme_response_set_http_headers")

	mustBind(libJSC, &jscValueToString, "jsc_value_to_string")
	mustBind(libSoup, &soupMessageHeadersNew, "soup_message_headers_new")
	mustBind(libSoup, &soupMessageHeadersGetOne, "soup_message_headers_get_one")
	mustBind(libSoup, &soupMessageHeadersAppend, "soup_message_headers_append")
	mustBind(libSoup, &soupMessageHeadersForeach, "soup_message_headers_foreach")
	return nil
}

// connect connects a signal handler with the given user data.
func connect(instance ptr, signal string, handler ptr, data ptr) uint64 {
	return gSignalConnectData(instance, cs(signal), handler, data, 0, 0)
}

// connectAfter connects a signal handler that runs after the class's
// (G_CONNECT_AFTER).
func connectAfter(instance ptr, signal string, handler ptr, data ptr) uint64 {
	return gSignalConnectData(instance, cs(signal), handler, data, 0, 1)
}
