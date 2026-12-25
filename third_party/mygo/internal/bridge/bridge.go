// Package bridge embeds the renderer runtime that MyGo injects into pages.
//
// bridge.js is built from ../../packages/bridge by `bun run build` and
// committed, so building a MyGo application never requires Bun.
package bridge

import (
	_ "embed"
	"encoding/json"

	"github.com/egoist/mygo/internal/platform"
)

//go:embed bridge.js
var source string

// Config is passed to the bridge as __MYGO_CONFIG__.
type Config struct {
	Platform string `json:"platform"`
	WindowID int    `json:"windowId"`
	Version  string `json:"version"`
	// Secret prefixes every message the bridge posts.
	Secret string `json:"secret"`
	// RuntimeName is the public property on window, by default "mygo".
	RuntimeName string `json:"runtimeName,omitempty"`
	// Locale is the language the app shows, e.g. "zh-Hans", and Dir the
	// direction it is written in, "ltr" or "rtl", which pages read as
	// mygo.locale and mygo.dir from document start.
	Locale string `json:"locale"`
	Dir    string `json:"dir"`
	// Fit is the limits of a window that takes the size of its page's
	// content (FitContent), nil for other windows.
	Fit *FitContent `json:"fit,omitempty"`
	// IPC, when set, has the bridge post its messages with fetch to the
	// web view's handler of MyGo's schemes, instead of to the script
	// message handler.
	IPC *IPC `json:"ipc,omitempty"`
	// Endpoint, as "/__mygo/", is where the app serves a browser tab of
	// `mygo dev`, which talks to Go over HTTP rather than through a web
	// view: it posts its messages to post, hears Go's at events.
	Endpoint string `json:"endpoint,omitempty"`
}

// IPC is where the bridge posts its messages with fetch: to Path on the
// page's own origin when its scheme is one of Schemes, else to Path on
// Origin, in batches of a message a line.
type IPC struct {
	Schemes []string `json:"schemes"`
	Path    string   `json:"path"`
	Origin  string   `json:"origin"`
}

// IPCPath is the path the bridge posts its messages to.
const IPCPath = "/__mygo/ipc"

// Script returns the bridge source configured for one window.
func Script(cfg Config) string {
	b, _ := json.Marshal(cfg)
	return "(function(__MYGO_CONFIG__){\n" + source + "})(" + string(b) + ");"
}

// browserSource lends the bridge of a browser tab of `mygo dev` the
// transport of browsers, which only the builds of mygo dev link.
//
//go:embed browser.js
var browserSource string

// BrowserScript returns the script a browser tab of `mygo dev` runs
// before the bridge, whose Config names the tab's Endpoint.
func BrowserScript() string { return browserSource }

// consoleSource is the script of the pages whose console Go listens to,
// which only apps that call Page.OnConsoleMessage link.
//
//go:embed console.js
var consoleSource string

// ConsoleConfig is passed to the console script as __MYGO_CONSOLE__.
type ConsoleConfig struct {
	// Secret prefixes every message the script posts, as Config's.
	Secret string `json:"secret"`
	// Max is the size of the largest message the script posts, in bytes
	// of UTF-8, the secret left out: the script cuts the text, the stack
	// and the URL to fit.
	Max int `json:"max"`
}

// ConsoleScript returns the console script configured for one window: it
// wraps the page's console methods and listens for its uncaught errors and
// unhandled rejections, and posts each as a message
// {"t":"console","l":level,"v":text,"u":url,"n":line,"c":column,"s":stack}.
// It hooks a document once, wherever it is injected, and running again
// unmutes the hook ConsoleMuteScript muted.
func ConsoleScript(cfg ConsoleConfig) string {
	b, _ := json.Marshal(cfg)
	return "(function(__MYGO_CONSOLE__){\n" + consoleSource + "})(" + string(b) + ");"
}

// ConsoleMuteScript mutes the console script's hook in the page showing:
// its wrappers stay, so that a page's own wrapper put over them since
// keeps working, but call the console's methods alone, telling and
// formatting nothing, until ConsoleScript runs in the page again.
const ConsoleMuteScript = `(function(h){if(h)h.muted=true})(window[Symbol.for("mygo.console")]);`

// TitleBarEvent tells a page of a window with a hidden title bar the room
// the window controls take. The bridge keeps it in the --mygo-titlebar-*
// CSS variables.
const TitleBarEvent = "mygo:title-bar"

// LocaleEvent tells the pages of a window that the language the app shows
// changed, with a Locale. The bridge configuration tells pages the
// language at document start; the event is sent as a page loads too, for
// one that started loading as the language changed, and the bridge tells
// its listeners only of a language the page did not have.
const LocaleEvent = "mygo:locale"

// Locale is the payload of LocaleEvent.
type Locale struct {
	Locale string `json:"locale"`
	Dir    string `json:"dir"`
}

// TitleBar is the payload of TitleBarEvent, in CSS pixels.
type TitleBar struct {
	Height float64 `json:"height"`
	Left   float64 `json:"left"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
	// ControlsLeft and ControlsRight are how far from the side edges the
	// controls on that side start: the room before them.
	ControlsLeft  float64 `json:"controlsLeft"`
	ControlsRight float64 `json:"controlsRight"`
}

// NewTitleBar converts the room of the window controls to the CSS pixels
// of a page shown at zoom.
func NewTitleBar(tb platform.TitleBar, zoom float64) TitleBar {
	if zoom <= 0 {
		zoom = 1
	}
	return TitleBar{Height: float64(tb.Height) / zoom, Left: float64(tb.Left) / zoom, Right: float64(tb.Right) / zoom, Bottom: float64(tb.Bottom) / zoom,
		ControlsLeft: float64(tb.ControlsLeft) / zoom, ControlsRight: float64(tb.ControlsRight) / zoom}
}

// FitContentEvent tells the page of a window that takes the size of its
// content (FitContent) the limits of that size, with a FitContent, when
// the page's zoom changed them. The bridge configuration tells them at
// document start.
const FitContentEvent = "mygo:fit-content"

// FitContent is the limits of the size of a window that takes its
// content's, in CSS pixels; 0 is none. The bridge lays the page's root
// element out within them.
type FitContent struct {
	MinWidth  float64 `json:"minWidth"`
	MinHeight float64 `json:"minHeight"`
	MaxWidth  float64 `json:"maxWidth"`
	MaxHeight float64 `json:"maxHeight"`
}

// NewFitContent converts the limits of a window's size, in DIPs, to the CSS
// pixels of a page shown at zoom.
func NewFitContent(minSize, maxSize platform.Size, zoom float64) FitContent {
	if zoom <= 0 {
		zoom = 1
	}
	return FitContent{
		MinWidth:  float64(minSize.Width) / zoom,
		MinHeight: float64(minSize.Height) / zoom,
		MaxWidth:  float64(maxSize.Width) / zoom,
		MaxHeight: float64(maxSize.Height) / zoom,
	}
}

// TitleBarScript delivers TitleBarEvent at document start, after the
// bridge, so that a page lays out around the window controls before it
// first paints.
func TitleBarScript(tb platform.TitleBar, zoom float64) string {
	p, _ := json.Marshal(NewTitleBar(tb, zoom))
	return `window.__mygo&&window.__mygo.receive({"t":"event","n":"` + TitleBarEvent + `","p":` + string(p) + `});`
}

// WindowActiveEvent tells a page whether its window is drawn as active,
// true or false: the bridge keeps it for mygo-runtime's windowActive(),
// and sets the attribute data-mygo-window-inactive of <html> while it is
// not. Pages start active; a page that loads in an inactive window hears
// it as its DOM is ready.
const WindowActiveEvent = "mygo:window-active"

// PreferencesEvent tells a page the accent color and the accessibility
// settings of the desktop, as mygo.ThemePreferences encodes them. The
// bridge keeps the latest for mygo-runtime's preferences(), the accent in
// the --mygo-accent CSS variable and the text scale in --mygo-text-scale.
const PreferencesEvent = "mygo:preferences"

// PreferencesScript delivers PreferencesEvent with the JSON prefs at
// document start, after the bridge has registered its handler.
func PreferencesScript(prefs []byte) string {
	return `window.__mygo&&window.__mygo.receive({"t":"event","n":"` + PreferencesEvent + `","p":` + string(prefs) + `});`
}
