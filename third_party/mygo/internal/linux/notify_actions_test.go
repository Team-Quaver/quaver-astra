//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"slices"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

// TestNotifyActions: Notify's action list has the click's "default" first,
// then the notification's actions in their order, their keys apart from
// "default" even for an action whose ID is "default".
func TestNotifyActions(t *testing.T) {
	if got, want := notifyActions(nil), []string{"default", "Open"}; !slices.Equal(got, want) {
		t.Errorf("no actions: %q, want %q", got, want)
	}
	got := notifyActions([]platform.NotificationAction{
		{ID: "read", Title: "Mark as read"},
		{ID: "default", Title: "Reply", Foreground: true},
	})
	want := []string{"default", "Open", "mygo-action:read", "Mark as read", "mygo-action:default", "Reply"}
	if !slices.Equal(got, want) {
		t.Errorf("actions: %q, want %q", got, want)
	}
}

// TestNotificationActionInvoked: ActionInvoked with an action's key is the
// user's tap of it, reported after MyGo closed the notification and
// forgot it; only a Foreground action presents the window with the
// activation token. The key "default" stays a click.
func TestNotificationActionInvoked(t *testing.T) {
	oldChild, oldUint32, oldStr, oldUnref := gVariantGetChildValue, gVariantGetUint32, gVariantGetString, gVariantUnref
	oldDisplay, oldTypeCheck := gdkDisplayGetDefault, gTypeCheckInstanceIsA
	oldLoaded, oldSetID, oldType := wayland.loaded, wayland.setStartupID, wayland.displayType
	oldBackend, oldClose := theBackend, closeNotification
	t.Cleanup(func() {
		gVariantGetChildValue, gVariantGetUint32, gVariantGetString, gVariantUnref = oldChild, oldUint32, oldStr, oldUnref
		gdkDisplayGetDefault, gTypeCheckInstanceIsA = oldDisplay, oldTypeCheck
		wayland.loaded, wayland.setStartupID, wayland.displayType = oldLoaded, oldSetID, oldType
		theBackend, closeNotification = oldBackend, oldClose
		notifications, notifyDBusIDs, notificationTokens, notificationActions = map[uint32]string{}, map[string]uint32{}, map[uint32]string{}, map[uint32][]platform.NotificationAction{}
	})

	// The signal's children: the notification's ID (0x1000), and the
	// action's key or the token (0x1001).
	var second []byte
	gVariantGetChildValue = func(v ptr, i uintptr) ptr { return 0x1000 + i }
	gVariantGetUint32 = func(v ptr) uint32 { return 42 }
	gVariantGetString = func(v ptr, length *uintptr) ptr { return ptr(unsafe.Pointer(&second[0])) }
	gVariantUnref = func(v ptr) {}
	gdkDisplayGetDefault = func() ptr { return 7 }
	gTypeCheckInstanceIsA = func(p ptr, t uintptr) bool { return true }
	wayland.loaded = true
	wayland.displayType = func() uintptr { return 99 }
	var setIDs []string
	wayland.setStartupID = func(display ptr, id *byte) { setIDs = append(setIDs, goStr(ptr(unsafe.Pointer(id)))) }
	var closed []uint32
	closeNotification = func(dbusID uint32) { closed = append(closed, dbusID) }
	app := &notificationTestApp{}
	theBackend = &Backend{h: app}

	signal := func(name, value string) {
		second = append([]byte(value), 0)
		notificationSignal(name, 1)
	}
	reset := func() {
		notifications, notifyDBusIDs = map[uint32]string{42: "n1"}, map[string]uint32{"n1": 42}
		notificationTokens = map[uint32]string{}
		notificationActions = map[uint32][]platform.NotificationAction{42: {
			{ID: "read", Title: "Mark as read"},
			{ID: "open", Title: "Open", Foreground: true},
		}}
		setIDs, closed, app.clicked, app.actions = nil, nil, nil, nil
	}

	for _, tc := range []struct {
		name, key string
		actions   []string
		clicked   []string
		setIDs    []string
		closed    []uint32
	}{
		{"a background action", "mygo-action:read", []string{"n1 read"}, nil, nil, []uint32{42}},
		{"a foreground action", "mygo-action:open", []string{"n1 open"}, nil, []string{"tok_42", ""}, []uint32{42}},
		{"a click", "default", nil, []string{"n1"}, []string{"tok_42", ""}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reset()
			signal("ActivationToken", "tok_42")
			signal("ActionInvoked", tc.key)
			if !slices.Equal(app.actions, tc.actions) || !slices.Equal(app.clicked, tc.clicked) {
				t.Errorf("actions %q, clicks %q", app.actions, app.clicked)
			}
			if !slices.Equal(setIDs, tc.setIDs) {
				t.Errorf("the window presented with %q, want %q", setIDs, tc.setIDs)
			}
			if !slices.Equal(closed, tc.closed) {
				t.Errorf("closed %v, want %v", closed, tc.closed)
			}
			if _, ok := notificationTokens[42]; ok {
				t.Error("the token stayed")
			}
			if tc.actions != nil {
				if len(notifications) != 0 || len(notifyDBusIDs) != 0 || len(notificationActions) != 0 {
					t.Errorf("kept the notification: %v %v %v", notifications, notifyDBusIDs, notificationActions)
				}
			}
		})
	}
}
