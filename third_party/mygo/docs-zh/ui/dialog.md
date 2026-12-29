# 对话框

<!-- preview dialog 260 -->

`ui.Dialog` 在 `*ui.Signal[bool]` 为 true 时，在变暗的窗口上方显示一个模态面板。它的函数接收 `panel`，用于设置样式或命名，并在每次打开时构建对话框的内容；关闭时这些元素随之移除。单击面板外部或按 Escape 会把信号设为 false。

```go
renaming := ui.NewSignal(false)
name := ui.NewSignal("Notes")
rename := func() {
	saveName(name.Peek())
	renaming.Set(false)
}

ui.Button("Rename…").OnClick(func() { renaming.Set(true) })
ui.Dialog(renaming, func(panel ui.Element) {
	panel.Label("Rename")
	ui.Text("Rename").Style(s.FontWeight(s.Bold))
	ui.TextInput(name).OnSubmit(rename).Label("Name").Focus()
	ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
		ui.Button("Cancel").OnClick(func() { renaming.Set(false) })
		ui.PrimaryButton("Rename").OnClick(rename)
	})
})
```

面板宽度在 280 到 560 DIP 之间，内容在这个范围内换行。你给它的宽度就是它的宽度，超过 560 也一样，例如一个大的设置对话框。小于 280 的宽度仍然得到 280，除非你也给面板设置 `MinWidth`；你给它的 `MaxWidth` 会限制你给的宽度。按内容确定的宽度（`MaxContent`、`Fit`）仍在 560 以内。280 和 560 对应默认的 `Spacing`（4），并随主题的 `Spacing` 缩放；窗口窄到放不下 280 时，面板会更窄，以留在窗口内。

```go
ui.Dialog(settings, func(panel ui.Element) {
	panel.Style(s.Width(960), s.Height(640))
	// ...
})
```

## 为一个值显示的对话框

`ui.DialogFor` 为信号所持有的每个非零值显示一个对话框：例如为正在编辑的条目显示对话框，在 `*ui.Signal[*Contact]` 持有一个条目时保持打开。它的函数接收这个值，并据此构建内容。单击面板外部或按 Escape 会把信号设回零值，把信号设为零值也会关闭对话框。对话框显示期间换成另一个值时，它会关闭，并为新值打开一个对话框。这个值可以是指针（没有对话框时为 `nil`）、ID（`""`）或索引（`0`）。

```go
editing := ui.NewSignal[*Contact](nil)

ui.Button("Edit").OnClick(func() { editing.Set(contact) })
ui.DialogFor(editing, func(c *Contact, panel ui.Element) {
	name := ui.NewSignal(c.Name)
	ui.Text("Edit " + c.Name).Style(s.FontWeight(s.Bold))
	ui.TextInput(name).Label("Name")
	ui.PrimaryButton("Save").OnClick(func() {
		c.Name = name.Peek()
		editing.Set(nil)
	})
})
```

内容持有构建它时的值，因此正在关闭的对话框在 `Exit` 过渡播放期间仍显示这个值。

## 键盘

对话框会占住键盘：打开时，焦点移到其中第一个可聚焦元素，除非内部有元素在创建时调用 `.Focus()`。Tab 在对话框的元素之间循环，在对话框外注册的快捷键在它打开期间暂停。对话框背后的一切都无法交互。对话框关闭时，焦点回到打开前拥有焦点的元素。见[浮层](overlays.md)。

要用标准按钮询问重要的事，且单击外部不会关闭，用[警告对话框](alert-dialog.md)。

## 样式

`panel.Style` 合并到对话框的默认外观之上（`s.MinWidth(280)`、`s.MaxWidth(560)`、内边距、边框、圆角和阴影）：

```go
ui.Dialog(open, func(panel ui.Element) {
	panel.Style(s.Width(360), s.Padding(24), s.Radius(16))
	ui.Text("Welcome").Style(s.FontSize(20), s.FontWeight(s.Bold))
})
```

如果 `panel` 的样式包含 `Enter` 或 `Exit` [过渡](transitions.md)，背板会随它淡入淡出。`ui.DialogBase(open, fn)` 是无外观的对话框：由 `fn` 为背板和面板设置样式。背板把面板居中，除非它的样式另有指定，例如用 `s.Justify(s.End)` 从底部滑出的表单；面板带有 `Enter` 或 `Exit` 时，背板像 `Dialog` 的一样随它淡入淡出：

```go
ui.DialogBase(open, func(backdrop, panel ui.Element) {
	backdrop.Style(s.Justify(s.End), s.Background(s.RGBA(0, 0, 0, 0.3)))
	panel.Style(s.Padding(16), s.Background(s.Palette.Background), s.Radius(16),
		ui.Animate(&ui.Transition{Pose: true}), s.Enter(s.Y(40)), s.Exit(s.Y(40)))
	ui.Text("Share")
})
```

要让背板不淡入淡出，给它 `s.Enter()` 和 `s.Exit()`。

`Dialog`、`DialogFor`、`DialogBase` 和其他浮层不返回任何东西，因为它们只在信号为 true 或持有值时显示：为 `fn` 得到的面板设置样式、命名或键（为[自动化](../plugins/automation.md)使用 `panel.Key("share")`）。每次对话框打开时 `fn` 都会运行，所以它的元素以及其中创建的 signal 和 memo 每次都是新的：需要在关闭后保留的东西（如草稿）放在它外面。

## 窗口之外

对话框绘制在所属窗口内，超出窗口边缘的部分会被裁剪：在小的浮出窗口中打开的对话框，宽度不会超过浮出窗口。此时应改为打开一个以浮出窗口为父窗口的模态窗口，它显示在浮出窗口上方，并随之关闭（见[叠在浮出窗口上的对话框](../windows.md#叠在浮出窗口上的对话框)）。

## 辅助功能

辅助技术看到一个对话框（由 `panel.Label` 命名），它显示时看不到它背后的任何内容。
