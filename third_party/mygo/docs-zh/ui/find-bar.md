# 查找栏

<!-- preview find-bar 200 -->

`ui.FindBar` 在 `*Signal[bool]` 为 true 时显示查找栏，类似 Safari 和 Xcode 的查找栏：包括查询文本框（查找栏打开时获得焦点，并选中上次的查询）、匹配项数量、用于切换当前匹配项的“上一个”和“下一个”按钮，以及“完成”按钮。

```go
finding, query, match := ui.NewSignal(false), ui.NewSignal(""), ui.NewSignal(0)
found := ui.NewMemoFunc(func() []int { return find(doc.Get(), query.Get()) }, nil)

ui.Shortcut(ui.Cmd, ui.KeyF, func() { finding.Set(true) })
ui.FindBar(finding, query, func() int { return len(found.Get()) }, match)
```

查找由应用完成：函数统计查询的匹配数，查找栏跟随它，让当前匹配项（从 0 开始）始终小于该数量；应用跟随当前匹配项的信号，显示该匹配项。

## 在文本中查找

`ui.TextHighlight` 替你在元素显示的文本中查找并标记，就像浏览器的页内查找：文本、富文本、[Markdown 视图](markdown.md#在视图中查找)、`Selectable` 文档。它不区分大小写地标记其词语的每个匹配项，以另一种颜色标记当前匹配项，在当前匹配项变化时把它滚动到视野内，并为查找栏统计匹配数：

```go
finding, query, match := ui.NewSignal(false), ui.NewSignal(""), ui.NewSignal(0)
found := &ui.TextHighlight{
	Terms:   func() []string { return []string{query.Get()} },
	Current: func() int { return match.Get() },
}
ui.FindBar(finding, query, found.Count, match)
ui.Column().Children(func() {
	for _, p := range paragraphs {
		ui.Text(p)
	}
}).HighlightText(found)
```

标记绘制在字形之下、按文本排版后的位置上：文本、其中的片段以及“拷贝”拷贝的内容都保持不变，标记随文本的变化而更新。隐藏的文本、`Unselectable` 的文本、控件的标签以及文本输入框的文本不参与查找（文本输入框用 `TextRanges` 设置范围的样式）。多个词语可以同时标记一次搜索的关键词；没有 `Current` 时，没有当前匹配项。`Color` 和 `CurrentColor` 设置标记的颜色，默认分别为浅黄色和橙色。

## 键盘

在文本框中按 Enter 跳到下一个匹配项，Shift+Enter 跳到上一个；macOS 上的 Cmd+G 和 Shift+Cmd+G、其他平台上的 F3 和 Shift+F3 也一样，到达两端后循环；Escape 和“完成”关闭查找栏。

关闭时，它不显示任何内容。[代码编辑器](code-editor.md)有自己的查找栏，还能替换。

## 辅助功能

辅助技术将其识别为名为“查找”的工具栏，其中包含一个文本框，并在匹配数变化时以状态的形式读出。名称、计数（“第 3 项，共 12 项”、“无匹配项”）和“完成”都使用窗口的语言（[MyGo 自己的字符串](../i18n.md#mygo-自己的字符串)）。
