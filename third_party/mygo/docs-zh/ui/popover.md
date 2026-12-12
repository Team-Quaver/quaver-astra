# 浮层

<!-- preview popover 240 -->

`ui.Popover` 在 `*ui.Signal[bool]` 为 true 时，在锚点元素旁显示一个面板。它的函数接收用来设置样式的 `panel`，并在每次打开时创建面板的内容；关闭时，这些元素随之移除。在面板外按下或按 Escape 会把信号设为 false。与网页的浮层一样，在外部的按下会继续传给指针下的元素，但按在锚点本身上除外，因此切换信号的锚点按钮能干净地关闭浮层。

```go
open := ui.NewSignal(false)

more := ui.Button("More ▾").OnClick(func() { open.Set(!open.Peek()) })
ui.Popover(more, open, func(panel ui.Element) {
	ui.Button("Rename").OnClick(func() {
		open.Set(false)
		renaming.Set(true)
	})
	ui.Button("Duplicate").OnClick(func() {
		open.Set(false)
		duplicate()
	})
})
```

默认情况下，面板显示在锚点下方，下方空间不够时翻到上方，沿窗口平移以留在可见范围内，并在窗口布局和滚动时跟随锚点。打开期间锚点被隐藏或移除，浮层就会关闭。

Tab 从锚点移入浮层的元素，再移到锚点之后的元素；锚点是 `ui.RichText` 中的链接时，浮层排在段落所有链接之后。焦点在浮层内时浮层关闭，焦点会回到浮层打开时拥有焦点的元素。见[浮层](overlays.md)。

## 位置与样式

传入可选的 `ui.Placement`，可以把面板放到另一侧（`ui.SideBottom`、`ui.SideTop`、`ui.SideRight`、`ui.SideLeft`），按 `s.Start`、`s.Center` 或 `s.End` 对齐，与锚点相距 `Offset` DIP（为零时取 4 DIP）。`panel.Style` 合并到浮层的默认外观（内边距、边框、圆角和阴影）之上：

```go
ui.Popover(anchor, open, func(panel ui.Element) {
	panel.Style(s.Width(240), s.Padding(12), s.Radius(12))
	filters()
}, ui.Placement{Side: ui.SideRight, Align: s.Center, Offset: 8})
```

`ui.PopoverBase` 接受相同的参数，提供无外观的面板，用于按自己的设计绘制的浮层；`ui.AttachTo` 把面板放在某个元素旁，但不负责打开或关闭它（见[浮层](overlays.md#附着在元素上)）。

要显示一组菜单项，用[菜单按钮](menu-button.md)或 [`PopoverMenuButton`](menu-button.md#在窗口中绘制)；要显示提示，用[工具提示](tooltip.md)。浮层会被裁剪在窗口内：要让面板伸出窗口之外，用[浮出窗口](../windows.md#浮出窗口)。

## 辅助功能

浮层打开期间，辅助技术把锚点识别为已展开，把面板识别为弹出窗口（`RolePopup`）。
