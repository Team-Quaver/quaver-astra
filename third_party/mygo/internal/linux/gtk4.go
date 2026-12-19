//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// What GTK 4's widgets have in common, for the backend.

// gdkSurface returns the GdkSurface of a window, 0 before it is realized.
func (w *window) gdkSurface() ptr { return widgetSurface(w.win) }

// widgetSurface returns the GdkSurface of the native a widget is in (its
// window, or a popover), 0 before it is realized.
func widgetSurface(widget ptr) ptr {
	if widget == 0 {
		return 0
	}
	n := gtkWidgetGetNative(widget)
	if n == 0 {
		return 0
	}
	return gtkNativeGetSurface(n)
}

// handlers are Go functions connected to signals by connectFunc and
// connectInt, by key: they get the instance and, for connectInt, the int.
// GLib forgets a function as it drops its handler, when the instance is
// disposed or the handler disconnected (cbFuncNotify), so that a
// function keeps nothing it captured reachable longer than its instance.
var handlers = &funcs{m: map[ptr]func(instance, v ptr){}}

// funcs is a registry of Go functions by the key native code calls them by.
type funcs struct {
	mu   sync.Mutex
	next ptr
	m    map[ptr]func(instance, v ptr)
}

func (f *funcs) add(fn func(instance, v ptr)) ptr {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.next++
	f.m[f.next] = fn
	return f.next
}

func (f *funcs) get(key ptr) func(instance, v ptr) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.m[key]
}

// drop forgets a function, which its signal may no longer call.
func (f *funcs) drop(key ptr) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.m, key)
}

// cbFunc and cbIntFunc call the functions of handlers; cbFuncNotify, the
// GClosureNotify of their handlers, forgets them.
var cbFunc, cbIntFunc, cbFuncNotify ptr

// connectInt connects fn to a signal whose handlers take the instance, an
// int and the user data, as GtkDialog's response, and returns the key
// that handlers.drop forgets it by. Arguments in floating-point registers
// after the int are left alone, so it suits GtkGestureClick's pressed
// (n_press, then x and y as doubles) too, on amd64 and arm64.
func connectInt(instance ptr, signal string, fn func(int32)) ptr {
	key := handlers.add(func(_, v ptr) { fn(int32(uint32(v))) })
	gSignalConnectData(instance, cs(signal), cbIntFunc, key, cbFuncNotify, 0)
	return key
}

// connectFunc connects fn to a signal whose handlers take the instance and
// the user data alone, as destroy and closed, and returns the key that
// handlers.drop forgets it by. The handler returns FALSE, for signals
// that return a gboolean. A signal whose handlers take more arguments in
// integer registers (pointers, ints, enums) needs a callback of its own:
// cbFunc would read the first of them as its user data.
func connectFunc(instance ptr, signal string, fn func(instance ptr)) ptr {
	key := handlers.add(func(instance, _ ptr) { fn(instance) })
	gSignalConnectData(instance, cs(signal), cbFunc, key, cbFuncNotify, 0)
	return key
}

func initGTK4Callbacks() {
	cbIntFunc = purego.NewCallback(func(instance, v, data ptr) ptr {
		if fn := handlers.get(data); fn != nil {
			fn(instance, v)
		}
		return 0
	})
	cbFunc = purego.NewCallback(func(instance, data ptr) ptr {
		if fn := handlers.get(data); fn != nil {
			fn(instance, 0)
		}
		return 0
	})
	cbFuncNotify = purego.NewCallback(func(data, closure ptr) { handlers.drop(data) })
}

// listModel returns the items of a GListModel, each with the reference
// g_list_model_get_item gives, which release drops.
func listModel(m ptr) (items []ptr, release func()) {
	n := gListModelGetNItems(m)
	items = make([]ptr, 0, n)
	for i := range n {
		items = append(items, gListModelGetItem(m, i))
	}
	return items, func() {
		for _, it := range items {
			gObjectUnref(it)
		}
	}
}

// serverDecorates reports whether GTK lets the Wayland compositor decorate
// the windows it does not decorate itself, as tiling compositors would
// (gdk_wayland_display_prefers_ssd, which GTK 4 keeps to itself): GTK
// decorates a window that asks for decorations itself unless so, which its
// csd style class tells once it is realized.
func serverDecorates() bool {
	probe := gtkWindowNew()
	defer gtkWindowDestroy(probe)
	gtkWidgetRealize(probe)
	return !gtkWidgetHasCSSClass(probe, cs("csd"))
}

// bytesOf returns a GBytes copying data.
func bytesOf(data []byte) ptr {
	if len(data) == 0 {
		return gBytesNew(nil, 0)
	}
	return gBytesNew(unsafe.Pointer(&data[0]), uintptr(len(data)))
}

// textureFromPNG decodes an image GDK reads (PNG, JPEG, TIFF) into a
// GdkTexture, 0 if it cannot.
func textureFromPNG(png []byte) ptr {
	if len(png) == 0 {
		return 0
	}
	b := bytesOf(png)
	defer gBytesUnref(b)
	var gerr ptr
	t := gdkTextureNewFromBytes(b, &gerr)
	if gerr != 0 {
		gErrorFree(gerr)
		return 0
	}
	return t
}

// pngFromTexture encodes a GdkTexture as PNG.
func pngFromTexture(t ptr) []byte {
	b := gdkTextureSaveToPNGBytes(t)
	if b == 0 {
		return nil
	}
	defer gBytesUnref(b)
	var n uintptr
	data := gBytesGetData(b, &n)
	if n == 0 {
		return nil
	}
	return append([]byte(nil), unsafe.Slice((*byte)(data), n)...)
}
