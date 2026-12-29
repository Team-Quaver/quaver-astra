//go:build js

package web

import (
	"bytes"
	"image"
	"log"
	"math"
	"strconv"
	"strings"
	"syscall/js"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/gpu/gl"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

// surface is the canvas of a window, drawn with WebGL 2, or in memory and
// shown with a 2D context where the browser has no WebGL 2. A textarea out
// of sight has the keyboard while the window has: input methods compose
// in it, at the caret of the content, and its clipboard events carry the
// clipboard. Its inputmode is "none" while nothing in the content takes
// text, so that touch devices, which show their keyboard for a focused
// textarea, show it only for a text input.
type surface struct {
	w             *window
	canvas, input js.Value
	gl            *gl.Context
	presenter     gl.Presenter
	ctx2d         js.Value
	image         js.Value // ImageData of the frames drawn in memory
	rgba          []byte
	// dmgImages caches scratch ImageDatas by size, so PresentDamage
	// doesn't allocate one per rect: damage rectangles often repeat
	// (a button, a line of text), differing by a pixel as glyphs change.
	dmgImages [8]dmgImage
	dmgImageN int
	// full asks the next PresentDamage for the whole frame: the 2D
	// canvas lost what it showed, as when the browser evicts a tab's
	// canvas in the background (contextlost) or restores the page.
	full bool
	// shownW and shownH are the size of the frame the 2D canvas shows: a
	// frame of another size, the canvas resized and cleared, shows whole.
	shownW, shownH int

	// width and height are the canvas's size in DIPs, CSS pixels, and
	// scale the device pixels of one.
	width, height, scale float64
	pending              bool
	request              js.Value // the requestAnimationFrame pending
	frame                js.Func
	funcs                []js.Func
	global               []listener
	observer             js.Value
	closed               bool
	composing            bool
	// ending tells that the textarea loses the focus a moment to end the
	// browser's composition (endComposition): its events are not the
	// content's.
	ending bool
	text   platform.TextInputState
	// copied tells that a key copying went to the content, which the copy
	// event that follows does not repeat.
	copied bool
	// held are the keys the content got pressed and not yet released,
	// whose key ups an input method or Command may keep (key).
	held platform.HeldKeys

	// capture gives the content every key pressed first (CaptureKeys).
	capture bool
	// captured tells that the key that went down last did while capture was
	// on: a shortcut recorder stops capturing at the press it records, whose
	// repeats are not the browser's either.
	captured bool

	// downX and downY place the last press, where a context menu opens.
	downX, downY float64
	clicks       platform.ClickCounter
}

func newSurface(w *window) (*surface, error) {
	doc := js.Global().Get("document")
	s := &surface{w: w, scale: 1}
	s.canvas = doc.Call("createElement", "canvas")
	s.canvas.Set("tabIndex", -1)
	s.input = doc.Call("createElement", "textarea")
	for k, v := range map[string]string{"autocomplete": "off", "autocorrect": "off", "autocapitalize": "off", "spellcheck": "false", "tabindex": "-1", "inputmode": "none"} {
		s.input.Call("setAttribute", k, v)
	}
	w.el.Call("appendChild", s.canvas)
	w.el.Call("appendChild", s.input)
	ctx, err := gl.NewContext(s.canvas)
	if err != nil {
		log.Printf("mygo: drawing in memory: %v", err)
		s.ctx2d = s.canvas.Call("getContext", "2d")
	} else {
		s.gl = ctx
	}
	s.frame = js.FuncOf(func(js.Value, []js.Value) any {
		w.b.sync(s.drawFrame)
		return nil
	})
	s.listen()
	return s, nil
}

// on adds a listener of the browser's events to target, which handles them
// on the main goroutine.
func (s *surface) on(target js.Value, event string, passive bool, fn func(e js.Value)) {
	f := js.FuncOf(func(_ js.Value, args []js.Value) any {
		s.w.b.sync(func() {
			if !s.closed {
				fn(args[0])
			}
		})
		return nil
	})
	s.funcs = append(s.funcs, f)
	target.Call("addEventListener", event, f, map[string]any{"passive": passive})
	// Listeners on window and document go with the surface.
	if target.Equal(js.Global()) || target.Equal(js.Global().Get("document")) {
		s.global = append(s.global, listener{target, event, f})
	}
}

type listener struct {
	target js.Value
	event  string
	fn     js.Func
}

func (s *surface) send(ev platform.SurfaceEvent) bool {
	// A finger's pointer events pan what scrolls under it and long-press
	// in the content (Touch), as on phones.
	ev.Touch = ev.Pointer == platform.PointerTouch
	if !s.held.Track(ev) {
		return false
	}
	return s.w.h.SurfaceEvent(ev)
}

func (s *surface) listen() {
	c, in := s.canvas, s.input
	ro := js.Global().Get("ResizeObserver")
	if !ro.IsUndefined() {
		f := js.FuncOf(func(js.Value, []js.Value) any {
			s.w.b.sync(func() {
				if !s.closed && s.measure() {
					s.RequestFrame()
				}
			})
			return nil
		})
		s.funcs = append(s.funcs, f)
		s.observer = ro.New(f)
		s.observer.Call("observe", c)
	}
	s.on(js.Global(), "resize", true, func(js.Value) {
		if s.measure() {
			s.RequestFrame()
		}
	})
	s.on(js.Global().Get("document"), "visibilitychange", true, func(js.Value) {
		if s.Occluded() {
			s.send(platform.SurfaceEvent{Kind: platform.SurfaceHidden})
		} else {
			s.send(platform.SurfaceEvent{Kind: platform.SurfaceShown})
			s.RequestFrame()
		}
	})
	if s.gl == nil {
		// A 2D canvas the browser took the memory of (Chrome does, of
		// background tabs) comes back blank: the next frame paints it all.
		// So does a page back from the back/forward cache.
		renew := func() {
			s.full = true
			s.send(platform.SurfaceEvent{Kind: platform.SurfaceRenew})
		}
		s.on(c, "contextrestored", true, func(js.Value) { renew() })
		s.on(js.Global(), "pageshow", true, func(e js.Value) {
			if e.Get("persisted").Truthy() {
				renew()
			}
		})
	}
	if s.gl != nil {
		s.on(c, "webglcontextlost", false, func(e js.Value) { e.Call("preventDefault") })
		s.on(c, "webglcontextrestored", true, func(js.Value) {
			s.gl.Renew()
			s.presenter = gl.Presenter{}
			s.send(platform.SurfaceEvent{Kind: platform.SurfaceRenew})
		})
	}

	// The pointer is the primary one of its kind (isPrimary): the mouse,
	// or the first finger or pen down. The others, as a second finger on
	// a touchscreen, neither press nor move it, as on Windows and Linux,
	// where a second finger presses nothing either: it would take the
	// press of the first, and end it as it lifts. Every finger comes as a
	// touch of its own besides (touch).
	s.on(c, "pointermove", true, func(e js.Value) {
		s.touch(e, platform.TouchMove)
		if !primary(e) {
			return
		}
		if samples := coalescedPointerEvents(e); samples.Truthy() {
			for i := range samples.Length() {
				s.sendPointerSample(platform.PointerMove, samples.Index(i))
			}
		} else {
			s.sendPointerSample(platform.PointerMove, e)
		}
		x, y := s.point(e)
		// A button pressed or released while another is held comes as a
		// move, which pointerdown and pointerup leave out; the desktop's
		// windows hear each button.
		if kind, b, ok := chord(e.Get("button").Int(), e.Get("buttons").Int()); ok {
			ev := pointerSample(kind, e)
			ev.X, ev.Y, ev.Button, ev.Mods = x, y, b, s.mods(e)
			if kind == platform.PointerDown {
				s.downX, s.downY = x, y
				ev.Clicks = s.clicks.Press(b, x, y, uint32(e.Get("timeStamp").Float()), platform.DefaultDoubleClick)
			}
			s.send(ev)
		}
	})
	s.on(c, "pointerdown", false, func(e js.Value) {
		e.Call("preventDefault")
		s.touch(e, platform.TouchDown)
		if !primary(e) {
			return
		}
		s.focus()
		x, y := s.point(e)
		button := e.Get("button").Int()
		switch button {
		case 3, 4:
			k := platform.KeyBack
			if button == 4 {
				k = platform.KeyForward
			}
			s.send(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: k, Mods: s.mods(e)})
			s.send(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: k, Mods: s.mods(e)})
			return
		}
		c.Call("setPointerCapture", e.Get("pointerId"))
		b := buttonOf(button)
		s.downX, s.downY = x, y
		clicks := s.clicks.Press(b, x, y, uint32(e.Get("timeStamp").Float()), platform.DefaultDoubleClick) // browsers tell no double-click settings
		ev := pointerSample(platform.PointerDown, e)
		ev.X, ev.Y, ev.Button, ev.Clicks, ev.Mods = x, y, b, clicks, s.mods(e)
		s.send(ev)
	})
	s.on(c, "pointerup", true, func(e js.Value) {
		s.touch(e, platform.TouchUp)
		if !primary(e) {
			return
		}
		button := e.Get("button").Int()
		if button == 3 || button == 4 {
			return
		}
		x, y := s.point(e)
		ev := pointerSample(platform.PointerUp, e)
		ev.X, ev.Y, ev.Button, ev.Mods = x, y, buttonOf(button), s.mods(e)
		s.send(ev)
	})
	// The browser took the pointer, as a touch it scrolls or zooms the
	// page with, or one the system took: its buttons go up with no
	// release, and the press commits nothing.
	s.on(c, "pointercancel", true, func(e js.Value) {
		s.touch(e, platform.TouchCancel)
		if !primary(e) {
			return
		}
		x, y := s.point(e)
		pointer, _, _ := device(e)
		s.send(cancelEvent(pointer, x, y, s.mods(e)))
	})
	s.on(c, "pointerleave", true, func(e js.Value) {
		if !primary(e) {
			return
		}
		pointer, _, _ := device(e)
		s.send(platform.SurfaceEvent{Kind: platform.PointerLeave, Pointer: pointer})
	})
	// iOS sends a tap's mouse events even though its pointerdown was
	// canceled: the mousedown would move the focus to the canvas, and the
	// touch keyboard would hide as soon as it showed.
	s.on(c, "mousedown", false, func(e js.Value) { e.Call("preventDefault") })
	s.on(c, "contextmenu", false, func(e js.Value) { e.Call("preventDefault") })
	s.on(c, "wheel", false, s.wheel)
	// Safari sends pinches as gesture events instead, whose scale is from
	// 1 as the pinch began; without preventDefault it zooms the page.
	pinch := 1.0
	gesture := func(e js.Value) {
		e.Call("preventDefault")
		scale := e.Get("scale").Float()
		if e.Get("type").String() == "gesturestart" {
			pinch = 1
		}
		if scale > 0 && pinch > 0 && scale != pinch {
			x, y := s.point(e)
			s.send(platform.SurfaceEvent{Kind: platform.PointerZoom, X: x, Y: y, Scale: scale / pinch, Mods: s.mods(e)})
		}
		pinch = scale
	}
	s.on(c, "gesturestart", false, gesture)
	s.on(c, "gesturechange", false, gesture)

	// Files dragged over the canvas, and dropped: their bytes are read, as
	// browsers give them, before the drop goes to the content (files.go).
	// The browser opens no file dropped on the window, which would leave
	// the app, whether the content takes it or not.
	files := func(e js.Value) bool {
		types := e.Get("dataTransfer").Get("types")
		return !types.IsNull() && !types.IsUndefined() && types.Call("includes", "Files").Bool()
	}
	over := func(e js.Value) {
		if !files(e) {
			return
		}
		e.Call("preventDefault")
		x, y := s.point(e)
		effect := "none"
		if s.send(platform.SurfaceEvent{Kind: platform.FileDragOver, X: x, Y: y}) {
			effect = "copy"
		}
		e.Get("dataTransfer").Set("dropEffect", effect)
	}
	s.on(c, "dragenter", false, over)
	s.on(c, "dragover", false, over)
	s.on(c, "dragleave", true, func(e js.Value) {
		if files(e) {
			s.send(platform.SurfaceEvent{Kind: platform.FileDragLeave})
		}
	})
	s.on(c, "drop", false, func(e js.Value) {
		if !files(e) {
			return
		}
		e.Call("preventDefault")
		x, y := s.point(e)
		droppedFiles := jsFileList(e.Get("dataTransfer").Get("files"))
		if len(droppedFiles) == 0 {
			s.send(platform.SurfaceEvent{Kind: platform.FileDragLeave})
			return
		}
		readJSFiles(s.w.b, droppedFiles, func(kept, _ []string, data [][]byte, _ error) {
			if s.closed {
				return
			}
			if len(kept) == 0 {
				s.send(platform.SurfaceEvent{Kind: platform.FileDragLeave})
				return
			}
			s.send(platform.SurfaceEvent{Kind: platform.FileDrop, X: x, Y: y, Files: drops.add(kept, data)})
		})
	})

	s.on(in, "focus", true, func(js.Value) {
		if s.ending {
			return
		}
		s.w.focused = true
		s.w.h.Focused()
		s.send(platform.SurfaceEvent{Kind: platform.SurfaceFocus})
	})
	s.on(in, "blur", true, func(js.Value) {
		if s.ending {
			return
		}
		s.w.focused = false
		s.send(platform.SurfaceEvent{Kind: platform.SurfaceBlur})
		s.w.h.Blurred()
	})
	s.on(in, "keydown", false, func(e js.Value) { s.key(e, true) })
	s.on(in, "keyup", false, func(e js.Value) { s.key(e, false) })
	s.on(in, "beforeinput", false, func(e js.Value) {
		switch e.Get("inputType").String() {
		case "insertText":
			if !e.Get("isComposing").Bool() && !s.composing {
				e.Call("preventDefault")
				if t := e.Get("data"); t.Type() == js.TypeString && t.String() != "" {
					s.send(platform.SurfaceEvent{Kind: platform.TextInput, Text: t.String()})
				}
			}
		case "insertCompositionText", "deleteCompositionText", "insertFromComposition":
		default:
			// Keys did what the rest do (Enter, Backspace, …); a paste
			// comes as its own event.
			e.Call("preventDefault")
		}
	})
	s.on(in, "compositionstart", true, func(js.Value) { s.composing = true })
	s.on(in, "compositionupdate", true, func(e js.Value) {
		if s.ending {
			return
		}
		t := e.Get("data").String()
		s.send(platform.SurfaceEvent{Kind: platform.TextComposition, Text: t, Caret: utf8.RuneCountInString(t)})
	})
	s.on(in, "compositionend", true, func(e js.Value) {
		s.composing = false
		if s.ending {
			return
		}
		s.send(platform.SurfaceEvent{Kind: platform.TextComposition})
		if t := e.Get("data"); t.Type() == js.TypeString && t.String() != "" {
			s.send(platform.SurfaceEvent{Kind: platform.TextInput, Text: t.String()})
		}
		in.Set("value", "")
	})
	s.on(in, "copy", false, func(e js.Value) { s.copy(e, "copy") })
	s.on(in, "cut", false, func(e js.Value) { s.copy(e, "cut") })
	s.on(in, "paste", false, func(e js.Value) { s.paste(e) })
}

// paste reads the browser's clipboardData into the backend's clipboard before
// forwarding the paste command. Plain text and HTML are read synchronously;
// pasted images and files are read asynchronously via File.arrayBuffer(),
// exposed as transfer.PNG (for Clipboard.ReadImage / ReadFormat) and as
// virtual /mygo-drop paths (for Clipboard.ReadFiles / os.ReadFile).
func (s *surface) paste(e js.Value) {
	e.Call("preventDefault")
	data := e.Get("clipboardData")
	if data.IsNull() || data.IsUndefined() {
		return
	}
	// The text formats pasted: plain text, HTML, and those of apps.
	var reps []transfer.Representation
	if types := data.Get("types"); !types.IsNull() && !types.IsUndefined() {
		for i := range types.Length() {
			f := jsString(types.Index(i))
			if f == "" || f == "Files" {
				continue
			}
			if v := jsString(data.Call("getData", f)); v != "" {
				reps = append(reps, transfer.Bytes(transfer.Format(f), []byte(v)))
			}
		}
	}
	text := jsString(data.Call("getData", "text/plain"))
	pastedFiles := clipboardFiles(data)
	if len(pastedFiles) == 0 {
		s.w.b.mu.Lock()
		s.w.b.clip = text
		s.w.b.clipData = transfer.Data{}
		if len(reps) > 0 {
			s.w.b.clipData = transfer.New(transfer.NewItem(reps...))
		}
		s.w.b.mu.Unlock()
		s.send(platform.SurfaceEvent{Kind: platform.SurfaceCommand, Text: "paste"})
		return
	}
	readJSFiles(s.w.b, pastedFiles, func(kept, mimes []string, blobs [][]byte, _ error) {
		if s.closed {
			return
		}
		// The first image is the clipboard's image, as PNG (ReadImage),
		// and in its own format: the browser makes PNG of the others, as
		// it decodes what it shows, which leaves Go's decoders out of
		// every app.
		img := -1
		for i, blob := range blobs {
			if len(blob) > 0 && (strings.HasPrefix(mimes[i], "image/") || isPNG(blob)) {
				img = i
				break
			}
		}
		if img < 0 || isPNG(blobs[img]) {
			var png []byte
			if img >= 0 {
				png = blobs[img]
			}
			s.pasted(text, reps, kept, mimes, blobs, img, png)
			return
		}
		browserPNG(s.w.b, blobs[img], mimes[img], func(png []byte) {
			if !s.closed {
				s.pasted(text, reps, kept, mimes, blobs, img, png)
			}
		})
	})
}

// pasted keeps what was pasted on the clipboard, then pastes: the image
// img of blobs (-1 for none) as png, unless nil, and in its own format,
// the text formats reps, and the files kept, as paths of /mygo-drop.
func (s *surface) pasted(text string, reps []transfer.Representation, kept, mimes []string, blobs [][]byte, img int, png []byte) {
	var items []transfer.Item
	var primaryReps []transfer.Representation
	if img >= 0 {
		if len(png) > 0 {
			primaryReps = append(primaryReps, transfer.Bytes(transfer.PNG, png))
		}
		if mime := mimes[img]; mime != "" && mime != string(transfer.PNG) && !strings.ContainsAny(mime, "\x00\r\n") {
			primaryReps = append(primaryReps, transfer.Bytes(transfer.Format(mime), blobs[img]))
		}
	}
	primaryReps = append(primaryReps, reps...)
	if len(primaryReps) > 0 {
		items = append(items, transfer.NewItem(primaryReps...))
	}
	if len(kept) > 0 {
		paths := drops.add(kept, blobs)
		if fd, err := transfer.FileData(paths...); err == nil {
			items = append(items, fd.Items()...)
		}
	}
	s.w.b.mu.Lock()
	s.w.b.clip = text
	s.w.b.clipData = transfer.Data{}
	if len(items) > 0 {
		s.w.b.clipData = transfer.New(items...)
	}
	s.w.b.mu.Unlock()
	s.send(platform.SurfaceEvent{Kind: platform.SurfaceCommand, Text: "paste"})
}

func clipboardFiles(data js.Value) []js.Value {
	var out []js.Value
	if items := data.Get("items"); !items.IsNull() && !items.IsUndefined() {
		for i := range items.Length() {
			item := items.Index(i)
			if item.IsNull() || item.IsUndefined() || jsString(item.Get("kind")) != "file" {
				continue
			}
			f := item.Call("getAsFile")
			if !f.IsNull() && !f.IsUndefined() {
				out = append(out, f)
			}
		}
	}
	if len(out) > 0 {
		return out
	}
	return jsFileList(data.Get("files"))
}

var pngMagic = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

func isPNG(b []byte) bool {
	return bytes.HasPrefix(b, pngMagic)
}

// browserPNG has the browser decode raw, an image of type mime, and
// encode it as PNG (createImageBitmap, OffscreenCanvas), and calls done
// on the main goroutine with the PNG, nil where it could not.
func browserPNG(b *Backend, raw []byte, mime string, done func([]byte)) {
	g := js.Global()
	if g.Get("createImageBitmap").Type() != js.TypeFunction || g.Get("OffscreenCanvas").Type() != js.TypeFunction {
		done(nil)
		return
	}
	u8 := g.Get("Uint8Array").New(len(raw))
	js.CopyBytesToJS(u8, raw)
	blob := g.Get("Blob").New([]any{u8}, map[string]any{"type": mime})
	var draw, read, got, fail js.Func
	release := func() {
		draw.Release()
		read.Release()
		got.Release()
		fail.Release()
	}
	draw = js.FuncOf(func(_ js.Value, args []js.Value) any {
		bmp := args[0]
		c := g.Get("OffscreenCanvas").New(bmp.Get("width"), bmp.Get("height"))
		c.Call("getContext", "2d").Call("drawImage", bmp, 0, 0)
		bmp.Call("close")
		return c.Call("convertToBlob", map[string]any{"type": "image/png"})
	})
	read = js.FuncOf(func(_ js.Value, args []js.Value) any { return args[0].Call("arrayBuffer") })
	got = js.FuncOf(func(_ js.Value, args []js.Value) any {
		buf := g.Get("Uint8Array").New(args[0])
		png := make([]byte, buf.Length())
		js.CopyBytesToGo(png, buf)
		release()
		b.sync(func() { done(png) })
		return nil
	})
	fail = js.FuncOf(func(js.Value, []js.Value) any {
		release()
		b.sync(func() { done(nil) })
		return nil
	})
	g.Call("createImageBitmap", blob).Call("then", draw).Call("then", read).Call("then", got).Call("catch", fail)
}

// lineHeight is how many DIPs a line of a wheel scrolls.
const lineHeight = 16

// wheel scrolls the content, or zooms it for a touchpad's pinch. A window
// in the page's element #mygo leaves the page the wheel its content does
// not take, which scrolls the page around it, as a scroll view at its end
// lets the one around it scroll; with Control held, the browser would zoom
// the page instead. A window filling the page keeps every wheel, which
// would otherwise go back a page or bounce it.
func (s *surface) wheel(e js.Value) {
	x, y := s.point(e)
	dx, dy := e.Get("deltaX").Float(), e.Get("deltaY").Float()
	ctrl := e.Get("ctrlKey").Bool()
	precise := true
	switch e.Get("deltaMode").Int() {
	case 1: // lines
		dx, dy, precise = dx*lineHeight, dy*lineHeight, false
	case 2: // pages
		dx, dy, precise = dx*s.width, dy*s.height, false
	default:
		// A wheel's notches, which browsers give as pixels too.
		if w := e.Get("wheelDeltaY"); w.Type() == js.TypeNumber && w.Int() != 0 && w.Int()%120 == 0 {
			precise = false
		}
	}
	chain := s.w.embedded && !ctrl
	if !chain {
		e.Call("preventDefault")
	} else if c := e.Get("cancelable"); c.Type() == js.TypeBoolean && !c.Bool() {
		// The page scrolls with the rest of a gesture whose first wheel
		// the content did not take: the browser no longer lets it be
		// taken, and the content scrolling too would move both.
		return
	}
	if precise && ctrl {
		// A touchpad's pinch, which Chrome and Firefox send as
		// scrolling with Control held, as they do Control and two
		// fingers: Chrome scrolls 100 pixels by the natural log of
		// the scale.
		s.send(platform.SurfaceEvent{Kind: platform.PointerZoom, X: x, Y: y, Scale: math.Exp(-dy / 100), Mods: s.mods(e)})
		return
	}
	if s.send(platform.SurfaceEvent{Kind: platform.PointerScroll, X: x, Y: y, DX: dx, DY: dy, Precise: precise, Mods: s.mods(e)}) && chain {
		e.Call("preventDefault")
	}
}

// copy has the content copy, or cut, its selection, and gives the browser
// the text, which the clipboard event carries to the system's clipboard.
func (s *surface) copy(e js.Value, cmd string) {
	e.Call("preventDefault")
	if !s.copied {
		s.send(platform.SurfaceEvent{Kind: platform.SurfaceCommand, Text: cmd})
	}
	s.copied = false
	s.w.b.mu.Lock()
	text, all := s.w.b.clip, s.w.b.clipData
	s.w.b.mu.Unlock()
	if data := e.Get("clipboardData"); !data.IsNull() && !data.IsUndefined() && text != "" {
		data.Call("setData", "text/plain", text)
		// The other text formats copied, as a rich text's HTML.
		for _, f := range all.Formats() {
			if f == transfer.Text || f == transfer.FileList || f == transfer.PNG {
				continue
			}
			if b, err := all.Read(f); err == nil {
				data.Call("setData", string(f), string(b))
			}
		}
	}
}

func buttonOf(b int) int {
	switch b {
	case 1:
		return 2
	case 2:
		return 1
	}
	return 0
}

// primary reports whether a pointer event is the primary pointer's, as
// the mouse is; browsers without isPrimary have the mouse alone.
func primary(e js.Value) bool {
	p := e.Get("isPrimary")
	return p.Type() != js.TypeBoolean || p.Bool()
}

// coalescedPointerEvents returns the moves the browser merged into a
// pointermove since the last frame, oldest first, its own the last, or
// undefined where the browser tells none.
func coalescedPointerEvents(e js.Value) js.Value {
	if e.Get("getCoalescedEvents").Type() != js.TypeFunction {
		return js.Undefined()
	}
	samples := e.Call("getCoalescedEvents")
	if samples.Type() != js.TypeObject || samples.Length() == 0 {
		return js.Undefined()
	}
	return samples
}

// sendPointerSample sends the pointer event e as one of kind.
func (s *surface) sendPointerSample(kind platform.SurfaceEventKind, e js.Value) {
	x, y := s.point(e)
	ev := pointerSample(kind, e)
	ev.X, ev.Y, ev.Mods = x, y, s.mods(e)
	s.send(ev)
}

// pointerSample returns an event of kind with the device, pressure, time
// and pen angles of the pointer event e.
func pointerSample(kind platform.SurfaceEventKind, e js.Value) platform.SurfaceEvent {
	pointer, pressure, pressureKnown := device(e)
	time, tiltX, tiltY, twist := 0.0, 0, 0, 0
	if v := e.Get("timeStamp"); v.Type() == js.TypeNumber {
		time = v.Float()
	}
	if v := e.Get("tiltX"); v.Type() == js.TypeNumber {
		tiltX = v.Int()
	}
	if v := e.Get("tiltY"); v.Type() == js.TypeNumber {
		tiltY = v.Int()
	}
	if v := e.Get("twist"); v.Type() == js.TypeNumber {
		twist = v.Int()
	}
	return platform.SurfaceEvent{Kind: kind, Pointer: pointer, Pressure: pressure, PressureKnown: pressureKnown, Time: time, TiltX: tiltX, TiltY: tiltY, Twist: twist}
}

// touch sends a finger's pointer event as a touch of kind, by its
// pointerId, with the size of its contact, for the views that follow each
// finger (platform.TouchDown): the primary finger is the pointer as well.
func (s *surface) touch(e js.Value, kind platform.SurfaceEventKind) {
	if t := e.Get("pointerType"); t.Type() != js.TypeString || t.String() != "touch" {
		return
	}
	x, y := s.point(e)
	_, pressure, pressureKnown := device(e)
	w, h := contact(e)
	time := 0.0
	if v := e.Get("timeStamp"); v.Type() == js.TypeNumber {
		time = v.Float()
	}
	s.send(platform.SurfaceEvent{Kind: kind, ID: uint64(e.Get("pointerId").Int()), X: x, Y: y, Mods: s.mods(e), Pressure: pressure,
		PressureKnown: pressureKnown, Width: w, Height: h, Time: time})
}

// cancelEvent returns the event of a pointer the browser took (pointercancel)
// at x, y: a finger lets go far outside what it pressed, as on phones, which
// ends its pan, press and long press; a mouse's or a pen's buttons go up with
// no release.
func cancelEvent(pointer platform.PointerKind, x, y float64, mods platform.Modifiers) platform.SurfaceEvent {
	if pointer == platform.PointerTouch {
		return platform.SurfaceEvent{Kind: platform.PointerUp, X: -1e6, Y: -1e6, Mods: mods, Pointer: pointer, Canceled: true}
	}
	return platform.SurfaceEvent{Kind: platform.PointerCancel, X: x, Y: y, Mods: mods, Pointer: pointer}
}

// contact returns the size of a finger's contact of a pointer event, in
// CSS pixels (width and height), or 0 where the browser does not tell it:
// it reports 1 by 1 then, as for a mouse.
func contact(e js.Value) (w, h float64) {
	wv, hv := e.Get("width"), e.Get("height")
	if wv.Type() != js.TypeNumber || hv.Type() != js.TypeNumber {
		return 0, 0
	}
	if w, h = wv.Float(), hv.Float(); w <= 1 && h <= 1 {
		return 0, 0
	}
	return w, h
}

// device returns the device of a pointer event (pointerType) and its
// pressure, which browsers give a mouse too: 0.5 while a button is down.
func device(e js.Value) (platform.PointerKind, float64, bool) {
	k := platform.PointerMouse
	if t := e.Get("pointerType"); t.Type() == js.TypeString {
		switch t.String() {
		case "pen":
			k = platform.PointerPen
		case "touch":
			k = platform.PointerTouch
		}
	}
	if p := e.Get("pressure"); p.Type() == js.TypeNumber {
		return k, p.Float(), k == platform.PointerPen
	}
	return k, 0, false
}

// chord returns the press or release of button, a DOM pointermove's, with
// buttons the DOM's buttons held after it: a button going down or up while
// another is held. ok is false for a move that changed no button (button
// -1), or changed a side button's.
func chord(button, buttons int) (kind platform.SurfaceEventKind, b int, ok bool) {
	if button < 0 || button > 2 {
		return 0, 0, false
	}
	b = buttonOf(button)
	// buttons has a bit per button: 1 the primary, 2 the secondary, 4 the
	// middle, as MyGo numbers them.
	if buttons&(1<<b) != 0 {
		return platform.PointerDown, b, true
	}
	return platform.PointerUp, b, true
}

// point returns where a pointer event happened in the canvas, in DIPs.
func (s *surface) point(e js.Value) (float64, float64) {
	r := s.canvas.Call("getBoundingClientRect")
	return e.Get("clientX").Float() - r.Get("left").Float(), e.Get("clientY").Float() - r.Get("top").Float()
}

// mods returns the modifiers of an event. Command is Control on a Mac, as
// the shortcuts of package ui, which take a browser for another system
// than macOS, expect Control where Macs have Command.
func (s *surface) mods(e js.Value) platform.Modifiers {
	var m platform.Modifiers
	if e.Get("shiftKey").Bool() {
		m |= platform.ModShift
	}
	if e.Get("altKey").Bool() {
		m |= platform.ModAlt
	}
	ctrl, meta := e.Get("ctrlKey").Bool(), e.Get("metaKey").Bool()
	if s.w.b.mac {
		ctrl, meta = meta, ctrl
	}
	if ctrl {
		m |= platform.ModCtrl
	}
	if meta {
		m |= platform.ModSuper
	}
	return m
}

// key handles a key going down or up in the textarea. Keys that type text
// come as text from beforeinput, after this, and keys an input method
// takes are its own. The browser does nothing of its own with keys but
// those typing text, copying and pasting, and those of its own (F5, F11,
// F12, …).
func (s *surface) key(e js.Value, down bool) {
	if down {
		s.copied = false
		s.captured = s.capture || s.captured && e.Get("repeat").Bool()
	}
	captured := s.captured
	name, code := e.Get("key").String(), e.Get("code").String()
	mods := s.mods(e)
	if e.Get("isComposing").Bool() || e.Get("keyCode").Int() == 229 {
		if !down {
			// The input method took the key up of a key the content got
			// pressed, as it began composing while the key was held: the
			// key goes up all the same.
			s.held.Lift(keyOf(name, code), codeKey(code), mods, s.send)
		}
		return
	}
	switch name {
	case "Shift", "Control", "Alt", "Meta", "CapsLock", "AltGraph":
		s.send(platform.SurfaceEvent{Kind: platform.ModifiersChanged, Mods: mods})
		if name == "Meta" && !down && s.w.b.mac {
			// A Mac's browsers send no key up for the keys let go of
			// while Command is held: they go up with it.
			s.held.LiftAll(mods, s.send)
		}
		s.rawKey(e, code, codeKey(code), mods, down)
		return
	case "Dead", "Process", "Unidentified", "Compose":
		if !down {
			s.held.Lift(keyOf(name, code), codeKey(code), mods, s.send)
		}
		if name != "Process" {
			s.rawKey(e, code, codeKey(code), mods, down)
		}
		return
	}
	k, physical, keyCode := keyOf(name, code), codeKey(code), platform.KeyCodeForDOM(code)
	primary := mods&platform.ModCtrl != 0
	if down && primary && mods&(platform.ModAlt|platform.ModShift) == 0 && !captured {
		switch k {
		case platform.KeyV:
			// The paste event brings the clipboard's text.
			return
		case platform.KeyC, platform.KeyX:
			// The content copies now, and the copy event that follows
			// gives the browser the text.
			s.send(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: k, PhysicalKey: physical, Code: keyCode, Mods: mods, Repeat: e.Get("repeat").Bool()})
			s.copied = true
			return
		}
	}
	if down && mods == platform.ModShift && k == platform.KeyInsert && !captured {
		// Shift+Insert pastes, as Ctrl+V: the paste event brings the
		// clipboard's text, which the content could not read itself.
		return
	}
	kind := platform.KeyReleased
	if down {
		kind = platform.KeyPressed
	}
	s.send(platform.SurfaceEvent{Kind: kind, Key: k, PhysicalKey: physical, Code: keyCode, Mods: mods, Repeat: e.Get("repeat").Bool()})
	if !down {
		return
	}
	switch {
	case captured || s.capture:
		// What the browser keeps for itself (Cmd+W, Cmd+T, Ctrl+Tab)
		// it does anyway.
		e.Call("preventDefault")
	case name == "F5" || name == "F11" || name == "F12":
	case utf8.RuneCountInString(name) > 1 || primary:
		e.Call("preventDefault")
	}
}

// rawKey sends a key shortcuts have no name for by its position, code being
// the KeyboardEvent's; what the content takes the browser does nothing with.
func (s *surface) rawKey(e js.Value, code string, physical platform.Key, mods platform.Modifiers, down bool) {
	keyCode := platform.KeyCodeForDOM(code)
	if keyCode == platform.CodeUnknown {
		return
	}
	kind := platform.RawKeyReleased
	if down {
		kind = platform.RawKeyPressed
	}
	if s.send(platform.SurfaceEvent{Kind: kind, PhysicalKey: physical, Code: keyCode, Mods: mods, Repeat: e.Get("repeat").Bool()}) {
		e.Call("preventDefault")
	}
}

// keyOf returns the key of a KeyboardEvent's key and code: letters and
// digits by what they type, as other systems tell them.
func keyOf(name, code string) platform.Key {
	if utf8.RuneCountInString(name) == 1 {
		r, _ := utf8.DecodeRuneInString(name)
		if k := platform.KeyForRune(r); k != platform.KeyUnknown {
			return k
		}
	}
	if k, ok := named[name]; ok {
		return k
	}
	return codeKey(code)
}

// codeKey returns the key at a KeyboardEvent's code: its position on an
// ANSI US keyboard (SurfaceEvent.PhysicalKey).
func codeKey(code string) platform.Key {
	switch {
	case len(code) == 4 && code[:3] == "Key":
		return platform.KeyA + platform.Key(code[3]-'A')
	case len(code) == 6 && code[:5] == "Digit":
		return platform.Key0 + platform.Key(code[5]-'0')
	}
	if k, ok := codes[code]; ok {
		return k
	}
	return platform.KeyUnknown
}

var named = map[string]platform.Key{
	"Enter": platform.KeyEnter, "Escape": platform.KeyEscape, "Backspace": platform.KeyBackspace, "Tab": platform.KeyTab,
	" ": platform.KeySpace, "Delete": platform.KeyDelete, "Insert": platform.KeyInsert, "Home": platform.KeyHome, "End": platform.KeyEnd,
	"PageUp": platform.KeyPageUp, "PageDown": platform.KeyPageDown, "ArrowLeft": platform.KeyLeft, "ArrowRight": platform.KeyRight,
	"ArrowUp": platform.KeyUp, "ArrowDown": platform.KeyDown, "ContextMenu": platform.KeyContextMenu,
	"BrowserBack": platform.KeyBack, "BrowserForward": platform.KeyForward,
	"F1": platform.KeyF1, "F2": platform.KeyF2, "F3": platform.KeyF3, "F4": platform.KeyF4, "F5": platform.KeyF5, "F6": platform.KeyF6,
	"F7": platform.KeyF7, "F8": platform.KeyF8, "F9": platform.KeyF9, "F10": platform.KeyF10, "F11": platform.KeyF11, "F12": platform.KeyF12,
}

var codes = map[string]platform.Key{
	"Minus": platform.KeyMinus, "Equal": platform.KeyEqual, "Comma": platform.KeyComma, "Period": platform.KeyPeriod,
	"Slash": platform.KeySlash, "Semicolon": platform.KeySemicolon, "Quote": platform.KeyQuote, "BracketLeft": platform.KeyBracketLeft,
	"BracketRight": platform.KeyBracketRight, "Backslash": platform.KeyBackslash, "Backquote": platform.KeyBackquote, "Space": platform.KeySpace,
}

// focus gives the window the keyboard: its textarea.
func (s *surface) focus() {
	s.input.Call("focus", map[string]any{"preventScroll": true})
}

// measure takes the canvas's size and the device pixel ratio, and tells the
// content when they changed.
func (s *surface) measure() bool {
	r := s.canvas.Call("getBoundingClientRect")
	w, h, scale := r.Get("width").Float(), r.Get("height").Float(), devicePixelRatio()
	if w == s.width && h == s.height && scale == s.scale {
		return false
	}
	s.width, s.height, s.scale = w, h, scale
	s.send(platform.SurfaceEvent{Kind: platform.SurfaceResize})
	return true
}

// pixels returns the size of frames, as package ui computes it.
func (s *surface) pixels() (int, int) {
	return platform.FramePixels(float32(s.width), float32(s.height), float32(s.scale))
}

// drawFrame handles a frame of the browser's, when the content asked for
// one, with the canvas as large as the frame and WebGL's context current.
func (s *surface) drawFrame() {
	s.pending = false
	if s.closed || !s.w.visible {
		return
	}
	s.measure()
	pw, ph := s.pixels()
	if s.canvas.Get("width").Int() != pw || s.canvas.Get("height").Int() != ph {
		s.canvas.Set("width", pw)
		s.canvas.Set("height", ph)
	}
	if s.gl != nil {
		s.gl.MakeCurrent()
	}
	s.send(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
}

func (s *surface) Native() platform.SurfaceNative {
	if s.gl == nil {
		return platform.SurfaceNative{}
	}
	return platform.SurfaceNative{Canvas: s.gl.ID()}
}

func (s *surface) Size() (float64, float64, float64) { return s.width, s.height, s.scale }

func (s *surface) RequestFrame() {
	if s.pending || s.closed {
		return
	}
	s.pending = true
	s.request = js.Global().Call("requestAnimationFrame", s.frame)
}

// RefreshRate is unknown: browsers do not tell it.
func (s *surface) RefreshRate() float64 { return 0 }

// Occluded reports whether the page is hidden, as in a tab in the
// background, where browsers give no frames.
func (s *surface) Occluded() bool { return js.Global().Get("document").Get("hidden").Bool() }

func (s *surface) PresentPixels(pix []byte, stride, width, height int) {
	if s.gl != nil {
		if err := s.presenter.Present(pix, stride, width, height); err != nil {
			log.Print("mygo: ", err)
		}
		return
	}
	if s.ctx2d.IsUndefined() || s.ctx2d.IsNull() || width <= 0 || height <= 0 {
		return
	}
	s.full, s.shownW, s.shownH = false, width, height
	rgba := s.straight(pix, stride, image.Rect(0, 0, width, height))
	if s.image.IsUndefined() || s.image.Get("width").Int() != width || s.image.Get("height").Int() != height {
		s.image = s.ctx2d.Call("createImageData", width, height)
	}
	js.CopyBytesToJS(s.image.Get("data"), rgba)
	s.ctx2d.Call("putImageData", s.image, 0, 0)
}

// straight returns the pixels of r of a premultiplied BGRA frame as
// straight RGBA, which ImageData holds, in s.rgba.
func (s *surface) straight(pix []byte, stride int, r image.Rectangle) []byte {
	n := 4 * r.Dx() * r.Dy()
	if cap(s.rgba) < n {
		s.rgba = make([]byte, n)
	}
	toStraightRGBA(s.rgba[:n], pix, stride, r)
	return s.rgba[:n]
}

// toStraightRGBA writes the pixels of r of a premultiplied BGRA frame to
// dst, rows of r's width, as straight RGBA.
func toStraightRGBA(dst, pix []byte, stride int, r image.Rectangle) {
	w := 4 * r.Dx()
	for y := 0; y < r.Dy(); y++ {
		src, out := pix[(r.Min.Y+y)*stride+4*r.Min.X:][:w], dst[w*y:][:w]
		for x := 0; x < w; x += 4 {
			b, g, rr, a := src[x], src[x+1], src[x+2], src[x+3]
			if a != 0 && a != 255 {
				rr, g, b = unpremul(rr, a), unpremul(g, a), unpremul(b, a)
			}
			out[x], out[x+1], out[x+2], out[x+3] = rr, g, b, a
		}
	}
}

func (s *surface) PresentDamage(pix []byte, stride, width, height int, damage []image.Rectangle) {
	if s.gl != nil || s.full || width != s.shownW || height != s.shownH {
		s.PresentPixels(pix, stride, width, height)
		return
	}
	if s.ctx2d.IsUndefined() || s.ctx2d.IsNull() || width <= 0 || height <= 0 {
		return
	}
	frame := image.Rect(0, 0, width, height)
	for _, d := range damage {
		d = d.Intersect(frame)
		if d.Empty() {
			continue
		}
		rgba := s.straight(pix, stride, d)
		img := s.dmgScratch(d.Dx(), d.Dy())
		js.CopyBytesToJS(img.Get("data"), rgba)
		s.ctx2d.Call("putImageData", img, d.Min.X, d.Min.Y)
	}
}

// dmgImage is a scratch ImageData of one size, reused across frames.
type dmgImage struct {
	w, h int
	img  js.Value
}

// dmgScratch returns a scratch ImageData of dw×dh, reusing a cached one
// when a rectangle of that size was uploaded before.
func (s *surface) dmgScratch(dw, dh int) js.Value {
	for i := 0; i < s.dmgImageN; i++ {
		if d := &s.dmgImages[i]; d.w == dw && d.h == dh {
			return d.img
		}
	}
	img := s.ctx2d.Call("createImageData", dw, dh)
	if s.dmgImageN < len(s.dmgImages) {
		s.dmgImages[s.dmgImageN] = dmgImage{dw, dh, img}
		s.dmgImageN++
	} else {
		s.dmgImages[0] = dmgImage{dw, dh, img}
	}
	return img
}

func unpremul(c, a byte) byte { return byte(min(255, (int(c)*255+int(a)/2)/int(a))) }

var cursors = [...]string{
	platform.CursorDefault: "default", platform.CursorPointer: "pointer", platform.CursorText: "text", platform.CursorMove: "move",
	platform.CursorResizeEW: "ew-resize", platform.CursorResizeNS: "ns-resize", platform.CursorResizeNWSE: "nwse-resize",
	platform.CursorResizeNESW: "nesw-resize", platform.CursorNotAllowed: "not-allowed", platform.CursorCrosshair: "crosshair",
	platform.CursorGrab: "grab", platform.CursorGrabbing: "grabbing", platform.CursorResizeN: "n-resize", platform.CursorResizeE: "e-resize",
	platform.CursorResizeS: "s-resize", platform.CursorResizeW: "w-resize", platform.CursorResizeColumn: "col-resize",
	platform.CursorResizeRow: "row-resize", platform.CursorVerticalText: "vertical-text", platform.CursorCopy: "copy",
	platform.CursorAlias: "alias", platform.CursorContextMenu: "context-menu", platform.CursorNone: "none",
	platform.CursorProgress: "progress", platform.CursorWait: "wait", platform.CursorHelp: "help", platform.CursorCell: "cell",
	platform.CursorZoomIn: "zoom-in", platform.CursorZoomOut: "zoom-out", platform.CursorAllScroll: "all-scroll",
	platform.CursorNoDrop: "no-drop",
}

// CaptureKeys gives the content every key pressed first: copying and
// pasting keys come as keys rather than the browser's clipboard events,
// and the browser does nothing with the keys it lets a page keep (F5,
// Ctrl+S, Ctrl+P).
func (s *surface) CaptureKeys(on bool) { s.capture = on }

func (s *surface) SetCursor(c platform.Cursor) {
	name := "default"
	if int(c) < len(cursors) && cursors[c] != "" {
		name = cursors[c]
	}
	s.canvas.Get("style").Set("cursor", name)
}

// SetTextInput moves the textarea to the caret, where input methods show
// their candidates, and lets touch devices show their keyboard while an
// element takes text: browsers show it, or hide it, as the inputmode of
// the focused textarea changes, in the layout of the input's keyboard.
// Keys of a hardware keyboard come either way.
func (s *surface) SetTextInput(t platform.TextInputState) {
	if s.leftComposition(t) {
		s.endComposition()
	}
	if mode := inputMode(t); mode != inputMode(s.text) {
		s.input.Call("setAttribute", "inputmode", mode)
	}
	if ac := autocomplete(t); ac != autocomplete(s.text) {
		s.input.Call("setAttribute", "autocomplete", ac)
	}
	s.text = t
	st := s.input.Get("style")
	if !t.Active {
		st.Set("left", "0")
		st.Set("top", "0")
		return
	}
	st.Set("left", ftoa(t.Caret.X)+"px")
	st.Set("top", ftoa(t.Caret.Y)+"px")
	st.Set("height", ftoa(max(t.Caret.H, 1))+"px")
}

// leftComposition reports whether the content ended what the browser
// composes as t follows the input it was composed in: the focus left that
// input, which committed it or gave it up.
func (s *surface) leftComposition(t platform.TextInputState) bool {
	if !s.composing || t.Active && t.Client == s.text.Client {
		return false
	}
	if c := s.text.Client; c != nil {
		_, marked := c.MarkedRange()
		return !marked
	}
	return true
}

// endComposition ends the browser's composition, which it ends only as
// the textarea loses the focus: else the input method goes on composing
// the word the content committed, which the next input would get again.
// What the browser sends meanwhile is the content's already.
func (s *surface) endComposition() {
	if !js.Global().Get("document").Get("activeElement").Equal(s.input) {
		return
	}
	s.ending = true
	s.input.Call("blur")
	s.focus()
	s.ending = false
	s.composing = false
	s.input.Set("value", "")
}

// inputMode returns the textarea's inputmode for t: none while nothing
// takes text, which hides the on-screen keyboard.
func inputMode(t platform.TextInputState) string {
	if !t.Active {
		return "none"
	}
	switch t.Traits.Keyboard {
	case platform.KeyboardNumber:
		return "numeric"
	case platform.KeyboardDecimal:
		return "decimal"
	case platform.KeyboardPhone:
		return "tel"
	case platform.KeyboardEmail:
		return "email"
	case platform.KeyboardURL:
		return "url"
	case platform.KeyboardSearch:
		return "search"
	}
	// Both the default keyboard and KeyboardASCII use the text inputmode.
	return "text"
}

// autocompletes are the textarea's autocomplete of each AutofillKind,
// what the browser offers to fill in, as a code from a message.
var autocompletes = [...]string{
	platform.AutofillNone:        "off",
	platform.AutofillUsername:    "username",
	platform.AutofillPassword:    "current-password",
	platform.AutofillNewPassword: "new-password",
	platform.AutofillOneTimeCode: "one-time-code",
	platform.AutofillEmail:       "email",
	platform.AutofillName:        "name",
	platform.AutofillPhone:       "tel",
	platform.AutofillAddress:     "street-address",
	platform.AutofillPostalCode:  "postal-code",
	platform.AutofillCreditCard:  "cc-number",
}

// autocomplete returns the textarea's autocomplete for t: off while
// nothing takes text.
func autocomplete(t platform.TextInputState) string {
	if k := int(t.Traits.Autofill); t.Active && k < len(autocompletes) {
		return autocompletes[k]
	}
	return "off"
}

func (s *surface) UpdateAccessibility(*platform.AccessTree)  {}
func (s *surface) StartDataDrag(platform.DragRequest)        {}
func (s *surface) CancelDataDrag()                           {}
func (s *surface) SetDropFormats([]transfer.Format)          {}
func (s *surface) PlaceWebViews([]platform.WebViewPlacement) {}

func (s *surface) NewWebView(*platform.WindowOptions, platform.WindowHandler) (platform.WebView, error) {
	return nil, errUnsupported
}

func (s *surface) close() {
	s.closed = true
	if s.pending {
		js.Global().Call("cancelAnimationFrame", s.request)
	}
	if !s.observer.IsUndefined() {
		s.observer.Call("disconnect")
	}
	for _, l := range s.global {
		l.target.Call("removeEventListener", l.event, l.fn)
	}
	// The functions may still be called back once: they find the surface
	// closed. They are released after the frame.
	funcs, frame := s.funcs, s.frame
	var release js.Func
	release = js.FuncOf(func(js.Value, []js.Value) any {
		for _, f := range funcs {
			f.Release()
		}
		frame.Release()
		release.Release()
		return nil
	})
	js.Global().Call("setTimeout", release, 1000)
}

func itoa(n int) string     { return strconv.Itoa(n) }
func ftoa(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
