# 选择器

<!-- preview select 300 -->

`ui.Select` 创建一个下拉菜单，从字符串列表中选择一项写入 `*ui.Signal[string]`：单击它，或在它获得键盘焦点时按 Enter、Space、Up 或 Down，会在下方打开选项。在打开的列表中，方向键、Home、End 以及键入选项的开头字母可在选项之间移动，Enter、Space 或单击选择一项。Escape 关闭列表；在外部按下也会关闭它，且不再继续传递。

```go
plan := ui.NewSignal("Pro")

ui.Select(plan, []string{"Free", "Pro", "Team"}).Label("Plan")
```

`options` 是 `[]string`，或给出它的函数、`*ui.Signal[[]string]` 或 `*ui.Memo[[]string]`，在选项打开时读取：

```go
plans := ui.NewSignalFunc([]string{"Free", "Pro", "Team"}, slices.Equal)
ui.Select(plan, plans).Label("Plan")
```

下方没有空间时，弹出列表显示在选择器上方；选项多到窗口放不下时，列表可以滚动；关闭时焦点回到选择器。要响应变化，在绑定、`ui.Watch` 或 `ui.Effect` 中读取信号。

要在长列表中通过键入筛选，用[组合框](combobox.md)；要同时显示少量选项，用[分段控件](segmented.md)。

## 多项选择

`ui.MultiSelect` 从选项中选择多项写入 `*ui.Signal[[]string]`，例如用来筛选列表的标签、状态或人员。它的打开方式与 `Select` 相同；在选项上按 Enter、Space 或单击，会把它加入选择或从中移除，选项保持打开，每个已选项旁显示勾号。Escape、Tab 或在外部按下会关闭选项；选项打开时位于第一个已选项上。

```go
labels := ui.NewSignalFunc([]string{"Bug"}, slices.Equal[[]string])

ui.MultiSelect(labels, []string{"Bug", "Docs", "Feature"}).
	Label("Labels").Placeholder("Any label")
```

无论选择的先后顺序如何，切片都按选项的顺序保存所选项；应用放入切片但不在选项中的值会保留，排在它们之后。选择器按应用语言列举的方式连接所选项显示（英语为 "Bug, Docs"，中文和日语为 "Bug、Docs"），放不下时以 "…" 截断，没有所选项时显示 `Placeholder`。它随所选项变宽，最宽 280 DIP；给它设置 `Width` 可让它保持不动。

若是用户输入的标签列表，而不是从固定列表中选择，用[标记字段](token-field.md)。

## 样式

`Style` 合并到选择器自身的按钮样式之上，`Disabled` 接受布尔值，或给出它的信号、memo 或函数。

## 无外观

`ui.SelectBase(selected)` 是无外观的选择器，值可以是任何可比较类型：它的 `Trigger` 打开由 `Popup` 用 `Item(value)` 创建的选项，每个选项的样式和内容都由应用提供。获得焦点的选项就是高亮的那个（`Focused` 样式），选中的那个为 `Checked`：

```go
sel := ui.SelectBase(size)
sel.Trigger.Label("Size").Style(triggerStyle).Children(func() { ui.Text(size) })
sel.Popup(func(panel ui.Element) {
	panel.Style(panelStyle)
	for _, v := range []string{"S", "M", "L"} {
		sel.Item(v).Label(v).Style(optionStyle).Children(func() { ui.Text(v) })
	}
})
```

与系统的弹出按钮一样，按下选择器、移到某个选项再松开，即可选中它。

`ui.SelectBaseMultiple(selected)` 是同样的选择器，选择多个值写入 `*ui.Signal[[]T]`：选择一个选项会加入或移除它的值，选项保持打开。每个已选项为 `Checked`，触发器由应用按自己的方式显示所选项：

```go
sel := ui.SelectBaseMultiple(days)
sel.Trigger.Label("Days").Style(triggerStyle).Children(func() {
	ui.Text(func() string { return fmt.Sprintf("%d days", len(days.Get())) })
})
sel.Popup(func(panel ui.Element) {
	panel.Style(panelStyle)
	for i, d := range []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"} {
		sel.Item(i).Label(d).Style(optionStyle).Children(func() { ui.Text(d) })
	}
})
```

## 辅助功能

辅助技术看到一个弹出按钮（`ui.RolePopUpButton`），其值为当前选择，由 `Label` 命名，打开时处于展开状态。打开期间，选项显示为由列表项（`ui.RoleListItem`）组成的列表（`ui.RoleList`），当前选择标记为已选中和已勾选。

`MultiSelect` 的值就是它显示的内容：连接起来的所选项，或占位文字。它的列表以及 `SelectBaseMultiple` 的列表可以选择多项（可多选，即 ARIA 的 `aria-multiselectable`），每个已选项标记为已选中，而在选项之间移动焦点不会选中任何一项。
