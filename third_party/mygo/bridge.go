//go:build !js

package mygo

import (
	"context"
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo/internal/bridge"
	"github.com/egoist/mygo/internal/jsexpr"
	"github.com/egoist/mygo/internal/platform"
)

// What windows say to the bridge in their pages, and what they hear from
// it. Builds for browsers, whose windows show no pages, leave it out with
// the JSON it takes (bridge_js.go).

// bridgeScript returns the script that installs the bridge in the
// window's pages.
func (w *Window) bridgeScript() string {
	return bridge.Script(bridge.Config{
		Platform:    jsPlatform(),
		WindowID:    w.top().id, // the window a web view is in
		Version:     Version,
		Secret:      w.secret,
		RuntimeName: w.runtimeName,
		Locale:      App.Locale(),
		Dir:         appDir(),
		Fit:         w.fitLimits(),
		IPC:         ipcConfig(),
	})
}

// fetchIPC tells whether the bridge posts its messages with fetch
// (bridge.IPC) rather than to the script message handler, which the
// backend says: older WebKit on macOS turns the body of every script
// message into an Objective-C object with JavaScriptCore on the main
// thread, whose garbage collector can then catch that thread running Go
// code, on a stack it does not expect, and crash the app (#3131).
var fetchIPC = func() bool {
	b, ok := backend().(interface{ BridgeFetch() bool })
	return ok && b.BridgeFetch()
}

// ipcConfig returns where the bridge posts its messages with fetch, or
// nil where it posts them to the script message handler.
func ipcConfig() *bridge.IPC {
	if !fetchIPC() {
		return nil
	}
	schemes := appSchemes()
	slices.Sort(schemes)
	return &bridge.IPC{Schemes: schemes, Path: bridge.IPCPath, Origin: frontendScheme + "://localhost"}
}

// fitLimits returns the limits of the size of a window that takes its
// page's (FitContent), in the CSS pixels of its page, or nil. Main thread
// only.
func (w *Window) fitLimits() *bridge.FitContent {
	if w.fit == nil || w.content {
		return nil
	}
	l := bridge.NewFitContent(w.fit.min, w.fit.max, w.fit.zoom)
	return &l
}

// zoomChanged tells the page of a window that its zoom changed, and with
// it the CSS pixels of the room the window controls take and of the
// limits of FitContent: the page that shows through an event, and the
// pages it loads next through its scripts. Main thread only.
func (w *Window) zoomChanged() {
	w.sendTitleBar()
	if w.fit == nil || w.native == nil || w.content {
		return
	}
	w.fit.zoom = w.native.Zoom()
	w.userScripts = w.pageScripts()
	w.native.SetUserScripts(w.userScripts)
	if msg, err := encodeEvent(bridge.FitContentEvent, w.fitLimits()); err == nil {
		w.enqueue(msg, true)
	}
	// The content keeps its size in CSS pixels, which are other DIPs now.
	if f := w.fit; f.told {
		w.fitContentSize(f.content)
	}
}

// preferencesScriptIndex is the place of preferencesScript in a window's
// user scripts, right after the bridge, which it tells.
const preferencesScriptIndex = 1

// pageScripts are the scripts a page of the window gets at document start:
// the bridge, the preferences of the page, the console script while it
// has OnConsoleMessage listeners and the preload script.
// It binds the controls of a title bar the first time a window has a page
// (bindTitleBarControls).
func (w *Window) pageScripts() []platform.UserScript {
	if !w.content {
		bindTitleBarControls()
	}
	scripts := []platform.UserScript{{Source: w.bridgeScript()}, {Source: preferencesScript()}}
	if w.consoleHooked {
		scripts = append(scripts, platform.UserScript{Source: consoleScript(w)})
	}
	if w.preload != "" {
		scripts = append(scripts, platform.UserScript{Source: w.preload, AllFrames: w.preloadAllFrames})
	}
	return scripts
}

// localeEvent returns the message of LocaleEvent for locale.
func localeEvent(locale string) (message, error) {
	return encodeEvent(bridge.LocaleEvent, bridge.Locale{Locale: locale, Dir: appDir()})
}

// sendLocale tells the page of a window the language the app shows, which
// the bridge configuration told it at document start: a page that started
// loading as the language changed may have had the one before. The bridge
// tells its listeners only of a language it did not have. Main thread
// only.
func (w *Window) sendLocale() {
	if w.content || w.native == nil {
		return
	}
	if msg, err := localeEvent(App.Locale()); err == nil {
		w.enqueue(msg, true)
	}
}

// pagesLocaleChanged tells the pages of every window the language the app
// shows, and makes it the one of the pages they load later. Main thread
// only.
func pagesLocaleChanged(locale string) {
	msg, err := localeEvent(locale)
	if err != nil {
		return
	}
	for _, w := range pageWindows() {
		if w.content || w.native == nil {
			continue
		}
		w.userScripts = w.pageScripts()
		w.native.SetUserScripts(w.userScripts)
		w.enqueue(msg, true)
	}
}

// preferencesScript tells a page the desktop's preferences at document
// start. Main thread only.
func preferencesScript() string {
	b, _ := json.Marshal(Theme.preferences())
	return bridge.PreferencesScript(b)
}

// sendPreferences tells the pages that the desktop's preferences changed.
// Main thread only.
func sendPreferences() {
	prefs, script := Theme.preferences(), preferencesScript()
	for _, w := range pageWindows() {
		w.sendPreferences(prefs, script)
	}
}

// sendPreferences tells the page of w that the preferences changed, if
// they did: the documents it loads next through its user script, which
// the backend replaces, so that their first paint has them, and the
// current one through the event. Main thread only.
func (w *Window) sendPreferences(prefs ThemePreferences, script string) {
	if w.content || w.native == nil || len(w.userScripts) <= preferencesScriptIndex ||
		w.userScripts[preferencesScriptIndex].Source == script {
		return
	}
	scripts := slices.Clone(w.userScripts)
	scripts[preferencesScriptIndex].Source = script
	w.userScripts = scripts
	w.native.SetUserScripts(scripts)
	if msg, err := encodeEvent(bridge.PreferencesEvent, prefs); err == nil {
		w.enqueue(msg, true)
	}
}

// decodeResult decodes the JSON result of eval into v.
func decodeResult(raw []byte, v any) error { return json.Unmarshal(raw, v, decodeOptions) }

// evalCanceled, a hook of tests, runs after eval delivered the
// cancellation of its context. Cancellations run on goroutines of their
// own, which may outlive the test that set it, so it is atomic.
var evalCanceled atomic.Pointer[func()]

// eval returns the JSON result of code, which shares the memory of the
// page's answer.
func (w *Window) eval(ctx context.Context, code string) (jsontext.Value, error) {
	if w.content {
		return nil, errNoPage
	}
	type result struct {
		raw string
		err error
	}
	// The cancellation, the page and the window closing may all answer; the
	// first one counts and the others must not block.
	ch := make(chan result, 3)
	stop := context.AfterFunc(ctx, func() {
		deliver(ch, result{err: ctx.Err()})
		if f := evalCanceled.Load(); f != nil {
			(*f)()
		}
	})
	defer stop()

	// Code that cannot be an expression runs as a function body at once:
	// WebKit tells the page's error event of a script that does not compile
	// ("Script error."). Read here, off the main thread: a big script takes
	// a while.
	expr := jsexpr.Expr(code)
	notExpr := jsexpr.NotExpression(expr)

	ran := false
	var off func()
	w.do(func(n platform.Window) {
		ran = true
		// A window opened with the quit under way: no one will close it, and
		// the event loop stops before the page answers.
		if nativeCalls.stopped {
			deliver(ch, result{err: errLoopStopped})
			return
		}
		// The page of a closed window never answers.
		off = w.onClosed.add(func() { deliver(ch, result{err: errDestroyed}) }, false)
		body := func(n platform.Window) {
			n.CallAsyncFunction(fmt.Sprintf(jsexpr.BodyForm, code), func(res string, err error) {
				deliver(ch, result{raw: res, err: err})
			})
		}
		if notExpr {
			body(n)
			return
		}
		n.CallAsyncFunction(fmt.Sprintf(jsexpr.ExprForm, expr), func(res string, err error) {
			if err == nil {
				deliver(ch, result{raw: res})
				return
			}
			if !strings.HasPrefix(err.Error(), "SyntaxError") {
				// It may have run (and then the page navigated or
				// crashed): running it again could run it twice.
				deliver(ch, result{err: err})
				return
			}
			// Not an expression: run it as a function body instead. The
			// first attempt failed to compile, so nothing ran twice.
			onMain(func() {
				if w.native == nil {
					deliver(ch, result{err: errDestroyed})
					return
				}
				body(w.native)
			})
		})
	})
	if !ran {
		return nil, errDestroyed
	}
	r := await(ch)
	if off != nil {
		off()
	}
	if r.err != nil {
		return nil, r.err
	}
	var out struct {
		OK   bool     `json:"ok"`
		V    rawValue `json:"v"`
		E    string   `json:"e"`
		Left bool     `json:"left"`
	}
	if err := json.Unmarshal(stringBytes(r.raw), &out, decodeOptions); err != nil {
		return nil, fmt.Errorf("mygo: unexpected eval result %q: %w", r.raw, err)
	}
	if out.Left {
		return nil, platform.ErrNavigated
	}
	if !out.OK {
		return nil, &EvalError{Message: out.E}
	}
	return jsontext.Value(out.V), nil
}

// sendTitleBar tells the page of a window with a hidden title bar the room
// its controls take. The backend's script tells the first page at document
// start; this keeps the current page, and later ones, up to date. Main
// thread only.
func (w *Window) sendTitleBar() {
	if w.content || !w.hiddenTitleBar || w.native == nil {
		return
	}
	if msg, err := encodeEvent(bridge.TitleBarEvent, bridge.NewTitleBar(w.native.TitleBar(), w.native.Zoom())); err == nil {
		w.enqueue(msg, true)
	}
}

// sendActive tells the page of a window, or of a web view in one, whether
// the window is drawn as active (active.go). Pages start active, and hear
// otherwise as their DOM is ready. Main thread only.
func (w *Window) sendActive() {
	if w.content || w.native == nil {
		return
	}
	if msg, err := encodeEvent(bridge.WindowActiveEvent, w.top().active); err == nil {
		w.enqueue(msg, true)
	}
}

// maxUntrustedMessage is the size of the largest message an untrusted
// page (PageOptions.Untrusted) may post: what MyGo's bridge posts in pages
// that call no Go method is much smaller.
const maxUntrustedMessage = 4 << 10

// handleMessage routes a message posted by the page bridge. It runs on the
// main thread.
func (w *Window) handleMessage(msg string) {
	if w.untrusted && len(msg) > maxUntrustedMessage {
		return // what the bridge posts is smaller
	}
	msg, ok := strings.CutPrefix(msg, w.secret)
	if !ok {
		return // not from the bridge
	}
	// Calls are decoded and executed off the main thread. The page context
	// is captured here so a navigation cannot slip in between.
	if len(msg) > 12 && msg[:12] == `{"t":"call",` {
		if !w.trusted {
			// Refused right away, without a goroutine per message, and
			// without decoding its arguments, which could expand many
			// times over in the decoder.
			refuseCall(w, msg)
			return
		}
		go handleCall(w, w.pageContext(), msg, w.trusted)
		return
	}
	// The console script's (console.go), which only apps that listen link,
	// heard while the window's pages get it.
	if strings.HasPrefix(msg, `{"t":"console",`) {
		if w.consoleHooked {
			consoleMessage(w, msg)
		}
		return
	}
	// A source's value is the largest message a page sends: decode only
	// what routes it, and let the call's goroutine decode the value. The
	// bridge writes "t" first, so the prefix catches every value it sends;
	// one written otherwise falls through and is dropped, which only the
	// page's own bridge could do, and it never does.
	if len(msg) > 16 && msg[:16] == `{"t":"src-push",` {
		if !w.trusted {
			return // a page that may not call holds no sources either
		}
		if hooks := sourceHooksPtr.Load(); hooks != nil {
			var m struct {
				C int64    `json:"c"`
				K string   `json:"k"`
				P rawValue `json:"p"`
			}
			if err := json.Unmarshal(stringBytes(msg), &m, decodeOptions); err == nil {
				hooks.message(w, m.C, m.K, m.P, false)
			}
		}
		return
	}
	var m struct {
		T  string  `json:"t"`
		X  float64 `json:"x"` // drop
		Y  float64 `json:"y"`
		C  int64   `json:"c"` // channels and sources
		K  string  `json:"k"`
		ID int64   `json:"id"` // the call of a cancel
		N  int64   `json:"n"`
		V  string  `json:"v"` // theme-color
		W  float64 `json:"w"` // content-size
		H  float64 `json:"h"`
		SW float64 `json:"sw"`
		SH float64 `json:"sh"`
		// context-menu: the link, its text, the image, the media, the
		// selection, and whether it is editable.
		L  string `json:"l"`
		LT string `json:"lt"`
		I  string `json:"i"`
		M  string `json:"m"`
		S  string `json:"s"`
		E  bool   `json:"e"`
	}
	if err := json.Unmarshal(stringBytes(msg), &m, decodeOptions); err != nil {
		return
	}
	switch m.T {
	case "cancel":
		// The page gave up a call: the method's context is canceled, and
		// the reply is of no use to it.
		w.cancelCall(m.ID, m.K)
	case "dom-ready":
		w.releaseHeld()
		// The script at document start may tell a later page the room of
		// the controls before a change.
		w.sendTitleBar()
		w.sendLocale()
		if !w.top().active {
			w.sendActive()
		}
		w.flush()
		fire(&w.onDOMReady)
		w.readyToShow()
	case "theme-color":
		c, err := parseColor(m.V)
		w.setThemeColor(c, m.V != "" && err == nil)
	case "content-size":
		w.fitContentSize(contentSize{m.W, m.H, m.SW, m.SH})
	case "drag":
		if w.native != nil && !w.untrusted {
			w.native.StartDrag()
		}
	case "dblclick":
		if w.native != nil && !w.untrusted {
			w.native.TitleBarDoubleClicked()
		}
	case "escape":
		w.escape()
	case "context-menu":
		// What a context menu about to open was opened on, which the
		// backend may not tell (context_menu.go). An untrusted page's
		// record over maxUntrustedMessage, as of a long selection, is
		// dropped with the rest.
		if w.onContextMenu.len() > 0 {
			w.contextTarget = &contextTarget{platform.ContextMenuTarget{
				LinkURL: m.L, LinkText: m.LT, ImageURL: m.I, MediaURL: m.M, SelectionText: m.S, Editable: m.E,
			}, m.X, m.Y}
		}
	case "drop":
		if w.native != nil {
			w.filesDropped(w.native.DroppedFiles(), int(m.X), int(m.Y))
		}
	case "chan-ack":
		if c := w.channel(m.C, m.K); c != nil {
			c.ack(m.N)
		}
	case "chan-close":
		w.pageClosedChannel(m.C, m.K)
	case "src-end":
		if !w.trusted {
			return // a page that may not call holds no sources either
		}
		if hooks := sourceHooksPtr.Load(); hooks != nil {
			hooks.message(w, m.C, m.K, nil, true)
		}
	}
}

// consoleMuteScript mutes the console script's hook in the page showing
// as the last OnConsoleMessage listener goes.
const consoleMuteScript = bridge.ConsoleMuteScript

// linkConsole links what the page's console takes (OnConsoleMessage):
// its script, and the decoding of its messages.
func linkConsole() {
	consoleOnce.Do(func() {
		consoleScript = func(w *Window) string {
			limit := maxConsoleMessage
			if w.untrusted {
				limit = maxUntrustedMessage - len(w.secret) // what handleMessage takes
			}
			return bridge.ConsoleScript(bridge.ConsoleConfig{Secret: w.secret, Max: limit})
		}
		consoleMessage = consoleMessageOf
	})
}

// consoleMessageOf tells the listeners of the page's console a message of
// its script. Main thread only.
func consoleMessageOf(w *Window, msg string) {
	var m struct {
		L string `json:"l"` // level
		V string `json:"v"` // text
		U string `json:"u"` // URL, line and column
		N int    `json:"n"`
		C int    `json:"c"`
		S string `json:"s"` // stack
	}
	// A lone surrogate, which a page may log, as U+FFFD.
	if err := json.Unmarshal(stringBytes(msg), &m, jsontext.AllowInvalidUTF8(true)); err != nil {
		return
	}
	level := ConsoleLevel(m.L)
	switch level {
	case ConsoleLog, ConsoleInfo, ConsoleWarn, ConsoleError, ConsoleDebug:
	default:
		level = ConsoleLog
	}
	// The URLs WebView2 gives the app's schemes, as Page.URL names them;
	// the text is the page's own.
	fire1(&w.onConsoleMessage, ConsoleMessage{Level: level, Text: m.V, URL: appURL(m.U), Line: m.N, Column: m.C, Stack: appURLs(m.S)})
}

// findScript returns the script with which FindInPage asks the bridge.
func findScript(text string, opts FindOptions) string {
	t, _ := jsonv1.Marshal(text)
	o, _ := jsonv1.Marshal(map[string]bool{"matchCase": opts.MatchCase, "backward": opts.Backward, "next": opts.FindNext})
	return fmt.Sprintf("window.__mygo.find(%s, %s)", t, o)
}
