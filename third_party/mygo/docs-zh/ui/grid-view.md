# 网格视图

<!-- preview grid-view 310 -->

`ui.GridView` 以网格展示条目，类似照片应用的图库或 Finder 的图标视图：在单元格不窄于指定宽度的前提下尽量多排几列，各列均分剩余宽度；行只在显示时构建，因此数百万项的网格和小网格一样快。

```go
chosen := ui.NewSignal(photos.Peek()[0].ID)

ui.GridView(photos, func(p Photo) int { return p.ID }, func(p Photo, r ui.ListRow) {
	ui.Image(p.Thumb).Fit(ui.Contain).Style(s.Grow(1), s.AlignSelf(s.Stretch))
	ui.Text(p.Name).Style(s.NoWrap(true), s.FontSize(12))
}).CellSize(140, 120).Select(chosen).ItemLabel(func(p Photo) string { return p.Name }).
	Label("Photos").Style(s.Grow(1), s.Gap(8))
```

`items` 是一个切片，也可以是返回切片的信号、记忆值（memo）或函数。`key` 为每个条目返回唯一的可比较键，`cell` 构建每个条目的内容，接收该条目和一个 `ui.ListRow`（`r.Index()`、`r.Selected()`、`r.Focused()`、`r.Element()`）。

## 尺寸和滚动

- `CellSize(minWidth, height)` 以 DIP 为单位设置单元格的最小宽度和固定行高（默认都是 `120`）。网格尺寸变化时重新计算列数，并让第一个可见条目保持在视图中。
- `Style` 设置单元格之间的 `s.Gap`、`s.Padding`、`s.Grow` 或固定的 `s.Height`。网格视图需要一个有界的父元素（不要放在 `ScrollView` 中，那里它会按行数展开，最多 4,096）。
- `ScrollTo(i, align)` 滚动到条目 `i`，将其置于 `s.Start`、`s.Center`、`s.End`，或 `0`（滚动最少、刚好完整显示它）。

## 选择和键盘

- `Select(sel)` 允许单击或方向键（四个方向）、Home 和 End（macOS 以外还有 Page Up 和 Page Down）选择一个条目，按键存入 `*ui.Signal[K]`。
- `SelectMany(set)` 允许用户在 `*ui.Set[K]`（由 `ui.NewSet` 创建）中选择多个条目：Cmd 单击（Linux 和 Windows 上为 Ctrl 单击）切换一个条目，Shift 单击和 Shift 加方向键扩展选择，Cmd+A 选择全部。
- `OnActivate(fn)` 在双击选中条目或对它按 Enter 时运行 `fn(item)`。
- `ItemLabel(fn)` 为辅助技术命名每个单元格，并在网格具有焦点时启用键入选择。

## 重新排序

`Reorder(move)` 让用户把条目拖到网格中的别处：被拖动的条目属于已选中的条目时，拖动所有选中的条目，否则只拖动这一个。`move` 得到这些条目的索引（按顺序）以及它们将插到其前面的条目的索引（放到末尾时为条目数）；`ui.MoveItems` 按此移动条目。拖动时，单元格的副本跟随指针，拖动多个时有一个徽标显示数量，单元格旁的一条线显示它们将放到哪里；指针靠近网格顶部或底部时，网格会滚动。设置了 `SelectMany` 时，在多个已选中条目中的一个上按下，松开时才会单独选中它，这样拖动时它们仍保持选中。

```go
ui.GridView(photos, Photo.Key, photoCell).SelectMany(chosen).
	Reorder(func(items []int, to int) {
		photos.Set(ui.MoveItems(photos.Peek(), items, to))
	})
```

从右到左时，条目从右侧开始填充各行，Left 键移到下一个条目。

## 辅助功能

辅助技术看到一个列表（`RoleList`），其中的条目（`RoleListItem`）各由 `ItemLabel`（或其文本）命名，并报告它在全部条目中的位置，无论是否已构建。
