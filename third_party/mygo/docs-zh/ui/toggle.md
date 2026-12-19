# 切换按钮

<!-- preview toggle 150 -->

`ui.Toggle` 创建一个在 `*ui.Signal[bool]` 为 true 时保持按下的按钮，如同编辑器工具栏中的 Bold：单击会按下或松开它，获得键盘焦点时按 Space 和 Enter 也一样。

```go
inspector := ui.NewSignal(false)
ui.Toggle(inspector, "Inspector")
```

用 `Children` 和空标签为它提供其他内容，例如图标，并用 `Label` 命名：

```go
ui.Toggle(bold, "").Label("Bold").Tooltip("Bold").Children(func() { ui.Icon(boldIcon) })
```

## 切换按钮组

`ui.ToggleGroup` 把内部的切换按钮和普通按钮连在一起绘制，呈现为同一个控件的多个分段，如加粗、斜体和下划线，按下的切换按钮从轨道上凸起。整组是 Tab 的一个停留点，Tab 回到时会落在上次获得焦点的那个上；方向键在组内移动焦点，Home 和 End 也一样。在[工具栏](toolbar.md)中，方向键越过组的两端后会继续移到工具栏的其他控件。

```go
ui.ToggleGroup(func() {
	ui.Toggle(bold, "B")
	ui.Toggle(italic, "I")
	ui.Toggle(underline, "U")
}).Label("Style")
```

默认情况下，每个切换按钮都和它的标签一样宽。`FillEqually` 让按钮组横跨父元素，并在切换按钮之间平分宽度，与[分段控件](segmented.md)相同：

```go
ui.ToggleGroup(func() {
	ui.Toggle(off, "Off")
	ui.Toggle(always, "On, always")
}).FillEqually().Label("Mode")
```

要在几个选项中选一个，如视图模式，用[分段控件](segmented.md)。

## 无外观

`ui.ToggleBase(on)` 是无外观的切换按钮：单击时翻转其信号的元素，打开时为 `Checked`，用于按自己的设计绘制的切换按钮（在其样式中写 `s.Checked(…)`）；见[自定义控件](custom-widgets.md)。

## 辅助功能

辅助技术看到一个切换按钮，按下时处于选中状态，由标签或 `Label` 命名；切换按钮组则是一个由 `Label` 命名的组。
