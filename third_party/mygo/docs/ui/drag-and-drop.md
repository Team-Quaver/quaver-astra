# Drag and drop

<!-- preview drag-and-drop 230 -->

`Element.Drag(value)` makes an element the source of a value dragged
within the window: once the pointer pressing it moves a few DIPs, a
translucent copy of the element follows the pointer, and the press is no
click. `Element.OnDrop[T]` makes an element accept values of type `T`, and
`Element.OnDragOver[T]` notifies it as a matching value enters and leaves:

```go
var (
	zoneStyle = s.Of(s.Grow(1), s.Padding(12), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	zoneHot   = s.Of(zoneStyle, s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
)

ui.For(todo, func(t *Task) int { return t.ID }, func(t *Task) {
	dragging := ui.NewSignal(false)
	ui.Row().
		Style(s.Dynamic(func() s.Attr {
			if dragging.Get() {
				return s.Opacity(0.5)
			}
			return s.Attr{}
		})).
		Drag(t).
		OnDragging(dragging.Set).
		Children(func() { ui.Text(t.Name) })
})

over := ui.NewSignal(false)
ui.Column().
	Style(s.Dynamic(func() s.Attr {
		if over.Get() {
			return zoneHot
		}
		return zoneStyle
	})).
	OnDragOver(func(_ *Task, in bool) { over.Set(in) }).
	OnDrop(func(t *Task, _ ui.Point) { t.Done.Set(true) }).
	Children(func() { ui.Text("Drop completed tasks here") })
```

- **Dynamic sources.** `Element.DragFrom(func() any)` computes the dragged
  value when the drag starts (returning `nil` drags nothing).
- **Targets.** The innermost enabled element under the pointer that
  accepts the value's type receives the drop. An element can accept
  several types by calling `OnDrop` once for each.
- **Controls inside.** A press on a control that only takes clicks (such
  as a button) inside a draggable element drags that element once the
  pointer moves, without clicking the button. Controls that handle pointer
  moves themselves (such as text inputs and sliders) keep their own drags.
- **Where it is.** `Element.OnDragMove[T](func(v T, at ui.Point))` tells
  where, in the window, a value the element takes is as it comes over the
  element and as it moves, for a target that takes values at a place of
  its own: a timeline shows where a clip would go between others, and its
  `OnDrop` puts it there.

  ```go
  ui.Box().Ref(&timeline).
  	OnDragMove(func(_ *Clip, at ui.Point) {
  		x, _, _ := timeline.WindowToLocal(at.X, at.Y)
  		insertAt.Set(slotAt(x))
  	}).
  	OnDragOver(func(_ *Clip, in bool) {
  		if !in {
  			insertAt.Set(-1)
  		}
  	}).
  	OnDrop(func(c *Clip, _ ui.Point) { insert(c, insertAt.Peek()) })
  ```
- **Start distance.** A drag starts once the pointer moves 4 DIPs, as
  Windows' system drag threshold (`SM_CXDRAG`) and AppKit.
  `Element.DragStartDistance(dips)` sets another for a source, so that a
  click moving a little on a row that is both clicked and dragged stays a
  click (GTK drags after 8 DIPs, Qt after 10).
- **The copy's look.** The copy following the pointer paints at 0.75
  opacity. `Element.DragLook(attrs...)` styles the copy alone, the
  attributes merged over the element's own; one with an `s.Opacity` paints
  at that opacity instead. Attributes that change its size or layout, or
  that its children inherit, change nothing:

  ```go
  row.DragLook(s.Opacity(1), s.Background(s.Palette.Surface), s.Radius(6),
  	s.Shadow(s.BoxShadow{Y: 4, Blur: 12, Color: s.RGBA(0, 0, 0, 0.25)}))
  ```
- **Canceling.** Escape cancels a drag in progress.
- **Missed drops.** `Element.OnDragMissed(func(at ui.Point))` runs when a
  `Drag` value is released over no accepting target, with the release
  position in window coordinates (outside the window when released past
  its edges, for example to tear a tab out into a new window). A drag
  canceled with Escape is not missed.

Files dragged from other apps are handled with
[`OnFileDrop` and `OnFileDragOver`](input.md#dropped-files).

## Reordering a list

`ListElement.Reorder` lets the user drag a [list](list.md)'s rows to
another place: the rows chosen when the row dragged is one of them,
else that row. A line shows where they would go, a badge counts several
rows, and the list scrolls while the pointer is near its top or bottom.
`move` gets the rows' indexes, in order, and the index of the row they
go before; `ui.MoveItems` moves the items so:

```go
ui.List(tasks, Task.Key, taskRow).
	SelectMany(chosen).
	MoveAnimation(ui.Snappy).
	Reorder(func(rows []int, to int) {
		tasks.Set(ui.MoveItems(tasks.Peek(), rows, to))
	})
```

A row's element (`ListRow.Element`) takes `DragStartDistance` and
`DragLook` as any source does:

```go
func taskRow(t Task, r ui.ListRow) {
	ui.Text(t.Name)
	r.Element().DragStartDistance(6).
		DragLook(s.Opacity(1), s.Background(s.Palette.Surface), s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.2)}))
}
```

## Moving an element with the pointer

To move an element itself, not a value it stands for, as a sheet pulled
up or a card thrown aside, use [`Element.Draggable`](motion.md#gestures).

## Between windows and applications

`Element.DragData` starts a system drag with explicit representations from
package `transfer`. Files, text, URLs, HTML, PNG and custom serialized
formats can leave the app or arrive from another app. `Element.OnDataDrop`
and `Element.OnDataDragOver` declare the formats and operations an element
accepts:

```go
data := transfer.TextData("Hello from MyGo")
ui.Text("Drag me").Style(s.Padding(12)).DragData(data)

over := ui.NewSignal(false)
options := transfer.DropOptions{Formats: []transfer.Format{transfer.Text}}
ui.Box().
	Style(s.Dynamic(func() s.Attr {
		if over.Get() {
			return zoneHot
		}
		return zoneStyle
	})).
	OnDataDragOver(func(_ transfer.Offer, in bool) { over.Set(in) }).
	OnDataDrop(options, func(drop transfer.Drop) {
		if text, err := drop.Data.Read(transfer.Text); err == nil {
			message.Set(string(text))
		}
	})
```

The innermost matching enabled target receives the drop. At least one
advertised format must match, and source and target must share an
operation. Hovering advertises formats without reading bytes. Accepted
representations are copied on drop; the resulting `transfer.Data` is safe
to keep and read from a goroutine after the native session ends.

Files dragged from other apps also offer their paths before the drop, in
the `Files` of the offer `OnDataDragOver` hears, so a drop zone can show
what it will do with them by their names or extensions, without reading
them. macOS and Windows give the paths of files on disk; `Files` is nil
on Linux, in browsers, for files promised but not written yet, and for
drags from this app, whose data stays unread until it drops:

```go
ui.Box().
	OnDataDragOver(func(offer transfer.Offer, in bool) {
		images := in && len(offer.Files) > 0 && allImages(offer.Files)
		hint.Set(images)
	}).
	OnDataDrop(transfer.DropOptions{Formats: []transfer.Format{transfer.FileList}}, importFiles)
```

### Representations and lazy providers

An item can offer alternative representations of the same content. Custom
formats use MIME names and explicit encodings, such as JSON:

```go
const taskFormat transfer.Format = "application/vnd.example.task+json"

row.Drag(task).DragDataFrom(func() transfer.Data {
	frozen := *task // snapshot the value all representations describe
	return transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.Text, []byte(frozen.Title)),
		transfer.Lazy(taskFormat, func() ([]byte, error) {
			return json.Marshal(frozen)
		}),
	))
})
```

`Bytes` copies its input. `Lazy` advertises a format and caches its result
or error once per drag session when requested by a receiver. Providers run
on the main thread and must return promptly; prepare expensive data on a
goroutine before offering it, and never block waiting on work that needs
the main thread. External applications may request data before release.

Use `DragDataFrom(func() transfer.Data, options...)` to snapshot changing
state when the gesture begins. Use `transfer.URLData(url)` and
`transfer.FileData(absolutePaths...)` for URLs and file lists. File paths
are escaped as file URLs; `Data.Files()` returns local paths and
`Data.URLs()` returns URI-list entries. `FileData` transfers existing
paths; it does not create promised files or stream file contents.

`Drag(value)` alone stays within its window. Combining `Drag(value)` with
`DragData` or `DragDataFrom` also offers the Go value to `OnDrop[T]` and
`OnDragOver[T]` targets in other windows of the same process (with copy
semantics by default). A temporary random session token identifies the value;
native representations hold no Go pointer, and the token stops resolving when
the source ends. Other processes use the serialized representations.

### Copy, move, completion and cancellation

Sources and destinations default to copy. To allow moves, pass
`Operations: transfer.Copy | transfer.Move` on both ends. To allow different
operations inside this application than to other applications—for example
copying files dragged to Finder or a browser while moving them within a file
tree—set `DragOptions.LocalOperations` (zero falls back to `Operations`). On
macOS, AppKit negotiates `LocalOperations` within the app and `Operations`
outside it; on Windows and Linux, the OS drag source exposes only `Operations`
so external apps never move source files, while in-process targets still
negotiate `LocalOperations` and `Done` receives the chosen local operation
(the OS cursor on Windows and Linux reflects `Operations`).

To choose the operation a typed `OnDrop[T]` target accepts—or refuse invalid
targets dynamically during hover without falling through to ancestor targets,
`OnDataDrop`, or `OnFileDrop`—add `Element.OnDropOperation[T]`. `Context.Modifiers()`
stays updated while native drags hover and drop over the window.

The modifier key wins when both ends allow it; otherwise copy is preferred,
then move. An incompatible offer is rejected. Option requests copy on macOS
and Ctrl elsewhere; Cmd requests move on macOS and Shift elsewhere.

```go
row.DragData(data, transfer.DragOptions{
	Operations: transfer.Copy | transfer.Move,
	Done: func(result transfer.Result) {
		if result.Err != nil {
			report(result.Err)
		} else if result.Operation == transfer.Move {
			removeOriginal(task.ID)
		}
	},
})
```

`Done` runs once on the main thread, including cancellation, native
startup failure, source removal and window close. Escape cancels through
the system drag tracker. `Window.CancelDataDrag()` cancels a source owned
by that window from any goroutine. `Window.StartDataDrag` starts a
transfer directly from an active native pointer gesture; elements normally
use `DragData` so the movement threshold applies.

For downloads or generated files, call
[`mygo.StartFileDrag`](../data-transfer.md#promised-files-in-finder-and-explorer)
after the movement threshold. Finder and Explorer request the promised file
contents after the drop. Keep download resources available until
`FileDragOptions.OnRelease` runs.

`Result.Operation` is the destination's final effect. `Canceled` means no
drop occurred; `Escaped` distinguishes a drag the user canceled (Escape,
`CancelDataDrag`, or closing the window) from one released over no target,
and `Point` is where the drag ended in the screen coordinates of
`Screen.CursorScreenPoint`. MyGo never deletes files; remove application
records only after a successful move, and account for file managers that
move a file themselves.

The default preview is a snapshot of the source element, bounded to 512
DIPs. Set `DragOptions.Preview` to an `image.Image` and `Hotspot` to its
pointer offset for a custom preview (up to 4096 pixels per dimension); the
image is copied at drag start with one pixel per DIP.

### Native format mapping

| Platform | Native transfer | Representations |
|---|---|---|
| macOS | AppKit dragging sessions and pasteboard item providers | Text/HTML/PNG/file URLs use system UTIs. MIME names map through `UTType`, with a reversible identifier fallback. Item boundaries are preserved. |
| Linux | GTK 4 drag sources and `GtkDropTargetAsync`, with `GdkContentProvider`s | MIME types, `text/plain;charset=utf-8` for text, `text/uri-list` for URLs and files. Accepted formats are read after drop. |
| Windows | OLE `IDataObject` / `IDropSource` / `IDropTarget` | Unicode text, `CF_HDROP`, URL, `CF_HTML`, PNG and registered custom names; delayed rendering and Shell drag images. Streams preserve exact binary lengths; `HGLOBAL` sources may include padding. |
| Browsers | Files dropped on the canvas, read as they drop (see [browsers](browsers.md)) | Files only, at paths of the backend's that `os` reads. Other drags, and drags out of the window, have no transfer. |

GTK and OLE have a single selection/data object: multiple text items are
joined by newlines, URI/file lists by CRLF, and other formats use the
first item offering them. Transfers between windows in the same MyGo
process preserve all items through the core's local registry. Incoming
GTK/OLE representations are limited to 64 MiB each; virtual-file promises
are not supported.

See [`examples/drag-drop`](../../examples/drag-drop) for two windows
exchanging notes, files, text and URLs, including a lazy JSON
representation and move completion, and [Clipboard and drag
data](../data-transfer.md) for clipboard negotiation and provider
lifetimes.

## Collections

Lists, tables and grid views reorder their rows by dragging with
`Reorder` ([list](list.md#moving-rows), [table](table.md), [grid
view](grid-view.md#reordering)), and lists and tables drag rows out to
targets elsewhere with `DragRows`, named by `DragLabel` (see [dragging
rows out](list.md#dragging-rows-out)).

A value dragged within the window (with `DragFrom`, or rows dragged out)
near an edge of a container that scrolls (a `ScrollView`, a list, a grid
view, a table sideways) scrolls it, faster the nearer the pointer is, a
step a frame while the pointer stays, so that a target out of view can be
reached. Files and data dragged in from other apps scroll them the same
way.
