//go:build darwin && !ios

package darwin

import (
	"errors"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// TestAddVirtualDisplay plugs in a display that exists only in software,
// width by height points at 60 Hz, as an external display plugged in,
// with CoreGraphics' CGVirtualDisplay (the private API that Chromium's
// tests and display utilities use). It returns the display's ID and a
// function that unplugs it, as pulling its cable does. It must run on the
// main thread.
func TestAddVirtualDisplay(width, height int) (displayID uint32, unplug func(), err error) {
	if objc.GetClass("CGVirtualDisplay") == 0 {
		return 0, nil, errors.New("CGVirtualDisplay is not available")
	}
	var (
		setSize  func(obj id, sel objc.SEL, size NSSize)
		initMode func(obj id, sel objc.SEL, width, height uint32, refresh float64) id
	)
	purego.RegisterFunc(&setSize, msgSendAddr)
	purego.RegisterFunc(&initMode, msgSendAddr)
	mainQueue, err := purego.Dlsym(purego.RTLD_DEFAULT, "_dispatch_main_q")
	if err != nil {
		return 0, nil, err
	}

	var display id
	withPool(func() {
		desc := send(send(class("CGVirtualDisplayDescriptor"), "alloc"), "init")
		defer release(desc)
		send(desc, "setQueue:", mainQueue)
		send(desc, "setName:", uintptr(nsString("MyGo Test Display")))
		send(desc, "setMaxPixelsWide:", uintptr(width))
		send(desc, "setMaxPixelsHigh:", uintptr(height))
		// About 110 points an inch, as an external display.
		setSize(desc, sel("setSizeInMillimeters:"), NSSize{Width: float64(width) * 25.4 / 110, Height: float64(height) * 25.4 / 110})
		send(desc, "setVendorID:", 0x3456)
		send(desc, "setProductID:", 0x1234)
		send(desc, "setSerialNum:", 0x0001)
		display = send(send(class("CGVirtualDisplay"), "alloc"), "initWithDescriptor:", uintptr(desc))
		if display == 0 {
			return
		}
		settings := send(send(class("CGVirtualDisplaySettings"), "alloc"), "init")
		defer release(settings)
		mode := initMode(send(class("CGVirtualDisplayMode"), "alloc"), sel("initWithWidth:height:refreshRate:"), uint32(width), uint32(height), 60)
		defer release(mode)
		send(settings, "setHiDPI:", 0)
		send(settings, "setModes:", uintptr(nsArray(mode)))
		if !sendBool(display, "applySettings:", uintptr(settings)) {
			release(display)
			display = 0
		}
	})
	if display == 0 {
		return 0, nil, errors.New("the virtual display could not be made")
	}
	displayID = uint32(sendInt(display, "displayID"))
	return displayID, func() { release(display) }, nil
}

// TestSurfaceLinkRunning reports whether the display link of a window's
// surface of native UI runs, as frames follow each other, and whether it
// has one.
func TestSurfaceLinkRunning(handle uintptr) (running, ok bool) {
	w := theBackend.byNSWindow[id(handle)]
	if w == nil || w.surface == nil || w.surface.link == 0 {
		return false, false
	}
	return w.surface.linkRunning, true
}

// TestSurfaceLinks returns how many display links a window's surface of
// native UI made, to tell when it made one anew: a link made anew can
// take the address of the one it replaces. ok is false without one.
func TestSurfaceLinks(handle uintptr) (n int, ok bool) {
	w := theBackend.byNSWindow[id(handle)]
	if w == nil || w.surface == nil || w.surface.link == 0 {
		return 0, false
	}
	return w.surface.links, true
}
