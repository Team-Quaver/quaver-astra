# 工具提示

<!-- preview tooltip 160 -->

指针停在元素上，或键盘焦点通过键盘移到元素上时，`Tooltip` 会显示一条提示，并为辅助技术设置元素的描述：

```go
ui.Button("").Label("Share").Tooltip("Share with others").OnClick(share).Children(func() {
	ui.Icon(shareIcon)
})
```

`Tooltip` 接受一个 `string`，或返回它的信号、memo 或函数，显示期间会跟随其变化：

```go
ui.Button("Commit").
	Disabled(func() bool { return staged.Get() == 0 }).
	Tooltip(func() string {
		if staged.Get() == 0 {
			return "Stage changes to commit them"
		}
		return "Commit staged changes"
	}).
	OnClick(commit)
```

## 行为

- **时机。** 指针在元素上停留 `0.6` 秒（`Theme.TooltipDelay`）后出现提示；键盘焦点落到元素上时则立即出现。一条提示隐藏后，在延迟的三分之二时间内（默认 `0.4` 秒），下一条提示会立即出现，因此在工具栏上移动时感觉不到等待。
- **位置。** 提示位于元素上方居中（`SideTop`，偏移 `6`），上方没有空间时翻到下方。[`TooltipPlacement`、`TooltipFollowsPointer` 和 `TooltipAtPointer`](#位置) 可以把它放到别处。
- **消失。** 指针离开元素时提示隐藏。按下元素或按 Escape 会隐藏提示，直到指针（或焦点）离开后再回来。
- **滚动。** 滚轮或触控板滚动提示所在的元素时提示隐藏，指针再次移动后经过延迟重新显示。滚动带到指针下的元素，在滚动停止并经过延迟后显示自己的提示。
- **嵌套和禁用的元素。** 在嵌套的元素上，显示最内层元素的提示，且同一时间只显示一条。禁用的元素在指针下仍会显示提示，以便说明它为何不可用；它仍然不接受单击和键盘焦点。

提示以 `s.Palette.Text` 为背景，以 `s.Palette.Background` 为文字颜色。

## 延迟

`Theme.TooltipDelay` 控制指针停留多久后出现提示：`0` 表示 `0.6` 秒，负值表示立即显示：

```go
c := ui.Current()
t := *c.Theme()
t.TooltipDelay = 300 * time.Millisecond
c.SetTheme(&t)
```

`Theme.TooltipWarm` 控制一条提示隐藏后多久之内下一条会立即出现：`0` 表示延迟的三分之二。为负时，指针在每个元素上都要停留完整的延迟，即使它直接来自一个正在显示提示的元素。这适合密集的列表，否则提示会跟着指针走，盖住下面的行。[`ui.Themed`](styling.md#视图局部的主题) 可以只为列表设置它，上方的工具栏仍保持默认值：

```go
c := ui.Current()
ui.Themed(func() *ui.Theme {
	t := *c.Theme()
	t.TooltipWarm = -1
	return &t
}).Style(s.Background(s.Transparent)).Children(func() {
	ui.For(files, key, func(f File) {
		ui.Text(f.Name).Tooltip(f.Path)
	})
})
```

起作用的是指针所到元素所在的主题；为键盘焦点显示的提示始终立即出现。

## 位置

`TooltipPlacement` 把元素的提示放到另一侧、以另一种方式对齐或离它更远，与任何浮层的 [`ui.Placement`](overlays.md) 相同；没有空间时它仍会翻转，并留在窗口内：

```go
ui.Button("Back").Tooltip("Go back").TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4})
```

`TooltipFollowsPointer` 让提示在指针位于元素上时跟随指针。不指定轴时，提示位于指针本身旁边，因此宽行的预览出现在指针所在处，而不是行的中间。只沿 `s.Horizontal` 时，提示留在元素旁边并跟随指针的 x，就像图表在绘图区上方显示的数值；沿 `s.Vertical` 时则跟随它的 y。为键盘焦点显示的提示位于元素旁边：

```go
ui.For(results, key, func(r Result) {
	ui.Row().Style(s.Width(s.Fill)).Tooltip(r.Snippet).TooltipFollowsPointer()
})
chart.Tooltip(value).TooltipFollowsPointer(s.Horizontal)
```

`TooltipAtPointer` 在提示出现时把它放在指针旁边，指针在元素上移动时提示保持不动，与系统自带的提示一样，因此列表行的丰富预览不会在阅读时滑动。每次出现时它都重新放在指针所在处：指针离开后再回来，或移到另一个立即显示提示的元素上时。它接受与 `TooltipFollowsPointer` 相同的轴，为键盘焦点显示的提示位于元素旁边：

```go
ui.For(results, key, func(r Result) {
	ui.Row().Style(s.Width(s.Fill)).Tooltip(r.Snippet).TooltipAtPointer()
})
row.Tooltip(path).TooltipAtPointer(s.Horizontal).TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4})
```

三者同样适用于 `ui.TooltipBase` 的提示。

## 自定义提示

提示立即出现和消失。`c.SetTooltipStyle` 在主题的外观之上设置窗口中提示的样式：颜色、圆角和尺寸，或它们自己的动效（`ui.Animate` 加上 `Enter` 和 `Exit` 样式）：

```go
ui.Current().SetTooltipStyle(s.Of(s.Radius(8), s.Background(s.Palette.Surface), s.TextColor(s.Palette.Text)))
```

`ui.TooltipBase(anchor, text, fn)` 为元素提供一个工具提示，每次显示时由 `fn` 以你自己的外观创建提示；`text` 仍向辅助技术描述该元素：

```go
ui.TooltipBase(save, "Save (⌘S)", func(tip ui.Element) {
	tip.Style(s.Direction(s.Horizontal), s.Gap(6), s.Padding(4, 8), s.Radius(8), s.Background(s.Palette.Surface))
	ui.Text("Save")
	ui.Text("⌘S").Style(s.TextColor(s.Palette.TextMuted))
})
```

在工具提示中说明原因的禁用按钮，用 `AccessDisabled` 代替 `Disabled` 来保留指针操作（见[辅助功能](accessibility.md#状态与可见性)）。

## 被截断的文本

`TooltipTruncated` 把元素的完整文本显示为它的提示，仅在布局截断它时显示：以“…”结尾的文本（`MaxLines`），或比其方框更宽的单行文本（`NoWrap`）。对于自身没有文本的元素，如按钮，提示是其中的文本：

```go
ui.Text(file.Name).Style(s.MaxLines(1)).TooltipTruncated()
ui.Button(title).Style(s.MaxWidth(160), s.NoWrap(true), s.Overflow(s.Clip)).TooltipTruncated()
```

`Element.Truncated()` 返回跟随同一情况的读取器，供以其他方式显示完整文本的视图使用（见[文本](text.md)）。在 `ui.Themed` 内打开的提示采用它的主题（见[样式](styling.md#视图局部的主题)）。

## 辅助功能

`Tooltip` 设置元素的无障碍描述，辅助技术会在名称之后读出它；浮动的提示以 `RoleTooltip` 渲染。
