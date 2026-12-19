//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"errors"
	"fmt"
	"os"

	"github.com/egoist/mygo/internal/accelerator"
	"github.com/egoist/mygo/internal/platform"
)

// On X11, global shortcuts grab their keys on the root window, and the key
// presses arrive through GDK's xevent signal (x11.go). Elsewhere the desktop binds
// them through the XDG desktop portal (hotkey_portal.go), and so it does
// under XWayland, where a grab gets the keys only while a window of the app
// has the focus, when the desktop offers the portal.

// X modifier masks.
const (
	shiftMask   = 1 << 0
	lockMask    = 1 << 1 // Caps Lock
	controlMask = 1 << 2
	mod1Mask    = 1 << 3 // Alt
	mod2Mask    = 1 << 4 // Num Lock
	mod4Mask    = 1 << 6 // Super
)

type grab struct {
	keycode uint8
	mods    uint32
}

func (b *Backend) RegisterHotkey(id int, acc string, o platform.HotkeyOptions) error {
	a, err := accelerator.Parse(acc, "linux")
	if err != nil {
		return err
	}
	if b.shortcutsThroughPortal() {
		return b.bindShortcut(id, a, o)
	}
	x := &xlib
	keycode := x.keysymToKeycode(x.dpy, x.stringToKeysym(cs(a.Keysym())))
	if keycode == 0 {
		return fmt.Errorf("mygo: the keyboard has no key for %q", acc)
	}
	var mods uint32
	for m, x := range map[accelerator.Modifiers]uint32{accelerator.Shift: shiftMask, accelerator.Ctrl: controlMask, accelerator.Alt: mod1Mask, accelerator.Super: mod4Mask} {
		if a.Has(m) {
			mods |= x
		}
	}
	g := grab{keycode, mods}
	x.errorTrapPush(x.display)
	for _, lock := range []uint32{0, lockMask, mod2Mask, lockMask | mod2Mask} {
		x.grabKey(x.dpy, int32(keycode), mods|lock, x.root, false, 1, 1) // GrabModeAsync
	}
	if x.errorTrapPop(x.display) != 0 {
		b.ungrab(g)
		return errors.New("mygo: " + acc + " is already a global shortcut of another app")
	}
	if b.grabs == nil {
		b.grabs = map[int]grab{}
	}
	b.grabs[id] = g
	return nil
}

// shortcutsThroughPortal tells whether global shortcuts go through the
// portal rather than X11 grabs, asking the desktop for the portal once.
func (b *Backend) shortcutsThroughPortal() bool {
	if portalShortcutsOnly || !xlib.ok {
		return true
	}
	if !b.portalAsked {
		b.portalAsked = true
		b.portalOnX11 = portalOnX11(os.Getenv, func() bool { return portalVersion(shortcutsPortal) != 0 })
	}
	return b.portalOnX11
}

// portalOnX11 tells whether an app whose GDK runs on an X server binds its
// global shortcuts through the portal: when the X server is XWayland, in a
// Wayland session, and the desktop offers the portal. A grab there gets the
// keys only while a window of the app has the focus on GNOME, which sends
// XWayland no key presses meant for Wayland windows.
func portalOnX11(getenv func(string) string, offered func() bool) bool {
	return getenv("WAYLAND_DISPLAY") != "" && offered()
}

func (b *Backend) UnregisterHotkey(id int) {
	if g, ok := b.grabs[id]; ok {
		delete(b.grabs, id)
		b.ungrab(g)
	}
	b.unbindShortcut(id)
}

func (b *Backend) ungrab(g grab) {
	x := &xlib
	x.errorTrapPush(x.display)
	for _, lock := range []uint32{0, lockMask, mod2Mask, lockMask | mod2Mask} {
		x.ungrabKey(x.dpy, int32(g.keycode), g.mods|lock, x.root)
	}
	x.flush(x.dpy)
	x.errorTrapPop(x.display)
}
