//go:build windows && (amd64 || arm64)

package windows

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/egoist/mygo/internal/platform"
)

func decodeNotificationUTF16(t *testing.T, label string, buf []uint16) string {
	t.Helper()
	nul := -1
	for i, u := range buf {
		if u == 0 {
			nul = i
			break
		}
	}
	if nul < 0 {
		t.Fatalf("%s: missing NUL terminator", label)
	}
	units := buf[:nul]
	for i := 0; i < len(units); i++ {
		u := units[i]
		switch {
		case u >= 0xD800 && u <= 0xDBFF:
			if i+1 >= len(units) || units[i+1] < 0xDC00 || units[i+1] > 0xDFFF {
				t.Fatalf("%s: unpaired high surrogate %#04x at index %d", label, u, i)
			}
			i++
		case u >= 0xDC00 && u <= 0xDFFF:
			t.Fatalf("%s: unpaired low surrogate %#04x at index %d", label, u, i)
		}
	}
	got := string(utf16.Decode(units))
	if strings.ContainsRune(got, '\uFFFD') {
		t.Fatalf("%s: decoded string contains U+FFFD: %q", label, got)
	}
	return got
}

// TestShowNotificationTextFields verifies that title-only notifications move
// Title into NOTIFYICONDATAW.Info (szInfo) so Shell_NotifyIconW shows a
// balloon instead of dismissing it, while keeping all other field combinations
// unchanged.
func TestShowNotificationTextFields(t *testing.T) {
	calls := stubNotifyIcon(t, nil)
	stubDestroyIcon(t)
	stubNotificationIcon(t, nil)

	b := newNotificationTestBackend()
	resident := &tray{b: b, h: &stubTrayHandler{}, id: 1, icon: 0x1001, added: true}
	b.trays[resident.id] = resident

	cases := []struct {
		name      string
		title     string
		subtitle  string
		body      string
		wantTitle string
		wantInfo  string
	}{
		{
			name:      "title only",
			title:     "Done",
			wantTitle: "",
			wantInfo:  "Done",
		},
		{
			name:      "title and body",
			title:     "Build",
			body:      "Finished",
			wantTitle: "Build",
			wantInfo:  "Finished",
		},
		{
			name:      "title and subtitle with empty body",
			title:     "Build",
			subtitle:  "CI",
			wantTitle: "Build",
			wantInfo:  "CI\n",
		},
		{
			name:      "title subtitle and body",
			title:     "Build",
			subtitle:  "CI",
			body:      "Finished",
			wantTitle: "Build",
			wantInfo:  "CI\nFinished",
		},
		{
			name:      "subtitle only",
			subtitle:  "CI",
			wantTitle: "",
			wantInfo:  "CI\n",
		},
		{
			name:      "body only",
			body:      "Finished",
			wantTitle: "",
			wantInfo:  "Finished",
		},
		{
			name:      "all empty",
			wantTitle: "",
			wantInfo:  "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := len(*calls)
			id := "n-" + strings.ReplaceAll(tc.name, " ", "-")
			err := b.showNotification(&platform.Notification{
				ID:       id,
				Title:    tc.title,
				Subtitle: tc.subtitle,
				Body:     tc.body,
			})
			if err != nil {
				t.Fatalf("showNotification failed: %v", err)
			}
			gotCalls := (*calls)[before:]
			if len(gotCalls) != 1 || gotCalls[0].msg != nimModify {
				t.Fatalf("calls = %+v, want single NIM_MODIFY on persistent tray", gotCalls)
			}
			d := gotCalls[0].data
			if d.Flags&nifInfo == 0 {
				t.Fatalf("d.Flags = %#x, want nifInfo set", d.Flags)
			}
			gotTitle := decodeNotificationUTF16(t, "InfoTitle", d.InfoTitle[:])
			gotInfo := decodeNotificationUTF16(t, "Info", d.Info[:])
			if gotTitle != tc.wantTitle {
				t.Errorf("InfoTitle = %q, want %q", gotTitle, tc.wantTitle)
			}
			if gotInfo != tc.wantInfo {
				t.Errorf("Info = %q, want %q", gotInfo, tc.wantInfo)
			}
			if tc.wantInfo == "" && d.Info[0] != 0 {
				t.Errorf("Info[0] = %#04x, want 0", d.Info[0])
			}
			if tc.wantTitle == "" && d.InfoTitle[0] != 0 {
				t.Errorf("InfoTitle[0] = %#04x, want 0", d.InfoTitle[0])
			}

			// Clean up the notification on the resident tray for the next subtest.
			b.RemoveNotification(id)
		})
	}
}

// TestShowNotificationTitleOnlyTruncation checks long title-only notifications
// at the 63/64 (InfoTitle) and 255/256 (Info) UTF-16 boundaries as well as
// supplementary-plane emoji surrogate pairs, verifying that title-only text
// now uses the full 256-unit Info buffer without splitting surrogates.
func TestShowNotificationTitleOnlyTruncation(t *testing.T) {
	calls := stubNotifyIcon(t, nil)
	stubDestroyIcon(t)
	stubNotificationIcon(t, nil)

	b := newNotificationTestBackend()
	resident := &tray{b: b, h: &stubTrayHandler{}, id: 1, icon: 0x1001, added: true}
	b.trays[resident.id] = resident

	var sample notifyIconData
	titleLimit := len(sample.InfoTitle) - 1 // 63
	infoLimit := len(sample.Info) - 1       // 255

	cases := []struct {
		name     string
		title    string
		wantInfo string
	}{
		{
			name:     "63 ascii units",
			title:    strings.Repeat("a", titleLimit),
			wantInfo: strings.Repeat("a", titleLimit),
		},
		{
			name:     "64 ascii units exceeds InfoTitle but fits Info",
			title:    strings.Repeat("a", titleLimit+1),
			wantInfo: strings.Repeat("a", titleLimit+1),
		},
		{
			name:     "emoji across 63/64 boundary fits intact in Info",
			title:    strings.Repeat("a", titleLimit-1) + "😀",
			wantInfo: strings.Repeat("a", titleLimit-1) + "😀",
		},
		{
			name:     "255 ascii units exact Info fit",
			title:    strings.Repeat("a", infoLimit),
			wantInfo: strings.Repeat("a", infoLimit),
		},
		{
			name:     "256 ascii units truncated to 255",
			title:    strings.Repeat("a", infoLimit+1),
			wantInfo: strings.Repeat("a", infoLimit),
		},
		{
			name:     "emoji exact fit at 255 UTF-16 units",
			title:    strings.Repeat("a", infoLimit-2) + "😀",
			wantInfo: strings.Repeat("a", infoLimit-2) + "😀",
		},
		{
			name:     "emoji exact fit at 255 units with trailing rune",
			title:    strings.Repeat("a", infoLimit-2) + "😀z",
			wantInfo: strings.Repeat("a", infoLimit-2) + "😀",
		},
		{
			name:     "emoji straddling 255/256 Info boundary dropped whole",
			title:    strings.Repeat("a", infoLimit-1) + "😀",
			wantInfo: strings.Repeat("a", infoLimit-1),
		},
		{
			name:     "emoji straddling 255/256 Info boundary with tail",
			title:    strings.Repeat("a", infoLimit-1) + "😀z",
			wantInfo: strings.Repeat("a", infoLimit-1),
		},
		{
			name:     "repeated emojis across Info boundary",
			title:    strings.Repeat("😀", len(sample.Info)),
			wantInfo: strings.Repeat("😀", infoLimit/2),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := len(*calls)
			if err := b.showNotification(&platform.Notification{ID: "long", Title: tc.title}); err != nil {
				t.Fatalf("showNotification failed: %v", err)
			}
			gotCalls := (*calls)[before:]
			if len(gotCalls) != 1 || gotCalls[0].msg != nimModify {
				t.Fatalf("calls = %+v, want single NIM_MODIFY", gotCalls)
			}
			d := gotCalls[0].data
			if d.Flags&nifInfo == 0 {
				t.Fatalf("d.Flags = %#x, want nifInfo set", d.Flags)
			}
			if gotTitle := decodeNotificationUTF16(t, "InfoTitle", d.InfoTitle[:]); gotTitle != "" {
				t.Errorf("InfoTitle = %q, want empty", gotTitle)
			}
			if gotInfo := decodeNotificationUTF16(t, "Info", d.Info[:]); gotInfo != tc.wantInfo {
				t.Errorf("Info len=%d %q, want len=%d %q", len(gotInfo), gotInfo, len(tc.wantInfo), tc.wantInfo)
			}
			b.RemoveNotification("long")
		})
	}
}

// TestRemoveNotificationPersistentTraySendsEmptyInfo verifies that explicit
// RemoveNotification on a persistent tray still dismisses the balloon by
// sending NIF_INFO with an empty szInfo.
func TestRemoveNotificationPersistentTraySendsEmptyInfo(t *testing.T) {
	calls := stubNotifyIcon(t, nil)
	freed := stubDestroyIcon(t)
	const balloonHandle uintptr = 0x7101
	stubNotificationIcon(t, func([]byte, int) uintptr { return balloonHandle })

	b := newNotificationTestBackend()
	resident := &tray{b: b, h: &stubTrayHandler{}, id: 1, icon: 0x1001, added: true}
	b.trays[resident.id] = resident

	if err := b.showNotification(&platform.Notification{ID: "dismiss", Title: "Done", Image: []byte("img")}); err != nil {
		t.Fatalf("showNotification failed: %v", err)
	}
	if len(*calls) != 1 || (*calls)[0].msg != nimModify {
		t.Fatalf("show calls = %+v, want single NIM_MODIFY", *calls)
	}
	if got := decodeNotificationUTF16(t, "show.Info", (*calls)[0].data.Info[:]); got != "Done" {
		t.Fatalf("show Info = %q, want %q", got, "Done")
	}

	beforeRemove := len(*calls)
	b.RemoveNotification("dismiss")

	gotCalls := (*calls)[beforeRemove:]
	if len(gotCalls) != 1 || gotCalls[0].msg != nimModify {
		t.Fatalf("remove calls = %+v, want single NIM_MODIFY", gotCalls)
	}
	d := gotCalls[0].data
	if d.Flags&nifInfo == 0 {
		t.Fatalf("dismiss d.Flags = %#x, want nifInfo set", d.Flags)
	}
	if d.Info[0] != 0 {
		t.Fatalf("dismiss d.Info[0] = %#04x, want 0 (empty szInfo)", d.Info[0])
	}
	if d.InfoTitle[0] != 0 {
		t.Fatalf("dismiss d.InfoTitle[0] = %#04x, want 0", d.InfoTitle[0])
	}
	if len(b.notifications) != 0 || resident.notification != "" || !resident.shownAt.IsZero() || resident.balloon != 0 {
		t.Fatalf("RemoveNotification left state: map=%d notification=%q shownAt=%v balloon=%#x",
			len(b.notifications), resident.notification, resident.shownAt, resident.balloon)
	}
	if !slices.Equal(*freed, []uintptr{balloonHandle}) {
		t.Fatalf("freed icons = %#x, want [%#x]", *freed, balloonHandle)
	}
}

// TestTitleOnlyNotificationFailedModifyCleansUp verifies that when the balloon
// NIM_MODIFY fails for a title-only notification with a custom image, the
// custom balloon HICON is freed and notification state is cleaned up on both
// persistent-tray and temporary-tray paths.
func TestTitleOnlyNotificationFailedModifyCleansUp(t *testing.T) {
	t.Run("persistent tray", func(t *testing.T) {
		calls := stubNotifyIcon(t, func(msg uint32, d *notifyIconData) (bool, error) {
			if msg == nimModify && d.Flags&nifInfo != 0 && d.Info[0] != 0 {
				return false, errors.New("balloon failed")
			}
			return true, nil
		})
		freed := stubDestroyIcon(t)
		const balloonHandle uintptr = 0x7201
		iconCalls := stubNotificationIcon(t, func([]byte, int) uintptr { return balloonHandle })

		b := newNotificationTestBackend()
		const residentIcon uintptr = 0x1001
		resident := &tray{b: b, h: &stubTrayHandler{}, id: 1, icon: residentIcon, added: true}
		b.trays[resident.id] = resident

		err := b.showNotification(&platform.Notification{ID: "fail-persist", Title: "Done", Image: []byte("img")})
		if err == nil {
			t.Fatal("showNotification succeeded when balloon NIM_MODIFY failed")
		}
		if *iconCalls != 1 {
			t.Fatalf("notificationIcon calls = %d, want 1", *iconCalls)
		}
		if len(*calls) != 2 || (*calls)[0].msg != nimModify || (*calls)[1].msg != nimModify {
			t.Fatalf("calls = %+v, want [failed balloon NIM_MODIFY, cleanup empty-balloon NIM_MODIFY]", *calls)
		}
		first := (*calls)[0].data
		if first.Flags&nifInfo == 0 || first.BalloonIcon != balloonHandle || first.InfoFlags&niifLargeIcon == 0 {
			t.Fatalf("failed balloon call = %+v, want nifInfo + custom BalloonIcon + niifLargeIcon", first)
		}
		if got := decodeNotificationUTF16(t, "first.Info", first.Info[:]); got != "Done" {
			t.Fatalf("failed balloon Info = %q, want %q", got, "Done")
		}
		if got := decodeNotificationUTF16(t, "first.InfoTitle", first.InfoTitle[:]); got != "" {
			t.Fatalf("failed balloon InfoTitle = %q, want empty", got)
		}
		second := (*calls)[1].data
		if second.Flags&nifInfo == 0 || second.Info[0] != 0 || second.InfoTitle[0] != 0 {
			t.Fatalf("cleanup call = %+v, want nifInfo with empty Info and InfoTitle", second)
		}
		if !slices.Equal(*freed, []uintptr{balloonHandle}) {
			t.Fatalf("freed icons = %#x, want [%#x] (must not free resident icon %#x)", *freed, balloonHandle, residentIcon)
		}
		if len(b.notifications) != 0 || resident.notification != "" || resident.balloon != 0 || !resident.shownAt.IsZero() {
			t.Fatalf("failed modify left state on persistent tray: map=%d notification=%q balloon=%#x shownAt=%v",
				len(b.notifications), resident.notification, resident.balloon, resident.shownAt)
		}
		if b.trays[resident.id] != resident || !resident.added {
			t.Fatalf("persistent tray unexpectedly removed or marked unadded: trays=%v added=%v", b.trays, resident.added)
		}
	})

	t.Run("temporary tray", func(t *testing.T) {
		calls := stubNotifyIcon(t, func(msg uint32, d *notifyIconData) (bool, error) {
			if msg == nimModify && d.Flags&nifInfo != 0 {
				return false, errors.New("balloon failed")
			}
			return true, nil
		})
		freed := stubDestroyIcon(t)
		const balloonHandle uintptr = 0x7202
		iconCalls := stubNotificationIcon(t, func([]byte, int) uintptr { return balloonHandle })

		b := newNotificationTestBackend()
		err := b.showNotification(&platform.Notification{ID: "fail-temp", Title: "Done", Image: []byte("img")})
		if err == nil {
			t.Fatal("showNotification succeeded when balloon NIM_MODIFY failed")
		}
		if *iconCalls != 1 {
			t.Fatalf("notificationIcon calls = %d, want 1", *iconCalls)
		}
		if len(*calls) != 3 ||
			(*calls)[0].msg != nimAdd || (*calls)[0].data.Flags&nifInfo != 0 ||
			(*calls)[1].msg != nimModify || (*calls)[1].data.Flags&nifInfo == 0 ||
			(*calls)[2].msg != nimDelete {
			t.Fatalf("calls = %+v, want [NIM_ADD, balloon NIM_MODIFY, NIM_DELETE]", *calls)
		}
		balloon := (*calls)[1].data
		if balloon.BalloonIcon != balloonHandle || balloon.InfoFlags&niifLargeIcon == 0 {
			t.Fatalf("balloon call = %+v, want BalloonIcon=%#x and niifLargeIcon", balloon, balloonHandle)
		}
		if got := decodeNotificationUTF16(t, "balloon.Info", balloon.Info[:]); got != "Done" {
			t.Fatalf("balloon Info = %q, want %q", got, "Done")
		}
		if got := decodeNotificationUTF16(t, "balloon.InfoTitle", balloon.InfoTitle[:]); got != "" {
			t.Fatalf("balloon InfoTitle = %q, want empty", got)
		}
		if !slices.Equal(*freed, []uintptr{balloonHandle}) {
			t.Fatalf("freed icons = %#x, want [%#x]", *freed, balloonHandle)
		}
		if len(b.trays) != 0 || len(b.notifications) != 0 {
			t.Fatalf("failed modify leaked state: trays=%d notifications=%d", len(b.trays), len(b.notifications))
		}
	})
}

// TestTitleOnlyNotificationTrayPaths checks title-only notifications on both
// the persistent-tray reuse path and the temporary-tray path across Windows 11
// 23H2+ (NIS_HIDDEN temporary icon) and Windows 10 (non-hidden temporary icon).
func TestTitleOnlyNotificationTrayPaths(t *testing.T) {
	origBuild := windowsBuild
	t.Cleanup(func() { windowsBuild = origBuild })

	t.Run("persistent tray reuse", func(t *testing.T) {
		windowsBuild = func() uint32 { return 22631 }
		calls := stubNotifyIcon(t, nil)
		stubDestroyIcon(t)
		stubNotificationIcon(t, nil)

		b := newNotificationTestBackend()
		resident := &tray{b: b, h: &stubTrayHandler{}, id: 7, icon: 0x1001, added: true}
		b.trays[resident.id] = resident

		if err := b.showNotification(&platform.Notification{ID: "p1", Title: "Done", Silent: true}); err != nil {
			t.Fatalf("showNotification failed: %v", err)
		}
		if len(*calls) != 1 || (*calls)[0].msg != nimModify {
			t.Fatalf("calls = %+v, want single NIM_MODIFY", *calls)
		}
		d := (*calls)[0].data
		if d.ID != resident.id || d.Flags&nifInfo == 0 || d.Flags&nifState != 0 {
			t.Fatalf("persistent tray call = %+v, want ID=%d nifInfo without nifState", d, resident.id)
		}
		if d.InfoFlags&niifNoSound == 0 {
			t.Fatalf("InfoFlags = %#x, want niifNoSound set for Silent notification", d.InfoFlags)
		}
		if got := decodeNotificationUTF16(t, "Info", d.Info[:]); got != "Done" {
			t.Fatalf("Info = %q, want %q", got, "Done")
		}
		if got := decodeNotificationUTF16(t, "InfoTitle", d.InfoTitle[:]); got != "" {
			t.Fatalf("InfoTitle = %q, want empty", got)
		}
		if n := b.notifications["p1"]; n == nil || n.tray != resident || len(b.trays) != 1 {
			t.Fatalf("expected persistent tray reuse: notification=%+v trays=%d", n, len(b.trays))
		}
		b.RemoveNotification("p1")
	})

	for _, tc := range []struct {
		name   string
		build  uint32
		hidden bool
	}{
		{"temporary tray Win11 23H2 hidden", 22631, true},
		{"temporary tray Win11 24H2 hidden", 26100, true},
		{"temporary tray Win10 non-hidden", 19045, false},
		{"temporary tray Win11 22H2 non-hidden", 22621, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			windowsBuild = func() uint32 { return tc.build }
			calls := stubNotifyIcon(t, nil)
			stubDestroyIcon(t)
			stubNotificationIcon(t, nil)

			b := newNotificationTestBackend()
			if err := b.showNotification(&platform.Notification{ID: "tmp", Title: "Done"}); err != nil {
				t.Fatalf("showNotification failed: %v", err)
			}
			if len(*calls) != 2 || (*calls)[0].msg != nimAdd || (*calls)[1].msg != nimModify {
				t.Fatalf("calls = %+v, want [NIM_ADD, NIM_MODIFY]", *calls)
			}
			addData, modData := (*calls)[0].data, (*calls)[1].data
			if addData.Flags&nifInfo != 0 {
				t.Fatalf("NIM_ADD unexpectedly set nifInfo: %#x", addData.Flags)
			}
			if modData.Flags&nifInfo == 0 {
				t.Fatalf("NIM_MODIFY missing nifInfo: %#x", modData.Flags)
			}
			for _, step := range []struct {
				label string
				d     notifyIconData
			}{
				{"NIM_ADD", addData},
				{"NIM_MODIFY", modData},
			} {
				if tc.hidden {
					if step.d.Flags&nifState == 0 || step.d.State != nisHidden || step.d.StateMask != nisHidden {
						t.Errorf("%s: want nifState + nisHidden on build %d, got flags=%#x state=%#x mask=%#x",
							step.label, tc.build, step.d.Flags, step.d.State, step.d.StateMask)
					}
				} else if step.d.Flags&nifState != 0 || step.d.State != 0 || step.d.StateMask != 0 {
					t.Errorf("%s: want no hidden state on build %d, got flags=%#x state=%#x mask=%#x",
						step.label, tc.build, step.d.Flags, step.d.State, step.d.StateMask)
				}
			}
			if got := decodeNotificationUTF16(t, "Info", modData.Info[:]); got != "Done" {
				t.Fatalf("Info = %q, want %q", got, "Done")
			}
			if got := decodeNotificationUTF16(t, "InfoTitle", modData.InfoTitle[:]); got != "" {
				t.Fatalf("InfoTitle = %q, want empty", got)
			}
			n := b.notifications["tmp"]
			if n == nil || n.tray == nil || !n.tray.temporary || !n.tray.added {
				t.Fatalf("unexpected temporary tray state: %+v", n)
			}

			beforeRemove := len(*calls)
			b.RemoveNotification("tmp")
			gotRemove := (*calls)[beforeRemove:]
			if len(gotRemove) != 1 || gotRemove[0].msg != nimDelete {
				t.Fatalf("remove temporary tray calls = %+v, want single NIM_DELETE", gotRemove)
			}
			if len(b.trays) != 0 || len(b.notifications) != 0 {
				t.Fatalf("RemoveNotification left state: trays=%d notifications=%d", len(b.trays), len(b.notifications))
			}
		})
	}
}
