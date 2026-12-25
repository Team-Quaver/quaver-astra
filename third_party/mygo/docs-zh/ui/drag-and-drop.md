# 拖放

<!-- preview drag-and-drop 230 -->

`Element.Drag(value)` 让元素成为在窗口内拖动的值的来源：按住它的指针移动几个 DIP 后，元素的半透明副本会跟随指针，这次按下也不再算作单击。`Element.OnDrop[T]` 让元素接受 `T` 类型的值，`Element.OnDragOver[T]` 在匹配的值进入和离开时通知它：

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

- **动态来源。** `Element.DragFrom(func() any)` 在拖动开始时计算被拖动的值（返回 `nil` 则不拖动任何东西）。
- **目标。** 指针下接受该值类型的最内层已启用元素接收放下的值。元素可以多次调用 `OnDrop`，每次一种类型，以接受多种类型。
- **内部的控件。** 在可拖动元素内部只接收单击的控件（例如按钮）上按下，指针移动后会拖动该元素，而不会单击按钮。自行处理指针移动的控件（例如文本输入和滑块）保留自己的拖动。
- **取消。** Escape 取消正在进行的拖动。
- **落空的放下。** `Drag` 的值在没有接受它的目标上松开时，`Element.OnDragMissed(func(at ui.Point))` 运行，参数是松开位置的窗口坐标（在窗口边缘之外松开时位于窗口之外，例如把标签页拖出成为新窗口）。用 Escape 取消的拖动不算落空。

从其他应用拖入的文件用 [`OnFileDrop` 和 `OnFileDragOver`](input.md#拖入的文件) 处理。

## 重新排序列表

`ListElement.Reorder` 让用户把[列表](list.md)的行拖到别处：被拖动的行属于已选中的行时，拖动所有选中的行，否则只拖动这一行。一条线显示它们将放到哪里，拖动多行时有一个徽标显示行数；指针靠近列表顶部或底部时，列表会滚动。`move` 得到这些行的索引（按顺序）以及它们将插到其前面的那一行的索引；`ui.MoveItems` 按此移动条目：

```go
ui.List(tasks, Task.Key, taskRow).
	SelectMany(chosen).
	MoveAnimation(ui.Snappy).
	Reorder(func(rows []int, to int) {
		tasks.Set(ui.MoveItems(tasks.Peek(), rows, to))
	})
```

## 用指针移动元素

要移动元素本身，而不是它所代表的值，例如向上拉起的表单或甩到一边的卡片，用 [`Element.Draggable`](motion.md#手势)。

## 在窗口和应用之间

`Element.DragData` 用 `transfer` 包中的显式表示启动系统拖动。文件、文本、URL、HTML、PNG 和自定义序列化格式都可以离开应用，或从另一个应用到来。`Element.OnDataDrop` 和 `Element.OnDataDragOver` 声明元素接受的格式和操作：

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

最内层匹配且已启用的目标接收放下的数据。至少有一种声明的格式必须匹配，源和目标也必须共有一种操作。悬停时只声明格式，不读取字节。接受的表示在放下时复制；得到的 `transfer.Data` 可以安全保留，并在原生会话结束后从 goroutine 读取。

从其他应用拖来的文件在放下之前也会提供它们的路径，即 `OnDataDragOver` 收到的 offer 中的 `Files`，因此放置区域可以根据文件名或扩展名显示将如何处理它们，而无需读取文件。macOS 和 Windows 提供磁盘上文件的路径；在 Linux 上、在浏览器中、对于尚未写出的承诺文件，以及对于来自本应用的拖拽（其数据在放下前不会被读取），`Files` 为 nil：

```go
ui.Box().
	OnDataDragOver(func(offer transfer.Offer, in bool) {
		images := in && len(offer.Files) > 0 && allImages(offer.Files)
		hint.Set(images)
	}).
	OnDataDrop(transfer.DropOptions{Formats: []transfer.Format{transfer.FileList}}, importFiles)
```

### 表示和惰性提供者

一个条目可以为同一内容提供多种替代表示。自定义格式使用 MIME 名称和显式编码，例如 JSON：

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

`Bytes` 复制它的输入。`Lazy` 声明一种格式，在接收方请求时生成数据，并在每次拖动会话中缓存一次结果或错误。提供者在主线程上运行，必须迅速返回；开销大的数据应先在 goroutine 上准备好再提供，绝不能阻塞等待需要主线程的工作。外部应用可能在松开之前就请求数据。

用 `DragDataFrom(func() transfer.Data, options...)` 在手势开始时对变化中的状态做快照。用 `transfer.URLData(url)` 和 `transfer.FileData(absolutePaths...)` 表示 URL 和文件列表。文件路径会转义为文件 URL；`Data.Files()` 返回本地路径，`Data.URLs()` 返回 URI 列表的条目。`FileData` 传输已存在的路径；它不会创建承诺的文件，也不会流式传输文件内容。

`Drag(value)` 单独使用时留在它的窗口内。把 `Drag(value)` 与 `DragData` 或 `DragDataFrom` 结合时，还会把 Go 值提供给同一进程其他窗口中的 `OnDrop[T]` 和 `OnDragOver[T]` 目标（默认按复制语义）。一个临时的随机会话令牌标识该值；原生表示中不含 Go 指针，源结束后令牌便不再解析。其他进程使用序列化的表示。

### 复制、移动、完成和取消

源和目标默认使用复制。要允许移动，两端都传入 `Operations: transfer.Copy | transfer.Move`。如果需要在应用内和应用外允许不同的操作（例如把文件拖到 Finder 或浏览器时只复制，而在文件树内部允许移动和复制），可以设置 `DragOptions.LocalOperations`（零值时沿用 `Operations`）。在 macOS 上，AppKit 会在应用内协商 `LocalOperations`、在应用外协商 `Operations`；在 Windows 和 Linux 上，系统拖动源只对外暴露 `Operations` 以避免外部应用移走源文件，而同进程目标仍按 `LocalOperations` 协商并在 `Done` 中返回实际选中的本地操作（Windows 和 Linux 上的系统光标遵循 `Operations`）。

如果要为带类型的 `OnDrop[T]` 目标自定义接受的操作，或在悬停时动态拒收无效目标（拒收后不会穿透到祖先目标、`OnDataDrop` 或 `OnFileDrop`），可以使用 `Element.OnDropOperation[T]`。原生拖动在窗口上悬停和放下期间，`Context.Modifiers()` 会保持同步更新。

两端都允许时，修饰键指定的操作优先；否则优先复制，其次移动。不兼容的提供会被拒绝。在 macOS 上 Option 请求复制，其他平台上是 Ctrl；在 macOS 上 Cmd 请求移动，其他平台上是 Shift。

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

`Done` 在主线程上运行一次，取消、原生启动失败、源被移除和窗口关闭时也是如此。Escape 通过系统的拖动跟踪器取消拖动。`Window.CancelDataDrag()` 可以从任意 goroutine 取消该窗口拥有的源。`Window.StartDataDrag` 直接从当前的原生指针手势开始传输；元素通常使用 `DragData`，以便应用移动阈值。

要拖出需要下载或生成的文件，可以在指针移动超过拖动阈值后调用
[`mygo.StartFileDrag`](../data-transfer.md#拖到-finder-或资源管理器)。
Finder 和资源管理器会在放下后请求文件内容。请在 `FileDragOptions.OnRelease` 中释放下载资源。

`Result.Operation` 是目标的最终效果。`Canceled` 表示没有发生放下；`Escaped` 区分用户取消的拖动（Escape、`CancelDataDrag` 或关闭窗口）与在没有目标处松开的拖动；`Point` 是拖动结束的位置，使用 `Screen.CursorScreenPoint` 的屏幕坐标。MyGo 从不删除文件；只有在移动成功后才移除应用的记录，并要考虑会自行移动文件的文件管理器。

默认预览是源元素的快照，最大为 512 DIP。要使用自定义预览（每个维度最多 4096 像素），把 `DragOptions.Preview` 设为一个 `image.Image`，把 `Hotspot` 设为它的指针偏移；图像在拖动开始时复制，一个像素对应一个 DIP。

### 原生格式映射

| 平台 | 原生传输 | 表示 |
|---|---|---|
| macOS | AppKit 拖动会话和粘贴板条目提供者 | 文本、HTML、PNG 和文件 URL 使用系统的 UTI。MIME 名称通过 `UTType` 映射，并带有可逆的标识符回退。条目边界会保留。 |
| Linux | GTK 4 拖动源和 `GtkDropTargetAsync`，配合 `GdkContentProvider` | MIME 类型，文本用 `text/plain;charset=utf-8`，URL 和文件用 `text/uri-list`。被接受的格式在放下后读取。 |
| Windows | OLE `IDataObject` / `IDropSource` / `IDropTarget` | Unicode 文本、`CF_HDROP`、URL、`CF_HTML`、PNG 和注册的自定义名称；延迟渲染和 Shell 拖动图像。流保留精确的二进制长度；`HGLOBAL` 源可能包含填充。 |
| 浏览器 | 画布上放下的文件，放下时读取（见[浏览器](browsers.md)） | 只有文件，位于后端提供的、可由 `os` 读取的路径。其他拖动，以及拖出窗口，都没有传输。 |

GTK 和 OLE 只有一个选择/数据对象：多个文本条目用换行连接，URI/文件列表用 CRLF 连接，其他格式使用第一个提供该格式的条目。同一 MyGo 进程中窗口之间的传输通过核心的本地注册表保留所有条目。传入的 GTK/OLE 表示每个限制为 64 MiB；不支持虚拟文件承诺。

见 [`examples/drag-drop`](../../examples/drag-drop)：两个窗口交换笔记、文件、文本和 URL，包括惰性的 JSON 表示和移动完成；剪贴板协商和提供者的生命周期见[剪贴板与拖放数据](../data-transfer.md)。

## 集合

列表、表格和网格视图用 `Reorder` 通过拖动重新排列行（[列表](list.md#移动行)、[表格](table.md)、[网格视图](grid-view.md#重新排序)），列表和表格用 `DragRows` 把行拖出到别处的目标，由 `DragLabel` 命名（见[把行拖出](list.md#把行拖出)）。

在窗口内拖动的值（用 `DragFrom` 拖动的，或拖出的行）靠近可滚动容器（`ScrollView`、列表、网格视图、横向滚动的表格）的边缘时，会滚动该容器，指针越近越快，指针停留时每帧滚动一步，这样就能到达视图之外的目标。从其他应用拖入的文件和数据也会这样滚动容器。
