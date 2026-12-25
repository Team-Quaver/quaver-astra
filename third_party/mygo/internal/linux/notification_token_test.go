//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"slices"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

// TestNotificationActivationToken checks the notifications daemon's
// signals: ActivationToken, which the spec sends just before
// ActionInvoked, is remembered for the notification it names, and the
// click presents the window with it, as Mutter refuses to present
// without it (#2907) — as the tray's click does. A click without a
// token, or of a notification not ours, reports as before, and the
// token goes once used.
func TestNotificationActivationToken(t *testing.T) {
	oldChild, oldUint32, oldStr, oldUnref := gVariantGetChildValue, gVariantGetUint32, gVariantGetString, gVariantUnref
	oldDisplay, oldTypeCheck := gdkDisplayGetDefault, gTypeCheckInstanceIsA
	oldLoaded, oldSetID, oldType := wayland.loaded, wayland.setStartupID, wayland.displayType
	oldBackend := theBackend
	t.Cleanup(func() {
		gVariantGetChildValue, gVariantGetUint32, gVariantGetString, gVariantUnref = oldChild, oldUint32, oldStr, oldUnref
		gdkDisplayGetDefault, gTypeCheckInstanceIsA = oldDisplay, oldTypeCheck
		wayland.loaded, wayland.setStartupID, wayland.displayType = oldLoaded, oldSetID, oldType
		theBackend = oldBackend
	})

	var unrefs int
	token := append([]byte("tok_42"), 0)
	gVariantGetChildValue = func(v ptr, i uintptr) ptr { return 0x1000 + i }
	gVariantGetUint32 = func(v ptr) uint32 { return 42 }
	gVariantGetString = func(v ptr, length *uintptr) ptr { return ptr(unsafe.Pointer(&token[0])) }
	gVariantUnref = func(v ptr) { unrefs++ }
	gdkDisplayGetDefault = func() ptr { return 7 }
	gTypeCheckInstanceIsA = func(p ptr, t uintptr) bool { return true }
	wayland.loaded = true
	wayland.displayType = func() uintptr { return 99 }
	var setIDs []string
	wayland.setStartupID = func(display ptr, id *byte) { setIDs = append(setIDs, goStr(ptr(unsafe.Pointer(id)))) }
	app := &notificationTestApp{}
	theBackend = &Backend{h: app}

	t.Run("the token presents the window", func(t *testing.T) {
		notifications, notificationTokens, setIDs, app.clicked = map[uint32]string{42: "n1"}, map[uint32]string{}, nil, nil
		notificationSignal("ActivationToken", 1)
		if got := notificationTokens[42]; got != "tok_42" {
			t.Fatalf("the token of the notification: %q", got)
		}
		notificationSignal("ActionInvoked", 1)
		if !slices.Equal(app.clicked, []string{"n1"}) {
			t.Errorf("clicked %v", app.clicked)
		}
		// The startup id is set with the token and cleared after the
		// handler ran, as the tray's click does.
		if !slices.Equal(setIDs, []string{"tok_42", ""}) {
			t.Errorf("the window presented with %v", setIDs)
		}
		if _, ok := notificationTokens[42]; ok {
			t.Error("the token stayed after the click")
		}
	})

	t.Run("a click without a token still reports", func(t *testing.T) {
		notifications, notificationTokens, setIDs, app.clicked = map[uint32]string{42: "n1"}, map[uint32]string{}, nil, nil
		notificationSignal("ActionInvoked", 1)
		if !slices.Equal(app.clicked, []string{"n1"}) {
			t.Errorf("clicked %v", app.clicked)
		}
		if setIDs != nil {
			t.Errorf("presented without a token: %v", setIDs)
		}
	})

	t.Run("a token of a notification not ours goes", func(t *testing.T) {
		notifications, notificationTokens, app.clicked = map[uint32]string{}, map[uint32]string{}, nil
		notificationSignal("ActivationToken", 1)
		if len(notificationTokens) != 0 {
			t.Errorf("kept a token of a notification not ours: %v", notificationTokens)
		}
		notificationSignal("ActionInvoked", 1)
		if app.clicked != nil {
			t.Errorf("clicked %v", app.clicked)
		}
	})
}

// notificationTestApp answers the notifications the backend reports.
type notificationTestApp struct {
	platform.AppHandler
	clicked []string
	actions []string
}

func (a *notificationTestApp) NotificationClicked(id string) { a.clicked = append(a.clicked, id) }
func (a *notificationTestApp) NotificationAction(id, action string) {
	a.actions = append(a.actions, id+" "+action)
}
