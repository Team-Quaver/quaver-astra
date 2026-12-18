//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"errors"
	"slices"
	"sort"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

// What the clipboard and drag and drop share in GTK 4: data offered as a
// GdkContentProvider by MIME type, read only as a reader asks for a type,
// and data read from a GdkClipboard or a GdkDrop as a stream, which this
// file reads whole, asynchronously, as the main loop runs.

var (
	contentOnce                             sync.Once
	gdkContentFormatsGetMimeTypes           func(f ptr, n *uintptr) ptr
	gdkContentFormatsNew                    func(mimes **byte, n uint32) ptr
	gdkContentFormatsRef                    func(f ptr) ptr
	gdkContentFormatsUnref                  func(f ptr)
	gdkContentFormatsUnionDeserializeGTypes func(f ptr) ptr
	gdkContentFormatsContainGType           func(f, gtype ptr) bool
	gdkContentFormatsBuilderNew             func() ptr
	gdkContentFormatsBuilderAddGType        func(b, gtype ptr)
	gdkContentFormatsBuilderAddMimeType     func(b ptr, mime *byte)
	gdkContentFormatsBuilderFreeToFormats   func(b ptr) ptr
	gdkFileListGetType                      func() ptr
	gdkFileListGetFiles                     func(list ptr) ptr
	gdkDropReadAsync                        func(drop ptr, mimes **byte, prio int32, cancellable, cb, data ptr)
	gdkDropReadFinish                       func(drop, res ptr, mime *ptr, gerr *ptr) ptr
	gdkDropReadValueAsync                   func(drop, gtype ptr, prio int32, cancellable, cb, data ptr)
	gdkDropReadValueFinish                  func(drop, res ptr, gerr *ptr) ptr
	gValueGetBoxed                          func(v ptr) ptr
	gSListFree                              func(list ptr)
	gdkClipboardReadAsync                   func(cb ptr, mimes **byte, prio int32, cancellable, cb2, data ptr)
	gdkClipboardReadFinish                  func(cb, res ptr, mime *ptr, gerr *ptr) ptr
	gMemoryOutputStreamNewResizable         func() ptr
	gMemoryOutputStreamStealBytes           func(s ptr) ptr
	gOutputStreamSpliceAsync                func(out, in ptr, flags, prio int32, cancellable, cb, data ptr)
	gOutputStreamSpliceFinish               func(out, res ptr, gerr *ptr) int64

	gdkContentProviderGetType   func() ptr
	gObjectWeakRef              func(obj, notify, data ptr)
	gTaskNew                    func(source, cancellable, cb, data ptr) ptr
	gTaskReturnBoolean          func(task ptr, v bool)
	gTaskReturnError            func(task, gerr ptr)
	gTaskPropagateBoolean       func(task, gerr ptr) bool
	gIOErrorQuark               func() uint32
	gOutputStreamWriteAllAsync  func(stream ptr, buf unsafe.Pointer, n uintptr, prio int32, cancellable, cb, data ptr)
	gOutputStreamWriteAllFinish func(stream, res ptr, written *uintptr, gerr *ptr) bool

	// providerType is MyGoContentProvider, GdkContentProvider's subclass
	// whose instances are lazyContents.
	providerType ptr
	lazyContents = map[ptr]*lazyContent{}

	cbContentClassInit, cbContentFormats, cbContentWrite ptr
	cbContentWriteFinish, cbContentGone                  ptr
)

// Offsets in GdkContentProviderClass of the functions MyGoContentProvider
// overrides: ref_formats, write_mime_type_async and write_mime_type_finish.
const (
	contentClassRefFormats  = 160
	contentClassWriteAsync  = 176
	contentClassWriteFinish = 184
	gIOErrorFailed          = 0
)

// A lazyContent is data a MyGoContentProvider offers: each MIME type is
// read from the data when a reader asks for it, as GTK 3's selections
// were, and released is called once GDK drops the provider.
type lazyContent struct {
	data     transfer.Data
	extra    map[string][]byte // bytes of MIME types besides the data's
	mimes    []string
	released func()
}

// initContentCallbacks makes MyGoContentProvider's functions, which the
// clipboard and drags share.
func initContentCallbacks() {
	cbReleaseInput = purego.NewCallback(func(ptr) int32 {
		runHeldInput()
		return 0 // G_SOURCE_REMOVE
	})
	cbContentClassInit = purego.NewCallback(func(class, data ptr) {
		*at[ptr](class, contentClassRefFormats) = cbContentFormats
		*at[ptr](class, contentClassWriteAsync) = cbContentWrite
		*at[ptr](class, contentClassWriteFinish) = cbContentWriteFinish
	})
	cbContentFormats = purego.NewCallback(func(provider ptr) ptr {
		var mimes []string
		if c := lazyContents[provider]; c != nil {
			mimes = c.mimes
		}
		return newContentFormats(mimes)
	})
	cbContentWrite = purego.NewCallback(func(provider, mime, stream, prio, cancellable, callback, data ptr) {
		task := gTaskNew(provider, cancellable, callback, data)
		var b []byte
		err := errors.New("mygo: the content is gone")
		if c := lazyContents[provider]; c != nil {
			b, err = c.read(goStr(mime))
		}
		if err != nil {
			gTaskReturnError(task, gErrorNewLiteral(gIOErrorQuark(), gIOErrorFailed, cs(err.Error())))
			gObjectUnref(task)
			return
		}
		if len(b) == 0 {
			gTaskReturnBoolean(task, true)
			gObjectUnref(task)
			return
		}
		bytes := bytesOf(b)
		var n uintptr
		p := gBytesGetData(bytes, &n)
		id := pending.add(func(source, res ptr) {
			var gerr ptr
			if gOutputStreamWriteAllFinish(source, res, nil, &gerr) {
				gTaskReturnBoolean(task, true)
			} else {
				gTaskReturnError(task, gerr)
			}
			gObjectUnref(task)
			gBytesUnref(bytes)
		})
		gOutputStreamWriteAllAsync(stream, p, n, int32(prio), cancellable, cbAsyncReady, id)
	})
	cbContentWriteFinish = purego.NewCallback(func(provider, result, gerr ptr) bool {
		return gTaskPropagateBoolean(result, gerr)
	})
	cbContentGone = purego.NewCallback(func(data, provider ptr) {
		if c := lazyContents[provider]; c != nil {
			delete(lazyContents, provider)
			c.data = transfer.Data{}
			c.release()
		}
	})
}

// newLazyContent returns a GdkContentProvider of data and extra bytes by
// MIME type, which reads data's formats only as readers ask for them, and
// calls released once GDK drops it.
func newLazyContent(data transfer.Data, extra map[string][]byte, released func()) (*lazyContent, ptr) {
	loadContent()
	c := &lazyContent{data: data, extra: extra, mimes: mimeTypes(data.Formats()), released: released}
	keys := make([]string, 0, len(extra))
	for mime := range extra {
		keys = append(keys, mime)
	}
	sort.Strings(keys)
	for _, mime := range keys {
		if !slices.Contains(c.mimes, mime) {
			c.mimes = append(c.mimes, mime)
		}
	}
	provider := gObjectNewWithProperties(providerType, 0, 0, 0)
	lazyContents[provider] = c
	gObjectWeakRef(provider, cbContentGone, 0)
	return c, provider
}

// read returns the bytes of a MIME type: files go as a URI list.
func (c *lazyContent) read(mime string) ([]byte, error) {
	if b, ok := c.extra[mime]; ok {
		return b, nil
	}
	f := mimeFormat(mime)
	b, err := c.data.Read(f)
	if errors.Is(err, transfer.ErrFormat) && f == transfer.URIList {
		if b, err = c.data.Read(transfer.FileList); err == nil {
			b = fileListURIs(b)
		}
	}
	return b, err
}

// release calls released once.
func (c *lazyContent) release() {
	if fn := c.released; fn != nil {
		c.released = nil
		fn()
	}
}

func loadContent() {
	contentOnce.Do(func() {
		t, o := libGTK, libGIO
		mustBind(t, &gdkContentFormatsGetMimeTypes, "gdk_content_formats_get_mime_types")
		mustBind(t, &gdkContentFormatsNew, "gdk_content_formats_new")
		mustBind(t, &gdkContentFormatsRef, "gdk_content_formats_ref")
		mustBind(t, &gdkContentFormatsUnref, "gdk_content_formats_unref")
		mustBind(t, &gdkContentFormatsUnionDeserializeGTypes, "gdk_content_formats_union_deserialize_gtypes")
		mustBind(t, &gdkContentFormatsContainGType, "gdk_content_formats_contain_gtype")
		mustBind(t, &gdkContentFormatsBuilderNew, "gdk_content_formats_builder_new")
		mustBind(t, &gdkContentFormatsBuilderAddGType, "gdk_content_formats_builder_add_gtype")
		mustBind(t, &gdkContentFormatsBuilderAddMimeType, "gdk_content_formats_builder_add_mime_type")
		mustBind(t, &gdkContentFormatsBuilderFreeToFormats, "gdk_content_formats_builder_free_to_formats")
		if bind(t, &gdkFileListGetType, "gdk_file_list_get_type") {
			bind(t, &gdkFileListGetFiles, "gdk_file_list_get_files")
		}
		mustBind(t, &gdkDropReadAsync, "gdk_drop_read_async")
		mustBind(t, &gdkDropReadFinish, "gdk_drop_read_finish")
		mustBind(t, &gdkDropReadValueAsync, "gdk_drop_read_value_async")
		mustBind(t, &gdkDropReadValueFinish, "gdk_drop_read_value_finish")
		mustBind(libGObject, &gValueGetBoxed, "g_value_get_boxed")
		mustBind(libGLib, &gSListFree, "g_slist_free")
		mustBind(o, &gFileGetPath, "g_file_get_path")
		mustBind(t, &gdkClipboardReadAsync, "gdk_clipboard_read_async")
		mustBind(t, &gdkClipboardReadFinish, "gdk_clipboard_read_finish")
		mustBind(o, &gMemoryOutputStreamNewResizable, "g_memory_output_stream_new_resizable")
		mustBind(o, &gMemoryOutputStreamStealBytes, "g_memory_output_stream_steal_as_bytes")
		mustBind(o, &gOutputStreamSpliceAsync, "g_output_stream_splice_async")
		mustBind(o, &gOutputStreamSpliceFinish, "g_output_stream_splice_finish")
		mustBind(o, &gCancellableNew, "g_cancellable_new")
		mustBind(o, &gCancellableCancel, "g_cancellable_cancel")
		mustBind(o, &gTaskNew, "g_task_new")
		mustBind(o, &gTaskReturnBoolean, "g_task_return_boolean")
		mustBind(o, &gTaskReturnError, "g_task_return_error")
		mustBind(o, &gTaskPropagateBoolean, "g_task_propagate_boolean")
		mustBind(o, &gIOErrorQuark, "g_io_error_quark")
		mustBind(o, &gOutputStreamWriteAllAsync, "g_output_stream_write_all_async")
		mustBind(o, &gOutputStreamWriteAllFinish, "g_output_stream_write_all_finish")
		mustBind(libGObject, &gObjectWeakRef, "g_object_weak_ref")
		mustBind(libGObject, &gTypeRegisterStaticSimple, "g_type_register_static_simple")
		mustBind(libGObject, &gTypeQuery, "g_type_query")
		mustBind(libGObject, &gObjectNewWithProperties, "g_object_new_with_properties")
		mustBind(t, &gdkContentProviderGetType, "gdk_content_provider_get_type")
		var q gTypeQueryInfo
		gTypeQuery(gdkContentProviderGetType(), &q)
		providerType = gTypeRegisterStaticSimple(gdkContentProviderGetType(), cs("MyGoContentProvider"), q.classSize, cbContentClassInit, q.instSize, 0, 0)
	})
}

// mimeTypes returns the MIME types formats are offered as: text as UTF-8
// text, and files as a URI list.
func mimeTypes(formats []transfer.Format) []string {
	var names []string
	add := func(name string) {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	for _, f := range formats {
		switch f {
		case transfer.Text:
			add("text/plain;charset=utf-8")
			add("text/plain")
		case transfer.FileList:
			add(string(transfer.URIList))
		default:
			add(string(f))
		}
	}
	return names
}

// mimeFormat returns the format of data of a MIME type.
func mimeFormat(mime string) transfer.Format {
	if mime == "text/plain;charset=utf-8" {
		return transfer.Text
	}
	return transfer.Format(mime)
}

// contentFormats returns the MIME types of a GdkContentFormats.
func contentFormats(f ptr) []string {
	if f == 0 {
		return nil
	}
	var n uintptr
	p := gdkContentFormatsGetMimeTypes(f, &n)
	out := make([]string, 0, n)
	for i := range n {
		if s := goStr(field[ptr](p, i*8)); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// newContentFormats returns a GdkContentFormats of MIME types.
func newContentFormats(mimes []string) ptr {
	strs := make([]*byte, len(mimes)+1)
	for i, m := range mimes {
		strs[i] = cs(m)
	}
	return gdkContentFormatsNew(&strs[0], uint32(len(mimes)))
}

const (
	portalFileTransferMIME = "application/vnd.portal.filetransfer"
	portalFilesMIME        = "application/vnd.portal.files"
	gnomeCopiedFilesMIME   = "x-special/gnome-copied-files"
)

// newDropContentFormats returns a GdkContentFormats for a drop target,
// including GdkFileList and portal file-transfer MIME types when files or
// URI lists are requested (as GNOME Files/Nautilus and Flatpak apps send on
// Wayland).
func newDropContentFormats(formats []transfer.Format) ptr {
	b := gdkContentFormatsBuilderNew()
	mimes := mimeTypes(formats)
	for _, m := range mimes {
		gdkContentFormatsBuilderAddMimeType(b, cs(m))
	}
	if slices.Contains(formats, transfer.FileList) || slices.Contains(formats, transfer.URIList) {
		if gdkFileListGetType != nil {
			gdkContentFormatsBuilderAddGType(b, gdkFileListGetType())
		}
		for _, extra := range []string{portalFileTransferMIME, portalFilesMIME, gnomeCopiedFilesMIME} {
			if !slices.Contains(mimes, extra) {
				gdkContentFormatsBuilderAddMimeType(b, cs(extra))
			}
		}
	}
	return gdkContentFormatsBuilderFreeToFormats(b)
}

// formatsHaveFileList reports whether f can deserialize a GdkFileList (from
// an in-process GdkFileList, application/vnd.portal.filetransfer,
// application/vnd.portal.files, or text/uri-list).
func formatsHaveFileList(f ptr) bool {
	if f == 0 || gdkFileListGetType == nil || gdkFileListGetFiles == nil {
		return false
	}
	u := gdkContentFormatsUnionDeserializeGTypes(gdkContentFormatsRef(f))
	ok := gdkContentFormatsContainGType(u, gdkFileListGetType())
	gdkContentFormatsUnref(u)
	return ok
}

// readDropFileList reads a GdkFileList value asynchronously from drop via
// GTK's built-in deserializers (covering portal file transfers, GdkFileList,
// and text/uri-list), returning local file paths and file URIs.
func readDropFileList(drop ptr, done func(paths, uris []string, ok bool)) {
	loadContent()
	if gdkFileListGetType == nil || gdkFileListGetFiles == nil {
		done(nil, nil, false)
		return
	}
	gObjectRef(drop)
	id := pending.add(func(source, res ptr) {
		defer gObjectUnref(drop)
		var gerr ptr
		val := gdkDropReadValueFinish(drop, res, &gerr)
		if val == 0 {
			gErrorFree(gerr)
			done(nil, nil, false)
			return
		}
		list := gValueGetBoxed(val)
		if list == 0 {
			done(nil, nil, false)
			return
		}
		files := gdkFileListGetFiles(list)
		if files == 0 {
			done(nil, nil, false)
			return
		}
		defer gSListFree(files)
		var paths, uris []string
		for node := files; node != 0; node = field[ptr](node, 8) {
			f := field[ptr](node, 0)
			if f == 0 {
				continue
			}
			p := takeStr(gFileGetPath(f))
			u := takeStr(gFileGetURI(f))
			if p != "" {
				paths = append(paths, p)
				if u == "" {
					u = fileURI(p)
				}
			}
			if u != "" {
				uris = append(uris, u)
			}
		}
		done(paths, uris, len(paths) > 0 || len(uris) > 0)
	})
	gdkDropReadValueAsync(drop, gdkFileListGetType(), 0, 0, cbAsyncReady, id)
}

// offered returns the formats of data offered as MIME types, and the MIME
// type to read each from, preferring a format's own type over its
// aliases: a URI list is a list of files too, and any image a PNG, which
// GDK converts.
func offered(mimes []string) ([]transfer.Format, map[transfer.Format]string) {
	var formats []transfer.Format
	from := map[transfer.Format]string{}
	add := func(f transfer.Format, mime string) {
		if !slices.Contains(formats, f) {
			formats = append(formats, f)
		}
		if from[f] == "" || mime == string(f) {
			from[f] = mime
		}
	}
	for _, mime := range mimes {
		if strings.ContainsAny(mime, "\x00\r\n") {
			continue
		}
		f := mimeFormat(mime)
		if f == platform.DragSessionFormat {
			continue
		}
		if f == transfer.Text && mime != "text/plain;charset=utf-8" && from[transfer.Text] == "text/plain;charset=utf-8" {
			continue
		}
		add(f, mime)
		if f == transfer.URIList {
			if !slices.Contains(formats, transfer.FileList) {
				formats = append(formats, transfer.FileList)
			}
			// Prefer standard text/uri-list over portal/desktop-specific aliases
			// when falling back to raw MIME reads.
			from[transfer.FileList] = mime
		}
		if mime == portalFileTransferMIME || mime == portalFilesMIME || mime == gnomeCopiedFilesMIME {
			if from[transfer.FileList] == "" {
				add(transfer.FileList, mime)
			} else if !slices.Contains(formats, transfer.FileList) {
				formats = append(formats, transfer.FileList)
			}
			if from[transfer.URIList] == "" {
				add(transfer.URIList, mime)
			} else if !slices.Contains(formats, transfer.URIList) {
				formats = append(formats, transfer.URIList)
			}
		}
		if strings.HasPrefix(mime, "image/") && f != transfer.PNG && from[transfer.PNG] == "" {
			add(transfer.PNG, mime)
		}
	}
	return formats, from
}

// fileListURIs returns a file list as a URI list, which carries files.
func fileListURIs(b []byte) []byte {
	lines := strings.FieldsFunc(string(b), func(r rune) bool { return r == '\n' || r == '\r' })
	for i, l := range lines {
		if !strings.Contains(l, ":") {
			lines[i] = fileURI(l)
		}
	}
	return []byte(strings.Join(lines, "\r\n"))
}

// readStreamAsync reads a GInputStream whole, which it closes, and calls done
// on the main thread with its bytes, nil when it failed.
func readStreamAsync(stream, cancellable ptr, done func([]byte)) {
	out := gMemoryOutputStreamNewResizable()
	const closeBoth = 1 | 2 // G_OUTPUT_STREAM_SPLICE_CLOSE_SOURCE, _TARGET
	id := pending.add(func(source, res ptr) {
		defer gObjectUnref(out)
		defer gObjectUnref(stream)
		var gerr ptr
		if gOutputStreamSpliceFinish(out, res, &gerr) < 0 {
			gErrorFree(gerr)
			done(nil)
			return
		}
		b := gMemoryOutputStreamStealBytes(out)
		defer gBytesUnref(b)
		var n uintptr
		p := gBytesGetData(b, &n)
		if n == 0 {
			done([]byte{})
			return
		}
		done(append([]byte(nil), unsafe.Slice((*byte)(p), n)...))
	})
	gOutputStreamSpliceAsync(out, stream, closeBoth, 0, cancellable, cbAsyncReady, id)
}

// readDrop reads the data of a GdkDrop of a MIME type, and calls done with
// it, nil when it could not.
func readDrop(drop ptr, mime string, done func([]byte)) {
	loadContent()
	mimes := []*byte{cs(mime), nil}
	gObjectRef(drop)
	id := pending.add(func(source, res ptr) {
		defer gObjectUnref(drop)
		var gerr ptr
		stream := gdkDropReadFinish(drop, res, nil, &gerr)
		if stream == 0 {
			gErrorFree(gerr)
			done(nil)
			return
		}
		readStreamAsync(stream, 0, done)
	})
	gdkDropReadAsync(drop, &mimes[0], 0, 0, cbAsyncReady, id)
}

// readClipboard reads the clipboard's data of a MIME type, as readDrop,
// which cancellable cancels, when not 0.
func readClipboard(board ptr, mime string, cancellable ptr, done func([]byte)) {
	loadContent()
	mimes := []*byte{cs(mime), nil}
	id := pending.add(func(source, res ptr) {
		var gerr ptr
		stream := gdkClipboardReadFinish(board, res, nil, &gerr)
		if stream == 0 {
			gErrorFree(gerr)
			done(nil)
			return
		}
		readStreamAsync(stream, cancellable, done)
	})
	gdkClipboardReadAsync(board, &mimes[0], 0, cancellable, cbAsyncReady, id)
}

// uriListPaths returns the paths of the local files of a URI list.
func uriListPaths(data []byte) []string {
	var paths []string
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if p := takeStr(gFilenameFromURI(line, 0, 0)); p != "" {
			paths = append(paths, p)
		}
	}
	return paths
}

// await runs the main loop until start's operation calls the function it
// is given, for the synchronous calls of the clipboard. Quit ends the wait
// as it does a dialog's (runModal): it cancels the operation through the
// cancellable start is given, and waits no longer, for an operation that
// cancels late, or not at all, would keep Run from returning.
//
// The input of native UI that comes while it waits is held (holdInput),
// for the read is the work of an event the content handles, as a paste
// is Ctrl+V's: a key typed after Ctrl+V comes after the text pasted.
func await(start func(cancellable ptr, done func())) {
	cancellable := gCancellableNew()
	defer gObjectUnref(cancellable)
	finished, quit := false, false
	var held func() bool
	if testReadHeld != nil {
		held, testReadHeld = testReadHeld(), nil
	}
	awaiting++
	defer func() {
		awaiting--
		releaseInput()
	}()
	start(cancellable, func() { finished = true })
	theBackend.runModal(func() bool { return finished && (held == nil || held()) || quit }, func() {
		quit = true
		gCancellableCancel(cancellable)
	})
}

var (
	// awaiting counts the synchronous reads of the clipboard under way
	// (await).
	awaiting int
	// heldInput is the input of native UI held while a read was under
	// way, in the order it came.
	heldInput []func()
	// inputReleasing is set while heldInput runs.
	inputReleasing bool
	// inputReleaseQueued is set while cbReleaseInput is queued.
	inputReleaseQueued bool
	cbReleaseInput     ptr

	// testReadHeld, set by TestHoldClipboardRead, is called as the next
	// read begins, and keeps it waiting until what it returns reports
	// true once its data came.
	testReadHeld func() func() bool
)

// inputHeld reports whether the input of native UI is held now
// (holdInput): while a synchronous read of the clipboard runs the main
// loop (await), and after it, until what was held ran.
func inputHeld() bool {
	return awaiting > 0 || len(heldInput) > 0 && !inputReleasing
}

// holdInput holds fn, the handling of an input event of native UI, while
// inputHeld. The event came after the one whose handling reads, and is
// handled after it: browsers apply a paste before the keys typed after it,
// as they read the clipboard without running their loops. What was held
// runs in order once the main loop is back, before the events after it.
func holdInput(fn func()) { heldInput = append(heldInput, fn) }

// releaseInput queues the input held to run when the main loop is back,
// once no read is under way, before the events after it
// (G_PRIORITY_HIGH).
func releaseInput() {
	if awaiting > 0 || len(heldInput) == 0 || inputReleaseQueued {
		return
	}
	inputReleaseQueued = true
	gIdleAddFull(-100, cbReleaseInput, 0, 0)
}

// runHeldInput runs the input held, as cbReleaseInput.
func runHeldInput() {
	inputReleaseQueued = false
	if awaiting > 0 || inputReleasing {
		// The read's end queues it again; the loop running it takes
		// what came since.
		return
	}
	inputReleasing = true
	defer func() { inputReleasing = false }()
	// What a held event's handling holds in turn, by reading again,
	// comes after the rest, and runs here too.
	for len(heldInput) > 0 {
		fn := heldInput[0]
		heldInput[0] = nil
		heldInput = heldInput[1:]
		fn()
	}
	heldInput = nil
}
