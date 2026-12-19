# 搜索框

<!-- preview search-field 200 -->

`ui.SearchField` 创建用于搜索的文本框，编辑一个 `*ui.Signal[string]`：包含放大镜图标、文本，以及有内容时显示的清空按钮，此时按 Escape 也会清空；文本框为空时，Escape 会交给包含它的元素，如关闭所在的对话框。为空时它以应用的语言显示“Search”，或显示 `Placeholder` 设置的文字，说明搜索范围。它返回文本的 `*ui.TextInputElement`，其 `OnSubmit` 在按 Enter 时运行。

```go
query := ui.NewSignal("")
ui.SearchField(query).Label("Search mail")

ui.SearchField(pageQuery).Placeholder("Search pages, or #tag to filter")
```

要在用户输入时搜索，在 memo 或 `ui.Watch` 中跟随信号；搜索较耗时的话，在 `OnSubmit` 中搜索，或在输入停顿后搜索（`Context.After`）。和 AppKit 一样，清空按钮不是 Tab 的停留点，焦点会留在文本框中。

## 辅助功能

辅助技术会将其识别为由 `Label` 命名的搜索框（macOS 上的 `AXSearchField`，Linux 上带 `xml-roles:searchbox` 的输入框，Windows 上标为“search box”的 Edit 控件）。自绘图标和清空按钮的文本输入可用 `Search` 声明为搜索框，对应 ARIA 的 `searchbox`：

```go
ui.TextInput(query).Search().Placeholder("Search").Label("Search mail")
```
