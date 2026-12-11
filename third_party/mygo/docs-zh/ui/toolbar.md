# 工具栏

<!-- preview toolbar 190 -->

`ui.Toolbar` 创建一行横向排列的控件，如窗口顶部那样：按钮、[后退和前进按钮](history-buttons.md)、[切换按钮和切换按钮组](toggle.md)、[分段控件](segmented.md)、[菜单按钮](menu-button.md)和[拆分按钮](split-button.md)。普通按钮（`ui.Button`、`ui.BackButton`、`ui.ForwardButton`、菜单按钮）和拆分按钮在悬停前不显示静止时的背景和边框，除非你自己设置了样式。`ui.Spacer` 把它之后的控件推到末端。

```go
bold := ui.NewSignal(false)
italic := ui.NewSignal(false)
toggled := s.Checked(s.Background(s.Palette.Accent.Alpha(0.18)))

ui.Toolbar(func() {
	ui.BackButton(router)
	ui.ForwardButton(router)
	ui.Button("Bold").Style(toggled).Checked(bold).OnClick(func() { bold.Set(!bold.Peek()) })
	ui.Button("Italic").Style(toggled).Checked(italic).OnClick(func() { italic.Set(!italic.Peek()) })
	ui.Spacer()
	ui.Button("Share").OnClick(share)
}).Label("Format")
```

## 键盘

工具栏是 Tab 的一个停留点：Left 和 Right 在启用的控件之间移动焦点，Home 和 End 跳到第一个和最后一个，Tab 则越过工具栏。

## 溢出

放不下的控件从最后一个起移入工具栏末端的菜单，菜单位于一个 » 按钮之后，该按钮以应用的语言命名为“More”，只在此时显示。选择菜单项会单击对应的控件：切换按钮的菜单项在打开时处于勾选状态，菜单按钮的菜单项把它的菜单作为子菜单打开，`MenuBase` 的菜单项在溢出按钮下方打开它的菜单，拆分按钮则有两项，分别是它的操作和它的菜单。一组控件（如 `ToggleGroup`）用分隔线隔开。应用用 `Hidden` 隐藏的控件既不在工具栏中，也不在菜单中。工具栏变宽时，控件会回到原处；工具栏单独重新布局，不会重新运行视图。

```go
ui.Toolbar(func() {
	ui.ToggleGroup(func() {
		ui.Toggle(bold, "Bold")
		ui.Toggle(italic, "Italic")
	}).Label("Style")
	save := ui.SplitButton("Save")
	save.Button.OnClick(app.save)
	save.Arrow.Menu(func(m *ui.Menu) { m.Item("Save As…").OnClick(app.saveAs) })
	ui.Button("Share").OnClick(app.share)
}).Label("Format").Style(s.Width(s.Fill))
```

属于菜单而不属于工具栏的命令（例如工具栏的次要命令）用 `ui.ToolbarOverflow` 放进菜单，它在工具栏内调用：这些行排在放不下的控件之后，用分隔线隔开，选择时运行它们的 `OnClick`。此时即使所有控件都放得下，溢出按钮也会显示。

```go
ui.Toolbar(func() {
	ui.Button("Bold").OnClick(app.bold)
	ui.ToolbarOverflow(func(m *ui.Menu) {
		m.Item("Reset layout").OnClick(app.resetLayout)
	})
})
```

## 辅助功能

辅助技术看到一个由 `Label` 命名的工具栏（`RoleToolbar`），其中包含它的控件。
