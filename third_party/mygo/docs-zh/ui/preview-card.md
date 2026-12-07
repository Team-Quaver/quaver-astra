# 预览卡片

<!-- preview preview-card 260 -->

指针停在触发元素上，或键盘焦点在它上面停留时，`ui.PreviewCard` 会在它旁边显示一张卡片：链接或提及所指内容的预览，比如聊天中某个用户的资料、问题跟踪器中某个问题的摘要，或文档和笔记应用中的某个页面。它的函数接收用来设置样式的 `panel`，并在每次打开时创建卡片的内容；关闭时，这些元素随之移除。

```go
ada := ui.Link("@ada", "https://example.com/ada")
ui.PreviewCard(ada, func(panel ui.Element) {
	ui.Text("Ada Lovelace").Style(s.FontWeight(s.Bold))
	ui.Text("Writes the notes on the Analytical Engine.").Style(s.TextColor(s.Palette.TextMuted))
	ui.Link("View profile", "https://example.com/ada")
})
```

触发元素可以是任何元素：[链接](link.md)、[头像](avatar.md)、按钮，或 [`RichText`](text.md) 中的链接，它的卡片显示在链接的文字旁。

## 行为

- **时机。** 指针在触发元素上停留 `0.6` 秒后卡片打开；指针离开触发元素和卡片 `0.3` 秒后卡片关闭。指针只是经过触发元素时不会打开任何卡片；卡片关闭前指针回来，卡片会保留。
- **移入卡片。** 指针可以从触发元素移入卡片：穿过两者之间的空隙，以及从指针离开触发元素的位置到卡片朝向它的那条边之间的三角形区域时，只要指针还在移动，无论用多久，卡片都会等它。在卡片里，卡片保持打开，其中的链接和按钮可以单击；在卡片里单击不会移动键盘焦点。指针离开卡片后，卡片在延迟后关闭，除非指针回到触发元素上。
- **键盘。** 键盘焦点通过键盘移到触发元素上，卡片会在同样的延迟后打开；单击带来的焦点不会。焦点停留期间卡片保持打开，焦点离开触发元素时卡片立即关闭。打开卡片从不移动焦点；Tab 从触发元素移到它之后的元素，跳过卡片。
- **消失。** 按 Escape 或在卡片外按下会关闭卡片；指针离开触发元素后再回来，或焦点离开后再回来，卡片才会再次打开。在触发元素上按下会交给触发元素处理，比如链接打开它的页面。触发元素被隐藏或移除时，卡片关闭。
- **触摸。** 手指不会打开卡片：在手机和平板上，触发元素执行点按的操作，不显示卡片。卡片中的内容，触发元素指向的目标页面也要能看到。
- **卡片中的卡片。** 卡片中的触发元素会打开自己的卡片；指针停在内层卡片上时，外层卡片保持打开。

## 选项

`ui.PreviewCardOptions` 改变卡片何时打开、显示在哪里：

```go
ui.PreviewCard(issue, func(panel ui.Element) {
	ui.Text(title).Style(s.FontWeight(s.Bold))
	ui.Text(summary)
}, ui.PreviewCardOptions{
	Placement:  ui.Placement{Side: ui.SideRight, Align: s.Start},
	Delay:      300 * time.Millisecond,
	CloseDelay: 150 * time.Millisecond,
})
```

- `Placement` 像[浮层](popover.md)的面板一样放置卡片：默认位于触发元素下方，除非 `Align` 另有指定，否则与它居中对齐；`Offset` 为 0 时与它相距 8 DIP。所在一侧窗口空间不够时，卡片翻到另一侧。
- `Delay` 和 `CloseDelay` 是打开和关闭前的等待时间：为 0 时分别是 `0.6` 秒和 `0.3` 秒，为负值时不等待。
- `Open` 是一个 `*ui.Signal[bool]`，跟随卡片是否显示。把它设为 `true` 会在触发元素旁打开卡片，设为 `false` 会关闭卡片，比如在卡片中单击之后。

`panel.Style` 合并到卡片的外观之上：浮层的底色、边框和阴影，内边距更大，宽度最多 320 DIP。卡片从触发元素处由 96% 放大并淡入；系统要求减少动效时，它只淡入淡出。

## 无外观

`ui.PreviewCardBase` 接受相同的参数，提供无外观的面板；除非 `Offset` 让它隔开，面板紧贴触发元素。面板的 `AttachedPlacement()` 说明卡片去了哪一侧，可用来绘制指向触发元素的箭头：

```go
ui.PreviewCardBase(avatar, func(panel ui.Element) {
	panel.Style(s.Width(280), s.Padding(16), s.Radius(16), s.Background(s.Palette.Surface))
	ui.Text(user.Name)
}, ui.PreviewCardOptions{Placement: ui.Placement{Side: ui.SideRight, Offset: 6}})
```

要显示单击打开的面板，用[浮层](popover.md)；要用一行文字描述元素，用[工具提示](tooltip.md)。

## 辅助功能

卡片是附加的内容，是给指针和键盘焦点看的预览，而不是到达它所显示内容的途径。辅助技术读到的仍是触发元素：链接仍是链接，既不是已展开状态，也不由卡片描述；卡片对辅助技术隐藏，这样通读页面时不会被每个预览打断。卡片中的内容，触发元素指向的地方也要显示。
