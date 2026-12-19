//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"runtime"
	"sync"

	"github.com/egoist/mygo/internal/platform"
)

// The icons of menu items: a GMenuItem's icon attribute, a GBytesIcon of
// the PNG. GTK 4's popover menus give an item with a label and an icon a
// button whose image they hide (GtkModelButton shows its icon only in
// place of its label): showIcons shows those images again, beside the
// labels, as GTK 3's menus did, each time GTK builds new buttons — when a
// menu is built, and when an item with an icon changes.

// setMenuItemIcon and showMenuIcons are setItemIcon and showIcons once
// LinkMenuIcons links them: the backend's methods are linked into every
// app, and only call them.
var (
	setMenuItemIcon func(item ptr, ic *platform.MenuIcon)
	showMenuIcons   func(widget ptr)
)

// LinkMenuIcons links the code of the icons of menu items, when the app
// first gives an item one.
func LinkMenuIcons() { setMenuItemIcon, showMenuIcons = setItemIcon, showIcons }

var (
	menuIconOnce           sync.Once
	gBytesIconNew          func(bytes ptr) ptr
	gtkImageGetType        func() uintptr
	gtkImageGetStorageType func(image ptr) int32
	gtkModelButtonType     uintptr
	gTypeFromName          func(name *byte) uintptr
)

func loadMenuIcons() {
	menuIconOnce.Do(func() {
		mustBind(libGIO, &gBytesIconNew, "g_bytes_icon_new")
		mustBind(libGTK, &gtkImageGetType, "gtk_image_get_type")
		mustBind(libGTK, &gtkImageGetStorageType, "gtk_image_get_storage_type")
		mustBind(libGObject, &gTypeFromName, "g_type_from_name")
	})
}

// showIcons shows the icons of the menu items under widget, a menu bar or
// a popover menu, whose buttons GTK built with their images hidden.
func showIcons(widget ptr) {
	loadMenuIcons()
	if gtkModelButtonType == 0 {
		// GtkModelButton is private: its type exists once GTK made one.
		gtkModelButtonType = gTypeFromName(cs("GtkModelButton"))
	}
	image := gtkImageGetType()
	var walk func(w ptr, inButton bool)
	walk = func(w ptr, inButton bool) {
		const gtkImageEmpty = 0
		if inButton && gTypeCheckInstanceIsA(w, image) && gtkImageGetStorageType(w) != gtkImageEmpty {
			gtkWidgetSetVisible(w, true)
			return
		}
		button := gtkModelButtonType != 0 && gTypeCheckInstanceIsA(w, gtkModelButtonType)
		for c := gtkWidgetGetFirstChild(w); c != 0; c = gtkWidgetGetNextSibling(c) {
			walk(c, button)
		}
	}
	walk(widget, false)
}

// menuIcon returns the GIcon of an icon, made once, 0 for none.
func menuIcon(ic *platform.MenuIcon) ptr {
	loadMenuIcons()
	icon, _ := ic.Native(func() any {
		if len(ic.PNG) == 0 {
			return nil
		}
		b := bytesOf(ic.PNG)
		icon := gBytesIconNew(b)
		gBytesUnref(b)
		// The icon's reference may be dropped on any thread.
		runtime.AddCleanup(ic, func(icon ptr) { gObjectUnref(icon) }, icon)
		return icon
	}).(ptr)
	return icon
}

// setItemIcon gives a menu item an icon.
func setItemIcon(item ptr, ic *platform.MenuIcon) {
	if icon := menuIcon(ic); icon != 0 {
		gMenuItemSetIcon(item, icon)
	}
}
