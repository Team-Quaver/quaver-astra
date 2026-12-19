//go:build darwin && !ios

package darwin

import (
	"sync"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo/transfer"
)

// setTrayFileDrop and destroyTrayFileDrop are linked by LinkTrayFileDrop so
// apps that never call Tray.SetFileDropEnabled do not carry the drop code or
// transfer package.
var (
	setTrayFileDrop     func(*tray, bool)
	destroyTrayFileDrop func(*tray)
)

// LinkTrayFileDrop links macOS tray file drop support when an app first
// enables file drops on a tray icon.
func LinkTrayFileDrop() {
	setTrayFileDrop = setTrayFileDropImpl
	destroyTrayFileDrop = destroyTrayFileDropImpl
}

var (
	trayDropViewOnce sync.Once
	trayDropViews    map[id]*tray
)

func registerTrayDropView() {
	trayDropViewOnce.Do(func() {
		trayDropViews = map[id]*tray{}
		dragged := func(self id, _ objc.SEL, info id) uint {
			t := trayDropViews[self]
			if t == nil {
				return 0
			}
			over := acceptsTrayFileDrag(t, info)
			trayFileDragHover(t, over)
			if !over {
				return 0
			}
			return 1 // NSDragOperationCopy; the source file is never moved.
		}
		classDef("MyGoTrayDropView", "NSView", []string{"NSDraggingDestination"}, []objc.MethodDef{
			method("acceptsFirstMouse:", func(self id, _ objc.SEL, _ id) bool { return true }),
			method("draggingEntered:", dragged),
			method("draggingUpdated:", dragged),
			method("draggingExited:", func(self id, _ objc.SEL, info id) {
				if t := trayDropViews[self]; t != nil {
					trayFileDragHover(t, false)
				}
			}),
			method("draggingEnded:", func(self id, _ objc.SEL, info id) {
				if t := trayDropViews[self]; t != nil {
					trayFileDragHover(t, false)
				}
			}),
			method("prepareForDragOperation:", func(self id, _ objc.SEL, info id) bool {
				t := trayDropViews[self]
				return t != nil && acceptsTrayFileDrag(t, info)
			}),
			method("performDragOperation:", func(self id, _ objc.SEL, info id) bool {
				t := trayDropViews[self]
				if t == nil || !acceptsTrayFileDrag(t, info) {
					return false
				}
				defer trayFileDragHover(t, false)
				pb := send(info, "draggingPasteboard")
				var data []transfer.Item
				for _, item := range arrayItems(send(pb, "pasteboardItems")) {
					// Items that aren't files, such as a promised file, are left out.
					if url := goString(send(item, "stringForType:", uintptr(nsString("public.file-url")))); url != "" {
						data = append(data, transfer.NewItem(transfer.Bytes(transfer.FileList, filePathURLBytes([]byte(url)))))
					}
				}
				paths, err := transfer.New(data...).Files()
				if err != nil || len(paths) == 0 {
					return false
				}
				if t.h != nil {
					t.h.FilesDropped(paths)
				}
				return true
			}),
		})
	})
}

func acceptsTrayFileDrag(t *tray, info id) bool {
	if !t.fileDrop || t.h == nil || send(info, "draggingSourceOperationMask")&1 == 0 {
		return false
	}
	pb := send(info, "draggingPasteboard")
	return send(pb, "availableTypeFromArray:", uintptr(nsArray(nsString("public.file-url")))) != 0
}

func trayFileDragHover(t *tray, over bool) {
	if t.fileHover == over {
		return
	}
	t.fileHover = over
	if t.button != 0 {
		send(t.button, "highlight:", boolArg(over))
	}
	if t.h != nil {
		t.h.FileDragOver(over)
	}
}

func setTrayFileDropImpl(t *tray, enabled bool) {
	if t.fileDrop == enabled || t.button == 0 {
		return
	}
	if !enabled {
		destroyTrayFileDropImpl(t)
		return
	}
	t.fileDrop = true
	withPool(func() {
		registerTrayDropView()
		v := msgInitRect(send(class("MyGoTrayDropView"), "alloc"), sel("initWithFrame:"), msgRect(t.button, sel("bounds")))
		send(v, "setAutoresizingMask:", nsViewWidthHeightSizable)
		send(v, "registerForDraggedTypes:", uintptr(nsArray(nsString("public.file-url"))))
		send(t.button, "setAutoresizesSubviews:", boolArg(true))
		send(t.button, "addSubview:", uintptr(v))
		t.dropView = v
		trayDropViews[v] = t
	})
}

func destroyTrayFileDropImpl(t *tray) {
	t.fileDrop = false
	withPool(func() {
		trayFileDragHover(t, false)
		if t.dropView != 0 {
			delete(trayDropViews, t.dropView)
			send(t.dropView, "unregisterDraggedTypes")
			send(t.dropView, "removeFromSuperview")
			release(t.dropView)
			t.dropView = 0
		}
	})
}
