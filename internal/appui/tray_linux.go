//go:build linux

package appui

import (
	"context"
	"sync"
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

// trayReadDesktopDark reads the desktop's own color scheme (not the app's
// Theme.SetSource override), which is what Plasma and other panel styles
// usually follow. 1 is dark, 2 is light, 0 is no preference.
func trayReadDesktopDark() (bool, bool) {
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
	return trayColorSchemeDark(v)
}

func trayColorSchemeDark(v dbus.Variant) (bool, bool) {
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

// trayWatchDesktopAppearance subscribes to color-scheme changes from the
// desktop Settings portal. The signal body contains
// (namespace, key, variant value).
func trayWatchDesktopAppearance(onChange func(bool, bool)) func() {
	conn, err := dbus.SessionBus()
	if err != nil {
		return func() {}
	}
	match := []dbus.MatchOption{
		dbus.WithMatchObjectPath("/org/freedesktop/portal/desktop"),
		dbus.WithMatchInterface("org.freedesktop.portal.Settings"),
		dbus.WithMatchMember("SettingChanged"),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if err := conn.AddMatchSignalContext(ctx, match...); err != nil {
		return func() {}
	}
	ch := make(chan *dbus.Signal, 4)
	conn.Signal(ch)
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-done:
				return
			case sig := <-ch:
				if dark, ok := trayDesktopAppearanceSignal(sig); ok {
					onChange(dark, true)
				}
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(done)
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			_ = conn.RemoveMatchSignalContext(ctx, match...)
			conn.RemoveSignal(ch)
			wg.Wait()
		})
	}
}

func trayDesktopAppearanceSignal(sig *dbus.Signal) (bool, bool) {
	if sig == nil || sig.Name != "org.freedesktop.portal.Settings.SettingChanged" || len(sig.Body) != 3 {
		return false, false
	}
	namespace, ok := sig.Body[0].(string)
	if !ok || namespace != "org.freedesktop.appearance" {
		return false, false
	}
	key, ok := sig.Body[1].(string)
	if !ok || key != "color-scheme" {
		return false, false
	}
	v, ok := sig.Body[2].(dbus.Variant)
	if !ok {
		return false, false
	}
	return trayColorSchemeDark(v)
}
