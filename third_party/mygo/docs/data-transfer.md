# Clipboard and drag data

Package `transfer` describes serialized content shared by the system clipboard
and native [drag and drop](ui/drag-and-drop.md). A `Data` value contains ordered
items. Each item offers alternative formats for the **same** content; separate
items describe separate values. Custom formats use MIME names and explicit
encodings. Native data never contains a Go pointer or a process-local Go value.

```go
const noteFormat transfer.Format = "application/vnd.example.note+json"
frozen := *note
data := transfer.New(transfer.NewItem(
    transfer.Bytes(transfer.Text, []byte(frozen.Title)),
    transfer.Bytes(transfer.HTML, []byte("<b>"+html.EscapeString(frozen.Title)+"</b>")),
    transfer.Lazy(noteFormat, func() ([]byte, error) {
        return json.Marshal(frozen)
    }),
))

err := mygo.Clipboard.Write(data, mygo.ClipboardOptions{
    OnRelease: func() { /* release resources captured by these providers */ },
})
row.DragData(data) // the same model, with an independent provider cache
```

`ClipboardOptions.Concealed` marks a write as confidential, such as a
password, for the clipboard managers that read the platform's mark; what they
do with it, such as leaving it out of their histories or showing it as a
password, is theirs. macOS gets nspasteboard.org's
`org.nspasteboard.ConcealedType` on every item and a write for the current
host only, which keeps the content off Universal Clipboard; Windows gets
`ExcludeClipboardContentFromMonitorProcessing`, which keeps it out of the
clipboard history and off the user's other devices; Linux offers KDE's
`x-kde-passwordManagerHint` target, `secret`, which Klipper, CopyQ and GPaste
read. Browsers have no such mark. `Flush` keeps the marks. The content stays
on the clipboard until the app replaces or clears it: clearing a password
after a while is the app's own policy.

`Bytes` copies its input. `Data.Items` and format lists return independent
slices, and reads return independent bytes. Empty bytes are valid. `Text`,
`HTML`, `PNG`, `URIList`, and `FileList` name the common representations.
`TextData`, `URLData`, and `FileData` construct common offers. Files are absolute
paths encoded as escaped file URLs; `Data.Files` accepts local paths only,
ignoring remote authorities and non-file URLs. Files are neither read nor
deleted. Use one item per path (`FileData` does this automatically).

## Promised files in Finder and Explorer

To drag a download or a generated file from a native UI window, call
`mygo.StartFileDrag` once the pointer crosses the drag threshold with the
primary button down.

```go
func dragDownload(win *mygo.Window, name string, size int64) (context.CancelFunc, error) {
    ctx, cancel := context.WithCancel(context.Background())
    err := mygo.StartFileDrag(ctx, win, []transfer.FilePromise{
        {Name: name, Size: size, Write: download},
    }, mygo.FileDragOptions{OnRelease: cancel})
    if err != nil {
        cancel()
        return nil, err
    }
    return cancel, nil
}
```

Finder on macOS and Explorer on Windows can copy one or more regular
files. On other platforms, check
`errors.Is(err, errors.ErrUnsupported)` to offer a download button.

Hovering and canceling before a drop leave the writers idle. Each
`Write` runs on a goroutine when the destination asks for the file.
Different files can be requested concurrently. Use the two callbacks in
`mygo.FileDragOptions` to manage the gesture and the download separately.

- Set `Done` to update the UI when the gesture ends. A successful
  drop can precede the first request for data. Report download errors from
  `Write`, including errors that occur after `Done`. Explorer reads the
  files during the drop. On Windows `Done` usually follows the downloads,
  no other drag can start before it, and the folder window can wait for them.
- Use `OnRelease` to free resources shared by the batch. It runs once on
  the main thread after `Done`, when no more writes can start and every
  `Write` has returned. The destination can skip files or request the same
  file again. Release tells you when the source is finished, even if the
  destination never saved a file.

An immediate error skips both callbacks. The example calls `cancel` on
that path and in `OnRelease`. Keep the returned function with the job to
cancel the whole batch early, even after a drop. `win.CancelDataDrag()`
only cancels an active gesture and its writes.

Give `download` the signature `func(context.Context, io.Writer) error`.
Pass its context to the network request. For a blocking read, arrange
to interrupt it on cancellation, for example by closing a connection
dedicated to the download. On normal quit MyGo cancels the writes and
waits for partial file cleanup. A writer still blocked at shutdown can
prevent `OnRelease` from running before exit.

On macOS, MyGo stages the download on the destination volume. On volumes
without hard links, including exFAT, the final copy can temporarily require
space for a second copy. If that copy fails or is canceled, a partial file
may remain. MyGo never deletes the destination by name because another
file may have taken its place.

## Clipboard discovery and reading

`Clipboard.Formats` returns portable names without requesting representations.
`transfer.PreferredFormat` and `Offer.Preferred` negotiate in receiver preference order.
The older `AvailableFormats` retains its platform conventions: native UTIs on
macOS, GTK targets on Linux, and canonical names on Windows (now including
custom formats and file lists).

Request only formats the receiver can use:

```go
formats := mygo.Clipboard.Formats()
if format, ok := transfer.PreferredFormat(formats, noteFormat, transfer.HTML, transfer.Text); ok {
    bytes, err := mygo.Clipboard.ReadFormat(format)
    // Decode the explicitly agreed encoding; handle err.
}

// Read accepted alternatives together; other providers are not requested.
data, err := mygo.Clipboard.Read(noteFormat, transfer.HTML, transfer.Text)
if err == nil {
    if format, ok := data.Preferred(noteFormat, transfer.HTML, transfer.Text); ok {
        bytes, err := data.Read(format)
        // Use the receiver's preferred representation.
    }
}
```

`Read()` without arguments copies all advertised representations. An empty
clipboard returns empty data. An explicit request with no matching format
returns `transfer.ErrFormat`. `ReadFormat` coalesces items as `Data.Read` does:
text joins with newlines, URI/file lists with CRLF, and other formats use the
first matching item. Use `Data.Items()` to read individual items.

Reads return materialized data with no native providers. It remains usable
from any goroutine after the owner changes, a window closes, or the source
application exits, and can be offered in a later drag. Native operations run
on the main thread. Reads that observe ownership changing return
`mygo.ErrClipboardChanged`; Windows holds the clipboard lock during a foreign
read. Clipboard access from a clipboard provider returns
`mygo.ErrClipboardReentrant`, preventing recursive reads and replacement.

Existing `ReadText`, `WriteText`, `ReadHTML`, `WriteHTML`, `ReadImage`,
`WriteImage`, and `Clear` keep their signatures. `WriteHTML` offers HTML and a
text fallback on all platforms, fixing Linux's previous text-only behavior.
`WriteImage` validates PNG before replacing existing data; native image readers
still accept TIFF, GTK image targets, and Windows DIBs. `WriteFiles` and
`ReadFiles` exchange native file lists. Empty `Write`/`WriteFiles` clears the
clipboard. A failed write does not install its release hook.

## Observing changes

`Clipboard.OnChanged` observes changes made by this app or another app, and
returns the function that stops it, as the other `On…` listeners do. It does
not read clipboard contents or invoke their providers. Read only the formats
your app needs in the callback:

```go
off := mygo.Clipboard.OnChanged(func() {
    // Called on the main thread. The contents can change again before Read.
    data, err := mygo.Clipboard.Read(transfer.Text)
    if err == nil {
        text, _ := data.Read(transfer.Text)
        // Use text; avoid retaining sensitive clipboard contents by default.
        _ = text
    }
})
win.OnClosed(off) // when this window no longer needs the observation
```

Registration does not report the initial contents. Multiple notifications
may be coalesced, so this is a prompt to read the current clipboard, not a
complete history or a snapshot of a particular copy. Reading or delayed
rendering can itself produce a native notification; do not unconditionally
write the clipboard from every callback. Callbacks may read or write it,
and are deferred until native clipboard operations and earlier callbacks
return. Keep them short, like other main-thread event handlers.

Listeners share one native watch, which starts once the app is ready: a
listener may be added before `App.Run`. `off` is goroutine-safe and
idempotent, and may be called from the callback; a listener removed while a
change is delivered may still hear that one. Removing the last listener
stops the watch, and so does quitting. Observing touches nothing the
clipboard holds, so a clipboard provider may add and remove listeners.

Windows uses `AddClipboardFormatListener`; Linux uses GTK's `owner-change`
signal, subject to the desktop exposing changes (in particular on Wayland).
macOS has no public pasteboard-change notification, so it checks only
`changeCount` every 250 ms while subscribed, with a tolerance of 25 ms that
lets the system fire the timer with its other wakeups. Changes overwritten
between checks cannot be recovered. Browsers do not expose system clipboard
observation: there the callback is never called.

## Lazy providers and ownership

Each write and each drag takes a new `Data.Snapshot`. A lazy provider runs at
most once for that snapshot when requested; success, errors, and recovered
panics (`transfer.ErrProviderPanic`) are cached. Discovery and preference
negotiation request no bytes. Native receivers, including clipboard managers,
may request bytes immediately after publication. `Read` requests only its
selected formats. A provider error rejects that read; other representations
remain available.

Providers execute on the main thread and must return promptly. Prepare costly
content beforehand on a goroutine, and freeze the value shared by alternative
representations. Never wait for another main-thread action, read the same
provider recursively, or access the clipboard from a clipboard provider.
Standalone `Data.Read` executes its provider on the calling goroutine.

Clipboard ownership belongs to the **application**, independent of any source
window. Closing a window leaves its copied content and providers available.
Keep provider resources alive until `ClipboardOptions.OnRelease`, which runs
once on the main thread after the native callback and any enclosing clipboard
operation unwind (including a storage operation running a nested event loop). Replacement,
`Clear`, successful `Flush`, and app shutdown release providers. macOS may also
finish them after fulfilling all promises. The hook can write a new clipboard
while the app runs; clipboard calls after app shutdown return the stopped-loop
error or the convenience method's empty result. It must not depend on a window
still existing. Drag sources instead have their session's `Done` callback.

`Clipboard.Flush` resolves every owned representation before handing it to
native storage. Provider failures leave ownership intact and are returned;
handle them before quitting if persistence is essential. App quitting flushes
automatically on a best-effort basis and then releases remaining provider
resources. Flushing while another app owns the clipboard leaves its content
alone. On Linux a clipboard manager is required for persistence after exit.
Without one, `Flush` returns `mygo.ErrClipboardPersistence`, releases lazy
resources, and keeps serving eager bytes while the app runs.

## Native interoperability

| Platform | Clipboard implementation | Item boundaries and formats |
|---|---|---|
| macOS | NSPasteboard items and application-owned data providers; eager items on flush | Item boundaries survive native reads and persistence. Text/HTML/PNG/file URLs use system UTIs; custom MIME names share drag/drop's UTType mapping. Full URI/file lists have serialized types alongside single-URL fallbacks. UTF-16 text and TIFF images are converted when reading. |
| Linux | GtkClipboard selection targets, shared drag format mapping, get/clear callbacks, owner-change tracking; GTK clipboard-manager storage | Within the owning MyGo process all items survive. Native selections coalesce text and URI/file lists; custom formats use the first matching item. HTML is offered as `text/html`. Persistence depends on the desktop clipboard manager. |
| Windows | The same delayed-rendering IDataObject used for drags, with OleSetClipboard/OleFlushClipboard; locked Win32 reads | Within the owning process all items survive before flush. Native reads coalesce text/URI/file lists and use the first custom item. Unicode text, CF_HTML, PNG/DIB, CF_HDROP, URL, and registered MIME formats interoperate with system apps. Optional private length hints preserve MyGo's empty/binary payloads after HGLOBAL persistence; the actual native formats remain unwrapped bytes. |

Foreign clipboard representations are limited to 64 MiB each. Foreign Windows HGLOBAL
custom data without a byte-length convention may contain allocator padding;
use an encoding with its own length when interoperating with such sources.
File promises are available for drags only. Go values used by `Drag(value)`
are process-local. Clipboard writes reject their temporary registry token
and clipboard discovery omits it.

The [clipboard example](../examples/clipboard) copies and drags a note as text,
HTML and lazy JSON, shows provider invocation/release counts, pastes file lists
and flushes clipboard data.
