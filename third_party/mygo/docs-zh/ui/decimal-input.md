# 小数输入

<!-- preview decimal-input 160 -->

`ui.DecimalInput` 是用于金额的[数字输入](number-input.md)：它编辑一个 `*ui.Signal[string]`，其中保存两个界限之间的精确小数；获得焦点时按 Up、Down，或单击旁边的 `−` 和 `+` 按钮，会按步长增减它。值的小数位数与步长完全相同，例如 `"1234.50"`；界限也采用相同写法，`""` 表示不限制。内部用 `math/big` 整数计数，单位取步长最末一位小数的位值，因此金额从不以二进制浮点数保存。

```go
price := ui.NewSignal("1234.50")
discount := ui.NewSignal("0.00")

ui.DecimalInput(price, "0", "", "0.01").Label("Price")
ui.DecimalInput(discount, "0", "100", "0.25").Label("Discount")
```

`step` 不是正的小数，或者非空的界限不是小数位数不超过 `step` 的小数时，`ui.DecimalInput` 会 panic。

键入的内容只要是范围内的数字，就会立即生效：小数前用 `.`，每三位数字之间用 `,`，前面可以带 `+` 或 `-`。键入 `"1,234.5"` 会设置 `"1234.50"`，输入框失去焦点后也这样显示。字符串形式的金额可以干净地转换为应用使用的任何小数类型（`shopspring/decimal`、`apd`、`big.Rat`），也适合数据库的 `TEXT` 列。要对变化作出反应，在绑定、`ui.Watch` 或 `ui.Effect` 中读取该信号。与 `ui.NumberInput` 一样，它返回 `*ui.NumberInputElement`，提供 `Input()`、`Decrease()`、`Increase()`、`Focus` 和 `AutoFocus`。

## 什么都不舍入

步长为 `"0.01"` 时，`"1.500"` 会设置 `"1.50"`，而 `"1.005"` 不是该输入接受的数字：它不会对其舍入，而是让信号保持原值，并用 `s.Palette.Danger` 绘制输入框的边框，直到文本被改正。不是数字或超出范围的文本也会这样突出显示，并在输入框失去焦点后保留，因此笔误绝不会被悄悄替换。清空输入框会让信号保持原值，不显示错误边框，焦点移开后再重新显示该值。

应用在信号上设置的值会替换键入的内容，包括错误内容。与 `NumberInput` 一样，`.` 和 `,` 在每种语言中都以相同方式读取：`"1,50"` 不是一点五，而是无效的文本。

## 辅助功能

辅助技术看到一个由 `Label` 命名的组（`ui.RoleGroup`），其中有一个带界限和当前值的文本框，以及 `Decrease` 和 `Increase` 按钮。
