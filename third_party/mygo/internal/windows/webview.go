//go:build windows && (amd64 || arm64)

package windows

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"github.com/egoist/mygo/internal/accelerator"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/schemehost"
	"github.com/egoist/mygo/internal/schemestream"
)

// Custom schemes are served from http://<scheme>.localhost/, and their
// other hosts from http://<host>.<scheme>.localhost/ (package schemehost),
// which WebView2 lets the app answer (WebResourceRequested). Chromium
// treats *.localhost as a secure origin, and unlike https, http blocks no
// mixed content, so pages reach ws:// and http:// URLs as on macOS and
// Linux. The rest of MyGo sees <scheme>://<host>/ URLs.

// webURL maps a custom scheme URL of the window to the URL the webview
// loads.
func (w *window) webURL(raw string) string { return schemehost.WebURL(raw, w.hasScheme) }

// appURL maps a URL loaded by the webview back to its custom scheme URL.
func (w *window) appURL(raw string) string { return schemehost.AppURL(raw, w.hasScheme) }

func (w *window) hasScheme(s string) bool {
	return slices.Contains(w.opts.Schemes, s)
}

// pendingCall is a call waiting for the webview. fail, unless nil, runs
// instead when the webview never comes, so that the call's callback runs.
type pendingCall struct {
	run  func()
	fail func(error)
}

var errNoWebView = errors.New("mygo: the window shows native UI, not a web page")

// withWebView runs fn once the webview exists.
func (w *window) withWebView(fn func()) { w.withWebViewOr(fn, nil) }

// withWebViewOr runs fn once the webview exists, or fail, unless nil, with
// the reason it never will: the window closed, or WebView2 could not
// create the webview.
func (w *window) withWebViewOr(fn func(), fail func(error)) {
	var err error
	switch {
	case w.closed:
		err = errDestroyed
	case w.surface != nil:
		err = errNoWebView
	case w.webViewErr != nil:
		err = w.webViewErr
	case w.ready:
		fn()
		return
	default:
		w.pending = append(w.pending, pendingCall{fn, fail})
		return
	}
	if fail != nil {
		fail(err)
	}
}

// failPending fails the calls waiting for the webview.
func (w *window) failPending(err error) {
	failCookieRequests(w, err)
	w.abortSchemes(err)
	pending := w.pending
	w.pending = nil
	for _, c := range pending {
		if c.fail != nil {
			c.fail(err)
		}
	}
}

// webViewFailed records why the window has no webview, which later calls
// get, and fails those waiting for it.
func (w *window) webViewFailed(err error) {
	if w.webViewErr != nil {
		return
	}
	log.Print(err)
	w.webViewErr = err
	w.failPending(err)
}

// A window asks WebView2 for its webview up to webViewAttempts times, a
// second, then two, apart: under load, creations fail with ERROR_BUSY or
// CO_E_SERVER_EXEC_FAILURE, and Microsoft advises trying again unless one
// failed with ERROR_INVALID_STATE (the environment's options differ from
// those of the browser process running for its user data).
const (
	webViewAttempts   = 3
	errorInvalidState = 0x8007139F // HRESULT_FROM_WIN32(ERROR_INVALID_STATE)
	timerWebView      = 2          // the window's timer that asks again
)

func (w *window) createWebView() {
	if w.closed {
		return
	}
	if w.b.envErr != nil {
		w.webViewFailed(w.b.envErr)
		return
	}
	if w.opts.DataStore != nil && !w.b.hasProfiles() {
		w.webViewFailed(errNoProfiles)
		return
	}
	fail := testFailWebViews > 0
	if fail {
		testFailWebViews--
	}
	w.creating = true
	hr := withHandler(func(hr, controller uintptr) {
		w.creating = false
		// A web view in a window of native UI gets a composition
		// controller, whose controller closes it.
		closeController := func() {
			if c := queryInterface(controller, &iidICoreWebView2Controller); c != 0 {
				comCall(c, ctlClose)
				release(c)
			}
		}
		if fail && controller != 0 { // TestFailWebViews
			closeController()
			hr, controller = eFail, 0
		}
		// Closing the window aborts the creation (E_ABORT).
		if w.closed || w.destroying || w.host != nil && w.host.closed {
			if controller != 0 {
				closeController()
			}
			return
		}
		if storeOf(w.opts.DataStore).closedProxy() {
			if controller != 0 {
				closeController()
			}
			w.webViewFailed(errSessionClosed)
			return
		}
		if failed(hr) || controller == 0 {
			w.creationFailed(hr)
			return
		}
		addRef(controller)
		if w.host != nil {
			controller = w.setUpEmbedded(controller)
		}
		w.setUp(controller)
	}, func(h uintptr) uintptr {
		if w.host != nil {
			return w.createEmbedded(h)
		}
		return w.b.createController(storeOf(w.opts.DataStore), w.hwnd, false, h)
	})
	if failed(hr) {
		w.creating = false // no answer comes
		w.creationFailed(hr)
	}
}

// creationFailed has the window ask for its webview again later, or, if it
// may not, fails the calls waiting for it.
func (w *window) creationFailed(hr uintptr) {
	err := hresultError("creating the WebView2 controller", hr)
	w.webViewFails++
	if hr == errorInvalidState || w.webViewFails >= webViewAttempts {
		w.webViewFailed(err)
		return
	}
	log.Printf("%v; trying again", err)
	w.createLater()
}

// createLater has the window ask for its webview again in a while, longer
// after each time it failed.
func (w *window) createLater() {
	hwnd := w.hwnd
	if w.host != nil && w.host.surface != nil {
		hwnd = w.host.surface.hwnd // which asks again for its web views
	}
	procSetTimer.Call(hwnd, timerWebView, uintptr(backoff(w.webViewFails-1)/time.Millisecond), 0)
}

// asksAgain reports whether the timer of a surface, which asks again for
// each of its web views, is to ask for w's: one without a controller that
// has not failed for good, unless WebView2 has yet to answer about it, as
// a web view made after another's creation failed. Asked for twice, it
// got two controllers, the first never closed.
func (w *window) asksAgain() bool {
	// A view the app gives (EmbedView) has no WebView2 to make.
	return !w.foreign && w.controller == 0 && w.webViewErr == nil && !w.creating
}

var errBrowserExited = errors.New("mygo: WebView2's browser process ended, and the page with it, until it loads again")

// browserExited lets go of webview, w's, once WebView2's browser process,
// which the pages of the app share, crashed or was killed. That closed the
// webview for good: every call of it fails, Reload's too, and the host is to
// make another, which the next load does (navigate), or Reload.
//
// One that has shown no page yet is made again without being asked, to load
// what it was to, as one that could not be made is (creationFailed).
func (w *window) browserExited(webview uintptr) {
	if w.closed || w.destroying || w.webview != webview {
		return
	}
	if at := w.URL(); w.committed && at != "" {
		w.lastURL = at // where the page's scripts took it
	}
	again, loading := w.load != nil && !w.committed && w.webViewFails+1 < webViewAttempts, w.ready
	w.releaseWebView()
	if w.host != nil {
		w.renewEmbedded()
	}
	// What setUp and the page set anew.
	w.ready, w.committed, w.loading, w.devTools, w.filtersAll = false, false, false, false, false
	w.programmatic, w.reloading, w.htmlNext, w.reloadAdopted = false, false, false, false
	clear(w.htmlFor)
	w.scriptIDs = nil
	w.scriptGen++
	w.opts.Zoom, w.userZoom = w.zoom, 0
	w.capturing, w.mutePut = 0, time.Time{}
	w.fileChooserSubscribed, w.fileChooserActive = false, false
	if w.pageFull {
		w.pageFull = false
		w.top().setFullScreen(false, false)
	}
	calls := w.calls
	w.calls = map[int]func(string, error){}
	for _, cb := range calls {
		cb("", errBrowserExited)
	}
	if again {
		log.Print("mygo: WebView2's browser process ended before the page loaded; trying again")
		failCookieRequests(w, errBrowserExited)
		w.abortSchemes(errBrowserExited)
		if loading {
			w.pending = append(w.pending, pendingCall{w.load, nil})
		}
		w.keepFileChooser()
		w.webViewFails++
		w.createLater()
		return
	}
	w.gone, w.webViewErr = true, errBrowserExited
	w.failPending(errBrowserExited)
	w.h.RenderProcessGone("browser-exited")
}

// lost reports whether browserExited let go of the webview, and no
// navigation of the app's has made another since.
func (w *window) lost() bool { return w.gone && w.webViewErr != nil && !w.closed }

// navigate runs load, which starts a navigation of the app's, once the
// webview exists, which it makes again if it was lost.
func (w *window) navigate(load func()) {
	w.load, w.awaited = load, true
	lost := w.lost()
	if lost {
		w.webViewErr, w.webViewFails = nil, 0
		w.keepFileChooser()
	}
	w.withWebView(load)
	if lost {
		w.createWebView()
	}
}

// reloadLost loads what the lost webview showed, or was to, into another.
func (w *window) reloadLost() {
	load, at := w.load, w.lastURL
	if !w.awaited {
		load = func() {
			w.reloading = true
			w.goTo(at)
		}
	}
	w.navigate(load)
}

// keepFileChooser has a webview made again intercept the file choosers of
// its page, if the one before did.
func (w *window) keepFileChooser() {
	if w.fileChooserIntercept {
		setFileChooserInterceptHook(w, true, nil)
	}
}

const browserProcessExited = 0 // COREWEBVIEW2_PROCESS_FAILED_KIND_BROWSER_PROCESS_EXITED

func processFailedKind(args uintptr) int32 {
	var kind int32
	comCall(args, procFailedGetKind, uintptr(unsafe.Pointer(&kind)))
	return kind
}

// releaseWebView closes the webview, if there is one, and lets go of it.
func (w *window) releaseWebView() {
	if w.controller != 0 {
		comCall(w.controller, ctlClose)
		release(w.settings)
		release(w.webview)
		release(w.controller)
		w.controller, w.webview, w.settings = 0, 0, 0
	}
	if w.host != nil {
		w.releaseEmbedded()
	}
}

func (w *window) setUp(controller uintptr) {
	w.controller = controller
	comCall(controller, ctlGetCoreWebView2, uintptr(unsafe.Pointer(&w.webview)))
	comCall(w.webview, wvGetSettings, uintptr(unsafe.Pointer(&w.settings)))
	o := w.opts
	s := w.settings
	comCall(s, setPutIsScriptEnabled, 1)
	comCall(s, setPutIsWebMessageEnabled, 1)
	comCall(s, setPutAreDefaultScriptDialogsEnabled, 1)
	comCall(s, setPutIsStatusBarEnabled, 0)
	comCall(s, setPutAreDevToolsEnabled, boolArg(o.DevTools))
	// The browser's own keys (F5 and Ctrl+R reload, Ctrl+P prints, Ctrl+F
	// finds, Ctrl+Plus zooms) come with the inspector: WKWebView and
	// WebKitGTK have none, and a reload is not a navigation OnWillNavigate
	// is asked about. AcceleratorKeyPressed still sees every key, so the
	// menu items' keys, as the View menu's Reload and Zoom In, still work.
	if s3 := queryInterface(s, &iidICoreWebView2Settings3); s3 != 0 {
		comCall(s3, set3PutAreBrowserAcceleratorKeysEnabled, boolArg(o.DevTools))
		release(s3)
	}
	comCall(s, setPutAreDefaultContextMenusEnabled, 1)
	// Ctrl+wheel zooms the page, and so do Ctrl+Plus and Ctrl+Minus
	// where the browser's keys are on, only if it asks: WKWebView and
	// WebKitGTK have no such zoom. SetZoom zooms either way.
	comCall(s, setPutIsZoomControlEnabled, boolArg(o.ZoomControl))
	// WebView2 has a touchscreen's pinch zoom and swipe navigation on:
	// they are off unless the page asks, as in WKWebView.
	if s5 := queryInterface(s, &iidICoreWebView2Settings5); s5 != 0 {
		comCall(s5, set5PutIsPinchZoomEnabled, boolArg(o.PinchZoom))
		release(s5)
	}
	if s6 := queryInterface(s, &iidICoreWebView2Settings6); s6 != 0 {
		comCall(s6, set6PutIsSwipeNavigationEnabled, boolArg(o.SwipeNavigation))
		release(s6)
	}
	// WebView2 saves what is typed into fields and suggests it later.
	// WKWebView and WebKitGTK keep no form history, so this is off. The
	// value lives on the profile, and every web view of a session shares
	// it. A runtime without Settings4 keeps its own behavior. Password
	// autosave stays at WebView2's default, which is off.
	if s4 := queryInterface(s, &iidICoreWebView2Settings4); s4 != 0 {
		comCall(s4, set4PutIsGeneralAutofillEnabled, 0)
		release(s4)
	}
	if o.UserAgent != "" || o.UserAgentSuffix != "" {
		w.setUpUserAgent()
	}
	w.applyWebViewBackground()

	w.addUserScripts()
	if w.host != nil {
		forwardKeys(w)
	}

	// The add methods write a registration token. Its address is taken in
	// each call (go:uintptrescapes), as a uintptr saved earlier goes stale
	// when the goroutine stack moves.
	var tok int64
	add := func(index int, fn func(sender, args uintptr)) {
		withHandler(fn, func(h uintptr) uintptr { return comCall(w.webview, index, h, uintptr(unsafe.Pointer(&tok))) })
	}
	add(wvAddNavigationStarting, w.navigationStarting)
	add(wvAddContentLoading, func(_, _ uintptr) {
		w.fileChooserGen++
		w.lastURL, w.committed, w.awaited, w.webViewFails = w.URL(), true, false, 0
		w.h.NavigationCommitted(w.lastURL)
	})
	add(wvAddNavigationCompleted, w.navigationCompleted)
	add(wvAddDocumentTitleChanged, func(_, _ uintptr) {
		var p uintptr
		comCall(w.webview, wvGetDocumentTitle, uintptr(unsafe.Pointer(&p)))
		w.h.TitleChanged(takeWstr(p))
	})
	add(wvAddWebMessageReceived, func(_, args uintptr) {
		var p uintptr
		if failed(comCall(args, msgTryGetWebMessageAsString, uintptr(unsafe.Pointer(&p)))) {
			return // not a string
		}
		if paths := postedFiles(args); len(paths) > 0 {
			w.dropped = paths
		}
		w.h.Message(takeWstr(p))
	})
	add(wvAddNewWindowRequested, w.newWindowRequested)
	add(wvAddPermissionRequested, w.permissionRequested)
	w.addAuthHandlers()
	w.addContextMenuHandler()
	if wv4 := queryInterface(w.webview, &iidICoreWebView2_4); wv4 != 0 {
		withHandler(w.downloadStarting, func(h uintptr) uintptr { return comCall(wv4, wv4AddDownloadStarting, h, uintptr(unsafe.Pointer(&tok))) })
		release(wv4)
	}
	if wv8 := queryInterface(w.webview, &iidICoreWebView2_8); wv8 != 0 {
		withHandler(func(_, _ uintptr) { w.h.AudibleChanged(w.IsAudible()) }, func(h uintptr) uintptr {
			return comCall(wv8, wv8AddIsDocumentPlayingAudioChanged, h, uintptr(unsafe.Pointer(&tok)))
		})
		withHandler(func(_, _ uintptr) { w.mutedChanged() }, func(h uintptr) uintptr {
			return comCall(wv8, wv8AddIsMutedChanged, h, uintptr(unsafe.Pointer(&tok)))
		})
		release(wv8)
		if w.muted { // muted before the web view was made
			w.SetAudioMuted(true)
		}
	}
	add(wvAddWindowCloseRequested, func(_, _ uintptr) { w.h.ClosedByPage() })
	// An element the page makes full screen covers only the web view, so
	// the window showing it goes full screen too, as WKWebView makes macOS
	// do; the page leaving its full screen (Escape, exitFullscreen) takes
	// the window out again (pageFullScreenChanged).
	add(wvAddContainsFullScreenElementChanged, func(_, _ uintptr) { w.pageFullScreenChanged() })
	add(wvAddProcessFailed, func(_, args uintptr) {
		w.fileChooserGen++
		switch processFailedKind(args) {
		case browserProcessExited:
			// Later: WebView2 is still in the webview's event.
			webview := w.webview
			w.b.post(func() { w.browserExited(webview) })
		case 1, 3:
			w.h.RenderProcessGone("crashed")
		case 2:
			w.h.RenderProcessGone("unresponsive")
		}
	})
	add(wvAddWebResourceRequested, w.resourceRequested)
	for _, scheme := range o.Schemes {
		w.addFilter("http://" + scheme + ".localhost/*")
		w.addFilter("http://*." + scheme + ".localhost/*") // its other hosts
	}
	w.filterAllRequests()
	withHandler(w.acceleratorKeyPressed, func(h uintptr) uintptr {
		return comCall(controller, ctlAddAcceleratorKeyPressed, h, uintptr(unsafe.Pointer(&tok)))
	})
	// Zoom reports the user's zoom too, and WebView2's own, which keeps
	// one per site, as the page navigates. It runs for no put_ZoomFactor,
	// so not for SetZoom's.
	withHandler(func(_, _ uintptr) { w.zoomFactorChanged() }, func(h uintptr) uintptr {
		return comCall(controller, ctlAddZoomFactorChanged, h, uintptr(unsafe.Pointer(&tok)))
	})

	if w.host != nil {
		w.placeEmbedded()
		if l := w.host.surface.layer; l != nil {
			l.commit()
		}
	} else {
		w.pageShown = w.pageVisible()
		comCall(controller, ctlPutIsVisible, boolArg(w.pageShown))
		w.resizeWebView()
	}
	w.layoutControls() // above the webview's window
	w.syncWebViewEnabled()
	if o.Zoom > 0 && o.Zoom != 1 {
		w.SetZoom(o.Zoom)
	}
	if w.memoryTarget != platform.MemoryNormal {
		w.SetMemoryTarget(w.memoryTarget)
	}
	w.b.applyWebViewTheme(w)
	if w.IsFocused() {
		if w.inMenu {
			// A menu loop reads the keys typed from the window's thread:
			// the page, of WebView2's process, takes the keyboard once its
			// menus close (giveKeyboardBack), or it reads some of their
			// keys.
			w.menusHaveKeyboard = true
		} else {
			w.focusWebView()
		}
	}

	if s := storeOf(w.opts.DataStore); s != nil && s.proxied && proxySetupAuthHook != nil {
		proxySetupAuthHook(s, w, func() {
			if !w.closed && w.controller == controller && !w.b.holdForCookies(w) {
				w.becomeReady()
			}
		})
		return
	}
	if !w.b.holdForCookies(w) {
		w.becomeReady()
	}
}

// becomeReady runs the calls that waited for the web view, its first
// navigation among them.
func (w *window) becomeReady() {
	if w.closed || w.controller == 0 { // browserExited let go of it
		return
	}
	w.ready = true
	w.b.closeCookieView(w.b.cookiesOf(w.opts.DataStore))
	pending := w.pending
	w.pending = nil
	for i, c := range pending {
		if w.closed {
			// A call closed the window: the others never run.
			w.pending = pending[i:]
			w.failPending(errDestroyed)
			return
		}
		c.run()
	}
}

// addFilter makes WebView2 raise WebResourceRequested for the requests
// whose URL matches pattern, of every resource context, from the page's
// frames, those of other origins among them (#1912): an iframe of a custom
// scheme's other host loads its scripts, styles and fetches through the
// scheme. Runtimes without ICoreWebView2_22 only have the older filter,
// which reaches the main frame and its same-origin iframes alone.
//
// Service and shared workers are left out, as with the older filter: their
// requests reach every web view of the profile that filters them, so each
// window would answer them, and apply its content rules to them.
func (w *window) addFilter(pattern string) {
	const contextAll = 0 // COREWEBVIEW2_WEB_RESOURCE_CONTEXT_ALL
	uri := u16(pattern)
	if wv22 := queryInterface(w.webview, &iidICoreWebView2_22); wv22 != 0 {
		hr := comCall(wv22, wv22AddWebResourceRequestedFilterWithRequestSourceKinds, uintptr(unsafe.Pointer(uri)), contextAll, requestSourceDocument)
		release(wv22)
		if !failed(hr) {
			return
		}
	}
	comCall(w.webview, wvAddWebResourceRequestedFilter, uintptr(unsafe.Pointer(uri)), contextAll)
}

func (w *window) resizeWebView() {
	if w.controller == 0 {
		return
	}
	var r rect
	procGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
	putBounds(w.controller, r)
}

func (w *window) focusWebView() {
	if w.controller != 0 {
		comCall(w.controller, ctlMoveFocus, 0) // COREWEBVIEW2_MOVE_FOCUS_REASON_PROGRAMMATIC
	}
}

// pageFullScreenChanged takes the page's own full screen (an element
// fullscreened by requestFullscreen, a video's button among them) to the
// window showing the web view: to its own, or to its host's, for a web
// view in native UI, which is the window whose whole client area the page
// should then cover, as WKWebView promotes its window on macOS. The page
// leaving its full screen takes the window out, unless the app had asked
// for that full screen itself (setFullScreen).
func (w *window) pageFullScreenChanged() {
	if w.closed || w.webview == 0 {
		return
	}
	var on int32
	comCall(w.webview, wvGetContainsFullScreenElement, uintptr(unsafe.Pointer(&on)))
	w.pageFull = on != 0
	toplevel := w
	for toplevel.host != nil {
		toplevel = toplevel.host
	}
	toplevel.setFullScreen(w.pageFull, false)
}

// leavePageFullScreen takes the window's page and the pages shown in its
// surface out of their own full screens: a window coming out of full
// screen leaves the page's element out of it too, as WebKit's windows do
// on macOS.
func (w *window) leavePageFullScreen() {
	for _, v := range append([]*window{w}, w.webViews...) {
		if v.pageFull && !v.closed && v.webview != 0 {
			v.Eval("if (document.fullscreenElement) document.exitFullscreen().catch(function () {});")
		}
	}
}

func (w *window) navigationStarting(_, args uintptr) {
	var p uintptr
	comCall(args, navStartingGetURI, uintptr(unsafe.Pointer(&p)))
	uri := w.appURL(takeWstr(p))
	var user int32
	comCall(args, navStartingGetIsUserInitiated, uintptr(unsafe.Pointer(&user)))
	kind := navigationKind(args)
	nav := platform.Navigation{URL: uri, IsMainFrame: true, UserInitiated: user != 0, Unasked: kind == navReload || kind == navBackOrForward, Reload: kind == navReload}
	if w.programmatic {
		nav.Unasked, nav.Reload = true, nav.Reload || w.reloading
		w.programmatic, w.reloading = false, false
	}
	if !w.h.WillNavigate(nav) {
		comCall(args, navStartingPutCancel, 1)
		return
	}
	// LoadHTML serves its document to its navigation, which may request
	// it more than once, and not to later ones.
	if w.htmlNext {
		w.htmlNext = false
	} else {
		clear(w.htmlFor)
	}
	w.loading = true
	w.navigating = uri
	w.h.NavigationStarted(uri)
}

// COREWEBVIEW2_NAVIGATION_KIND
const (
	navReload = iota
	navBackOrForward
	navNewDocument
)

// navigationKind returns the COREWEBVIEW2_NAVIGATION_KIND of a navigation,
// or -1 on runtimes older than it.
func navigationKind(args uintptr) int32 {
	args3 := queryInterface(args, &iidICoreWebView2NavigationStartingEventArgs3)
	if args3 == 0 {
		return -1
	}
	defer release(args3)
	kind := int32(-1)
	comCall(args3, navStarting3GetNavigationKind, uintptr(unsafe.Pointer(&kind)))
	return kind
}

func (w *window) navigationCompleted(_, args uintptr) {
	w.loading = false
	var ok int32
	comCall(args, navCompletedGetIsSuccess, uintptr(unsafe.Pointer(&ok)))
	if ok != 0 {
		if w.reloadAdopted {
			w.reloadAdopted = false
			comCall(w.webview, wvReload)
			return
		}
		if zoomByScript && w.zoom != cmp.Or(w.userZoom, 1) {
			putZoom(w, w.zoom) // a new document starts without CSS zoom
		}
		w.h.LoadFinished()
		return
	}
	var status int32
	comCall(args, navCompletedGetWebErrorStatus, uintptr(unsafe.Pointer(&status)))
	if status == 14 { // COREWEBVIEW2_WEB_ERROR_STATUS_OPERATION_CANCELED: another navigation
		return
	}
	w.h.LoadFailed(w.URL(), int(status), "navigation failed (COREWEBVIEW2_WEB_ERROR_STATUS "+strconv.Itoa(int(status))+")")
}

// downloadStarting asks where to save a download, instead of WebView2's own
// download UI, keeps its operation for ControlDownload, and reports when
// it ended. What custom schemes serve comes from the app itself, so
// it is downloaded from there.
func (w *window) downloadStarting(_, args uintptr) {
	var op uintptr
	if failed(comCall(args, dlStartGetOperation, uintptr(unsafe.Pointer(&op)))) || op == 0 {
		return
	}
	var p uintptr
	comCall(op, dlOpGetURI, uintptr(unsafe.Pointer(&p)))
	uri := takeWstr(p)
	if app := w.appURL(uri); app != uri {
		comCall(args, dlStartPutCancel, 1)
		release(op)
		w.h.SchemeDownload(app)
		return
	}
	comCall(args, dlStartGetResultFilePath, uintptr(unsafe.Pointer(&p)))
	path := w.h.DownloadStarted(uri, filepath.Base(takeWstr(p)))
	comCall(args, dlStartPutHandled, 1) // no download UI of WebView2
	if path == "" {
		comCall(args, dlStartPutCancel, 1)
		release(op)
		return
	}
	os.Remove(path) // a file there is replaced
	comCall(args, dlStartPutResultFilePath, uintptr(unsafe.Pointer(u16(path))))
	// Once the app controls downloads, the window keeps their operations,
	// which owns op's reference.
	kept := keptDownloads.keep != nil
	if kept {
		keptDownloads.keep(w, uri, path, op)
	}
	var tok int64
	withHandler(func(sender, _ uintptr) {
		var state, reason int32
		var err error
		comCall(sender, dlOpGetState, uintptr(unsafe.Pointer(&state)))
		switch state {
		case 1: // interrupted
			comCall(sender, dlOpGetInterruptReason, uintptr(unsafe.Pointer(&reason)))
			if reason == dlInterruptUserPaused {
				return // Pause puts it here; Resume continues it
			}
			err = fmt.Errorf("mygo: download interrupted (reason %d)", reason)
		case 2: // completed
		default:
			return
		}
		if kept {
			keptDownloads.forget(w, op)
		}
		w.h.DownloadFinished(uri, path, err)
	}, func(h uintptr) uintptr { return comCall(op, dlOpAddStateChanged, h, uintptr(unsafe.Pointer(&tok))) })
	if !kept {
		release(op)
	}
}

// permissionRequested decides camera, microphone, location and notification
// requests, and lets the app's own pages download as many files as they
// start, which other engines ask nobody about; WebView2 asks the user about
// the others.
func (w *window) permissionRequested(_, args uintptr) {
	const downloads = 7 // those after a page's first that no click started
	var kind int32
	comCall(args, permGetKind, uintptr(unsafe.Pointer(&kind)))
	name := map[int32]string{1: "microphone", 2: "camera", 3: "geolocation", 4: "notifications"}[kind]
	if name == "" && kind != downloads {
		return
	}
	var p uintptr
	comCall(args, permGetURI, uintptr(unsafe.Pointer(&p)))
	origin := takeWstr(p)
	if u, err := url.Parse(w.appURL(origin)); err == nil {
		origin = (&url.URL{Scheme: u.Scheme, Host: u.Host}).String()
	}
	const allow, deny = 1, 2 // COREWEBVIEW2_PERMISSION_STATE
	if kind == downloads {
		if w.h.Trusts(origin) {
			comCall(args, permPutState, allow)
		}
		return
	}
	state := deny
	if w.h.PermissionRequested([]string{name}, origin) {
		state = allow
	}
	comCall(args, permPutState, uintptr(state))
}

// postedFiles returns the paths of the File objects a page posted with
// chrome.webview.postMessageWithAdditionalObjects, as the bridge does with
// dropped files.
func postedFiles(args uintptr) []string {
	args2 := queryInterface(args, &iidICoreWebView2WebMessageReceivedEventArgs2)
	if args2 == 0 {
		return nil // an older runtime
	}
	defer release(args2)
	var objects uintptr
	if failed(comCall(args2, msg2GetAdditionalObjects, uintptr(unsafe.Pointer(&objects)))) || objects == 0 {
		return nil
	}
	defer release(objects)
	var n uint32
	comCall(objects, objectsGetCount, uintptr(unsafe.Pointer(&n)))
	var paths []string
	for i := range n {
		var obj uintptr
		if failed(comCall(objects, objectsGetValueAtIndex, uintptr(i), uintptr(unsafe.Pointer(&obj)))) || obj == 0 {
			continue
		}
		if file := queryInterface(obj, &iidICoreWebView2File); file != 0 {
			var p uintptr
			if !failed(comCall(file, fileGetPath, uintptr(unsafe.Pointer(&p)))) {
				if path := takeWstr(p); path != "" {
					paths = append(paths, path)
				}
			}
			release(file)
		}
		release(obj)
	}
	return paths
}

func (w *window) DroppedFiles() []string {
	paths := w.dropped
	w.dropped = nil
	return paths
}

func (w *window) newWindowRequested(_, args uintptr) {
	// WebView2 must not open windows of its own.
	comCall(args, newWinPutHandled, 1)
	var p uintptr
	comCall(args, newWinGetURI, uintptr(unsafe.Pointer(&p)))
	raw := takeWstr(p)
	var user int32
	comCall(args, newWinGetIsUserInitiated, uintptr(unsafe.Pointer(&user)))
	req := platform.NewWindowRequest{URL: w.appURL(raw), UserInitiated: user != 0}
	var features uintptr
	if comCall(args, newWinGetWindowFeatures, uintptr(unsafe.Pointer(&features))) == sOK && features != 0 {
		var hasSize, hasPos int32
		comCall(features, featGetHasSize, uintptr(unsafe.Pointer(&hasSize)))
		comCall(features, featGetHasPosition, uintptr(unsafe.Pointer(&hasPos)))
		var v uint32
		if hasSize != 0 {
			comCall(features, featGetWidth, uintptr(unsafe.Pointer(&v)))
			req.Width = int(v)
			comCall(features, featGetHeight, uintptr(unsafe.Pointer(&v)))
			req.Height = int(v)
		}
		if hasPos != 0 {
			comCall(features, featGetLeft, uintptr(unsafe.Pointer(&v)))
			req.X = int(v)
			comCall(features, featGetTop, uintptr(unsafe.Pointer(&v)))
			req.Y = int(v)
		}
		release(features)
	}
	child, ok := w.h.NewWindow(req).(*window)
	if !ok || child == nil {
		return // denied: window.open returns null
	}
	// The child's web view becomes the popup, keeping its relation to the
	// opener (window.opener, postMessage), as on macOS: WebView2 waits
	// for it (a deferral) and navigates it itself. It is handed over once
	// set up, its scripts and handlers in place, and before it navigates;
	// it shares the opener's environment, as every window does.
	//
	// WebView2 can't load a URL of the app's schemes, which window.open
	// gives it as http://<scheme>.localhost/ (openScript), but a link
	// still may: the child loads it as an independent page.
	var deferral uintptr
	if w.webURL(raw) != raw || failed(comCall(args, newWinGetDeferral, uintptr(unsafe.Pointer(&deferral)))) || deferral == 0 {
		child.LoadURL(req.URL) // an independent page, as on Linux
		return
	}
	addRef(args)
	done := func() {
		comCall(deferral, deferralComplete)
		release(deferral)
		release(args)
	}
	child.withWebViewOr(func() {
		if hr := comCall(args, newWinPutNewWindow, child.webview); failed(hr) {
			log.Print(hresultError("adopting the new window's web view", hr))
			done()
			child.LoadURL(req.URL)
			return
		}
		done()
		// WebView2 drops the chrome.webview messages the first document of
		// an adopted popup posts once it loaded, so the bridge's calls get
		// no reply; the popup's next document posts them all. A page of
		// the app, which uses the bridge, loads again (navigationCompleted).
		child.reloadAdopted = w.appURL(raw) != raw
	}, func(error) { done() }) // the child closed, or has no web view
}

// Accelerator keys reach the webview, not the window: run the menu items
// they belong to from here.
func (w *window) acceleratorKeyPressed(_, args uintptr) {
	w = w.top() // a web view's keys are its window's
	var kind int32
	comCall(args, accelGetKeyEventKind, uintptr(unsafe.Pointer(&kind)))
	if kind != 0 && kind != 2 { // KEY_DOWN, SYSTEM_KEY_DOWN
		return
	}
	var vk uint32
	comCall(args, accelGetVirtualKey, uintptr(unsafe.Pointer(&vk)))
	cmd, ok := w.pageAccelerator(accelKey{vk: vk, mods: currentModifiers()})
	if !ok {
		return
	}
	comCall(args, accelPutHandled, 1)
	w.b.menuCommand(cmd, w)
}

// pageAccelerator returns the menu command a key pressed in a page runs,
// if any. A page keeps the keys of the edit roles, as in a browser and in
// native UI: WebView2 cuts, copies and pastes with the page's own events
// and every format of the clipboard.
func (w *window) pageAccelerator(key accelKey) (uint16, bool) {
	cmd, ok := w.accels[key]
	if !ok {
		return 0, false
	}
	e := w.b.menus.entries[cmd]
	if e == nil || e.disabled {
		return 0, false
	}
	if platform.EditCommands[e.role] && pageEditKey(key) {
		return 0, false
	}
	return cmd, true
}

// pageEditKey reports a key WebView2 edits a page with itself, as Edge
// does. An edit role's item on another key, as Copy on Ctrl+Shift+C in a
// terminal, still runs from it: the page would do nothing with the key.
func pageEditKey(key accelKey) bool {
	const ctrl, shift = accelerator.Ctrl, accelerator.Shift
	switch key.mods {
	case ctrl:
		return key.vk == 'Z' || key.vk == 'Y' || key.vk == 'X' || key.vk == 'C' || key.vk == 'V' || key.vk == 'A'
	case ctrl | shift:
		return key.vk == 'Z' || key.vk == 'V'
	case 0:
		return key.vk == 0x2E // VK_DELETE
	}
	return false
}

func (w *window) LoadURL(raw string) {
	w.navigate(func() { w.goTo(raw) })
}

func (w *window) goTo(raw string) {
	w.programmatic = true
	comCall(w.webview, wvNavigate, uintptr(unsafe.Pointer(u16(w.webURL(raw)))))
}

func (w *window) LoadHTML(html, baseURL string) {
	w.navigate(func() {
		w.programmatic = true
		if !servedAtBase(baseURL) {
			comCall(w.webview, wvNavigateToString, uintptr(unsafe.Pointer(u16(html))))
			return
		}
		// Serve the document at its base URL, so relative URLs, the origin
		// and custom schemes work as in the other backends.
		target := w.webURL(baseURL)
		w.htmlFor[target] = html
		w.htmlNext = true
		if w.appURL(target) == target { // not covered by the filters of the schemes
			w.addFilter(target)
		}
		comCall(w.webview, wvNavigate, uintptr(unsafe.Pointer(u16(target))))
	})
}

// servedAtBase reports whether LoadHTML serves its document at baseURL,
// answering the navigation's request for it. WebView2 requests no about:
// URL, about:blank among them, so their documents, as those without a base
// URL, go through NavigateToString, which shows them at about:blank.
func servedAtBase(baseURL string) bool {
	scheme, _, _ := strings.Cut(baseURL, ":")
	return baseURL != "" && !strings.EqualFold(scheme, "about")
}

func (w *window) LoadFile(path, _ string) {
	u := url.URL{Scheme: "file", Path: "/" + strings.ReplaceAll(path, `\`, "/")}
	w.LoadURL(u.String())
}

func (w *window) Reload(ignoreCache bool) {
	if w.lost() && (w.load != nil || w.lastURL != "") {
		w.reloadLost()
		return
	}
	w.withWebView(func() {
		if ignoreCache {
			w.devtools("Page.reload", `{"ignoreCache":true}`, nil)
			return
		}
		comCall(w.webview, wvReload)
	})
}

func (w *window) StopLoading() { w.withWebView(func() { comCall(w.webview, wvStop) }) }
func (w *window) GoBack()      { w.withWebView(func() { comCall(w.webview, wvGoBack) }) }
func (w *window) GoForward()   { w.withWebView(func() { comCall(w.webview, wvGoForward) }) }

func (w *window) CanGoBack() bool    { return w.getBool(wvGetCanGoBack) }
func (w *window) CanGoForward() bool { return w.getBool(wvGetCanGoForward) }

func (w *window) getBool(index int) bool {
	if w.webview == 0 {
		return false
	}
	var v int32
	comCall(w.webview, index, uintptr(unsafe.Pointer(&v)))
	return v != 0
}

func (w *window) URL() string {
	if w.webview == 0 {
		return w.lastURL
	}
	var p uintptr
	comCall(w.webview, wvGetSource, uintptr(unsafe.Pointer(&p)))
	return w.appURL(takeWstr(p))
}

func (w *window) IsLoading() bool { return w.loading }

// addUserScripts adds the user scripts of the options to every document,
// and the title bar's after them, keeping their ids, which arrive later.
func (w *window) addUserScripts() {
	scripts := w.opts.UserScripts
	if w.caption != nil {
		// After the bridge, which it tells.
		scripts = append(scripts[:len(scripts):len(scripts)], platform.UserScript{Source: w.titleBarScript()})
	}
	if w.hidingScript != "" {
		scripts = append(scripts[:len(scripts):len(scripts)], platform.UserScript{Source: w.hidingScript, AllFrames: true})
	}
	if len(w.opts.Schemes) > 0 {
		scripts = append(scripts[:len(scripts):len(scripts)], platform.UserScript{Source: w.openScript(), AllFrames: true})
	}
	gen := w.scriptGen
	for _, us := range scripts {
		src := us.Source
		if us.AtDocumentEnd {
			src = "document.readyState===\"loading\"?document.addEventListener(\"DOMContentLoaded\",()=>{\n" + src + "\n},{once:true}):(()=>{\n" + src + "\n})();"
		}
		if !us.AllFrames {
			// Scripts run in every frame unless told otherwise.
			src = "if(window===window.top){\n" + src + "\n}"
		}
		withHandler(func(hr, id uintptr) {
			if failed(hr) || id == 0 || w.closed || w.webview == 0 {
				return
			}
			if s := wstr(id); w.scriptGen == gen {
				w.scriptIDs = append(w.scriptIDs, s)
			} else {
				// Replaced while it was being added.
				comCall(w.webview, wvRemoveScriptToExecuteOnDocumentCreated, uintptr(unsafe.Pointer(u16(s))))
			}
		}, func(h uintptr) uintptr {
			return comCall(w.webview, wvAddScriptToExecuteOnDocumentCreated, uintptr(unsafe.Pointer(u16(src))), h)
		})
	}
}

// SetUserScripts replaces the user scripts. Scripts run in the order they
// were added, so all of them are removed and added again.
func (w *window) SetUserScripts(scripts []platform.UserScript) {
	if w.closed {
		return
	}
	w.opts.UserScripts = scripts
	if w.webview == 0 {
		return // setUp adds them
	}
	w.scriptGen++
	for _, id := range w.scriptIDs {
		comCall(w.webview, wvRemoveScriptToExecuteOnDocumentCreated, uintptr(unsafe.Pointer(u16(id))))
	}
	w.scriptIDs = nil
	w.addUserScripts()
}

func (w *window) Eval(js string) {
	w.withWebView(func() {
		withHandler(func(uintptr, uintptr) {}, func(h uintptr) uintptr {
			return comCall(w.webview, wvExecuteScript, uintptr(unsafe.Pointer(u16(js))), h)
		})
	})
}

// CallAsyncFunction evaluates through the DevTools protocol, which awaits
// promises, reports syntax errors and ignores the page's CSP.
func (w *window) CallAsyncFunction(body string, cb func(string, error)) {
	params, _ := json.Marshal(map[string]any{
		"expression":    "(async () => {\n" + body + "\n})()",
		"awaitPromise":  true,
		"returnByValue": true,
	})
	w.withWebViewOr(func() {
		w.devtools("Runtime.evaluate", string(params), func(result string, err error) {
			if err != nil {
				cb("", devtoolsFailure("Runtime.evaluate", result, err))
				return
			}
			var out struct {
				Result struct {
					Value json.RawMessage `json:"value"`
				} `json:"result"`
				ExceptionDetails *struct {
					Text      string `json:"text"`
					Exception *struct {
						Description string `json:"description"`
					} `json:"exception"`
				} `json:"exceptionDetails"`
			}
			if err := json.Unmarshal([]byte(result), &out); err != nil {
				cb("", err)
				return
			}
			if d := out.ExceptionDetails; d != nil {
				msg := d.Text
				if d.Exception != nil && d.Exception.Description != "" {
					msg = d.Exception.Description
				}
				cb("", errors.New(msg))
				return
			}
			var s string
			_ = json.Unmarshal(out.Result.Value, &s)
			cb(s, nil)
		})
	}, func(err error) { cb("", err) })
}

// devtools calls a DevTools protocol method; done may be nil. A method
// that fails gives done its error with the protocol's answer, if any,
// which devtoolsFailure reads.
func (w *window) devtools(method, params string, done func(string, error)) {
	id := 0
	if done != nil {
		w.nextCall++
		id = w.nextCall
		w.calls[id] = done
	}
	hr := withHandler(func(hr, result uintptr) {
		cb := w.calls[id]
		delete(w.calls, id)
		if cb == nil {
			return
		}
		if failed(hr) {
			cb(wstr(result), hresultError(method, hr))
			return
		}
		cb(wstr(result), nil)
	}, func(h uintptr) uintptr {
		return comCall(w.webview, wvCallDevToolsProtocolMethod, uintptr(unsafe.Pointer(u16(method))), uintptr(unsafe.Pointer(u16(params))), h)
	})
	if failed(hr) {
		if cb := w.calls[id]; cb != nil {
			delete(w.calls, id)
			cb("", hresultError(method, hr))
		}
	}
}

// devtoolsFailure is the error of method, which failed with err and
// answer, the protocol's: {"error":{"code":…,"message":…},"id":…}, with
// its message. An evaluation whose document went away is ErrNavigated:
// Chromium fails what it waits for then, before the next document
// commits. The callers that tell apps their errors call it, not devtools,
// which the default menus' Paste reaches in every app.
func devtoolsFailure(method, answer string, err error) error {
	var a any
	_ = json.Unmarshal([]byte(answer), &a)
	top, _ := a.(map[string]any)
	e, _ := top["error"].(map[string]any)
	code, _ := e["code"].(float64)
	message, _ := e["message"].(string)
	switch {
	case method == "Runtime.evaluate" && code == -32000 && message == "Inspected target navigated or closed":
		return platform.ErrNavigated
	case message != "":
		return fmt.Errorf("%w: %s", err, message)
	}
	return err
}

func (w *window) SetZoom(f float64) {
	w.zoom, w.opts.Zoom = f, f // which setUp sets
	w.withWebView(func() { putZoom(w, f) })
}

func (w *window) Zoom() float64 { return w.zoom }

// zoomFactorChanged follows a zoom the user chose, which the controller's
// ZoomFactorChanged tells of.
func (w *window) zoomFactorChanged() {
	if w.userZoomed() {
		w.h.ZoomChanged()
	}
}

// setUpUserAgent applies UserAgent and UserAgentSuffix, which appends to
// WebView2's own user agent when it is all that is set.
func (w *window) setUpUserAgent() {
	s2 := queryInterface(w.settings, &iidICoreWebView2Settings2)
	if s2 == 0 {
		return
	}
	defer release(s2)
	ua := w.opts.UserAgent
	if suffix := w.opts.UserAgentSuffix; suffix != "" {
		if ua == "" {
			ua = userAgentOf(s2)
		}
		if ua != "" {
			ua += " " + suffix
		}
	}
	if ua != "" {
		comCall(s2, set2PutUserAgent, uintptr(unsafe.Pointer(u16(ua))))
	}
}

// userAgentOf returns the user agent Settings2 sets.
func userAgentOf(s2 uintptr) string {
	var p uintptr
	comCall(s2, set2GetUserAgent, uintptr(unsafe.Pointer(&p)))
	return takeWstr(p)
}

// setUserAgent sets the user agent the page sends, which WebView2 decides for
// an empty one. The suffix the options set stays on the end of it.
func (w *window) setUserAgent(ua string) {
	s2 := queryInterface(w.settings, &iidICoreWebView2Settings2)
	if s2 == 0 {
		return
	}
	defer release(s2)
	suffix := w.opts.UserAgentSuffix
	if ua != "" && suffix != "" {
		ua += " " + suffix
	}
	comCall(s2, set2PutUserAgent, uintptr(unsafe.Pointer(u16(ua))))
	if ua == "" && suffix != "" {
		// Whether WebView2 kept the user agent or went back to its own,
		// the suffix stays on the end of it.
		if cur := userAgentOf(s2); cur != "" && !strings.HasSuffix(cur, " "+suffix) {
			comCall(s2, set2PutUserAgent, uintptr(unsafe.Pointer(u16(cur+" "+suffix))))
		}
	}
}

func (w *window) SetUserAgent(ua string) {
	w.opts.UserAgent = ua // which setUp sets
	w.withWebView(func() { w.setUserAgent(ua) })
}

func (w *window) UserAgent() string {
	if w.settings == 0 {
		return w.opts.UserAgent
	}
	s2 := queryInterface(w.settings, &iidICoreWebView2Settings2)
	if s2 == 0 {
		return ""
	}
	defer release(s2)
	return userAgentOf(s2)
}

// ProcessID returns the browser process of the web view
// (ICoreWebView2::get_BrowserProcessId), which every web view of the
// app's environment shares, 0 before the web view is made.
func (w *window) ProcessID() int {
	if w.webview == 0 {
		return 0
	}
	var pid uint32
	if r := comCall(w.webview, wvGetBrowserProcessId, uintptr(unsafe.Pointer(&pid))); failed(r) {
		return 0
	}
	return int(pid)
}

// GPUProcessID returns the GPU process of the web view's environment,
// which its web views share, from ICoreWebView2Environment8's
// GetProcessInfos; 0 before the web view is made, on runtimes older than
// it, and while the environment runs no GPU process.
func (w *window) GPUProcessID() int {
	if w.webview == 0 {
		return 0
	}
	env8 := queryInterface(w.environment(), &iidICoreWebView2Environment8)
	if env8 == 0 {
		return 0
	}
	defer release(env8)
	var infos uintptr
	if failed(comCall(env8, env8GetProcessInfos, uintptr(unsafe.Pointer(&infos)))) || infos == 0 {
		return 0
	}
	defer release(infos)
	var n uint32
	if failed(comCall(infos, procInfosGetCount, uintptr(unsafe.Pointer(&n)))) {
		return 0
	}
	for i := range n {
		var info uintptr
		if failed(comCall(infos, procInfosGetValueAtIndex, uintptr(i), uintptr(unsafe.Pointer(&info)))) || info == 0 {
			continue
		}
		var kind, pid int32
		ok := !failed(comCall(info, procInfoGetKind, uintptr(unsafe.Pointer(&kind)))) && kind == processKindGPU &&
			!failed(comCall(info, procInfoGetProcessId, uintptr(unsafe.Pointer(&pid))))
		release(info)
		if ok {
			return int(pid)
		}
	}
	return 0
}

// webView8 returns the web view's ICoreWebView2_8, which the caller
// releases, or 0 before the web view is made and on runtimes older than
// it.
func (w *window) webView8() uintptr {
	return queryInterface(w.webview, &iidICoreWebView2_8)
}

// getBool8 returns a BOOL property of ICoreWebView2_8, false without it.
func (w *window) getBool8(index int) bool {
	wv8 := w.webView8()
	if wv8 == 0 {
		return false
	}
	defer release(wv8)
	var v int32
	if failed(comCall(wv8, index, uintptr(unsafe.Pointer(&v)))) {
		return false
	}
	return v != 0
}

// IsAudible returns ICoreWebView2_8's IsDocumentPlayingAudio, which
// IsDocumentPlayingAudioChanged (setUp) tells the changes of.
func (w *window) IsAudible() bool { return w.getBool8(wv8GetIsDocumentPlayingAudio) }

// SetAudioMuted puts ICoreWebView2_8's IsMuted, or keeps it for setUp
// until the web view is made. A runtime older than ICoreWebView2_8 can't
// mute.
//
// WebView2 may lose a put that follows another before IsMutedChanged told
// the first, or apply them out of order, and the page then plays muted or
// stays silent unmuted. So one put is in flight at a time: w.muted is the
// state wanted, and mutedChanged puts it again once the runtime told its
// change, if it differs. A put whose IsMutedChanged never comes (none
// does for no change) holds the next one back for mutePutTimeout only.
func (w *window) SetAudioMuted(v bool) {
	w.muted = v
	if w.mutePut.IsZero() || time.Since(w.mutePut) >= mutePutTimeout {
		w.putMuted()
	}
}

// mutePutTimeout is how long a put of IsMuted holds the next back while
// its IsMutedChanged doesn't come.
const mutePutTimeout = time.Second

// putMuted puts w.muted, and holds the next put back until IsMutedChanged
// tells this one landed when it changes what the web view reports. A put
// of what it reports already changes nothing, and none comes for it.
func (w *window) putMuted() {
	w.mutePut = time.Time{}
	wv8 := w.webView8()
	if wv8 == 0 {
		return
	}
	defer release(wv8)
	var cur int32
	if failed(comCall(wv8, wv8GetIsMuted, uintptr(unsafe.Pointer(&cur)))) || (cur != 0) != w.muted {
		w.mutePut = time.Now()
	}
	comCall(wv8, wv8PutIsMuted, boolArg(w.muted))
}

// mutedChanged runs on IsMutedChanged: the put in flight landed, and the
// state wanted since is put if the web view reports another.
func (w *window) mutedChanged() {
	w.mutePut = time.Time{}
	if wv8 := w.webView8(); wv8 != 0 {
		var cur int32
		bad := failed(comCall(wv8, wv8GetIsMuted, uintptr(unsafe.Pointer(&cur))))
		release(wv8)
		if bad || (cur != 0) != w.muted {
			w.putMuted()
		}
	}
}

// IsAudioMuted returns ICoreWebView2_8's IsMuted, or what SetAudioMuted
// keeps until the web view is made, unless it never will be.
func (w *window) IsAudioMuted() bool {
	if w.webview == 0 {
		return w.muted && w.webViewErr == nil
	}
	return w.getBool8(wv8GetIsMuted)
}

// SetMemoryTarget puts ICoreWebView2_19's MemoryUsageTargetLevel once the
// web view is made; a runtime older than ICoreWebView2_19 has none.
func (w *window) SetMemoryTarget(target platform.MemoryTarget) {
	w.memoryTarget = target // for a webview made again
	w.withWebView(func() {
		if wv19 := queryInterface(w.webview, &iidICoreWebView2_19); wv19 != 0 {
			comCall(wv19, wv19PutMemoryUsageTargetLevel, uintptr(target))
			release(wv19)
		}
	})
}

var (
	errPageShows    = errors.New("mygo: the page shows: only the page of a hidden or minimized window, or a web view not shown, can be suspended")
	errNotSuspended = errors.New("mygo: WebView2 did not suspend the page, which it keeps awake (as one playing sound)")
)

// Suspend calls ICoreWebView2_3's TrySuspend, which WebView2 refuses for a
// web view whose controller is visible. A window made hidden shows its
// page with a visible controller until it first shows (seen), so the
// controller of a hidden window, or of a web view in one, is made
// invisible first (parked) until the window shows, Resume, or a failed
// suspension; WebView2 resumes the page by itself as it is made visible
// again. A window hidden after it showed, or minimized, and a web view
// that its window's content doesn't show, have an invisible controller
// already (pageVisible). A runtime older than ICoreWebView2_3 can't
// suspend.
func (w *window) Suspend(cb func(error)) {
	w.withWebViewOr(func() {
		wv3 := queryInterface(w.webview, &iidICoreWebView2_3)
		if wv3 == 0 {
			cb(platform.ErrUnsupported)
			return
		}
		defer release(wv3)
		if !w.parked && !w.top().IsVisible() {
			w.parked = true
			w.putIsVisible()
		}
		var visible int32
		if comCall(w.controller, ctlGetIsVisible, uintptr(unsafe.Pointer(&visible))); visible != 0 {
			cb(errPageShows)
			return
		}
		w.nextCall++
		id := w.nextCall
		w.calls[id] = func(_ string, err error) { cb(err) }
		end := func(err error) {
			delete(w.calls, id)
			if err != nil {
				w.unpark()
			}
			cb(err)
		}
		hr := withHandler(func(hr, suspended uintptr) {
			switch {
			case w.calls[id] == nil:
				// The window closed.
			case failed(hr):
				end(hresultError("TrySuspend", hr))
			case uint32(suspended) == 0: // a BOOL
				end(errNotSuspended)
			default:
				end(nil)
			}
		}, func(h uintptr) uintptr { return comCall(wv3, wv3TrySuspend, h) })
		if failed(hr) {
			end(hresultError("TrySuspend", hr))
		}
	}, cb)
}

// Resume calls ICoreWebView2_3's Resume, and makes the controller that
// Suspend made invisible visible again, as it was.
func (w *window) Resume() {
	w.withWebView(func() {
		if wv3 := queryInterface(w.webview, &iidICoreWebView2_3); wv3 != 0 {
			comCall(wv3, wv3Resume)
			release(wv3)
		}
		w.unpark()
	})
}

// IsSuspended returns ICoreWebView2_3's IsSuspended, false before the web
// view is made and on runtimes older than ICoreWebView2_3.
func (w *window) IsSuspended() bool {
	if w.webview == 0 {
		return false
	}
	wv3 := queryInterface(w.webview, &iidICoreWebView2_3)
	if wv3 == 0 {
		return false
	}
	defer release(wv3)
	var v int32
	return !failed(comCall(wv3, wv3GetIsSuspended, uintptr(unsafe.Pointer(&v)))) && v != 0
}

// unpark makes the controller that Suspend made invisible visible again,
// which resumes a suspended page.
func (w *window) unpark() {
	if w.parked {
		w.parked = false
		w.putIsVisible()
	}
}

// seen tells that the window's pages can be seen: it is neither hidden
// nor minimized. A window made hidden that never showed counts as seen,
// so that its page draws before it first shows, ready to show at once
// (OnReadyToShow), as Electron's paintWhenInitiallyHidden.
func (w *window) seen() bool { return !w.hidden && w.state != sizeMinimized }

// pageVisible is what putIsVisible tells WebView2 of the page: a window's
// is visible while the window can be seen (seen), and a web view's while
// shown in its host's content and the host can be seen, neither while
// parked. Microsoft asks hosts to hide the page of a window hidden or
// minimized, which WebView2 can't tell: the page then draws nothing and
// goes hidden (document.visibilityState), as on macOS and Linux. It is
// visible too while CapturePage waits, since WebView2 captures no page it
// is told is hidden; the window, hidden or minimized, still shows nothing.
func (w *window) pageVisible() bool {
	if w.host != nil {
		return w.shown && (w.capturing > 0 || !w.parked && w.host.seen())
	}
	return w.capturing > 0 || !w.parked && w.seen()
}

// putIsVisible puts the controller's IsVisible (pageVisible). A window's
// page shown again takes the keyboard back if the window has it: its
// WM_SETFOCUS may have come while the page was hidden, too early for
// MoveFocus.
func (w *window) putIsVisible() {
	if w.controller == 0 || w.closed {
		return
	}
	visible := w.pageVisible()
	comCall(w.controller, ctlPutIsVisible, boolArg(visible))
	if w.host == nil {
		was := w.pageShown
		w.pageShown = visible
		if visible && !was && w.seen() && w.IsFocused() {
			w.focusWebView()
		}
	}
}

// CaptureState is always CaptureNone: WebView2 tells nothing of a page's
// capture of the camera, the microphone or the display.
func (w *window) CaptureState(platform.CaptureKind) platform.CaptureState {
	return platform.CaptureNone
}

// SetCaptureState does nothing: WebView2 can't mute or stop a page's
// capture.
func (w *window) SetCaptureState(platform.CaptureKind, platform.CaptureState) {}

// TogglePictureInPicture runs platform.TogglePictureInPicture through the
// DevTools protocol as a user's gesture, which
// requestPictureInPicture() needs.
func (w *window) TogglePictureInPicture() {
	params, _ := json.Marshal(map[string]any{"expression": platform.TogglePictureInPicture, "userGesture": true})
	w.withWebView(func() { w.devtools("Runtime.evaluate", string(params), nil) })
}

// PictureInPictureActive asks the page for its
// document.pictureInPictureElement; false before the web view is made.
func (w *window) PictureInPictureActive(cb func(bool)) {
	if !w.ready || w.closed {
		cb(false)
		return
	}
	w.CallAsyncFunction(platform.PictureInPictureActive, func(s string, err error) {
		cb(err == nil && s == "true")
	})
}

// SessionState is nil: WebView2 has no API for the back/forward list,
// so the core keeps the page's URL alone.
func (w *window) SessionState() []byte { return nil }

// RestoreSessionState can't, for the core to load the page's URL.
func (w *window) RestoreSessionState([]byte) bool { return false }

func (w *window) OpenDevTools() {
	if !w.opts.DevTools {
		return
	}
	w.withWebView(func() {
		comCall(w.webview, wvOpenDevToolsWindow)
		w.devTools = true
	})
}

// CloseDevTools has no WebView2 counterpart; the user closes them.
func (w *window) CloseDevTools()         {}
func (w *window) IsDevToolsOpened() bool { return w.devTools }

func (w *window) CapturePage(cb func([]byte, error)) {
	w.withWebViewOr(func() {
		var stream uintptr
		if r, _, _ := procCreateStreamOnHGlobal.Call(0, 1, uintptr(unsafe.Pointer(&stream))); failed(r) {
			cb(nil, hresultError("CreateStreamOnHGlobal", r))
			return
		}
		w.nextCall++
		id := w.nextCall
		w.calls[id] = func(_ string, err error) { cb(nil, err) }
		w.capturing++
		w.putIsVisible()
		captured := func() {
			w.capturing--
			w.putIsVisible()
		}
		hr := withHandler(func(hr, _ uintptr) {
			if w.calls[id] == nil {
				return // the window closed
			}
			delete(w.calls, id)
			captured()
			defer release(stream)
			if failed(hr) {
				cb(nil, hresultError("CapturePreview", hr))
				return
			}
			cb(hglobalBytes(stream), nil)
		}, func(h uintptr) uintptr {
			return comCall(w.webview, wvCapturePreview, 0, stream, h) // COREWEBVIEW2_CAPTURE_PREVIEW_IMAGE_FORMAT_PNG
		})
		if failed(hr) {
			delete(w.calls, id)
			captured()
			release(stream)
			cb(nil, hresultError("CapturePreview", hr))
		}
	}, func(err error) { cb(nil, err) })
}

// hglobalBytes copies the memory behind a stream made by
// CreateStreamOnHGlobal.
func hglobalBytes(stream uintptr) []byte {
	var mem uintptr
	if r, _, _ := procGetHGlobalFromStream.Call(stream, uintptr(unsafe.Pointer(&mem))); failed(r) {
		return nil
	}
	size, _, _ := procGlobalSize.Call(mem)
	p, _, _ := procGlobalLock.Call(mem)
	if p == 0 {
		return nil
	}
	defer procGlobalUnlock.Call(mem)
	return bytes.Clone(unsafe.Slice((*byte)(native(p)), size))
}

func (w *window) Print() { w.Eval("window.print()") }

// PrintToPDF uses the DevTools protocol, like Chromium's headless mode.
func (w *window) PrintToPDF(o platform.PDFOptions, cb func([]byte, error)) {
	params, _ := json.Marshal(map[string]any{
		"landscape":         o.Landscape,
		"printBackground":   o.Background,
		"paperWidth":        o.PageWidth,
		"paperHeight":       o.PageHeight,
		"marginTop":         o.MarginTop,
		"marginRight":       o.MarginRight,
		"marginBottom":      o.MarginBottom,
		"marginLeft":        o.MarginLeft,
		"preferCSSPageSize": false,
	})
	w.withWebViewOr(func() {
		w.devtools("Page.printToPDF", string(params), func(res string, err error) {
			if err != nil {
				cb(nil, fmt.Errorf("mygo: printing to PDF: %w", devtoolsFailure("Page.printToPDF", res, err)))
				return
			}
			var r struct {
				Data string `json:"data"`
			}
			if err := json.Unmarshal([]byte(res), &r); err != nil {
				cb(nil, err)
				return
			}
			pdf, err := base64.StdEncoding.DecodeString(r.Data)
			cb(pdf, err)
		})
	}, func(err error) { cb(nil, err) })
}

// Custom scheme requests.

func (w *window) resourceRequested(_, args uintptr) {
	var req uintptr
	if comCall(args, resReqGetRequest, uintptr(unsafe.Pointer(&req))) != sOK || req == 0 {
		return
	}
	defer release(req)
	var p uintptr
	comCall(req, reqGetURI, uintptr(unsafe.Pointer(&p)))
	uri := takeWstr(p)
	var resource int32
	comCall(args, resReqGetResourceContext, uintptr(unsafe.Pointer(&resource)))
	const (
		document = 1 // COREWEBVIEW2_WEB_RESOURCE_CONTEXT_DOCUMENT
		media    = 4 // COREWEBVIEW2_WEB_RESOURCE_CONTEXT_MEDIA
	)
	if w.contentFilter != nil && w.contentFilter(args, req, uri, resource) {
		return
	}

	if html, ok := w.htmlFor[uri]; ok && resource == document {
		w.respond(args, 0, 200, textproto.MIMEHeader{"Content-Type": {"text/html; charset=utf-8"}}, []byte(html))
		return
	}
	target := w.appURL(uri)
	if target == uri {
		return // not ours
	}
	comCall(req, reqGetMethod, uintptr(unsafe.Pointer(&p)))
	sreq := &platform.SchemeRequest{Method: takeWstr(p), URL: target, Header: requestHeaders(req)}
	var content uintptr
	if comCall(req, reqGetContent, uintptr(unsafe.Pointer(&content))) == sOK && content != 0 {
		var status int
		sreq.Body, status = readStream(content, &sreq.BodyReservation)
		release(content)
		if status != 0 {
			sreq.BodyReservation.Release()
			sreq.RejectStatus = status
		}
	}
	if resource == media {
		// Media elements ask for the rest of the file from a byte on
		// (bytes=X-): narrowed, a response ends soon, and the element asks
		// for what follows as it plays.
		header := textproto.MIMEHeader(sreq.Header)
		if r := header.Get("Range"); r != "" {
			header.Set("Range", schemestream.ClampRange(r, mediaRange))
		}
	}
	var deferral uintptr
	if comCall(args, resReqGetDeferral, uintptr(unsafe.Pointer(&deferral))) != sOK {
		sreq.BodyReservation.Release()
		return
	}
	addRef(args)
	ctx, cancel := context.WithCancel(context.Background())
	sreq.Context = ctx
	r := &schemeResponse{w: w, args: args, deferral: deferral, cancel: cancel, url: target, document: resource == document}
	r.pipe = schemestream.NewPipe(streamLimit, func() { w.b.post(r.handover) })
	if w.schemes == nil {
		w.schemes = map[*schemeResponse]struct{}{}
	}
	w.schemes[r] = struct{}{}
	sreq.Responder = r
	w.h.SchemeRequest(sreq)
}

func requestHeaders(req uintptr) textproto.MIMEHeader {
	h := textproto.MIMEHeader{}
	var headers, iter uintptr
	if comCall(req, reqGetHeaders, uintptr(unsafe.Pointer(&headers))) != sOK || headers == 0 {
		return h
	}
	defer release(headers)
	if comCall(headers, headersGetIterator, uintptr(unsafe.Pointer(&iter))) != sOK || iter == 0 {
		return h
	}
	defer release(iter)
	for {
		var has int32
		comCall(iter, iterGetHasCurrentHeader, uintptr(unsafe.Pointer(&has)))
		if has == 0 {
			return h
		}
		var name, value uintptr
		comCall(iter, iterGetCurrentHeader, uintptr(unsafe.Pointer(&name)), uintptr(unsafe.Pointer(&value)))
		h.Add(takeWstr(name), takeWstr(value))
		var more int32
		comCall(iter, iterMoveNext, uintptr(unsafe.Pointer(&more)))
		if more == 0 {
			return h
		}
	}
}

// respond answers a WebResourceRequested event; deferral is 0 for a
// synchronous answer.
func (w *window) respond(args, deferral uintptr, status int, header textproto.MIMEHeader, body []byte) {
	w.respondStream(args, deferral, status, header, memStream(body))
}

// respondStream answers with the body stream, and releases it.
func (w *window) respondStream(args, deferral uintptr, status int, header textproto.MIMEHeader, stream uintptr) {
	var raw strings.Builder
	for k, vs := range header {
		for _, v := range vs {
			raw.WriteString(k + ": " + v + "\r\n")
		}
	}
	var resp uintptr
	hr := comCall(w.environment(), envCreateWebResourceResponse, stream, uintptr(status),
		uintptr(unsafe.Pointer(u16(statusText(status)))), uintptr(unsafe.Pointer(u16(raw.String()))), uintptr(unsafe.Pointer(&resp)))
	release(stream)
	if !failed(hr) && resp != 0 {
		comCall(args, resReqPutResponse, resp)
		release(resp)
	}
	if deferral != 0 {
		comCall(deferral, deferralComplete)
	}
}

const (
	// streamLimit is how much of a response's body MyGo holds for
	// WebView2: the handler's writes, the shared layer's chunks
	// (protocol.go), wait once this much was not read.
	streamLimit = 1 << 20
	// mediaRange is the most a media element gets for a range it left
	// open (bytes=X-).
	mediaRange = 4 << 20
)

// schemeResponse answers a custom scheme request. The handler's goroutine
// writes the body into a pipe (WriteBody). A body that ends before it
// fills the pipe (streamLimit) is answered whole at Finish, as WebView2's
// documentation asks: a response's content is all there when the
// deferral completes. A larger one is answered as the pipe fills, with a
// stream that reads the pipe as the handler writes it (bodyStream): MyGo
// holds at most about streamLimit of it, and the handler waits while
// WebView2 is behind. WebView2 reads the streams of all responses on one
// thread (MicrosoftEdge/WebView2Feedback#3519), and a Read waiting for a
// handler holds the others back: answering only once that much was
// written keeps a handler that is slow to start from doing so.
//
// The request's context is canceled once the response is answered whole,
// once WebView2 releases the stream of a streaming one, and when the
// window closes.
type schemeResponse struct {
	w        *window
	args     uintptr
	deferral uintptr
	cancel   context.CancelFunc
	url      string
	document bool // a page loads, rather than a resource of one
	status   int
	header   textproto.MIMEHeader
	pipe     *schemestream.Pipe
	// answered is set once WebView2 has its answer and the deferral is
	// complete; streaming when that answer is the pipe's stream; done
	// once the handler is done with the response (Finish, Fail) or the
	// window closed.
	answered, streaming, done bool
}

func (r *schemeResponse) Respond(status int, header map[string][]string) {
	if r.done || r.answered {
		return
	}
	r.status, r.header = status, header
	if r.w.closed {
		r.abort(errDestroyed)
		return
	}
	if r.document && status < 300 && isDownload(r.header) {
		// WebView2 does not download what it gets from here: the page
		// stays, and the app serves the URL again into a download.
		r.answer(204, nil, nil)
		r.pipe.Release() // the handler's writes fail: nothing reads them
		r.w.h.SchemeDownload(r.url)
	}
}

// Write is not used: the body goes through WriteBody.
func (r *schemeResponse) Write([]byte) {}

// WriteBody writes to the pipe, waiting while it is full. It fails once
// WebView2 no longer reads the response.
func (r *schemeResponse) WriteBody(p []byte) error { return r.pipe.Write(p) }

// handover answers with the stream of the pipe, which the handler filled
// (the pipe's onFull, posted to the main thread).
func (r *schemeResponse) handover() {
	if r.answered || r.done {
		return
	}
	if r.w.closed {
		r.abort(errDestroyed)
		return
	}
	if r.status == 0 {
		r.status = 200
	}
	r.answered, r.streaming = true, true
	size := int64(-1)
	if n, err := strconv.ParseInt(r.header.Get("Content-Length"), 10, 64); err == nil && n >= 0 {
		size = n
	}
	// The stream cancels the context once WebView2 releases it.
	r.w.respondStream(r.args, r.deferral, r.status, r.header, newBodyStream(r.pipe, size, r.cancel))
	release(r.deferral)
	release(r.args)
}

// answer answers with a body held whole, and cancels the context. With
// status 0, it only completes the deferral: WebView2 gets no response.
func (r *schemeResponse) answer(status int, header textproto.MIMEHeader, body []byte) {
	r.answered = true
	if !r.w.closed && status != 0 {
		r.w.respond(r.args, r.deferral, status, header, body)
	} else {
		comCall(r.deferral, deferralComplete)
	}
	release(r.deferral)
	release(r.args)
	r.cancel()
}

// isDownload reports whether a page response is a file to save: an
// attachment, or plain bytes.
func isDownload(h textproto.MIMEHeader) bool {
	disposition := strings.ToLower(strings.TrimSpace(h.Get("Content-Disposition")))
	return strings.HasPrefix(disposition, "attachment") || strings.HasPrefix(h.Get("Content-Type"), "application/octet-stream")
}

func (r *schemeResponse) Finish() {
	if r.done {
		return
	}
	r.end()
	r.pipe.Close() // a streaming body ends after what the pipe holds
	if r.answered {
		return
	}
	if r.status == 0 {
		r.status = 200
	}
	r.answer(r.status, r.header, r.pipe.Take())
	r.pipe.Release()
}

func (r *schemeResponse) Fail(err error) {
	if r.done {
		return
	}
	r.end()
	switch {
	case r.streaming:
		r.pipe.Fail(err) // WebView2's reads fail once they took what came before
	case !r.answered:
		r.answer(502, textproto.MIMEHeader{"Content-Type": {"text/plain; charset=utf-8"}}, []byte(err.Error()))
		r.pipe.Release()
	}
}

// abort ends a response whose handler still runs as its window closes:
// the handler's writes fail and its context is canceled.
func (r *schemeResponse) abort(err error) {
	if r.done {
		return
	}
	r.end()
	switch {
	case r.streaming:
		r.pipe.Fail(err)
	case !r.answered:
		r.answer(0, nil, nil)
	}
	r.pipe.Release()
	r.cancel()
}

// end records that the handler is done with the response.
func (r *schemeResponse) end() {
	r.done = true
	delete(r.w.schemes, r)
}

// abortSchemes ends the responses whose handlers still run.
func (w *window) abortSchemes(err error) {
	for r := range w.schemes {
		r.abort(err)
	}
}

// openScript makes window.open give WebView2 the URLs of the app's schemes
// as the http://[<host>.]<scheme>.localhost/ URLs that serve them (webURL), which
// the popup can load as it opens, keeping its opener (newWindowRequested).
func (w *window) openScript() string {
	schemes, _ := json.Marshal(w.opts.Schemes)
	return `(() => {
	const schemes = ` + string(schemes) + `, open = window.open;
	if (typeof open !== "function") return;
	window.open = function (url, ...rest) {
		try {
			const u = new URL(String(url), location.href), scheme = u.protocol.slice(0, -1);
			const host = u.hostname.toLowerCase();
			if (!u.port && !u.username && !u.password && schemes.includes(scheme) && (host === "localhost" || /^(?=.{1,253}$)[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$/.test(host))) {
				url = "http://" + (host === "localhost" ? "" : host + ".") + scheme + ".localhost" + u.pathname + u.search + u.hash;
			}
		} catch {}
		return open.call(this, url, ...rest);
	};
})();`
}
