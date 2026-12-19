# 大纲

<!-- preview outline 320 -->

在 MyGo 1.0 中，[`ui.Tree`](tree.md) 就是大纲：顶层是条目，每个展开的条目下方缩进显示其子条目，并带有打开和关闭它的箭头，类似 AppKit 的大纲视图和 Finder 的列表视图。它是虚拟化的[列表](list.md)，只构建视图中的行，因此展开数千个条目的树也能保持流畅。`ui.OutlineTable` 是放在[表格](table.md)列中的同一棵树。

```go
type Entry struct {
	Path string
	Kids []*Entry
}

chosen := ui.NewSignal("")
open := ui.NewSet("src")

ui.Tree(roots,
	func(e *Entry) string { return e.Path },
	func(e *Entry) []*Entry { return e.Kids },
	func(e *Entry, r ui.TreeRow) {
		ui.Text(path.Base(e.Path)).Style(s.NoWrap(true))
	},
).RowHeight(26).Select(chosen).Expanded(open).
	RowLabel(func(e *Entry) string { return path.Base(e.Path) }).
	Label("Outline")
```

所有行高度相同时设置 `RowHeight`，以免在用户滚动时测量各行。哪些分支已打开，由传给 `Expanded` 的 `*ui.Set[K]` 决定（`open.Add`、`open.Delete`、`open.Toggle`、`open.Replace`）；它、顶层条目或 `children` 读取的信号变化时，条目会被重新遍历。

## 打开和关闭

- 单击条目的箭头会打开或关闭它；按住 Option 单击（按住 Alt 单击）也会打开或关闭其中的所有条目。
- 大纲具有焦点时，Right 打开选中的条目或转到它的第一个子条目，Left 关闭它或转到它的父条目；在 macOS 上按住 Option、在其他平台上按住 Shift（如同 GTK），它们会打开或关闭其中的所有条目。
- 关闭一个子条目被选中的条目时，改为选中该条目。

`Indent` 设置每一层的缩进量，默认为 16 DIP。

## 自己的行

`Prefix` 代替缩进和箭头构建每行的起始部分，用于自己设计外观的行，例如 JSON 查看器的行，或沿层级带连接线的文件树：它的 `TreeRow` 说明该行条目的深度（`Depth`）、是否有子条目（`HasChildren`）以及子条目是否显示（`Expanded`）；`Arrow` 创建与树的箭头一样能打开和关闭条目的区域，由你设置尺寸并绘制。此时行的起始处既没有间距也没有内边距，内容居中；键盘操作、选择和辅助功能仍由树处理。

```go
tree.Prefix(func(r ui.TreeRow) {
	ui.Box().Style(s.Width(16*float32(r.Depth())), s.NoShrink(true))
	r.Arrow().Style(s.Width(20), s.Height(28), s.NoShrink(true)).Children(func() {
		if r.HasChildren() {
			ui.Text(func() string {
				if r.Expanded() {
					return "−"
				}
				return "+"
			})
		}
	})
})
```

## 在列中

`ui.OutlineTable` 在[表格](table.md)的列中提供同样的功能，第一列在单元格函数构建的内容之前显示箭头，按条目的深度缩进：这些列就是表格的列，用户可以调整大小，设置了 `Sort` 时还能排序（按排序要求对顶层条目和子条目排序）。

```go
cols := []ui.TableColumn{{Title: "Name", Sortable: true}, {Title: "Size", Width: 90, Align: s.End}}
ui.OutlineTable(roots, key, children, cols, func(e *Entry, col int) {
	switch col {
	case 0:
		ui.Text(path.Base(e.Path))
	case 1:
		ui.Text(e.Size())
	}
}).Select(chosen).Expanded(open).Sort(order)
```

## 辅助功能

辅助技术看到一棵树或一个表格，其中的行是树条目，会说明自己的层级、在同级中的位置、能否打开以及是否已打开；它像箭头一样打开和关闭它们，而不选中它们。
