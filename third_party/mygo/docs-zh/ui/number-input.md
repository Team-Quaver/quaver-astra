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

传入 `NumberInputOptions{KeepPrecision: true}` 时，键入的内容会以解析得到的 `float64` 原样生效（只要在界限内），不再舍入到步长的小数位数：步长为 `0.1` 时，`0.375` 和 `1.625` 都会保持原样。Up、Down 和按钮仍按步长增减，并消除二进制浮点误差（`0.375` + `0.1` 为 `0.475`）。界限会保留自身的小数位数，因此界限为 `-2.5` 到 `2.5`、步长为 `1` 时可以取到 `2.5`；数值会完整显示，且至少补齐到步长的小数位数。

```go
multiplier := ui.NewSignal(2.0)
precise := ui.NumberInputOptions{KeepPrecision: true}

ui.NumberInput(multiplier, 0.1, 10, 0.1, precise).Label("Multiplier")
```

要对变化作出反应，在绑定、`ui.Watch` 或 `ui.Effect` 中读取该信号。

`ui.NumberInput` 返回 `*ui.NumberInputElement`（内嵌代表该行的 `ui.Element`）：`Input()` 返回内部的 `*ui.TextInputElement`，`Decrease()` 和 `Increase()` 返回两个步进按钮，`Focus` 和 `AutoFocus` 将焦点移到输入框：

```go
n := ui.NumberInput(copies, 1, 99, 1).Label("Copies").Style(s.Gap(2))
n.Input().Style(s.Width(64))
n.Decrease().Label("减少份数")
n.Increase().Label("增加份数")
```

输入框旁的标签也可以在指针横向拖过它时改变值，如同设计工具中那样：给它 `Scrub`，传入相同的值、界限和步长（见[拖动调值区](scrub-area.md)）。

若只需按步长调整数值，用[步进器](stepper.md)；若只需粗略选择，用[滑块](slider.md)；金额无法用 `float64` 精确表示，应使用[小数输入](decimal-input.md)。

## 辅助功能

辅助技术看到一个由 `Label` 命名的组（`ui.RoleGroup`），其中有一个带界限和当前值的文本框，以及 `Decrease` 和 `Increase` 按钮。
