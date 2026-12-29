//go:build windows && (amd64 || arm64)

package windows

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"log"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

// TestTrayNumber numbers icons by their IDs, whatever order they come in,
// apart from the numbers NewTray counts.
func TestTrayNumber(t *testing.T) {
	number := func(ids ...string) map[string]uint32 {
		b := &Backend{trays: map[uint32]*tray{}}
		out := map[string]uint32{}
		for _, id := range ids {
			b.nextTray++
			tr := &tray{b: b, id: b.nextTray}
			b.trays[tr.id] = tr
			tr.SetID(id)
			if b.trays[tr.id] != tr || len(b.trays) != int(b.nextTray) {
				t.Fatalf("%q: the icons are %v", id, b.trays)
			}
			out[id] = tr.id
		}
		return out
	}
	a, b := number("app.cpu", "app.memory"), number("app.memory", "app.cpu")
	for id, n := range a {
		if b[id] != n {
			t.Errorf("%q is %#x, then %#x", id, n, b[id])
		}
		if n&(1<<31) == 0 {
			t.Errorf("%q is %#x, which NewTray may count to", id, n)
		}
	}
	if a["app.cpu"] == a["app.memory"] {
		t.Error("two IDs have one number")
	}
	// Without an ID, or with one another icon has, an icon keeps its own.
	if n := number("")[""]; n != 1 {
		t.Errorf("an icon without an ID is %#x", n)
	}
	if twice := number("app.cpu", "app.cpu"); twice["app.cpu"] != 2 {
		t.Errorf("an icon with the ID of another is %#x", twice["app.cpu"])
	}
}

// TestWhiten draws a template image white on a dark taskbar, as macOS
// tints it, keeping its shape.
func TestWhiten(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{0, 0, 0, 255})
	src.SetNRGBA(1, 0, color.NRGBA{0, 0, 0, 56})
	var b bytes.Buffer
	if err := png.Encode(&b, src); err != nil {
		t.Fatal(err)
	}
	out, err := whiten(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	for x, a := range []uint8{255, 56} {
		if c := color.NRGBAModel.Convert(img.At(x, 0)).(color.NRGBA); c != (color.NRGBA{255, 255, 255, a}) {
			t.Errorf("pixel %d is %v", x, c)
		}
	}
}

// TestTrayRefused adds an icon the notification area refuses, of no
// window: it stays unadded, which the next add retries, and the log says
// so once, rather than every time.
func TestTrayRefused(t *testing.T) {
	var out bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&out)
	b := &Backend{trays: map[uint32]*tray{}}
	tr := &tray{b: b, id: 1, tip: "refused"}
	b.trays[tr.id] = tr
	tr.add()
	tr.add()
	if tr.added {
		t.Fatal("an icon the notification area refused is added")
	}
	if n := strings.Count(out.String(), "did not take the tray icon"); n != 1 {
		t.Errorf("the log says %d times that the icon was refused: %q", n, out.String())
	}
	tr.Destroy()
}

// TestTrayNotificationIcon keeps a notification's temporary icon hidden on
// Windows 11 23H2+ (where the XAML tray still shows its balloon) and visible
// on earlier builds (where classic TrayNotify drops balloons for hidden
// icons), both when adding the icon and when showing the balloon.
func TestTrayNotificationIcon(t *testing.T) {
	orig := windowsBuild
	t.Cleanup(func() { windowsBuild = orig })
	b := &Backend{}
	for _, tc := range []struct {
		name   string
		build  uint32
		hidden bool
	}{
		{"Windows 10", 19045, false},
		{"Windows Server 2022", 20348, false},
		{"Windows 11 21H2", 22000, false},
		{"Windows 11 22H2 base", 22621, false},
		{"Windows 11 23H2", 22631, true},
		{"Windows 11 24H2", 26100, true},
	} {
		windowsBuild = func() uint32 { return tc.build }
		for _, flags := range []uint32{0, nifInfo} {
			d := (&tray{b: b, temporary: true}).data(flags)
			if tc.hidden {
				if d.Flags&nifState == 0 || d.State != nisHidden || d.StateMask != nisHidden {
					t.Errorf("%s flags %#x: the temporary icon is not hidden", tc.name, flags)
				}
			} else if d.Flags&nifState != 0 || d.State != 0 || d.StateMask != 0 {
				t.Errorf("%s flags %#x: the temporary icon sets visibility state (%#x/%#x/%#x)", tc.name, flags, d.Flags, d.State, d.StateMask)
			}
			if d := (&tray{b: b}).data(flags); d.Flags&nifState != 0 {
				t.Errorf("%s flags %#x: a tray icon sets its visibility", tc.name, flags)
			}
		}
	}
}

// TestTraysAppearanceTemporary turns the taskbar dark or light while a
// notification's temporary icon shows: it has no handler to tell.
func TestTraysAppearanceTemporary(t *testing.T) {
	b := &Backend{trays: map[uint32]*tray{}}
	tr := &tray{b: b, id: 1, temporary: true}
	tr.dark = !tr.Dark()
	b.trays[tr.id] = tr
	b.traysAppearance()
}

// TestTrayMenuAt opens the menus of icons as Windows 11 opens its own:
// centered on the icon, away from the taskbar by the gap, on whichever
// side of the monitor the taskbar is.
func TestTrayMenuAt(t *testing.T) {
	const gap = 24
	for _, c := range []struct {
		name    string
		icon    rect
		bar     rect
		edge    uint32
		pt      point
		flags   uintptr
		exclude rect
	}{
		{"bottom", rect{1800, 2100, 1840, 2140}, rect{0, 2064, 3840, 2160}, 3,
			point{1820, 2040}, tpmCenterAlign | tpmBottomAlign | tpmVertical, rect{0, 2040, 3840, 2160}},
		{"top", rect{1800, 20, 1840, 60}, rect{0, 0, 3840, 96}, abeTop,
			point{1820, 120}, tpmCenterAlign | tpmVertical, rect{0, 0, 3840, 120}},
		{"left", rect{20, 1800, 60, 1840}, rect{0, 0, 96, 2160}, abeLeft,
			point{120, 1820}, tpmVCenterAlign, rect{0, 0, 120, 2160}},
		{"right", rect{3780, 1800, 3820, 1840}, rect{3744, 0, 3840, 2160}, abeRight,
			point{3720, 1820}, tpmRightAlign | tpmVCenterAlign, rect{3720, 0, 3840, 2160}},
		// A second monitor, left of the primary, with negative
		// coordinates.
		{"bottom, left monitor", rect{-200, 1040, -170, 1070}, rect{-1920, 1032, 0, 1080}, 3,
			point{-185, 1008}, tpmCenterAlign | tpmBottomAlign | tpmVertical, rect{-1920, 1008, 0, 1080}},
	} {
		pt, flags, exclude := trayMenuAt(c.icon, c.bar, c.edge, gap)
		if pt != c.pt || flags != c.flags || exclude != c.exclude {
			t.Errorf("%s: at %v, flags %#x, out of %v; want %v, %#x, %v", c.name, pt, flags, exclude, c.pt, c.flags, c.exclude)
		}
		if !overlaps(c.icon, c.bar) {
			t.Errorf("%s: the icon is not on the taskbar", c.name)
		}
	}
	if overlaps(rect{0, 0, 10, 10}, rect{10, 0, 20, 10}) {
		t.Error("rectangles that touch overlap")
	}
}

type notifyCall struct {
	msg  uint32
	data notifyIconData
}

func stubNotifyIcon(t *testing.T, fn func(msg uint32, d *notifyIconData) (bool, error)) *[]notifyCall {
	t.Helper()
	var calls []notifyCall
	prev := notifyIcon
	notifyIcon = func(msg uint32, d *notifyIconData) (bool, error) {
		calls = append(calls, notifyCall{msg: msg, data: *d})
		if fn != nil {
			return fn(msg, d)
		}
		return true, nil
	}
	t.Cleanup(func() { notifyIcon = prev })
	return &calls
}

func stubDestroyIcon(t *testing.T) *[]uintptr {
	t.Helper()
	var freed []uintptr
	prev := destroyIcon
	destroyIcon = func(icon uintptr) {
		freed = append(freed, icon)
	}
	t.Cleanup(func() { destroyIcon = prev })
	return &freed
}

func stubNotificationIcon(t *testing.T, fn func(image []byte, dpi int) uintptr) *int {
	t.Helper()
	var count int
	prev := notificationIcon
	notificationIcon = func(image []byte, dpi int) uintptr {
		count++
		if fn != nil {
			return fn(image, dpi)
		}
		return 0
	}
	t.Cleanup(func() { notificationIcon = prev })
	return &count
}

type stubTrayHandler struct {
	platform.TrayHandler
	visible []bool
}

func (h *stubTrayHandler) VisibleChanged(v bool) { h.visible = append(h.visible, v) }

func newNotificationTestBackend() *Backend {
	return &Backend{
		appHwnd:        0x1234,
		taskbarCreated: 0xc001,
		trays:          map[uint32]*tray{},
		notifications:  map[string]*notification{},
	}
}

// TestTrayLifecycleClearsNotifications verifies that Destroy, SetVisible(false),
// SetID (only when the ID changes), and TaskbarCreated clear stale notification
// bindings, drop temporary icons on Explorer restart, free custom balloon icons
// exactly once without touching shared LoadIconW handles or sending NIM_MODIFY,
// and never mis-delete a newer tray's binding for the same notification ID.
func TestTrayLifecycleClearsNotifications(t *testing.T) {
	calls := stubNotifyIcon(t, nil)
	freed := stubDestroyIcon(t)
	var nextBalloon uintptr = 0x5000
	stubNotificationIcon(t, func([]byte, int) uintptr {
		nextBalloon++
		return nextBalloon
	})

	b := newNotificationTestBackend()
	handler := &stubTrayHandler{}
	const residentIcon uintptr = 0x1001
	resident := &tray{b: b, h: handler, id: 1, icon: residentIcon, added: true}
	hidden := &tray{b: b, h: &stubTrayHandler{}, id: 2, icon: 0x1002, hidden: true}
	b.trays[resident.id] = resident
	b.trays[hidden.id] = hidden

	// SetVisible(false) clears the bound notification and frees the custom
	// balloon icon once without sending NIM_MODIFY, and SetVisible(true) makes
	// the tray reusable.
	if err := b.showNotification(&platform.Notification{ID: "vis", Title: "Vis", Image: []byte("img")}); err != nil {
		t.Fatal(err)
	}
	visBalloon := resident.balloon
	if visBalloon == 0 || resident.shownAt.IsZero() {
		t.Fatalf("expected custom balloon and shownAt on resident tray: balloon=%#x shownAt=%v", resident.balloon, resident.shownAt)
	}
	beforeCalls, beforeFreed := len(*calls), len(*freed)
	resident.SetVisible(false)
	resident.SetVisible(false) // idempotent when already hidden
	if resident.notification != "" || !resident.shownAt.IsZero() || resident.balloon != 0 || len(b.notifications) != 0 {
		t.Fatalf("SetVisible(false) left stale state: notification=%q shownAt=%v balloon=%#x map=%d",
			resident.notification, resident.shownAt, resident.balloon, len(b.notifications))
	}
	if got := (*calls)[beforeCalls:]; len(got) != 1 || got[0].msg != nimDelete || got[0].data.ID != resident.id {
		t.Fatalf("SetVisible(false) calls = %+v, want single NIM_DELETE", got)
	}
	if got := (*freed)[beforeFreed:]; !slices.Equal(got, []uintptr{visBalloon}) {
		t.Fatalf("SetVisible(false) freed icons = %#x, want [%#x]", got, visBalloon)
	}
	resident.SetVisible(true)
	if !resident.added {
		t.Fatal("SetVisible(true) did not re-add resident tray")
	}

	// SetID keeps the notification when the ID does not change (empty, same,
	// or colliding with another tray), and clears it without NIM_MODIFY when
	// the ID changes.
	hidden.SetID("app.hidden")
	if err := b.showNotification(&platform.Notification{ID: "reid", Title: "ReID", Image: []byte("img")}); err != nil {
		t.Fatal(err)
	}
	if b.notifications["reid"] == nil || b.notifications["reid"].tray != resident {
		t.Fatalf("expected re-shown resident tray to be reused, got %+v", b.notifications["reid"])
	}
	reidBalloon := resident.balloon
	resident.SetID("")
	resident.SetID("app.hidden") // collides with hidden tray
	if resident.notification != "reid" || resident.balloon != reidBalloon || b.notifications["reid"] == nil {
		t.Fatal("no-op SetID (empty or colliding) unexpectedly cleared notification state")
	}
	beforeCalls, beforeFreed = len(*calls), len(*freed)
	oldID := resident.id
	resident.SetID("app.main")
	if resident.notification != "" || !resident.shownAt.IsZero() || resident.balloon != 0 || len(b.notifications) != 0 {
		t.Fatalf("SetID left stale state: notification=%q shownAt=%v balloon=%#x map=%d",
			resident.notification, resident.shownAt, resident.balloon, len(b.notifications))
	}
	if got := (*calls)[beforeCalls:]; len(got) != 2 || got[0].msg != nimDelete || got[0].data.ID != oldID || got[1].msg != nimAdd || got[1].data.ID != resident.id {
		t.Fatalf("SetID calls = %+v, want [NIM_DELETE(%#x) NIM_ADD(%#x)]", got, oldID, resident.id)
	}
	if got := (*freed)[beforeFreed:]; !slices.Equal(got, []uintptr{reidBalloon}) {
		t.Fatalf("SetID freed icons = %#x, want [%#x]", got, reidBalloon)
	}
	// Repeating SetID with the same ID must not touch a newly shown notification.
	if err := b.showNotification(&platform.Notification{ID: "r1", Title: "R1", Image: []byte("img")}); err != nil {
		t.Fatal(err)
	}
	r1Balloon := resident.balloon
	resident.SetID("app.main")
	if resident.notification != "r1" || resident.balloon != r1Balloon || b.notifications["r1"] == nil {
		t.Fatal("no-op SetID with identical ID cleared notification state")
	}

	// TaskbarCreated unbinds notifications on all trays, drops temporary trays
	// without NIM_DELETE/NIM_MODIFY or destroying shared LoadIconW handles,
	// frees custom balloon icons once, and re-adds only visible persistent trays.
	if err := b.showNotification(&platform.Notification{ID: "t1", Title: "T1", Image: []byte("img")}); err != nil {
		t.Fatal(err)
	}
	temp := b.notifications["t1"].tray
	if temp == nil || !temp.temporary {
		t.Fatalf("expected temporary tray for concurrent notification, got %+v", temp)
	}
	t1Balloon := temp.balloon
	beforeCalls, beforeFreed = len(*calls), len(*freed)
	if _, handled := b.appMessage(b.taskbarCreated, 0, 0); !handled {
		t.Fatal("appMessage did not handle TaskbarCreated")
	}
	if resident.notification != "" || !resident.shownAt.IsZero() || resident.balloon != 0 || len(b.notifications) != 0 {
		t.Fatalf("TaskbarCreated left stale notifications: resident=%q shownAt=%v balloon=%#x map=%d",
			resident.notification, resident.shownAt, resident.balloon, len(b.notifications))
	}
	if len(b.trays) != 2 || b.trays[resident.id] != resident || b.trays[hidden.id] != hidden || b.trays[temp.id] != nil {
		t.Fatalf("TaskbarCreated trays = %v, want only persistent trays", b.trays)
	}
	if got := (*calls)[beforeCalls:]; len(got) != 1 || got[0].msg != nimAdd || got[0].data.ID != resident.id {
		t.Fatalf("TaskbarCreated calls = %+v, want single NIM_ADD for visible resident %#x", got, resident.id)
	}
	resetFreed := (*freed)[beforeFreed:]
	if len(resetFreed) != 2 || !slices.Contains(resetFreed, r1Balloon) || !slices.Contains(resetFreed, t1Balloon) {
		t.Fatalf("TaskbarCreated freed icons = %#x, want {%#x, %#x}", resetFreed, r1Balloon, t1Balloon)
	}
	if temp.icon != 0 && slices.Contains(resetFreed, temp.icon) {
		t.Fatalf("TaskbarCreated destroyed temporary tray's shared LoadIconW handle %#x", temp.icon)
	}
	// A second TaskbarCreated must not double-free balloon icons.
	beforeFreed = len(*freed)
	b.appMessage(b.taskbarCreated, 0, 0)
	if len((*freed)[beforeFreed:]) != 0 {
		t.Fatalf("repeated TaskbarCreated freed icons again: %#x", (*freed)[beforeFreed:])
	}

	// Destroy clears the bound notification and frees the custom balloon icon
	// and persistent tray icon once without sending NIM_MODIFY, and is idempotent.
	if err := b.showNotification(&platform.Notification{ID: "bye", Title: "Bye", Image: []byte("img")}); err != nil {
		t.Fatal(err)
	}
	byeBalloon := resident.balloon
	beforeCalls, beforeFreed = len(*calls), len(*freed)
	resident.Destroy()
	resident.Destroy() // idempotent
	if resident.notification != "" || !resident.shownAt.IsZero() || resident.balloon != 0 || len(b.notifications) != 0 || b.trays[resident.id] != nil {
		t.Fatalf("Destroy left stale state: notification=%q balloon=%#x map=%d tray=%v",
			resident.notification, resident.balloon, len(b.notifications), b.trays[resident.id])
	}
	if got := (*calls)[beforeCalls:]; len(got) != 1 || got[0].msg != nimDelete || got[0].data.ID != resident.id {
		t.Fatalf("Destroy calls = %+v, want single NIM_DELETE", got)
	}
	if got := (*freed)[beforeFreed:]; !slices.Equal(got, []uintptr{byeBalloon, residentIcon}) {
		t.Fatalf("Destroy freed icons = %#x, want [%#x %#x]", got, byeBalloon, residentIcon)
	}

	// Stale owner guard: clearing an older tray (directly or via Destroy /
	// SetVisible / SetID) whose notification ID now points to a newer tray must
	// free only the older tray's balloon and preserve the newer tray's binding.
	newer := &tray{b: b, h: &stubTrayHandler{}, id: 10, added: true, notification: "shared", balloon: 0x9001, shownAt: time.Now()}
	stale := &tray{b: b, h: &stubTrayHandler{}, id: 11, added: true, notification: "shared", balloon: 0x9002, shownAt: time.Now()}
	b.trays[newer.id] = newer
	b.trays[stale.id] = stale
	b.notifications["shared"] = &notification{tray: newer}

	beforeFreed = len(*freed)
	stale.clearNotification()
	stale.clearNotification() // idempotent
	if b.notifications["shared"] == nil || b.notifications["shared"].tray != newer {
		t.Fatalf("stale clearNotification removed newer tray's binding: %v", b.notifications["shared"])
	}
	if stale.notification != "" || !stale.shownAt.IsZero() || stale.balloon != 0 {
		t.Fatalf("stale tray not cleared: notification=%q shownAt=%v balloon=%#x", stale.notification, stale.shownAt, stale.balloon)
	}
	if newer.notification != "shared" || newer.balloon != 0x9001 {
		t.Fatalf("newer tray mutated: notification=%q balloon=%#x", newer.notification, newer.balloon)
	}
	if got := (*freed)[beforeFreed:]; !slices.Equal(got, []uintptr{0x9002}) {
		t.Fatalf("stale clearNotification freed = %#x, want [0x9002]", got)
	}
	// Verify Destroy on another stale tray also leaves newer's binding intact.
	stale2 := &tray{b: b, h: &stubTrayHandler{}, id: 12, added: true, temporary: true, icon: 0x7777, notification: "shared", balloon: 0x9003, shownAt: time.Now()}
	b.trays[stale2.id] = stale2
	beforeFreed = len(*freed)
	stale2.Destroy()
	if b.notifications["shared"] == nil || b.notifications["shared"].tray != newer {
		t.Fatalf("stale Destroy removed newer tray's binding: %v", b.notifications["shared"])
	}
	if got := (*freed)[beforeFreed:]; !slices.Equal(got, []uintptr{0x9003}) {
		t.Fatalf("stale Destroy freed = %#x, want [0x9003] (must not free shared icon 0x7777)", got)
	}
}

// TestShowNotificationTempAddPaths covers all temporary tray creation paths:
// (a) NIM_ADD succeeds, (b) NIM_ADD fails and fallback NIM_MODIFY succeeds,
// (c) both NIM_ADD and fallback NIM_MODIFY fail (abort before creating balloon
// HICON, registering b.notifications, or sending balloon NIM_MODIFY), and
// (d) balloon NIM_MODIFY fails after add succeeds.
func TestShowNotificationTempAddPaths(t *testing.T) {
	t.Run("nimAdd succeeds", func(t *testing.T) {
		calls := stubNotifyIcon(t, nil)
		freed := stubDestroyIcon(t)
		const balloonHandle uintptr = 0x6001
		iconCalls := stubNotificationIcon(t, func([]byte, int) uintptr { return balloonHandle })

		b := newNotificationTestBackend()
		if err := b.showNotification(&platform.Notification{ID: "a", Title: "A", Image: []byte("img")}); err != nil {
			t.Fatalf("showNotification failed: %v", err)
		}
		if *iconCalls != 1 {
			t.Fatalf("notificationIcon calls = %d, want 1", *iconCalls)
		}
		if len(*calls) != 2 || (*calls)[0].msg != nimAdd || (*calls)[0].data.Flags&nifInfo != 0 ||
			(*calls)[1].msg != nimModify || (*calls)[1].data.Flags&nifInfo == 0 || (*calls)[1].data.BalloonIcon != balloonHandle {
			t.Fatalf("calls = %+v, want [NIM_ADD, balloon NIM_MODIFY]", *calls)
		}
		n := b.notifications["a"]
		if n == nil || n.tray == nil || !n.tray.temporary || !n.tray.added || n.tray.balloon != balloonHandle || n.tray.shownAt.IsZero() {
			t.Fatalf("unexpected notification state: %+v", n)
		}
		sharedIcon := n.tray.icon
		b.RemoveNotification("a")
		if len(b.trays) != 0 || len(b.notifications) != 0 {
			t.Fatalf("RemoveNotification left state: trays=%d notifications=%d", len(b.trays), len(b.notifications))
		}
		if !slices.Equal(*freed, []uintptr{balloonHandle}) {
			t.Fatalf("freed icons = %#x, want [%#x] (shared LoadIconW=%#x)", *freed, balloonHandle, sharedIcon)
		}
	})

	t.Run("nimAdd fails fallback nimModify succeeds", func(t *testing.T) {
		var out bytes.Buffer
		prevLog := log.Writer()
		t.Cleanup(func() { log.SetOutput(prevLog) })
		log.SetOutput(&out)

		calls := stubNotifyIcon(t, func(msg uint32, _ *notifyIconData) (bool, error) {
			if msg == nimAdd {
				return false, errors.New("timeout")
			}
			return true, nil
		})
		freed := stubDestroyIcon(t)
		const balloonHandle uintptr = 0x6002
		iconCalls := stubNotificationIcon(t, func([]byte, int) uintptr { return balloonHandle })

		b := newNotificationTestBackend()
		if err := b.showNotification(&platform.Notification{ID: "b", Title: "B", Image: []byte("img")}); err != nil {
			t.Fatalf("showNotification failed on fallback add: %v", err)
		}
		if *iconCalls != 1 {
			t.Fatalf("notificationIcon calls = %d, want 1", *iconCalls)
		}
		if len(*calls) != 3 ||
			(*calls)[0].msg != nimAdd || (*calls)[0].data.Flags&nifInfo != 0 ||
			(*calls)[1].msg != nimModify || (*calls)[1].data.Flags&nifInfo != 0 ||
			(*calls)[2].msg != nimModify || (*calls)[2].data.Flags&nifInfo == 0 || (*calls)[2].data.BalloonIcon != balloonHandle {
			t.Fatalf("calls = %+v, want [NIM_ADD, fallback NIM_MODIFY, balloon NIM_MODIFY]", *calls)
		}
		if out.Len() != 0 {
			t.Errorf("fallback add unexpectedly logged: %q", out.String())
		}
		n := b.notifications["b"]
		if n == nil || n.tray == nil || !n.tray.added || n.tray.balloon != balloonHandle {
			t.Fatalf("unexpected notification state: %+v", n)
		}
		b.RemoveNotification("b")
		if !slices.Equal(*freed, []uintptr{balloonHandle}) {
			t.Fatalf("freed icons = %#x, want [%#x]", *freed, balloonHandle)
		}
	})

	t.Run("nimAdd and fallback nimModify both fail", func(t *testing.T) {
		var out bytes.Buffer
		prevLog := log.Writer()
		t.Cleanup(func() { log.SetOutput(prevLog) })
		log.SetOutput(&out)

		calls := stubNotifyIcon(t, func(uint32, *notifyIconData) (bool, error) {
			return false, errors.New("refused")
		})
		freed := stubDestroyIcon(t)
		iconCalls := stubNotificationIcon(t, func([]byte, int) uintptr { return 0x6003 })

		b := newNotificationTestBackend()
		err := b.showNotification(&platform.Notification{ID: "c", Title: "C", Image: []byte("img")})
		if err == nil {
			t.Fatal("showNotification succeeded when temporary tray add failed")
		}
		if len(b.trays) != 0 || len(b.notifications) != 0 {
			t.Fatalf("failed add leaked state: trays=%d notifications=%d", len(b.trays), len(b.notifications))
		}
		if *iconCalls != 0 {
			t.Fatalf("notificationIcon called %d times after failed add, want 0", *iconCalls)
		}
		if len(*freed) != 0 {
			t.Fatalf("destroyIcon called after failed add: %#x", *freed)
		}
		if len(*calls) != 2 ||
			(*calls)[0].msg != nimAdd || (*calls)[0].data.Flags&nifInfo != 0 ||
			(*calls)[1].msg != nimModify || (*calls)[1].data.Flags&nifInfo != 0 {
			t.Fatalf("calls = %+v, want only [NIM_ADD, fallback NIM_MODIFY] without balloon NIM_MODIFY or NIM_DELETE", *calls)
		}
	})

	t.Run("balloon nimModify fails", func(t *testing.T) {
		calls := stubNotifyIcon(t, func(msg uint32, d *notifyIconData) (bool, error) {
			if msg == nimModify && d.Flags&nifInfo != 0 {
				return false, errors.New("balloon failed")
			}
			return true, nil
		})
		freed := stubDestroyIcon(t)
		const balloonHandle uintptr = 0x6004
		iconCalls := stubNotificationIcon(t, func([]byte, int) uintptr { return balloonHandle })

		b := newNotificationTestBackend()
		err := b.showNotification(&platform.Notification{ID: "d", Title: "D", Image: []byte("img")})
		if err == nil {
			t.Fatal("showNotification succeeded when balloon NIM_MODIFY failed")
		}
		if *iconCalls != 1 {
			t.Fatalf("notificationIcon calls = %d, want 1", *iconCalls)
		}
		if len(b.trays) != 0 || len(b.notifications) != 0 {
			t.Fatalf("failed balloon modify leaked state: trays=%d notifications=%d", len(b.trays), len(b.notifications))
		}
		if len(*calls) != 3 ||
			(*calls)[0].msg != nimAdd || (*calls)[0].data.Flags&nifInfo != 0 ||
			(*calls)[1].msg != nimModify || (*calls)[1].data.Flags&nifInfo == 0 ||
			(*calls)[2].msg != nimDelete {
			t.Fatalf("calls = %+v, want [NIM_ADD, balloon NIM_MODIFY, NIM_DELETE]", *calls)
		}
		if !slices.Equal(*freed, []uintptr{balloonHandle}) {
			t.Fatalf("freed icons = %#x, want [%#x]", *freed, balloonHandle)
		}
	})
}

type hiddenBoundsTrayHandler struct {
	visible []bool
}

func (*hiddenBoundsTrayHandler) Clicked()              {}
func (*hiddenBoundsTrayHandler) RightClicked()         {}
func (*hiddenBoundsTrayHandler) MenuWillOpen()         {}
func (*hiddenBoundsTrayHandler) AppearanceChanged()    {}
func (*hiddenBoundsTrayHandler) FileDragOver(bool)     {}
func (*hiddenBoundsTrayHandler) FilesDropped([]string) {}
func (h *hiddenBoundsTrayHandler) VisibleChanged(visible bool) {
	h.visible = append(h.visible, visible)
}

// TestTrayHiddenBoundsDoesNotReadd checks that querying Bounds, rect or
// menuPlacement on a hidden or destroyed tray icon returns empty without
// re-adding it to the notification area, while first-time Bounds on a
// visible icon and SetVisible(true) still add it once.
func TestTrayHiddenBoundsDoesNotReadd(t *testing.T) {
	origGetRect := notifyIconGetRect
	origBuild := windowsBuild
	t.Cleanup(func() {
		notifyIconGetRect = origGetRect
		windowsBuild = origBuild
	})

	var adds, deletes, getRects int
	wantRect := rect{Left: 1800, Top: 2100, Right: 1840, Bottom: 2140}
	stubNotifyIcon(t, func(msg uint32, _ *notifyIconData) (bool, error) {
		switch msg {
		case nimAdd:
			adds++
		case nimDelete:
			deletes++
		}
		return true, nil
	})
	notifyIconGetRect = func(uintptr, uint32) (rect, bool) {
		getRects++
		return wantRect, true
	}
	windowsBuild = func() uint32 { return 22631 }

	b := &Backend{trays: map[uint32]*tray{}}
	h := &hiddenBoundsTrayHandler{}
	tr := &tray{b: b, h: h, id: 1}
	b.trays[tr.id] = tr

	// A visible icon not yet added by wmAppTrayAdd is added on first Bounds query.
	if got := tr.Bounds(); got.Width <= 0 || got.Height <= 0 {
		t.Fatalf("first Bounds() = %+v, want non-empty rect", got)
	}
	if !tr.added || adds != 1 || getRects != 1 {
		t.Fatalf("after first Bounds(): added=%v adds=%d getRects=%d, want true 1 1", tr.added, adds, getRects)
	}

	// Hide the icon, then query Bounds/rect/menuPlacement repeatedly:
	// none may re-add the icon or query Shell_NotifyIconGetRect.
	tr.SetVisible(false)
	if tr.added || tr.Visible() || deletes != 1 {
		t.Fatalf("after SetVisible(false): added=%v visible=%v deletes=%d, want false false 1", tr.added, tr.Visible(), deletes)
	}
	for range 3 {
		if r, ok := tr.rect(); ok || r != (rect{}) {
			t.Fatalf("hidden rect() = (%+v, %v), want zero false", r, ok)
		}
		if got := tr.Bounds(); got != (platform.Rect{}) {
			t.Fatalf("hidden Bounds() = %+v, want zero", got)
		}
		if _, _, _, ok := tr.menuPlacement(); ok {
			t.Fatal("hidden menuPlacement() = true, want false")
		}
	}
	if tr.added || tr.Visible() || adds != 1 || getRects != 1 {
		t.Fatalf("after hidden queries: added=%v visible=%v adds=%d getRects=%d, want false false 1 1", tr.added, tr.Visible(), adds, getRects)
	}

	// Showing it again adds the icon once and Bounds works again.
	tr.SetVisible(true)
	if !tr.added || !tr.Visible() || adds != 2 {
		t.Fatalf("after SetVisible(true): added=%v visible=%v adds=%d, want true true 2", tr.added, tr.Visible(), adds)
	}
	if r, ok := tr.rect(); !ok || r != wantRect {
		t.Fatalf("restored rect() = (%+v, %v), want (%+v, true)", r, ok, wantRect)
	}
	if got := tr.Bounds(); got.Width <= 0 || got.Height <= 0 {
		t.Fatalf("restored Bounds() = %+v, want non-empty rect", got)
	}
	if adds != 2 || getRects != 3 {
		t.Fatalf("after restored queries: adds=%d getRects=%d, want 2 3", adds, getRects)
	}
	if len(h.visible) != 2 || h.visible[0] != false || h.visible[1] != true {
		t.Fatalf("VisibleChanged calls = %v, want [false true]", h.visible)
	}

	// Destroying the icon deletes it; subsequent Bounds and SetVisible(true) do not re-add it.
	tr.Destroy()
	if tr.added || tr.Visible() || deletes != 2 {
		t.Fatalf("after Destroy(): added=%v visible=%v deletes=%d, want false false 2", tr.added, tr.Visible(), deletes)
	}
	for range 2 {
		if r, ok := tr.rect(); ok || r != (rect{}) {
			t.Fatalf("destroyed rect() = (%+v, %v), want zero false", r, ok)
		}
		if got := tr.Bounds(); got != (platform.Rect{}) {
			t.Fatalf("destroyed Bounds() = %+v, want zero", got)
		}
	}
	tr.SetVisible(true)
	if tr.added || tr.Visible() || adds != 2 || getRects != 3 {
		t.Fatalf("after destroyed queries: added=%v visible=%v adds=%d getRects=%d, want false false 2 3", tr.added, tr.Visible(), adds, getRects)
	}

	// Hiding an icon before it was ever added must also keep Bounds from adding it.
	tr2 := &tray{b: b, h: &hiddenBoundsTrayHandler{}, id: 2}
	b.trays[tr2.id] = tr2
	tr2.SetVisible(false)
	if got := tr2.Bounds(); got != (platform.Rect{}) {
		t.Fatalf("never-added hidden Bounds() = %+v, want zero", got)
	}
	if tr2.added || adds != 2 || deletes != 2 || getRects != 3 {
		t.Fatalf("after never-added hidden Bounds(): added=%v adds=%d deletes=%d getRects=%d, want false 2 2 3", tr2.added, adds, deletes, getRects)
	}
	tr2.Destroy()
}
