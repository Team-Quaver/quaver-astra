//go:build darwin && !ios

package darwin

import (
	"bytes"
	"encoding/hex"
	"errors"
	"image"
	"image/png"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

var (
	msgDraggingFrame func(id, objc.SEL, NSRect, id)
	msgDragKeyEvent  func(id, objc.SEL, uint, NSPoint, uint, float64, int, id, id, id, bool, uint16) id
	macDragSources   = map[id]*macDataSource{}
	macDragProviders = map[id]*macDataProvider{}
	macDragTypes     = map[transfer.Format]string{}
	macDragFormats   = map[string]transfer.Format{}
)

type macDataSource struct {
	r            platform.DragRequest
	s            *surface
	externalOnly bool
	obj, session id
	providers    []id
	err          error
	// escaped is set when the drag was given up (Escape, or
	// CancelDataDrag), not let go over no target.
	escaped bool
	end     platform.Point
}
type macDataProvider struct {
	src  *macDataSource
	item transfer.Item
}

func registerDataDragClasses() {
	if objc.GetClass("MyGoDragSource") != 0 {
		// Made already, as tests make them apart from the surface's.
		return
	}
	purego.RegisterFunc(&msgDraggingFrame, msgSendAddr)
	purego.RegisterFunc(&msgDragKeyEvent, msgSendAddr)
	classDef("MyGoDragSource", "NSObject", []string{"NSDraggingSource"}, []objc.MethodDef{
		method("draggingSession:sourceOperationMaskForDraggingContext:", func(self id, _ objc.SEL, session id, context int) uint {
			if src := macDragSources[self]; src != nil {
				if src.externalOnly && context != 0 { // NSDraggingContextOutsideApplication
					return 0
				}
				ops := src.r.Operations
				if context == 1 && src.r.LocalOperations != 0 { // NSDraggingContextWithinApplication
					ops = src.r.LocalOperations
				}
				return macOperations(ops)
			}
			return 0
		}),
		method("draggingSession:endedAtPoint:operation:", func(self id, _ objc.SEL, session id, point NSPoint, operation uint) {
			if src := macDragSources[self]; src != nil {
				// AppKit's tracking loop takes Escape itself; the event
				// that ended the session tells it from letting go.
				if ev := send(src.s.w.b.app, "currentEvent"); ev != 0 && sendInt(ev, "type") == 10 && uint16(send(ev, "keyCode")) == 53 {
					src.escaped = true
				}
				src.end = platform.Point{X: int(math.Round(point.X)), Y: int(math.Round(primaryScreenHeight() - point.Y))}
				src.finish(operation)
			}
		}),
	})
	classDef("MyGoDragProvider", "NSObject", []string{"NSPasteboardItemDataProvider"}, []objc.MethodDef{
		method("pasteboard:item:provideDataForType:", func(self id, _ objc.SEL, board, item, typ id) {
			p := macDragProviders[self]
			if p == nil {
				return
			}
			name := goString(typ)
			var b []byte
			var err error
			if name == macType(platform.DragSessionFormat) {
				b = []byte(p.src.r.Session)
			} else {
				f := macFormat(name)
				b, err = p.item.Read(f)
				if f == transfer.FileList || name == "public.url" {
					b = []byte(strings.TrimSpace(strings.Split(string(b), "\n")[0]))
				}
			}
			if err != nil {
				p.src.err = err
				return
			}
			send(item, "setData:forType:", uintptr(nsData(b)), uintptr(typ))
		}),
	})
}

func macType(f transfer.Format) string {
	switch f {
	case transfer.Text:
		return utString
	case transfer.HTML:
		return utHTML
	case transfer.PNG:
		return utPNG
	case transfer.FileList:
		return "public.file-url"
	case transfer.URIList:
		// public.url carries one URL. Keep the full URI-list bytes in a
		// separate type and offer public.url as an interoperable fallback.
		return "dev.mygo.uri-list"
	}
	if t := macDragTypes[f]; t != "" {
		return t
	}
	var t string
	if cls := class("UTType"); cls != 0 {
		ut := send(cls, "typeWithMIMEType:", uintptr(nsString(string(f))))
		if ut != 0 {
			t = goString(send(ut, "identifier"))
		}
	}
	if t == "" {
		t = "dev.mygo.mime." + hex.EncodeToString([]byte(f))
	}
	macDragTypes[f], macDragFormats[t] = t, f
	return t
}
func macFormat(t string) transfer.Format {
	switch t {
	case utString, "public.plain-text", "NSStringPboardType":
		return transfer.Text
	case utHTML:
		return transfer.HTML
	case utPNG:
		return transfer.PNG
	case "public.file-url":
		return transfer.FileList
	case "public.url", "dev.mygo.uri-list":
		return transfer.URIList
	}
	if f := macDragFormats[t]; f != "" {
		return f
	}
	if after, ok := strings.CutPrefix(t, "dev.mygo.mime."); ok {
		if b, err := hex.DecodeString(after); err == nil && len(b) > 0 {
			return transfer.Format(b)
		}
	}
	if cls := class("UTType"); cls != 0 {
		ut := send(cls, "typeWithIdentifier:", uintptr(nsString(t)))
		if ut != 0 {
			if mime := goString(send(ut, "preferredMIMEType")); mime != "" {
				return transfer.Format(mime)
			}
		}
	}
	return transfer.Format(t)
}
func macOperations(o transfer.Operation) uint {
	var n uint
	if o&transfer.Copy != 0 {
		n |= 1
	}
	if o&transfer.Move != 0 {
		n |= 16
	}
	return n
}
func goOperations(n uint) transfer.Operation {
	var o transfer.Operation
	if n&1 != 0 {
		o |= transfer.Copy
	}
	if n&16 != 0 {
		o |= transfer.Move
	}
	return o
}

func (s *surface) SetDropFormats(formats []transfer.Format) {
	var types []id
	for _, f := range formats {
		types = append(types, nsString(macType(f)))
	}
	if slices.Contains(formats, transfer.PNG) {
		types = append(types, nsString(utTIFF))
	}
	if slices.Contains(formats, transfer.URIList) {
		types = append(types, nsString("public.url"))
	}
	send(s.view, "registerForDraggedTypes:", uintptr(nsArray(types...)))
}

func (s *surface) StartDataDrag(r platform.DragRequest) {
	s.startDraggingItems(&r, nil)
}

func (s *surface) startDraggingItems(r *platform.DragRequest, promises []id) {
	if s.w.closed || s.w.lastMouseDown == 0 {
		r.Done(transfer.Result{Err: errors.New("mygo: native drag needs a pointer gesture")})
		return
	}
	withPool(func() {
		src := &macDataSource{r: *r, s: s, externalOnly: promises != nil, obj: send(send(class("MyGoDragSource"), "alloc"), "init")}
		macDragSources[src.obj], s.dataDrag = src, src
		img := send(class("NSImage"), "imageNamed:", uintptr(nsString("NSMultipleDocuments")))
		width, height := r.Width, r.Height
		if len(r.Preview) > 0 {
			pix := bytes.Clone(r.Preview)
			for i := 0; i < len(pix); i += 4 {
				pix[i], pix[i+2] = pix[i+2], pix[i]
			}
			var b bytes.Buffer
			png.Encode(&b, &image.RGBA{Pix: pix, Stride: 4 * width, Rect: image.Rect(0, 0, width, height)})
			img = autorelease(send(send(class("NSImage"), "alloc"), "initWithData:", uintptr(nsData(b.Bytes()))))
		} else {
			width, height = 32, 32
		}
		x, y := r.X, r.Y
		if x < 0 || y < 0 {
			p := msgPointFromView(s.view, sel("convertPoint:fromView:"), msgPoint(s.w.lastMouseDown, sel("locationInWindow")), 0)
			x, y = p.X, p.Y
		}
		items := promises
		if items == nil {
			items = src.pasteboardItems()
		}
		dragging := make([]id, len(items))
		for n, pb := range items {
			di := autorelease(send(send(class("NSDraggingItem"), "alloc"), "initWithPasteboardWriter:", uintptr(pb)))
			frame := NSRect{Origin: NSPoint{x - float64(r.HotX) + float64(n*3), y - float64(r.HotY) + float64(n*3)}, Size: NSSize{float64(width), float64(height)}}
			msgDraggingFrame(di, sel("setDraggingFrame:contents:"), frame, img)
			dragging[n] = di
		}
		src.session = retain(send(s.view, "beginDraggingSessionWithItems:event:source:", uintptr(nsArray(dragging...)), uintptr(s.w.lastMouseDown), uintptr(src.obj)))
		if src.session == 0 {
			src.err = errors.New("mygo: AppKit failed to start drag")
			src.end = screen{}.CursorPoint()
			src.finish(0)
			return
		}
		send(src.session, "setAnimatesToStartingPositionsOnCancelOrFail:", 1)
	})
}

func (src *macDataSource) pasteboardItems() []id {
	var items []id
	for _, item := range src.r.Data.Items() {
		pb := autorelease(send(send(class("NSPasteboardItem"), "alloc"), "init"))
		provider := send(send(class("MyGoDragProvider"), "alloc"), "init")
		macDragProviders[provider] = &macDataProvider{src, item}
		src.providers = append(src.providers, provider)
		var types []id
		for _, f := range item.Formats() {
			types = append(types, nsString(macType(f)))
			if f == transfer.URIList {
				types = append(types, nsString("public.url"))
			}
		}
		types = append(types, nsString(macType(platform.DragSessionFormat)))
		send(pb, "setDataProvider:forTypes:", uintptr(provider), uintptr(nsArray(types...)))
		items = append(items, pb)
	}
	return items
}

func (src *macDataSource) finish(operation uint) {
	delete(macDragSources, src.obj)
	if src.s.dataDrag == src {
		src.s.dataDrag = nil
	}
	for _, p := range src.providers {
		delete(macDragProviders, p)
		release(p)
	}
	release(src.session)
	// The callback still uses self. Autorelease after AppKit returns.
	autorelease(src.obj)
	op := goOperations(operation)
	if src.err != nil {
		op = transfer.None
	}
	done := src.r.Done
	src.r = platform.DragRequest{}
	canceled := op == transfer.None && src.err == nil
	done(transfer.Result{Operation: op, Canceled: canceled, Escaped: canceled && src.escaped,
		Point: image.Point{X: src.end.X, Y: src.end.Y}, Err: src.err})
}

func (s *surface) CancelDataDrag() {
	if s.dataDrag == nil {
		return
	}
	s.dataDrag.escaped = true
	// NSDraggingSession has no public cancel method. Posting Escape to
	// AppKit's tracking loop cancels through its normal keyboard path.
	withPool(func() {
		ev := msgDragKeyEvent(id(class("NSEvent")), sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"),
			10, NSPoint{}, 0, 0, sendInt(s.w.win, "windowNumber"), 0, nsString("\x1b"), nsString("\x1b"), false, 53)
		send(s.w.b.app, "postEvent:atStart:", uintptr(ev), 1)
	})
}

func (s *surface) nativeDataEvent(info id, kind platform.SurfaceEventKind) bool {
	s.dragOperation = transfer.None
	pb := send(info, "draggingPasteboard")
	d := &platform.DataDragEvent{
		Offer:                 transfer.Offer{Operations: goOperations(uint(send(info, "draggingSourceOperationMask")))},
		NativeLocalOperations: true,
	}
	d.Session = goString(send(pb, "stringForType:", uintptr(nsString(macType(platform.DragSessionFormat)))))
	inProcess := d.Session != "" || len(macDragSources) > 0 || len(macDragProviders) > 0 ||
		(sendBool(info, "respondsToSelector:", uintptr(sel("draggingSource"))) && send(info, "draggingSource") != 0)
	items := arrayItems(send(pb, "pasteboardItems"))
	for _, item := range items {
		for _, t := range arrayItems(send(item, "types")) {
			name := goString(t)
			f := macClipboardFormat(name)
			if name == utTIFF {
				f = transfer.PNG
			}
			if f == platform.DragSessionFormat {
				inProcess = true
				continue
			}
			if !slices.Contains(d.Offer.Formats, f) {
				d.Offer.Formats = append(d.Offer.Formats, f)
			}
			if f == transfer.FileList {
				d.HasFiles = true
				if !slices.Contains(d.Offer.Formats, transfer.URIList) {
					d.Offer.Formats = append(d.Offer.Formats, transfer.URIList)
				}
			}
		}
	}
	mods := eventMods(send(s.w.b.app, "currentEvent"))
	if mods&platform.ModAlt != 0 {
		d.Offer.Suggested = transfer.Copy
	} else if mods&platform.ModSuper != 0 {
		d.Offer.Suggested = transfer.Move
	}
	x, y := s.dragPoint(info)
	if kind == platform.DataDragLeave {
		s.clearDragFiles()
		return s.send(platform.SurfaceEvent{Kind: kind, Drag: d})
	}
	if kind == platform.DataDrop {
		defer s.clearDragFiles()
	}
	if d.HasFiles && !inProcess {
		d.Offer.Files = s.hoverFiles(pb, items)
	}
	if !s.send(platform.SurfaceEvent{Kind: platform.DataDragOver, X: x, Y: y, Mods: mods, Drag: d}) {
		if kind == platform.DataDrop && d.TrackHover {
			s.send(platform.SurfaceEvent{Kind: platform.DataDragLeave, Drag: d})
		}
		return false
	}
	s.dragOperation = d.Operation
	if kind == platform.DataDragOver {
		return true
	}
	// The native pasteboard is only read after the content accepted formats.
	var dataItems []transfer.Item
	for _, item := range items {
		reps, err := macClipboardReadItem(item, d.Formats)
		if err != nil {
			if d.TrackHover {
				s.send(platform.SurfaceEvent{Kind: platform.DataDragLeave, Drag: d})
			}
			return false
		}
		if len(reps) > 0 {
			dataItems = append(dataItems, transfer.NewItem(reps...))
		}
	}
	d.Data = transfer.New(dataItems...)
	return s.send(platform.SurfaceEvent{Kind: platform.DataDrop, X: x, Y: y, Mods: mods, Drag: d})
}

func (s *surface) nativeDataOperation(info id) uint {
	if !s.nativeDataEvent(info, platform.DataDragOver) {
		return 0
	}
	return macOperations(s.dragOperation)
}

// webViewAtDrag returns the web view under the pointer of a drag, or nil.
func (s *surface) webViewAtDrag(info id) *window {
	if s == nil || len(s.placed) == 0 || info == 0 {
		return nil
	}
	// Only the dragging info knows where a drag is (dragPoint).
	x, y := s.dragPoint(info)
	return s.webViewAt(x, y)
}

// pageDragTo makes wv the web view of the drag at info, and tells the web
// view the drag came in over earlier that the drag left it, as a page of a
// window hears when the pointer goes to another view. The content hears that
// a drag left it for a page (DataDragLeave, which stops a drop zone's hover
// there); a drag from wv to wv stays wv's.
//
// A page the drag reaches this way, from the content or from another page,
// hears draggingEntered: too, which WebKit opens the page's drag with, and
// without which the page takes no drop: info is AppKit's own dragging info,
// so the message is the one the page would have had where AppKit routed the
// drag to it. The drag's own selector is the excepted one, which the surface
// forwards itself: forwarding it again would open the page's drag twice.
func (s *surface) pageDragTo(wv *window, info id, entered bool) {
	old := s.pageDrag
	if old == wv {
		return
	}
	s.pageDrag, s.pageDropped = wv, false
	if old == nil {
		if wv != nil {
			// The drag came in over the content, whose drop zones hear
			// that it left.
			s.leaveContent(info)
			if !entered {
				objc.Send[uintptr](wv.web, objc.RegisterName("draggingEntered:"), uintptr(info))
			}
		}
		return
	}
	if !old.closed {
		objc.Send[struct{}](old.web, objc.RegisterName("draggingExited:"), uintptr(info))
	}
	if wv != nil && !entered {
		objc.Send[uintptr](wv.web, objc.RegisterName("draggingEntered:"), uintptr(info))
	}
}

// dragExited tells the page of the drag that the pointer left it, or the
// content that it left the surface. A drag the page took is the page's
// until it ends: the exit AppKit sends after a drop is not the page's.
func (s *surface) dragExited(info id) {
	wv, dropped := s.pageDrag, s.pageDropped
	s.pageDrag, s.pageDropped = nil, false
	if dropped {
		return
	}
	if wv != nil && !wv.closed {
		objc.Send[struct{}](wv.web, objc.RegisterName("draggingExited:"), uintptr(info))
		return
	}
	s.leaveContent(info)
}

// leaveContent tells the content that the drag left it, which stops the
// hover of a drop zone there. The content only learns of a drag from
// nativeDataEvent, so one that leaves without ever coming in over it is
// the content's to hear of by the drag's offer alone: a drag under way
// (dataDrag) may be at a drop zone no drag over event reached yet.
func (s *surface) leaveContent(info id) {
	s.nativeDataEvent(info, platform.DataDragLeave)
}

// pageDragEnd returns the web view the drag belonged to, now that it ended,
// and forgets it: a drag the page took concludes on it, then it is over.
func (s *surface) pageDragEnd() *window {
	wv := s.pageDrag
	s.pageDrag, s.pageDropped = nil, false
	if wv == nil || wv.closed {
		return nil
	}
	return wv
}

// pageDrop gives the drop to the page of wv, which records the paths of the
// files dropped on it (MyGoWebView's performDragOperation:), and reports
// whether the page took it.
func (s *surface) pageDrop(wv *window, info id) bool {
	var taken bool
	withPool(func() {
		taken = objc.Send[bool](wv.web, objc.RegisterName("performDragOperation:"), uintptr(info))
	})
	return taken
}

func (s *surface) clearDragFiles() {
	s.dragFilesPB = 0
	s.dragFilesChange = 0
	s.dragFiles = nil
}

func (s *surface) hoverFiles(pb id, items []id) []string {
	change := sendInt(pb, "changeCount")
	if s.dragFilesPB == pb && s.dragFilesChange == change {
		return slices.Clone(s.dragFiles)
	}
	paths := macPasteboardFiles(pb, items)
	s.dragFilesPB, s.dragFilesChange, s.dragFiles = pb, change, paths
	return slices.Clone(paths)
}

func macPasteboardFiles(pb id, items []id) []string {
	if len(macDragSources) > 0 || len(macDragProviders) > 0 {
		return nil
	}
	sessionType := nsString(macType(platform.DragSessionFormat))
	var paths []string
	addPath := func(p string) {
		if filepath.IsAbs(p) && !slices.Contains(paths, p) {
			paths = append(paths, p)
		}
	}
	for _, item := range items {
		if send(item, "availableTypeFromArray:", uintptr(nsArray(sessionType))) != 0 {
			return nil
		}
		available := send(item, "dataForType:", uintptr(nsString("public.file-url")))
		if available == 0 {
			continue
		}
		b := filePathURLBytes(goBytes(available))
		if files, err := transfer.New(transfer.NewItem(transfer.Bytes(transfer.FileList, b))).Files(); err == nil {
			for _, p := range files {
				addPath(p)
			}
		}
	}
	if len(paths) == 0 {
		if list := send(pb, "propertyListForType:", uintptr(nsString("NSFilenamesPboardType"))); list != 0 && sendBool(list, "isKindOfClass:", uintptr(class("NSArray"))) {
			strClass := uintptr(class("NSString"))
			for _, e := range arrayItems(list) {
				if e != 0 && sendBool(e, "isKindOfClass:", strClass) {
					addPath(goString(e))
				}
			}
		}
	}
	return paths
}
