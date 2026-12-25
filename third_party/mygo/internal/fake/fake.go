// Package fake is an in-memory platform.Backend for testing the public API
// without a GUI. Its event loop runs on the goroutine that calls Run, which
// is treated as the main thread.
package fake

import (
	"bytes"
	"cmp"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

// ErrNoReply makes Window.CallAsyncFunction never call back, like a
// promise that never settles.
var ErrNoReply = errors.New("fake: no reply")

// Backend is a fake platform backend.
type Backend struct {
	h      platform.AppHandler
	mainID atomic.Uint64 // set by Init, read from any goroutine
	signal   chan struct{}
	wake     chan struct{}
	quit     chan struct{}
	frameReq chan struct{}
	// FrameRate, when positive, makes Run draw frames for open surfaces
	// that called RequestFrame, paced to at most FrameRate frames per
	// second and idle when no surface asked for one.
	FrameRate float64
	// IgnoresQuit makes Quit leave the event loop running, as AppKit's
	// has been seen to; Quits counts the calls.
	IgnoresQuit bool
	Quits       int

	mu             sync.Mutex
	noSession      bool // SetNoSessionState
	windows        []*Window
	trayIDs        []string
	trayMonospaced int
	trays          []*tray
	// trayOrder is every icon ever made, in order, which TrayStates,
	// ClickTray and RightClickTray count in: Destroy takes an icon out of
	// trays, not out of here.
	trayOrder []*tray
	// TrayImageError injects a failure to give an icon its image, as a
	// system out of room for it.
	TrayImageError   error
	trayDark         bool
	appMenu          *platform.Menu
	popups           []Popup
	updates          []*platform.MenuItem
	hotkeys          map[int]string
	hotkeyNames      map[int]string
	hotkeyIDs        map[int]string
	clipboard        transfer.Data
	clipboardRelease func()
	// ClipboardConcealed is whether the last write marked its content
	// confidential.
	ClipboardConcealed bool
	// ClipboardError injects a failed write while preserving existing ownership.
	ClipboardError error
	// ClipboardDuringFlush simulates a toolkit pumping a nested event loop
	// after releasing providers but before its storage operation returns.
	ClipboardDuringFlush func()
	// ClipboardWatchError injects a failure to start observing changes.
	ClipboardWatchError error
	// ClipboardWatchStarts and ClipboardWatchStops count native watches.
	ClipboardWatchStarts, ClipboardWatchStops int
	clipboardChanged                          func()
	theme                                     string
	prefs                                     platform.Preferences
	prefsReads                                int
	// languages and region are the user's (SetSystemLanguages,
	// SetSystemRegion); en-US without them.
	languages []string
	region    *platform.Region
	// KeepsLocale makes the backend keep the app's language, as macOS
	// does, in SavedLocale; without it the core keeps it in a file.
	KeepsLocale bool
	savedLocale string
	// UILanguages are the languages SetLanguages told last, and
	// UIRightToLeft its direction.
	UILanguages   []string
	UIRightToLeft bool
	// Watching reports whether power events were asked for, Awake counts the
	// KeepAwake calls not released yet, and Running the KeepRunning calls.
	Watching bool
	Awake    int
	Running  int
	// Playing is what NowPlaying.Set showed last, nil once removed, and
	// NowPlayingSets counts the calls.
	Playing        *platform.NowPlayingInfo
	NowPlayingSets int
	// Online and Metered are what Network.Status answers with, and
	// WatchingNetwork whether Network.Watch was called.
	Online, Metered bool
	WatchingNetwork bool
	// FileWatches are the file watches made, FileWatchError what making
	// one fails with, FileWatchSubtree whether they take Subtree targets
	// and FileWatchNoFiles whether they refuse files.
	FileWatches      []*FileWatch
	FileWatchError   error
	FileWatchSubtree bool
	FileWatchNoFiles bool
	// FileWatchAddHook is the AddHook of the file watches made.
	FileWatchAddHook func(platform.FileWatchTarget) error
	// ReplaceFileHook, when set, replaces files in place of ReplaceFile,
	// as a system that fails halfway would.
	ReplaceFileHook func(target, replacement string) error
	// URLSchemes are the registered URL schemes, by scheme: "id name".
	URLSchemes map[string]string
	// LoginItem is the command that starts the app at login: "id name arg".
	LoginItem string
	// DockMenu is the menu of the Dock icon.
	DockMenu *platform.Menu
	// Active is what App.IsActive answers; SetActive changes it.
	Active bool
	// FramesOnShow makes a window draw the frame its content asked for as
	// it shows, as AppKit may display a window it orders in. Main thread
	// only.
	FramesOnShow bool
	// ForegroundAllowed counts AllowForeground calls.
	ForegroundAllowed int
	// ActivationToken is the token of WithActivationToken while its
	// function runs.
	ActivationToken string
	// Cleared counts ClearBrowsingData calls for the default store.
	Cleared int
	// cookies holds the cookies of the default store's pages, by name,
	// domain and path.
	cookies map[platform.CookieKey]platform.Cookie
	// DataStores are the stores NewDataStore made, in order.
	DataStores []*DataStore
	// contentLists are the content rule lists compiled, by identifier;
	// ContentRuleCompiles counts the compiles.
	contentLists        map[string]*ContentRuleList
	ContentRuleCompiles int
	// CookiesCleared counts ClearCookies calls.
	CookiesCleared int
	// RecentDocuments are the paths AddRecentDocument recorded, in order,
	// without the ones ClearRecentDocuments removed.
	RecentDocuments []string
	// RecentCleared counts ClearRecentDocuments calls.
	RecentCleared int
	// JumpList is the list of the last SetJumpList call, JumpListCommits
	// the number of calls.
	JumpList        platform.JumpList
	JumpListCommits int
	// Dialog results returned by the next dialog.
	OpenResult    []string
	SaveResult    string
	MessageResult platform.MessageBoxResult
	// OnOpenDialog, OnSaveDialog and OnMessageBox, when set, answer the
	// dialogs instead of the results above. They run on the main thread.
	OnOpenDialog func(opts *platform.OpenDialogOptions) []string
	OnSaveDialog func(opts *platform.SaveDialogOptions) string
	OnMessageBox func(opts *platform.MessageBoxOptions) platform.MessageBoxResult
	// DialogParent is the window the dialog is attached to, nil for none,
	// while OnOpenDialog, OnSaveDialog or OnMessageBox runs. Main
	// thread only.
	DialogParent platform.Window
	// NotificationSenders is what NotificationSendersSupported reports.
	NotificationSenders bool
	// NotificationError, when set, is what showing a notification fails
	// with.
	NotificationError error
	// OnNotification, when set, handles delivery on the main thread, allowing
	// tests to model an authorization answer that arrives asynchronously.
	OnNotification func(*platform.Notification, func(error))
	// NoWebView makes WebViewAvailable report no system webview, as a
	// machine without one does.
	NoWebView bool
	// StyleSheet is the sheet SetStyleSheet loaded last, as GTK styles the
	// widgets it draws with it. StyleSheetError, when set, is what loading
	// one fails with, as a sheet that does not parse, which keeps the one
	// before. Main thread only.
	StyleSheet      string
	StyleSheetError error
	// StartButtons and EndButtons are the desktop's window buttons that
	// WindowButtons reports, as Linux's button layout gives them.
	StartButtons, EndButtons []string
	// notifications are the notifications shown and not yet removed, in
	// the order they were shown, the last one with an ID replacing the
	// one before.
	notifications []*platform.Notification
	// badge is the text SetBadge showed last.
	badge string
	// secretError, when set, is what every Secrets call fails with.
	secretError error
	// secrets holds the stored secrets by service and account.
	secrets map[[2]string]storedSecret
	// secretPrompt answers the prompts of secrets stored with a presence
	// (OnSecretPrompt).
	secretPrompt func(service, account, prompt string) error
}

// storedSecret is a secret and how it was stored.
type storedSecret struct {
	value   []byte
	options platform.SecretOptions
}

// New creates a fake backend.
func New() *Backend {
	return &Backend{
		signal:   make(chan struct{}, 1),
		wake:     make(chan struct{}, 1),
		quit:     make(chan struct{}),
		frameReq: make(chan struct{}, 1),
		hotkeys:  map[int]string{},
	}
}

func goroutineID() uint64 {
	var buf [64]byte
	n := runtime.Stack(buf[:], false)
	b := bytes.TrimPrefix(buf[:n], []byte("goroutine "))
	b = b[:bytes.IndexByte(b, ' ')]
	id, _ := strconv.ParseUint(string(b), 10, 64)
	return id
}

func (b *Backend) Name() string { return "fake" }

func (b *Backend) Init(h platform.AppHandler, _ platform.AppOptions) error {
	b.h = h
	b.mainID.Store(goroutineID())
	return nil
}

func (b *Backend) Run() error {
	var interval time.Duration
	if b.FrameRate > 0 {
		interval = time.Duration(float64(time.Second) / b.FrameRate)
	}
	var (
		timer     *time.Timer
		timerC    <-chan time.Time
		lastFrame time.Time
	)
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	scheduleFrame := func() {
		if interval <= 0 || timer != nil {
			return
		}
		var wait time.Duration
		if !lastFrame.IsZero() {
			if rem := interval - time.Since(lastFrame); rem > 0 {
				wait = rem
			}
		}
		timer = time.NewTimer(wait)
		timerC = timer.C
	}
	drawFrames := func() {
		timer = nil
		timerC = nil
		// Drain frameReq before ticking; any request made during a frame
		// is caught by tickFrames returning true and arms the next tick.
		select {
		case <-b.frameReq:
		default:
		}
		lastFrame = time.Now()
		if b.tickFrames() {
			scheduleFrame()
		}
	}

	b.h.Ready()
	for {
		// Check quit first so continuous frames or signals cannot starve it.
		if b.isQuit() {
			return nil
		}
		select {
		case <-b.quit:
			return nil
		case <-b.signal:
			b.h.Dispatch()
		case <-b.wake:
		case <-b.frameReq:
			if interval > 0 {
				scheduleFrame()
			}
		case <-timerC:
			drawFrames()
		}
	}
}

func (b *Backend) isQuit() bool {
	select {
	case <-b.quit:
		return true
	default:
		return false
	}
}

func (b *Backend) requestFrame() {
	if b.frameReq == nil {
		return
	}
	select {
	case b.frameReq <- struct{}{}:
	default:
	}
}

// tickFrames draws one frame for each open window whose surface asked for
// one, and reports whether any open surface still has a frame requested.
func (b *Backend) tickFrames() bool {
	for _, w := range b.Windows() {
		if b.isQuit() {
			return false
		}
		if w.IsClosed() || w.surface == nil {
			continue
		}
		w.surface.Frame()
	}
	if b.isQuit() {
		return false
	}
	for _, w := range b.Windows() {
		if !w.IsClosed() && w.surface != nil && w.surface.FrameRequested() {
			return true
		}
	}
	return false
}

func (b *Backend) Quit() {
	b.Quits++
	if b.IgnoresQuit {
		return
	}
	select {
	case <-b.quit:
	default:
		close(b.quit)
	}
}

// ClaimMainThread makes the calling goroutine the main thread before Init
// does, as a real backend knows its main thread from the start: until
// then every goroutine passes for it, and a call made off it before Run
// can't be told from one made on it.
func (b *Backend) ClaimMainThread() { b.mainID.Store(goroutineID()) }

func (b *Backend) IsMainThread() bool {
	id := b.mainID.Load()
	return id == 0 || goroutineID() == id
}

func (b *Backend) Signal() {
	select {
	case b.signal <- struct{}{}:
	default:
	}
}

func (b *Backend) Step() {
	select {
	case <-b.signal:
		b.h.Dispatch()
	case <-b.wake:
	case <-time.After(50 * time.Millisecond):
	}
}

func (b *Backend) Wake() {
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

// QuitRequested simulates Cmd+Q and reports whether the app agreed.
func (b *Backend) QuitRequested() bool {
	if b.h.QuitRequested() {
		b.Quit()
		return true
	}
	return false
}

// EndSession simulates the OS ending the session (WM_ENDSESSION,
// applicationWillTerminate:): the app is told it terminates, and its event
// loop does not stop first.
func (b *Backend) EndSession() { b.h.Terminating() }

// SetNoSessionState makes the pages keep no session state, as
// WebView2's: SessionState returns nil and RestoreSessionState fails.
func (b *Backend) SetNoSessionState(v bool) { b.mu.Lock(); b.noSession = v; b.mu.Unlock() }

func (b *Backend) noSessionState() bool { b.mu.Lock(); defer b.mu.Unlock(); return b.noSession }

// Windows returns the windows created so far.
func (b *Backend) Windows() []*Window {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]*Window(nil), b.windows...)
}

func (b *Backend) NewWindow(o *platform.WindowOptions, h platform.WindowHandler) (platform.Window, error) {
	w := &Window{b: b, H: h, Opts: o, title: o.Title, zoom: o.Zoom, bounds: platform.Rect{X: o.X, Y: o.Y, Width: o.Width, Height: o.Height}, maximized: o.Maximized, full: o.FullScreen, opacity: o.Opacity, alwaysOnTop: o.AlwaysOnTop}
	if o.Surface {
		w.surface = &Surface{w: w, Scale: 1}
	}
	if !o.Frameless && (o.TitleBarStyle == "hidden" || o.TitleBarStyle == "hiddenInset") && !o.HideWindowButtons {
		// Three buttons 46 wide at the top right, as on Windows.
		h := cmp.Or(o.TitleBarHeight, 32)
		w.TitleBarRoom = platform.TitleBar{Height: h, Right: 138, Bottom: h}
	}
	if o.Flyout != nil {
		w.place(*o.Flyout, platform.Size{Width: o.Width, Height: o.Height})
	}
	b.mu.Lock()
	b.windows = append(b.windows, w)
	b.mu.Unlock()
	return w, nil
}

// PlaceFlyout places a flyout as the real backends do, against the
// parent's content area and the fake display's work area.
func (w *Window) PlaceFlyout(f platform.Flyout, size platform.Size) {
	if w.Opts.Flyout == nil {
		return
	}
	w.place(f, size)
	w.H.Moved()
}

func (w *Window) place(f platform.Flyout, size platform.Size) {
	anchor := f.Anchor
	if f.Tray != nil {
		anchor = f.Tray.Bounds()
	} else if p, ok := w.Opts.Parent.(*Window); ok {
		c := p.ContentBounds()
		anchor.X += c.X
		anchor.Y += c.Y
	}
	r, _, _ := f.Place(anchor, size, platform.WorkAreaFor(anchor, screen{}.Displays()))
	w.mu.Lock()
	w.Flyout, w.bounds = f, r
	w.mu.Unlock()
}

// AppMenu returns the last application menu.
func (b *Backend) AppMenu() *platform.Menu {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.appMenu
}

// MenuUpdates returns the items passed to UpdateMenuItem.
func (b *Backend) MenuUpdates() []*platform.MenuItem {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]*platform.MenuItem(nil), b.updates...)
}

// ClickMenuItem simulates choosing a menu item.
func (b *Backend) ClickMenuItem(id int) { b.h.MenuItemClicked(id) }

// ClickMenuItem simulates choosing an item of this window's menu.
func (w *Window) ClickMenuItem(id int) { w.H.MenuItemClicked(id) }

func (b *Backend) SetApplicationMenu(m *platform.Menu) {
	b.mu.Lock()
	b.appMenu = m
	b.mu.Unlock()
}

// PopupMenu notes the context menu shown, which WindowPopups returns.
func (b *Backend) PopupMenu(m *platform.Menu, w platform.Window, pos *platform.Point) {
	b.mu.Lock()
	b.popups = append(b.popups, Popup{Menu: m, Window: w, Pos: pos})
	b.mu.Unlock()
}

// Popup is a context menu shown over Window (nil for none) at Pos.
type Popup struct {
	Menu   *platform.Menu
	Window platform.Window
	Pos    *platform.Point
}

// WindowPopups returns the context menus shown over w, in order. The
// backend outlives tests, so each reads the menus of its own windows.
func (b *Backend) WindowPopups(w platform.Window) []Popup {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []Popup
	for _, p := range b.popups {
		if p.Window == w {
			out = append(out, p)
		}
	}
	return out
}

func (b *Backend) UpdateMenuItem(it *platform.MenuItem) {
	b.mu.Lock()
	b.updates = append(b.updates, it)
	b.mu.Unlock()
}

func (b *Backend) App() platform.AppController { return app{b} }
func (b *Backend) Dialogs() platform.Dialogs   { return dialogs{b} }
func (b *Backend) Clipboard() platform.Clipboard {
	return clipboard{b}
}
func (b *Backend) Shell() platform.Shell           { return shell{} }
func (b *Backend) Screen() platform.Screen         { return screen{} }
func (b *Backend) Theme() platform.Theme           { return theme{b} }
func (b *Backend) Power() platform.Power           { return power{b} }
func (b *Backend) Network() platform.Network       { return network{b} }
func (b *Backend) NowPlaying() platform.NowPlaying { return nowPlaying{b} }
func (b *Backend) Secrets() platform.Secrets       { return secrets{b} }

// Apps are the applications Applications lists, which tests set.
var Apps []platform.Application

func (b *Backend) Applications() ([]platform.Application, error) {
	return append([]platform.Application(nil), Apps...), nil
}

func (b *Backend) NewTray(_ string, h platform.TrayHandler) (platform.Tray, error) {
	t := &tray{b: b, h: h, visible: true}
	b.mu.Lock()
	b.trays = append(b.trays, t)
	b.trayOrder = append(b.trayOrder, t)
	b.mu.Unlock()
	return t, nil
}

// SetTrayDark turns the menu bar the icons show on dark or light, as the
// system's appearance or the wallpaper does, and tells the icons.
func (b *Backend) SetTrayDark(dark bool) {
	b.mu.Lock()
	changed := b.trayDark != dark
	b.trayDark = dark
	trays := append([]*tray(nil), b.trays...)
	b.mu.Unlock()
	if changed {
		for _, t := range trays {
			t.h.AppearanceChanged()
		}
	}
}

// TrayIDs returns the IDs the tray icons were given, in order.
func (b *Backend) TrayIDs() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.trayIDs...)
}

// MonospacedTrayTitles returns how many tray icons were asked to draw
// their title in the monospaced font.
func (b *Backend) MonospacedTrayTitles() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.trayMonospaced
}

func (b *Backend) RegisterHotkey(id int, acc string, o platform.HotkeyOptions) error {
	b.mu.Lock()
	b.hotkeys[id] = acc
	if b.hotkeyNames == nil {
		b.hotkeyNames = map[int]string{}
	}
	b.hotkeyNames[id] = o.Description
	if b.hotkeyIDs == nil {
		b.hotkeyIDs = map[int]string{}
	}
	b.hotkeyIDs[id] = o.Name
	b.mu.Unlock()
	return nil
}

func (b *Backend) UnregisterHotkey(id int) {
	b.mu.Lock()
	delete(b.hotkeys, id)
	delete(b.hotkeyNames, id)
	b.mu.Unlock()
}

// hotkey returns the id of a registered global shortcut, -1 without one.
func (b *Backend) hotkey(acc string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, a := range b.hotkeys {
		if a == acc {
			return id
		}
	}
	return -1
}

// HotkeyDescription returns what a global shortcut was said to do.
func (b *Backend) HotkeyDescription(acc string) string {
	id := b.hotkey(acc)
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.hotkeyNames[id]
}

// HotkeyID returns the id a global shortcut was given
// (GlobalShortcutOptions.ID), "" for none.
func (b *Backend) HotkeyID(acc string) string {
	id := b.hotkey(acc)
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.hotkeyIDs[id]
}

// BindHotkey simulates a desktop that binds global shortcuts for apps
// telling the keys it has for one, "" for none.
func (b *Backend) BindHotkey(acc, keys string) {
	if id := b.hotkey(acc); id >= 0 {
		b.h.HotkeyBound(id, keys)
	}
}

// PressHotkey simulates a global shortcut.
func (b *Backend) PressHotkey(acc string) {
	if hid := b.hotkey(acc); hid >= 0 {
		b.h.HotkeyPressed(hid)
	}
}

// Notifications are recorded rather than shown, so that a test can see
// what the app asked for and report a click as a platform does.
func (b *Backend) NotificationsSupported() bool       { return true }
func (b *Backend) NotificationSendersSupported() bool { return b.NotificationSenders }

// WebViewAvailable reports whether the fake system webview is there:
// windows showing web pages work, unless NoWebView says otherwise.
func (b *Backend) WebViewAvailable() bool { return !b.NoWebView }

func (b *Backend) ShowNotification(n *platform.Notification, done func(error)) {
	if b.OnNotification != nil {
		b.OnNotification(n, done)
		return
	}
	b.mu.Lock()
	if err := b.NotificationError; err != nil {
		b.mu.Unlock()
		done(err)
		return
	}
	// A copy, as a real backend keeps its own.
	c := *n
	c.Actions = slices.Clone(n.Actions)
	b.notifications = append(b.removeNotification(n.ID), &c)
	b.mu.Unlock()
	done(nil)
}

func (b *Backend) RemoveNotification(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.notifications = b.removeNotification(id)
}

// removeNotification returns the notifications without the one with id.
// b.mu is held.
func (b *Backend) removeNotification(id string) []*platform.Notification {
	return slices.DeleteFunc(b.notifications, func(n *platform.Notification) bool { return n.ID == id })
}

func (b *Backend) RemoveAllNotifications() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.notifications = nil
}

// Delivered adds a notification the platform still shows from an earlier
// run of the app, which the app did not show in this one.
func (b *Backend) Delivered(n *platform.Notification) {
	b.ShowNotification(n, func(error) {})
}

// Notifications returns the notifications shown and not yet removed, in
// the order they were shown.
func (b *Backend) Notifications() []*platform.Notification {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.notifications)
}

// Notification returns the notification with an id, or nil.
func (b *Backend) Notification(id string) *platform.Notification {
	b.mu.Lock()
	defer b.mu.Unlock()
	if i := slices.IndexFunc(b.notifications, func(n *platform.Notification) bool { return n.ID == id }); i >= 0 {
		return b.notifications[i]
	}
	return nil
}

// ClickNotification reports a click on a notification, as the platform
// does. It runs on the main thread, like the backends report it.
func (b *Backend) ClickNotification(id string) { b.h.NotificationClicked(id) }

// ClickNotificationAction reports the user's tap of an action of a
// notification, as the platform does: the notification is gone first. It
// runs on the main thread, like the backends report it.
func (b *Backend) ClickNotificationAction(id, action string) {
	b.RemoveNotification(id)
	b.h.NotificationAction(id, action)
}

// Window is a fake native window. Scripts evaluated in it are recorded.
type Window struct {
	b    *Backend
	H    platform.WindowHandler
	Opts *platform.WindowOptions
	// Flyout is how a flyout was placed last.
	Flyout platform.Flyout

	mu        sync.Mutex
	active    bool // SetActiveAppearance
	scripts   []string
	menu      *platform.Menu
	title     string
	url       string
	bounds    platform.Rect
	visible   bool
	focused   bool
	radius    float64 // SetCornerRadius
	opacity   float64 // WindowOptions.Opacity, then SetOpacity
	minimized bool
	maximized bool
	full      bool
	// alwaysOnTop is what SetAlwaysOnTop set last, and centers counts the
	// calls of Center.
	alwaysOnTop bool
	centers     int
	zoom        float64
	closed      bool
	devtools    bool
	pid         int                   // SetProcessID
	gpuPID      int                   // SetGPUProcessID
	audible     bool                  // SetAudible
	muted       bool                  // SetAudioMuted
	memory      platform.MemoryTarget // SetMemoryTarget
	suspended   bool                  // Suspend, until Resume or Show
	// capture is the page's capture of each kind (SetCapture).
	capture [platform.CaptureDisplay + 1]platform.CaptureState
	pip     bool // TogglePictureInPicture
	// ignoreMouse is what SetIgnoreMouseEvents was given last.
	ignoreMouse bool
	// contentProtection is what SetContentProtection was given last.
	contentProtection bool
	// Restored is the last state RestoreSessionState put back.
	Restored []byte
	// Dropped is what DroppedFiles returns, once.
	Dropped []string
	// PDF holds the options of the last PrintToPDF.
	PDF platform.PDFOptions
	// HTML holds the documents LoadHTML loaded, in order.
	HTML []string
	// UserScriptUpdates counts the calls of SetUserScripts.
	UserScriptUpdates int
	// contentRules are the lists SetContentRules set, whose calls
	// ContentRuleUpdates counts.
	contentRules       []*ContentRuleList
	ContentRuleUpdates int
	// What the window extras were last set to.
	Background      platform.Color
	Progress        string
	ProgressValue   float64
	Flashing        bool
	AspectRatio     float64
	SkipsTaskbar    bool
	OnAllWorkspaces bool
	AutoHidesMenu   bool
	Icon            []byte
	// RepresentedFile and DocumentEdited are what SetRepresentedFile and
	// SetDocumentEdited set.
	RepresentedFile string
	DocumentEdited  bool
	// TitleBarRoom is what TitleBar returns: set for windows with a hidden
	// title bar, and changed by tests before they call H.TitleBarChanged.
	TitleBarRoom platform.TitleBar
	// MaximizeButton is where the content last said it shows the maximize
	// button.
	MaximizeButton platform.RectF
	// InputRegion is what SetInputRegion set last: nil for all of the
	// window.
	InputRegion []platform.Rect
	// ThumbBar is what SetThumbBar set last.
	ThumbBar []platform.ThumbButton
	// fileChooserIntercept is what SetFileChooserIntercept set last, and
	// fileChooserIntercepts records each value passed to it.
	// OnFileChooserIntercept, when set, handles SetFileChooserIntercept on
	// the main thread so tests can model asynchronous CDP acknowledgements.
	fileChooserIntercept   bool
	fileChooserIntercepts  []bool
	OnFileChooserIntercept func(enabled bool, done func())
	// DownloadControls records the ControlDownload calls, as
	// "pause <url> <path>", "resume …", "cancel …" and "watch …".
	DownloadControls []string
	// AsyncFunction answers CallAsyncFunction.
	AsyncFunction func(body string) (string, error)
	// AsyncCallback, when set, receives CallAsyncFunction calls to answer
	// through reply whenever it wants, on the main thread.
	AsyncCallback func(body string, reply func(string, error))
	// CaptureCallback, when set, receives CapturePage calls to answer
	// through reply whenever it wants, on the main thread.
	CaptureCallback func(reply func([]byte, error))
	// OnEval, when set, receives the scripts passed to Eval instead of
	// recording them.
	OnEval func(js string)
	// Shares are the share sheets shown, with the anchor each pointed at;
	// ShareError, when set, is what showing one fails with.
	Shares     []Share
	ShareError error

	surface *Surface
}

// Share is a share sheet a window showed.
type Share struct {
	Items  platform.ShareItems
	Anchor platform.Rect
}

// Surface returns the window's surface, nil unless it was created with
// WindowOptions.Surface.
func (w *Window) Surface() platform.Surface {
	if w.surface == nil {
		return nil
	}
	return w.surface
}

// FakeSurface returns the window's surface, for tests.
func (w *Window) FakeSurface() *Surface { return w.surface }

// Scripts returns the scripts passed to Eval.
func (w *Window) Scripts() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.scripts...)
}

// ClearScripts forgets the scripts passed to Eval so far.
func (w *Window) ClearScripts() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.scripts = nil
}

// Menu returns the menu SetMenu set last.
func (w *Window) Menu() *platform.Menu {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.menu
}

func (w *Window) SetProgressBar(state string, value float64) {
	w.mu.Lock()
	w.Progress, w.ProgressValue = state, value
	w.mu.Unlock()
}
func (w *Window) FlashFrame(v bool)                { w.mu.Lock(); w.Flashing = v; w.mu.Unlock() }
func (w *Window) SetAspectRatio(v float64)         { w.mu.Lock(); w.AspectRatio = v; w.mu.Unlock() }
func (w *Window) SetSkipTaskbar(v bool)            { w.mu.Lock(); w.SkipsTaskbar = v; w.mu.Unlock() }
func (w *Window) SetVisibleOnAllWorkspaces(v bool) { w.mu.Lock(); w.OnAllWorkspaces = v; w.mu.Unlock() }
func (w *Window) SetAutoHideMenu(v bool)           { w.mu.Lock(); w.AutoHidesMenu = v; w.mu.Unlock() }
func (w *Window) SetRepresentedFile(p string)      { w.mu.Lock(); w.RepresentedFile = p; w.mu.Unlock() }
func (w *Window) SetDocumentEdited(v bool)         { w.mu.Lock(); w.DocumentEdited = v; w.mu.Unlock() }

// Document returns what SetRepresentedFile and SetDocumentEdited set.
func (w *Window) Document() (path string, edited bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.RepresentedFile, w.DocumentEdited
}
func (w *Window) SetIcon(png []byte) error {
	if png != nil && !bytes.HasPrefix(png, []byte("\x89PNG")) {
		return errors.New("fake: not a PNG image")
	}
	w.mu.Lock()
	w.Icon = png
	w.mu.Unlock()
	return nil
}

// Share records the share sheet, as a platform with one shows it.
func (w *Window) Share(items *platform.ShareItems, anchor platform.Rect, done func(error)) {
	w.mu.Lock()
	err := w.ShareError
	if err == nil {
		c := *items
		c.Files = slices.Clone(items.Files)
		w.Shares = append(w.Shares, Share{c, anchor})
	}
	w.mu.Unlock()
	done(err)
}

func (w *Window) PrintToPDF(o platform.PDFOptions, cb func([]byte, error)) {
	w.mu.Lock()
	w.PDF = o
	w.mu.Unlock()
	cb([]byte("%PDF-1.4 fake"), nil)
}

func (w *Window) DroppedFiles() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	paths := w.Dropped
	w.Dropped = nil
	return paths
}

// IsClosed reports whether Close was called.
func (w *Window) IsClosed() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.closed
}

func (w *Window) TitleBar() platform.TitleBar {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.TitleBarRoom
}

func (w *Window) Handle() uintptr        { return 1 }
func (w *Window) WebViewHandle() uintptr { return 2 }
func (w *Window) SetTitle(t string)      { w.mu.Lock(); w.title = t; w.mu.Unlock() }
func (w *Window) Title() string          { w.mu.Lock(); defer w.mu.Unlock(); return w.title }
func (w *Window) SetBackgroundColor(c platform.Color) {
	w.mu.Lock()
	w.Background = c
	w.mu.Unlock()
}

func (w *Window) SetBounds(r platform.Rect) {
	w.mu.Lock()
	w.bounds = r
	w.mu.Unlock()
	w.H.Resized()
}
func (w *Window) Bounds() platform.Rect            { w.mu.Lock(); defer w.mu.Unlock(); return w.bounds }
func (w *Window) SetContentBounds(r platform.Rect) { w.SetBounds(r) }
func (w *Window) ContentBounds() platform.Rect     { return w.Bounds() }
func (w *Window) SetMinimumSize(platform.Size)     {}
func (w *Window) SetMaximumSize(platform.Size)     {}
func (w *Window) SetResizable(bool)                {}
func (w *Window) IsResizable() bool                { return w.Opts.Resizable }
func (w *Window) SetMovable(bool)                  {}
func (w *Window) IsMovable() bool                  { return w.Opts.Movable }
func (w *Window) SetMinimizable(bool)              {}
func (w *Window) IsMinimizable() bool              { return w.Opts.Minimizable }
func (w *Window) SetMaximizable(bool)              {}
func (w *Window) IsMaximizable() bool              { return w.Opts.Maximizable }
func (w *Window) SetClosable(bool)                 {}
func (w *Window) IsClosable() bool                 { return w.Opts.Closable }
func (w *Window) SetAlwaysOnTop(v bool)            { w.mu.Lock(); w.alwaysOnTop = v; w.mu.Unlock() }
func (w *Window) IsAlwaysOnTop() bool              { w.mu.Lock(); defer w.mu.Unlock(); return w.alwaysOnTop }
func (w *Window) focusable() bool {
	if w.Opts == nil {
		return true
	}
	if w.Opts.Flyout != nil {
		return w.Opts.Flyout.Focusable
	}
	return w.Opts.Focusable
}
func (w *Window) Show() {
	w.mu.Lock()
	w.visible = true
	w.suspended = false // a page wakes as it shows
	w.focused = w.focused || w.focusable()
	w.mu.Unlock()
	w.framesOnShow()
}
func (w *Window) ShowInactive() {
	w.mu.Lock()
	w.visible, w.suspended = true, false
	w.mu.Unlock()
	w.framesOnShow()
}

// framesOnShow draws the frame the content asked for with FramesOnShow.
func (w *Window) framesOnShow() {
	if w.b.FramesOnShow && w.surface != nil {
		w.surface.Frame()
	}
}

func (w *Window) Hide()           { w.mu.Lock(); w.visible = false; w.mu.Unlock() }
func (w *Window) IsVisible() bool { w.mu.Lock(); defer w.mu.Unlock(); return w.visible }
func (w *Window) Focus() {
	if !w.focusable() {
		return
	}
	w.mu.Lock()
	w.focused = true
	w.mu.Unlock()
	w.H.Focused()
}
func (w *Window) Blur() {
	w.mu.Lock()
	w.focused = false
	w.mu.Unlock()
	w.H.Blurred()
}
func (w *Window) IsFocused() bool {
	if !w.focusable() {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.focused
}

// CornerRadius is the frameless window's WindowOptions.CornerRadius, as
// macOS rounds it, or SetCornerRadius's.
func (w *Window) CornerRadius() float64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.radius != 0 {
		return w.radius
	}
	if w.Opts != nil && w.Opts.Frameless {
		return float64(w.Opts.CornerRadius)
	}
	return 0
}

// SetCornerRadius makes CornerRadius r, as a system that rounds the window.
func (w *Window) SetCornerRadius(r float64) { w.mu.Lock(); w.radius = r; w.mu.Unlock() }

func (w *Window) Minimize()            { w.mu.Lock(); w.minimized = true; w.mu.Unlock(); w.H.Minimized() }
func (w *Window) IsMinimized() bool    { w.mu.Lock(); defer w.mu.Unlock(); return w.minimized }
func (w *Window) Maximize()            { w.mu.Lock(); w.maximized = true; w.mu.Unlock(); w.H.Maximized() }
func (w *Window) Unmaximize()          { w.mu.Lock(); w.maximized = false; w.mu.Unlock(); w.H.Unmaximized() }
func (w *Window) IsMaximized() bool    { w.mu.Lock(); defer w.mu.Unlock(); return w.maximized }
func (w *Window) Restore()             { w.mu.Lock(); w.minimized = false; w.mu.Unlock(); w.H.Restored() }
func (w *Window) SetFullScreen(v bool) { w.mu.Lock(); w.full = v; w.mu.Unlock() }
func (w *Window) IsFullScreen() bool   { w.mu.Lock(); defer w.mu.Unlock(); return w.full }
func (w *Window) Center()              { w.mu.Lock(); w.centers++; w.mu.Unlock() }

// Centers returns how many times Center was called.
func (w *Window) Centers() int                    { w.mu.Lock(); defer w.mu.Unlock(); return w.centers }
func (w *Window) SetOpacity(v float64)            { w.mu.Lock(); w.opacity = v; w.mu.Unlock() }
func (w *Window) Opacity() float64                { w.mu.Lock(); defer w.mu.Unlock(); return w.opacity }
func (w *Window) SetHasShadow(bool)               {}
func (w *Window) HasShadow() bool                 { return true }
func (w *Window) SetIgnoreMouseEvents(v bool)     { w.mu.Lock(); w.ignoreMouse = v; w.mu.Unlock() }
func (w *Window) IgnoresMouseEvents() bool        { w.mu.Lock(); defer w.mu.Unlock(); return w.ignoreMouse }
func (w *Window) SetContentProtection(v bool)     { w.mu.Lock(); w.contentProtection = v; w.mu.Unlock() }
func (w *Window) ContentProtected() bool          { w.mu.Lock(); defer w.mu.Unlock(); return w.contentProtection }
func (w *Window) SetVibrancy(string)              {}
func (w *Window) SetVibrancyTint(*platform.Color) {}
func (w *Window) SetActiveAppearance(v bool)      { w.mu.Lock(); w.active = v; w.mu.Unlock() }

func (w *Window) SetWindowButtonsTheme(string) {}

func (w *Window) SetInputRegion(r []platform.Rect) { w.mu.Lock(); w.InputRegion = r; w.mu.Unlock() }

func (w *Window) SetThumbBar(buttons []platform.ThumbButton) error {
	w.mu.Lock()
	w.ThumbBar = append([]platform.ThumbButton(nil), buttons...)
	w.mu.Unlock()
	return nil
}

func (w *Window) SetFileChooserIntercept(enabled bool, done func()) {
	w.mu.Lock()
	w.fileChooserIntercept = enabled
	w.fileChooserIntercepts = append(w.fileChooserIntercepts, enabled)
	hook := w.OnFileChooserIntercept
	w.mu.Unlock()
	if hook != nil {
		hook(enabled, done)
		return
	}
	if done != nil {
		done()
	}
}

// FileChooserIntercept reports what SetFileChooserIntercept set last.
func (w *Window) FileChooserIntercept() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.fileChooserIntercept
}

// FileChooserIntercepts returns the sequence of values passed to
// SetFileChooserIntercept.
func (w *Window) FileChooserIntercepts() []bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.fileChooserIntercepts)
}

// ActiveAppearance reports what SetActiveAppearance set last.
func (w *Window) ActiveAppearance() bool   { w.mu.Lock(); defer w.mu.Unlock(); return w.active }
func (w *Window) SetMenu(m *platform.Menu) { w.mu.Lock(); w.menu = m; w.mu.Unlock() }
func (w *Window) StartDrag()               {}
func (w *Window) TitleBarDoubleClicked()   {}
func (w *Window) LoadURL(url string)       { w.mu.Lock(); w.url = url; w.mu.Unlock() }
func (w *Window) LoadHTML(html, _ string)  { w.addHTML(html) }
func (w *Window) LoadFile(path, _ string)  { w.mu.Lock(); w.url = "file://" + path; w.mu.Unlock() }
func (w *Window) Reload(bool)              {}
func (w *Window) StopLoading()             {}
func (w *Window) GoBack()                  {}
func (w *Window) GoForward()               {}
func (w *Window) CanGoBack() bool          { return false }
func (w *Window) CanGoForward() bool       { return false }
func (w *Window) URL() string              { w.mu.Lock(); defer w.mu.Unlock(); return w.url }
func (w *Window) IsLoading() bool          { return false }
func (w *Window) SetZoom(f float64)        { w.mu.Lock(); w.zoom = f; w.mu.Unlock() }
func (w *Window) Zoom() float64            { w.mu.Lock(); defer w.mu.Unlock(); return w.zoom }
func (w *Window) SetUserAgent(string)      {}
func (w *Window) UserAgent() string        { return "fake" }
func (w *Window) ProcessID() int           { w.mu.Lock(); defer w.mu.Unlock(); return w.pid }
func (w *Window) GPUProcessID() int        { w.mu.Lock(); defer w.mu.Unlock(); return w.gpuPID }
func (w *Window) IsAudible() bool          { w.mu.Lock(); defer w.mu.Unlock(); return w.audible }
func (w *Window) SetAudioMuted(v bool)     { w.mu.Lock(); w.muted = v; w.mu.Unlock() }
func (w *Window) IsAudioMuted() bool       { w.mu.Lock(); defer w.mu.Unlock(); return w.muted }
func (w *Window) OpenDevTools()            { w.mu.Lock(); w.devtools = true; w.mu.Unlock() }
func (w *Window) CloseDevTools()           { w.mu.Lock(); w.devtools = false; w.mu.Unlock() }
func (w *Window) IsDevToolsOpened() bool   { w.mu.Lock(); defer w.mu.Unlock(); return w.devtools }
func (w *Window) CapturePage(cb func([]byte, error)) {
	if w.CaptureCallback != nil {
		w.CaptureCallback(cb)
		return
	}
	cb([]byte("png"), nil)
}
func (w *Window) Print() {}

// ControlDownload records a control of a download, as the backends'
// download controls (platform.DownloadAction) do it; tests link it in
// their place.
func (w *Window) ControlDownload(url, path string, action platform.DownloadAction) error {
	w.mu.Lock()
	w.DownloadControls = append(w.DownloadControls, [...]string{"pause", "resume", "cancel", "watch"}[action]+" "+url+" "+path)
	w.mu.Unlock()
	return nil
}

// SetMemoryTarget records the target, which MemoryTarget returns.
func (w *Window) SetMemoryTarget(t platform.MemoryTarget) { w.mu.Lock(); w.memory = t; w.mu.Unlock() }

// MemoryTarget returns what SetMemoryTarget set last.
func (w *Window) MemoryTarget() platform.MemoryTarget {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.memory
}

// ErrPageShows is Suspend's error for a page whose window is visible.
var ErrPageShows = errors.New("fake: the page shows")

// Suspend suspends the page of a window not visible, as WebView2 suspends
// an invisible web view only; Show and Resume wake it.
func (w *Window) Suspend(cb func(error)) {
	w.mu.Lock()
	visible := w.visible
	if !visible {
		w.suspended = true
	}
	w.mu.Unlock()
	if visible {
		cb(ErrPageShows)
		return
	}
	cb(nil)
}

func (w *Window) Resume()           { w.mu.Lock(); w.suspended = false; w.mu.Unlock() }
func (w *Window) IsSuspended() bool { w.mu.Lock(); defer w.mu.Unlock(); return w.suspended }

// TogglePictureInPicture moves the page's video into picture in picture
// or back, as a page with a video it can move.
func (w *Window) TogglePictureInPicture() { w.mu.Lock(); w.pip = !w.pip; w.mu.Unlock() }

func (w *Window) PictureInPictureActive(cb func(bool)) {
	w.mu.Lock()
	pip := w.pip
	w.mu.Unlock()
	cb(pip)
}

// fakeSession begins the session states of the fake engine, which
// SessionState makes of the page's URL.
const fakeSession = "fake session of "

// SessionState returns "fake session of " and the page's URL, as an
// engine returns its back/forward list, or nil while the backend keeps no
// session state (Backend.SetNoSessionState), as WebView2.
func (w *Window) SessionState() []byte {
	if w.b.noSessionState() {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return []byte(fakeSession + w.url)
}

// RestoreSessionState puts back a state SessionState made, which goes to
// its URL, and records it in Restored; it can't while the backend keeps
// no session state, nor read other states.
func (w *Window) RestoreSessionState(state []byte) bool {
	url, ok := bytes.CutPrefix(state, []byte(fakeSession))
	if !ok || w.b.noSessionState() {
		return false
	}
	w.mu.Lock()
	w.Restored = state
	w.url = string(url)
	w.mu.Unlock()
	return true
}

// SetProcessID sets the process ID the page reports, as a backend whose
// web view runs in a process of that ID; 0, the default, is none known.
func (w *Window) SetProcessID(pid int) { w.mu.Lock(); w.pid = pid; w.mu.Unlock() }

// SetGPUProcessID sets the GPU process ID the page reports
// (GPUProcessID); 0, the default, is none known.
func (w *Window) SetGPUProcessID(pid int) { w.mu.Lock(); w.gpuPID = pid; w.mu.Unlock() }

// SetAudible sets whether the page plays sound (IsAudible) and reports it
// to the handler (AudibleChanged), as a backend does whenever the page
// starts or stops playing; it reports it even when it did not change.
// Call it on the main thread, where backends report it.
func (w *Window) SetAudible(v bool) {
	w.mu.Lock()
	w.audible = v
	w.mu.Unlock()
	w.H.AudibleChanged(v)
}

// SetCapture sets the page's capture of kind (CaptureState) and reports
// it to the handler (CaptureStateChanged), as a backend does whenever the
// page starts, mutes or stops capturing; it reports it even when it did
// not change. Call it on the main thread, where backends report it.
func (w *Window) SetCapture(kind platform.CaptureKind, state platform.CaptureState) {
	w.mu.Lock()
	w.capture[kind] = state
	w.mu.Unlock()
	w.H.CaptureStateChanged(kind, state)
}

func (w *Window) CaptureState(kind platform.CaptureKind) platform.CaptureState {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.capture[kind]
}

// SetCaptureState mutes, unmutes or stops the page's capture of kind, as
// a page takes it, and reports it to the handler; it does nothing while
// the page captures no such device.
func (w *Window) SetCaptureState(kind platform.CaptureKind, state platform.CaptureState) {
	if w.CaptureState(kind) != platform.CaptureNone {
		w.SetCapture(kind, state)
	}
}

// addHTML records a document LoadHTML loads.
func (w *Window) addHTML(html string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.HTML = append(w.HTML, html)
	w.url = "about:blank"
}

// UserScripts returns the scripts a page loaded now gets: those of the
// options, or the ones SetUserScripts set since.
func (w *Window) UserScripts() []platform.UserScript {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]platform.UserScript(nil), w.Opts.UserScripts...)
}

func (w *Window) Eval(js string) {
	if w.OnEval != nil {
		w.OnEval(js)
		return
	}
	w.mu.Lock()
	w.scripts = append(w.scripts, js)
	w.mu.Unlock()
}

// SetUserScripts replaces Opts.UserScripts, which tests read and
// UserScripts returns.
func (w *Window) SetUserScripts(scripts []platform.UserScript) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.Opts.UserScripts = scripts
	w.UserScriptUpdates++
}

func (w *Window) CallAsyncFunction(body string, cb func(string, error)) {
	if w.AsyncCallback != nil {
		w.AsyncCallback(body, cb)
		return
	}
	if w.AsyncFunction == nil {
		cb("", platform.ErrUnsupported)
		return
	}
	res, err := w.AsyncFunction(body)
	if err == ErrNoReply {
		return
	}
	cb(res, err)
}

func (w *Window) Close() {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.closed = true
	w.mu.Unlock()
	w.closeWebViews()
	w.H.Closed()
}

// UserClose simulates a click on the close button.
func (w *Window) UserClose() bool {
	if !w.H.ShouldClose() {
		return false
	}
	w.Close()
	return true
}

type app struct{ b *Backend }

func (app) SetActivationPolicy(string) {}
func (a app) Activate()                { a.b.SetActive(true) }
func (a app) AllowForeground()         { a.b.ForegroundAllowed++ }
func (a app) WithActivationToken(token string, fn func()) {
	prev := a.b.ActivationToken
	a.b.ActivationToken = token
	defer func() { a.b.ActivationToken = prev }()
	fn()
}
func (app) Hide()                                     {}
func (app) Unhide()                                   {}
func (app) IsHidden() bool                            { return false }
func (a app) IsActive() bool                          { return a.b.Active }
func (a app) SetBadge(text string)                    { a.b.mu.Lock(); a.b.badge = text; a.b.mu.Unlock() }
func (a app) Badge() string                           { a.b.mu.Lock(); defer a.b.mu.Unlock(); return a.b.badge }
func (app) Bounce(bool) int                           { return 0 }
func (app) CancelBounce(int)                          {}
func (app) SetDockIcon([]byte) error                  { return nil }
func (app) ShowAboutPanel(platform.AboutPanelOptions) {}
func (app) Package() (platform.PackageInfo, bool)     { return platform.PackageInfo{}, false }

func (a app) PreferredLanguages() []string {
	a.b.mu.Lock()
	defer a.b.mu.Unlock()
	if a.b.languages == nil {
		return []string{"en-US"}
	}
	return append([]string(nil), a.b.languages...)
}

func (a app) Region() platform.Region {
	a.b.mu.Lock()
	defer a.b.mu.Unlock()
	if a.b.region == nil {
		return platform.Region{Locale: "en-US", FirstWeekday: 0, HourCycle: 12}
	}
	return *a.b.region
}

func (a app) SavedLocale() (string, bool) {
	a.b.mu.Lock()
	defer a.b.mu.Unlock()
	return a.b.savedLocale, a.b.KeepsLocale
}

func (a app) SaveLocale(tag string) bool {
	a.b.mu.Lock()
	defer a.b.mu.Unlock()
	if !a.b.KeepsLocale {
		return false
	}
	a.b.savedLocale = tag
	return true
}

func (a app) SetLanguages(tags []string, rtl bool) {
	a.b.mu.Lock()
	defer a.b.mu.Unlock()
	a.b.UILanguages = append([]string(nil), tags...)
	a.b.UIRightToLeft = rtl
}

func (a app) RegisterURLScheme(scheme, id, name string) error {
	a.b.mu.Lock()
	defer a.b.mu.Unlock()
	if a.b.URLSchemes == nil {
		a.b.URLSchemes = map[string]string{}
	}
	a.b.URLSchemes[scheme] = id + " " + name
	return nil
}

func (a app) UnregisterURLScheme(scheme, id, name string) error {
	a.b.mu.Lock()
	defer a.b.mu.Unlock()
	delete(a.b.URLSchemes, scheme)
	return nil
}

func (a app) SetOpenAtLogin(open bool, id, name, arg string) error {
	a.b.mu.Lock()
	defer a.b.mu.Unlock()
	a.b.LoginItem = ""
	if open {
		a.b.LoginItem = id + " " + name + " " + arg
	}
	return nil
}

func (a app) OpenAtLogin(id, name, arg string) bool {
	a.b.mu.Lock()
	defer a.b.mu.Unlock()
	return a.b.LoginItem == id+" "+name+" "+arg
}

func (app) OpenedAtLogin() bool { return false }

func (a app) SetDockMenu(m *platform.Menu) { a.b.mu.Lock(); a.b.DockMenu = m; a.b.mu.Unlock() }

func (a app) IsURLSchemeRegistered(scheme, id, name string) bool {
	a.b.mu.Lock()
	defer a.b.mu.Unlock()
	return a.b.URLSchemes[scheme] == id+" "+name
}

func (a app) AddRecentDocument(path string) error {
	a.b.mu.Lock()
	defer a.b.mu.Unlock()
	a.b.RecentDocuments = append(a.b.RecentDocuments, path)
	return nil
}

func (a app) ClearRecentDocuments() error {
	a.b.mu.Lock()
	defer a.b.mu.Unlock()
	a.b.RecentDocuments = nil
	a.b.RecentCleared++
	return nil
}

func (a app) SetJumpList(list platform.JumpList) error {
	a.b.mu.Lock()
	defer a.b.mu.Unlock()
	a.b.JumpList = list
	a.b.JumpListCommits++
	return nil
}

type dialogs struct{ b *Backend }

func (d dialogs) ShowOpenDialog(parent platform.Window, o *platform.OpenDialogOptions, cb func([]string, error)) {
	if f := d.b.OnOpenDialog; f != nil {
		cb(answer(d.b, parent, func() []string { return f(o) }), nil)
		return
	}
	cb(d.b.OpenResult, nil)
}
func (d dialogs) ShowSaveDialog(parent platform.Window, o *platform.SaveDialogOptions, cb func(string, error)) {
	if f := d.b.OnSaveDialog; f != nil {
		cb(answer(d.b, parent, func() string { return f(o) }), nil)
		return
	}
	cb(d.b.SaveResult, nil)
}
func (d dialogs) ShowMessageBox(parent platform.Window, o *platform.MessageBoxOptions, cb func(platform.MessageBoxResult, error)) {
	if f := d.b.OnMessageBox; f != nil {
		cb(answer(d.b, parent, func() platform.MessageBoxResult { return f(o) }), nil)
		return
	}
	cb(d.b.MessageResult, nil)
}

// answer returns what a dialog's handler answers, with DialogParent set
// to the dialog's window while it runs.
func answer[T any](b *Backend, parent platform.Window, f func() T) T {
	prev := b.DialogParent
	b.DialogParent = parent
	defer func() { b.DialogParent = prev }()
	return f()
}

type clipboard struct{ b *Backend }

func (c clipboard) WatchChanges(changed func()) (func(), error) {
	if c.b.ClipboardWatchError != nil {
		return nil, c.b.ClipboardWatchError
	}
	c.b.ClipboardWatchStarts++
	c.b.clipboardChanged = changed
	return func() {
		c.b.ClipboardWatchStops++
		c.b.clipboardChanged = nil
	}, nil
}

// EmitClipboardChange simulates a native change without reading clipboard
// providers. Like native callbacks, it must run on the main thread.
func (b *Backend) EmitClipboardChange() {
	if b.clipboardChanged != nil {
		b.clipboardChanged()
	}
}

func (c clipboard) ReadText() string   { b, _ := c.b.clipboard.Read(transfer.Text); return string(b) }
func (c clipboard) WriteText(s string) { _ = c.WriteData(transfer.TextData(s), false, nil) }
func (c clipboard) ReadHTML() string   { b, _ := c.b.clipboard.Read(transfer.HTML); return string(b) }
func (c clipboard) WriteHTML(s string) {
	_ = c.WriteData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.HTML, []byte(s)))), false, nil)
}
func (c clipboard) ReadImage() []byte { b, _ := c.b.clipboard.Read(transfer.PNG); return b }
func (c clipboard) WriteImage(b []byte) error {
	return c.WriteData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, b))), false, nil)
}
func (c clipboard) Clear() { _ = c.WriteData(transfer.Data{}, false, nil) }
func (c clipboard) AvailableFormats() []string {
	var out []string
	for _, f := range c.Formats() {
		out = append(out, string(f))
	}
	return out
}
func (c clipboard) Formats() []transfer.Format { return c.b.clipboard.Formats() }
func (c clipboard) ReadData(formats []transfer.Format) (transfer.Data, error) {
	if len(formats) == 0 {
		formats = c.Formats()
		if len(formats) == 0 {
			return transfer.Data{}, nil
		}
	}
	return c.b.clipboard.Materialize(formats)
}
func (c clipboard) WriteData(d transfer.Data, concealed bool, released func()) error {
	if c.b.ClipboardError != nil {
		return c.b.ClipboardError
	}
	previous := c.b.clipboardRelease
	c.b.clipboard, c.b.ClipboardConcealed, c.b.clipboardRelease = d, concealed, released
	if previous != nil {
		previous()
	}
	if len(d.Formats()) == 0 {
		c.release()
	}
	c.b.EmitClipboardChange()
	return nil
}
func (c clipboard) release() {
	if fn := c.b.clipboardRelease; fn != nil {
		c.b.clipboardRelease = nil
		fn()
	}
}
func (c clipboard) Flush() error {
	if len(c.Formats()) == 0 {
		return nil
	}
	d, err := c.ReadData(nil)
	if err != nil {
		return err
	}
	c.b.clipboard = d
	c.release()
	if fn := c.b.ClipboardDuringFlush; fn != nil {
		fn()
	}
	return nil
}
func (c clipboard) Close() {
	if c.b.clipboardRelease != nil {
		c.b.clipboard = transfer.Data{}
		c.release()
	}
}

type shell struct{}

// OpenedExternal are the URLs OpenExternal was given. Main thread only.
var OpenedExternal []string

func (shell) OpenExternal(url string) error {
	OpenedExternal = append(OpenedExternal, url)
	return nil
}
func (shell) OpenPath(string) error { return nil }
func (shell) Beep()                 {}

// Revealed records requests to select an item in the file manager.
// RevealError is the error the file manager reports. Main thread only.
var Revealed []string
var RevealError error

func (shell) ShowItemInFolder(path string) {
	Revealed = append(Revealed, path)
}

func (s shell) RevealItem(path string, done func(error)) {
	s.ShowItemInFolder(path)
	done(RevealError)
}

// Trashed are the paths TrashItem was given.
var Trashed []string

func (shell) TrashItem(path string) error {
	Trashed = append(Trashed, path)
	return nil
}

func (shell) TrashItemResult(path string) (string, error) {
	Trashed = append(Trashed, path)
	// Return a synthetic trash path so callers can test restore without a real Trash.
	return filepath.Join(os.Getenv("HOME"), ".Trash", filepath.Base(path)), nil
}

// Previewed are the paths PreviewItem was given.
var Previewed []string

func (shell) PreviewItem(path string) error {
	Previewed = append(Previewed, path)
	return nil
}

// Launches records both desktop activation and requests for a new process.
// Main thread only.
var Launches []Launch

type Launch struct {
	Path       string
	Options    platform.LaunchOptions
	NewProcess bool
}

func (shell) OpenApplication(path string) error {
	Launches = append(Launches, Launch{Path: path})
	return nil
}

func (shell) LaunchExecutable(path string, options platform.LaunchOptions) error {
	options.Args = slices.Clone(options.Args)
	options.Env = slices.Clone(options.Env)
	Launches = append(Launches, Launch{Path: path, Options: options, NewProcess: true})
	return nil
}

// DefaultAppURLs are the URLs DefaultApp was asked about, in order.
var DefaultAppURLs []string

func (shell) DefaultApp(url string) (platform.Application, error) {
	DefaultAppURLs = append(DefaultAppURLs, url)
	return platform.Application{Name: "Default", ID: "app.default", Path: "/Applications/Default.app"}, nil
}

// FileIcon returns a transparent PNG of the size asked for, or the error of
// a path that does not exist.
func (shell) FileIcon(path string, size int) ([]byte, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	return shell{}.TypeIcon("", size)
}

// TypeIcon returns a transparent PNG of the size asked for.
func (shell) TypeIcon(ext string, size int) ([]byte, error) {
	var buf bytes.Buffer
	err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, size, size)))
	return buf.Bytes(), err
}

type power struct{ b *Backend }

func (p power) Watch() { p.b.mu.Lock(); p.b.Watching = true; p.b.mu.Unlock() }
func (p power) KeepAwake(display bool, reason string) func() {
	p.b.mu.Lock()
	p.b.Awake++
	p.b.mu.Unlock()
	return func() { p.b.mu.Lock(); p.b.Awake--; p.b.mu.Unlock() }
}
func (p power) KeepRunning(reason string) func() {
	p.b.mu.Lock()
	p.b.Running++
	p.b.mu.Unlock()
	return func() { p.b.mu.Lock(); p.b.Running--; p.b.mu.Unlock() }
}
func (power) OnBattery() bool         { return false }
func (power) IdleTime() time.Duration { return 42 * time.Second }

// EmitPower simulates a power or session event.
func (b *Backend) EmitPower(event string) { b.h.PowerEvent(event) }

type nowPlaying struct{ b *Backend }

func (n nowPlaying) Set(info *platform.NowPlayingInfo) {
	n.b.mu.Lock()
	defer n.b.mu.Unlock()
	if info != nil {
		c := *info
		info = &c
	}
	n.b.Playing = info
	n.b.NowPlayingSets++
}

// EmitMediaCommand simulates a media key or a command of the system's
// media controls.
func (b *Backend) EmitMediaCommand(cmd platform.MediaCommand, position time.Duration) {
	b.h.MediaCommand(cmd, position)
}

type network struct{ b *Backend }

func (n network) Status() platform.NetworkStatus {
	n.b.mu.Lock()
	defer n.b.mu.Unlock()
	return platform.NetworkStatus{Online: n.b.Online, Metered: n.b.Metered}
}

func (n network) Watch() {
	n.b.mu.Lock()
	defer n.b.mu.Unlock()
	n.b.WatchingNetwork = true
}

// EmitNetwork reports a network status to the app, as a backend does when
// it may have changed.
func (b *Backend) EmitNetwork(status platform.NetworkStatus) { b.h.NetworkChanged(status) }

// Displays are the displays Screen lists, which tests set; without them
// it is the one fake display below.
var Displays []platform.Display

// DisplaysChanged reports displays as added, removed or changed, as a
// backend does.
func (b *Backend) DisplaysChanged() { b.h.DisplaysChanged() }

type screen struct{}

func (screen) Displays() []platform.Display {
	if len(Displays) > 0 {
		return append([]platform.Display(nil), Displays...)
	}
	return []platform.Display{{
		ID: 1, Label: "Fake", Primary: true, ScaleFactor: 2,
		Bounds:   platform.Rect{Width: 1440, Height: 900},
		WorkArea: platform.Rect{Y: 25, Width: 1440, Height: 875},
	}}
}
func (screen) CursorPoint() platform.Point { return platform.Point{X: 10, Y: 20} }

// WindowButtons returns StartButtons and EndButtons, as Linux's desktop
// layout gives them (platform.WindowButtonsBackend).
func (b *Backend) WindowButtons() (start, end []string) { return b.StartButtons, b.EndButtons }

// SetStyleSheet loads css in place of the sheet before, as Linux's GTK
// does (platform.StyleBackend).
func (b *Backend) SetStyleSheet(css string) error {
	if b.StyleSheetError != nil {
		return b.StyleSheetError
	}
	b.StyleSheet = css
	return nil
}

type theme struct{ b *Backend }

func (t theme) IsDark() bool {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	return t.b.theme == "dark"
}
func (theme) UIFont() string { return "" }

func (theme) FontRendering() platform.FontRendering { return platform.FontRendering{} }

func (t theme) SetSource(s string) {
	t.b.mu.Lock()
	t.b.theme = s
	t.b.mu.Unlock()
	t.b.h.ThemeChanged()
}

func (t theme) Preferences() platform.Preferences {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	t.b.prefsReads++
	return t.b.prefs
}

// SetPreferences changes the desktop's preferences, as the user does in
// the system's settings.
func (b *Backend) SetPreferences(p platform.Preferences) {
	b.mu.Lock()
	b.prefs = p
	b.mu.Unlock()
	b.h.ThemeChanged()
}

// SetActive makes the app the active one, or not, and reports it as the
// system does when it changes (main thread).
func (b *Backend) SetActive(active bool) {
	if b.Active == active {
		return
	}
	b.Active = active
	if active {
		b.h.DidBecomeActive()
	} else {
		b.h.DidResignActive()
	}
}

// SetSystemLanguages changes the languages the user prefers, as the user
// does in the system's settings, and reports it; none goes back to en-US.
func (b *Backend) SetSystemLanguages(tags ...string) {
	b.mu.Lock()
	b.languages = append([]string(nil), tags...)
	if len(tags) == 0 {
		b.languages = nil
	}
	b.mu.Unlock()
	b.h.LocaleChanged()
}

// SetSystemRegion changes the user's regional formats, as the user does
// in the system's settings, and reports it.
func (b *Backend) SetSystemRegion(r platform.Region) {
	b.mu.Lock()
	b.region = &r
	b.mu.Unlock()
	b.h.LocaleChanged()
}

// SetSavedLocale sets what the system keeps of the app's language, as the
// user does choosing it in macOS's System Settings while the app is not
// running.
func (b *Backend) SetSavedLocale(tag string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.savedLocale = tag
}

// PreferenceReads returns how many times Preferences() read the backend,
// for tests.
func (b *Backend) PreferenceReads() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.prefsReads
}

// tray is a fake tray icon: it records what it was told, which tests
// read through TrayStates. Only the main thread tells it anything.
type tray struct {
	b *Backend
	h platform.TrayHandler
	// What the icon was told, in the order of the calls.
	id                 string
	image              []byte
	imageIsTemplate    bool
	imageWidth         int
	imageHeight        int
	accessibilityLabel string
	fileDropEnabled    bool
	title              string
	toolTip            string
	menu               *platform.Menu
	activatable        bool
	removable          bool
	visible            bool
	popUps             int
	destroyed          bool
}

func (t *tray) Dark() bool {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	return t.b.trayDark
}

func (t *tray) SetID(id string) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	t.id = id
	t.b.trayIDs = append(t.b.trayIDs, id)
}
func (t *tray) SetRemovable(on bool) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	t.removable = on
}
func (t *tray) Visible() bool {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	return t.visible && !t.destroyed
}
func (t *tray) SetVisible(visible bool) {
	t.b.mu.Lock()
	changed := t.visible != visible && !t.destroyed
	if !t.destroyed {
		t.visible = visible
	}
	h := t.h
	t.b.mu.Unlock()
	if changed && h != nil {
		h.VisibleChanged(visible)
	}
}
func (t *tray) SetTitleMonospaced(on bool) {
	if on {
		t.b.mu.Lock()
		t.b.trayMonospaced++
		t.b.mu.Unlock()
	}
}

func (t *tray) SetImage(png []byte, template bool) error {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if t.b.TrayImageError != nil {
		return t.b.TrayImageError
	}
	t.image, t.imageIsTemplate, t.imageWidth, t.imageHeight = png, template, 0, 0
	return nil
}
func (t *tray) SetImageSize(png []byte, template bool, width, height int) error {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if t.b.TrayImageError != nil {
		return t.b.TrayImageError
	}
	t.image, t.imageIsTemplate, t.imageWidth, t.imageHeight = png, template, width, height
	return nil
}
func (t *tray) SetAccessibilityLabel(label string) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	t.accessibilityLabel = label
}
func (t *tray) SetFileDropEnabled(enabled bool) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	t.fileDropEnabled = enabled
}
func (t *tray) SetTitle(title string) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	t.title = title
}
func (t *tray) SetToolTip(tip string) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	t.toolTip = tip
}
func (t *tray) SetMenu(m *platform.Menu) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	t.menu = m
}
func (t *tray) PopUpMenu(*platform.Menu) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	t.popUps++
}
func (t *tray) SetActivatable(on bool) {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	t.activatable = on
}

// Bounds puts the icon in the menu bar above the fake display's work area.
func (*tray) Bounds() platform.Rect { return platform.Rect{X: 1300, Width: 30, Height: 25} }
func (t *tray) Destroy() {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	t.destroyed = true
	t.b.trays = slices.DeleteFunc(t.b.trays, func(x *tray) bool { return x == t })
}

// TrayState is what a fake tray icon was told.
type TrayState struct {
	ID                 string
	Image              []byte
	ImageIsTemplate    bool
	ImageWidth         int
	ImageHeight        int
	AccessibilityLabel string
	FileDropEnabled    bool
	Title              string
	ToolTip            string
	Menu               *platform.Menu
	Activatable        bool
	Removable          bool
	Visible            bool
	PopUps             int
	Destroyed          bool
}

// TrayStates returns what each tray icon was told, in the order they
// were made, whether they were destroyed since or not.
func (b *Backend) TrayStates() []TrayState {
	b.mu.Lock()
	defer b.mu.Unlock()
	states := make([]TrayState, len(b.trayOrder))
	for i, t := range b.trayOrder {
		states[i] = TrayState{
			ID: t.id, Image: t.image, ImageIsTemplate: t.imageIsTemplate,
			ImageWidth: t.imageWidth, ImageHeight: t.imageHeight,
			AccessibilityLabel: t.accessibilityLabel, FileDropEnabled: t.fileDropEnabled,
			Title: t.title, ToolTip: t.toolTip, Menu: t.menu,
			Activatable: t.activatable, Removable: t.removable,
			Visible: t.visible && !t.destroyed, PopUps: t.popUps, Destroyed: t.destroyed,
		}
	}
	return states
}

// SetTrayVisible simulates the system hiding or showing the i-th tray icon
// (for example, when the user ⌘-drags a removable icon out of the macOS menu
// bar), and tells the icon's listeners.
func (b *Backend) SetTrayVisible(i int, visible bool) {
	b.mu.Lock()
	var t *tray
	if i >= 0 && i < len(b.trayOrder) {
		t = b.trayOrder[i]
	}
	b.mu.Unlock()
	if t != nil {
		t.SetVisible(visible)
	}
}

// ClickTray simulates the user clicking the i-th tray icon made, and
// RightClickTray a right click of it, which reach the Tray's listeners.
func (b *Backend) ClickTray(i int) {
	b.mu.Lock()
	var h platform.TrayHandler
	if i >= 0 && i < len(b.trayOrder) {
		h = b.trayOrder[i].h
	}
	b.mu.Unlock()
	if h != nil {
		h.Clicked()
	}
}

func (b *Backend) RightClickTray(i int) {
	b.mu.Lock()
	var h platform.TrayHandler
	if i >= 0 && i < len(b.trayOrder) {
		h = b.trayOrder[i].h
	}
	b.mu.Unlock()
	if h != nil {
		h.RightClicked()
	}
}

// OpenTrayMenu simulates the user opening the i-th tray icon's menu: its
// MenuWillOpen, when it has one.
func (b *Backend) OpenTrayMenu(i int) {
	b.mu.Lock()
	var h platform.TrayHandler
	if i >= 0 && i < len(b.trayOrder) && b.trayOrder[i].menu != nil && !b.trayOrder[i].destroyed {
		h = b.trayOrder[i].h
	}
	b.mu.Unlock()
	if h != nil {
		h.MenuWillOpen()
	}
}

func (b *Backend) DragFilesOverTray(i int, over bool) {
	b.mu.Lock()
	var h platform.TrayHandler
	if i >= 0 && i < len(b.trayOrder) && b.trayOrder[i].fileDropEnabled {
		h = b.trayOrder[i].h
	}
	b.mu.Unlock()
	if h != nil {
		h.FileDragOver(over)
	}
}

func (b *Backend) DropFilesOnTray(i int, paths []string) {
	b.mu.Lock()
	var h platform.TrayHandler
	if i >= 0 && i < len(b.trayOrder) && b.trayOrder[i].fileDropEnabled {
		h = b.trayOrder[i].h
	}
	b.mu.Unlock()
	if h != nil {
		h.FilesDropped(paths)
	}
}

// Surface is a fake window surface: it records what the content asks of
// it, and tests deliver events through Send.
type Surface struct {
	w *Window
	// Scale is the device pixels per DIP.
	Scale float64

	mu          sync.Mutex
	capture     bool
	requests    int
	frames      int
	pixels      []byte
	pixW        int
	pixH        int
	cursor      platform.Cursor
	textInput   platform.TextInputState
	access      *platform.AccessTree
	accessN     int
	rate        float64
	frameRate   float64
	dataDrag    *platform.DragRequest
	dropFormats []transfer.Format
	// webViews are those made (webview.go), order those shown in the
	// order the content painted them, and placements counts
	// PlaceWebViews.
	webViews   []*WebView
	order      []*WebView
	placements int
}

func (s *Surface) StartDataDrag(r platform.DragRequest) { s.dataDrag = &r }
func (s *Surface) CancelDataDrag() {
	p := screen{}.CursorPoint()
	s.FinishDataDrag(transfer.Result{Canceled: true, Escaped: true, Point: image.Point{X: p.X, Y: p.Y}})
}
func (s *Surface) SetDropFormats(f []transfer.Format) {
	s.dropFormats = append([]transfer.Format(nil), f...)
}

// DataDrag returns the active native-source request. Main thread only.
func (s *Surface) DataDrag() *platform.DragRequest { return s.dataDrag }

// FinishDataDrag delivers the native source's result once. Main thread only.
func (s *Surface) FinishDataDrag(r transfer.Result) {
	if d := s.dataDrag; d != nil {
		s.dataDrag = nil
		d.Done(r)
	}
}

func (s *Surface) Native() platform.SurfaceNative { return platform.SurfaceNative{} }

// SetMaximizeButton records the button in the window's MaximizeButton
// (platform.MaximizeButtonSurface).
func (s *Surface) SetMaximizeButton(r platform.RectF) { s.w.MaximizeButton = r }

func (s *Surface) Size() (float64, float64, float64) {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	return float64(s.w.bounds.Width), float64(s.w.bounds.Height), s.Scale
}

// RefreshRate returns the display's refresh rate, 60 unless
// SetRefreshRate set another.
func (s *Surface) RefreshRate() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rate == 0 {
		return 60
	}
	return s.rate
}

// SetRefreshRate sets the display's refresh rate.
func (s *Surface) SetRefreshRate(hz float64) {
	s.mu.Lock()
	s.rate = hz
	s.mu.Unlock()
}

// SetFrameRate records the frames a second the content asks for
// (platform.FrameRateSurface), which FrameRate returns.
func (s *Surface) SetFrameRate(fps float64) {
	s.mu.Lock()
	s.frameRate = fps
	s.mu.Unlock()
}

// FrameRate returns what SetFrameRate last set, 0 for the display's rate.
func (s *Surface) FrameRate() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.frameRate
}

func (s *Surface) RequestFrame() {
	s.mu.Lock()
	s.requests++
	s.mu.Unlock()
	if s.w != nil && s.w.b != nil {
		s.w.b.requestFrame()
	}
}

// FrameRequested reports whether the content asked for a frame that has not
// been drawn yet.
func (s *Surface) FrameRequested() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests > 0
}

func (s *Surface) PresentPixels(pix []byte, stride, width, height int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.frames++
	s.pixW, s.pixH = width, height
	s.pixels = make([]byte, 4*width*height)
	for y := range height {
		copy(s.pixels[y*4*width:(y+1)*4*width], pix[y*stride:])
	}
}

// CaptureKeys records whether the content takes every key first
// (CapturingKeys).
func (s *Surface) CaptureKeys(on bool) {
	s.mu.Lock()
	s.capture = on
	s.mu.Unlock()
}

// CapturingKeys reports whether the content asked for every key first, as
// a shortcut recorder does while it records.
func (s *Surface) CapturingKeys() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.capture
}

func (s *Surface) SetCursor(c platform.Cursor) {
	s.mu.Lock()
	s.cursor = c
	s.mu.Unlock()
}

func (s *Surface) SetTextInput(t platform.TextInputState) {
	s.mu.Lock()
	s.textInput = t
	s.mu.Unlock()
}

func (s *Surface) UpdateAccessibility(tree *platform.AccessTree) {
	s.mu.Lock()
	s.access = tree
	s.accessN++
	s.mu.Unlock()
}

// Send delivers an event to the window's content, on the main thread, and
// returns what the content answered.
func (s *Surface) Send(ev platform.SurfaceEvent) bool { return s.w.H.SurfaceEvent(ev) }

// Frame draws a frame when the content asked for one since the last, as
// the display would, and reports whether it did.
func (s *Surface) Frame() bool {
	s.mu.Lock()
	pending := s.requests > 0
	s.requests = 0
	s.mu.Unlock()
	if pending {
		s.Send(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	}
	return pending
}

// Frames returns how many frames were presented.
func (s *Surface) Frames() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.frames
}

// FrameSize returns the size of the last frame presented, in pixels.
func (s *Surface) FrameSize() (int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pixW, s.pixH
}

// Pixel returns the color of a pixel of the last frame, as BGRA.
func (s *Surface) Pixel(x, y int) [4]byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	if x < 0 || y < 0 || x >= s.pixW || y >= s.pixH {
		return [4]byte{}
	}
	p := s.pixels[(y*s.pixW+x)*4:]
	return [4]byte{p[0], p[1], p[2], p[3]}
}

// Cursor returns the pointer shape the content set; TextInput whether it
// asked for text input.
func (s *Surface) Cursor() platform.Cursor {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cursor
}

// TextInput reports whether text input is on, and the caret.
func (s *Surface) TextInput() (bool, platform.RectF) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.textInput.Active, s.textInput.Caret
}

// TextInputState returns the last state of text input the content set.
func (s *Surface) TextInputState() platform.TextInputState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.textInput
}

// Accessibility returns the last accessibility tree the content gave, and
// how many it gave.
func (s *Surface) Accessibility() (*platform.AccessTree, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.access, s.accessN
}

// secrets keeps secrets in memory. Like the real stores it may be called
// from any goroutine.
type secrets struct{ b *Backend }

func (s secrets) SetSecret(service, account string, secret []byte, options platform.SecretOptions) error {
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	if s.b.secretError != nil {
		return s.b.secretError
	}
	if s.b.secrets == nil {
		s.b.secrets = map[[2]string]storedSecret{}
	}
	s.b.secrets[[2]string{service, account}] = storedSecret{bytes.Clone(secret), options}
	return nil
}

func (s secrets) Secret(service, account, prompt string) ([]byte, error) {
	s.b.mu.Lock()
	failure := s.b.secretError
	v, ok := s.b.secrets[[2]string{service, account}]
	answer := s.b.secretPrompt
	s.b.mu.Unlock()
	if failure != nil {
		return nil, failure
	}
	if !ok {
		return nil, platform.ErrSecretNotFound
	}
	// The user answers the prompt, as the system waits for them, outside
	// the lock.
	if v.options.Presence != platform.SecretPresenceNone && answer != nil {
		if err := answer(service, account, prompt); err != nil {
			return nil, err
		}
	}
	return bytes.Clone(v.value), nil
}

func (s secrets) DeleteSecret(service, account string) error {
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	if s.b.secretError != nil {
		return s.b.secretError
	}
	delete(s.b.secrets, [2]string{service, account})
	return nil
}

// StoredSecret returns the secret stored for service and account, as the
// system's store would show it.
func (b *Backend) StoredSecret(service, account string) ([]byte, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	v, ok := b.secrets[[2]string{service, account}]
	return bytes.Clone(v.value), ok
}

// StoredSecretOptions returns how the secret of service and account was
// stored.
func (b *Backend) StoredSecretOptions(service, account string) (platform.SecretOptions, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	v, ok := b.secrets[[2]string{service, account}]
	return v.options, ok
}

// OnSecretPrompt answers the system's prompt that reading a secret stored
// with a presence shows, with prompt, the app's reason: nil as the user
// passes it, or what Secret fails with, as ErrSecretCanceled. Without fn
// the user always passes. It may be called from any goroutine, and fn
// runs on the goroutine reading the secret.
func (b *Backend) OnSecretPrompt(fn func(service, account, prompt string) error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.secretPrompt = fn
}

// SetSecretError makes every Secrets call fail with err, or work again
// when err is nil. It may be called from any goroutine.
func (b *Backend) SetSecretError(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.secretError = err
}
