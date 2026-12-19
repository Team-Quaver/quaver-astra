package ui

import (
	"github.com/egoist/mygo/i18n"
	"slices"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

// What a Tester's window does of the platform features (platform.go):
// its host records what the view asks of the window, and the Tester sends
// what the window would.

// testPlatform is what a Tester's host records of the platform features.
type testPlatform struct {
	// placed is where the last frame placed web views.
	placed []platform.WebViewPlacement
	// embed stands for the window hosting a view of the platform
	// (NativeView), nil for none.
	embed func(h uintptr, gone func()) platform.WebView
	// drags and doubles count the moves of the window a DragWindow
	// handle started, and the double clicks on one the window had.
	drags, doubles int
	bar            TitleBar
	barChanged     func()
	maxButton      Rect
	dataDrag       *DraggedData
	formats        []transfer.Format
	glass          bool
	material       bool
	glassPlaced    []platform.GlassPlacement
	// hidden and region are what SetWindowHidden and SetRegion set.
	hidden bool
	region i18n.Region
	// capturing says the content takes every key first (CaptureKeys);
	// menuKeys are the shortcuts of the window's menus, by item
	// (SetMenuShortcut).
	capturing bool
	menuKeys  map[KeyShortcut]string
}

// DraggedData is a drag of data an element started (Element.DragData),
// as the system would drag it.
type DraggedData struct {
	Data    transfer.Data
	Local   any
	Options transfer.DragOptions
	At      Point
}

func (h *testHost) webViewOf(v NativeWebView) platform.WebView { return v.SurfaceWebView(nil) }

func (h *testHost) embedView(view uintptr, gone func()) platform.WebView {
	if h.plat.embed == nil {
		return nil
	}
	return h.plat.embed(view, gone)
}

func (h *testHost) placeWebViews(list []platform.WebViewPlacement) {
	h.plat.placed = slices.Clone(list)
}

func (h *testHost) startDrag()             { h.plat.drags++ }
func (h *testHost) titleBarDoubleClicked() { h.plat.doubles++ }
func (h *testHost) titleBar() TitleBar     { return h.plat.bar }
func (h *testHost) watchTitleBar(fn func()) {
	h.plat.barChanged = fn
}
func (h *testHost) setMaximizeButton(r Rect) { h.plat.maxButton = r }

func (h *testHost) startDataDrag(data transfer.Data, local any, options transfer.DragOptions, x, y float32) error {
	h.plat.dataDrag = &DraggedData{Data: data, Local: local, Options: options, At: Point{x, y}}
	return nil
}

func (h *testHost) cancelDataDrag() {
	if d := h.plat.dataDrag; d != nil {
		h.plat.dataDrag = nil
		if d.Options.Done != nil {
			d.Options.Done(transfer.Result{Canceled: true, Escaped: true})
		}
	}
}

func (h *testHost) setDropFormats(f []transfer.Format) { h.plat.formats = slices.Clone(f) }
func (h *testHost) nativeGlass() bool                  { return h.plat.glass }
func (h *testHost) placeGlass(places []platform.GlassPlacement) {
	h.plat.glassPlaced = slices.Clone(places)
}

// send sends the window an event, as the surface would, makes a frame,
// and returns what the content answered.
func (t *Tester) send(ev platform.SurfaceEvent) bool {
	took := t.e.event(ev)
	t.Frame()
	return took
}

// SetTitleBar sets the room the window controls take, as in a window with
// a hidden title bar (Context.TitleBar).
func (t *Tester) SetTitleBar(bar TitleBar) {
	t.h.plat.bar = bar
	if fn := t.h.plat.barChanged; fn != nil {
		fn()
	}
	t.Frame()
}

// WindowDrags returns how many times a DragWindow handle started moving
// the window, and TitleBarDoubleClicks how many double clicks on one went
// to the window, as on its title bar.
func (t *Tester) WindowDrags() int { return t.h.plat.drags }

// TitleBarDoubleClicks returns how many double clicks on a DragWindow
// handle went to the window.
func (t *Tester) TitleBarDoubleClicks() int { return t.h.plat.doubles }

// MaximizeButton returns where the view shows the window's maximize
// button (Element.MaximizeButton), as the window was last told.
func (t *Tester) MaximizeButton() Rect { return t.h.plat.maxButton }

// DragRegionAt reports whether a finger landing at p would move the
// window, as a backend asks.
func (t *Tester) DragRegionAt(p Point) bool {
	return t.e.event(platform.SurfaceEvent{Kind: platform.DragRegionAt, X: float64(p.X), Y: float64(p.Y)})
}

// SurfaceScrollsAt reports whether a vertical finger drag at p with motion
// dy (> 0 down, < 0 up) is taken by scrollable or vertically draggable
// content rather than an enclosing native sheet.
func (t *Tester) SurfaceScrollsAt(p Point, dy float32) bool {
	t.e.enableTouch()
	return t.e.event(platform.SurfaceEvent{Kind: platform.SurfaceScrollsAt, X: float64(p.X), Y: float64(p.Y), DY: float64(dy)})
}

// DragFiles drags files from another app over p without dropping them,
// as from Finder, and reports whether an element there takes them.
func (t *Tester) DragFiles(p Point) bool {
	return t.send(platform.SurfaceEvent{Kind: platform.FileDragOver, X: float64(p.X), Y: float64(p.Y)})
}

// DragFilesOut drags the files DragFiles dragged over the window out of
// it, without dropping them.
func (t *Tester) DragFilesOut() { t.send(platform.SurfaceEvent{Kind: platform.FileDragLeave}) }

// DropFiles drops files dragged from another app at p, and reports
// whether an element took them (OnFileDrop).
func (t *Tester) DropFiles(p Point, paths ...string) bool {
	t.DragFiles(p)
	return t.send(platform.SurfaceEvent{Kind: platform.FileDrop, X: float64(p.X), Y: float64(p.Y), Files: paths})
}

// DragData drags data of another app over p without dropping it, and
// reports whether an element there takes it (OnDataDrop).
func (t *Tester) DragData(p Point, data transfer.Data, ops transfer.Operation) bool {
	d := &platform.DataDragEvent{Offer: transfer.Offer{Formats: data.Formats(), Operations: ops, Suggested: suggestedOperation(t.e.mods)}, Data: data}
	return t.send(platform.SurfaceEvent{Kind: platform.DataDragOver, X: float64(p.X), Y: float64(p.Y), Mods: platform.Modifiers(t.e.mods), Drag: d})
}

// DragDataOut drags the data DragData dragged over the window out of it.
func (t *Tester) DragDataOut() { t.send(platform.SurfaceEvent{Kind: platform.DataDragLeave}) }

// DropData drops data of another app at p, offering ops, and returns
// the operation the element taking it chose, None when none took it.
func (t *Tester) DropData(p Point, data transfer.Data, ops transfer.Operation) transfer.Operation {
	d := &platform.DataDragEvent{Offer: transfer.Offer{Formats: data.Formats(), Operations: ops, Suggested: suggestedOperation(t.e.mods)}, Data: data}
	t.send(platform.SurfaceEvent{Kind: platform.DataDragOver, X: float64(p.X), Y: float64(p.Y), Mods: platform.Modifiers(t.e.mods), Drag: d})
	if !t.send(platform.SurfaceEvent{Kind: platform.DataDrop, X: float64(p.X), Y: float64(p.Y), Mods: platform.Modifiers(t.e.mods), Drag: d}) {
		return transfer.None
	}
	return d.Operation
}

// DataDrag returns the drag of data an element started (DragData), as
// the system drags it, nil for none. FinishDataDrag ends it.
func (t *Tester) DataDrag() *DraggedData { return t.h.plat.dataDrag }

// FinishDataDrag ends the drag of data DataDrag returns, as the system
// does once it is dropped or given up, with r.
func (t *Tester) FinishDataDrag(r transfer.Result) {
	d := t.h.plat.dataDrag
	if d == nil {
		return
	}
	t.h.plat.dataDrag = nil
	if d.Options.Done != nil {
		d.Options.Done(r)
	}
	t.Frame()
}

// Touch puts the finger id on a touchscreen at p, moves it there, or
// lifts it (TouchEnded) or has the system take it (TouchCanceled) there,
// as phase says, for the elements hearing fingers (OnTouch).
func (t *Tester) Touch(id uint64, phase TouchPhase, p Point) {
	k := [...]platform.SurfaceEventKind{platform.TouchDown, platform.TouchMove, platform.TouchUp, platform.TouchCancel}[phase]
	t.send(platform.SurfaceEvent{Kind: k, ID: id, X: float64(p.X), Y: float64(p.Y)})
}

// SetNativeGlass says whether the window draws the system's glass
// (Context.NativeGlassSupported).
func (t *Tester) SetNativeGlass(on bool) { t.h.plat.glass = on }

func (h *testHost) captureKeys(on bool) { h.plat.capturing = on }

func (h *testHost) menuItemOf(k KeyShortcut) (string, bool) {
	item, ok := h.plat.menuKeys[k]
	return item, ok
}

// CapturingKeys reports whether the window takes every key pressed before
// its menus do, as it does while a ShortcutRecorder records.
func (t *Tester) CapturingKeys() bool { return t.h.plat.capturing }

// SetMenuShortcut gives the window's menus an item named item with the
// shortcut k, which a ShortcutRecorder refuses.
func (t *Tester) SetMenuShortcut(k KeyShortcut, item string) {
	if t.h.plat.menuKeys == nil {
		t.h.plat.menuKeys = map[KeyShortcut]string{}
	}
	t.h.plat.menuKeys[k] = item
}
