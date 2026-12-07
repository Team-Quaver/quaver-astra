# 可折叠

<!-- preview collapsible 220 -->

`ui.Collapsible` 创建一个展开控件，类似 SwiftUI 的 `DisclosureGroup`：标签旁有一个箭头，单击或按 Enter、Space 可展开和折叠。`*ui.Signal[bool]` 为 true 时，下方显示传入的函数构建的内容。面板的元素在展开时创建，折叠时移除。

```go
advanced := ui.NewSignal(false)
verbose := ui.NewSignal(false)
experimental := ui.NewSignal(false)

ui.Collapsible("Advanced", advanced, func() {
	ui.Checkbox(verbose, "Verbose logging")
	ui.Checkbox(experimental, "Experimental features")
})
```

若要在带边框的容器中上下排列多个分区，用[手风琴](accordion.md)。若要自己设计展开控件，`ui.CollapsibleBase(open)` 提供无外观的 `Trigger` 和 `Panel`：

```go
co := ui.CollapsibleBase(open)
co.Trigger.Label("Details").Style(triggerStyle).Children(func() { ui.Text("Details") })
co.Panel(func(panel ui.Element) { ui.Text("…") })
```

内容展开和折叠时带有动效：在 200 ms 内展开或收起，并推动下方的内容（其 `Enter` 和 `Exit` 中的 `s.Collapse`）。桌面要求减少动效时，内容立即显示和隐藏。

## 辅助功能

辅助技术识别为由标签命名的展开控件，可读取其展开或折叠状态，也可像单击一样展开和折叠内容。
