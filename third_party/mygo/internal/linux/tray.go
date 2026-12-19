//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/image/draw"

	"github.com/egoist/mygo/internal/platform"
)

// Tray icons are StatusNotifierItems (org.kde.StatusNotifierItem) that
// the backend serves on the session bus itself, with their menus as
// com.canonical.dbusmenu (dbusmenu.go): KDE Plasma, GNOME's AppIndicator
// extension, waybar, quickshell and the other panels of the spec draw
// them, and none of it touches GTK. Each icon has a connection of its own
// to the bus, which owns the name org.kde.StatusNotifierItem-<pid>-<n>-
// <unique name> and exports the item at /StatusNotifierItem and its menu at /MenuBar,
// the paths a panel looks for under a name. The icon registers its name
// with the StatusNotifierWatcher, which the shell owns, and again whenever
// the watcher gets a new owner, as when the shell restarts. Closing the
// connection removes the icon: the bus releases the name, and the watcher
// forgets it.
//
// A panel reads the properties when it shows the icon and again when the
// icon tells it one changed (NewIcon, NewToolTip and the others), so a
// tray keeps its state here and tells changes, whether a watcher is there
// or not: one that appears later reads what is current.

// newTray is makeTray once LinkTrays links it: the backend's methods are
// linked into every app, and only call it.
var newTray func(b *Backend, id string, h platform.TrayHandler) (platform.Tray, error)

// LinkTrays links the code of tray icons, when the app first makes one.
func LinkTrays() { newTray = makeTray }

func (b *Backend) NewTray(id string, h platform.TrayHandler) (platform.Tray, error) {
	if newTray == nil {
		return nil, fmt.Errorf("mygo: tray icons are not linked: %w", platform.ErrUnsupported)
	}
	return newTray(b, id, h)
}

const (
	statusNotifierWatcher = "org.kde.StatusNotifierWatcher"
	sniInterface          = "org.kde.StatusNotifierItem"
	sniPath               = "/StatusNotifierItem"
	dbusMenuInterface     = "com.canonical.dbusmenu"
	dbusMenuPath          = "/MenuBar"
)

const trayXML = `<node>
  <interface name="org.kde.StatusNotifierItem">
    <property name="Category" type="s" access="read"/>
    <property name="Id" type="s" access="read"/>
    <property name="Title" type="s" access="read"/>
    <property name="Status" type="s" access="read"/>
    <property name="WindowId" type="i" access="read"/>
    <property name="IconThemePath" type="s" access="read"/>
    <property name="Menu" type="o" access="read"/>
    <property name="ItemIsMenu" type="b" access="read"/>
    <property name="IconName" type="s" access="read"/>
    <property name="IconPixmap" type="a(iiay)" access="read"/>
    <property name="IconAccessibleDesc" type="s" access="read"/>
    <property name="OverlayIconName" type="s" access="read"/>
    <property name="OverlayIconPixmap" type="a(iiay)" access="read"/>
    <property name="AttentionIconName" type="s" access="read"/>
    <property name="AttentionIconPixmap" type="a(iiay)" access="read"/>
    <property name="AttentionMovieName" type="s" access="read"/>
    <property name="AttentionAccessibleDesc" type="s" access="read"/>
    <property name="ToolTip" type="(sa(iiay)ss)" access="read"/>
    <property name="XAyatanaLabel" type="s" access="read"/>
    <property name="XAyatanaLabelGuide" type="s" access="read"/>
    <property name="XAyatanaOrderingIndex" type="u" access="read"/>
    <method name="ContextMenu"><arg name="x" type="i" direction="in"/><arg name="y" type="i" direction="in"/></method>
    <method name="Activate"><arg name="x" type="i" direction="in"/><arg name="y" type="i" direction="in"/></method>
    <method name="SecondaryActivate"><arg name="x" type="i" direction="in"/><arg name="y" type="i" direction="in"/></method>
    <method name="XAyatanaSecondaryActivate"><arg name="timestamp" type="u" direction="in"/></method>
    <method name="Scroll"><arg name="delta" type="i" direction="in"/><arg name="orientation" type="s" direction="in"/></method>
    <method name="ProvideXdgActivationToken"><arg name="token" type="s" direction="in"/></method>
    <signal name="NewTitle"/>
    <signal name="NewIcon"/>
    <signal name="NewAttentionIcon"/>
    <signal name="NewOverlayIcon"/>
    <signal name="NewToolTip"/>
    <signal name="NewStatus"><arg name="status" type="s"/></signal>
    <signal name="XAyatanaNewLabel"><arg name="label" type="s"/><arg name="guide" type="s"/></signal>
  </interface>
  <interface name="com.canonical.dbusmenu">
    <property name="Version" type="u" access="read"/>
    <property name="TextDirection" type="s" access="read"/>
    <property name="Status" type="s" access="read"/>
    <property name="IconThemePath" type="as" access="read"/>
    <method name="GetLayout">
      <arg name="parentId" type="i" direction="in"/>
      <arg name="recursionDepth" type="i" direction="in"/>
      <arg name="propertyNames" type="as" direction="in"/>
      <arg name="revision" type="u" direction="out"/>
      <arg name="layout" type="(ia{sv}av)" direction="out"/>
    </method>
    <method name="GetGroupProperties">
      <arg name="ids" type="ai" direction="in"/>
      <arg name="propertyNames" type="as" direction="in"/>
      <arg name="properties" type="a(ia{sv})" direction="out"/>
    </method>
    <method name="GetProperty">
      <arg name="id" type="i" direction="in"/>
      <arg name="name" type="s" direction="in"/>
      <arg name="value" type="v" direction="out"/>
    </method>
    <method name="Event">
      <arg name="id" type="i" direction="in"/>
      <arg name="eventId" type="s" direction="in"/>
      <arg name="data" type="v" direction="in"/>
      <arg name="timestamp" type="u" direction="in"/>
    </method>
    <method name="EventGroup">
      <arg name="events" type="a(isvu)" direction="in"/>
      <arg name="idErrors" type="ai" direction="out"/>
    </method>
    <method name="AboutToShow">
      <arg name="id" type="i" direction="in"/>
      <arg name="needUpdate" type="b" direction="out"/>
    </method>
    <method name="AboutToShowGroup">
      <arg name="ids" type="ai" direction="in"/>
      <arg name="updatesNeeded" type="ai" direction="out"/>
      <arg name="idErrors" type="ai" direction="out"/>
    </method>
    <signal name="ItemsPropertiesUpdated">
      <arg name="updatedProps" type="a(ia{sv})"/>
      <arg name="removedProps" type="a(ias)"/>
    </signal>
    <signal name="LayoutUpdated"><arg name="revision" type="u"/><arg name="parent" type="i"/></signal>
    <signal name="ItemActivationRequested"><arg name="id" type="i"/><arg name="timestamp" type="u"/></signal>
  </interface>
</node>`

// What trays bind of GIO, with their callbacks, once per process.
var (
	trayOnce sync.Once
	trayErr  error

	gDBusAddressGetForBusSync       func(busType int32, cancellable ptr, err *ptr) ptr
	gDBusConnectionNewForAddress    func(address ptr, flags int32, observer, cancellable ptr, err *ptr) ptr
	gDBusConnectionCloseSync        func(conn, cancellable ptr, err *ptr) bool
	gDBusConnectionCall             func(conn ptr, name, path, iface, method *byte, params, replyType ptr, flags, timeout int32, cancellable, cb, data ptr)
	gDBusConnectionUnregisterObject func(conn ptr, id uint32) bool
	gVariantGetInt32                func(v ptr) int32

	// trayVtable is the GDBusInterfaceVTable of both interfaces: method
	// calls, property reads, no writes, and GLib's padding. Its user data
	// is the tray's number.
	trayVtable [11]ptr
	// trayIfaces are the interfaces' GDBusInterfaceInfo, kept for good.
	trayIfaces [2]ptr
	// cbWatcherOwner handles NameOwnerChanged of the watcher.
	cbWatcherOwner ptr
)

// bindTrays binds what trays need, once: GIO's functions, the callbacks
// of the vtable and of the watcher's owner, and the interfaces.
func bindTrays() error {
	trayOnce.Do(func() {
		i := libGIO
		mustBind(i, &gDBusAddressGetForBusSync, "g_dbus_address_get_for_bus_sync")
		mustBind(i, &gDBusConnectionNewForAddress, "g_dbus_connection_new_for_address_sync")
		mustBind(i, &gDBusConnectionCloseSync, "g_dbus_connection_close_sync")
		mustBind(i, &gDBusConnectionCall, "g_dbus_connection_call")
		mustBind(i, &gDBusConnectionUnregisterObject, "g_dbus_connection_unregister_object")
		// Bound with the player and notifications' images too, to the same
		// functions.
		mustBind(i, &gDBusNodeInfoNewForXML, "g_dbus_node_info_new_for_xml")
		mustBind(i, &gDBusNodeInfoLookupInterface, "g_dbus_node_info_lookup_interface")
		mustBind(i, &gDBusConnectionRegisterObject, "g_dbus_connection_register_object")
		mustBind(i, &gDBusMethodInvocationReturnValue, "g_dbus_method_invocation_return_value")
		mustBind(i, &gDBusMethodInvocationReturnDBusError, "g_dbus_method_invocation_return_dbus_error")
		mustBind(libGLib, &gVariantNewFixedArray, "g_variant_new_fixed_array")
		mustBind(libGLib, &gVariantGetInt32, "g_variant_get_int32")
		var gerr ptr
		node := gDBusNodeInfoNewForXML(cs(trayXML), &gerr)
		if node == 0 {
			trayErr = gErr(gerr)
			return
		}
		trayIfaces[0] = gDBusNodeInfoLookupInterface(node, cs(sniInterface))
		trayIfaces[1] = gDBusNodeInfoLookupInterface(node, cs(dbusMenuInterface))
		trayVtable[0] = purego.NewCallback(func(conn, sender, path, iface, method, params, inv, data ptr) {
			trayCall(int(data), goStr(iface), goStr(method), params, inv)
		})
		trayVtable[1] = purego.NewCallback(func(conn, sender, path, iface, prop, gerr, data ptr) ptr {
			return trayProperty(int(data), goStr(iface), goStr(prop))
		})
		cbWatcherOwner = purego.NewCallback(watcherOwnerChanged)
	})
	return trayErr
}

// trays are the app's icons, by number, and count the icons made. They
// are not the Backend's: a field of a type every app converts to an
// interface would keep the methods of trays in apps without one.
var trays struct {
	byID  map[int]*tray
	count int
}

// tray is a StatusNotifierItem. Its fields are the main thread's.
type tray struct {
	b    *Backend
	h    platform.TrayHandler
	id   int
	name string // the item's Id (trayName)
	// conn is the icon's connection to the bus, which owns busName; 0
	// once destroyed, and in tests that serve no bus.
	conn    ptr
	busName string
	objects [2]uint32
	// dark is the desktop's color scheme, as last told. image is the PNG
	// the icon shows, and template whether it is black and transparent,
	// which the icon shows white while the desktop prefers dark, as macOS
	// tints a template image. pixmaps are what IconPixmap gives of it,
	// imageDark the scheme they were made for.
	dark      bool
	image     []byte
	template  bool
	imageDark bool
	pixmaps   []trayPixmap
	// title is the label beside the icon, which GNOME's AppIndicator
	// extension shows (XAyatanaLabel), and tip the tooltip, the Title too.
	title, tip string
	// activatable tells that a click has somewhere to go (SetActivatable).
	activatable bool
	// hidden is SetVisible(false): the item's Status is Passive, which
	// panels hide, as KDE's and GNOME's AppIndicator extension do.
	hidden bool
	// token is the XDG activation token a panel gives before activating
	// the icon (ProvideXdgActivationToken), for the window a click shows.
	token string
	menu  dbusMenu
}

func makeTray(b *Backend, id string, h platform.TrayHandler) (platform.Tray, error) {
	if _, err := bus(); err != nil {
		return nil, fmt.Errorf("mygo: tray icons need a D-Bus session bus: %v: %w", err, platform.ErrUnsupported)
	}
	if err := bindTrays(); err != nil {
		return nil, fmt.Errorf("mygo: tray icons: %w", err)
	}
	traysAppearanceChanged = traysAppearance
	trayMenuItemUpdated = traysMenuItemUpdated
	watchTrayWatcher()
	if trays.byID == nil {
		trays.byID = map[int]*tray{}
	}
	trays.count++
	t := &tray{b: b, h: h, id: trays.count, dark: desktopDark()}
	t.name = trayName(id, goStr(gGetPrgname()), t.id)
	t.menu.set(nil)
	if err := t.export(); err != nil {
		t.close()
		return nil, fmt.Errorf("mygo: tray icons: %w", err)
	}
	trays.byID[t.id] = t
	t.register()
	return t, nil
}

// export opens the icon's connection, exports the item and its menu, and
// takes the item's name.
func (t *tray) export() error {
	var gerr ptr
	addr := gDBusAddressGetForBusSync(2, 0, &gerr) // G_BUS_TYPE_SESSION
	if addr == 0 {
		return gErr(gerr)
	}
	const flags = 1 | 8 // G_DBUS_CONNECTION_FLAGS_AUTHENTICATION_CLIENT | MESSAGE_BUS_CONNECTION
	t.conn = gDBusConnectionNewForAddress(addr, flags, 0, 0, &gerr)
	gFree(addr)
	if t.conn == 0 {
		return gErr(gerr)
	}
	for i, path := range []string{sniPath, dbusMenuPath} {
		t.objects[i] = gDBusConnectionRegisterObject(t.conn, cs(path), trayIfaces[i], unsafe.Pointer(&trayVtable), ptr(t.id), 0, &gerr)
		if t.objects[i] == 0 {
			return gErr(gerr)
		}
	}
	// The bus daemon answers itself: nothing here waits for the main loop.
	t.busName = trayBusName(os.Getpid(), t.id, goStr(gDBusConnectionGetUniqueName(t.conn)))
	res, err := dbusCallOn(t.conn, "org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus", "RequestName",
		tuple(gVariantNewString(cs(t.busName)), gVariantNewUint32(4)), "(u)") // DBUS_NAME_FLAG_DO_NOT_QUEUE
	if err != nil {
		return err
	}
	reply := gVariantGetChildValue(res, 0)
	code := gVariantGetUint32(reply)
	gVariantUnref(reply)
	gVariantUnref(res)
	if code != 1 && code != 4 { // PRIMARY_OWNER, ALREADY_OWNER
		return fmt.Errorf("the bus name %s is taken", t.busName)
	}
	return nil
}

// trayBusName returns the name of an icon's connection, whose unique name
// is unique: org.kde.StatusNotifierItem-<pid>-<n>, as KDE's items are
// named and panels look for, followed by the unique name. Apps in Flatpak
// or other containers have PIDs of their own namespaces, which two apps on
// one session bus can share, and names that collide would leave the
// second app's icon out.
func trayBusName(pid, id int, unique string) string {
	name := fmt.Sprintf("org.kde.StatusNotifierItem-%d-%d", pid, id)
	// ":1.42" -> "1_42": an element of a bus name has letters, digits,
	// "_" and "-".
	if u := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
			return r
		case r == '.':
			return '_'
		}
		return -1
	}, unique); u != "" {
		name += "-" + u
	}
	return name
}

// register tells the watcher of the item. Without a watcher the call
// fails, and the item registers when one appears (watcherOwnerChanged).
func (t *tray) register() {
	if t.conn == 0 {
		return
	}
	const noAutoStart = 1 // G_DBUS_CALL_FLAGS_NO_AUTO_START
	gDBusConnectionCall(t.conn, cs(statusNotifierWatcher), cs("/StatusNotifierWatcher"), cs(statusNotifierWatcher),
		cs("RegisterStatusNotifierItem"), tuple(gVariantNewString(cs(t.busName))), 0, noAutoStart, -1, 0, 0, 0)
}

// close closes the icon's connection, which removes it from the panel.
func (t *tray) close() {
	if t.conn == 0 {
		return
	}
	for i, id := range t.objects {
		if id != 0 {
			gDBusConnectionUnregisterObject(t.conn, id)
			t.objects[i] = 0
		}
	}
	var gerr ptr
	if !gDBusConnectionCloseSync(t.conn, 0, &gerr) {
		_ = gErr(gerr)
	}
	gObjectUnref(t.conn)
	t.conn = 0
}

// dbusCallOn is dbusCall on a connection of the caller's.
func dbusCallOn(conn ptr, name, path, iface, method string, params ptr, replyType string) (ptr, error) {
	var rt ptr
	if replyType != "" {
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

// trayWatcherSubscribed tells that the backend follows the watcher's
// owner.
var trayWatcherSubscribed bool

// watchTrayWatcher follows the watcher's owner, from the first tray on.
func watchTrayWatcher() {
	if trayWatcherSubscribed {
		return
	}
	trayWatcherSubscribed = true
	conn, err := bus()
	if err != nil {
		return
	}
	gDBusConnectionSignalSubscribe(conn, cs("org.freedesktop.DBus"), cs("org.freedesktop.DBus"), cs("NameOwnerChanged"),
		cs("/org/freedesktop/DBus"), cs(statusNotifierWatcher), 0, cbWatcherOwner, 0, 0)
}

// watcherOwnerChanged handles NameOwnerChanged (name, old owner, new
// owner) for the watcher, on the GLib main loop.
func watcherOwnerChanged(conn, sender, path, iface, signal, params, data ptr) {
	v := gVariantGetChildValue(params, 2)
	owned := goStr(gVariantGetString(v, nil)) != ""
	gVariantUnref(v)
	if owned {
		// The shell restarted, or started after the app.
		for _, t := range trays.byID {
			t.register()
		}
	}
}

// trayOf returns the tray of a number, nil once it is destroyed.
func trayOf(id int) *tray { return trays.byID[id] }

// trayCall answers a method call of either interface. GDBus calls it on
// the main thread, whose main context exported the objects.
func trayCall(id int, iface, method string, params, inv ptr) {
	t := trayOf(id)
	if t == nil {
		gDBusMethodInvocationReturnDBusError(inv, cs("org.freedesktop.DBus.Error.UnknownObject"), cs("the tray icon is gone"))
		return
	}
	if iface == dbusMenuInterface {
		t.menuCall(method, params, inv)
		return
	}
	switch method {
	case "Activate":
		// Failing tells the panel that the icon answers no activation, so
		// that it opens the menu instead: KDE Plasma and GNOME's
		// AppIndicator extension do, the latter on the first click.
		if !t.activatable {
			gDBusMethodInvocationReturnDBusError(inv, cs("org.freedesktop.DBus.Error.UnknownMethod"), cs("the tray icon answers no activation"))
			return
		}
		gDBusMethodInvocationReturnValue(inv, 0)
		token := t.token
		t.token = ""
		if t.h != nil {
			withActivationToken(token, t.h.Clicked)
		}
	case "ContextMenu":
		// Panels ask for it where the icon has no menu they can show.
		gDBusMethodInvocationReturnValue(inv, 0)
		if t.h != nil {
			t.h.RightClicked()
		}
	case "ProvideXdgActivationToken":
		v := gVariantGetChildValue(params, 0)
		t.token = goStr(gVariantGetString(v, nil))
		gVariantUnref(v)
		gDBusMethodInvocationReturnValue(inv, 0)
	default: // SecondaryActivate, Scroll: nothing to tell
		gDBusMethodInvocationReturnValue(inv, 0)
	}
}

// trayProperty returns a property's value, a new GVariant.
func trayProperty(id int, iface, prop string) ptr {
	t := trayOf(id)
	if t == nil {
		return 0
	}
	if iface == dbusMenuInterface {
		return t.menu.property(prop)
	}
	return t.property(prop)
}

func (t *tray) property(prop string) ptr {
	switch prop {
	case "Category":
		return gVariantNewString(cs("ApplicationStatus"))
	case "Id":
		return gVariantNewString(cs(t.name))
	case "Title":
		return gVariantNewString(cs(t.tip))
	case "Status":
		return gVariantNewString(cs(t.status()))
	case "WindowId":
		return gVariantNewInt32(0)
	case "Menu":
		return gVariantNewObjectPath(cs(dbusMenuPath))
	case "ItemIsMenu":
		// Panels that read it open the menu on a click, without trying
		// Activate first.
		return gVariantNewBoolean(!t.activatable)
	case "IconPixmap":
		return pixmapsVariant(t.pixmaps)
	case "OverlayIconPixmap", "AttentionIconPixmap":
		return pixmapsVariant(nil)
	case "ToolTip":
		return tuple(gVariantNewString(cs("")), pixmapsVariant(nil), gVariantNewString(cs(t.tip)), gVariantNewString(cs("")))
	case "XAyatanaLabel", "XAyatanaLabelGuide":
		return gVariantNewString(cs(t.title))
	case "XAyatanaOrderingIndex":
		return gVariantNewUint32(0)
	}
	// IconName, IconThemePath and the other names: none. A name is looked
	// up in the panel's icon theme, which showed a theme's icon in place
	// of the app's on KDE; the pixmaps are the app's own.
	return gVariantNewString(cs(""))
}

// emit sends a signal of the item, params a new GVariant or 0.
func (t *tray) emit(path, iface, signal string, params func() ptr) {
	if t.conn == 0 {
		return
	}
	var p ptr
	if params != nil {
		p = params()
	}
	var gerr ptr
	if !gDBusConnectionEmitSignal(t.conn, nil, cs(path), cs(iface), cs(signal), p, &gerr) {
		_ = gErr(gerr)
	}
}

// propertiesChanged tells of a property whose change has no signal of the
// item's own.
func (t *tray) propertiesChanged(iface, prop string, value func() ptr) {
	t.emit(sniPath, "org.freedesktop.DBus.Properties", "PropertiesChanged", func() ptr {
		entry := gVariantNewDictEntry(gVariantNewString(cs(prop)), gVariantNewVariant(value()))
		return tuple(gVariantNewString(cs(iface)), gVariantNewArray(0, unsafe.Pointer(&entry), 1), gVariantNewArray(gvType("s"), nil, 0))
	})
}

// trayName is the item's Id. A panel keeps its settings for an icon by
// it, as KDE Plasma keeps whether it shows the icon. An icon of an ID is
// named after the program and the ID, which then stays across launches,
// and is apart from other apps' icons of that ID; an ID another of the
// app's icons has takes a number after it. An icon of no ID is named
// after the program and its number among the app's icons, which stays
// too as the app makes its icons in the same order.
func trayName(id, program string, n int) string {
	if id == "" {
		id = strconv.Itoa(n)
	}
	if program == "" {
		program = "mygo"
	}
	base := program + "-" + id
	taken := func(name string) bool {
		for _, t := range trays.byID {
			if t.name == name {
				return true
			}
		}
		return false
	}
	name := base
	for i := 2; taken(name); i++ {
		name = fmt.Sprintf("%s-%d", base, i)
	}
	return name
}

func (t *tray) SetImage(data []byte, template bool) error {
	if t.pixmaps != nil && t.template == template && (!template || t.imageDark == t.dark) && bytes.Equal(t.image, data) {
		return nil
	}
	px, err := trayPixmaps(data, template && t.dark)
	if err != nil {
		return err
	}
	t.image, t.template, t.imageDark, t.pixmaps = bytes.Clone(data), template, t.dark, px
	t.emit(sniPath, sniInterface, "NewIcon", nil)
	return nil
}

// Dark reports whether the desktop prefers dark. Panels tell nothing of
// their own theme, which can differ from the desktop's.
func (t *tray) Dark() bool { return desktopDark() }

// desktopDark reads the desktop's color scheme from the settings portal:
// the system's, not the app's own (Theme.SetSource), which the panel does
// not follow. Without a portal it is false.
func desktopDark() bool {
	scheme, ok := portalColorScheme()
	return ok && scheme == 1
}

// traysAppearanceChanged is linked by NewTray: portal settings changes
// reach every app, but only those with a tray need its image code.
var traysAppearanceChanged func()

// traysAppearance tells the icons that the desktop turned dark or light.
func traysAppearance() {
	if len(trays.byID) == 0 {
		return
	}
	dark := desktopDark()
	for _, t := range trays.byID {
		t.appearanceChanged(dark)
	}
}

func (t *tray) appearanceChanged(dark bool) {
	if dark == t.dark {
		return
	}
	t.dark = dark
	if t.template && t.image != nil {
		_ = t.SetImage(t.image, true)
	}
	if t.h != nil {
		t.h.AppearanceChanged()
	}
}

// SetID does nothing: the item's Id is given as it is made (NewTray), and
// panels place icons themselves.
func (t *tray) SetID(string) {}

// SetRemovable does nothing: panels keep their own settings of which
// icons show.
func (t *tray) SetRemovable(bool) {}

func (t *tray) Visible() bool { return trays.byID[t.id] == t && !t.hidden }

// status is the item's Status: Passive while hidden, which panels hide.
func (t *tray) status() string {
	if t.hidden {
		return "Passive"
	}
	return "Active"
}

// SetVisible shows or hides the icon, through its Status.
func (t *tray) SetVisible(visible bool) {
	if visible == !t.hidden || trays.byID[t.id] != t {
		return
	}
	t.hidden = !visible
	t.emit(sniPath, sniInterface, "NewStatus", func() ptr {
		return tuple(gVariantNewString(cs(t.status())))
	})
	if t.h != nil {
		t.h.VisibleChanged(visible)
	}
}

func (t *tray) SetTitle(title string) {
	if t.title == title {
		return
	}
	t.title = title
	t.emit(sniPath, sniInterface, "XAyatanaNewLabel", func() ptr {
		return tuple(gVariantNewString(cs(title)), gVariantNewString(cs(title)))
	})
}

// SetTitleMonospaced does nothing: a panel draws the label in the font
// it chooses.
func (t *tray) SetTitleMonospaced(bool) {}

// SetImageSize falls back to SetImage: panels size tray icons themselves.
func (t *tray) SetImageSize(png []byte, template bool, _, _ int) error {
	return t.SetImage(png, template)
}

// SetAccessibilityLabel does nothing: StatusNotifierItem has no separate label.
func (t *tray) SetAccessibilityLabel(string) {}

// SetFileDropEnabled does nothing: tray file drops are macOS-only.
func (t *tray) SetFileDropEnabled(bool) {}

// SetToolTip sets the hover text, the ToolTip property and the Title,
// which panels without tooltips show. Both are announced: a host that
// caches the ToolTip property, such as quickshell, would go on showing the
// text it read when the icon appeared.
func (t *tray) SetToolTip(tip string) {
	if t.tip == tip {
		return
	}
	t.tip = tip
	t.emit(sniPath, sniInterface, "NewTitle", nil)
	t.emit(sniPath, sniInterface, "NewToolTip", nil)
}

func (t *tray) SetMenu(m *platform.Menu) {
	t.menu.set(m)
	t.layoutUpdated()
}

// PopUpMenu does nothing: a panel opens an icon's menu, and the spec has
// no way to ask it to.
func (t *tray) PopUpMenu(*platform.Menu) {}

// Bounds are empty: panels never tell where their icons are.
func (t *tray) Bounds() platform.Rect { return platform.Rect{} }

// SetActivatable tells whether a click has somewhere to go. While it has
// none, Activate fails, which a panel takes as a call to open the menu,
// and ItemIsMenu says so to the panels that read it. GNOME's AppIndicator
// extension then opens the menu on every click; with a listener it opens
// the menu on a single click after waiting for a second one, and the
// second click arrives as TrayHandler.Clicked, as on Telegram's icon.
func (t *tray) SetActivatable(on bool) {
	if on == t.activatable {
		return
	}
	t.activatable = on
	t.propertiesChanged(sniInterface, "ItemIsMenu", func() ptr { return gVariantNewBoolean(!on) })
}

func (t *tray) Destroy() {
	if trays.byID[t.id] != t {
		return
	}
	t.close()
	delete(trays.byID, t.id)
}

// trayPixmap is an image of IconPixmap: its size, and its pixels as
// ARGB32 in network byte order (A, R, G, B), not premultiplied.
type trayPixmap struct {
	w, h int32
	argb []byte
}

// trayPixmapSizes are the sizes, in pixels across, of the images an icon
// gives besides its own, smaller than it: panels pick the size they draw
// at, from 16 pixels to a few times that on a screen of a higher scale.
var trayPixmapSizes = []int{16, 22, 24, 32, 48, 64, 128}

// trayPixmapMax is the most pixels across of an image of IconPixmap: the
// bus copies every byte of it to every panel.
const trayPixmapMax = 256

// trayPixmaps decodes a PNG into the images of IconPixmap, white where
// white is set (a template on a dark desktop), keeping the alpha.
func trayPixmaps(data []byte, white bool) ([]trayPixmap, error) {
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	if b.Empty() {
		return nil, errors.New("mygo: the tray image is empty")
	}
	side := max(b.Dx(), b.Dy())
	var out []trayPixmap
	add := func(box int) {
		w, h := b.Dx(), b.Dy()
		if box < side {
			w, h = platform.FitIcon(w, h, box)
		}
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		if w == b.Dx() && h == b.Dy() {
			draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
		} else {
			draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
		}
		out = append(out, trayPixmap{int32(w), int32(h), argb(dst, white)})
	}
	for _, box := range trayPixmapSizes {
		if box < side {
			add(box)
		}
	}
	add(min(side, trayPixmapMax))
	return out, nil
}

// argb converts an image's pixels to ARGB32 in network byte order.
func argb(img *image.NRGBA, white bool) []byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := make([]byte, 0, 4*w*h)
	for y := range h {
		row := img.Pix[y*img.Stride:]
		for x := range w {
			p := row[4*x : 4*x+4]
			if white {
				out = append(out, p[3], 255, 255, 255)
			} else {
				out = append(out, p[3], p[0], p[1], p[2])
			}
		}
	}
	return out
}

// pixmapsVariant builds an a(iiay).
func pixmapsVariant(px []trayPixmap) ptr {
	if len(px) == 0 {
		return gVariantNewArray(gvType("(iiay)"), nil, 0)
	}
	items := make([]ptr, len(px))
	for i, p := range px {
		items[i] = tuple(gVariantNewInt32(p.w), gVariantNewInt32(p.h), byteArray(p.argb))
	}
	return gVariantNewArray(0, unsafe.Pointer(&items[0]), uintptr(len(items)))
}

// byteArray builds an ay, a copy of b.
func byteArray(b []byte) ptr {
	if len(b) == 0 {
		return gVariantNewArray(gvType("y"), nil, 0)
	}
	v := gVariantNewFixedArray(cs("y"), ptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 1)
	runtime.KeepAlive(b)
	return v
}

// gvTypes are the GVariantTypes of empty arrays' elements, kept for good.
var gvTypes = map[string]ptr{}

func gvType(s string) ptr {
	t, ok := gvTypes[s]
	if !ok {
		t = gVariantTypeNew(cs(s))
		gvTypes[s] = t
	}
	return t
}
