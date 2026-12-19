//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"errors"
	"slices"
	"strings"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

// The clipboard is the display's GdkClipboard. GTK 4 reads it only
// asynchronously: the synchronous reads of platform.Clipboard run the
// main loop until the data came (await), as GTK 3's wait functions did.
// The data written is offered by MIME type (newLazyContent), each read as
// a reader asks for it, and released once another owner takes the
// clipboard, the app clears it, or Flush reads it whole.

var (
	gdkClipboardSetContent func(cb, provider ptr) bool
	gdkClipboardGetFormats func(cb ptr) ptr
	gdkClipboardIsLocal    func(cb ptr) bool
	gdkClipboardStoreAsync func(cb ptr, prio int32, cancellable, cb2, data ptr)
	gdkClipboardStoreFin   func(cb, res ptr, gerr *ptr) bool
	gdkClipboardReadTexAsy func(cb, cancellable, cb2, data ptr)
	gdkClipboardReadTexFin func(cb, res ptr, gerr *ptr) ptr

	clipboardConnected  bool
	clipboardGeneration uint64
	clipboardChanged    func()
	// clipboardCurrent is what the app wrote, while the clipboard holds it.
	clipboardCurrent *lazyContent
)

// gtkPasswordManagerHint is KDE's MIME type of confidential content,
// offered next to the content with the value "secret", which Klipper and
// other clipboard managers leave out of their histories. It is no MIME
// type to GTK 4, which has no '/' in it: GDK offers it but refuses to
// convert it, on X11 and Wayland. On X11 the app answers its requests
// itself (x11ServeConcealed), in an emission hook of GDK's xevent, which
// runs before GDK's own clipboard sees them; on Wayland a clipboard
// manager reads no value of it.
const gtkPasswordManagerHint = "x-kde-passwordManagerHint"

// x11ServeConcealed answers an X SelectionRequest of the clipboard's
// gtkPasswordManagerHint while the app owns concealed content, and reports
// whether it did. ev is an XSelectionRequestEvent.
func x11ServeConcealed(ev ptr) bool {
	c := clipboardCurrent
	if c == nil {
		return false
	}
	value, ok := c.extra[gtkPasswordManagerHint]
	if !ok || field[uint64](ev, 48) != xatom("CLIPBOARD") || field[uint64](ev, 56) != xatom(gtkPasswordManagerHint) {
		return false
	}
	requestor, selection, target, property, time := field[uint64](ev, 40), field[uint64](ev, 48), field[uint64](ev, 56), field[uint64](ev, 64), field[uint64](ev, 72)
	if property == 0 { // obsolete requestors name no property
		property = target
	}
	xlib.errorTrapPush(xlib.display)
	xlib.changeProperty(xlib.dpy, requestor, property, target, 8, 0, unsafe.Pointer(&value[0]), int32(len(value))) // PropModeReplace
	// XSelectionEvent: type, serial, send_event, display, requestor,
	// selection, target, property, time.
	notify := [24]uint64{xSelectionNotify, 0, 1, uint64(xlib.dpy), requestor, selection, target, property, time} // an XEvent
	xlib.sendEvent(xlib.dpy, requestor, false, 0, unsafe.Pointer(&notify[0]))
	xlib.flush(xlib.dpy)
	xlib.errorTrapPop(xlib.display)
	return true
}

func initClipboardCallbacks() { initContentCallbacks() }

type clipboard struct{}

func bindClipboardSetContent() {
	if gdkClipboardSetContent == nil {
		mustBind(libGTK, &gdkClipboardSetContent, "gdk_clipboard_set_content")
	}
}

// clip returns the display's clipboard, which tells of its changes.
func clip() ptr {
	cb := gdkDisplayGetClipboard(gdkDisplayGetDefault())
	if !clipboardConnected {
		clipboardConnected = true
		loadContent()
		t := libGTK
		bindClipboardSetContent()
		mustBind(t, &gdkClipboardGetFormats, "gdk_clipboard_get_formats")
		mustBind(t, &gdkClipboardIsLocal, "gdk_clipboard_is_local")
		mustBind(t, &gdkClipboardStoreAsync, "gdk_clipboard_store_async")
		mustBind(t, &gdkClipboardStoreFin, "gdk_clipboard_store_finish")
		mustBind(t, &gdkClipboardReadTexAsy, "gdk_clipboard_read_texture_async")
		mustBind(t, &gdkClipboardReadTexFin, "gdk_clipboard_read_texture_finish")
		connectFunc(cb, "changed", func(ptr) {
			clipboardGeneration++
			if clipboardCurrent != nil && !gdkClipboardIsLocal(cb) {
				clipboardCurrent = nil
			}
			if clipboardChanged != nil {
				clipboardChanged()
			}
		})
	}
	return cb
}

func (clipboard) WatchChanges(changed func()) (func(), error) {
	clip()
	clipboardChanged = changed
	return func() { clipboardChanged = nil }, nil
}

func (clipboard) ReadText() string { return readBoardText(clip()) }

// readBoardText reads board's text, "" for none. The clipboard's
// functions must be bound (clip).
func readBoardText(board ptr) string {
	b := readBoardSync(board, string(mimeTypes([]transfer.Format{transfer.Text})[0]))
	if b == nil {
		b = readBoardSync(board, "text/plain")
	}
	return string(b)
}

func (c clipboard) WriteText(text string) { _ = c.WriteData(transfer.TextData(text), false, nil) }

func (clipboard) ReadHTML() string { return string(readClipboardSync("text/html")) }

func (c clipboard) WriteHTML(markup string) {
	_ = c.WriteData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.HTML, []byte(markup)), transfer.Bytes(transfer.Text, []byte(markup)))), false, nil)
}

// ReadImage returns the clipboard's image as PNG, which GDK converts any
// image it reads to.
func (clipboard) ReadImage() []byte {
	board := clip()
	var png []byte
	await(func(cancellable ptr, done func()) {
		id := pending.add(func(source, res ptr) {
			defer done()
			var gerr ptr
			t := gdkClipboardReadTexFin(board, res, &gerr)
			if t == 0 {
				gErrorFree(gerr)
				return
			}
			png = pngFromTexture(t)
			gObjectUnref(t)
		})
		gdkClipboardReadTexAsy(board, cancellable, cbAsyncReady, id)
	})
	return png
}

func (c clipboard) WriteImage(png []byte) error {
	if t := textureFromPNG(png); t == 0 {
		return errors.New("mygo: not an image GDK reads")
	} else {
		gObjectUnref(t)
	}
	return c.WriteData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, png))), false, nil)
}

func (clipboard) Clear() {
	clipboardCurrent = nil
	gdkClipboardSetContent(clip(), 0)
}

func (clipboard) AvailableFormats() []string {
	return contentFormats(gdkClipboardGetFormats(clip()))
}

// readClipboardSync reads the clipboard's data of a MIME type, nil for
// none.
func readClipboardSync(mime string) []byte { return readBoardSync(clip(), mime) }

// readBoardSync reads board's data of a MIME type, nil for none.
func readBoardSync(board ptr, mime string) []byte {
	if !slices.Contains(contentFormats(gdkClipboardGetFormats(board)), mime) {
		return nil
	}
	var data []byte
	await(func(cancellable ptr, done func()) {
		readClipboard(board, mime, cancellable, func(b []byte) {
			data = b
			done()
		})
	})
	return data
}

func (c clipboard) WriteData(data transfer.Data, concealed bool, released func()) error {
	if len(data.Formats()) == 0 {
		c.Clear()
		if released != nil {
			released()
		}
		return nil
	}
	var extra map[string][]byte
	if concealed {
		extra = map[string][]byte{gtkPasswordManagerHint: []byte("secret")}
		hookXEvents()
	}
	board := clip()
	content, provider := newLazyContent(data, extra, released)
	defer gObjectUnref(provider)
	if !gdkClipboardSetContent(board, provider) {
		content.released = nil
		return errors.New("mygo: cannot own the clipboard")
	}
	clipboardCurrent = content
	return nil
}

func (clipboard) Formats() []transfer.Format {
	if s := clipboardCurrent; s != nil {
		return s.data.Formats()
	}
	formats, _ := offered(contentFormats(gdkClipboardGetFormats(clip())))
	if formats == nil {
		formats = []transfer.Format{}
	}
	return formats
}

func (c clipboard) ReadData(formats []transfer.Format) (transfer.Data, error) {
	generation := clipboardGeneration
	board := clip()
	if s := clipboardCurrent; s != nil {
		if len(formats) == 0 {
			formats = s.data.Formats()
		}
		d, err := s.data.Materialize(formats)
		if generation != clipboardGeneration || clipboardCurrent != s {
			return transfer.Data{}, platform.ErrClipboardChanged
		}
		return d, err
	}
	have, from := offered(contentFormats(gdkClipboardGetFormats(board)))
	if len(formats) == 0 {
		formats = have
		if len(formats) == 0 {
			return transfer.Data{}, nil
		}
	}
	var reps []transfer.Representation
	for n, f := range formats {
		if slices.Contains(formats[:n], f) || !slices.Contains(have, f) {
			continue
		}
		var b []byte
		if f == transfer.PNG && from[f] != string(transfer.PNG) {
			b = c.ReadImage()
			if b == nil {
				return transfer.Data{}, errors.New("mygo: cannot convert clipboard image")
			}
		} else {
			b = readClipboardSync(from[f])
			if b == nil {
				return transfer.Data{}, transfer.ErrFormat
			}
			if len(b) > 64<<20 {
				return transfer.Data{}, errors.New("mygo: oversized clipboard representation")
			}
		}
		if generation != clipboardGeneration {
			return transfer.Data{}, platform.ErrClipboardChanged
		}
		if f == transfer.FileList {
			b = gtkURIFileList(b)
			if len(b) == 0 {
				continue
			}
		}
		reps = append(reps, transfer.Bytes(f, b))
	}
	if len(reps) == 0 {
		return transfer.Data{}, transfer.ErrFormat
	}
	return transfer.New(transfer.NewItem(reps...)), nil
}

// Flush hands the clipboard to the system's clipboard manager, which keeps
// it after the app quits.
func (clipboard) Flush() error {
	s := clipboardCurrent
	if s == nil {
		return nil
	}
	generation := clipboardGeneration
	d, err := s.data.Materialize(s.data.Formats())
	if err != nil {
		return err
	}
	if clipboardCurrent != s || generation != clipboardGeneration {
		return platform.ErrClipboardChanged
	}
	// The provider serves the bytes read now, whether or not a clipboard
	// manager takes them: what they were read from goes.
	s.data = d
	s.release()
	board := clip()
	await(func(cancellable ptr, done func()) {
		id := pending.add(func(source, res ptr) {
			defer done()
			var gerr ptr
			if !gdkClipboardStoreFin(board, res, &gerr) {
				gErrorFree(gerr)
				err = platform.ErrClipboardPersistence
			}
		})
		gdkClipboardStoreAsync(board, 0, cancellable, cbAsyncReady, id)
	})
	return err
}

func (c clipboard) Close() {
	if clipboardCurrent != nil {
		c.Clear()
	}
}

// gtkURIFileList returns the file URIs of a URI list, which carries links
// too: the representation of files, derived apart from the URI list.
func gtkURIFileList(body []byte) []byte {
	var files []string
	for line := range strings.SplitSeq(string(body), "\n") {
		line = strings.Trim(line, "\x00 \t\r\n")
		if strings.HasPrefix(strings.ToLower(line), "file:") {
			files = append(files, line)
		}
	}
	return []byte(strings.Join(files, "\r\n"))
}
