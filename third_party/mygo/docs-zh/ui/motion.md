# 动效

<!-- preview motion 220 -->

MyGo 中的动效位于视图之下。你不必每帧在 Go 中读取动画中的数值，而是描述目标样式（通过交互状态、信号绑定，或 `Enter` 和 `Exit`），并用 `ui.Animate` 给出一个 `*ui.Transition`。过渡运行期间，引擎推进它保留的轨道并重绘（只有 `Size` 动画时才布局），不运行绑定或组件。不使用 `Transition` 或 `ContentTransition` 的应用不会链接任何动效引擎代码。

```go
var card = s.Of(
	s.Width(140),
	s.Height(80),
	s.Radius(12),
	s.Background(s.Palette.Surface),
	s.Hover(s.Background(s.Palette.SurfaceHover), s.Y(-4), s.Scale(1.02)),
	ui.Animate(&ui.Transition{Animation: ui.Snappy}),
)

ui.Box().Style(card).OnClick(open)
```

## 过渡

`ui.Animate` 接收一个 `*ui.Transition`：

```go
type Transition struct {
	Animation Animation
	Colors, Opacity, Radius, Shadow, Pose bool
	Position, Size                        bool
	ClipInset                             bool
}
```

元素解析后的样式变化时，无论来自状态（`s.Hover`、`s.Pressed`、`s.Focused`、`s.Disabled`、`s.Checked`）、会变化的属性还是主题切换，`Transition` 都会把变化的属性从元素当前显示的值动画到新的目标：

- 没有设置任何属性标志时，`Transition` 为每个只影响绘制的属性添加动画：`Colors`（背景、边框和文本颜色）、`Opacity`、`Radius`（`Radius` 和 `Corners` 的每个角）、`Shadow`（`Shadow` 和 `Shadows`，逐个阴影过渡，缺少的阴影从透明来或变为透明）、`ClipInset` 和 `Pose`。
- `ClipInset: true` 把 `s.ClipInset` 的变化做成揭开元素的擦除动画：在两个都用 DIP 或都用百分比的内缩之间，或者从无内缩开始、到无内缩结束。
- 设置一个或多个标志会把过渡限制在这些属性上。
- `Position: true` 让元素从它在父元素中的旧位置滑到新的布局位置（例如 `ui.For` 中重新排序的行），无需每帧布局。
- `Size: true` 为宽度和高度的变化添加动画，在每个中间尺寸下布局元素的内容。
- 窗口尺寸变化引起的改变没有动画。

## 动画：弹簧和曲线

`ui.Animation` 配置过渡如何移向目标：

- **弹簧**（`Duration == 0` 时）：零值 `Animation` 是 `ui.Smooth`（无过冲）；`ui.Snappy` 带轻微回弹（`0.15`），`ui.Bouncy` 带明显回弹（`0.3`）。弹簧以解析方式求解，中途改变目标时保留速度，因此在运动中途反向会平滑转向，而不是戛然而止。
- **曲线**（`Duration > 0` 时）：在 `Duration` 内沿 `Ease`（为 nil 时为 `ui.EaseOut`）移动。内置缓动有 `ui.Linear`、`ui.EaseIn`、`ui.EaseOut`、`ui.EaseInOut`、`ui.Bounce(ease)`、`ui.CubicBezier(x1, y1, x2, y2)`，也可以是任何 `func(t float32) float32`。
- **`Delay`** 在移向新目标之前等待。

`ui.SpringOptions` 可以从感知上用 `Duration`（为零时 500 ms）和 `Bounce`（从 -1 到 1）描述弹簧，也可以从物理上用 `Mass`、`Stiffness` 和 `Damping`（以及 `Precision`，默认为 `0.001`）描述：

```go
gentle := ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: 0.1}}
stiff := ui.Animation{Spring: ui.SpringOptions{Stiffness: 400, Damping: 30}}
fade := ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseInOut}
```

弹簧的 `Duration` 是它的**周期**，与 SwiftUI 的 `duration` 相同：弹簧在没有阻尼时摆动一次所需的时间，而不是它静止下来所需的时间。`Bounce` 为 0 的弹簧大约在 `Duration` 的四分之三处走完 95% 的路程，在约 `Duration` 处走完 99%，之后慢慢走完剩下的部分，约在 `Duration` 的一倍半时静止（`SettleTime()` 给出具体时刻）。因此 300 ms 的弹簧比 300 ms 的缓入缓出曲线更快，后者在 150 ms 时才走到一半；弹簧的 `Duration` 要按看起来的效果来选，而不是照搬曲线的时长。

`SpringOptions.Progress(t)` 和 `SpringOptions.SettleTime()` 直接计算弹簧（例如逐帧渲染视频时）。

## 姿态

`s.Pose`（及其各部分 `s.X`、`s.Scale`、`s.Rotate` 等）在布局之后移动、缩放和旋转元素：兄弟元素留在布局安排的位置，命中测试跟随摆出姿态的元素。

- `X`、`Y`：以 DIP 为单位的平移。
- `XPercent`、`YPercent`：以元素自身宽度和高度的百分比表示的平移。
- `Scale`：等比缩放（`0` 保持为 `1`）。
- `Rotate`：以度为单位的顺时针旋转。
- `OriginX`、`OriginY`：变换原点，以盒子的 `s.Fraction` 表示（未设置时为中心）。
- `ScaleX`、`ScaleY`、`SkewX`、`SkewY`：单个轴的缩放和倾斜。
- `RotateX`、`RotateY`、`Z`、`Perspective`：3D 中的转动和移动（见[变换](transforms.md)），配合 `s.BackfaceHidden` 实现翻转卡片的两面。

后面的属性优先：`s.Pose(s.Transform{})` 去掉它之前设置的姿态。

```go
open := ui.NewSignal(false)
slide := s.Of(
	s.Width(120),
	s.Height(80),
	s.Radius(12),
	s.Background(s.Palette.Accent),
	ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
)

ui.Box().Style(s.Dynamic(func() s.Attr {
	if open.Get() {
		return s.Of(slide, s.X(200))
	}
	return slide
})).OnClick(func() { open.Set(!open.Peek()) })
```

## 入场和离场

`s.Enter` 和 `s.Exit` 为 `Show`、`For`、`Dynamic` 和浮层（`Popover`、`Dialog`）中出现和消失的元素添加动画：

- **`Enter`** 在元素挂载到已存在的父元素中时，作为起始状态合并到元素的样式之上（初始页面或一次性打开的对话框不会触发每个子元素的 `Enter`）。
- **`Exit`** 是元素被移除时的目标样式。离场期间，元素仍在原处绘制，但不占布局空间，不接收指针输入、键盘焦点，也不参与辅助功能，直到它的轨道到达 `Exit` 样式时才被移除。它开始离开的那一帧，兄弟元素就占据它的空间（如果兄弟元素的 `Transition` 为 `Position` 设置了动画，则滑过去）；`Exit` 中的 `s.Collapse` 则在动画过程中逐渐交还空间。没有 `Exit` 和 `Transition` 的元素会立即消失。
- 在 `ui.Dialog` 上，给面板设置 `Transition`、`Enter` 和 `Exit`，背板会自动随之淡入淡出。
- `Enter` 或 `Exit` 中的 `s.Collapse` 让元素沿父元素的方向展开进入、收起离开，并推动兄弟元素；`s.Blur` 则经过一次模糊。
- `Transition.ExitDuration`、`ExitEase` 和 `ExitDelay` 让离场与入场分别计时；`AfterExits` 让出现的元素等到正在离开的兄弟元素消失后再出现；`Element.ChildExit` 让离开的子元素在离开时采用一个当时选定的样式，例如向导的页面朝着把它送走的那一步的方向离开。它只作用于自己有 `Exit`（以及 `Transition`）的子元素：没有的会立即消失。
- `For` 的某行在离开期间其键又回来时，它从当前显示的位置回来。

```go
var toastCard = s.Of(
	s.Padding(10, 14),
	s.Radius(8),
	s.Background(s.Palette.Surface),
	ui.Animate(&ui.Transition{Animation: ui.Snappy}),
	s.Enter(s.Opacity(0), s.Y(8), s.Scale(0.96)),
	s.Exit(s.Opacity(0), s.Y(-6)),
)

ui.Show(visible, func() {
	ui.Box().Style(toastCard).Children(func() { ui.Text("Saved") })
})
```

## 共享元素

`Transition.Match` 给元素一个与另一个元素共享的标识，例如网格中照片的缩略图和详情视图中的照片：带 `Match` 的元素出现在上一帧中带相同 `Match` 的元素所在处时，会从那里过来，从那个元素的盒子、以那个元素的外观开始，即使它们属于不同的父元素，就像 SwiftUI 的 `matchedGeometryEffect`。两者都设置了 `Fly` 时，新元素在旧元素之上淡入，旧元素随之移动并淡出；`ScaleContent` 把按元素尺寸布局一次的结果进行缩放，而不是在途中的每个尺寸下布局其内容。用你自己的类型作为标识：

```go
type photoID int

var thumb = ui.Animate(&ui.Transition{Animation: ui.Smooth, Match: photoID(p.ID)})
```

## 手势

`Element.Draggable` 让指针把元素从原位移动一个偏移量，即一个 `*ui.Signal[ui.Point]`：元素沿 `Axis` 跟随指针，限制在 `Bounds` 之内（拉过边界时，移动得越来越少，就像 iOS 的内容那样，除非设置了 `Rigid`）；松开后，它以弹簧移到 `Snap` 根据抛掷将把它带到的位置所选定的地方。设置偏移量也会把它移到那里。拖动通过姿态移动元素，不布局任何东西：

```go
offset := ui.NewSignal(ui.Point{})
ui.Box().Style(sheet).Draggable(offset, ui.DraggableOptions{
	Axis:   s.Vertical,
	Bounds: &ui.Rect{H: 400},
	Snap:   ui.Nearest(ui.Point{}, ui.Point{Y: 200}, ui.Point{Y: 400}),
})
```

`OnDragEnd` 得到松开时指针的速度，`Dragging` 跟随是否正在拖动。偏移量是元素要去的位置；`Shown` 是一个 `*ui.Signal[ui.Point]`，跟随元素显示的位置：拖动时在指针下，松开后在滑向静止位置的过程中逐帧更新，如同 Framer Motion 的 `x` 和 `y` motion value；元素在那里停下时运行 `OnSettle`，如同 `onDragTransitionEnd`。在封面之间甩动的 cover flow 不需要自己的 `OnPointer`：

```go
at, shown := ui.NewSignal(ui.Point{}), ui.NewSignal(ui.Point{})
ui.Row().Style(coverRow).Draggable(at, ui.DraggableOptions{
	Axis:     s.Horizontal,
	Bounds:   &ui.Rect{X: -float32(len(covers)-1) * coverW, W: float32(len(covers)-1) * coverW},
	Snap:     func(p ui.Point) ui.Point { return ui.Point{X: float32(math.Round(float64(p.X/coverW))) * coverW} },
	Shown:    shown,                                       // the covers turn by it as it glides
	OnSettle: func(p ui.Point) { app.current.Set(int(-p.X / coverW)) },
})
```

滑动的每一帧只运行读取 `Shown` 的绑定；途中的按下会接住元素，`OnSettle` 会等到它停下才运行。`ui.Project(value, velocity)` 返回抛掷最终停下的位置，`ui.Rubberband(value, lo, hi, size)` 像 iOS 处理拉过边缘的内容那样约束一个值，供你实现自己的手势。

## 进入视图和滚动

`Element.InView(ui.InViewOptions{Margin, Amount})` 返回一个 `ui.Reader[bool]`，跟随元素的一部分（至少 `Amount`）在上一帧中是否显示在其周围的滚动容器和裁剪之内：用于在内容滚动进入视图时引入它，或在它接近时加载它。`Element.ScrollTo(x, y, ui.Smooth)` 平滑地滚动容器，`Element.ScrollIntoView` 按 `Align` 显示一个元素，可选 `Animation`（见[滚动视图](scroll.md)）。

## 内容过渡

`Element.ContentTransition` 在元素所显示的内容变化时为它添加动画：`ui.Text`、`ui.Textf` 或 `ui.Spans` 段落的字符串，`ui.Icon` 的 SVG，`ui.Image` 的图片。默认情况下，旧文本交叉淡化为新文本。设置 `Numeric: true` 时，只有变化的字符向上滚动（数字变大时）或向下滚动（数字变小时），未变化的字符保持不动：

```go
ui.Textf("%d", count).
	Style(s.FontSize(32), s.FontWeight(s.Bold)).
	ContentTransition(ui.ContentTransition{Numeric: true, Animation: ui.Snappy})
```

设置 `Morph: true` 时，两段文本共有的字符从原来的位置移动到新的位置，过渡到新的字号和颜色，其余字符淡出或淡入，就像 Keynote 按字符进行的神奇移动：单词重新排布、标题改写、字母重新排列。字符先沿两段文本共有的最长序列配对，剩下的再与最近的相同字符配对。途中再次变化的文本从其字符当前显示的位置开始变形。带 `Transition.Match` 的文本，会在它的方框从之前显示的、带相同 `Match` 的文本的方框飞来的同时，从那个文本的字符变形而来：

```go
type heading struct{}

title := s.Of(s.FontSize(13), ui.Animate(&ui.Transition{Animation: ui.Snappy, Match: heading{}}))
ui.Text(item.Name).Style(title).ContentTransition(ui.ContentTransition{Morph: true, Animation: ui.Snappy})
```

给 `Icon` 或 `Image` 传入其来源的函数、信号或 memo 时，它会跟随其变化；设置 `ContentTransition` 后，旧图标缩小消失、新图标放大出现，就像 SwiftUI 的替换符号效果，图像则交叉淡化：

```go
ui.Icon(func() *ui.SVG {
	if muted.Get() {
		return speakerOff
	}
	return speakerOn
}).ContentTransition(ui.ContentTransition{})
```

内容过渡完全在绘制帧中运行：改变内容会运行提供它的那个绑定，之后的各帧只做绘制，不运行绑定，也不布局任何东西。在“减少动效”下，它们都退回为交叉淡化。从不调用 `ContentTransition` 的应用不会链接它们的任何代码。

## 动画值

过渡为样式所描述的内容添加动画。对于样式无法描述的数值，例如 `Draw` 绘制所用的值、文本显示的数字，或拖动交给弹簧的姿态，使用动画值：`*ui.Animated` 在窗口的帧上移向目标，任何用 `Get` 读取它的东西（样式绑定、`ui.Text`、记忆值）都会逐帧跟随它。每帧只运行读取它的绑定，窗口也只在有动画值移动时请求帧。要用它移动或淡化一个元素，请改为把它绑定到元素的姿态或不透明度上（见[绘制时的姿态和不透明度](#绘制时的姿态和不透明度)）：

```go
x := ui.NewAnimated(0, ui.Snappy)
ui.Box().Style(s.Dynamic(func() s.Attr {
	return s.Of(s.Width(40), s.Height(40), s.Background(s.Palette.Accent), s.X(x.Get()))
}))
ui.Button("Move").OnClick(func() { x.Set(200) })
```

- `ui.NewAnimated(v, animation)` 从 `v` 开始。`Set(target)` 以该动画移向 `target`，`Animate(target, animation)` 以另一个动画移向它。中途改变目标的弹簧会保留速度，即使之前是曲线。
- `ui.AnimateTo(target, animation)` 跟随一个读取信号的函数，移向它返回的每个新值。`ui.Spring(target, options...)` 就是使用弹簧的 `AnimateTo`：

  ```go
  open := ui.NewSignal(false)
  height := ui.AnimateTo(func() float32 {
  	if open.Get() {
  		return 240
  	}
  	return 0
  }, ui.Smooth)
  ```

- `Get` 读取值（被跟踪），`Peek` 以不跟踪的方式读取，`Textf("%.0f", x)` 显示它。`Target` 是它正在移向的位置，`Velocity` 是以每秒单位数计的速度，`Settled`（被跟踪）表示它是否已静止。要在值到达后执行操作，监视 `Settled`：`ui.Watch(x.Settled, func(rest, _ bool) { ... })`。
- `Jump(v)` 立即移动它，就像拖动那样。连续的跳跃会给它一个速度，之后的弹簧从这个速度开始。你也可以用 `SpringOptions.Velocity` 直接设置这个速度。
- `Stop` 让它停在原处。
- `ui.Project(value, velocity)` 是按 iOS 滚动视图的减速方式，一次快速滑动会把值带到的位置，可用于选择弹簧的目标。`ui.Rubberband(value, lo, hi, dimension)` 像 iOS 处理拖过边缘的内容那样，把拖动的值约束在边界之内。

动画值属于创建它的视图、处理器或副作用所在的窗口。创建它的组件、分支或行消失时，它便永久停止。

### 绘制时的姿态和不透明度

给属性一个读取动画值的函数，每帧都会运行一个绑定，引擎随后合并、驻留并比较样式，尽管变化的只是姿态或不透明度。对这两者，直接把值交给元素：`ui.LivePose` 和 `ui.LiveOpacity` 在绘制时应用它，不运行绑定、不生成样式、不重新布局。命中测试和辅助技术会在元素显示的位置找到它，局部重绘只损坏它原来所在和将要去的地方，减少动效对它的作用与对该值的作用相同：

```go
x := ui.NewAnimated(0, ui.Snappy)
fade := ui.NewAnimated(1, ui.Animation{Duration: 200 * time.Millisecond, NonMotion: true})
ui.Box().Style(card).Style(ui.LivePose(ui.AnimatedPose{X: x})).Style(ui.LiveOpacity(fade))
ui.Button("Move").OnClick(func() { x.Set(200); fade.Set(0.5) })
```

- `ui.LivePose` 接受由动画值组成的 `ui.AnimatedPose`（`X`、`Y`、`Scale`、`Rotate`；为 nil 的部分不移动任何东西），它们移动元素时不运行绑定。它也接受 `s.Transform`，或给出它的函数、信号或记忆值，这会运行一个只设置姿态的小绑定，用于由多个值计算出的姿态：`ui.LivePose(func() s.Transform { return s.Transform{X: x.Get(), Rotate: 90 * k.Get()} })`。
- `ui.LiveOpacity` 接受动画值、数字，或 `float32` 的函数、信号或记忆值。
- 每个元素各给一次，不放在状态和 `s.When` 中。
- 它们叠加在样式的姿态和不透明度之上，因此样式的 `Transition`、`Enter` 或 `Exit` 仍会播放：平移和角度相加，缩放和不透明度相乘，给出的原点或透视会替换样式的。

在 M5 上，1,000 个各自由动画值移动的方块，用这种方式每帧约需 0.23 ms，而各用一个接受函数的属性时约需 0.27 ms（`ui` 中的 `BenchmarkLivePose1000`、`BenchmarkAttrPose1000`）。

### 关键帧和循环

`ui.Keyframes(frames, options...)` 从第一帧的值开始播放一系列 `ui.Keyframe`（`At`、`Value`，以及到达该处的那一段的 `Ease`），并停留在最后一帧。`Play(frames, options...)` 从当前显示的位置再次播放它，或播放其他关键帧。`ui.KeyframeOptions` 接收 `Repeat`（`ui.RepeatForever` 表示永远）、`Alternate`、`Delay` 和 `RepeatDelay`：

```go
pulse := ui.Keyframes([]ui.Keyframe{
	{At: 0, Value: 1},
	{At: 150 * time.Millisecond, Value: 1.2, Ease: ui.EaseOut},
	{At: 400 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
})
```

`ui.Loop(period, ease)` 在其组件存续期间反复从 0 走到 1。旋转指示器用 `spin := ui.Loop(time.Second, ui.Linear)`，转动 `360 * spin.Get()` 度。`c.DisableAnimations()` 不会让循环或任何永远重复的序列停下：它们没有可以立即到达的目标。永远重复的动画（循环、关键帧或时间线）在创建它的元素隐藏时会停住，例如在路由器保留的页面里，窗口也不会为它请求新的帧；元素再次显示时，它从时间推算出的位置继续。

### 时间线

`*ui.Timeline` 把补间放在同一个播放头上，让它们像编排好的舞蹈一样播放：一个接一个、一起、在指定时间或在标签处。`Tween` 返回一个记忆值，即该补间在播放头处的值，供绑定读取：

```go
tl := ui.NewTimeline(ui.TimelineOptions{})
x := tl.Tween(ui.Tween{From: 0, To: 200, Duration: 400 * time.Millisecond, Ease: ui.EaseOut})
fade := tl.Tween(ui.Tween{From: 0, To: 1, Duration: 200 * time.Millisecond}, ui.WithPrevious(100*time.Millisecond))
tl.Label("settled")
y := tl.Tween(ui.Tween{From: 0, To: -20, Duration: 300 * time.Millisecond}, ui.AtLabel("settled", 0))

ui.Box().Style(s.Dynamic(func() s.Attr {
	return s.Of(s.Opacity(fade.Get()), s.Translate(x.Get(), y.Get()))
}))
```

- 放置方式：默认情况下，补间在前一个之后开始。`ui.AfterPrevious(offset)` 和 `ui.WithPrevious(offset)` 把它放在前一个之后或与之同时，`ui.AtTime(t)` 放在某个时间，`ui.AtLabel(name, offset)` 放在 `Label` 设置的标签处。
- `ui.TimelineOptions` 接收 `Repeat`、`Alternate`、`Delay`、`RepeatDelay` 和 `Paused`（不立即播放）。
- 方法：`Play`、`Pause`、`Restart`、`Reverse`、`Seek(d)` 和 `SeekProgress(p)` 控制播放头。`Time`、`Progress` 和 `Settled` 是被跟踪的读取，`Duration` 和 `Playing` 不是。

### 动画颜色

`ui.NewAnimatedColor(color, animation)` 是一个颜色，像动画数值一样走向 `Set` 给它的颜色，混合方式与过渡混合颜色相同：使用预乘 alpha，使从透明淡入的颜色保持其色相；设置 `Animation.Oklab` 时在 Oklab 中混合。它用于样式无法表达的颜色，例如 `Draw` 用来绘制的颜色；样式的颜色随其 `Transition` 播放动画。`ui.AnimateColorTo(target, animation)` 跟随一个读取信号的函数：

```go
ink := ui.NewAnimatedColor(s.Palette.Text, ui.Animation{Duration: 200 * time.Millisecond})
chart := ui.Box().Draw(func(p *ui.Painter, r ui.Rect) { p.Fill(r, ink.Peek(), 4) })
ui.Watch(ink.Get, func(_, _ s.Color) { chart.Repaint() })
ui.Button("Alert").OnClick(func() { ink.Set(s.Palette.Danger) })
```

`Get`、`Peek`、`Target`、`Settled`、`Animate`、`Jump` 和 `Stop` 与动画数值的相同。改变颜色不会移动任何东西，因此在“减少动效”下它仍平滑地变化。静止时它就是给定的颜色，因此主题的颜色会跟随主题。

在“减少动效”下，动画值立即到达目标，关键帧和时间线结束在最后的值，循环停在 1。永远重复的那些（包括循环）会在“减少动效”结束后再次播放。对于不会在屏幕上移动任何东西的值，例如不透明度，设置 `Animation.NonMotion`、`KeyframeOptions.NonMotion` 或 `TimelineOptions.NonMotion` 让它们继续动画。

## 帧循环

`ui.OnFrame(fn)` 按显示器的节奏每帧运行一次 `fn`，用于自行运动的模拟、游戏和绘制。`fn` 得到一个 `ui.Frame`，其中有这一帧的时间（`Now`）和距上次运行的时间（`Delta`），并返回是否继续运行。它设置的内容在同一帧中显示。窗口只在有循环运行时请求帧：

```go
var dial ui.Element
angle := 0.0
spin := ui.OnFrame(func(f ui.Frame) bool {
	angle += 90 * f.Delta.Seconds()
	dial.Repaint()
	return true
})
dial = ui.Box().Style(s.Width(80), s.Height(80)).Draw(func(p *ui.Painter, r ui.Rect) {
	// paint at angle
})
ui.Button("Stop").OnClick(spin.Stop)
```

返回的 `*ui.FrameLoop` 有 `Start`、`Stop` 和 `Running`，并随创建它的组件一同消失。一个窗口的所有循环在这一帧的过渡之前一起批量运行，因此读取多个循环所设置内容的绑定每帧只运行一次。只重绘一个 `Draw` 的循环不运行绑定，也不布局任何东西。

对于随时间运动的单个绘制，`Element.Draw` 也可以用 `p.Now()`、`p.AnimationFrame()` 和 `p.ReduceMotion()` 自己控制节奏（见[绘制](drawing.md#可见区域状态和逐帧动画)）。对于节奏较慢的工作，窗口的定时器（`c.After`，见[视图](views.md#窗口的服务)）只在到期时重绘。`examples/blackhole` 和 `examples/confetti` 靠帧循环运动；`examples/wind` 用定时器控制节奏。

## 在一帧之后

`ui.AfterFrame(fn)` 在窗口每次布局并呈现一帧之后运行 `fn`，只要调用它的组件还在。它用于那些位置取决于这一帧把其他东西放在哪里、又没有元素可以附着（`ui.AttachTo`，见[浮层](overlays.md)）的内容，例如 `Draw` 绘制的光标旁边的菜单：

```go
at := ui.NewSignal(ui.Point{})
ui.AfterFrame(func() {
	r := canvas.Bounds()
	at.Set(ui.Point{X: r.X + caretX, Y: r.Y + caretY})
})
ui.Overlay(func() {
	ui.Text("Suggestions").Style(s.Position(s.Absolute), s.Dynamic(func() s.Attr {
		return s.Of(s.Left(at.Get().X), s.Top(at.Get().Y))
	}))
})
```

`fn` 设置的内容在下一帧中显示，把信号设为它已有的值则不请求帧。`AfterFrame` 自己不请求帧：静止的窗口什么也不运行。只需跟随元素的大小时，读取 `el.Size()`。

## 减少动效、不可见的窗口和测试

桌面要求减少动效时（`c.Preferences().ReduceMotion`），移动东西的属性（`Pose`、`Position`、`Size`）立即跳到目标，而 `Colors`、`Opacity`、`Radius`、`Shadow` 和文本交叉淡化仍会平滑过渡。

应用有自己的动效设置时（例如“减少动效：跟随系统、开、关”），把它传给 `c.SetMotion`：`ui.MotionReduced` 在桌面要求完整动效时也减少动效，`ui.MotionFull` 在桌面要求减少动效时也完整运动（Windows 的“调整为最佳性能”会为所有应用关闭动画），默认的 `ui.MotionSystem` 重新跟随桌面。此后 `c.Preferences().ReduceMotion` 表示窗口实际的做法，跟随它的所有动画都照此执行，包括滚轮滚动和 Markdown 的逐步显示：

```go
ui.Current().SetMotion(app.motion.Get()) // ui.MotionSystem、MotionReduced 或 MotionFull
```

窗口只在轨道移动时绘制动画帧，窗口不可见时不绘制任何帧（隐藏、最小化、位于另一个空间，或在 macOS 上被完全遮挡；浏览器的后台标签页；Windows 和 X11 上的最小化）。过渡按挂钟时间求解，因此窗口隐藏时正在运行的动画，在窗口回来时从时间所对应的位置继续。根据时间戳而不是帧数计算自定义动效，并把轮询或后台工作放在 goroutine 中，而不是 `Draw` 中。

`c.DisableAnimations()` 让直到下一帧之前所做的更改立即到达目标，就像 SwiftUI 的 `disablesAnimations`：用于不应显示为动效的更改，例如恢复窗口的状态或跳到搜索结果。`Animation.Oklab` 让颜色在途中于 Oklab 而不是 sRGB 中混合，这样两种饱和颜色的中间色能保持亮度。

在 `ui.Tester` 上的测试中，用 `t.Advance(d)` 推进时钟，检查 `t.Animating()`（有过渡、动画值、时间线或帧循环在运动时为 true）和 `t.FrameRequested()`，并用 `t.SetReduceMotion(true)` 切换减少动效。`ui.Recorder` 按视频的时间运行帧循环。
