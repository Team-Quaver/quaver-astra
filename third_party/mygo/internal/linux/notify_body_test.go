//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
)

const notificationsXML = `<node>
  <interface name="org.freedesktop.Notifications">
    <method name="GetCapabilities"><arg type="as" direction="out"/></method>
    <method name="Notify">
      <arg type="s" direction="in"/><arg type="u" direction="in"/><arg type="s" direction="in"/>
      <arg type="s" direction="in"/><arg type="s" direction="in"/><arg type="as" direction="in"/>
      <arg type="a{sv}" direction="in"/><arg type="i" direction="in"/><arg type="u" direction="out"/>
    </method>
  </interface>
</node>`

// TestNotificationBody checks that a notification's text is shown as it is:
// a service that reads markup in the body gets it escaped, another gets it
// unchanged, and the title, which is never markup, is unchanged for both.
// The service is a mock on a bus of the test's own.
func TestNotificationBody(t *testing.T) {
	if err := load(); err != nil {
		t.Skip(err)
	}
	addr := privateBus(t)
	if err := bindTrays(); err != nil {
		t.Fatal(err)
	}
	oldBus, oldSubscribed, oldBackend := sessionBus, notifySubscribed, theBackend
	sessionBus, notifySubscribed = busConnect(t, addr), true
	theBackend = &Backend{name: "test"}
	t.Cleanup(func() {
		closeConn(sessionBus)
		sessionBus, notifySubscribed, theBackend = oldBus, oldSubscribed, oldBackend
		clear(notifications)
		clear(notifyDBusIDs)
	})

	// The service answers on a thread of its own, with a main context of
	// its own, as showNotification waits for the answers. Its variables
	// change only while no call is under way.
	var capabilities []string
	var title, body string
	var newContext func() ptr
	var pushContext, popContext, unrefContext func(ctx ptr)
	mustBind(libGLib, &newContext, "g_main_context_new")
	mustBind(libGLib, &pushContext, "g_main_context_push_thread_default")
	mustBind(libGLib, &popContext, "g_main_context_pop_thread_default")
	mustBind(libGLib, &unrefContext, "g_main_context_unref")
	var gerr ptr
	node := gDBusNodeInfoNewForXML(cs(notificationsXML), &gerr)
	if node == 0 {
		t.Fatal(gErr(gerr))
	}
	var vtable [11]ptr
	vtable[0] = purego.NewCallback(func(conn, sender, path, iface, method, params, inv, data ptr) {
		if goStr(method) == "GetCapabilities" {
			var list []ptr
			for _, c := range capabilities {
				list = append(list, gVariantNewString(cs(c)))
			}
			gDBusMethodInvocationReturnValue(inv, tuple(arrayOf("s", list)))
			return
		}
		title, body = childString(params, 3), childString(params, 4)
		gDBusMethodInvocationReturnValue(inv, tuple(gVariantNewUint32(1)))
	})
	ctx := newContext()
	server := busConnect(t, addr)
	started, stop, stopped := make(chan error), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		pushContext(ctx)
		defer popContext(ctx)
		var gerr ptr
		if gDBusConnectionRegisterObject(server, cs("/org/freedesktop/Notifications"), gDBusNodeInfoLookupInterface(node, cs("org.freedesktop.Notifications")), unsafe.Pointer(&vtable), 0, 0, &gerr) == 0 {
			started <- gErr(gerr)
			return
		}
		res, err := dbusCallOn(server, "org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus", "RequestName",
			tuple(gVariantNewString(cs("org.freedesktop.Notifications")), gVariantNewUint32(4)), "(u)")
		if err == nil {
			gVariantUnref(res)
		}
		started <- err
		for {
			select {
			case <-stop:
				return
			default:
				gMainContextIteration(ctx, true)
			}
		}
	}()
	t.Cleanup(func() {
		close(stop)
		gMainContextWakeup(ctx)
		<-stopped
		closeConn(server)
		unrefContext(ctx)
	})
	if err := <-started; err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name           string
		capabilities   []string
		subtitle, body string
		want           string
	}{
		{"plain", []string{"body", "body-markup"}, "", "Lunch at 12?", "Lunch at 12?"},
		{"markup", []string{"body", "body-markup"}, "", `if a<b && b>c, see <img src="x">`, `if a&lt;b &amp;&amp; b&gt;c, see &lt;img src="x"&gt;`},
		{"markup in the subtitle", []string{"body", "body-markup"}, "R&D", "&lt;", "R&amp;D\n&amp;lt;"},
		{"a service without markup", []string{"body", "actions"}, "R&D", "<b>a</b>", "R&D\n<b>a</b>"},
		{"a service without capabilities", nil, "", "<b>a</b>", "<b>a</b>"},
	} {
		capabilities, title, body = tc.capabilities, "", ""
		if err := theBackend.showNotification(&platform.Notification{ID: "n", Title: "<Ada> & co", Subtitle: tc.subtitle, Body: tc.body}); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if body != tc.want {
			t.Errorf("%s: the body is %q, want %q", tc.name, body, tc.want)
		}
		if title != "<Ada> & co" {
			t.Errorf("%s: the title is %q", tc.name, title)
		}
	}
}
