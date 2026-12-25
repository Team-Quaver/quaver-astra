//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"errors"
	"image"
	"os"
	"slices"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

// Drops on a surface come through a GtkDropTargetAsync, which hands over
// the GdkDrop: the data of the formats the content accepts is read once
// it drops, before the drop finishes with the negotiated action. A drag
// the content starts (StartDataDrag) is a GdkDrag begun from the last
// press of the first button, offering its data by MIME type, read as the
// drop asks for it.

var (
	dropsOnce                   sync.Once
	gtkDropTargetAsyncNew       func(formats ptr, actions int32) ptr
	gtkDropTargetAsyncSetFmts   func(t, formats ptr)
	gdkDropGetActions           func(drop ptr) int32
	gdkDropFinish               func(drop ptr, action int32)
	gdkDragBegin                func(surface, device, content ptr, actions int32, dx, dy float64) ptr
	gdkDragGetSelectedAction    func(drag ptr) int32
	gdkDragDropDone             func(drag ptr, success bool)
	gtkDragIconSetFromPaintable func(drag, paintable ptr, x, y int32)
	gdkDeviceGetModifierState   func(dev ptr) uint32

	cbDropAccept, cbDropEnter, cbDropMotion, cbDropLeave, cbDropDrop ptr
	cbDragCancel, cbDragFinished                                     ptr
	// dragSources finds the surfaces by the drags they began.
	dragSources = map[ptr]*surface{}
	hasFileList = formatsHaveFileList
)

const (
	gdkActionCopy = 1 << 0
	gdkActionMove = 1 << 1
	gdkActionLink = 1 << 2
	gdkActionAsk  = 1 << 3
)

type gtkDataDrop struct {
	drop    ptr
	event   *platform.DataDragEvent
	x, y    float64
	mods    platform.Modifiers
	pending int
	reps    []transfer.Representation
	files   []string
	failed  bool
}

func loadDrops() {
	dropsOnce.Do(func() {
		loadContent()
		t := libGTK
		mustBind(t, &gtkDropTargetAsyncNew, "gtk_drop_target_async_new")
		mustBind(t, &gtkDropTargetAsyncSetFmts, "gtk_drop_target_async_set_formats")
		mustBind(t, &gdkDropGetActions, "gdk_drop_get_actions")
		mustBind(t, &gdkDropFinish, "gdk_drop_finish")
		mustBind(t, &gdkDragBegin, "gdk_drag_begin")
		mustBind(t, &gdkDragGetSelectedAction, "gdk_drag_get_selected_action")
		mustBind(t, &gdkDragDropDone, "gdk_drag_drop_done")
		mustBind(t, &gtkDragIconSetFromPaintable, "gtk_drag_icon_set_from_paintable")
		bind(t, &gdkDeviceGetModifierState, "gdk_device_get_modifier_state")
		initDropCallbacks()
	})
}

func initDropCallbacks() {
	b := func() *Backend { return theBackend }
	cbDropAccept = purego.NewCallback(func(target, drop, data ptr) bool {
		s := b().surfaceOf(data)
		return s != nil && !s.w.closed
	})
	over := func(drop ptr, x, y float64, data ptr) int32 {
		s := b().surfaceOf(data)
		if s == nil {
			return 0
		}
		mods := s.dropMods()
		d, _, rawActions, _ := gtkOffer(drop, mods)
		if !s.send(platform.SurfaceEvent{Kind: platform.DataDragOver, X: x, Y: y, Mods: mods, Drag: d}) {
			return 0
		}
		return gtkTargetAction(rawActions, d.Operation, d.Resolved)
	}
	cbDropEnter = purego.NewCallback(func(target, drop ptr, x, y float64, data ptr) int32 { return over(drop, x, y, data) })
	cbDropMotion = purego.NewCallback(func(target, drop ptr, x, y float64, data ptr) int32 { return over(drop, x, y, data) })
	cbDropLeave = purego.NewCallback(func(target, drop, data ptr) {
		if s := b().surfaceOf(data); s != nil {
			if s.dataDrop != nil && s.dataDrop.drop == drop {
				return
			}
			s.dataDragLeave()
		}
	})
	cbDropDrop = purego.NewCallback(func(target, drop ptr, x, y float64, data ptr) bool {
		s := b().surfaceOf(data)
		if s == nil {
			return false
		}
		mods := s.dropMods()
		d, from, _, canFileList := gtkOffer(drop, mods)
		if !s.send(platform.SurfaceEvent{Kind: platform.DataDragOver, X: x, Y: y, Mods: mods, Drag: d}) {
			if d.TrackHover {
				s.dataDragLeave()
			}
			return false
		}
		if d.Local != nil || len(d.Data.Formats()) > 0 {
			// A recognized local source preserves item boundaries and typed values.
			taken := s.send(platform.SurfaceEvent{Kind: platform.DataDrop, X: x, Y: y, Mods: mods, Drag: d})
			gdkDropFinish(drop, dropAction(drop, taken, d.Operation, d.Resolved))
			return true
		}
		s.cancelPendingDrop()
		drop2 := &gtkDataDrop{drop: gObjectRef(drop), event: d, x: x, y: y, mods: mods}
		var fileFormats []transfer.Format
		reads := map[string][]transfer.Format{}
		var order []string
		for _, f := range d.Formats {
			if canFileList && (f == transfer.FileList || f == transfer.URIList) {
				if !slices.Contains(fileFormats, f) {
					fileFormats = append(fileFormats, f)
				}
				continue
			}
			if mime := from[f]; mime != "" {
				if reads[mime] == nil {
					order = append(order, mime)
				}
				reads[mime] = append(reads[mime], f)
			}
		}
		total := len(order)
		if len(fileFormats) > 0 {
			total++
		}
		if total == 0 {
			if d.TrackHover {
				s.dataDragLeave()
			}
			gdkDropFinish(drop, 0)
			gObjectUnref(drop2.drop)
			return true
		}
		s.dataDrop = drop2
		drop2.pending = total
		if len(fileFormats) > 0 {
			fallbackMime := ""
			for _, f := range fileFormats {
				if m := from[f]; m == string(transfer.URIList) || m == gnomeCopiedFilesMIME {
					fallbackMime = m
					if m == string(transfer.URIList) {
						break
					}
				}
			}
			readDropFileList(drop, func(paths, uris []string, ok bool) {
				s.dropReadFileList(drop2, fileFormats, fallbackMime, paths, uris, ok)
			})
		}
		for _, mime := range order {
			formats := reads[mime]
			readDrop(drop, mime, func(buf []byte) { s.dropRead(drop2, mime, formats, buf) })
		}
		return true
	})
	cbDragCancel = purego.NewCallback(func(drag ptr, reason int32, data ptr) {
		if s := dragSources[drag]; s != nil && s.dragRequest != nil {
			// GDK_DRAG_CANCEL_NO_TARGET 0 and USER_CANCELLED 1 are normal
			// no-drop results; only USER_CANCELLED (Escape) and ours are
			// Escaped.
			s.dragCanceled = true
			s.dragEscaped = s.dragEscaped || reason == 1
			if reason > 1 {
				s.dragError = errors.New("mygo: GTK drag failed")
			}
			s.dragEnded(drag)
		}
	})
	cbDragFinished = purego.NewCallback(func(drag, data ptr) {
		if s := dragSources[drag]; s != nil && s.dragRequest != nil {
			s.dragEnded(drag)
		}
	})
}

// dropReadFileList handles an async GdkFileList read (portal file transfers,
// in-process GdkFileList, and text/uri-list), falling back to a raw MIME read
// when needed.
func (s *surface) dropReadFileList(drop *gtkDataDrop, formats []transfer.Format, fallbackMime string, paths, uris []string, ok bool) {
	if s.dataDrop != drop {
		return
	}
	if !ok {
		if fallbackMime != "" {
			readDrop(drop.drop, fallbackMime, func(buf []byte) { s.dropRead(drop, fallbackMime, formats, buf) })
			return
		}
		drop.pending--
		drop.failed = true
		s.finishDropRead(drop)
		return
	}
	drop.pending--
	if len(paths) > 0 {
		drop.files = append(drop.files, paths...)
	}
	uriBody := []byte(strings.Join(uris, "\r\n"))
	fileBody := gtkURIFileList(uriBody)
	for _, f := range formats {
		switch f {
		case transfer.FileList:
			if len(fileBody) > 0 {
				drop.reps = append(drop.reps, transfer.Bytes(f, fileBody))
			}
		case transfer.URIList:
			if len(uriBody) > 0 {
				drop.reps = append(drop.reps, transfer.Bytes(f, uriBody))
			}
		}
	}
	s.finishDropRead(drop)
}

// dropRead takes the data of a drop read in a MIME type, the formats it
// stands for, and sends the drop once all its reads came.
func (s *surface) dropRead(drop *gtkDataDrop, mime string, formats []transfer.Format, buf []byte) {
	if s.dataDrop != drop {
		return
	}
	drop.pending--
	if buf == nil || len(buf) > 64<<20 {
		drop.failed = true
	} else {
		for _, f := range formats {
			data := buf
			if f == transfer.FileList && (mime == string(transfer.URIList) || mime == gnomeCopiedFilesMIME) {
				data = gtkURIFileList(buf)
				if len(data) == 0 {
					continue
				}
				if len(drop.files) == 0 {
					drop.files = uriListPaths(data)
				}
			}
			if f == transfer.URIList && mime == gnomeCopiedFilesMIME {
				data = gtkURIFileList(buf)
				if len(data) == 0 {
					continue
				}
			}
			if f == transfer.PNG && mime != string(transfer.PNG) {
				data = nil
				if t := textureFromPNG(buf); t != 0 {
					data = pngFromTexture(t)
					gObjectUnref(t)
				}
				if len(data) == 0 {
					drop.failed = true
					continue
				}
			}
			drop.reps = append(drop.reps, transfer.Bytes(f, data))
		}
	}
	s.finishDropRead(drop)
}

func (s *surface) finishDropRead(drop *gtkDataDrop) {
	if drop.pending > 0 {
		return
	}
	s.dataDrop = nil
	taken := false
	if !drop.failed && !s.w.closed {
		drop.event.Data = transfer.New(transfer.NewItem(drop.reps...))
		taken = s.send(platform.SurfaceEvent{Kind: platform.DataDrop, X: drop.x, Y: drop.y, Mods: drop.mods, Drag: drop.event, Files: drop.files})
	} else if !s.w.closed {
		s.dataDragLeave()
	}
	gdkDropFinish(drop.drop, dropAction(drop.drop, taken, drop.event.Operation, drop.event.Resolved))
	gObjectUnref(drop.drop)
}

// gtkTargetAction maps a negotiated transfer.Operation onto a single
// GdkDragAction supported by the drop source.
func gtkTargetAction(rawActions int32, op transfer.Operation, resolved bool) int32 {
	switch op {
	case transfer.None:
		return 0
	case transfer.Move:
		if rawActions == 0 || rawActions&gdkActionMove != 0 {
			return gdkActionMove
		}
		if !resolved {
			return 0
		}
		if rawActions&gdkActionCopy != 0 {
			return gdkActionCopy
		}
		if rawActions&gdkActionLink != 0 {
			return gdkActionLink
		}
		return 0
	default:
		if rawActions == 0 || rawActions&gdkActionCopy != 0 {
			return gdkActionCopy
		}
		if resolved && rawActions&gdkActionMove != 0 {
			return gdkActionMove
		}
		if rawActions&gdkActionLink != 0 {
			return gdkActionLink
		}
		return gdkActionCopy
	}
}

// dropAction returns the action a drop finishes with: none unless taken.
// A copy of what GDK offers to move alone (Hyprland's, see gtkOffer)
// finishes with none too: finishing with an action GDK hasn't is an error,
// and with Move a compositor that tells the source what was chosen, as
// Hyprland does after 0.57.2, has it delete the files the app only copied.
func dropAction(drop ptr, taken bool, op transfer.Operation, resolved bool) int32 {
	if !taken || op == transfer.None {
		return 0
	}
	raw := gdkDropGetActions(drop)
	if op == transfer.Move {
		if raw&gdkActionMove != 0 {
			return gdkActionMove
		}
		if !resolved {
			return 0
		}
	}
	if raw&gdkActionCopy != 0 {
		return gdkActionCopy
	}
	if resolved && raw&gdkActionMove != 0 {
		return gdkActionMove
	}
	if raw&gdkActionLink != 0 {
		return gdkActionLink
	}
	return 0
}

// dragEnded ends the data drag the surface began.
func (s *surface) dragEnded(drag ptr) {
	r := s.dragRequest
	op := goGTKOperations(gdkDragGetSelectedAction(drag))
	if s.dragCanceled || s.dragError != nil {
		op = transfer.None
	}
	gdkDragDropDone(drag, op != transfer.None)
	delete(dragSources, drag)
	gObjectUnref(drag)
	s.dragRequest, s.dragSource = nil, 0
	s.setLastPointer(0)
	p := screen{}.CursorPoint()
	canceled := op == transfer.None && s.dragError == nil
	r.Done(transfer.Result{Operation: op, Canceled: canceled, Escaped: canceled && s.dragEscaped, Point: image.Point{X: p.X, Y: p.Y}, Err: s.dragError})
}

func gtkOperations(o transfer.Operation) int32 {
	var n int32
	if o&transfer.Copy != 0 {
		n |= gdkActionCopy
	}
	if o&transfer.Move != 0 {
		n |= gdkActionMove
	}
	return n
}

func goGTKOperations(n int32) transfer.Operation {
	var o transfer.Operation
	if n&gdkActionCopy != 0 {
		o |= transfer.Copy
	}
	if n&gdkActionMove != 0 {
		o |= transfer.Move
	}
	return o
}

// dropMods reads the seat keyboard's live modifier state because GdkDNDEvent
// does not implement get_state in GTK 4.
func (s *surface) dropMods() platform.Modifiers {
	if gdkDeviceGetModifierState == nil {
		return 0
	}
	surf := widgetSurface(s.area)
	if surf == 0 {
		return 0
	}
	display := gdkSurfaceGetDisplay(surf)
	if display == 0 {
		return 0
	}
	seat := gdkDisplayGetDefaultSeat(display)
	if seat == 0 {
		return 0
	}
	kb := gdkSeatGetKeyboard(seat)
	if kb == 0 {
		return 0
	}
	return gdkMods(gdkDeviceGetModifierState(kb))
}

// gtkOffer returns what a drop offers, the MIME type to read each format
// from, the raw GDK actions bitmask, and whether GTK can deserialize a
// GdkFileList from the drop.
func gtkOffer(drop ptr, mods platform.Modifiers) (*platform.DataDragEvent, map[transfer.Format]string, int32, bool) {
	rawActions := gdkDropGetActions(drop)
	actions := goGTKOperations(rawActions)
	if actions == transfer.None {
		// Wayland compositors may report 0 on drag-enter before the first
		// status reply, or offer only LINK/ASK.
		actions = transfer.Copy
	}
	var suggested transfer.Operation
	if mods&platform.ModCtrl != 0 {
		suggested = transfer.Copy
	} else if mods&platform.ModShift != 0 || actions == transfer.Move {
		suggested = transfer.Move
	}
	d := &platform.DataDragEvent{Offer: transfer.Offer{Operations: actions, Suggested: suggested}}
	fmts := gdkDropGetFormats(drop)
	formats, from := offered(contentFormats(fmts))
	canFileList := hasFileList(fmts)
	if canFileList {
		if !slices.Contains(formats, transfer.FileList) {
			formats = append(formats, transfer.FileList)
		}
		if !slices.Contains(formats, transfer.URIList) {
			formats = append(formats, transfer.URIList)
		}
	}
	d.Offer.Formats = formats
	d.HasFiles = canFileList || slices.Contains(formats, transfer.FileList) || slices.Contains(formats, transfer.URIList)
	if src := dragSources[gdkDropGetDrag(drop)]; src != nil && src.dragRequest != nil {
		d.Session = src.dragRequest.Session
	} else if d.HasFiles && actions == transfer.Move && onHyprland() {
		// Hyprland up to 0.57.2 chooses Move for any source that can move,
		// before the target says what it takes, and GDK tells the chosen
		// action alone: files of file managers can be copied too.
		d.Offer.Operations, d.Offer.Suggested = transfer.Copy|transfer.Move, transfer.Copy
	}
	return d, from, rawActions, canFileList
}

// onHyprland reports whether the app is a Wayland client of Hyprland.
func onHyprland() bool {
	return !theBackend.onX11 && os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") != ""
}

func (s *surface) SetDropFormats(formats []transfer.Format) {
	loadDrops()
	f := newDropContentFormats(formats)
	gtkDropTargetAsyncSetFmts(s.dropTarget, f)
	gdkContentFormatsUnref(f)
}

func (s *surface) acceptFileDrops(data ptr) {
	loadDrops()
	s.dropTarget = gtkDropTargetAsyncNew(0, gdkActionCopy|gdkActionMove|gdkActionLink|gdkActionAsk)
	connect(s.dropTarget, "accept", cbDropAccept, data)
	connect(s.dropTarget, "drag-enter", cbDropEnter, data)
	connect(s.dropTarget, "drag-motion", cbDropMotion, data)
	connect(s.dropTarget, "drag-leave", cbDropLeave, data)
	connect(s.dropTarget, "drop", cbDropDrop, data)
	gtkWidgetAddController(s.area, s.dropTarget)
	s.SetDropFormats([]transfer.Format{transfer.URIList})
}

func (s *surface) StartDataDrag(r platform.DragRequest) {
	surf := widgetSurface(s.area)
	if s.dragRequest != nil || s.lastPointer == 0 || surf == 0 {
		r.Done(transfer.Result{Err: errors.New("mygo: GTK drag needs a pointer gesture")})
		return
	}
	loadDrops()
	_, provider := newLazyContent(r.Data, map[string][]byte{string(platform.DragSessionFormat): []byte(r.Session)}, nil)
	defer gObjectUnref(provider)
	// From where the press was, in the surface's coordinates.
	px, py := surfacePoint(s.lastPointer)
	var ax, ay float64
	if n := gtkWidgetGetNative(s.area); n != 0 {
		var tx, ty float64
		gtkNativeGetSurfaceTransform(n, &tx, &ty)
		var o graphenePoint
		gtkWidgetComputePoint(s.area, n, &graphenePoint{X: float32(r.X), Y: float32(r.Y)}, &o)
		ax, ay = float64(o.X)+tx, float64(o.Y)+ty
	}
	s.dragRequest, s.dragError, s.dragCanceled, s.dragEscaped = &r, nil, false, false
	drag := gdkDragBegin(surf, gdkEventGetDevice(s.lastPointer), provider, gtkOperations(r.Operations), ax-px, ay-py)
	if drag == 0 {
		s.dragRequest = nil
		r.Done(transfer.Result{Err: errors.New("mygo: GTK failed to start drag")})
		return
	}
	s.dragSource = drag
	dragSources[drag] = s
	connect(drag, "cancel", cbDragCancel, 0)
	connect(drag, "dnd-finished", cbDragFinished, 0)
	if len(r.Preview) > 0 && len(r.Preview) >= r.Width*r.Height*4 {
		bytes := gBytesNew(unsafe.Pointer(&r.Preview[0]), uintptr(r.Width*r.Height*4))
		t := gdkMemoryTextureNew(int32(r.Width), int32(r.Height), 0, bytes, uintptr(r.Width*4)) // premultiplied BGRA
		gBytesUnref(bytes)
		gtkDragIconSetFromPaintable(drag, t, int32(r.HotX), int32(r.HotY))
		gObjectUnref(t)
	}
}

func (s *surface) CancelDataDrag() {
	if drag := s.dragSource; drag != 0 && s.dragRequest != nil {
		s.dragCanceled, s.dragEscaped = true, true
		s.dragEnded(drag)
	}
}

func (s *surface) cancelPendingDrop() {
	if d := s.dataDrop; d != nil {
		s.dataDrop = nil
		gdkDropFinish(d.drop, 0)
		gObjectUnref(d.drop)
	}
}

func (s *surface) dataDragLeave() {
	s.send(platform.SurfaceEvent{Kind: platform.DataDragLeave, Drag: &platform.DataDragEvent{}})
}

func (s *surface) fileDragOver(x, y float64) bool {
	return s.send(platform.SurfaceEvent{Kind: platform.FileDragOver, X: x, Y: y})
}

func (s *surface) dropFiles(x, y float64, paths []string) bool {
	return s.send(platform.SurfaceEvent{Kind: platform.FileDrop, X: x, Y: y, Files: paths})
}
