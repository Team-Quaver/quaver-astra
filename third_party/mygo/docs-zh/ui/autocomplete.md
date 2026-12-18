# 自动补全

<!-- preview autocomplete 260 -->

`ui.Autocomplete` 创建一个编辑 `*ui.Signal[string]` 的文本输入框，在下方建议字符串列表中包含输入内容的项，以输入内容开头的排在前面：Up 和 Down 在建议之间移动，Enter 或单击采用一项建议；没有选中建议时按 Enter，触发的是输入框的 `OnSubmit`；按 Escape 关闭建议。列表是一个切片，或者一个返回切片的函数、信号或 memo，列表变化时建议会随之更新。

```go
city := ui.NewSignal("")
ui.Autocomplete(city, cities).Label("City")
```

[组合框](combobox.md)的值是它的某个选项，自动补全则不同，它保留用户输入的内容。它返回其文本的 `*ui.TextInputElement`，可调用 `Placeholder`、`OnSubmit` 以及[文本输入](text-input.md)的其他方法。

## 单击列出全部建议

默认情况下，用户输入之前不显示任何建议。使用 `ui.AutocompleteOptions{OpenOnClick: true}` 时，在输入框中单击，或者按 Down 或 Up，都会列出全部建议，输入框为空时也是如此；输入内容仍会筛选建议，值仍是输入的内容。这适合让用户在自己未必知道的值中挑选、又允许列表之外的值的输入框，例如筛选条件或 ID：

```go
ui.Autocomplete(app.city, app.cities, ui.AutocompleteOptions{OpenOnClick: true}).
	Label("City")
```

建议晚些才到时（比如应用加载完后才填入的信号），只要输入框还开着，它们一到就会显示。

## 辅助功能

辅助技术将其识别为一个由 `Label` 命名、可像文本框一样编辑的组合框，它的建议用于补全输入的内容（`aria-autocomplete="list"`），建议显示时处于展开状态。由于焦点一直留在文本框中，高亮的建议是它的活动后代（active descendant），会随方向键的移动被读出。自动补全就是带主题外观的 [`ComboboxBase`](combobox.md#无外观)。
