# 步进器

<!-- preview stepper 100 -->

`ui.Stepper` 创建一对箭头，在 `lo` 和 `hi` 之间按步长改变 `*ui.Signal[float64]`，如同文本框旁的 AppKit 步进器。单击箭头递增或递减；步进器获得键盘焦点时，Up/Right 和 Down/Left 也一样，Home 和 End 跳到 `lo` 和 `hi`。值被限制在 `[lo, hi]` 内并吸附到 `step`，到达边界时对应的箭头变暗。

```go
copies := ui.NewSignal(2.0)
ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
	ui.Textf("%.0f copies", copies)
	ui.Stepper(copies, 1, 99, 1).Label("Copies")
})
```

如果用户还要键入数字，用[数字输入](number-input.md)，它自带步进箭头。

## 辅助功能

辅助技术看到一个报告其范围和值的微调按钮，由 `Label` 命名，带有递增和递减箭头。
