# 单选按钮

<!-- preview radio 160 -->

`ui.Radio` 创建一个带标签的单选按钮，把 `*ui.Signal[T]` 设为它的值：单击即可选中，获得键盘焦点时按 Space 也一样；信号持有它的值时，它显示圆点。值可以是任何可比较类型。

`ui.RadioGroup` 把一组单选按钮当作 Tab 的一个停留点：Tab 会跳到选中的那一个（没有选中时跳到第一个），方向键在它们之间选择，并从最后一个绕回第一个，Home 和 End 也一样。组内的其他控件（例如选项旁边的按钮）各自是 Tab 的一个停留点，方向键会跳过它们。

```go
size := ui.NewSignal("Medium")

ui.RadioGroup(func() {
	for _, s := range []string{"Small", "Medium", "Large"} {
		ui.Radio(size, s, s)
	}
}).Label("Size")
```

单选按钮组是一列；用 `Style` 可以把它排成一行：

```go
align := ui.NewSignal(s.Center)

ui.RadioGroup(func() {
	ui.Radio(align, s.Start, "Left")
	ui.Radio(align, s.Center, "Center")
	ui.Radio(align, s.End, "Right")
}).Label("Alignment").Style(s.Direction(s.Horizontal), s.Gap(16))
```

要跟随选择，在绑定、`ui.Watch` 或 `ui.Effect` 中读取信号。要从许多项中选择，用[选择器](select.md)或[组合框](combobox.md)；要在视图之间切换，用[分段控件](segmented.md)。

## 复选框组

`ui.CheckboxGroup` 是一组复选框上方的总复选框：全部选中时它选中，部分选中时它显示为混合状态；单击它会选中全部，已全部选中时则全部取消。

```go
ui.CheckboxGroup("Notifications", func() {
	ui.Checkbox(mail, "Mail")
	ui.Checkbox(calendar, "Calendar")
})
```

## 无外观

`ui.RadioBase(selected, value)` 是无外观的单选按钮：单击时选中其值的元素，选中时为 `Checked`，用于放在 `RadioGroup` 中、按你自己的设计绘制的卡片和行：

```go
ui.RadioGroup(func() {
	for _, p := range plans {
		ui.RadioBase(plan, p.Name).Label(p.Name).Style(planCard).Children(func() {
			ui.Text(p.Name).Style(bold)
			ui.Text(p.Price).Style(muted)
		})
	}
}).Label("Plan")
```

在它的样式中给出 `Checked` 外观（`s.Checked(…)`），以显示选中的那一个；见[自定义控件](custom-widgets.md)。

## 辅助功能

辅助技术看到一个由 `Label` 命名的单选按钮组，其中的单选按钮由各自的标签命名，选中的那个处于选中状态。复选框组的总复选框在部分选中时读作混合状态，组内的复选框位于以它的名称命名的分组中。
