//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
)

var (
	cbThemeChanged    ptr
	cbMonitorsChanged ptr
	cbNotification    ptr
	cbPowerSignal     ptr
	cbNetworkChanged  ptr
)

func initSystemCallbacks() {
	cbThemeChanged = purego.NewCallback(func(a, b, data ptr) {
		if data == themeNameChanged {
			keepThemeColors()
			controlsThemeChanged()
		}
		theBackend.h.ThemeChanged()
	})
	// items-changed of the display's list of monitors.
	cbMonitorsChanged = purego.NewCallback(func(list ptr, position, removed, added uint32, data ptr) {
		theBackend.h.DisplaysChanged()
	})
	cbPortalSignal = purego.NewCallback(portalSignal)
	cbPowerSignal = purego.NewCallback(func(conn, sender, path, iface, signal, params, data ptr) {
		child := gVariantGetChildValue(params, 0)
		on := gVariantGetBoolean(child)
		gVariantUnref(child)
		event := map[bool]string{true: "lock-screen", false: "unlock-screen"}[on]
		if goStr(signal) == "PrepareForSleep" {
			event = map[bool]string{true: "suspend", false: "resume"}[on]
		}
		theBackend.h.PowerEvent(event)
	})
	cbNotification = purego.NewCallback(func(conn, sender, path, iface, signal, params, data ptr) {
		notificationSignal(goStr(signal), params)
	})
	// The network-changed signal of GNetworkMonitor (network.go).
	cbNetworkChanged = purego.NewCallback(func(monitor, available, data ptr) {
		theBackend.h.NetworkChanged(theBackend.Network().Status())
	})

	settings := gtkSettingsGetDefault()
	// Another theme, or the desktop's colors in it, may want the theme's
	// colors of the app's appearance back, or no longer (themecolors.go).
	connect(settings, "notify::gtk-theme-name", cbThemeChanged, themeNameChanged)
	connect(settings, "notify::gtk-font-name", cbThemeChanged, 0) // Theme.UIFont
	// Theme.FontRendering, from GTK 4.16, which has these settings.
	if gtkMinor >= 16 {
		connect(settings, "notify::gtk-font-rendering", cbThemeChanged, 0)
		connect(settings, "notify::gtk-hint-font-metrics", cbThemeChanged, 0)
	}
	// The button layout GTK 3 had where GTK 4 has close alone, before
	// any window or listener of the layout.
	followButtonLayout(settings)
	connect(settings, "notify::gtk-decoration-layout", cbDecorationLayout, 0)
	connect(settings, "notify::gtk-application-prefer-dark-theme", cbThemeChanged, 0)
	connect(settings, "notify::gtk-enable-animations", cbThemeChanged, 0) // Theme.Preferences
	connect(settings, "notify::gtk-overlay-scrolling", cbThemeChanged, 0) // Theme.Preferences
	watchPortalSettings()
	if d := gdkDisplayGetDefault(); d != 0 {
		connect(gdkDisplayGetMonitors(d), "items-changed", cbMonitorsChanged, 0)
		// The pointing devices (Theme.Preferences).
		if seat := gdkDisplayGetDefaultSeat(d); seat != 0 {
			connect(seat, "device-added", cbThemeChanged, 0)
			connect(seat, "device-removed", cbThemeChanged, 0)
		}
	}
}

// Pixbuf helpers.

func pixbufFromPNG(png []byte) (ptr, error) {
	if len(png) == 0 {
		return 0, errors.New("mygo: empty image")
	}
	loader := gdkPixbufLoaderNew()
	defer gObjectUnref(loader)
	var gerr ptr
	if !gdkPixbufLoaderWrite(loader, unsafe.Pointer(&png[0]), uintptr(len(png)), &gerr) {
		gdkPixbufLoaderClose(loader, nil)
		return 0, gErr(gerr)
	}
	if !gdkPixbufLoaderClose(loader, &gerr) {
		return 0, gErr(gerr)
	}
	pix := gdkPixbufLoaderGetPixbuf(loader)
	if pix == 0 {
		return 0, errors.New("mygo: invalid image")
	}
	return gObjectRef(pix), nil
}

// iconPixbuf returns a new pixbuf scaled down to at most box pixels on
// either side, keeping its aspect, or 0 if the image cannot be read.
func iconPixbuf(png []byte, box int) (pix ptr, w, h int32) {
	pix, err := pixbufFromPNG(png)
	if err != nil {
		return 0, 0, 0
	}
	w, h = gdkPixbufGetWidth(pix), gdkPixbufGetHeight(pix)
	if max(w, h) <= int32(box) {
		return pix, w, h
	}
	fw, fh := platform.FitIcon(int(w), int(h), box)
	const interpHyper = 3 // GDK_INTERP_HYPER, the finest when shrinking
	scaled := gdkPixbufScaleSimple(pix, int32(fw), int32(fh), interpHyper)
	gObjectUnref(pix)
	return scaled, int32(fw), int32(fh)
}

func pngFromPixbuf(pix ptr) []byte {
	var buf ptr
	var size uintptr
	if !gdkPixbufSaveToBufferv(pix, &buf, &size, cs("png"), 0, 0, nil) {
		return nil
	}
	out := append([]byte(nil), unsafe.Slice(*(**byte)(unsafe.Pointer(&buf)), size)...)
	gFree(buf)
	return out
}

// Shell.

type shell struct{}

// launch opens uri in its default application, with the display's launch
// context, which gives it startup notification or the activation token that
// lets it take the focus (GNOME shows an app that has none behind, and
// tells in a notification that it is ready), and moves it into a scope of
// its own (scope.go).
func launch(uri string) error {
	ctx := launchContext()
	defer gObjectUnref(ctx)
	var gerr ptr
	if !gAppInfoLaunchDefaultForURI(cs(uri), ctx, &gerr) {
		if gerr == 0 {
			return fmt.Errorf("mygo: cannot open %q", uri)
		}
		return gErr(gerr)
	}
	return nil
}

func fileURI(path string) string {
	f := gFileNewForPath(cs(path))
	defer gObjectUnref(f)
	return takeStr(gFileGetURI(f))
}

func (shell) OpenExternal(url string) error { return launch(url) }
func (shell) OpenPath(path string) error    { return launch(fileURI(path)) }

// FileManager selects items through org.freedesktop.FileManager1.
type FileManager struct{}

// Bound on the first RevealItem, on the main thread. Trays also use
// gDBusConnectionCall.
var (
	gDBusConnectionCallFinish func(conn, res ptr, err *ptr) ptr
	gDBusErrorGetRemoteError  func(err ptr) ptr
)

func (s FileManager) ShowItemInFolder(path string) {
	s.RevealItem(path, nil)
}

func (FileManager) RevealItem(path string, done func(error)) {
	s := shell{}
	const manager = "org.freedesktop.FileManager1"
	const object = "/org/freedesktop/FileManager1"
	conn, err := bus()
	if err != nil {
		err = openParent(path, err, s.OpenPath)
		if done != nil {
			done(err)
		}
		return
	}
	ctx, id := folderStartup()
	uris := arrayOf("s", []ptr{gVariantNewString(cs(fileURI(path)))})
	params := tuple(uris, gVariantNewString(cs(id)))
	failed := func() {
		if id != "" {
			gAppLaunchContextLaunchFailed(ctx, cs(id))
		}
	}
	// ShowItemInFolder waits for the reply and opens the folder on any
	// failure, including when the file manager refused the request.
	if done == nil {
		defer gObjectUnref(ctx)
		if reply, err := dbusCallOn(conn, manager, object, manager, "ShowItems", params, ""); err != nil {
			failed()
			_ = s.OpenPath(filepath.Dir(path))
		} else {
			gVariantUnref(reply)
		}
		return
	}
	if gDBusConnectionCallFinish == nil {
		mustBind(libGIO, &gDBusConnectionCall, "g_dbus_connection_call")
		mustBind(libGIO, &gDBusConnectionCallFinish, "g_dbus_connection_call_finish")
		mustBind(libGIO, &gDBusErrorGetRemoteError, "g_dbus_error_get_remote_error")
	}
	request := pending.add(func(conn, res ptr) {
		defer gObjectUnref(ctx)
		var gerr ptr
		if reply := gDBusConnectionCallFinish(conn, res, &gerr); reply != 0 {
			gVariantUnref(reply)
			done(nil)
			return
		}
		failed()
		if gerr == 0 {
			done(fmt.Errorf("mygo: cannot reveal %q", path))
			return
		}
		name := takeStr(gDBusErrorGetRemoteError(gerr))
		done(showItemsError(path, name, gErr(gerr), s.OpenPath))
	})
	// The default timeout (-1): a file manager started by D-Bus activation
	// can take seconds to answer, and the main thread does not wait on it.
	gDBusConnectionCall(conn, cs(manager), cs(object), cs(manager), cs("ShowItems"), params, 0, 0, -1, 0, cbAsyncReady, request)
}

// A desktop without FileManager1 can still open a folder. Do not hide
// other errors, such as access denied, behind a successful launch.
func showItemsError(path, name string, err error, open func(string) error) error {
	switch name {
	case "org.freedesktop.DBus.Error.ServiceUnknown", "org.freedesktop.DBus.Error.NameHasNoOwner",
		"org.freedesktop.DBus.Error.UnknownObject", "org.freedesktop.DBus.Error.UnknownInterface",
		"org.freedesktop.DBus.Error.UnknownMethod", "org.freedesktop.DBus.Error.NotSupported":
		return openParent(path, err, open)
	}
	return err
}

func openParent(path string, cause error, open func(string) error) error {
	if err := open(filepath.Dir(path)); err != nil {
		return fmt.Errorf("mygo: ShowItems: %w, opening parent folder: %w", cause, err)
	}
	return nil
}

// folderStartup returns a launch context of the display and the startup ID
// it gives the application that opens folders, which the file manager takes
// to show its window in front, as an X11 startup notification or a Wayland
// activation token; "" where no application opens folders.
func folderStartup() (ctx ptr, id string) {
	loadLaunch()
	ctx = gdkDisplayGetAppLaunchContext(gdkDisplayGetDefault())
	if info := gAppInfoGetDefaultForType(cs("inode/directory"), false); info != 0 {
		id = takeStr(gAppLaunchContextGetStartupID(ctx, info, 0))
		gObjectUnref(info)
	}
	return ctx, id
}

func (shell) TrashItem(path string) error {
	f := gFileNewForPath(cs(path))
	defer gObjectUnref(f)
	var gerr ptr
	if !gFileTrash(f, 0, &gerr) {
		return gErr(gerr)
	}
	return nil
}

func (shell) PreviewItem(string) error { return platform.ErrUnsupported }

func (shell) Beep() { gdkDisplayBeep(gdkDisplayGetDefault()) }

// Screen.

type screen struct{}

func (screen) Displays() []platform.Display {
	d := gdkDisplayGetDefault()
	if d == 0 {
		return nil
	}
	primary := primaryMonitor()
	monitors, release := listModel(gdkDisplayGetMonitors(d))
	defer release()
	out := make([]platform.Display, 0, len(monitors))
	for i, m := range monitors {
		var geo gdkRectangle
		gdkMonitorGetGeometry(m, &geo)
		work := workArea(m)
		out = append(out, platform.Display{
			ID:          int64(i),
			Label:       goStr(gdkMonitorGetModel(m)),
			Bounds:      platform.Rect{X: int(geo.X), Y: int(geo.Y), Width: int(geo.Width), Height: int(geo.Height)},
			WorkArea:    platform.Rect{X: int(work.X), Y: int(work.Y), Width: int(work.Width), Height: int(work.Height)},
			ScaleFactor: gdkMonitorGetScale(m),
			Primary:     m == primary || (primary == 0 && i == 0),
		})
	}
	// Primary first, like on other platforms.
	for i, disp := range out {
		if disp.Primary && i > 0 {
			out[0], out[i] = out[i], out[0]
			break
		}
	}
	return out
}

// workArea returns the part of a monitor windows go in: X11's window
// managers say it (_NET_WORKAREA), and Wayland's compositors keep it to
// themselves, where it is the whole monitor.
func workArea(m ptr) gdkRectangle {
	var r gdkRectangle
	if theBackend != nil && theBackend.onX11 {
		xlib.monitorWorkarea(m, &r)
		return r
	}
	gdkMonitorGetGeometry(m, &r)
	return r
}

// primaryMonitor returns the primary monitor, which X11 alone has, else
// the first; 0 without one. It has no reference of its own.
func primaryMonitor() ptr {
	d := gdkDisplayGetDefault()
	if d == 0 {
		return 0
	}
	if theBackend != nil && theBackend.onX11 {
		if m := xlib.primaryMonitor(d); m != 0 {
			return m
		}
	}
	monitors, release := listModel(gdkDisplayGetMonitors(d))
	defer release()
	if len(monitors) == 0 {
		return 0
	}
	return monitors[0] // the display's list keeps it
}

// monitorRects returns the geometry of every monitor on the default display.
func monitorRects() []platform.Rect {
	d := gdkDisplayGetDefault()
	if d == 0 {
		return nil
	}
	monitors, release := listModel(gdkDisplayGetMonitors(d))
	defer release()
	if len(monitors) == 0 {
		return nil
	}
	rects := make([]platform.Rect, 0, len(monitors))
	for _, m := range monitors {
		var g gdkRectangle
		gdkMonitorGetGeometry(m, &g)
		rects = append(rects, platform.Rect{X: int(g.X), Y: int(g.Y), Width: int(g.Width), Height: int(g.Height)})
	}
	return rects
}

// monitorAt returns the monitor at a point of the screen, or the primary
// one.
func monitorAt(x, y int) ptr {
	monitors, release := listModel(gdkDisplayGetMonitors(gdkDisplayGetDefault()))
	defer release()
	for _, m := range monitors {
		var g gdkRectangle
		gdkMonitorGetGeometry(m, &g)
		if x >= int(g.X) && y >= int(g.Y) && x < int(g.X+g.Width) && y < int(g.Y+g.Height) {
			return m
		}
	}
	return primaryMonitor()
}

// CursorPoint returns where the pointer is on the screen, which X11 alone
// tells: Wayland gives no app the pointer's position outside its windows.
func (screen) CursorPoint() platform.Point {
	if theBackend == nil || !theBackend.onX11 {
		return platform.Point{}
	}
	x, y, _ := xPointer()
	return platform.Point{X: int(x), Y: int(y)}
}

// Theme.

type theme struct{ b *Backend }

// gtkFontRenderingAutomatic is GTK_FONT_RENDERING_AUTOMATIC.
const gtkFontRenderingAutomatic = 0

// FontRendering returns the font options GTK gives its labels
// (gtk_widget's update_pango_context). From GTK 4.16, where
// gtk-font-rendering is automatic (its default), they are grayscale
// antialiasing, slight hinting and unhinted metrics, whatever the desktop
// says; where it is manual, and in GTK 4.14, they are the gtk-xft settings,
// which the desktop's settings daemon gives (XSETTINGS) or GDK's defaults
// (no hinting where hinting is off, and subpixel antialiasing where the
// screen's subpixels have an order), with metrics hinted as
// gtk-hint-font-metrics says, which GTK 4.14 does at scale 1 anyway.
func (theme) FontRendering() platform.FontRendering {
	settings := gtkSettingsGetDefault()
	if settings == 0 {
		return platform.FontRendering{}
	}
	hintMetrics := true
	if gtkMinor >= 16 {
		var mode, hint int32
		gObjectGetPtr(settings, cs("gtk-font-rendering"), unsafe.Pointer(&mode), 0)
		if mode == gtkFontRenderingAutomatic {
			return platform.FontRendering{Antialias: "gray", Hinting: "slight"}
		}
		gObjectGetPtr(settings, cs("gtk-hint-font-metrics"), unsafe.Pointer(&hint), 0)
		hintMetrics = hint != 0
	}
	var antialias, hinting int32
	var style, rgba ptr
	gObjectGetPtr(settings, cs("gtk-xft-antialias"), unsafe.Pointer(&antialias), 0)
	gObjectGetPtr(settings, cs("gtk-xft-hinting"), unsafe.Pointer(&hinting), 0)
	gObjectGetPtr(settings, cs("gtk-xft-hintstyle"), unsafe.Pointer(&style), 0)
	gObjectGetPtr(settings, cs("gtk-xft-rgba"), unsafe.Pointer(&rgba), 0)
	r := platform.FontRendering{HintMetrics: hintMetrics}
	switch hintStyle := takeStr(style); {
	case hinting == 0:
		r.Hinting = "none"
	case hinting == 1 && strings.HasPrefix(hintStyle, "hint"):
		switch h := strings.TrimPrefix(hintStyle, "hint"); h {
		case "none", "slight", "medium", "full":
			r.Hinting = h
		}
	}
	switch order := takeStr(rgba); order {
	case "rgb", "bgr", "vrgb", "vbgr":
		r.Subpixels = order
	}
	switch {
	case antialias == 0:
		r.Antialias = "none"
	case antialias == 1 && r.Subpixels != "":
		r.Antialias = "subpixel"
	case antialias == 1:
		r.Antialias = "gray"
	}
	return r
}

// UIFont returns the family of the font GTK apps show their interface
// in, gtk-font-name, such as "Cantarell 11" on GNOME, which the desktop's
// settings daemon or settings.ini gives; fontconfig knows only a default
// sans-serif.
func (theme) UIFont() string {
	var name ptr
	gObjectGetPtr(gtkSettingsGetDefault(), cs("gtk-font-name"), unsafe.Pointer(&name), 0)
	spec := takeStr(name)
	if spec == "" {
		return ""
	}
	var (
		fromString func(s *byte) ptr
		getFamily  func(d ptr) ptr
		free       func(d ptr)
	)
	pango, err := open("libpango-1.0.so.0")
	if err != nil || !bind(pango, &fromString, "pango_font_description_from_string") ||
		!bind(pango, &getFamily, "pango_font_description_get_family") || !bind(pango, &free, "pango_font_description_free") {
		return ""
	}
	desc := fromString(cs(spec))
	defer free(desc)
	return goStr(getFamily(desc))
}

// portalColorScheme reads the desktop wide preference (1 = dark, 2 =
// light, 0 = no preference) from the settings portal.
func portalColorScheme() (uint32, bool) {
	all, ok := portalSettings(appearanceSettings)
	if !ok {
		return 0, false
	}
	defer gVariantUnref(all)
	v := portalSetting(all, appearanceSettings, "color-scheme", "u")
	if v == 0 {
		return 0, false
	}
	defer gVariantUnref(v)
	return gVariantGetUint32(v), true
}

// doubleClick reads the double click as GTK's settings have it from the
// desktop.
func doubleClick() platform.DoubleClick {
	ms, distance := int32(400), int32(5) // GTK's defaults
	if settings := gtkSettingsGetDefault(); settings != 0 {
		gObjectGetPtr(settings, cs("gtk-double-click-time"), unsafe.Pointer(&ms), 0)
		gObjectGetPtr(settings, cs("gtk-double-click-distance"), unsafe.Pointer(&distance), 0)
	}
	return platform.DoubleClick{Time: time.Duration(ms) * time.Millisecond, DX: float64(distance), DY: float64(distance)}
}

// Preferences reads GTK's animations setting, the reduced motion, accent,
// contrast and text size the desktop portal gives, as GNOME's and KDE's
// do, and the seat's pointing devices.
func (t theme) Preferences() platform.Preferences {
	var p platform.Preferences
	p.Pointer, p.AnyPointer, p.NoHover, p.NoAnyHover = pointingDevices()
	settings := gtkSettingsGetDefault()
	animations := int32(1)
	gObjectGetPtr(settings, cs("gtk-enable-animations"), unsafe.Pointer(&animations), 0)
	p.ReduceMotion = animations == 0
	overlay := int32(1)
	gObjectGetPtr(settings, cs("gtk-overlay-scrolling"), unsafe.Pointer(&overlay), 0)
	p.AlwaysShowScrollbars = overlay == 0
	var name ptr
	gObjectGetPtr(settings, cs("gtk-theme-name"), unsafe.Pointer(&name), 0)
	p.HighContrast = strings.Contains(strings.ToLower(takeStr(name)), "highcontrast")
	all, ok := portalSettings(appearanceSettings, gnomeInterfaceSettings)
	if !ok {
		return p
	}
	defer gVariantUnref(all)
	// KDE's Instant animation speed reaches the portal, not GTK.
	p.ReduceMotion = p.ReduceMotion || portalReducesMotion(all)
	p.AlwaysShowScrollbars = p.AlwaysShowScrollbars || portalAlwaysShowsScrollbars(all)
	// The accent: red, green and blue between 0 and 1, others for none.
	if v := portalSetting(all, appearanceSettings, "accent-color", "(ddd)"); v != 0 {
		var rgb [3]float64
		in := true
		for i := range rgb {
			c := gVariantGetChildValue(v, uintptr(i))
			rgb[i] = gVariantGetDouble(c)
			gVariantUnref(c)
			in = in && rgb[i] >= 0 && rgb[i] <= 1
		}
		gVariantUnref(v)
		if in {
			b := func(f float64) uint8 { return uint8(f*255 + 0.5) }
			p.Accent = platform.Color{R: b(rgb[0]), G: b(rgb[1]), B: b(rgb[2]), A: 255}
		}
	}
	if v := portalSetting(all, appearanceSettings, "contrast", "u"); v != 0 {
		p.HighContrast = p.HighContrast || gVariantGetUint32(v) == 1
		gVariantUnref(v)
	}
	if v := portalSetting(all, gnomeInterfaceSettings, "text-scaling-factor", "d"); v != 0 {
		if s := gVariantGetDouble(v); s >= 0.5 && s <= 5 {
			p.TextScale = s
		}
		gVariantUnref(v)
	}
	return p
}

// portalReducesMotion tells whether the settings portalSettings read ask
// for less motion: the appearance's reduced-motion of 1, or, for portals
// without it, GNOME's animations turned off.
func portalReducesMotion(all ptr) bool {
	if v := portalSetting(all, appearanceSettings, "reduced-motion", "u"); v != 0 {
		defer gVariantUnref(v)
		if gVariantGetUint32(v) == 1 {
			return true
		}
	}
	if v := portalSetting(all, gnomeInterfaceSettings, "enable-animations", "b"); v != 0 {
		defer gVariantUnref(v)
		return !gVariantGetBoolean(v)
	}
	return false
}

// portalAlwaysShowsScrollbars tells whether GNOME's interface settings in
// the portal turn overlay scrolling off.
func portalAlwaysShowsScrollbars(all ptr) bool {
	if v := portalSetting(all, gnomeInterfaceSettings, "overlay-scrolling", "b"); v != 0 {
		defer gVariantUnref(v)
		return !gVariantGetBoolean(v)
	}
	return false
}

// GdkInputSource's sources of pointing devices, and GdkSeatCapabilities'
// of pointing.
const (
	sourceMouse       = 0
	sourcePen         = 1
	sourceTouchscreen = 3
	sourceTouchpad    = 4
	sourceTrackpoint  = 5
	seatAllPointing   = 7 // GDK_SEAT_CAPABILITY_ALL_POINTING
)

// pointingDevices returns how accurate the primary pointing device is and
// the most accurate of all, and whether they cannot hover, from the
// seat's devices as Chromium tells them: mice, touchpads, trackpoints and
// pens point finely and hover, touch screens coarsely, without hovering;
// the primary device is the finest. A seat that lists none, as a display
// GDK does not know, has a mouse's.
func pointingDevices() (primary, finest platform.PointerAccuracy, noHover, noneHover bool) {
	d := gdkDisplayGetDefault()
	if d == 0 {
		return
	}
	seat := gdkDisplayGetDefaultSeat(d)
	if seat == 0 {
		return
	}
	list := gdkSeatGetDevices(seat, seatAllPointing)
	if list == 0 {
		return
	}
	defer gListFree(list)
	fine, touch := false, false
	for node := list; node != 0; node = field[ptr](node, 8) {
		switch gdkDeviceGetSource(field[ptr](node, 0)) {
		case sourceMouse, sourcePen, sourceTouchpad, sourceTrackpoint:
			fine = true
		case sourceTouchscreen:
			touch = true
		}
	}
	switch {
	case fine:
		return platform.PointerFine, platform.PointerFine, false, false
	case touch:
		return platform.PointerCoarse, platform.PointerCoarse, true, true
	}
	return platform.PointerNone, platform.PointerNone, true, true
}

func (t theme) IsDark() bool {
	switch themeSource {
	case "light":
		return false
	case "dark":
		return true
	}
	settings := gtkSettingsGetDefault()
	var prefer int32
	gObjectGetPtr(settings, cs("gtk-application-prefer-dark-theme"), unsafe.Pointer(&prefer), 0)
	portal, ok := portalColorScheme()
	if dark, done := systemDark(portal, ok, interfaceColorScheme(settings), prefer); done {
		return dark
	}
	return strings.Contains(strings.ToLower(gtkThemeName(settings)), "dark")
}

// systemDark reports whether the desktop prefers dark where the
// settings portal or GTK's settings say: the portal's explicit
// preference (1 = dark, 2 = light) over GTK's, as KDE's launch order
// leaves gtk-application-prefer-dark-theme preferring dark where the
// portal reports prefer light (#3323); GTK's own where the portal says
// none; done false where the theme's name decides instead.
func systemDark(portal uint32, portalOK bool, gtkScheme, preferDark int32) (dark, done bool) {
	if portalOK {
		switch portal {
		case 1:
			return true, true
		case 2:
			return false, true
		}
	}
	switch gtkScheme {
	case colorSchemeDark:
		return true, true
	case colorSchemeLight:
		return false, true
	}
	if preferDark != 0 {
		return true, true
	}
	return false, false
}

var (
	// themeSource is the appearance SetSource was given last.
	themeSource string
	// lightTheme is true while SetSource("light") has put the light
	// variant in place of the desktop's dark theme.
	lightTheme bool
	// preferDarkSet is true while MyGo has put its own value in
	// gtk-application-prefer-dark-theme in place of the desktop's.
	preferDarkSet bool
)

func (t theme) SetSource(source string) {
	themeSource = source
	settings := gtkSettingsGetDefault()
	settingSource = true
	defer func() {
		settingSource = false
		keepThemeColors()
	}()
	// A theme named for its dark variant, as Ubuntu's Yaru-dark in dark
	// mode, keeps GTK and WebKitGTK's prefers-color-scheme dark whatever
	// gtk-application-prefer-dark-theme says: the light appearance takes
	// the theme of the name without the suffix (Yaru, or GTK's Adwaita
	// where there is none), and the others the desktop's theme again.
	if source != "light" && lightTheme {
		lightTheme = false
		gtkSettingsResetProperty(settings, cs("gtk-theme-name"))
	}
	if name := gtkThemeName(settings); source == "light" && !lightTheme && len(name) > 5 && strings.EqualFold(name[len(name)-5:], "-dark") {
		lightTheme = true
		gObjectSetStr(settings, cs("gtk-theme-name"), cs(name[:len(name)-5]), 0)
	}
	if source == "light" || source == "dark" {
		setPreferDark(settings, source == "dark")
	} else {
		followSystemScheme(settings)
	}
}

// followsSystem reports whether the app has not chosen an appearance, and
// so follows the desktop's.
func followsSystem() bool { return themeSource == "" || themeSource == "system" }

// followSystemScheme brings the desktop's color scheme to GTK: GTK reads
// its own settings, not always the settings portal's, where GNOME and KDE
// keep their dark style, and WebKitGTK takes pages' prefers-color-scheme
// from GTK's (#1120). Where the portal prefers dark or light, so does
// GTK; elsewhere GTK keeps the desktop's own settings, which may prefer
// dark or name a dark theme, as without the portal. It reports whether
// it changed GTK's setting, which then tells ThemeChanged.
func followSystemScheme(settings ptr) bool {
	if scheme, ok := portalColorScheme(); ok && (scheme == 1 || scheme == 2) {
		return setPreferDark(settings, scheme == 1)
	}
	if !preferDarkSet {
		return false
	}
	preferDarkSet = false
	// The color scheme first: WebKitGTK reads it as it hears of the
	// other.
	if hasColorScheme(settings) {
		gtkSettingsResetProperty(settings, cs(gtkColorScheme))
	}
	gtkSettingsResetProperty(settings, cs("gtk-application-prefer-dark-theme"))
	return true
}

// gtkColorScheme is GtkSettings' color scheme (GTK 4.20), which WebKitGTK
// takes pages' prefers-color-scheme from as it hears that
// gtk-application-prefer-dark-theme changed. Setting that, deprecated,
// sets the color scheme too, with a warning, but resetting it leaves the
// color scheme.
const gtkColorScheme = "gtk-interface-color-scheme"

// GtkInterfaceColorScheme's dark and light.
const colorSchemeDark, colorSchemeLight = 2, 3

var (
	gObjectClassFindProperty func(class ptr, name *byte) ptr
	gObjectNotify            func(obj ptr, name *byte)
)

// hasColorScheme reports whether GTK has gtk-interface-color-scheme.
func hasColorScheme(settings ptr) bool {
	if gObjectClassFindProperty == nil && !bind(libGObject, &gObjectClassFindProperty, "g_object_class_find_property") {
		return false
	}
	return gObjectClassFindProperty(field[ptr](settings, 0), cs(gtkColorScheme)) != 0 // G_OBJECT_GET_CLASS
}

// setColorScheme sets gtk-interface-color-scheme, and tells WebKitGTK,
// which hears of gtk-application-prefer-dark-theme alone. WebKitGTK
// before 2.54 also reads that alone, which then takes the scheme too.
func setColorScheme(settings ptr, scheme int32) bool {
	if gObjectNotify == nil && !bind(libGObject, &gObjectNotify, "g_object_notify") {
		return false
	}
	if webKitReadsPreferDark() {
		gObjectSetBool(settings, cs("gtk-application-prefer-dark-theme"), scheme == colorSchemeDark, 0)
	}
	gObjectSetInt(settings, cs(gtkColorScheme), scheme, 0)
	gObjectNotify(settings, cs("gtk-application-prefer-dark-theme"))
	return true
}

var webkitGetMinorVersion func() uint32

// webKitMinorVersion gives the minor version of the WebKitGTK loaded, and
// whether it is known.
func webKitMinorVersion() (uint32, bool) {
	if !webKitLoaded.Load() {
		return 0, false
	}
	if webkitGetMinorVersion == nil && !bind(libWebKit, &webkitGetMinorVersion, "webkit_get_minor_version") {
		return 0, false
	}
	return webkitGetMinorVersion(), true
}

// webKitReadsPreferDark reports whether the WebKitGTK loaded takes pages'
// prefers-color-scheme from gtk-application-prefer-dark-theme alone, not
// from GTK 4.20's color scheme, as before 2.54.
func webKitReadsPreferDark() bool {
	if !webKitLoaded.Load() {
		return false
	}
	minor, ok := webKitMinorVersion()
	return !ok || minor < 54
}

// colorSchemeToWebKit gives a WebKitGTK loaded after the app set its
// appearance that appearance, where it reads it from
// gtk-application-prefer-dark-theme alone.
func colorSchemeToWebKit() {
	settings := gtkSettingsGetDefault()
	if !preferDarkSet || !hasColorScheme(settings) || !webKitReadsPreferDark() {
		return
	}
	// Setting the old setting sets the scheme too: the scheme again after.
	scheme := interfaceColorScheme(settings)
	gObjectSetBool(settings, cs("gtk-application-prefer-dark-theme"), scheme == colorSchemeDark, 0)
	gObjectSetInt(settings, cs(gtkColorScheme), scheme, 0)
}

// interfaceColorScheme returns gtk-interface-color-scheme, 0 without it.
func interfaceColorScheme(settings ptr) int32 {
	var scheme int32
	if hasColorScheme(settings) {
		gObjectGetPtr(settings, cs(gtkColorScheme), unsafe.Pointer(&scheme), 0)
	}
	return scheme
}

// setPreferDark sets gtk-application-prefer-dark-theme, only when it
// changes: GTK tells ThemeChanged at every write, and apps may set the
// source again from Theme.OnUpdated. It reports whether it wrote.
func setPreferDark(settings ptr, dark bool) bool {
	if hasColorScheme(settings) {
		// GTK 4.20 on: its color scheme, the deprecated setting aside.
		scheme := int32(colorSchemeLight)
		if dark {
			scheme = colorSchemeDark
		}
		if interfaceColorScheme(settings) == scheme {
			return false
		}
		if setColorScheme(settings, scheme) {
			preferDarkSet = true
			return true
		}
	}
	var prefer int32
	gObjectGetPtr(settings, cs("gtk-application-prefer-dark-theme"), unsafe.Pointer(&prefer), 0)
	if (prefer != 0) == dark {
		return false
	}
	preferDarkSet = true
	gObjectSetBool(settings, cs("gtk-application-prefer-dark-theme"), dark, 0)
	return true
}

// gtkThemeName returns the name of GTK's theme.
func gtkThemeName(settings ptr) string {
	var name ptr
	gObjectGetPtr(settings, cs("gtk-theme-name"), unsafe.Pointer(&name), 0)
	return takeStr(name)
}

// D-Bus helpers.

var sessionBus ptr

func bus() (ptr, error) {
	if sessionBus != 0 {
		return sessionBus, nil
	}
	var gerr ptr
	conn := gBusGetSync(2, 0, &gerr) // G_BUS_TYPE_SESSION
	if conn == 0 {
		return 0, gErr(gerr)
	}
	sessionBus = conn
	return conn, nil
}

func tuple(children ...ptr) ptr {
	return gVariantNewTuple(unsafe.Pointer(&children[0]), uintptr(len(children)))
}

func dbusCall(name, path, iface, method string, params ptr, replyType string) (ptr, error) {
	conn, err := bus()
	if err != nil {
		return 0, err
	}
	var rt ptr
	if replyType != "" {
		// The call only reads it.
		rt = gVariantTypeNew(cs(replyType))
		defer gVariantTypeFree(rt)
	}
	var gerr ptr
	res := gDBusConnectionCallSync(conn, cs(name), cs(path), cs(iface), cs(method), params, rt, 0, 3000, 0, &gerr)
	if res == 0 {
		return 0, gErr(gerr)
	}
	return res, nil
}

// updateLauncherEntry shows the progress and badge count on the app's
// launcher entry with the Unity launcher API, which the docks of KDE Plasma
// and Ubuntu, Dash to Dock and Plank implement. They find the app by its
// desktop entry.
func (b *Backend) updateLauncherEntry() {
	conn, err := bus()
	if err != nil {
		return
	}
	l := &b.launcher
	count, _ := strconv.Atoi(l.badge)
	entry := func(key string, v ptr) ptr {
		return gVariantNewDictEntry(gVariantNewString(cs(key)), gVariantNewVariant(v))
	}
	props := []ptr{
		entry("progress", gVariantNewDouble(l.progress)),
		entry("progress-visible", gVariantNewBoolean(l.showing)),
		entry("count", gVariantNewInt64(int64(count))),
		entry("count-visible", gVariantNewBoolean(count > 0)),
	}
	id := desktopEntryID()
	params := tuple(gVariantNewString(cs("application://"+id)), gVariantNewArray(0, unsafe.Pointer(&props[0]), uintptr(len(props))))
	h := fnv.New32a()
	h.Write([]byte(id))
	path := fmt.Sprintf("/com/canonical/unity/launcherentry/%d", h.Sum32())
	var gerr ptr
	if !gDBusConnectionEmitSignal(conn, nil, cs(path), cs("com.canonical.Unity.LauncherEntry"), cs("Update"), params, &gerr) {
		_ = gErr(gerr)
	}
}

// desktopEntryID is the file name of the app's desktop entry: the one it
// was launched from, else the one named after the app's identifier (the
// reverse-DNS id the portals and launchers key apps by), else the one
// named after the program (Init), as `mygo build` names its own.
func desktopEntryID() string {
	for _, env := range []string{"GIO_LAUNCHED_DESKTOP_FILE", "BAMF_DESKTOP_FILE_HINT"} {
		if p := os.Getenv(env); p != "" {
			return filepath.Base(p)
		}
	}
	if theBackend != nil && theBackend.identifier != "" {
		return desktopName(theBackend.identifier) + ".desktop"
	}
	return goStr(gGetPrgname()) + ".desktop"
}

// Notifications (org.freedesktop.Notifications).

var (
	notifications      = map[uint32]string{}
	notifyDBusIDs      = map[string]uint32{}
	notificationTokens = map[uint32]string{}
	// notificationActions are the actions of the notifications that have
	// any, by the server's ID.
	notificationActions = map[uint32][]platform.NotificationAction{}
	notifySubscribed    bool
	// closeNotification asks the server to close a notification (a
	// variable, for tests).
	closeNotification = func(dbusID uint32) {
		if res, err := dbusCall("org.freedesktop.Notifications", "/org/freedesktop/Notifications", "org.freedesktop.Notifications", "CloseNotification", tuple(gVariantNewUint32(dbusID)), ""); err == nil {
			gVariantUnref(res)
		}
	}
)

// notifyActionPrefix starts the keys of a notification's actions on the
// bus, which keeps an action's ID apart from "default", the click's key.
const notifyActionPrefix = "mygo-action:"

// notifyActions returns the action list of Notify: keys and labels in
// turn, "default" first, which the server invokes on a click on the
// notification, then the notification's actions, whose keys
// notifyActionPrefix starts.
func notifyActions(actions []platform.NotificationAction) []string {
	list := []string{"default", "Open"}
	for _, a := range actions {
		list = append(list, notifyActionPrefix+a.ID, a.Title)
	}
	return list
}

// notificationSignal handles the signals of the notifications daemon:
// ActivationToken, which the spec sends just before ActionInvoked, holds
// the token to present the window with as the action is invoked, which
// Mutter's focus-stealing prevention refuses to present without (#2907),
// as the tray's click does; ActionInvoked is a click on the notification,
// or with the key of one of its actions the user's tap of that, which
// presents the window with the token only for a Foreground action. The
// notification is gone after an action: MyGo closes it, as servers need
// not, before the app hears of it, so that a notification the app shows
// with the same ID in its listener stays.
func notificationSignal(signal string, params ptr) {
	switch signal {
	case "ActivationToken":
		child := gVariantGetChildValue(params, 0)
		dbusID := gVariantGetUint32(child)
		gVariantUnref(child)
		child = gVariantGetChildValue(params, 1)
		token := goStr(gVariantGetString(child, nil))
		gVariantUnref(child)
		if _, ok := notifications[dbusID]; ok {
			notificationTokens[dbusID] = token
		}
	case "ActionInvoked":
		child := gVariantGetChildValue(params, 0)
		dbusID := gVariantGetUint32(child)
		gVariantUnref(child)
		id, ok := notifications[dbusID]
		if !ok {
			return
		}
		child = gVariantGetChildValue(params, 1)
		key := goStr(gVariantGetString(child, nil))
		gVariantUnref(child)
		token := notificationTokens[dbusID]
		delete(notificationTokens, dbusID)
		action, isAction := strings.CutPrefix(key, notifyActionPrefix)
		if !isAction {
			withActivationToken(token, func() { theBackend.h.NotificationClicked(id) })
			return
		}
		i := slices.IndexFunc(notificationActions[dbusID], func(a platform.NotificationAction) bool { return a.ID == action })
		foreground := i >= 0 && notificationActions[dbusID][i].Foreground
		theBackend.RemoveNotification(id)
		if !foreground {
			token = ""
		}
		withActivationToken(token, func() { theBackend.h.NotificationAction(id, action) })
	}
}

func (b *Backend) NotificationsSupported() bool {
	_, err := bus()
	return err == nil
}

// WebViewAvailable reports whether a window showing a web page can have
// one: WebKitGTK, JavaScriptCore and libsoup, which it needs. Windows
// showing native UI need GTK alone, so an app whose windows all do runs
// without them. Loading the libraries is as much as can be known before a
// page loads.
func (b *Backend) WebViewAvailable() bool { return webKit() == nil }

func (b *Backend) ShowNotification(n *platform.Notification, done func(error)) {
	done(b.showNotification(n))
}

func (b *Backend) showNotification(n *platform.Notification) error {
	conn, err := bus()
	if err != nil {
		return fmt.Errorf("mygo: notifications need a D-Bus session: %w", err)
	}
	if !notifySubscribed {
		notifySubscribed = true
		gDBusConnectionSignalSubscribe(conn, cs("org.freedesktop.Notifications"), cs("org.freedesktop.Notifications"),
			cs("ActionInvoked"), cs("/org/freedesktop/Notifications"), nil, 0, cbNotification, 0, 0)
		gDBusConnectionSignalSubscribe(conn, cs("org.freedesktop.Notifications"), cs("org.freedesktop.Notifications"),
			cs("ActivationToken"), cs("/org/freedesktop/Notifications"), nil, 0, cbNotification, 0, 0)
	}
	var actions []ptr
	for _, s := range notifyActions(n.Actions) {
		actions = append(actions, gVariantNewString(cs(s)))
	}
	var hints []ptr
	if n.Silent {
		hints = append(hints, gVariantNewDictEntry(gVariantNewString(cs("suppress-sound")), gVariantNewVariant(gVariantNewBoolean(true))))
	}
	if len(n.Image) > 0 && notificationImageHint != nil {
		if hint := notificationImageHint(n.Image); hint != 0 {
			hints = append(hints, hint)
		}
	}
	hintArray := vardict(hints...)
	params := tuple(
		gVariantNewString(cs(appName())),
		gVariantNewUint32(notifyDBusIDs[n.ID]),
		gVariantNewString(cs("")),
		gVariantNewString(cs(n.Title)),
		gVariantNewString(cs(notificationBody(n))),
		gVariantNewArray(0, unsafe.Pointer(&actions[0]), uintptr(len(actions))),
		hintArray,
		gVariantNewInt32(-1),
	)
	res, err := dbusCall("org.freedesktop.Notifications", "/org/freedesktop/Notifications", "org.freedesktop.Notifications", "Notify", params, "(u)")
	if err != nil {
		return err
	}
	child := gVariantGetChildValue(res, 0)
	dbusID := gVariantGetUint32(child)
	gVariantUnref(child)
	gVariantUnref(res)
	notifications[dbusID] = n.ID
	notifyDBusIDs[n.ID] = dbusID
	if len(n.Actions) > 0 {
		notificationActions[dbusID] = slices.Clone(n.Actions)
	} else {
		delete(notificationActions, dbusID)
	}
	return nil
}

// bodyEscaper escapes the characters that have a meaning in markup.
var bodyEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// notificationBody returns Notify's body: the notification's subtitle and
// text, shown as they are. A server with the capability "body-markup" reads
// the body as markup, and may drop what is none, so it gets them escaped;
// one without it would show the escapes. It is asked each time there is
// something to escape, as another may have taken its place.
func notificationBody(n *platform.Notification) string {
	body := n.Body
	if n.Subtitle != "" {
		body = n.Subtitle + "\n" + body
	}
	if !strings.ContainsAny(body, "&<>") {
		return body
	}
	res, err := dbusCall("org.freedesktop.Notifications", "/org/freedesktop/Notifications", "org.freedesktop.Notifications", "GetCapabilities", 0, "(as)")
	if err != nil {
		return body
	}
	defer gVariantUnref(res)
	if slices.Contains(childStrings(res, 0), "body-markup") {
		body = bodyEscaper.Replace(body)
	}
	return body
}

func (b *Backend) RemoveNotification(id string) {
	dbusID, ok := notifyDBusIDs[id]
	if !ok {
		return
	}
	delete(notifyDBusIDs, id)
	delete(notifications, dbusID)
	delete(notificationTokens, dbusID)
	delete(notificationActions, dbusID)
	closeNotification(dbusID)
}

func (b *Backend) RemoveAllNotifications() {
	for id := range notifyDBusIDs {
		b.RemoveNotification(id)
	}
}

func appName() string {
	if theBackend.name != "" {
		return theBackend.name
	}
	return "MyGo"
}
