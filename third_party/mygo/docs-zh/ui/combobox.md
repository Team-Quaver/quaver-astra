# 组合框

<!-- preview combobox 280 -->

`ui.Combobox` 创建一个文本框，在选项中选定一个 `*ui.Signal[string]`：文本框显示当前选择，输入时会筛选下方的选项，以输入内容开头的排在前面，包含它的排在后面。单击文本框，或在关闭时按 Up 或 Down，会显示全部选项。Up 和 Down 在选项之间移动，Enter 或单击选择一项，Escape 关闭列表；文本框失去焦点时，重新显示当前选择。

```go
font := ui.NewSignal("Georgia")
fonts := []string{"Arial", "Courier New", "Georgia", "Helvetica", "Times New Roman"}

ui.Combobox(font, fonts).Label("Font").Style(s.Width(240))
```

`options` 是一个 `[]string`，也可以是给出它的函数、`*ui.Signal[[]string]` 或 `*ui.Memo[[]string]`，在选项打开或筛选时读取。用户输入和挑选时，文本框保持键盘焦点；应用把 `selected` 设为别的值时，它会随之更新。

`ui.Combobox` 返回 `*ui.TextInputElement`，因此 `Placeholder`、`ReadOnly`、`OnSubmit`、`Disabled`、`Label` 和 `Style` 在它上面的作用与在[文本输入](text-input.md)上一样：

```go
ui.Combobox(font, fonts).Placeholder("Choose a font").Label("Font")
```

要对新的选择作出反应，在绑定、`ui.Watch` 或 `ui.Effect` 中读取该信号。

若是一份无需输入的短列表，用[选择器](select.md)。

## 辅助功能

辅助技术看到一个由 `Label`（或 `Placeholder`）命名的组合框（`ui.RoleComboBox`），能像文本框一样编辑，选项用于补全输入内容（`AutoCompleteList`）；选项显示时它处于展开状态，并控制这些选项。选项是一个列表框（`ui.RoleListBox`），其中是一个个选项（`ui.RoleOption`）。焦点一直留在文本框中，高亮的选项是文本框的活动后代：方向键移动时屏幕阅读器读出它，与 Web 的组合框模式一样。

## 无外观

`ui.ComboboxBase(text)` 是无外观的组合框，`Combobox`、[`Autocomplete`](autocomplete.md) 和 [`TokenField`](token-field.md) 都由它构成：一个编辑 `text` 的文本输入（`Input`，可设置样式和命名的 `*ui.TextInputElement`），以及一个由 `Popup` 用 `Item` 构建的选项弹出层。用户输入、单击输入框或按 Down 时显示选项；`Filter` 返回选项应当匹配的内容（键入的文本；因单击或 Down 显示时为 `""`，即显示全部）。焦点留在输入框中：Up 和 Down 高亮一个选项，它此时为 `Checked`，应用其 `Checked` 样式；Enter 或单击选择它，把 `text` 设为它的值，然后运行它的 `OnClick`。只补全了文本一部分的选项（例如查询的键，后面还要跟值）在它的 `OnClick` 中调用 `Suggest`：显示新文本对应的选项，像输入了它一样筛选，并高亮第一项。选项关闭时，输入框的 `OnTextKey` 会先于它们收到 Up 和 Down，例如搜索框浏览历史记录；它不处理的按键会显示选项。`Empty` 构建弹出层没有选项时显示的内容，它出现时屏幕阅读器会读出。

```go
query := ui.NewSignal("")
cb := ui.ComboboxBase(query)
cb.Input.Label("Font").Style(fieldStyle)
cb.Popup(func(panel ui.Element) {
	panel.Style(s.Padding(4), s.Radius(8), s.Background(s.Palette.Background))
	matches := func() []string { return match(fonts, cb.Filter()) }
	ui.For(matches, func(f string) string { return f }, func(f string) {
		cb.Item(f).Label(f).Style(optionStyle).OnClick(func() { app.font.Set(f) }).
			Children(func() { ui.Text(f) })
	})
	cb.Empty(func() { ui.Text("No fonts match") })
})
```

`Open`、`SetOpen`、`Close`、`Filtering` 和 `Highlighted` 读取和改变它的状态。其他在用户于选项间移动时把焦点留在文本框中的控件，例如命令面板，用 `Element.ActiveDescendant` 告诉辅助技术高亮的选项。

### 内联选项

在对话框的搜索框下方等位置，可以用 `cb.Inline` 代替 `cb.Popup`，让选项面板常驻布局中。`Item`、`Filter` 和 `Empty` 的用法与上例相同。即使没有匹配项，面板也会保留。给面板设置固定高度并允许滚动，就能让对话框的大小保持稳定。

```go
cb.Inline(func(panel ui.Element) {
	panel.Style(s.Height(240), s.Overflow(s.Scroll))
	ui.For(func() []string { return match(fonts, cb.Filter()) },
		func(f string) string { return f }, func(f string) {
			cb.Item(f).Label(f).Style(optionStyle).Children(func() { ui.Text(f) })
		})
	cb.Empty(func() { ui.Text("No fonts match") })
})
```

面板初次显示和每次输入后都会高亮第一个可选项。选定一项会结束筛选。选定后、输入框失去焦点或调用 `Close` 时，面板都会保持打开。即使焦点留在输入框中，外层对话框也能收到 Escape。
