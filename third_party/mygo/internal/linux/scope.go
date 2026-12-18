//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"
)

// What the app launches (Shell's OpenExternal, OpenPath and
// OpenApplication) GLib spawns as its own child, in the app's cgroup:
// systemd and the desktop would count a browser opened from a link as
// part of the app, its memory too, and stopping the app's unit would stop
// the browser (#3439). Desktops give each app they start a scope of its
// own (systemd.io/DESKTOP_ENVIRONMENTS): GNOME Shell (gnome-desktop's
// gnome_start_systemd_scope), KDE's KIO and the GLib that RHEL ships move
// the child into a new transient scope through systemd's
// StartTransientUnit right after spawning it. moveToScope does the same,
// from the launch context's "launched" signal, which GLib emits as soon
// as the child runs, with its PID.

var (
	cbLaunched ptr

	gAppInfoGetExecutable func(info ptr) ptr
)

// launchContext returns a new launch context of the display (which gives
// the application startup notification or the activation token that lets
// it take the focus) that moves what it launches into a scope of its own.
func launchContext() ptr {
	loadLaunch()
	ctx := gdkDisplayGetAppLaunchContext(gdkDisplayGetDefault())
	if ctx != 0 {
		connect(ctx, "launched", cbLaunched, 0)
	}
	return ctx
}

// launched handles the launch context's "launched" signal; platform data
// is an a{sv} with the child's "pid", which an application started over
// D-Bus has none of (its bus starts it in a unit of its own).
func launched(ctx, info, platformData, data ptr) {
	if platformData == 0 {
		return
	}
	v := gVariantLookupValue(platformData, cs("pid"), gvType("i"))
	if v == 0 {
		return
	}
	pid := gVariantGetInt32(v)
	gVariantUnref(v)
	if pid > 0 {
		moveToScope(int(pid), launchedAppID(info))
	}
}

// launchedAppID returns the application's ID: its desktop file ID without
// .desktop, else the name of its executable.
func launchedAppID(info ptr) string {
	if id := strings.TrimSuffix(goStr(gAppInfoGetID(info)), ".desktop"); id != "" {
		return id
	}
	return filepath.Base(goStr(gAppInfoGetExecutable(info)))
}

// moveToScope moves the process pid, which the app has just started, into
// a new transient scope of the user's systemd, app-mygo-<app ID>-<pid>.scope,
// as long as it is still in the app's own cgroup (a desktop or a GLib
// that moved it already has done the job). Without systemd, or where it
// refuses, the process stays where it is.
func moveToScope(pid int, appID string) {
	if !sameCgroup(pid) {
		return
	}
	conn, err := bus()
	if err != nil {
		return
	}
	desc := appID
	if self, err := os.Executable(); err == nil {
		desc = fmt.Sprintf("%s, launched by %s", appID, filepath.Base(self))
	}
	pids := gVariantNewArray(0, unsafe.Pointer(&[]ptr{gVariantNewUint32(uint32(pid))}[0]), 1)
	props := arrayOf("(sv)", []ptr{
		tuple(gVariantNewString(cs("Description")), gVariantNewVariant(gVariantNewString(cs(desc)))),
		tuple(gVariantNewString(cs("PIDs")), gVariantNewVariant(pids)),
		// systemd forgets the scope once its processes are gone, even
		// when the last one failed.
		tuple(gVariantNewString(cs("CollectMode")), gVariantNewVariant(gVariantNewString(cs("inactive-or-failed")))),
	})
	params := tuple(
		gVariantNewString(cs(scopeName(appID, pid))),
		gVariantNewString(cs("fail")),
		props,
		arrayOf("(sa(sv))", nil), // no auxiliary units
	)
	var gerr ptr
	// Not auto-started: a session without systemd has no one to ask.
	const noAutoStart = 1 // G_DBUS_CALL_FLAGS_NO_AUTO_START
	res := gDBusConnectionCallSync(conn, cs("org.freedesktop.systemd1"), cs("/org/freedesktop/systemd1"),
		cs("org.freedesktop.systemd1.Manager"), cs("StartTransientUnit"), params, 0, noAutoStart, 1000, 0, &gerr)
	if res == 0 {
		_ = gErr(gerr) // frees it
		return
	}
	gVariantUnref(res)
}

// sameCgroup tells whether the process pid is in the app's own cgroup.
func sameCgroup(pid int) bool {
	self, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return false
	}
	other, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", pid))
	return err == nil && bytes.Equal(self, other)
}

// scopeName returns the name of the scope of a launched application,
// app-<launcher>-<app ID>-<random>.scope as systemd.io/DESKTOP_ENVIRONMENTS
// names them, with the PID as GNOME Shell and GLib use it, and the app ID
// escaped as systemd-escape does.
func scopeName(appID string, pid int) string {
	return fmt.Sprintf("app-mygo-%s-%d.scope", unitNameEscape(appID), pid)
}

// unitNameEscape escapes s for a unit name as systemd does: letters,
// digits, ':', '_' and '.' (but a leading one) stay, the other bytes
// become \xNN, '-' too, which separates the name's parts.
func unitNameEscape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == ':', c == '_', c == '.' && i > 0:
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, `\x%02x`, c)
		}
	}
	return b.String()
}
