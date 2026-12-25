# 树

<!-- preview tree 280 -->

`ui.Tree` 显示一个可以展开和折叠的条目层级。它以虚拟化的[列表](list.md)为基础，只创建视口中的行，因此百万条目的树和小树一样快。

```go
type Node struct {
	Path string
	Kids []*Node
}

chosen := ui.NewSignal("src/main.go")
open := ui.NewSet("src")

ui.Tree(roots,
	func(n *Node) string { return n.Path },
	func(n *Node) []*Node { return n.Kids },
	func(n *Node, r ui.TreeRow) {
		ui.Text(path.Base(n.Path)).Style(s.NoWrap(true))
	},
).Select(chosen).Expanded(open).
	RowLabel(func(n *Node) string { return path.Base(n.Path) }).
	Label("Files")
```

- `roots` 是一个切片，或返回顶层条目的信号、memo 或函数。
- `key` 为每个条目返回一个唯一的可比较键。
- `children` 返回条目的子条目，叶子则返回 `nil`。
- `row` 在缩进和展开箭头之后创建每个条目所在行的内容。它接收条目和一个 `ui.TreeRow`。

## TreeRow

`ui.TreeRow` 内嵌 `ui.ListRow`（`Index()`、`Selected()`、`Focused()`、`Element()`），并增加：

- `r.Depth()`：嵌套深度，根条目为 `0`；
- `r.Expanded()`：条目当前是否显示子条目（读取它的绑定会跟随该条目）；
- `r.HasChildren()`：条目是否有子条目；
- `r.Toggle()`：展开或折叠条目；
- `r.Arrow()`：在 `Prefix` 中创建展开和折叠条目的方框（[自定义行](outline.md#自己的行)）。

## 展开、选择和滚动

- `Expanded(set)` 把展开的条目绑定到一个 `*ui.Set[K]`（用 `ui.NewSet` 创建），让应用可以读取或更改哪些分支是展开的。没有它时，树自己在内部保留一个集合。
- `Select(sel)` 按键选择一个条目（`*ui.Signal[K]`）。
- `SelectMany(set)` 按键选择多个条目（`*ui.Set[K]`）。
- `OnActivate(fn)` 在双击或按 Enter 时运行 `fn(item)`。
- `RowLabel(fn)` 为条目命名，用于键入查找和辅助技术。
- `RowHeight(h)` 以 DIP 为单位设置固定的行高，省去逐行测量。
- 由于 `*ui.TreeElement[T, K]` 内嵌 `*ui.ListElement`，`ScrollTo`、`ScrollBy` 和 `Visible` 可以直接在它上面使用。

## 键盘

树是 Tab 的一个停留点。获得焦点时：

- **Up** 和 **Down** 移动选择；**Home** 和 **End** 跳到第一个和最后一个可见条目（macOS 以外还有 **Page Up** 和 **Page Down**）。
- **Right** 展开选中的分支，已展开时移到它的第一个子条目。
- **Left** 折叠已展开的选中分支，否则移到它的父条目；折叠一个分支时，若选中的条目在其中，则改为选中该分支。
- 在 macOS 上按住 **Option**、在其他平台上按住 **Shift** 时，**Right** 和 **Left** 展开和折叠选中分支内的全部条目。
- **Enter** 激活选中的条目（`OnActivate`）。
- 设置了 `RowLabel` 时，键入字母会跳到匹配的条目。

## 大纲

按住 Option 单击（Alt 单击）箭头，以及在 macOS 上按住 Option、在其他平台上按住 Shift 时按 Right 和 Left，会展开和折叠某个条目内的全部条目；`Indent` 和 `Prefix` 改变行的开头，`ui.OutlineTable` 在表格的列中显示树：见[大纲](outline.md)。

## 无外观

`ui.TreeBase` 接受与 `Tree` 相同的参数，具有它的按键、选择和角色，但没有外观、缩进和箭头：`row` 根据 `TreeRow` 的 `Depth`、`HasChildren`、`Expanded` 和 `Toggle` 创建整行。

## 辅助功能

辅助技术看到一棵由树条目（`RoleTreeItem`）组成的树（`RoleTree`），每个条目报告它的层级（`Depth + 1`）、在兄弟条目中的位置、兄弟条目数，以及可展开和已展开的状态。
