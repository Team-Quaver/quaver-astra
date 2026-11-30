//go:build !linux

package appui

func silenceAppIndicatorDeprecationWarning() {}

// macOS and Windows tray backends report the actual menu bar/taskbar
// appearance through Tray.Dark, so these fallbacks are never reached.
func trayReportsShellAppearance() bool { return true }

func traySupportsColorIcon() bool { return false }

func trayReadDesktopDark() (bool, bool) { return false, false }

func trayWatchDesktopAppearance(func(bool, bool)) func() { return func() {} }
