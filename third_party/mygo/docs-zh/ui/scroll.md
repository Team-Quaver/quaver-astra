# 滚动视图

<!-- preview scroll 280 -->

`ui.ScrollView` 创建一个纵向滚动其子元素的容器（它的基础样式为 `s.Of(s.Overflow(s.Scroll), s.Grow(1))`，角色为 `ui.RoleScroll`）：

```go
ui.ScrollView().Style(s.Padding(16), s.Gap(12)).Children(func() {
	ui.For(posts, func(p Post) int { return p.ID }, func(p Post) {
		post(p)
	})
})
```

要横向滚动或双向滚动，在 `ui.Row`、`ui.Column` 或 `ui.Box` 上设置 `s.Overflow(s.ScrollX)` 或 `s.Overflow(s.ScrollBoth)`：

```go
ui.Row().Style(s.Overflow(s.ScrollX), s.Gap(12), s.Padding(16)).Children(func() {
	ui.For(cards, func(c Card) int { return c.ID }, func(c Card) {
		cardView(c)
	})
})

ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.ScrollBoth)).Children(canvasContent)
```

子元素以百分比给出的 `MinWidth`、`MaxWidth`、`MinHeight` 和 `MaxHeight` 取滚动容器内容盒子的百分比，即内边距以内显示出来的部分，与 CSS 相同：`s.MinWidth(s.Percent(100))` 和 `s.MinHeight(s.Percent(100))` 让子元素至少与视图一样大，内容更大时则随内容变大，比如放大的图片在小于视图时居中，大于视图后可以滚动：

```go
ui.ScrollView().Style(s.Grow(1), s.Overflow(s.ScrollBoth)).Children(func() {
	ui.Box().Style(s.MinWidth(s.Percent(100)), s.MinHeight(s.Percent(100)),
		s.Align(s.Center), s.Justify(s.Center), s.Padding(16)).Children(func() {
		ui.Image(photo).Style(s.Width(func() float32 { return w * zoom.Get() }),
			s.Height(func() float32 { return h * zoom.Get() }), s.NoShrink(true))
	})
})
```

沿滚动方向，子元素自身以百分比给出的 `Width` 和 `Height`（包括 `s.Fill`）以及它的 `Grow` 让它保持内容的大小，由视图滚动浏览；在与滚动方向垂直的方向上，百分比取视图的百分比。CSS 会让 `height: 100%` 的子元素与视图等高，并滚动浏览溢出它的内容；MyGo 的滚动视图滚动浏览的是子元素的盒子，所以滚动的是与内容等高的子元素。

图片适配给它的空间，或在其中放大并滚动，需要知道这个空间的尺寸：在滚动视图的子元素（至少与视图一样大，`s.MinWidth(s.Percent(100))`）上放一个 Placer，它在布局时得知这个尺寸，首帧如此，空间变化时也如此，并把显示所用的缩放比例写进一个信号（`Placer` 见[自定义控件](custom-widgets.md)）：

```go
type fit struct {
	nw, nh, pad float32        // the picture's size, and the room around it
	zoom        func() float32 // 0: fitted, up to its own size
	shown       *ui.Signal[float32]
	pic         *ui.Element
}

// As large as the zoomed picture; fitted, the view's size.
func (f fit) ContentSize() (float32, float32) {
	if z := ui.Untrack(f.zoom); z > 0 {
		return f.nw*z + 2*f.pad, f.nh*z + 2*f.pad
	}
	return 0, 0
}

func (f fit) Place(w, h float32) {
	sc := ui.Untrack(f.zoom)
	if sc == 0 {
		sc = min(1, (w-2*f.pad)/f.nw, (h-2*f.pad)/f.nh)
	}
	pw, ph := f.nw*sc, f.nh*sc
	f.pic.Place((w-pw)/2, (h-ph)/2, pw, ph)
	f.shown.Set(sc)
}

ui.ScrollView().Style(s.Grow(1), s.Overflow(s.ScrollBoth)).Children(func() {
	content := ui.Box().Style(s.MinWidth(s.Percent(100)), s.MinHeight(s.Percent(100)))
	content.Placer(fit{nw: w, nh: h, pad: 16, zoom: zoom.Get, shown: shown, pic: &pic})
	content.Children(func() { pic = ui.Image(photo).Style(s.Width(s.Fill), s.Height(s.Fill)) })
	ui.Watch(zoom.Get, func(_, _ float32) { content.Relayout() })
})
```

滚动容器响应鼠标滚轮（每格 40 DIP；按住 Shift 横向滚动）、触控板（精确的 DIP 增量）和触摸屏（锁定轴向的平移、甩动减速，以及 iOS 上的越界回弹和 Android 上的越界退让）。滚动期间按整设备像素移动的未变化子元素会平移并重放已绘制的操作，而不重新绘制。

对滚动容器（纵向、横向或双向）或虚拟[列表](list.md)调用 `AlwaysBounce()` 后，即使内容没填满容器，手指也能沿其滚动方向把内容拖出边界。内容在 iOS 上回弹，在 Android 上拉伸。在不支持越界滚动的平台上，这个选项没有效果，内容较短的内层容器仍把拖动交给父容器。

键盘像浏览器滚动页面那样滚动它们：方向键每次一行（40 DIP），Page Up、Page Down、空格和 Shift+空格每次一页减去一行，Home 和 End（macOS 上还有 Cmd+上和 Cmd+下）滚到顶部和底部。焦点和快捷键都没有处理的按键交给焦点外层能朝那个方向滚动的最内层容器；没有容器包含焦点时，交给指针下方的容器。文本输入框把这些按键留给自己的光标；链接只响应 Enter，空格用来滚动。

给滚动容器一个有界的尺寸，或设置 `s.Grow(1)`（`ui.ScrollView` 的默认值）。对于很长的行或条目集合，使用虚拟化的[列表](list.md)、[表格](table.md)、[树](tree.md)或[网格视图](grid-view.md)，它们只为视口中的条目创建元素。

## 滚动到可见

移动键盘焦点时，外层的滚动容器会自动滚动以显示获得焦点的元素（获得焦点的 `TextInput` 或 `TextInputClient` 会显示其光标）。

要在处理器或 effect 中把某个元素或它的一个子矩形滚动到可见，调用 `Element.Reveal(r)`：

```go
var match ui.Element
ui.Text(line).Ref(&match)

// Scroll ancestor scroll containers just enough to show match's box:
b := match.Bounds()
match.Reveal(ui.Rect{W: b.W, H: b.H})
```

`r` 相对于元素的盒子，因此很高的控件（如代码编辑器或文稿视图）可以让某一行或光标矩形可见。虚拟化列表还提供 `ListElement.ScrollTo`、`ListElement.ScrollBy` 和 `ListElement.Reveal`。给定 `Animation` 时，`ListElement.ScrollTo`（以及 `GridElement.ScrollTo`）平滑滚动到那一行：先滚到已知高度算出的位置，尚未测量的行按估计计算，滚动结束时这一行落到准确的位置：

```go
list.ScrollTo(0, s.Start, ui.Smooth) // back to the top
```

`Element.ScrollIntoView` 滚动元素周围的容器，在其姿态显示它的位置上让它可见，按 `Align` 对齐（`s.Start` 位于容器顶部，`s.Center` 位于中间，`s.End` 位于底部，或滚动最少距离以完整显示它），给定 `Animation` 时平滑滚动：

```go
row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center, Animation: &ui.Smooth})
```

`NearestContainer` 只滚动元素外层最内侧的滚动容器，与 Web 的 `container: "nearest"` 一样，因此搜索面板可以显示匹配项，而不移动它外面的页面。外层容器保持原位，即使最内层容器没有可滚动的内容也是如此，并且外层容器仍可能裁剪该元素：

```go
hit.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center, NearestContainer: true})
```

## 用代码滚动

`Element.ScrollTo(x, y)` 把滚动容器滚动到其内容中的 `(x, y)`：立即滚动，或在给定动画时平滑滚动，期间的帧只做绘制。滚轮、手指或另一次 `ScrollTo` 会接管进行中的滚动；桌面要求减少动效时，立即滚动：

```go
var feed ui.Element
ui.ScrollView().Ref(&feed).Children(posts)

ui.Button("Back to top").OnClick(func() { feed.ScrollTo(0, 0, ui.Smooth) })
```

在 [List](list.md) 或 [GridView](grid-view.md) 上，`y` 是已知的行高算出的向下距离，同样可以平滑滚动。在 [TextArea](text-input.md#滚动文本) 上，它滚动文本，不移动光标。

## 保持位置

`ui.ScrollState` 记录滚动容器（`ScrollView`、`List`、`GridView`，或任何 `Overflow` 会滚动的元素）显示内容的位置，用 `Element.TrackScroll` 绑定。它的读取是响应式的：`X()`、`Y()`、`MaxX()` 和 `MaxY()` 在每一帧显示后跟随用户的滚动，`Scrolling()` 表示带动画的 `ScrollTo` 是否正在进行。`ScrollTo(x, y, a...)` 在容器布局后滚动它；`math.MaxFloat32` 表示末端。从右到左时，`X()` 从右边的起始端算起。

```go
feed := ui.NewScrollState()

ui.ScrollView().TrackScroll(feed).Children(posts)
ui.Show(func() bool { return feed.Y() > 400 }, func() {
	ui.Button("Back to top").OnClick(func() { feed.ScrollTo(0, 0, ui.Smooth) })
})
```

状态比容器活得更久：绑定到另一个容器时，比如再次显示的页面，它会把容器滚动到上一个容器所在的位置。每个页面保留一个：

```go
pages := map[string]*ui.ScrollState{}
ui.Dynamic(func() {
	name := current.Get()
	if pages[name] == nil {
		pages[name] = ui.NewScrollState()
	}
	ui.ScrollView().TrackScroll(pages[name]).Children(pageView(name))
})
```

## 跟随末端

`Element.FollowEnd` 让滚动容器在显示末端时，随着内容变多或容器变矮，始终让末端留在视野中，就像聊天或日志那样：在内容变化的同一帧里完成，不会有一帧显示内容被挪动。它从末端开始；滚离末端就不再跟随，滚回末端又会重新跟随。[List](list.md) 用 `ListElement.FollowEnd` 做同样的事。

```go
ui.ScrollView().FollowEnd().Children(func() {
	ui.For(lines.Get, key, line)
})
```

## 粘性元素

`s.Position(s.Sticky)` 的元素留在流中，在父元素显示期间被固定在外层的滚动容器之内：分区的标题停在顶部，它的行从下面滚过（见[布局](layout.md#定位)）。

## 吸附

`Element.ScrollSnap` 让滚动容器停在其中元素用 `s.SnapAlign`（只作用于一个轴时用 `SnapAlignX` 和 `SnapAlignY`）标记的位置，如同 CSS 的 `scroll-snap-type` 和 `scroll-snap-align`：元素的 `s.Start`、`s.Center` 或 `s.End` 与容器内边距以内的内容盒子对齐的位置。

- `s.SnapMandatory` 总是停在某个位置：滚轮的一格、滚动按键和在滚动条轨道上的按下会前进到那个方向的下一个位置；触控板、手指和拖动的滑块在停稳或松开后滑到最近的位置。
- `s.SnapProximity` 只在滚动停在离某个位置不到视图三分之一的地方时才停到那里。
- `s.SnapPaged` 像 `s.SnapMandatory` 一样总是停在某个位置，而手指一次只前进一个位置，如同分页器（UIScrollView 的 `isPagingEnabled`、Android 的 `PagerSnapHelper`）：无论多快，一次轻扫都前进到那个方向的下一个位置，静止后松开的手指则停到最近的位置。适合一次滑动一张的照片或故事轮播。滚轮和触控板的滚动与 `s.SnapMandatory` 相同。

```go
ui.Row().ScrollSnap(s.SnapMandatory).Style(s.Overflow(s.ScrollX), s.Gap(12), s.Padding(16)).Children(func() {
	ui.For(cards, func(c Card) int { return c.ID }, func(c Card) {
		cardView(c).Style(s.SnapAlign(s.Start))
	})
})
```

比视图大的元素在填满视图的任何地方都可以停下。停在某个元素时，布局移动它，比如窗口改变尺寸，容器仍停在它那里；应用滚动容器时（`ScrollTo`、`ScrollState`），容器停在那里不动。滚动到可见的元素（`ScrollIntoView`，或焦点移到它）对齐到它的位置，或者外层标记了位置的元素的位置，不论 `Align` 要求什么。`List` 停在它的行的位置。桌面要求减少动效时，立即停下。

`Element.InView` 跟随元素是否显示在周围的容器中，用来在它接近时加载它要显示的内容，或在它滚动进入视口时让它入场（见[动效](motion.md#进入视图和滚动)）。

## 下拉刷新

在触摸屏上，`Element.PullToRefresh` 为纵向滚动容器添加下拉刷新：

```go
refreshing := ui.NewSignal(false)
c := ui.Current()

ui.ScrollView().PullToRefresh(refreshing, func() {
	go func() {
		got := fetchFeed()
		c.Post(func() {
			items.Set(got)
			refreshing.Set(false)
		})
	}()
}).Children(feed)
```

下拉越过顶部时，`refreshing` 被设为 true，显示旋转的指示器并运行回调；把 `refreshing` 设回 false 会收起指示器。

## 自定义滚动处理

自己滚动内容的元素，如终端、代码编辑器或可平移的图表，可以用 `Element.OnScroll` 在外层滚动容器之前截获滚轮和触控板输入，以及触摸屏上手指的滑动：

```go
ui.Box().Style(s.Grow(1)).OnScroll(func(ev ui.ScrollEvent) bool {
	dx, dy := ev.Distance() // DIPs (converts wheel lines using 40 DIPs/line)
	pan(dx, dy)
	return true // consumed; return false to pass to ancestor scroll containers
})
```

`ui.ScrollEvent` 带有 `X`、`Y`（相对于元素的指针坐标）、`DX`、`DY`、`Precise`、`Momentum` 和 `Mods`。

同时带有 `OnPointer` 的元素——接受文本输入的除外，手指在其上平移并长按选择——在 `Element.DragWhere` 说明的位置、沿 `Element.DragAxis` 认领的轴跟随手指；一个轴也不认领时，只在周围没有可滚动的内容时才跟随（见[触摸屏](input.md#触摸屏)）。

对于放在 `ScrollView` 中的自定义虚拟化控件（如全高的编辑器），`Element.Placer` 与 `Element.Shown()` 配合使用，可在外层滚动视图移动时只重新放置可见的部分。

## 滚动条

内容溢出的滚动容器在指针位于其上、拖动滑块或滚动期间短暂显示滚动条（停止滚动后淡出，启用 `ReduceMotion` 时立即隐藏）；当桌面偏好始终显示滚动条（`Preferences.AlwaysShowScrollbars`）时，滚动条在静止状态下也会保持可见：12 DIP 宽的滚动条中一个 6 DIP 宽的圆角滑块，两端各留 2 DIP，颜色为 `Theme.Scrollbar`（`s.Palette.Scrollbar`），拖动时朝视图方向变宽。拖动滑块会滚动内容，在轨道上按下会朝按下的方向翻页；指针在滚动条上时光标是箭头，滚动条以外的地方不接收点击。在触摸屏上，细的指示器在滚动时出现，空闲时淡出。

`ui.ScrollbarStyle` 设置它们的样式：滚动条（`TrackWidth`）和滑块（`ThumbWidth`）的宽度、`Radius` 或 `Square` 的角、`Flush` 的两端、滑块的最短长度（`MinLength`）、滑块占轨道内长的最大比例（`MaxLengthRatio`，取值 `(0, 1]`，`0` 表示不限制，`1` 可覆盖主题上限恢复不限制），以及 `Track` 的颜色和滑块静止（`Thumb`）、悬停（`Hover`）和拖动（`Active`）时的颜色。为零的字段跟随主题。在主题中设置它，作用于应用的每个滚动条（`Theme.ScrollbarStyle`，`Theme.ScrollbarWidth` 是滑块的宽度），或者设置在某个容器上：

```go
// As VS Code's editor: a 14 DIP square thumb in a 14 DIP bar, flush with
// its ends.
t.ScrollbarStyle = ui.ScrollbarStyle{
	TrackWidth: 14, ThumbWidth: 14, Square: true, Flush: true, MinLength: 20,
	Thumb:  s.RGBA(121, 121, 121, 0.4),
	Hover:  s.RGBA(100, 100, 100, 0.7),
	Active: s.RGBA(191, 191, 191, 0.4),
}
```

容器自己的滚动条：

- `Element.ScrollbarStyle(st)` 设置它们的样式。
- `Element.ScrollbarInsets(s.Pad(64, 0, 0, 0))` 让它们避开覆盖在容器边缘上的东西，比如顶部的工具栏。
- `Element.Scrollbars(false)` 隐藏它们，`Element.ScrollbarAxes(horizontal, vertical)` 只显示其中一个；容器仍可滚动。
- `Element.KeepScrollbars(true)` 在内容溢出时一直显示它们，不论指针在哪里。

从右到左时，垂直滚动条沿左边缘。容器被裁剪得比自身盒子更矮时（例如高出视口的宽表格或代码块），横向滚动条停在可见部分的底部，拖动时仍映射整条轨道。

自己滚动的视图，如代码编辑器或终端，用 `ui.Scrollbar` 和 `Painter.Scrollbar` 画出同样的滚动条：给出滚动条的盒子、视图和内容的长度以及偏移，单位不限。`Scrollbar.Thumb` 和 `OffsetAt` 把对滑块的拖动换算成偏移：

```go
bar := ui.Scrollbar{Box: r, View: viewH, Content: contentH, Offset: scrollY}
if hovered || dragging {
	p.Scrollbar(bar, ui.ScrollbarState{Hovered: hovered, Dragging: dragging})
}
```

## 辅助功能

`ui.ScrollView` 的角色是 `ui.RoleScroll`；辅助技术看到一个滚动区域，并能把其中的元素滚动到可见。
