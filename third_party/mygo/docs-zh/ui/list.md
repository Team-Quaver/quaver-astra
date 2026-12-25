# 列表

<!-- preview list 290 -->

`ui.List` 显示任意长度集合的行：它只构建视图中的行，以及两端之外的少数几行，因此数百万行的列表与一百行的列表开销相当。

```go
chosen := ui.NewSignal(0)

ui.List(files, func(f File) int { return f.ID }, func(f File, r ui.ListRow) {
	ui.Text(f.Name).Style(s.NoWrap(true), s.Grow(1))
	ui.Text(f.Size).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
}).Select(chosen).RowLabel(func(f File) string { return f.Name }).
	OnActivate(openFile).Label("Files")
```

`items` 是一个切片，或者是列表跟随的 `*ui.Signal[[]T]`、`*ui.Memo[[]T]` 或 `func() []T`。`key` 为每个条目返回唯一的可比较键，`row` 在一行显示期间只构建一次它的内容。条目变化时，键仍然存在的行会被保留；键对应的条目发生了变化的行会重新构建（与 [`ui.For`](views.md#会变化的结构) 一样）。条目中独立变化的字段，要放在各自的信号中。

每一行都会接收一个 `ui.ListRow`，其中有：

- `r.Index()`：条目当前的索引（读取它的绑定会在上方条目增减时跟随它）；
- `r.Selected()`：该行是否被选中（读取它的绑定只跟随这一行）；
- `r.Focused()`：列表拥有键盘焦点时，按键是否落在该行上，供自己绘制焦点环的行使用：即方向键从中移动的那一行，使用 `Select` 时是选中的行，使用 `SelectMany` 时可以是任意一行；不选择行的列表没有这样的行（读取它的绑定会跟随它）；
- `r.Element()`：该行的元素，用于附加 `ContextMenu` 等处理器或 `Label`。

## 尺寸和布局

列表会增长以填满父元素留下的空间（默认 `s.Grow(1)`），并垂直滚动。给它一个限制高度的父元素（或给它 `s.Height`），不要放在 `ScrollView` 中，那里它会展开到所有行，最多 4,096 行。

- `RowHeight(h)` 让每行的高度固定为 `h` DIP，跳过测量，是数百万行列表最省的选择。
- `EstimatedRowHeight(h)` 在测量到一些行之前，提示未测量的可变高度行的高度。
- `Overscan(n)` 设置视图两端之外保留构建的行数（默认为 `2`）。
- `MadeWhileShown(fn)` 让 `fn` 返回 true 的项的行只在列表外的滚动容器和裁剪区域显示它们、或离显示部分不到一屏时才构建：用于在整页滚动的页面中、和行一样高的列表里构建代价高的行，如与文本一样高的富文本编辑器中的块。不在视图中时，这样的行保持上次构建时的高度（或已构建的同类行的高度）。
- `RowStyle(attrs...)` 把属性合并到列表的默认行样式之上。在列表显示之前设置它；选中的行会在其上再合并选择样式。

没有条目时要显示空状态，用 `ui.Show` 切换：

```go
ui.Show(func() bool { return len(results.Get()) == 0 }, func() {
	ui.Text("No results").Style(s.TextColor(s.Palette.TextMuted), s.Padding(12))
}, func() {
	ui.List(results, func(r Result) int { return r.ID }, func(r Result, _ ui.ListRow) {
		ui.Text(r.Title)
	})
})
```

## 选择和键盘

列表是 Tab 的一站。

- `Select(sel)` 允许通过单击，或在具有焦点时按 Up、Down、Home 和 End（macOS 以外还有 Page Up 和 Page Down，在 macOS 上它们只滚动）选择一行。`sel` 是保存所选键的 `*ui.Signal[K]`；设置一个没有条目对应的键，则不选择任何行。
- `SelectMany(set)` 允许用户选择多行，按键存入 `*ui.Set[K]`（由 `ui.NewSet` 创建）。单击选择一行，Cmd 单击（Linux 和 Windows 上为 Ctrl 单击）切换一行，Shift 单击或 Shift 加方向键扩展选择，Cmd+A 选择全部。在 Linux 和 Windows 上，Ctrl 加方向键移动而不选择，Ctrl+Space 切换所在的行。同时设置了 `Select` 时，`sel` 保存锚点/前导键。`list.ExtendTo(i)` 像 Shift 单击第 `i` 行那样，选择从 Shift 扩展起点到该行的所有行，供应用自己的按键使用。
- `OnActivate(fn)` 在双击或对选中行按 Enter 时运行 `fn(item)`。
- `RowLabel(fn)` 为辅助技术命名条目，并在列表具有焦点时启用键入选择。行的名称随 `fn` 读取的信号更新；行函数用 `Label` 命名的行保留自己的名称，`fn` 仍用于键入选择。
- `DragSelect()` 配合 `SelectMany`，让在行上拖动来选择它们：从按下的行到指针下的行，再加上开始时按住 Cmd（Linux 和 Windows 上为 Ctrl）的情况下已选中的行。拖动停在列表顶部或底部附近，或越过它们时，列表会滚动。`list.DragSelecting()` 报告是否正在拖动选择，以便把跟随选择的工作推迟到拖动结束。
- 可以选择多行、而被右键单击的行不在已选中的行中时，右键单击打开该行的上下文菜单（`r.Element().ContextMenu`）会单独选中这一行，让菜单作用于选中的行；`MenuKeepsSelection()` 让选择保持原样。只能选择一行时（只有 `Select`），右键单击不选择任何行。
- `Toggles()` 配合 `SelectMany`，让单击一行时像 Cmd 单击那样把它加入或移出选择，无需按住任何键，适合带复选框的行。`ToggleAt(fn)` 只在 `fn(item, at)` 返回 true 时这样做，`at` 是单击在行框内的位置：例如行首的复选框，单击其右侧则只选中这一行。Shift 单击仍然扩展选择。
- 成为组的行（`r.Element().Group()`）在被按下时显示其单元格的 `s.GroupPressed` 样式，按下仍交给行，由它选择该行。

按 ID 选择并删除文件：

```go
files := ui.NewSignalFunc(initialFiles, nil)
chosen := ui.NewSet[int]()

ui.List(files, func(f File) int { return f.ID }, func(f File, _ ui.ListRow) {
	ui.Text(f.Name).Style(s.NoWrap(true))
}).SelectMany(chosen).RowLabel(func(f File) string { return f.Name }).Label("Files")

ui.Button(func() string { return fmt.Sprintf("Delete %d", chosen.Len()) }).
	Disabled(func() bool { return chosen.Len() == 0 }).
	OnClick(func() {
		files.Set(slices.DeleteFunc(slices.Clone(files.Peek()), func(f File) bool {
			return chosen.PeekHas(f.ID)
		}))
		chosen.Clear()
	})
```

列表具有键盘焦点时，选中的行以 `s.Palette.Accent` 和 `s.Palette.AccentText` 显示，否则以 `s.Palette.SurfacePressed` 显示。

## 滚动

`ui.List` 返回 `*ui.ListElement[T, K]`。把它保存在变量中，以便滚动或查看视图中有什么：

- `list.ScrollTo(i, align)` 滚动到第 `i` 行，将其置于 `s.Start`（顶部）、`s.Center`（中间）、`s.End`（底部），或 `0`（滚动最少、刚好完整显示它）。传入 `Animation`（如 `list.ScrollTo(i, align, ui.Smooth)`）时平滑滑动过去，途中即使有行增加或删除，也会落在原先第 `i` 行的条目上；滚轮或应用的即时滚动（不带动画的 `ScrollTo`、`ScrollBy`、`ScrollToEnd`、`Reveal`）会停止它。
- `list.Reveal(i, y, h)` 以最少的滚动显示第 `i` 行内的 `[y, y+h]` 区间（例如很高的行中的光标）。
- `list.ScrollBy(dy)` 滚动 `dy` DIP（正值向下），并报告列表是否移动了。
- `list.Visible()` 返回 `(first, last)`，即上一帧显示的行的半开区间 `[first, last)`。
- `list.ContentHeight()` 返回所有行连同其间距的高度，以上一次布局的结果为准（尚未显示的行为估计值），用于让列表与其行等高。
- `list.Keep(rows)` 创建并保留 `rows` 返回的索引所对应的行，无论它们是否在视口中，例如正在播放视频的行在列表滚走时保留其状态。每次布局都会询问它，因此要保存这些索引，而不是每次都搜索所有项。

条目变化时，列表让顶部的条目留在原处，这样上方增加或删除的行（例如加载较早的消息）不会移动视图中的行。`KeepOffset(v)` 在 `v`（布尔值，或返回布尔值的函数、信号或记忆值）为真时改为保持列表的偏移：适用于随变化重新排序的行，比如进程监视器中的行，或者最新条目在最前的列表，在它显示着顶部时让新条目出现在上方。行的状态、选择以及 Shift 选择的起点仍然跟随它们的条目。`Table` 和 `OutlineTable` 也有这个方法。

```go
atTop := ui.NewSignal(true) // 用户滚动时根据 list.Visible() 设置
ui.List(entries, func(e Entry) int { return e.ID }, entryRow).KeepOffset(atTop)
```

## 跟随末尾

`FollowEnd()` 让列表从末尾开始显示；列表显示着末尾时，有行到来或变高，末尾都保持在视图中，就像聊天或日志那样。滚离末尾会停止跟随，滚回末尾则再次跟随。`FollowAnimation(a)` 让列表在视图中有行到来或变高时按 `a`（`ui.Smooth`、弹簧或曲线）滑向末尾，而不是直接跳过去：正在进行的滑动在更多内容到来时从当前位置继续，用户滚动会停止它，上方加载的行（较早的消息）或视图上方变高的行，既不会移动视图中的行，也不会引发滑动。桌面要求减少动效时，直接显示末尾。

- `list.AtEnd()` 报告列表在上一帧是否显示了末尾；读取它的绑定会跟随它。
- `list.ScrollToEnd()` 滚动到行下一次摆放时的末尾，调用之后（在同一个处理器中）加入的行也包括在内；设置了 `FollowEnd` 的列表随之再次跟随。
- `list.HoldPlace()` 让列表在下一次布局中停在原处而不跟随末尾，比如最后一条消息中展开折叠内容时，让点击的那一行留在指针下；列表再次显示末尾后恢复跟随。

```go
var list *ui.ListElement[Message, int]
list = ui.List(messages, func(m Message) int { return m.ID }, messageRow).
	FollowEnd().FollowAnimation(ui.Smooth)

ui.Button("Jump to latest").Disabled(list.AtEnd).OnClick(list.ScrollToEnd)
```

## 分区标题

`Header(fn)` 指明哪些条目是分区的标题：位于列表顶部的分区标题会停留在那里，同时该分区的行从它下方滚过，直到下一个标题把它推走，就像聊天中的日期或联系人中的字母。给标题行设置背景，因为它们会绘制在下方的行之上。标题不能被选中：单击会穿过它们，按键会越过它们。

```go
ui.List(items, Item.Key, itemRow).
	Header(func(it Item) bool { return it.IsDay })
```

## 移动行

`MoveAnimation(a)` 让视图中的行在条目变化时滑到新位置，而不是直接跳过去：一行因上方的行出现、消失或移动而改变了位置时，会从原来显示的地方开始移动。滚动没有动画。

`Reorder(move)` 让用户把行拖到别处：被拖动的行属于已选中的行时，拖动所有选中的行，否则只拖动这一行。一条线显示它们将放到哪里，拖动多行时有一个徽标显示行数；指针靠近列表顶部或底部时，列表会滚动。`move` 得到这些行的索引（按顺序）以及它们将插到其前面的那一行的索引（放到末尾时为条目数）；`ui.MoveItems` 按此移动条目。设置了 `SelectMany` 时，在多个已选中行中的一行上按下，松开时才会单独选中它，这样拖动时它们仍保持选中：

```go
ui.List(tasks, Task.Key, taskRow).
	SelectMany(chosen).
	MoveAnimation(ui.Snappy).
	Reorder(func(rows []int, to int) {
		tasks.Set(ui.MoveItems(tasks.Peek(), rows, to))
	})
```

## 比列表更宽的行

`RowWidth(w)` 让行至少有 `w` DIP 宽（一个数，或返回数的信号或函数），正如表格的列所需要的：行比列表宽时，列表也会横向滚动（横向滚动滚轮，或按住 Shift）；不比列表宽时，行会扩展到列表的宽度。行上方的表头通过 `ScrollWith(el)` 跟随行一起滚动：给它设置 `s.Overflow(s.Clip)`，滚出去的部分就不会显示。`ScrollX()` 返回行横向滚动了多远。`ui.Table` 就是这样处理它的列的。

```go
head := ui.Row().Style(s.Overflow(s.Clip)).Children(titles)
ui.List(files, File.Key, fileRow).RowWidth(columnsWidth).ScrollWith(head)
```

## 加载更多

从数据库或网络分页加载长集合的列表，在 `EndReached(fn)` 中加载下一页：当用户的滚动（滚轮、触控板、滚动条、按键、拖动）让视图中的行距末尾不超过 `NearEnd(n)` 行时（默认值 0 表示只有最后一行），列表会调用它。在 UI 线程之外开始加载：加载到的行到达后就会显示。

```go
ui.List(chats, Chat.Key, chatRow).NearEnd(20).EndReached(func(last int) {
	if more.Peek() && !loading.Peek() {
		loading.Set(true)
		go loadPage(len(chats.Peek())) // sets chats with the page added
	}
})
```

视图中的行接近末尾时调用它一次，之后停留在那里时不再调用。行离开末尾，或者行数变化（例如加入了一页）之后，用户下一次滚动到末尾附近时会再次调用它：新的一页到达本身不会调用它，所以列表永远不会自己一页接一页地加载。`ScrollTo`、`ScrollBy`、`ScrollToEnd`、列表首次显示、改变尺寸以及行重新排序都不会调用它。第一页填不满的列表无法滚动，所以第一页要加载得比列表高。

## 选择颜色

`SelectionColor(c)` 用 `c` 而不是强调色填充选中的行，例如编辑器旁文件树中安静的灰色：无论有没有焦点，窗口是否显示为活动状态，都是如此。行中文本保持主题的 `Text` 颜色，除非 `SelectionTextColor(c)` 另行指定；单独使用时，`SelectionTextColor` 设置强调色上选中行的文本颜色。

```go
ui.List(files, File.Key, fileRow).Select(chosen).
	SelectionColor(s.Palette.SurfacePressed)
```

没有焦点时，选中的行显示为灰色，这样两个列表中按键移动的那个会更醒目。`KeepAccent()` 让它们保持强调色，适用于按键由另一个控件接收的列表，例如启动器搜索框下的结果。

`KeepFocus()` 更进一步：列表选择它的行，但从不获得焦点，例如组合框或命令面板输入框下的选项。按下一行会选中它，输入框仍可继续输入，按在行之间也一样；Tab 会跳过列表；列表和它的行对辅助技术都不可获得焦点。输入框用自己的按键通过列表的 `Select` 信号移动选择，并让辅助技术指向选中的行（`ActiveDescendant`）：

```go
ui.List(matches, Cmd.Key, cmdRow).Select(chosen).KeepFocus()
```

## 把行拖出

`DragRows(fn)` 让用户把行拖出列表，放到别处：被拖动的行属于已选中的行时，拖动所有选中的行，否则只拖动这一行；拖动的是 `fn` 返回的值，`OnDrop` 和 `OnDragOver` 像接收任何拖动的值一样接收它。列表本身不接收任何值，也不在行之间显示线，因此列表内部的目标（如文件列表中的文件夹）或它周围的目标，无论指针在哪里都会得到这个值。对不能拖动的行返回 nil。列表不能同时使用 `Reorder` 和 `DragRows`。

```go
ui.List(files, File.Key, func(f File, r ui.ListRow) {
	ui.Text(f.Name)
	if f.Dir {
		r.Element().OnDrop(func(paths []string, _ ui.Point) { move(paths, f) })
	}
}).SelectMany(chosen).DragRows(func(rows []int) any {
	return pathsOf(rows) // []string
})
```

行的副本跟随指针，并盖住指针下方的行。使用 `DragLabel(fn)` 时，改为在指针右下方显示一个说明拖动内容的标签，让将要放下的那一行仍然可读，就像文件夹树中那样。拖动多行时，标签的角上显示行数。对保留副本的行返回 ""。在窗口内拖动时显示标签；带着数据拖出窗口时显示系统的拖动图像。见[拖放](drag-and-drop.md)。

## 辅助功能

辅助技术看到一个由 `Label` 命名的列表（`RoleList`），其中的列表项（`RoleListItem`）由 `RowLabel` 或其文本命名，尽管只构建了可见的行，每一项仍会报告自己的位置和总数（`posInSet`、`setSize`）。设置了 `SelectMany` 时，列表报告可多选状态。

按列排列的行见[表格](table.md)；树见[树](tree.md)。
