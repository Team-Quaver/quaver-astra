# 数字输入

<!-- preview number-input 160 -->

`ui.NumberInput` 创建一个文本框，把 `*ui.Signal[float64]` 作为两个界限之间的数字来编辑；获得焦点时按 Up、Down，或单击旁边的 `−` 和 `+` 按钮，会按步长调整它。到达界限时，相应按钮被禁用。

```go
copies := ui.NewSignal(2.0)
opacity := ui.NewSignal(0.5)

ui.NumberInput(copies, 1, 99, 1).Label("Copies")
ui.NumberInput(opacity, 0, 1, 0.05).Label("Opacity")
```

键入的内容一旦能解析为范围内的数字就立即生效，并舍入到步长的小数位数；输入框失去焦点后，按这些小数位数格式化显示。界限的小数位数多于步长时，会向内舍入，使值保持在范围内。应用在信号上设置的值会替换键入的内容。

要对变化作出反应，在绑定、`ui.Watch` 或 `ui.Effect` 中读取该信号。

输入框旁的标签也可以在指针横向拖过它时改变值，如同设计工具中那样：给它 `Scrub`，传入相同的值、界限和步长（见[拖动调值区](scrub-area.md)）。

若只需按步长调整数值，用[步进器](stepper.md)；若只需粗略选择，用[滑块](slider.md)；金额无法用 `float64` 精确表示，应使用[小数输入](decimal-input.md)。

## 辅助功能

辅助技术看到一个由 `Label` 命名的组（`ui.RoleGroup`），其中有一个带界限和当前值的文本框，以及 `Decrease` 和 `Increase` 按钮。
