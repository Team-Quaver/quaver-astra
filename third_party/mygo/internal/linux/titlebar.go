//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"os"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/bridge"
	"github.com/egoist/mygo/internal/platform"
)

// A window with a hidden title bar has no decorations, as a frameless one,
// and the outer pixels of its page resize it. GTK's own title buttons go
// over the page, in an overlay: a header bar for each side of the desktop's
// button layout (gtk-decoration-layout) that has buttons, with its
// background cleared, holding GtkWindowControls as its title. They look and act as the buttons of the desktop's
// header bars do, and only those the layout names show: GNOME, KDE and Xfce
// keep it in step with their window managers, and users of tiling window
// managers empty it to have none.
//
// A tiling Wayland compositor that decorates windows itself gets no buttons
// at all. Hyprland and Sway say so with the default mode of
// org_kde_kwin_server_decoration_manager. A tiling compositor, which draws
// no buttons, wants none, whatever the button layout says: GTK reads it
// from GNOME's settings on Wayland, and their default shows close. KWin
// says so too, but it draws title bars, and KDE keeps the layout in step
// with its own: there the window decorates itself and has GTK's buttons,
// as on GNOME, rather than KWin's title bar over its page. KWin is told by
// org_kde_kwin_server_decoration_palette_manager, which only it offers.
//
// Stacking compositors besides KWin prefer server-side decorations too,
// such as Xfce's xfwl4 and labwc (#4120), but they decorate only the
// windows that ask for it, and GTK 4 asks nothing for a window without
// decorations: without GTK's buttons, such a window had none. They tell
// themselves apart by what their windows can do (xdg_toplevel's
// wm_capabilities, GTK 4.20): a window menu or minimizing, which stacking
// window managers offer and tiling ones do not (Sway offers full screen
// alone, Hyprland full screen and maximizing). Once a window hears of
// either, the compositor stacks windows, and hidden title bars have GTK's
// buttons, as on GNOME and KDE. It comes before the first configure, so a
// window's first frame already has them.

// controlsCSS clears the bars around the buttons. With TitleBarHeight, the
// bars take that height instead of the theme's.
const controlsCSS = `headerbar.mygo-window-controls { background: none; border: none; box-shadow: none; }
headerbar.mygo-window-controls.mygo-sized { min-height: 0; }`

// GtkOrientation, for gtk_widget_measure.
const gtkOrientationHorizontal, gtkOrientationVertical = 0, 1

// windowControls are the title buttons of a window with a hidden title bar.
type windowControls struct {
	overlay ptr    // GtkOverlay of the web view and the bars
	bars    [2]ptr // the header bars at the start and the end, or 0
	buttons [2]ptr // their GtkWindowControls
	room    platform.TitleBar
}

// newControls puts an overlay, whose bars hold the title buttons, where the
// content goes. It comes before the web view, whose first page is told the
// room the buttons take.
func (w *window) newControls() {
	styleOnce(controlsCSS)
	w.controls = &windowControls{overlay: gtkOverlayNew()}
	gtkWidgetSetVexpand(w.controls.overlay, true)
	gtkWidgetSetHexpand(w.controls.overlay, true)
	// In the window before the bars: a header bar shows window buttons
	// only inside one.
	gtkBoxAppend(w.box, w.controls.overlay)
	w.layoutControls()
}

// layoutControls gives the bars the buttons of the desktop's layout: GTK
// shows maximize when the window is resizable and close when it is
// deletable, and filterWindowButtons omits minimize and maximize when the
// window's capabilities disable them.
func (w *window) layoutControls() {
	c := w.controls
	start, end := buttonLayout()
	if w.b.compositorTiles() {
		start, end = "", ""
	} else {
		minOK, maxOK := w.IsMinimizable(), w.IsMaximizable()
		start = filterWindowButtons(start, minOK, maxOK)
		end = filterWindowButtons(end, minOK, maxOK)
	}
	for side, buttons := range [2]string{start, end} {
		bar := c.bars[side]
		if buttons == "" {
			if bar != 0 {
				gtkOverlayRemoveOverlay(c.overlay, bar)
				c.bars[side], c.buttons[side] = 0, 0
			}
			continue
		}
		if bar == 0 {
			bar, c.buttons[side] = w.newControlsBar(side)
			c.bars[side] = bar
		}
		layout := buttons + ":"
		if side == 1 {
			layout = ":" + buttons
		}
		// Also rebuilds the buttons for the window's state.
		gtkWindowControlsSetDecorationLayout(c.buttons[side], cs(layout))
		gtkWidgetSetVisible(bar, w.state&stateFullscreen == 0)
	}
	w.measureControls()
}

// newControlsBar returns a header bar holding the window buttons of a side,
// and its GtkWindowControls.
func (w *window) newControlsBar(side int) (bar, controls ptr) {
	bar = gtkHeaderBarNew()
	// The buttons are the bar's title, not its own title buttons: its
	// center box, which keeps a title centered, asks as much room on the
	// side of the title it has nothing on as on the side of its buttons,
	// and the window's title would take room nothing shows it in here —
	// the page, told the bar's room, would keep clear of them, a gap
	// before the buttons it cannot see, over a strip that took the title
	// bar's clicks for its own. The window's controls look as the bar's
	// own do: the theme styles them under the bar wherever they are.
	gtkHeaderBarSetShowTitleButtons(bar, false)
	controls = gtkWindowControlsNew(int32(side)) // GTK_PACK_START, GTK_PACK_END
	gtkHeaderBarSetTitleWidget(bar, controls)
	gtkWidgetAddCSSClass(bar, cs("mygo-window-controls"))
	// The class of the window's title bar, which gtk_window_set_titlebar
	// gives GTK's own: themes style their buttons under it. Breeze's
	// pictures of hovered and pressed buttons outrank its rule that clears
	// the backgrounds of hovered buttons in header bars only there, and
	// without it the button under the pointer showed nothing (#3713).
	// MyGo's sheet, at the application's priority, still clears the bar.
	gtkWidgetAddCSSClass(bar, cs("titlebar"))
	if h := w.opts.TitleBarHeight; h > 0 {
		gtkWidgetAddCSSClass(bar, cs("mygo-sized"))
		gtkWidgetAddCSSClass(bar, cs(controlsClassForHeight(h)))
		applyControlsHeightCSS(h)
		width, height := controlsSizeRequest(h)
		gtkWidgetSetSizeRequest(bar, width, height)
	}
	const alignStart, alignEnd = 1, 2
	align := int32(alignEnd)
	if side == 0 {
		align = alignStart
	}
	gtkWidgetSetHalign(bar, align)
	gtkWidgetSetValign(bar, alignStart)
	gtkOverlayAddOverlay(w.controls.overlay, bar)
	return bar, controls
}

// measureControls takes note of the room the bars take, their natural
// sizes, which the overlay gives them as they align to its corners, and
// tells the core when it changed.
func (w *window) measureControls() {
	c := w.controls
	room := platform.TitleBar{Height: w.opts.TitleBarHeight}
	for side, bar := range c.bars {
		if bar == 0 {
			continue
		}
		var minimum, width, height, buttons int32
		gtkWidgetMeasure(bar, gtkOrientationHorizontal, -1, &minimum, &width, nil, nil)
		gtkWidgetMeasure(bar, gtkOrientationVertical, width, &minimum, &height, nil, nil)
		gtkWidgetMeasure(c.buttons[side], gtkOrientationHorizontal, -1, &minimum, &buttons, nil, nil)
		// The bar centers the buttons, its title, in its padding.
		inset := int(max(width-buttons, 0) / 2)
		if side == 0 {
			room.Left, room.ControlsLeft = int(width), inset
		} else {
			room.Right, room.ControlsRight = int(width), inset
		}
		if w.opts.TitleBarHeight == 0 {
			room.Height = max(room.Height, int(height))
		}
	}
	// The bars, which hold the buttons, take the title bar's height.
	if room.Left > 0 || room.Right > 0 {
		room.Bottom = room.Height
	}
	if room != c.room {
		c.room = room
		w.h.TitleBarChanged()
	}
}

// fullScreenChanged hides the buttons in full screen, and shows them after.
func (w *window) fullScreenChanged() {
	for _, bar := range w.controls.bars {
		if bar != 0 {
			gtkWidgetSetVisible(bar, w.state&stateFullscreen == 0)
		}
	}
	w.h.TitleBarChanged()
}

func (w *window) TitleBar() platform.TitleBar {
	if w.controls == nil || w.state&stateFullscreen != 0 {
		return platform.TitleBar{}
	}
	return w.controls.room
}

// titleBarScript tells the first page the room of the title buttons, at
// document start.
func (w *window) titleBarScript() string { return bridge.TitleBarScript(w.TitleBar(), w.opts.Zoom) }

// buttonLayout returns the window buttons that gtk-decoration-layout puts at
// the start and at the end of a title bar, such as "close,minimize" and
// "minimize,maximize,close", without the icon and menu it may name.
func buttonLayout() (start, end string) {
	before, after, _ := strings.Cut(decorationLayout(gtkSettingsGetDefault()), ":")
	return windowButtons(before), windowButtons(after)
}

// prefersServerDecorations reports a Wayland compositor besides KWin that
// decorates the windows GTK does not (serverDecorates): a tiling one, or a
// stacking one that decorates only the windows that ask for it.
func (b *Backend) prefersServerDecorations() bool {
	if !b.onWayland || b.onKWin || !b.hasServerDecoration {
		return false
	}
	if !b.decorationsChecked {
		b.decorationsChecked = true
		b.compositorDecorates = serverDecorates()
	}
	return b.compositorDecorates
}

// compositorTiles reports a tiling compositor that decorates windows
// itself, whose hidden title bars have no buttons: one that prefers
// server-side decorations, and has offered no window of the app a window
// menu or minimizing.
func (b *Backend) compositorTiles() bool {
	return !b.compositorStacks && b.prefersServerDecorations()
}

// GdkToplevelCapabilities that stacking window managers offer and tiling
// ones do not: a window menu, and minimizing.
const (
	gdkToplevelCapabilitiesWindowMenu = 1 << 3
	gdkToplevelCapabilitiesMinimize   = 1 << 6
)

// gdkToplevelGetCapabilities is GTK 4.20's, nil before.
var gdkToplevelGetCapabilities func(toplevel ptr) uint32

// watchCapabilities hears what the compositor lets a window's surface do,
// where it prefers server-side decorations and has not yet shown it stacks
// windows (compositorTiles).
func (w *window) watchCapabilities(surface ptr) {
	b := w.b
	if b.compositorStacks || !b.onWayland || b.onKWin || !b.hasServerDecoration {
		return
	}
	if !b.capabilitiesBound {
		b.capabilitiesBound = true
		if !bind(libGDK, &gdkToplevelGetCapabilities, "gdk_toplevel_get_capabilities") {
			gdkToplevelGetCapabilities = nil
		}
	}
	if gdkToplevelGetCapabilities == nil {
		return
	}
	// The notify signal's handlers take the object, its GParamSpec and
	// the user data, as connectInt's do.
	connectInt(surface, "notify::capabilities", func(int32) {
		if !w.closed {
			b.capabilitiesChanged(gdkToplevelGetCapabilities(surface))
		}
	})
}

// capabilitiesChanged takes note of what the compositor lets a window do:
// a window menu or minimizing tells a stacking compositor, whose hidden
// title bars then have GTK's buttons.
func (b *Backend) capabilitiesChanged(capabilities uint32) {
	if b.compositorStacks || capabilities&(gdkToplevelCapabilitiesWindowMenu|gdkToplevelCapabilitiesMinimize) == 0 {
		return
	}
	b.compositorStacks = true
	if !b.prefersServerDecorations() {
		return // the buttons were there already
	}
	for _, w := range b.windows {
		if w.controls != nil && !w.closed {
			w.layoutControls()
		}
	}
	// Theme.WindowButtons too.
	b.h.ThemeChanged()
}

// WindowButtons returns the buttons of the desktop's layout, none where a
// tiling compositor decorates windows itself (platform.WindowButtonsBackend).
func (b *Backend) WindowButtons() (start, end []string) {
	if b.compositorTiles() {
		return nil, nil
	}
	s, e := buttonLayout()
	split := func(side string) []string {
		if side == "" {
			return nil
		}
		return strings.Split(side, ",")
	}
	return split(s), split(e)
}

func windowButtons(side string) string {
	var kept []string
	for b := range strings.SplitSeq(side, ",") {
		switch b = strings.TrimSpace(b); b {
		case "minimize", "maximize", "close":
			kept = append(kept, b)
		}
	}
	return strings.Join(kept, ",")
}

// filterWindowButtons omits minimize or maximize from a side's button list
// when the corresponding window capability is disabled.
func filterWindowButtons(buttons string, minimizable, maximizable bool) string {
	if buttons == "" || (minimizable && maximizable) {
		return buttons
	}
	var kept []string
	for b := range strings.SplitSeq(buttons, ",") {
		if b == "minimize" && !minimizable || b == "maximize" && !maximizable {
			continue
		}
		kept = append(kept, b)
	}
	return strings.Join(kept, ",")
}

// On Wayland, GTK 4 takes the button layout from the desktop's settings
// portal alone, and falls back to "menu:close" when the portal names none,
// as COSMIC's does: windows would show close alone there. GTK 3 read it
// from GNOME's settings (org.gnome.desktop.wm.preferences button-layout)
// outside a sandbox, and fell back to all three buttons, and so did MyGo
// before GTK 4. followButtonLayout does as GTK 3 did when the portal names
// none, for every title bar of GTK's: it sets gtk-decoration-layout, and
// sets it again when GNOME's settings change.

// gdkFallbackLayout is the button layout GTK 4 has on Wayland when the
// settings portal names none.
const gdkFallbackLayout = "menu:close"

// gtk3FallbackLayout is GtkSettings' default, which GTK 3 had without
// GNOME's settings or the portal's.
const gtk3FallbackLayout = "menu:minimize,maximize,close"

// The settings that name the button layout: GNOME's, and the portal's own.
const (
	wmSettings        = "org.gnome.desktop.wm.preferences"
	wmButtonLayout    = "button-layout"
	buttonPlacement   = "button-placement"
	buttonPlacementOf = "(asas)"
)

var (
	gSettingsSchemaSourceGetDefault func() ptr
	gSettingsSchemaSourceLookup     func(source ptr, id *byte, recursive bool) ptr
	gSettingsSchemaHasKey           func(schema ptr, name *byte) bool
	gSettingsSchemaUnref            func(schema ptr)
	gSettingsNewFull                func(schema, backend ptr, path *byte) ptr
	gSettingsGetString              func(settings ptr, key *byte) ptr

	// wmPreferences are GNOME's window manager settings that
	// followButtonLayout follows, and cbButtonLayout hears them change.
	wmPreferences  ptr
	cbButtonLayout ptr
)

// followButtonLayout gives GTK the button layout GTK 3 had where GTK 4
// fell back to close alone, on Wayland.
func followButtonLayout(settings ptr) {
	if !theBackend.onWayland || decorationLayout(settings) != gdkFallbackLayout || portalNamesButtonLayout() {
		return
	}
	layout := gtk3FallbackLayout
	// GTK 3 took the portal's in a sandbox, where GNOME's settings are the
	// sandbox's own.
	if _, err := os.Stat("/.flatpak-info"); err != nil {
		if wm := openWMPreferences(); wm != 0 {
			wmPreferences = wm
			layout = gtkButtonLayout(takeStr(gSettingsGetString(wm, cs(wmButtonLayout))))
			if cbButtonLayout == 0 {
				cbButtonLayout = purego.NewCallback(func(wm, key, data ptr) {
					layout := gtkButtonLayout(takeStr(gSettingsGetString(wm, cs(wmButtonLayout))))
					gObjectSetStr(gtkSettingsGetDefault(), cs("gtk-decoration-layout"), cs(layout), 0)
				})
			}
			connect(wm, "changed::"+wmButtonLayout, cbButtonLayout, 0)
		}
	}
	gObjectSetStr(settings, cs("gtk-decoration-layout"), cs(layout), 0)
}

// decorationLayout returns GTK's gtk-decoration-layout.
func decorationLayout(settings ptr) string {
	var p ptr
	gObjectGetPtr(settings, cs("gtk-decoration-layout"), unsafe.Pointer(&p), 0)
	return takeStr(p)
}

// portalNamesButtonLayout reports whether the settings portal names the
// button layout, which GTK 4 then has: GNOME's, or its own button
// placement.
func portalNamesButtonLayout() bool {
	all, ok := portalSettings(wmSettings, appearanceSettings)
	if !ok {
		return false
	}
	defer gVariantUnref(all)
	for _, s := range [...][3]string{{wmSettings, wmButtonLayout, "s"}, {appearanceSettings, buttonPlacement, buttonPlacementOf}} {
		if v := portalSetting(all, s[0], s[1], s[2]); v != 0 {
			gVariantUnref(v)
			return true
		}
	}
	return false
}

// openWMPreferences returns GNOME's window manager settings, 0 when their
// schema is not installed.
func openWMPreferences() ptr {
	if gSettingsSchemaSourceGetDefault == nil &&
		(!bind(libGIO, &gSettingsSchemaSourceGetDefault, "g_settings_schema_source_get_default") ||
			!bind(libGIO, &gSettingsSchemaSourceLookup, "g_settings_schema_source_lookup") ||
			!bind(libGIO, &gSettingsSchemaHasKey, "g_settings_schema_has_key") ||
			!bind(libGIO, &gSettingsSchemaUnref, "g_settings_schema_unref") ||
			!bind(libGIO, &gSettingsNewFull, "g_settings_new_full") ||
			!bind(libGIO, &gSettingsGetString, "g_settings_get_string")) {
		gSettingsSchemaSourceGetDefault = nil
		return 0
	}
	source := gSettingsSchemaSourceGetDefault()
	if source == 0 {
		return 0
	}
	schema := gSettingsSchemaSourceLookup(source, cs(wmSettings), true)
	if schema == 0 {
		return 0
	}
	defer gSettingsSchemaUnref(schema)
	if !gSettingsSchemaHasKey(schema, cs(wmButtonLayout)) {
		return 0
	}
	return gSettingsNewFull(schema, 0, nil)
}

// gtkButtonLayout turns a button layout of GNOME's settings into GTK's, as
// GTK 3 did: GNOME's menu is GTK's icon, its appmenu GTK's menu, and GTK
// has no other buttons but minimize, maximize and close.
func gtkButtonLayout(wm string) string {
	side := func(s string) string {
		var kept []string
		for b := range strings.SplitSeq(s, ",") {
			switch b {
			case "menu":
				kept = append(kept, "icon")
			case "appmenu":
				kept = append(kept, "menu")
			case "minimize", "maximize", "close":
				kept = append(kept, b)
			}
		}
		return strings.Join(kept, ",")
	}
	start, end, both := strings.Cut(wm, ":")
	if !both {
		return side(start)
	}
	return side(start) + ":" + side(end)
}
