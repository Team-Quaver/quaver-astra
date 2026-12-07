# 网格

<!-- preview grid 260 -->

样式设置了 `s.Columns`（或 `s.Rows`）的元素会像 CSS grid 一样把子元素排成网格：子元素逐行填入单元格，网格按需添加行。`s.Repeat(3, s.Fr(1))` 创建三个等宽列；`s.Tracks` 逐个设置轨道，例如 `s.Fixed(220)` DIP、占其他轨道剩余空间一份的 `s.Fr(1)`，或与内容一样宽的 `s.FitContent()`：

```go
var (
	photos = s.Of(s.Columns(s.Repeat(3, s.Fr(1))), s.Gap(12))
	form   = s.Of(s.Columns(s.Tracks(s.FitContent(), s.Fr(1))), s.GapX(16), s.GapY(8))
	title  = s.Of(s.FontWeight(s.Bold), s.ColumnSpan(-1)) // across every column
	bioBox = s.RowSpan(2)
)

ui.Box().Style(photos).Children(func() {
	ui.For(app.photos, func(p Photo) int { return p.ID }, func(p Photo) {
		ui.Image(p.Thumb).Style(s.Height(96), s.Radius(8))
	})
})

ui.Box().Style(form).Children(func() {
	ui.Text("Profile").Style(title)
	ui.Text("Email")
	ui.TextInput(app.email).Label("Email")
	ui.Text("Bio")
	ui.TextArea(app.bio).Label("Bio").Style(bioBox)
})
```

轨道是值：相同的轨道生成相同的 `s.TrackList`，因此从绑定中返回 `s.Repeat(n, s.Fr(1))` 的样式只在 `n` 变化时才重新布局网格。

## 最小尺寸

`Fr` 轨道会共享空间，即使内容更宽，如同 CSS 的 `minmax(0, 1fr)`。`Min` 给轨道一个最小尺寸，如同 CSS 的 `minmax(240px, 1fr)`：主窗格旁的侧列保持可读的宽度，宁可让网格溢出它的盒子（由外围的滚动容器滚动），也不挤压窗格。若某个 `Fr` 轨道分到的空间会更少，它就保持最小值，其余 `Fr` 轨道再分配剩下的空间。`MinContent` 让 `Fr` 轨道不小于子元素的内容，即它们的 min-content 宽度和 `MinWidth`（行则是高度），如同 CSS 的普通 `1fr`，即 `minmax(auto, 1fr)`：例如工具栏的标签列会占用剩余空间，但绝不会窄于标签中最长的词或它的 `MinWidth`。

```go
var (
	panes   = s.Columns(s.Tracks(s.Fr(1).Min(240), s.Fixed(320)))
	toolbar = s.Of(s.Columns(s.Tracks(s.Fr(1).MinContent(), s.FitContent())), s.GapX(8))
)
```

跨越多个 `MinContent` 轨道的子元素会按各轨道的因子比例将它们加宽，与 CSS 相同；没有 `MinContent` 的 `Fr` 轨道或 `Fixed` 轨道不参与这种分配。

## 放置子元素

`ColumnSpan` 和 `RowSpan` 让子元素跨越轨道，负的跨度表示一直跨到最后一个轨道；`ColumnStart` 和 `RowStart` 把它放在指定的列和行中，从 1 开始计数。`Rows` 设置最前面的几行，`Fr` 让它们共享网格的高度；网格添加的行适应其内容。`s.Position(s.Absolute)` 的子元素从网格的边缘定位，与在任何元素中一样。

## 子元素的尺寸

子元素的百分比，如 `s.Width(s.Fill)` 和 `s.Percent(50)`，相对于它的单元格（即它跨越的轨道），而不是相对于网格，与 CSS 中一样。`s.FitContent()` 轨道会按这类子元素的内容确定尺寸，如同它没有设置尺寸；随后子元素取得该轨道中的一份空间。

## 对齐

除非 `JustifyItems`（水平）和 `Align`（垂直）另有说明，或对某一个子元素用 `JustifySelf` 和 `AlignSelf`，子元素会拉伸填满它们的单元格。适应内容的轨道会共享剩余空间，除非由 `Justify`（列）或 `AlignContent`（行）另行放置：`s.Start`、`s.Center`、`s.End`、`s.SpaceBetween`……

`s.Baseline` 用作 `Align` 或 `AlignSelf` 时，让同一行中子元素的第一行文本对齐，和在弹性布局的行中一样：这一行的高度足以容纳对齐后的子元素，跨越多行的子元素放在起始处。

子元素的 `Margin` 让它与单元格的边缘保持距离，并计入适应内容的轨道。自动外边距（`s.AutoMargin`）像 CSS 一样，在对齐之前占据单元格中剩余的空间：两侧都是自动外边距时子元素居中，只有一侧时把它推到另一侧。

```go
ui.Box().Style(s.Columns(s.Repeat(2, s.FitContent())), s.Align(s.Baseline), s.GapX(8)).Children(func() {
	ui.Text("42").Style(s.FontSize(40))
	ui.Text("points").Style(s.Margin(0, 0, 0, 4))
})
```

## 网格自身的尺寸

没有 `s.Height` 的网格与它的行一样高，行适应其内容，`Fr` 行则按内容所需。在行或列中测量时，有 `Fr` 列的网格取得给它的宽度，与 `s.Width(s.Fill)` 的子元素一样；所有列都适应内容或都是 `Fixed` 时，则取各列的宽度之和。

网格中的变化只布局必要的部分：网格和变化的子元素，只有该子元素会重新测量；除非这个变化移动了轨道（适应内容的列变宽，它旁边的子元素会按新的宽度重新测量）。[检查器](inspector.md)的布局叠加层会显示网格的轨道（带编号）和间距。

网格会构建它的所有子元素。对于项很多的网格，若只想构建显示出来的项，用[网格视图](grid-view.md)；对于控件旁的标签，用[表单](form.md)。
