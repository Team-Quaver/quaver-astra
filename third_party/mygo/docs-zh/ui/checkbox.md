# 复选框

<!-- preview checkbox 220 -->

`ui.Checkbox` 创建一个带标签、切换 `*ui.Signal[bool]` 的复选框：单击复选框或它的标签会选中或取消选中它，复选框获得键盘焦点时按 Space 和 Enter 也一样。

```go
sync := ui.NewSignal(true)
showHidden := ui.NewSignal(false)

ui.Checkbox(sync, "Sync across devices")
ui.Checkbox(showHidden, "Show hidden files")
```

用户切换复选框时，复选框会自己更新信号。在绑定中读取信号以更新视图，或者在 `ui.Effect` 或 `ui.Watch` 中读取它以响应变化：

```go
ui.Effect(func() {
	reload(showHidden.Get())
})
```

标签为空时，复选框旁不显示文本；用 `Label` 为辅助技术命名它：

```go
ui.Checkbox(selected, "").Label("Select row")
```

## 分组

用 `ui.RoleGroup` 和一个命名该组的 `Label`，把相关的复选框放在一列中：

```go
ui.Text("Notifications").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
ui.Column().Style(s.Gap(6), s.Padding(0, 0, 0, 12)).
	Role(ui.RoleGroup).Label("Notifications").Children(func() {
	ui.Checkbox(mail, "Mail")
	ui.Checkbox(calendar, "Calendar")
	ui.Checkbox(messages, "Messages")
})
```

## 状态与样式

`Disabled` 接受一个 bool，或者一个返回 bool 的信号、memo 或函数，并跟随它。`Style` 合并到复选框自身的行样式之上。要做自己设计的复选框，使用 `ui.CheckboxBase(checked)`，或者用 `ui.CheckboxStateBase(state)` 做一个可以处于混合状态的复选框：见[自定义控件](custom-widgets.md#无外观的基础)。

## 辅助功能

辅助技术将其识别为以标签（或 `Label`）命名的复选框（`ui.RoleCheckBox`），处于选中或未选中状态，并像单击一样切换它。
