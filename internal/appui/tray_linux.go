//go:build linux

package appui

import (
	"context"
	"os"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/godbus/dbus/v5"
)

// libayatana-appindicator3 的旧入口在 Fedora/部分发行版会主动打弃用警告，
// 但当前 MyGo Linux 托盘仍依赖它。这里只吞掉该库的 warning 级弃用提示，
// 不隐藏 critical/error；等系统提供 libayatana-appindicator-glib 后无需此兼容层。
var (
	appIndicatorLogDomain = []byte("libayatana-appindicator\x00")
	appIndicatorLogNoop   = purego.NewCallback(func(domain, level, message, data uintptr) {})
)

func silenceAppIndicatorDeprecationWarning() {
	lib, err := purego.Dlopen("libglib-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return
	}
	fn, err := purego.Dlsym(lib, "g_log_set_handler")
	if err != nil {
		return
	}
	const gLogLevelWarning = 1 << 4
	purego.SyscallN(fn,
		uintptr(unsafe.Pointer(&appIndicatorLogDomain[0])),
		uintptr(gLogLevelWarning),
		appIndicatorLogNoop,
		0,
	)
}

// trayReportsShellAppearance reports whether the tray backend can tell the
// panel's appearance. AppIndicator cannot: it shows the icon we give it.
func trayReportsShellAppearance() bool { return false }

// traySupportsColorIcon reports whether the tray can use the product's
// colored icon instead of a theme-following one. AppIndicator shows the
// image as is, so Linux gets the extra option for panels whose color no
// standard query exposes.
func traySupportsColorIcon() bool { return true }

// trayShellAlwaysDark reports a desktop whose panel is dark regardless of the
// desktop's color scheme. GNOME Shell's top bar is one.
func trayShellAlwaysDark() bool {
	return desktopShellAlwaysDark(
		os.Getenv("XDG_CURRENT_DESKTOP"),
		os.Getenv("XDG_SESSION_DESKTOP"),
		os.Getenv("DESKTOP_SESSION"),
	)
}

// trayDesktopDark reads the desktop's own color scheme (not the app's
// Theme.SetSource override), which is what Plasma and other panel styles
// usually follow. 1 is dark, 2 is light, 0 is no preference.
func trayDesktopDark() (bool, bool) {
	conn, err := dbus.SessionBus()
	if err != nil {
		return false, false
	}
	obj := conn.Object("org.freedesktop.portal.Desktop", dbus.ObjectPath("/org/freedesktop/portal/desktop"))
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	call := obj.CallWithContext(ctx, "org.freedesktop.portal.Settings.Read", 0, "org.freedesktop.appearance", "color-scheme")
	if call.Err != nil {
		return false, false
	}
	var v dbus.Variant
	if err := call.Store(&v); err != nil {
		return false, false
	}
	// The portal wraps the value in one or more variants.
	for {
		inner, ok := v.Value().(dbus.Variant)
		if !ok {
			break
		}
		v = inner
	}
	scheme, ok := v.Value().(uint32)
	if !ok {
		return false, false
	}
	switch scheme {
	case 1:
		return true, true
	case 2:
		return false, true
	default:
		return false, false
	}
}
