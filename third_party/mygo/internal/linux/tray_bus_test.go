//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"bufio"
	"bytes"
	"fmt"
	"image"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
)

// The tray on a bus of its own: a dbus-daemon the test starts, with no
// services to start, so that nothing reaches the user's desktop. A mock
// StatusNotifierWatcher takes the registrations, and a client reads the
// item and its menu as a panel does. Everything is dispatched by the
// default main context, which the test iterates on its thread.

const watcherXML = `<node>
  <interface name="org.kde.StatusNotifierWatcher">
    <method name="RegisterStatusNotifierItem"><arg name="service" type="s" direction="in"/></method>
    <method name="RegisterStatusNotifierHost"><arg name="service" type="s" direction="in"/></method>
    <property name="RegisteredStatusNotifierItems" type="as" access="read"/>
    <property name="IsStatusNotifierHostRegistered" type="b" access="read"/>
    <property name="ProtocolVersion" type="i" access="read"/>
  </interface>
</node>`

// busTest is the state the test's callbacks reach, made once per process.
var busTest struct {
	once       sync.Once
	finish     func(conn, res ptr, err *ptr) ptr
	fixedArray func(v ptr, n *uintptr, size uintptr) *byte
	vtable     [11]ptr
	callDone   ptr
	signal     ptr
	iface      ptr
	registered []string // services registered with the watcher
	signals    []string // the item's signals, as "interface.member"
	replies    map[int]busReply
	calls      int
}

type busReply struct {
	v   ptr
	err error
}

func bindBusTest(t *testing.T) {
	busTest.once.Do(func() {
		mustBind(libGIO, &busTest.finish, "g_dbus_connection_call_finish")
		mustBind(libGLib, &busTest.fixedArray, "g_variant_get_fixed_array")
		busTest.replies = map[int]busReply{}
		busTest.vtable[0] = purego.NewCallback(func(conn, sender, path, iface, method, params, inv, data ptr) {
			if goStr(method) == "RegisterStatusNotifierItem" {
				busTest.registered = append(busTest.registered, childString(params, 0))
			}
			gDBusMethodInvocationReturnValue(inv, 0)
		})
		busTest.vtable[1] = purego.NewCallback(func(conn, sender, path, iface, prop, gerr, data ptr) ptr {
			switch goStr(prop) {
			case "IsStatusNotifierHostRegistered":
				return gVariantNewBoolean(true)
			case "ProtocolVersion":
				return gVariantNewInt32(0)
			}
			return arrayOf("s", nil)
		})
		busTest.callDone = purego.NewCallback(func(source, res, data ptr) {
			var gerr ptr
			v := busTest.finish(source, res, &gerr)
			busTest.replies[int(data)] = busReply{v, gErr(gerr)}
		})
		busTest.signal = purego.NewCallback(func(conn, sender, path, iface, signal, params, data ptr) {
			busTest.signals = append(busTest.signals, goStr(iface)+"."+goStr(signal))
		})
		var gerr ptr
		node := gDBusNodeInfoNewForXML(cs(watcherXML), &gerr)
		if node == 0 {
			t.Fatal(gErr(gerr))
		}
		busTest.iface = gDBusNodeInfoLookupInterface(node, cs(statusNotifierWatcher))
	})
}

// privateBus starts a dbus-daemon of the test's own and returns its
// address.
func privateBus(t *testing.T) string {
	return privateBusAllowing(t, "*")
}

// privateBusAllowing starts a private bus where clients may own only
// the name given by own, or any name for "*".
func privateBusAllowing(t *testing.T, own string) string {
	daemon, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("no dbus-daemon: ", err)
	}
	dir := t.TempDir()
	conf := filepath.Join(dir, "bus.conf")
	config := `<!DOCTYPE busconfig PUBLIC "-//freedesktop//DTD D-Bus Bus Configuration 1.0//EN"
 "http://www.freedesktop.org/standards/dbus/1.0/busconfig.dtd">
<busconfig>
  <type>session</type>
  <listen>unix:dir=` + dir + `</listen>
  <auth>EXTERNAL</auth>
  <policy context="default">
    <allow send_destination="*" eavesdrop="true"/>
    <allow eavesdrop="true"/>
    <allow own="` + own + `"/>
  </policy>
</busconfig>`
	if err := os.WriteFile(conf, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(daemon, "--config-file="+conf, "--nofork", "--nopidfile", "--print-address=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Skip("dbus-daemon does not start: ", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	addr, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal("dbus-daemon gave no address: ", err)
	}
	return strings.TrimSpace(addr)
}

// busConnect opens a connection to the bus at addr.
func busConnect(t *testing.T, addr string) ptr {
	t.Helper()
	var gerr ptr
	a := cs(addr)
	conn := gDBusConnectionNewForAddress(ptr(unsafe.Pointer(a)), 1|8, 0, 0, &gerr)
	runtime.KeepAlive(a)
	if conn == 0 {
		t.Fatal(gErr(gerr))
	}
	return conn
}

// startWatcher serves a mock StatusNotifierWatcher on its own connection.
func startWatcher(t *testing.T, addr string) ptr {
	t.Helper()
	conn := busConnect(t, addr)
	var gerr ptr
	if gDBusConnectionRegisterObject(conn, cs("/StatusNotifierWatcher"), busTest.iface, unsafe.Pointer(&busTest.vtable), 0, 0, &gerr) == 0 {
		t.Fatal(gErr(gerr))
	}
	res, err := dbusCallOn(conn, "org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus", "RequestName",
		tuple(gVariantNewString(cs(statusNotifierWatcher)), gVariantNewUint32(4)), "(u)")
	if err != nil {
		t.Fatal(err)
	}
	gVariantUnref(res)
	return conn
}

func closeConn(conn ptr) {
	var gerr ptr
	if !gDBusConnectionCloseSync(conn, 0, &gerr) {
		_ = gErr(gerr)
	}
	gObjectUnref(conn)
}

// iterate dispatches what the main context has.
func iterate() {
	for gMainContextIteration(0, false) {
	}
}

// call calls a method as a panel does, without blocking the main context
// that answers it, and returns the reply, which the caller unrefs.
func call(t *testing.T, conn ptr, dest, path, iface, method string, params ptr) (ptr, error) {
	t.Helper()
	busTest.calls++
	n := busTest.calls
	gDBusConnectionCall(conn, cs(dest), cs(path), cs(iface), cs(method), params, 0, 0, -1, 0, busTest.callDone, ptr(n))
	var r busReply
	wait.Until(t, method+" to be answered", func() bool {
		iterate()
		var ok bool
		r, ok = busTest.replies[n]
		return ok
	})
	delete(busTest.replies, n)
	return r.v, r.err
}

// property reads a property of the item or its menu, unwrapped.
func property(t *testing.T, conn ptr, dest, path, iface, name string) ptr {
	t.Helper()
	res, err := call(t, conn, dest, path, "org.freedesktop.DBus.Properties", "Get",
		tuple(gVariantNewString(cs(iface)), gVariantNewString(cs(name))))
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	v := gVariantGetChildValue(res, 0)
	gVariantUnref(res)
	inner := gVariantGetVariant(v)
	gVariantUnref(v)
	return inner
}

func stringProperty(t *testing.T, conn ptr, dest, iface, name string) string {
	t.Helper()
	v := property(t, conn, dest, sniPath, iface, name)
	defer gVariantUnref(v)
	return goStr(gVariantGetString(v, nil))
}

type trayTestApp struct {
	platform.AppHandler
	clicked []int
}

func (a *trayTestApp) MenuItemClicked(id int) { a.clicked = append(a.clicked, id) }

// menuLabels reads the labels of a layout's items, (ia{sv}av), with their
// items' in brackets.
func menuLabels(layout ptr) string {
	props := gVariantGetChildValue(layout, 1)
	label := ""
	if v := gVariantLookupValue(props, cs("label"), 0); v != 0 {
		label = goStr(gVariantGetString(v, nil))
		gVariantUnref(v)
	} else if v := gVariantLookupValue(props, cs("type"), 0); v != 0 {
		label = "-"
		gVariantUnref(v)
	}
	gVariantUnref(props)
	children := gVariantGetChildValue(layout, 2)
	defer gVariantUnref(children)
	var inner []string
	for i := range gVariantNChildren(children) {
		c := gVariantGetChildValue(children, i)
		l := gVariantGetVariant(c)
		inner = append(inner, menuLabels(l))
		gVariantUnref(l)
		gVariantUnref(c)
	}
	if len(inner) > 0 {
		label += "[" + strings.Join(inner, " ") + "]"
	}
	return label
}

// TestTrayOnBus checks a tray as panels see it: it registers with the
// watcher, again when the watcher restarts, gives its properties and
// image, its menu's layout, takes clicks of its items and activation, and
// leaves the bus when destroyed.
func TestTrayOnBus(t *testing.T) {
	testTrayOnBus(t, "*")
}

// In Flatpak the app can talk to the watcher but cannot own the item's name.
func TestTrayWithoutOwnName(t *testing.T) {
	testTrayOnBus(t, statusNotifierWatcher)
}

func testTrayOnBus(t *testing.T, own string) {
	if err := load(); err != nil {
		t.Skip(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	addr := privateBusAllowing(t, own)
	if err := bindTrays(); err != nil {
		t.Fatal(err)
	}
	bindBusTest(t)

	// Every call reaches the private bus: the backend's connection, the
	// address trays read, and a portal there is none of.
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)
	oldBus, oldSubscribed, oldBackend, oldNew := sessionBus, trayWatcherSubscribed, theBackend, newTray
	sessionBus, trayWatcherSubscribed = busConnect(t, addr), false
	app := &trayTestApp{}
	b := &Backend{h: app}
	useTrays(t)
	theBackend = b
	t.Cleanup(func() {
		closeConn(sessionBus)
		sessionBus, trayWatcherSubscribed, theBackend, newTray = oldBus, oldSubscribed, oldBackend, oldNew
		busTest.registered, busTest.signals = nil, nil
	})

	watcher := startWatcher(t, addr)
	client := busConnect(t, addr)
	defer closeConn(client)

	LinkTrays()
	h := &trayTestHandler{}
	pt, err := b.NewTray("status", h)
	if err != nil {
		t.Fatal(err)
	}
	tr := pt.(*tray)
	name := tr.busName
	want := goStr(gDBusConnectionGetUniqueName(tr.conn))
	if own == "*" {
		want = fmt.Sprintf("org.kde.StatusNotifierItem-%d-%d-%s", os.Getpid(), tr.id,
			strings.ReplaceAll(strings.TrimPrefix(want, ":"), ".", "_"))
	}
	if name != want {
		t.Errorf("the bus name is %q, want %q", name, want)
	}
	gDBusConnectionSignalSubscribe(client, cs(name), nil, nil, nil, nil, 0, busTest.signal, 0, 0)
	wait.Until(t, "the item to register with the watcher", func() bool {
		iterate()
		return slices.Contains(busTest.registered, name)
	})

	program := goStr(gGetPrgname())
	if program == "" {
		program = "mygo"
	}
	if got, want := stringProperty(t, client, name, sniInterface, "Id"), program+"-status"; got != want {
		t.Errorf("Id %q, want %q", got, want)
	}
	if got := stringProperty(t, client, name, sniInterface, "Category"); got != "ApplicationStatus" {
		t.Errorf("Category %q", got)
	}
	if got := stringProperty(t, client, name, sniInterface, "Status"); got != "Active" {
		t.Errorf("Status %q", got)
	}
	menuPath := property(t, client, name, sniPath, sniInterface, "Menu")
	if got := goStr(gVariantGetString(menuPath, nil)); got != dbusMenuPath {
		t.Errorf("Menu %q, want %s", got, dbusMenuPath)
	}
	gVariantUnref(menuPath)

	// The icon, as ARGB32 in network byte order.
	src := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	src.SetNRGBA(0, 0, color.NRGBA{0x11, 0x22, 0x33, 0x44})
	if err := tr.SetImage(encodePNG(t, src), false); err != nil {
		t.Fatal(err)
	}
	tr.SetToolTip("tip")
	tr.SetTitle("label")
	wait.Until(t, "NewIcon and NewToolTip", func() bool {
		iterate()
		return slices.Contains(busTest.signals, sniInterface+".NewIcon") && slices.Contains(busTest.signals, sniInterface+".NewToolTip") &&
			slices.Contains(busTest.signals, sniInterface+".XAyatanaNewLabel")
	})
	px := property(t, client, name, sniPath, sniInterface, "IconPixmap")
	if got := goStr(gVariantGetTypeString(px)); got != "a(iiay)" || gVariantNChildren(px) != 1 {
		t.Fatalf("IconPixmap is %s of %d images", got, gVariantNChildren(px))
	}
	img := gVariantGetChildValue(px, 0)
	w, hgt, data := childInt32(img, 0), childInt32(img, 1), gVariantGetChildValue(img, 2)
	var n uintptr
	pixels := busTest.fixedArray(data, &n, 1)
	if got := unsafe.Slice(pixels, n); w != 1 || hgt != 1 || !bytes.Equal(got, []byte{0x44, 0x11, 0x22, 0x33}) {
		t.Errorf("IconPixmap is %d×%d of % x, want 1×1 of 44 11 22 33", w, hgt, got)
	}
	gVariantUnref(data)
	gVariantUnref(img)
	gVariantUnref(px)
	tip := property(t, client, name, sniPath, sniInterface, "ToolTip")
	if got := childString(tip, 2); got != "tip" {
		t.Errorf("the tooltip's title is %q", got)
	}
	gVariantUnref(tip)
	if got := stringProperty(t, client, name, sniInterface, "XAyatanaLabel"); got != "label" {
		t.Errorf("XAyatanaLabel %q", got)
	}

	// The menu.
	tr.SetMenu(trayTestMenu(t))
	wait.Until(t, "LayoutUpdated", func() bool {
		iterate()
		return slices.Contains(busTest.signals, dbusMenuInterface+".LayoutUpdated")
	})
	res, err := call(t, client, name, dbusMenuPath, dbusMenuInterface, "GetLayout",
		tuple(gVariantNewInt32(0), gVariantNewInt32(-1), arrayOf("s", nil)))
	if err != nil {
		t.Fatal(err)
	}
	layout := gVariantGetChildValue(res, 1)
	if got, want := menuLabels(layout), "[Open__File - Check Radio Off Hidden More[Inner] Icon]"; got != want {
		t.Errorf("the layout is %s, want %s", got, want)
	}
	gVariantUnref(layout)
	gVariantUnref(res)

	check := tr.menu.ids[3]
	traysMenuItemUpdated(&platform.MenuItem{ID: 3, Type: platform.MenuItemCheckbox, Label: "Check", Enabled: true, Visible: true})
	wait.Until(t, "ItemsPropertiesUpdated", func() bool {
		iterate()
		return slices.Contains(busTest.signals, dbusMenuInterface+".ItemsPropertiesUpdated")
	})
	res, err = call(t, client, name, dbusMenuPath, dbusMenuInterface, "GetProperty", tuple(gVariantNewInt32(check), gVariantNewString(cs("toggle-state"))))
	if err != nil {
		t.Fatal(err)
	}
	v := gVariantGetChildValue(res, 0)
	state := gVariantGetVariant(v)
	if got := gVariantGetInt32(state); got != 0 {
		t.Errorf("toggle-state %d after unchecking", got)
	}
	gVariantUnref(state)
	gVariantUnref(v)
	gVariantUnref(res)

	event := func(id int32) error {
		res, err := call(t, client, name, dbusMenuPath, dbusMenuInterface, "Event",
			tuple(gVariantNewInt32(id), gVariantNewString(cs("clicked")), gVariantNewVariant(gVariantNewInt32(0)), gVariantNewUint32(0)))
		if err == nil {
			gVariantUnref(res)
		}
		return err
	}
	if err := event(tr.menu.ids[8]); err != nil {
		t.Fatal(err)
	}
	_ = event(tr.menu.ids[5]) // disabled
	_ = event(tr.menu.ids[7]) // a submenu
	if !slices.Equal(app.clicked, []int{8}) {
		t.Errorf("clicks reached the app as %v, want [8]", app.clicked)
	}
	if err := event(9999); err == nil {
		t.Error("an event of no item succeeded")
	}

	// The menu opens: the app makes it again (Tray.OnMenuWillOpen), with
	// new items of the same MenuItem.IDs, which keep their numbers, and
	// the panel is told to read the layout again.
	keyed := func(uid int, key string) *platform.MenuItem {
		return &platform.MenuItem{ID: uid, Key: key, Label: key, Enabled: true, Visible: true}
	}
	tr.SetMenu(&platform.Menu{Items: []*platform.MenuItem{keyed(100, "ping"), keyed(101, "sort")}})
	ping, sort := tr.menu.ids[100], tr.menu.ids[101]
	h.willOpen = func() {
		tr.SetMenu(&platform.Menu{Items: []*platform.MenuItem{keyed(201, "sort"), keyed(202, "new"), keyed(200, "ping")}})
	}
	aboutToShow := func(id int32) bool {
		res, err := call(t, client, name, dbusMenuPath, dbusMenuInterface, "AboutToShow", tuple(gVariantNewInt32(id)))
		if err != nil {
			t.Fatal(err)
		}
		defer gVariantUnref(res)
		v := gVariantGetChildValue(res, 0)
		defer gVariantUnref(v)
		return gVariantGetBoolean(v)
	}
	if !aboutToShow(0) || h.opens != 1 {
		t.Errorf("AboutToShow of the menu: %d opens, and the panel not told to update", h.opens)
	}
	if tr.menu.ids[200] != ping || tr.menu.ids[201] != sort || tr.menu.ids[202] == ping || tr.menu.ids[202] == sort {
		t.Errorf("the items made again are numbered %v, want ping %d and sort %d kept", tr.menu.ids, ping, sort)
	}
	h.willOpen = nil
	if aboutToShow(0) || h.opens != 2 {
		t.Errorf("AboutToShow with the menu unchanged: %d opens, or the panel told to update", h.opens)
	}
	if aboutToShow(tr.menu.ids[200]) || h.opens != 2 {
		t.Errorf("AboutToShow of an item that is no submenu told the app the menu opens")
	}
	tr.SetMenu(trayTestMenu(t))

	// Activation: refused while no click has anywhere to go, which opens
	// the menu.
	activate := func() error {
		res, err := call(t, client, name, sniPath, sniInterface, "Activate", tuple(gVariantNewInt32(0), gVariantNewInt32(0)))
		if err == nil {
			gVariantUnref(res)
		}
		return err
	}
	if err := activate(); err == nil || !strings.Contains(err.Error(), "UnknownMethod") && !strings.Contains(err.Error(), "activation") {
		t.Errorf("an icon without click listeners answered Activate: %v", err)
	}
	isMenu := property(t, client, name, sniPath, sniInterface, "ItemIsMenu")
	if !gVariantGetBoolean(isMenu) {
		t.Error("ItemIsMenu is false for an icon without click listeners")
	}
	gVariantUnref(isMenu)
	tr.SetActivatable(true)
	if err := activate(); err != nil || h.clicks != 1 {
		t.Errorf("Activate: %v, %d clicks", err, h.clicks)
	}
	res, err = call(t, client, name, sniPath, sniInterface, "ContextMenu", tuple(gVariantNewInt32(0), gVariantNewInt32(0)))
	if err != nil || h.rightClicks != 1 {
		t.Errorf("ContextMenu: %v, %d right clicks", err, h.rightClicks)
	} else {
		gVariantUnref(res)
	}

	// The shell restarts: the item registers with the new watcher.
	closeConn(watcher)
	busTest.registered = nil
	watcher = startWatcher(t, addr)
	defer closeConn(watcher)
	wait.Until(t, "the item to register with the new watcher", func() bool {
		iterate()
		return slices.Contains(busTest.registered, name)
	})

	// Destroyed, it leaves the bus.
	tr.Destroy()
	if len(trays.byID) != 0 {
		t.Error("the destroyed tray is still the backend's")
	}
	res, err = call(t, client, "org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus", "NameHasOwner", tuple(gVariantNewString(cs(name))))
	if err != nil {
		t.Fatal(err)
	}
	owned := gVariantGetChildValue(res, 0)
	if gVariantGetBoolean(owned) {
		t.Errorf("%s is still owned after Destroy", name)
	}
	gVariantUnref(owned)
	gVariantUnref(res)
}
