# 可编辑文本

<!-- preview editable-text 120 -->

`ui.EditableText` 把 `*ui.Signal[string]` 显示为可就地编辑的文本，如同 Finder 中的文件名：双击文本，或在它具有焦点时按 Enter，会在原处显示一个同样大小的文本框，并选中扩展名之前的文本。按 Enter 会保留键入的内容，移开焦点也一样；Escape 则恢复原值。信号只在编辑结束时改变。

```go
title := ui.NewSignal("Quarterly report.pdf")

ui.EditableText(title)
ui.Watch(title.Get, func(name, prev string) {
	if prev != "" {
		app.rename(name)
	}
})
```

它可以通过 Tab 和单击获得焦点，以便按 Enter 编辑；按 Enter 或 Escape 后，焦点回到文本上。单击它会继续传给外层接收单击的卡片，由卡片选中文本所命名的对象。

## 在行中

在[列表](list.md)、[表格](table.md)或[树](tree.md)的行中，焦点保留在列表上，文本不获取焦点，与 Finder 重命名文件的方式一样：按 F2（macOS 上还有 Return）编辑选中行的文本，而双击和其他平台上的 Enter 激活该行（`OnActivate`）；单击已选中行的文本，半秒后开始编辑，除非第二次单击让它成为双击。编辑结束后，焦点回到列表。

```go
ui.List(files, func(f *File) int { return f.ID }, func(f *File, _ ui.ListRow) {
	ui.EditableText(f.Name)
	ui.Text(f.Kind).Style(s.TextColor(s.Palette.TextMuted))
}).Select(chosen)
```

## 辅助功能

辅助技术读取文本，以及编辑时的文本框。
