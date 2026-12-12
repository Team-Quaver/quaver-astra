# 过渡

<!-- preview transitions 230 -->

`ui.Animate` 为元素解析后样式的变化播放动画，无论变化来自会变化的属性、状态（`s.Hover`、`s.Pressed`、`s.Focused`、`s.Disabled`、`s.Checked`）、主题变化，还是布局移动。视图只声明各个元素应该在哪里；引擎在元素上保留动画轨道，并在绘制帧中推进它们，不会重新运行绑定或组件。

```go
var rowStyle = s.Of(
	s.Padding(8),
	s.Background(s.Palette.Surface),
	s.Hover(s.Background(s.Palette.SurfaceHover)),
	ui.Animate(&ui.Transition{Animation: ui.Snappy, Position: true, Colors: true, Opacity: true, Pose: true}),
	s.Enter(s.Opacity(0), s.Y(-8)),
	s.Exit(s.Opacity(0), s.X(24)),
)

ui.Column().Style(s.Gap(6)).Children(func() {
	ui.For(items, func(it Item) int { return it.ID }, func(it Item) {
		ui.Row().Style(rowStyle).Children(func() {
			ui.Text(it.Title).Style(s.Grow(1))
			ui.Button("Remove").OnClick(func() { remove(it.ID) })
		})
	})
})
```

添加的行平滑入场，移除的行离场时不再占用布局空间，其余的行滑到新的位置。

样式从不设置 `*ui.Transition` 或 `ContentTransition` 的应用，不会链接动画引擎。

## 动画

`ui.Transition` 接受一个 `ui.Animation`（为零值时使用 `ui.Smooth`）：

- **弹簧**（`Duration == 0`）：基于物理的弹簧，在中途改变目标时保留速度。使用内置的预设 `ui.Smooth`、`ui.Snappy` 和 `ui.Bouncy`，或配置 `ui.SpringOptions{Duration, Bounce}`（或物理参数 `Mass`、`Stiffness`、`Damping`，以及 `Precision`）。
- **曲线**（`Duration > 0`）：沿 `Ease` 运行 `Duration` 时长（为 nil 时用 `ui.EaseOut`；还有 `ui.Linear`、`ui.EaseIn`、`ui.EaseInOut`、`ui.Bounce(ease)` 和 `ui.CubicBezier(x1, y1, x2, y2)`）。
- **`Delay`**：让变化保持 `Delay` 时长，再开始朝新目标移动。
- **`Oklab`**：途中在 Oklab 而不是 sRGB 中混合颜色，使两种饱和颜色的中间色保持其亮度和饱和度。

```go
var (
	quickFade = &ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}}
	springy   = &ui.Transition{Animation: ui.Snappy}
	staggered = &ui.Transition{Animation: ui.Animation{Spring: ui.Snappy.Spring, Delay: 40 * time.Millisecond}}
)
```

## 哪些属性播放动画

`ui.Transition` 选择哪些属性播放动画：

```go
type Transition struct {
	Animation Animation
	Colors, Opacity, Radius, Shadow, Pose bool
	Position, Size                        bool
	Width, Height                         bool

	ExitDuration time.Duration
	ExitEase     Easing
	ExitDelay    time.Duration
	AfterExits   bool

	Match        any
	Fly          bool
	ScaleContent bool
}
```

- 一个布尔值都没有设置时，五个只影响绘制的属性都播放动画：`Colors`（背景、边框和文字颜色）、`Opacity`、`Radius`、`Shadow` 和 `Pose`。
- `Position` 在布局把元素移到父元素中的其他位置时让它滑过去（如 `ui.For` 的行重新排序）。随滚动的父元素一起移动不算位置变化。
- `Size` 为宽度和高度播放动画，在每个中间尺寸上布局元素的内容。用 `Width` 或 `Height` 代替它，则只为其中之一播放动画，如同 CSS 的 `transition-property` 只列出其中一个：另一个立即跟随布局，例如拖动容纳面板的分栏视图使其变高时，面板仍以弹簧展开。

`Position` 和 `Size`（以及 `Width` 或 `Height`）只有明确启用才会播放动画，调整窗口大小引起的变化从不播放动画。

```go
var (
	sidebarOpen = ui.NewSignal(true)
	sidebarTr   = &ui.Transition{Animation: ui.Snappy, Size: true}
)

ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
	ui.Column().Style(s.Dynamic(func() s.Attr {
		w := float32(56)
		if sidebarOpen.Get() {
			w = 240
		}
		return s.Of(s.Width(w), s.Overflow(s.Clip), ui.Animate(sidebarTr))
	})).Children(sidebar)
	ui.Column().Style(s.Grow(1)).Children(mainPane)
})
```

## 入场和离场（`Enter` 和 `Exit`）

元素首次出现时，`s.Enter` 合并到元素的样式之上作为起始状态；元素离开时（`ui.Show`、`ui.For`、`ui.Dynamic`，或关闭 `Dialog`、`Popover` 这类浮层），`s.Exit` 合并进来作为目标状态：

```go
var popupStyle = s.Of(
	s.Background(s.Palette.Surface),
	s.Radius(12),
	s.Padding(16),
	ui.Animate(&ui.Transition{Animation: ui.Snappy}),
	s.Enter(s.Opacity(0), s.Y(6), s.Scale(0.95)),
	s.Exit(s.Opacity(0), s.Y(6), s.Scale(0.95)),
)
```

只有当父元素在上一帧已经布局过时，元素才从 `Enter` 播放动画，因此一次性打开的页面或对话框不会让其中的每个后代都播放动画。元素离开时，在播放到 `Exit` 的动画期间仍会渲染，但不占用布局空间，不接收指针或键盘输入，并对辅助技术隐藏；`Dialog` 的背景遮罩会随其面板自动淡出。

离开中的元素在布局上的规则：

- **它不占空间。** 元素开始离开时，兄弟元素立即按它已不存在的情况布局：在那一帧移到它的位置（如果兄弟元素的 `Transition` 为 `Position` 设置了动画，则滑过去），而它仍画在最后一次布局的位置，随 `Exit` 在兄弟元素之上或之下移动。如果列表中离开的行应当一边离开一边推动其他行，就在这一行的 `Exit` 中设置 `Collapse`，让它在动画过程中逐渐交还空间。
- **只有带 `Exit` 和 `Transition` 的元素才会停留。** 没有它们的元素在被移除的那一帧就消失（离开中的元素内部的内容随它一起，按它显示的样子离开）。
- **`ChildExit` 只作用于有 `Exit` 的子元素。** 它替换子元素离开时前往的 `Exit`，而不决定子元素是否以动画离开：没有 `Exit` 和 `Transition` 的子元素，在 `ChildExit` 下和别处一样立即消失。

- `Enter` 或 `Exit` 中的 `s.Collapse` 沿父元素的方向收走元素占用的空间，其内容被裁剪而不是缩小布局，因此元素展开入场、折叠离场，并推动兄弟元素；作为会变化的样式，它可以打开和关闭面板。
- `s.Blur` 按指定的 DIP 数模糊元素及其内部内容，用于穿过模糊的 `Enter` 或 `Exit`。元素先渲染到一个图层，再连同其 `Pose` 和 `Opacity` 模糊绘制，因此它在姿态所放的位置一边淡入一边变清晰：

  ```go
  var toastStyle = s.Of(
  	s.Background(s.Palette.Surface),
  	s.Padding(12),
  	ui.Animate(&ui.Transition{Animation: ui.Smooth}),
  	s.Enter(s.Opacity(0), s.Blur(8)),
  	s.Exit(s.Opacity(0), s.Blur(8), s.TranslatePercent(0, 20)),
  )
  ```
- `ExitDuration`、`ExitEase` 和 `ExitDelay` 为离场单独设定时间，与入场分开（`ExitDelay` 为负时不等待动画的 `Delay`）。
- `AfterExits` 让兄弟元素离开期间出现的元素先等待：它在看不见的情况下占好位置，等兄弟元素离开后再入场，因此父元素每次只显示一个。
- `Element.ChildExit(v)` 让离开元素的子元素前往 `v`，而不是它们自己的 `Exit`，用于只有在离开时才知道去向的情况：

```go
ui.Box().ChildExit(s.Dynamic(func() s.Attr {
	return s.Of(s.Opacity(0), s.X(-40*dir.Get()))
})).Children(step)
```

`For` 中某一行离开期间，若它的键又回来了，它会从当前显示的位置返回，再移到自己的位置。

## 共享元素（`Match`）

`Match` 让元素拥有一个与另一个元素共享的身份，如网格中照片的缩略图和详情视图中的照片：带 `Match` 的元素出现时，若上一帧有一个 `Match` 相等的元素显示过，它就从那里出现，从那个元素的方框、以那个元素的外观开始，即使它们属于不同的父元素。两者都设置 `Fly` 时，新元素在旧元素之上淡入，旧元素随之移动并淡出；`ScaleContent` 通过缩放只布局一次的元素来表现尺寸变化，使其文本保持原来的分行。用你自己的类型作为身份，以免与其他身份冲突。设置了 `PageMatch` 的[路由器](navigation.md)让各页面的元素可以匹配。

## 内容过渡

`Element.ContentTransition` 为元素所显示内容的变化播放动画：`ui.Text`、`ui.Textf` 或 `ui.Spans` 的字符串，`ui.Icon` 的 SVG，`ui.Image` 的图片。默认情况下，旧文本交叉淡化为新文本；设置 `Numeric: true` 时，只有变化的字符向上或向下滚动，未变化的数字保持不动：

```go
ui.Textf("%d", count).
	Style(s.FontSize(32), s.FontWeight(s.Bold)).
	ContentTransition(ui.ContentTransition{Numeric: true, Animation: ui.Snappy})
```

设置 `Morph: true` 时，新旧文本共有的字符从原来的位置移动到新的位置，同时放大或缩小到新的字号、过渡到新的颜色；只属于旧文本的字符淡出，只属于新文本的字符淡入，就像 Keynote 按字符进行的神奇移动。`RichText` 里的文本改变文字时，它也会变形，`ui.Spans` 的段落同样如此，其字符过渡到各自文本段的颜色，下划线和高亮则淡入淡出：

```go
ui.Text(func() string {
	if expanded.Get() {
		return "Daily deals"
	}
	return "Deals"
}).ContentTransition(ui.ContentTransition{Morph: true, Animation: ui.Snappy})
```

同时带 `Match` 和 `Morph` 的文本，出现在另一个带相同 `Match` 和 `Morph` 的文本显示过的位置时，会在它的方框从那个文本的方框出发的同时，从那个文本的字符变形而来：卡片的标题逐个字母地变成详情页的大标题。即使设置了 `Fly`，它也不会整体淡入，淡入的是它的字符。

给 `Icon` 或 `Image` 传入函数、信号或 memo 时，它会跟随其变化。设置 `ContentTransition` 后，旧图标缩小消失、新图标放大出现，就像 SwiftUI 的替换符号效果；图像则是旧图片淡出、新图片淡入：

```go
ui.Icon(func() *ui.SVG {
	if playing.Get() {
		return pauseIcon
	}
	return playIcon
}).ContentTransition(ui.ContentTransition{Animation: ui.Snappy})

ui.Image(func() ui.ImageSource { return photos[shown.Get()] }).
	Fit(ui.Cover).
	ContentTransition(ui.ContentTransition{})
```

除非样式指定了尺寸，图像采用它所显示图片的尺寸。改变内容只运行提供它的那个绑定：过渡的各帧只做绘制，不布局任何东西。

## 减少动效

桌面要求减少动效时（`c.Preferences().ReduceMotion`，测试中为 `tt.SetReduceMotion(true)`），`Pose`、`Position` 和 `Size` 立即跳到目标，`ContentTransition` 以交叉淡化代替滚动、变形或图标的缩放。`Colors`、`Opacity`、`Radius` 和 `Shadow` 仍平滑地播放动画，让淡入淡出在原地进行。只有轨道在移动时才请求帧。

`c.DisableAnimations()` 让下一帧之前所做的变化立即到达目标，过渡、路由器页面等全部如此：用于不应表现为动效的变化，如恢复窗口的状态。

## 元素是否在移动

`Element.Transitioning()` 返回一个读取器，表示在窗口的上一帧中，元素的过渡或其 `Draggable` 的弹簧是否在移动它、改变它的颜色或姿态。它在让元素开始移动或停下的那一帧之后改变，例如分页器只在页面的弹簧到达后才确定页面：

```go
moving := page.Transitioning()
ui.Watch(moving.Get, func(on, _ bool) {
	if !on {
		settle()
	}
})
```
