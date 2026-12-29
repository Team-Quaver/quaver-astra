//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
)

// Backend is the Linux (GTK 4 + WebKitGTK 6.0) implementation of
// platform.Backend.
type Backend struct {
	h          platform.AppHandler
	name       string
	identifier string
	running    bool
	// loop is the main loop Run runs.
	loop ptr

	windows map[int]*window
	// flyouts are the flyouts that show on Wayland, in the order they
	// showed: each popup's parent is the one before or a toplevel.
	flyouts   []*window
	byWebView map[ptr]*window
	// webViews are the web views under surfaces (webview.go), by id.
	webViews map[int]*window
	nextID   int
	// frames are the window manager's frames seen last around a decorated
	// window in its normal state that the user cannot resize and one they
	// can, which windows that have not shown yet expect (see
	// window.frameExtents).
	frames [2]extents

	appMenu *platform.Menu
	// stores are the web contexts of sessions (session.go); schemes,
	// below, the custom schemes registered on the default web context.
	stores []*dataStore
	// languages are those SetLanguages told, which the web context
	// takes as the first web view is made (webLanguages).
	languages    []string
	webLanguages bool
	schemes      map[string]bool
	signaled     atomic.Bool
	quitLoops    []ptr
	popups       []ptr // context menus being shown
	popupOwners  []int // their items' owners
	modals       []modal
	// dockIcon is the icon SetDockIcon gave windows without one of theirs.
	dockIcon []byte
	grabs    map[int]grab    // global shortcuts on X11
	portal   portalShortcuts // global shortcuts elsewhere
	// Whether global shortcuts go through the portal under XWayland, once
	// asked (shortcutsThroughPortal).
	portalAsked, portalOnX11 bool
	themeHooks               bool

	// signalable is set once Init has bound GLib and made the callbacks.
	// A Signal before then, from a goroutine posting while the app starts,
	// leaves the queue to the Signal Init sends as it is set.
	signalable atomic.Bool
	// onX11 reports an X11 display, where windows have positions (x11.go),
	// and onWayland a Wayland one.
	onX11, onWayland bool
	// x11ID returns a GdkSurface's X11 window (gdk_x11_surface_get_xid).
	x11ID func(surface ptr) ptr
	// compositorDecorates reports a Wayland compositor besides KWin that
	// prefers server-side decorations: a tiling one, which wants no buttons
	// of GTK's, unless compositorStacks tells a stacking one (titlebar.go).
	// Checked lazily (prefersServerDecorations) only when a window or
	// WindowButtons needs it, and skipped when the compositor does not
	// advertise org_kde_kwin_server_decoration_manager.
	hasServerDecoration bool
	decorationsChecked  bool
	compositorDecorates bool
	// compositorStacks reports that the compositor offered a window a
	// window menu or minimizing, as stacking ones do (compositorTiles),
	// and capabilitiesBound that gdk_toplevel_get_capabilities was looked
	// for.
	compositorStacks, capabilitiesBound bool
	// onKWin reports KWin under Wayland, which activates a layer surface
	// that takes the keyboard on demand as it maps (layerMode).
	onKWin bool
	// layerMoving is the layer surface currently being moved or resized by
	// the pointer, receiving zwp_relative_pointer_v1 deltas (layer.go).
	layerMoving *window

	// What the launcher entry shows (Window.SetProgressBar, badges).
	launcher struct {
		badge    string
		progress float64
		showing  bool // progress
	}
}

var theBackend *Backend

// New creates the Linux backend. Libraries are loaded by Init so that
// programs still start (and report a clear error) on machines without GTK.
func New() *Backend {
	return &Backend{
		windows:   map[int]*window{},
		byWebView: map[ptr]*window{},
		webViews:  map[int]*window{},
		schemes:   map[string]bool{},
	}
}

func (b *Backend) Name() string { return "linux/webkitgtk" }

// windowManager reports an X11 window manager, which places windows once
// they show; Wayland compositors do not tell where windows are.
func (b *Backend) windowManager(win ptr) bool {
	return b.onX11 && xWindowManager()
}

// IsMainThread reports whether the caller runs on the thread the process
// started with, whose thread id is the process id. Package mygo locks the
// main goroutine to it, so this holds before Init too.
func (b *Backend) IsMainThread() bool {
	return syscall.Gettid() == syscall.Getpid()
}

func (b *Backend) Init(h platform.AppHandler, opts platform.AppOptions) error {
	b.h = h
	b.name = opts.Name
	b.identifier = opts.Identifier
	theBackend = b
	if err := load(); err != nil {
		return err
	}
	if disableDMABUF(opts.DMABUFRenderer, os.Getenv, "/") {
		_ = os.Setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "1")
	}
	chooseRenderer()
	// The program is its slug, else its executable, by whichever name
	// started it, as a link in /usr/bin of another name (linux.command): GTK
	// names the class of the windows and the app id after the program, which
	// the desktop entry names too (StartupWMClass), and WebKitGTK the
	// directories of the pages' data. The CLI names the executable after the
	// slug, but the one that runs may be another: a package's wrapper renames
	// it, as Nix's to .my-app-wrapped, or runs the dynamic loader with it.
	// An app that named the program itself before Run (g_set_prgname), as
	// one does to give its windows the reverse-DNS ID of its desktop entry,
	// keeps its name: GLib leaves the name unset until gtk_init_check sets
	// it, so a name here is the app's own.
	if gGetPrgname() == 0 {
		if opts.Slug != "" {
			gSetPrgname(cs(opts.Slug))
		} else if exe, err := os.Executable(); err == nil {
			gSetPrgname(cs(filepath.Base(exe)))
		}
	}
	// Before the display opens and again after, so whichever of GTK's
	// program name or program class the compositor reads for the app id sees
	// the identifier (see setProgramIdentity). An app with an identifier
	// overrides the slug's name with it: its desktop entry is named after
	// the identifier.
	b.setProgramIdentity()
	if !gtkInitCheck() {
		return errors.New("mygo: cannot open display (is DISPLAY or WAYLAND_DISPLAY set?)")
	}
	display := gdkDisplayGetDefault()
	var x11Type, waylandType func() uintptr
	b.onX11 = bind(libGDK, &x11Type, "gdk_x11_display_get_type") && gTypeCheckInstanceIsA(display, x11Type()) &&
		bind(libGDK, &b.x11ID, "gdk_x11_surface_get_xid") && loadXlib(display)
	b.onWayland = bind(libGDK, &waylandType, "gdk_wayland_display_get_type") && gTypeCheckInstanceIsA(display, waylandType())
	// Before any page loads, so that the first already has the desktop's
	// prefers-color-scheme; Run then applies a source the app set.
	// On Wayland, GTK 4.20+ already populates gtk-interface-color-scheme from
	// the portal during gtk_init_check, so skip the synchronous D-Bus round-trip
	// when GTK already knows the scheme (or is already dark).
	settings := gtkSettingsGetDefault()
	if b.onX11 {
		normalizeX11DPI(settings)
	}
	if scheme := interfaceColorScheme(settings); scheme != colorSchemeDark && !(b.onWayland && scheme != 0) {
		followSystemScheme(settings)
	}
	// KWin prefers them too, but it draws title bars, with buttons where
	// KDE's layout puts GTK's. It alone offers its title bars' palette.
	var offers func(display ptr, global *byte) bool
	if b.onWayland && bind(libGDK, &offers, "gdk_wayland_display_query_registry") {
		b.onKWin = offers(display, cs("org_kde_kwin_server_decoration_palette_manager"))
		b.hasServerDecoration = offers(display, cs("org_kde_kwin_server_decoration_manager"))
	} else {
		b.hasServerDecoration = b.onWayland
	}
	b.setProgramIdentity()
	initCallbacks()
	// Something may have posted while GLib was loading: dispatch it.
	b.signalable.Store(true)
	b.Signal()
	return nil
}

// setProgramIdentity makes the app's Wayland app_id and X11 WM_CLASS the
// app's identifier, the id of its desktop entry. Desktops match a window to
// a .desktop by that id: the executable's name (the default) would leave
// windows unattached when the packaged entry is named after the identifier,
// and the portals must register under the same id the entry carries.
func (b *Backend) setProgramIdentity() {
	if b.identifier == "" {
		return
	}
	gSetPrgname(cs(b.identifier))
}

func (b *Backend) Run() error {
	b.running = true
	gIdleAddFull(0, readyCallback, 0, 0)
	b.loop = gMainLoopNew(0, false)
	gMainLoopRun(b.loop)
	gMainLoopUnref(b.loop)
	b.loop = 0
	b.running = false
	return nil
}

func (b *Backend) Quit() {
	// Dialogs and popups run nested main loops, which quitting the main
	// loop does not end: dismiss them so that Run can return.
	for _, m := range b.modals {
		m.dismiss()
	}
	for _, l := range b.quitLoops {
		gMainLoopQuit(l)
	}
	if b.loop != 0 {
		gMainLoopQuit(b.loop)
	}
}

// modal is a dialog the app waits on (runModal), which Quit dismisses.
type modal struct{ dismiss func() }

// runModal runs the main loop until done reports that a dialog was
// answered: GTK 4's dialogs answer asynchronously, and the platform's
// dialogs return their answer. Quit calls dismiss, which must answer the
// dialog.
func (b *Backend) runModal(done func() bool, dismiss func()) {
	b.modals = append(b.modals, modal{dismiss})
	defer func() { b.modals = b.modals[:len(b.modals)-1] }()
	for !done() {
		gMainContextIteration(0, true)
	}
}

func (b *Backend) Signal() {
	// Before Init is done, GLib may be bound and dispatchCallback still
	// unmade: g_idle_add_full rejects a nil function, and signaled would
	// stay set with nothing to clear it, so that no post ran again.
	if !b.signalable.Load() || !b.signaled.CompareAndSwap(false, true) {
		return
	}
	gIdleAddFull(0, dispatchCallback, 0, 0)
}

func (b *Backend) Step() { gMainContextIteration(0, true) }

func (b *Backend) Wake() {
	if gMainContextWakeup != nil {
		gMainContextWakeup(0)
	}
}

func (b *Backend) App() platform.AppController { return appController{b} }
func (b *Backend) Dialogs() platform.Dialogs   { return dialogs{b} }
func (b *Backend) Clipboard() platform.Clipboard {
	return clipboard{}
}
func (b *Backend) Shell() platform.Shell     { return shell{} }
func (b *Backend) Screen() platform.Screen   { return screen{} }
func (b *Backend) Theme() platform.Theme     { return theme{b} }
func (b *Backend) Power() platform.Power     { return power{b} }
func (b *Backend) Secrets() platform.Secrets { return secrets{} }

// Callbacks are created once; purego callbacks are never freed.
var (
	callbacksOnce    sync.Once
	readyCallback    ptr
	dispatchCallback ptr
)

func initCallbacks() {
	callbacksOnce.Do(func() {
		readyCallback = purego.NewCallback(func(data ptr) int32 {
			theBackend.h.Ready()
			return 0 // G_SOURCE_REMOVE
		})
		dispatchCallback = purego.NewCallback(func(data ptr) int32 {
			theBackend.signaled.Store(false)
			theBackend.h.Dispatch()
			return 0
		})
		initWindowCallbacks()
		initFlyoutCallbacks()
		initSurfaceCallbacks()
		initDownloadCallbacks()
		initAuthCallbacks()
		initContextMenuCallbacks()
		initFileChooserCallbacks()
		initMenuCallbacks()
		initSystemCallbacks()
		initClipboardCallbacks()
		initWebViewCallbacks()
	})
}

type appController struct{ b *Backend }

func (a appController) SetActivationPolicy(string) {}

func (a appController) AllowForeground() {}

func (a appController) WithActivationToken(token string, fn func()) { withActivationToken(token, fn) }

func (a appController) Activate() {
	for _, w := range a.b.windows {
		// A flyout's popover is no GtkWindow: it shows over its parent.
		if !w.closed && !w.popover && gtkWidgetGetVisible(w.win) {
			gtkWindowPresent(w.win)
			return
		}
	}
}

func (a appController) Hide() {
	for _, w := range a.b.windows {
		gtkWidgetSetVisible(w.win, false)
	}
}

func (a appController) Unhide() {
	for _, w := range a.b.windows {
		if w.closed || w.popover {
			continue // a flyout shows by showFlyout, where it is placed
		}
		gtkWidgetSetVisible(w.win, true)
	}
}

func (a appController) IsHidden() bool { return false }

// IsActive reports whether a window of the app has the keyboard.
func (a appController) IsActive() bool {
	for _, w := range a.b.windows {
		if !w.closed && w.isActive() {
			return true
		}
	}
	return false
}

func (a appController) SetBadge(label string) {
	a.b.launcher.badge = label
	a.b.updateLauncherEntry()
}

func (a appController) Badge() string { return a.b.launcher.badge }

func (a appController) Bounce(critical bool) int {
	for _, w := range a.b.windows {
		w.setUrgent(true)
	}
	return 1
}

func (a appController) CancelBounce(int) {
	for _, w := range a.b.windows {
		w.setUrgent(false)
	}
}

// SetDockMenu does nothing: there is no Dock.
func (a appController) SetDockMenu(*platform.Menu) {}

// SetDockIcon gives the app's icon to windows without one of their own.
func (a appController) SetDockIcon(png []byte) error {
	if png != nil {
		pix, err := pixbufFromPNG(png)
		if err != nil {
			return err
		}
		gObjectUnref(pix)
	}
	a.b.dockIcon = png
	for _, w := range a.b.windows {
		if w.icon == nil {
			w.applyIcon()
		}
	}
	return nil
}

func (a appController) ShowAboutPanel(o platform.AboutPanelOptions) {
	d := gtkAboutDialogNew()
	gtkAboutDialogSetProgramName(d, textCS(o.ApplicationName))
	version := o.ApplicationVersion
	if o.Version != "" {
		version += " (" + o.Version + ")"
	}
	gtkAboutDialogSetVersion(d, optCS(version))
	gtkAboutDialogSetCopyright(d, optCS(o.Copyright))
	gtkAboutDialogSetComments(d, optCS(o.Credits))
	gtkWindowSetHideOnClose(d, false)
	closed := false
	key := connectFunc(d, "destroy", func(ptr) { closed = true })
	defer handlers.drop(key)
	gtkWindowPresent(d)
	a.b.runModal(func() bool { return closed }, func() { gtkWindowDestroy(d) })
}

func (a appController) Package() (platform.PackageInfo, bool) { return platform.PackageInfo{}, false }

func (a appController) ClearBrowsingData(store platform.DataStore, types platform.SiteData, done func(error)) {
	// Web views of earlier runs kept their data on disk: WebKitGTK clears
	// it, loaded for that when no window has shown a web page yet.
	if webKit() != nil {
		done(nil) // no web view kept any data
		return
	}
	manager := webkitNetworkSessionGetWebsiteDataManager(networkSession(store))
	id := pending.add(func(source, res ptr) {
		var gerr ptr
		webkitWebsiteDataManagerClearFinish(source, res, &gerr)
		done(gErr(gerr))
	})
	webkitWebsiteDataManagerClear(manager, websiteDataTypes(types), 0, 0, cbAsyncReady, id)
}

func (a appController) AddRecentDocument(path string) error {
	uri := fileURI(path)
	if uri == "" {
		return fmt.Errorf("mygo: cannot record %q as a recent document", path)
	}
	// GTK records the item asynchronously, under the application name, so
	// a failure to write the list is not reported here.
	if !gtkRecentManagerAddItem(gtkRecentManagerGetDefault(), cs(uri)) {
		return fmt.Errorf("mygo: the recent files list refused %q", path)
	}
	return nil
}

// ClearRecentDocuments removes the items of the shared list that this
// application registered, including those of earlier runs, and leaves the
// other applications' items alone.
func (a appController) ClearRecentDocuments() error {
	m := gtkRecentManagerGetDefault()
	name := gGetApplicationName()
	if name == 0 {
		return nil
	}
	var uris []string
	list := gtkRecentManagerGetItems(m)
	for node := list; node != 0; node = field[ptr](node, 8) {
		info := field[ptr](node, 0)
		if gtkRecentInfoHasApplication(info, name) {
			uris = append(uris, goStr(gtkRecentInfoGetURI(info)))
		}
		gtkRecentInfoUnref(info)
	}
	gListFree(list)
	for _, uri := range uris {
		gtkRecentManagerRemoveItem(m, cs(uri), 0)
	}
	return nil
}

func (appController) SetJumpList(platform.JumpList) error { return nil }
