# 表格

<!-- preview table 310 -->

`ui.Table` 把[列表](list.md)的虚拟化行放进列中，列上方是由 `ui.TableColumn` 组成的表头。只创建视口中的行；用户通过表头调整列宽、移动列，单击表头按该列排序。

```go
cols := []ui.TableColumn{
	{Title: "Name", Sortable: true, MinWidth: 140},
	{Title: "Kind", Width: 140, Sortable: true},
	{Title: "Size", Width: 90, Align: s.End, Sortable: true},
}

order := ui.NewSignal(ui.SortOrder{Column: "Name"})
chosen := ui.NewSignal(0)
sorted := ui.NewMemoFunc(func() []File {
	return sortFiles(files.Get(), order.Get())
}, nil)

ui.Table(sorted, func(f File) int { return f.ID }, cols, func(f File, col int) {
	switch col {
	case 0:
		ui.Text(f.Name).Style(s.NoWrap(true))
	case 1:
		ui.Text(f.Kind).Style(s.NoWrap(true))
	case 2:
		ui.Text(f.Size)
	}
}).Sort(order).Select(chosen).RowLabel(func(f File) string { return f.Name }).
	OnActivate(openFile).Label("Files")
```

`items` 是一个切片，或返回切片的信号、memo 或函数。`key` 为每个条目返回一个唯一的可比较键，`cell(item, col)` 构建该行第 `col` 列的内容。

## 列

每个 `ui.TableColumn` 设置：

- `Title`：表头文字；
- `ID`：写入 `ui.SortOrder.Column` 的标识（为空时取 `Title`）；
- `Width`：以 DIP 为单位的固定宽度，或为 `0`，与其他宽度为零的列分享剩余宽度（每列至少 `60` DIP，或其 `MinWidth`）；
- `MinWidth`、`MaxWidth`：用户调整列宽时的最小和最大宽度（`MaxWidth` 为 0 表示不限；调整过的列至少保持 `16` DIP 宽）；
- `Align`：单元格和表头的对齐方式：`s.Start`（默认值）、`s.Center` 或 `s.End`；
- `Sortable`：允许单击表头按该列排序；
- `Fixed`：让列保持在原位、保持原有宽度；
- `Frozen`：其他列横向滚动时，把它固定在开头（见下文）；
- `RowHeader`：行标题列，如电子表格的行号（见下文）。

## 排列列

用户像在 Finder 中一样排列列：

- **调整列宽。** 拖动列表头的末端边缘（右边缘，从右到左时为左边缘）在 `MinWidth` 和 `MaxWidth` 之间调整列宽，在那里双击则让列宽适应其单元格。它之前分享剩余宽度的列保持各自的宽度，使边缘跟随指针。
- **移动。** 拖动表头可以在其他列之间移动该列；越过相邻列的中线后，就取代它的位置。被拖动的表头绘制在它经过的表头之上。
- **横向滚动。** 列比表格宽时可以横向滚动（横向滚动滚轮，或按住 Shift），表头随之滚动。
- **固定列。** `Fixed` 列保持在原位，保持原有宽度。
- **冻结列。** 其他列横向滚动时，`Frozen` 列停留在表格开头（从右到左时在右侧）。它不是 `Fixed`：用户仍可以移动它、调整它的宽度。只有从第一列开始连续的冻结列才会被固定，每列都需要 `Width`（或用户给它的宽度），被固定的列遵循列的顺序。给它们留出空间：滚动的列只能在它们留下的空间中显示。

`Columns(layout)` 把列的顺序和宽度按列的 `ID`（默认为标题）保存在一个 `*ui.Signal[ui.TableLayout]` 中：从保存的设置中设置它以恢复布局，它变化时保存它。每次手势只变化一次：用户松开表头或边缘且顺序或某个宽度有变化时，或双击让某列适应内容时。它没有提到的列保持原有位置和宽度。

```go
saved := ui.NewSignalFunc(prefs.Columns, ui.TableLayout.Equal)
ui.Effect(func() { prefs.SaveColumns(saved.Get()) })
ui.Table(files, File.Key, cols, fileCell).Columns(saved)
```

`VirtualColumns()` 让每行只构建视图中的列以及两侧各半个表格宽度的列，就像表格只构建视图中的行一样；其他列是与其等宽的空块，因此滚动时如同所有列都在。它需要每一列都有 `Width`，否则表格会构建所有列。表头总是完整构建，视图外的列不会调用单元格构建函数。

## 排序

把一个 `*ui.Signal[ui.SortOrder]` 传给 `Sort(order)`。单击 `Sortable` 列的表头，会把 `order` 设为该列的 `ID` 并升序排列（`Descending: false`）；再次单击则翻转 `Descending`。表头显示一个向上或向下的箭头，并把排序状态报告给辅助技术。可排序的表头也能用 Tab 到达，按 Enter 或 Space 按它排序。

表格按给定的顺序渲染条目：如上所示，在读取 `order` 的 `ui.NewMemoFunc` 中派生排序后的切片。由于行带有键，顺序变化时选择会跟随条目。

要按多列排序，把一个 `*ui.Signal[[]ui.SortOrder]` 传给 `SortBy(by)`，第一列在前。单击会只按该列排序，或把它反转；按住 Cmd 单击（Finder 的方式）或按住 Shift 单击（网页表格的方式）会把该列以升序添加到其他列之后，再次操作则反转它，第三次则移除它。多列排序时，表头为箭头编号。同时设置了 `Sort` 时，它保存其中的第一列。

```go
by := ui.NewSignalFunc([]ui.SortOrder{{Column: "Kind"}, {Column: "Name"}}, nil)
sorted := ui.NewMemoFunc(func() []File {
	out := slices.Clone(files.Get())
	slices.SortStableFunc(out, func(a, b File) int {
		for _, o := range by.Get() {
			if d := compareBy(a, b, o.Column); d != 0 {
				if o.Descending {
					return -d
				}
				return d
			}
		}
		return 0
	})
	return out
}, nil)

ui.Table(sorted, File.Key, cols, fileCell).SortBy(by)
```

对于你自己构建的表格，`Element.Sort(dir)` 告诉辅助技术某个列表头所在的列如何为行排序：`ui.SortAscending`、`ui.SortDescending`、`ui.SortOther` 或 `ui.SortNone`。

## 表头单元格

`HeaderCell(fn)` 用 `fn(cell, col)` 在每列表头的标题和排序箭头之后添加内容：一个筛选按钮或一个徽标。它也可以给单元格设置自己的工具提示。

```go
ui.Table(files, File.Key, cols, fileCell).HeaderCell(func(cell ui.Element, col int) {
	cell.Tooltip(columnTypes[col])
})
```

## 菜单

`HeaderMenu(fill)` 为表头提供上下文菜单，打开时由 `fill(m, col)` 填充；`CellMenu(fill)` 为单元格提供上下文菜单，由 `fill(m, item, col)` 填充。在可选择多行的表格中（`SelectMany`），右键单击未选中的行会单独选中它，让菜单作用于选中的行，与 Finder 一样；`MenuKeepsSelection()` 让选中的行保持不变。只选择一行时（`Select`），右键单击不选择任何行。

```go
ui.Table(files, File.Key, cols, fileCell).SelectMany(chosen).
	HeaderMenu(func(m *ui.Menu, col int) {
		m.Item("Hide " + cols[col].Title).OnClick(func() { hide(col) })
	}).
	CellMenu(func(m *ui.Menu, f File, col int) {
		m.Item("Move to Trash").OnClick(func() { trash(chosen.PeekKeys()) })
	})
```

## 行、选择和滚动

行默认与表头一样高：主题 `Spacing` 的 8 个单位，默认的 4 下为 `32` DIP，紧凑的 3 让两者都为 `24`。`RowHeight(h)` 设置另一个固定高度，每个单元格的内容居中，适合日志这样更紧凑的表格；设为 `0` 时按每行最高的单元格测量，至少与表头一样高。

选中和悬停的行从一边到另一边都是直角，与 Finder 的列表视图相同；`RoundRows()` 让它们的角变圆，适合侧边栏或卡片中的表格。`Header(fn)` 像列表一样指定哪些条目是分区标题：它们的行横跨所有列，按第 0 列构建，顶部分区的标题停留在那里，而该分区的行从它下方滚过。

- `Select(sel)` 按键选择一行（`*ui.Signal[K]`）。
- `SelectMany(set)` 按键选择多行（`*ui.Set[K]`）。
- `OnActivate(fn)` 在双击或按 Enter 时运行 `fn(item)`。
- `RowLabel(fn)` 为行命名，用于键入查找和辅助技术。
- `DragSelect()`、`Reorder(move)`、`DragRows(fn)` 和 `DragLabel(fn)` 像[列表](list.md)一样拖动选择、移动和拖出行。
- `table.Rows` 是底层的 `*ui.ListElement[T, K]`，用于 `ScrollTo`、`ScrollBy` 和 `Visible`。

## 选择单元格

设置了 `SelectMany` 时，`CellSelect(cells)` 让表格像电子表格一样选择一块单元格：选中的行，乘以 `*ui.Signal[ui.ColumnRange]` 中按显示顺序从 `Anchor` 到 `Cursor` 的列（`All` 表示所有列）。只有一块：不会选择分开的几个单元格区域。

- **单击。** 单击单元格选中它的行和列；Shift 单击把行和列扩展到它；Cmd 单击（Linux 和 Windows 上为 Ctrl 单击）添加或移除它的行，保持列不变。
- **拖动** 经过单元格时选中所经过的单元格，靠近表格顶部和底部时滚动表格，靠近可滚动的列的两侧时横向滚动表格。
- **按键。** Left 和 Right 移动 `Cursor`，配合 Shift 则扩展列；移动行的按键不配合 Shift 时只保留一列；Cmd+A 选中所有行和所有列。从右到左时，Left 移到屏幕左侧的列。
- **右键单击。** 在块外的单元格上，打开上下文菜单前先选中该单元格；在块内则保持不变。
- **行标题。** `RowHeader` 列选择整行：单击或拖动它的单元格会选中整行的所有列，单击它的表头会选中所有行。它不排序。

块中的单元格像选中的行一样显示：表格有焦点时为强调色和强调色上的文本颜色，否则为灰色；表格有焦点时，`Cursor` 所在的单元格有边框。持有焦点的单元格（如其中的编辑器）保持原样显示。`CellSelected(key, col)` 判断某个单元格是否被选中，供绑定为其内容设置样式；`SelectedColumns()` 按显示顺序返回块中各列的 ID，`SelectColumns(from, to)` 选中所有行和一个范围的列，供应用自己的命令使用。

`CellsStyle(st)` 用自己的颜色而不是强调色绘制块：`Cell` 填充块中的单元格，`CellText` 设置它们的文本颜色，`Row` 填充选中行的其余部分，`Stripe` 填充每隔一行。零值颜色不绘制。

```go
cols := []ui.TableColumn{
	{Title: "#", RowHeader: true, Width: 48, Fixed: true, Frozen: true},
	{Title: "Name", Width: 200}, {Title: "Size", Width: 90},
}
rows, cells := ui.NewSet[int](), ui.NewSignal(ui.ColumnRange{})
ui.Table(sheet, Line.Key, cols, lineCell).SelectMany(rows).CellSelect(cells).
	CellsStyle(ui.CellsStyle{
		Cell:     s.Palette.Accent,
		CellText: s.Palette.AccentText,
		Row:      s.Palette.Accent.Alpha(0.12),
		Stripe:   s.Palette.Text.Alpha(0.04),
	})
```

### 编辑单元格

装有 [EditableText](editable-text.md) 的单元格可以就地编辑：F2（macOS 上还有 Return）编辑 `Cursor` 所在单元格的文本，保留原文本。`TypeToEdit()` 让表格有焦点时输入的文本也编辑这个单元格，就像电子表格那样：第一个字符替换单元格的文本，之后在单元格中继续编辑，输入法也在那里组字。这时字母不再按开头字母选择行（`RowLabel`）。`EditChosen()` 从应用自己的手势（如双击）开始编辑这个单元格：

```go
var grid *ui.TableElement[int, int]
grid = ui.Table(sheet, Line.Key, cols, func(i, col int) {
	ui.EditableText(sheet[i].Cells[col])
}).SelectMany(rows).CellSelect(cells).TypeToEdit().
	OnActivate(func(int) { grid.EditChosen() })
```

## 辅助功能

辅助技术看到一个由 `Label` 命名的表格（`RoleTable`），其中有报告升序或降序排序状态的列表头（`RoleColumnHeader`），由 `RowLabel` 或其文本命名、带位置和数量的行（`RoleRow`），以及单元格（`RoleCell`，在 `RowHeader` 列中为 `RoleRowHeader`），每个单元格都报告它在所有列中的位置，无论是否已构建。设置了 `CellSelect` 时，块中的单元格报告自己被选中。在列中显示的大纲是 [`OutlineTable`](outline.md)。
