# 浮层

浮层在窗口内容之上的层中渲染：位于变暗背板之上的 [`ui.Dialog`](dialog.md)、[`ui.AlertDialog`](alert-dialog.md)、锚定在元素旁的 [`ui.Popover`](popover.md)、[`ui.PreviewCard`](preview-card.md)、[`ui.Select`](select.md) 和 [`ui.Combobox`](combobox.md) 的弹出层、在窗口中绘制的菜单（`PopoverMenu`、`PopoverMenuButton` 或 `c.SetMenuPresentation(ui.PopoverMenus)`）、[`Element.Tooltip`](tooltip.md)，以及 [`Context.Toast`](toast.md)。

每个浮层都是自己的层根，因此打开或更新一个浮层只会布局和绘制这一层，其后方的视图复用它的场景。

```go
menuOpen := ui.NewSignal(false)
renaming := ui.NewSignal(false)
name := ui.NewSignal("Notes")

more := ui.Button("More ▾").OnClick(func() { menuOpen.Set(!menuOpen.Peek()) })

ui.Popover(more, menuOpen, func(panel ui.Element) {
	ui.Button("Rename").OnClick(func() {
		menuOpen.Set(false)
		renaming.Set(true)
	})
})

ui.Dialog(renaming, func(panel ui.Element) {
	ui.Text("Rename").Style(s.FontWeight(s.Bold))
	ui.TextInput(name).OnSubmit(func() { renaming.Set(false) })
})
```

浮层的内容函数在每次 `open` 信号变为 `true` 时运行，`open` 变为 `false` 时，其中的元素和绑定被销毁。

## 放置

`ui.Popover` 在回调之后可以接收一个可选的 `ui.Placement`，选择在锚点的哪一侧打开（默认为 `ui.SideBottom`，或 `SideTop`、`SideRight`、`SideLeft`）、沿该侧的对齐方式（`s.Start`、`s.Center`、`s.End`），以及以 DIP 为单位的 `Offset`（默认为 4）：

```go
ui.Popover(more, menuOpen, func(panel ui.Element) {
	// ...
}, ui.Placement{Side: ui.SideRight, Align: s.Start, Offset: 6})
```

请求的一侧空间不足时，浮层会翻到对侧，并沿锚点平移以留在窗口内；窗口布局或滚动时，它跟随锚点。`EdgeMargin` 是它与窗口边缘保持的距离：为 0 时为 4 DIP，为负数时为零，如同 CSS 锚点定位的 inset；可滚动的面板不会高于它在那里拥有的空间。

`panel.AttachedPlacement()` 说明附着在元素上的面板在窗口布局后去了哪里：它的 `Placement`，包括它翻到的 `Side`，如同 Floating UI 的 placement，用于指向锚点的箭头或从锚点出发的动效。读取它的绑定会跟随它，在布局面板的那一帧之后更新；`Draw` 读取的是那一帧的值。缩放或旋转的面板（其样式的 `Pose`）以它朝向锚点那条边的中点为原点，除非它的样式设置了 `OriginX` 或 `OriginY`，这样它就像是从所附着的元素中长出来的。

## 键盘、焦点和关闭

- **模态浮层（`Dialog`、`AlertDialog`）。** 打开时，焦点移到面板内第一个可聚焦元素（或面板本身）。Tab 在模态浮层内循环，在它外部注册的窗口快捷键暂停，背板后方的指针输入被阻止，辅助技术只看到模态层。Escape 关闭这两种浮层；单击背板会关闭 `Dialog`（而 `AlertDialog` 忽略外部单击，让用户选择一个按钮）。关闭后，焦点回到对话框打开时拥有焦点的元素。
- **浮层（`Popover`、`Select`、`Combobox`、绘制的菜单）。** Escape 先关闭最上层的浮层（对话框中的选择器弹出层先于对话框关闭）。单击 `Popover` 外部会关闭它，并让这次单击到达下方的内容（单击锚点本身不会让它切换两次）。`Select` 的弹出层和菜单会吞掉外部单击。`Placement.SwallowOutside` 让它所放置的任何面板吞掉关闭它的那次单击：这次单击既不会到达下方的控件，也不会关闭面板所在的对话框。浮层在持有焦点时关闭，焦点回到之前的元素。

## 浮层动画

主题自带的浮层（浮层、对话框、选择器和组合框的选项、在窗口中绘制的菜单以及工具提示）立即出现和消失。要让它带有动效，给传入 `ui.Dialog` 或 `ui.Popover` 的 `panel` 设置 `Transition`、`Enter` 和 `Exit` 样式（绘制的菜单用 `m.Style`，工具提示用 `c.SetTooltipStyle`）。系统要求减少动效时（`Preferences.ReduceMotion`），它们只淡入淡出。关闭后，这一层仍作为不可交互的残影绘制，直到离场动画结束。在 `ui.Dialog` 上，背板随面板一同淡入淡出：

```go
var modalAnim = s.Of(
	ui.Animate(&ui.Transition{Animation: ui.Snappy}),
	s.Enter(s.Opacity(0), s.Y(8), s.Scale(0.96)),
	s.Exit(s.Opacity(0), s.Scale(0.96)),
)

ui.Dialog(open, func(panel ui.Element) {
	panel.Style(modalAnim)
	// ...
})
```

## 自定义浮层

`ui.Overlay(fn)` 在其所有者保持挂载期间（通常位于 `ui.Show` 中），在窗口内容之上渲染元素。用 `s.Position(s.Absolute)` 以窗口 DIP 定位它的子元素；子元素没有覆盖的地方，指针会穿透过去：

```go
ui.Show(offline, func() {
	ui.Overlay(func() {
		ui.Text("Offline").Style(
			s.Position(s.Absolute),
			s.Top(12),
			s.Right(12),
			s.Padding(4, 10),
			s.Radius(999),
			s.Background(s.Palette.Danger),
			s.TextColor(s.Palette.AccentText),
		)
	})
})
```

你自己的浮层可以通过其元素的三个方法获得主题自带浮层的行为：

- `OnPressOutside(fn)` 在指针于元素及附着在它上面的浮层之外（或其锚点之外）按下时运行 `fn`，并让这次按下继续到达下方的内容：浮层就是这样关闭的。
- `OverlayShortcut(mods, key, fn)` 无论焦点在哪里都接收某个键，最上层的浮层优先，且先于窗口的快捷键：Escape 就是这样关闭最上层浮层的。惰性浮层既忽略输入又对屏幕阅读器隐藏（`IgnoreInput` 加 `AccessHidden`），例如关闭时仍在绘制的弹出层，它不接收按键，按键交给下面的浮层。只忽略输入的提示框仍会在按 Escape 时关闭。
- `Modal()` 让元素成为模态背板，就像 `DialogBase` 的背板：焦点移入其中，Tab 在其中循环，在它外部注册的窗口快捷键暂停，指针到达不了它下方的任何东西，辅助技术只看到它；它消失时焦点回到原处。要在 `Overlay` 里建它：不在 overlay 里，`Modal()` 什么也不做。

```go
ui.Show(open.Get, func() {
	ui.Overlay(func() {
		ui.Column().Style(sheet).
			OnPressOutside(func() { open.Set(false) }).
			OverlayShortcut(0, ui.KeyEscape, func() { open.Set(false) }).
			Children(content)
	})
})
```

系统原生的[对话框](../native.md#对话框)也能与原生 UI 一起使用：在 goroutine 中调用它们，再用 `c.Post` 把结果投递回来，这样主线程从不阻塞。

## 附着在元素上

`ui.AttachTo` 在元素旁创建一个面板，只要调用它的组件还在就一直存在：位于 `Show` 中时，在其显示期间存在。面板没有外观也没有行为：它按 `Placement` 放置，空间不足时换到另一侧，保持在窗口内，并在窗口布局和滚动时跟随元素。浮层和工具提示就是由它构成的。

```go
ui.Show(app.unread, func() {
	ui.AttachTo(inbox, ui.Placement{Side: ui.SideRight, Offset: 6}, func(panel ui.Element) {
		ui.Text("New mail").Style(s.Padding(4, 8), s.Radius(6), s.Background(s.Palette.Accent))
	})
})
```

### 浮层的主题

浮层采用其打开之处的主题：从 `ui.Themed` 内打开的浮层、绘制的菜单、工具提示、对话框，以及选择器或组合框的弹出框，都以它的主题显示，就像 `ui.AttachTo` 的面板采用其元素的主题；在别处打开的浮层保留窗口的主题（见[样式](styling.md#视图局部的主题)）。

## 无外观的浮层

浮层有无外观的[基础](custom-widgets.md#无外观的基础)，具备它们的行为和辅助技术读取的内容：

- `ui.PopoverBase(anchor, open, fn, place...)`：浮层的面板，由 `fn` 设置样式和填充。
- `ui.DialogBase(open, fn)`：模态的背板和面板，都由 `fn` 设置样式；背板把面板居中，除非它的样式另有指定，并在面板带有 `Enter` 或 `Exit` 时随它淡入淡出（见[对话框](dialog.md#样式)）。
- `ui.SelectBase(selected)` 和 `ui.MenuBase(open)`：一个触发器及其选项或菜单项的弹出层，支持子菜单（见[选择器](select.md#无外观)和[菜单按钮](menu-button.md#无外观)）；`ui.ContextMenuBase(target,
  open)` 在指针处打开菜单。
- `ui.ComboboxBase(text)`：一个文本输入及其选项的弹出层，焦点留在输入框中（见[组合框](combobox.md#无外观)）。
- `ui.TooltipBase(anchor, text, fn)`：由 `fn` 构建提示内容的工具提示。
- `ui.PreviewCardBase(trigger, fn, options...)`：预览卡片的面板，由 `fn` 设置样式和填充（见[预览卡片](preview-card.md#无外观)）。
- `ui.ToastViewportBase(viewport, toast)`：视口中 `c.AddToast` 的 toast，以及你自己的 toast（见 [toast](toast.md#自定义-toast)）。

```go
ui.DialogBase(open, func(backdrop, panel ui.Element) {
	backdrop.Style(s.Justify(s.End), s.Background(s.RGBA(0, 0, 0, 0.3)))
	panel.Style(s.Padding(16), s.Background(s.Palette.Background), s.Radius(16))
	ui.Text("Share")
})
```
