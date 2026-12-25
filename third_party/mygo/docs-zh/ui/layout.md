# 布局

元素用 flexbox 以设备无关像素（DIP）布局它们的子元素。布局属性是 `style` 包（导入为 `s`）的样式属性：

```go
ui.Row().Style(s.Gap(8), s.Padding(12)).Children(func() {
	ui.Icon(folder)
	ui.Text("Documents").Style(s.Grow(1))
	ui.Text("12 items").Style(s.TextColor(s.Palette.TextMuted))
})
```

## 容器

- `ui.Column()` 把子元素从上到下堆叠，并在宽度方向拉伸它们（`s.Direction(s.Vertical)`、`s.Align(s.Stretch)`）。`ui.Box()` 也是一列。
- `ui.Row()` 把子元素并排放置，并在垂直方向居中（`s.Direction(s.Horizontal)`、`s.Align(s.Center)`）。
- `ui.Spacer()` 沿父元素的方向占据空闲空间（`s.Grow(1)`），把兄弟元素推开。
- `ui.Divider()` 横跨父元素的方向绘制一条 1 DIP 的线。
- `ui.ScrollView()` 垂直滚动它的子元素（`s.Overflow(s.Scroll)`、`s.Grow(1)`）。对于很长的集合，[`List`](list.md)、[`Table`](table.md)、[`Tree`](tree.md) 和 [`GridView`](grid-view.md) 只挂载视图中的行。

任何元素都可以在它的样式中设置 `s.Direction(s.Horizontal)` 或 `s.Direction(s.Vertical)`。`s.Reverse(true)` 让子元素反向排列：行从末端开始，列从底部开始，如同 CSS 的 `row-reverse` 和 `column-reverse`。此时 `Justify` 的 `s.Start` 是末端或底部。

## 尺寸

尺寸属性（`s.Width`、`s.Height`、`s.MinWidth`、`s.MaxWidth`、`s.MinHeight`、`s.MaxHeight`）接收 `s.Length`：

- 正数表示 DIP：`s.Width(240)`。
- `s.Width(0)` 设置为 0 DIP，与 `s.Px(0)` 相同。
- `s.Percent(p)` 取父元素内容盒子（有界时）的百分比。
- `s.Fill` 取父元素内容盒子的 100%。
- `s.Auto` 按元素的内容确定尺寸（默认值）。

```go
var card = s.Of(
	s.Width(s.Fill),
	s.MaxWidth(540),
	s.MinWidth(0),
)
```

- `Grow`（`float32`）让元素沿父元素的方向分得一份剩余空间，从零开始，类似 CSS 的 `flex: 1`。
- `Basis` 是元素沿父元素方向伸缩之前的起始尺寸，类似 CSS 的 `flex-basis`：`s.Basis(120)`，或父元素的 `s.Basis(s.Percent(50))`。
- `Shrink`（`float32`，未设置时为 1）是空间不足时元素按自身尺寸比例让出的份额，类似 CSS 的 `flex-shrink`。`s.NoShrink(true)` 与 `s.Shrink(0)` 相同，防止元素缩到比自身尺寸更小。
- 行的宽度容不下它的子元素时，子元素会收缩，但都不会窄于自己设定的 `Width` 或最宽的一个词，与 CSS 的 `min-width: auto` 相同：按钮的标签保持完整，文本在词与词之间换行，比可用空间还宽的词会溢出而不是被拆开。`MinWidth` 另行设定这个下限，`s.MinWidth(0)` 让元素可以缩到没有。不换行的文本（`NoWrap`）保持完整宽度；`SingleLine` 保持在一行的文本可以缩到没有，以省略号截断；`MaxLines` 截断的文本与换行的文本一样，保留最宽的一个词。
- 列的高度容不下它的子元素时，子元素会收缩，但都不会矮于内容的高度，除非它会伸展、滚动、裁剪或设定了 `MinHeight`。

边框和内边距包含在元素的 `Width` 和 `Height` 之内（`box-sizing: border-box`）。

`AspectRatio` 让高度等于宽度除以它，如同 CSS 的 `aspect-ratio`；父元素按内容确定元素宽度时（如列），宽度等于元素设定的 `Height` 乘以它：

```go
ui.Image(poster).Style(s.Width(s.Fill), s.AspectRatio(16.0/9))
```

## 间距

- `Padding`（`s.Edges`）设置元素边框以内、子元素周围的空间，用 `s.Pad` 构建：一个值表示四边相同（`s.Pad(12)`），两个值表示垂直和水平（`s.Pad(8, 16)`），四个值表示上、右、下、左（`s.Pad(8, 12, 8, 16)`）。`s.Pad(0)` 显式清除内边距。
- `Gap`（`float32`）设置子元素沿容器方向的间距、换行容器各行之间的间距，以及[网格](grid.md)的列和行之间的间距。`GapX` 和 `GapY` 分别在水平和垂直方向上覆盖它：行的 `GapX` 位于子元素之间，`GapY` 位于各行之间。
- `Margin`（`s.Edges`，同样用 `s.Pad` 构建）是元素边框以外的空间，父元素在它周围留出这片空间，与间距相加。某一边设为 `s.AutoMargin` 时，它占据这一边的剩余空间，如同 CSS 的 `margin: auto`：左外边距为 `s.AutoMargin` 时，元素和它之后的元素被推到行的末端。

```go
ui.Row().Style(s.Gap(8)).Children(func() {
	ui.Text("Inbox")
	ui.Button("Compose").Style(s.Margin(0, 0, 0, s.AutoMargin))
})
```

`Element.Dividers` 在行或列的每两个子元素之间画一条线，位于它们之间间距的中间（给它至少同样宽的 `Gap`），如同 CSS 的 `column-rule`；换行的行在每一行的子元素之间画线，[列表](list.md)在除最后一行外的每一行下方画线：

```go
ui.Row().Style(s.Gap(13)).Dividers(s.Rule{Width: 1, Color: s.Palette.Border})
```

## 换行

`s.Wrap(true)` 在子元素沿方向放不下时把它们换到更多行上，就像标签和小块那样。每行与其中最高的子元素一样高，子元素（`Grow`）在自己所在行的剩余空间中增长，`AlignContent` 在交叉方向上放置各行：`s.Start`（默认值）、`s.Center`、`s.End`、`s.Stretch`（各行分享剩余空间）或各种间隔方式。[标记字段](token-field.md)的小块就是这样换行的。`s.WrapReverse(true)` 让各行反向堆叠：行向上，列朝起始端。

```go
var tags = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.GapX(6), s.GapY(4))

ui.Row().Style(tags).Children(func() {
	ui.For(app.tags, func(t string) string { return t }, func(t string) {
		ui.Badge(t)
	})
})
```

## 对齐

一种对齐类型 `s.Align` 同时用于 `Align`、`Justify` 和 `AlignSelf`：

- **`Justify`** 沿容器的方向放置子元素：`s.Start`（默认值）、`s.Center`、`s.End`、`s.SpaceBetween`、`s.SpaceAround` 和 `s.SpaceEvenly`。
- **`Align`** 在容器方向的交叉方向上放置子元素：`s.Stretch`（列的默认值）、`s.Start`、`s.Center`（行的默认值）和 `s.End`。
- **`AlignSelf`** 为单个子元素覆盖父元素的 `Align`。
- **`s.Baseline`** 用作行或网格的 `Align` 或子元素的 `AlignSelf` 时，让子元素的第一行文本对齐，如同 CSS 的 `baseline`：大号数字旁的标签，或文本框旁的文本。没有文本的子元素用它第一个子元素的基线，或者它的底部，除非它声明了基线：`el.Baseline(y)` 把基线放在元素顶部下方 `y` DIP 处，例如文本旁的图标说明文本基线从它的哪里穿过（`sfsymbols.Symbol` 就是这样做的）。

```go
ui.Column().Style(
	s.Width(s.Fill),
	s.Height(s.Fill),
	s.Align(s.Center),
	s.Justify(s.Center),
	s.Gap(12),
).Children(func() {
	ui.Text("Welcome")
	ui.PrimaryButton("Continue").OnClick(next)
})
```

## 定位

`s.Position(s.Absolute)` 让元素脱离父元素的流，按 `Top`、`Right`、`Bottom` 和 `Left`（`s.Length`，从父元素的边缘量起）放置：

```go
ui.Box().Style(s.Width(44), s.Height(44), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
	ui.Icon(bell).Style(s.FontSize(24))
	ui.Badge("3").Style(s.Position(s.Absolute), s.Top(0), s.Right(0))
})
```

小于 0 的偏移把元素放到父元素边缘之外，如悬在角上的徽章：`s.Top(-6), s.Right(-6)`；`s.Offset(-6)` 是这样的 `s.Length`。

`Start` 和 `End` 从左边和右边放置它，从右到左时互换，优先于 `Left` 和 `Right`。从两边放置时，自动外边距（`s.AutoMargin`）占据两边之间剩下的空间：两边都是自动外边距时，它居中，如同 CSS。

在流中的元素上，`Top` 等属性把它从布局放置的位置移开，而不移动它的兄弟元素，如同 CSS 的相对定位：比如把徽标抬到文字上方一点。

`Attach` 同样让元素脱离流，把它的一个点放到父元素内边距盒子的一个点上，再由 `Top`、`Right`、`Bottom` 和 `Left` 从那里移动它：`s.Attach(at, self)`，锚点如 `s.AnchorTopRight` 和 `s.AnchorCenter`，或者随方向变化的 `s.AnchorTopEnd` 和 `s.AnchorStart`。

```go
// A badge centered on the top right corner of its parent.
ui.Badge("3").Style(s.Attach(s.AnchorTopRight, s.AnchorCenter))
```

`s.Position(s.Sticky)` 让元素留在流中，并在父元素显示期间把它固定在外层滚动容器之内，如同 CSS 的 `position: sticky`：`Top`、`Right`、`Bottom` 和 `Left`（或 `Start` 和 `End`）表示它离容器边缘多远。分区的标题停在列表顶部，它的行从下面滚过，直到下一个标题把它推开。粘性元素绘制在滚动的内容之上。

```go
ui.ScrollView().Children(func() {
	for _, day := range days {
		ui.Column().Children(func() {
			ui.Text(day.Title).Style(s.Position(s.Sticky), s.Top(0), s.Background(s.Palette.Background))
			for _, ev := range day.Events {
				eventRow(ev)
			}
		})
	}
})
```

兄弟元素按创建的顺序绘制，重叠处由后创建的先接收指针。`ZIndex` 决定元素在兄弟元素中的次序，如同 CSS 的 `z-index`：值越大，绘制得越靠上，也越先接收指针；负值绘制在兄弟元素之下，但仍在父元素的背景之上。布局、Tab 和辅助技术仍按树的顺序。

```go
// Stacked avatars, the first on top.
for i, u := range users {
	ui.Image(u.Avatar).Style(s.ZIndex(int16(len(users)-i)), s.Margin(0, 0, 0, -8))
}
```

## 溢出和可见性

- **`Overflow`** 控制超出盒子的子元素：`s.Visible`（默认值）、`s.Clip`（裁剪到盒子的圆角）、`s.ClipX` 和 `s.ClipY`（只在左右边缘，或只在上下边缘裁剪）、`s.Scroll`（垂直滚动）、`s.ScrollX`（水平滚动）和 `s.ScrollBoth`。在行中，横向裁剪或滚动的元素可以收缩到比内容更窄。
- **`s.Invisible(true)`** 隐藏元素及其子元素：它们保留空间，但不绘制，也不接收指针、焦点和辅助技术，如同 CSS 的 `visibility: hidden`。
- **`Element.Hidden(v)`** 在 `v`（`bool`、信号、记忆值或函数）为 true 时隐藏元素及其子元素：它不占空间、不绘制、不接收输入，并对辅助技术隐藏，同时保留它的状态、滚动位置和信号，供再次显示时使用。相比之下，`ui.Show` 每次条件翻转时都会挂载和销毁其分支的元素。

```go
ui.Column().Hidden(func() bool { return !showDetails.Get() }).Children(func() {
	ui.TextArea(notes)
})
```

要实时查看布局盒子、内边距和间距，打开[检查器](inspector.md#显示布局)并切换容器的布局叠加层，或者对元素调用 `Debug()`，勾出它和其中每个元素的轮廓，连同内边距和外边距。要为尺寸或位置的变化添加动画，见[动效](motion.md)。

## 网格

`Columns` 和 `Rows` 像 CSS grid 一样把子元素排成网格，轨道可以是 DIP、剩余空间的份额或内容：见[网格](grid.md)。

```go
var cards = s.Of(s.Columns(s.Repeat(3, s.Fr(1))), s.Gap(12))
```

## 从右到左

用 `.Logical()` 构建的 `Padding`、`Margin` 和 `Borders`，如 `s.Pad(0, 16, 0, 0).Logical()`，以右边为末端、左边为起始端：从右到左时，两边互换。`Start` 和 `End` 对定位也是如此，`Attach` 中以 `Start` 和 `End` 结尾的锚点同样如此。见[从右到左](right-to-left.md)。
