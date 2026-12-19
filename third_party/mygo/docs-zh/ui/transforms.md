# 变换

<!-- preview transforms 200 -->

姿态（`s.Pose`，或它的各部分 `s.X`、`s.Scale`、`s.Rotate` 等）在布局之后，于元素绘制的位置平移、缩放和旋转元素及其内部的一切：周围的元素留在布局放置的位置，指针输入跟随元素显示的位置，嵌套的姿态也一样。

```go
var card = s.Of(
	s.Width(180),
	s.Height(110),
	s.Padding(12),
	s.Gap(8),
	s.X(40), s.Scale(1.05), s.Rotate(8),
)

ui.Column().Style(card).Children(func() {
	ui.Text("Transformed controls")
	ui.TextInput(name)
})
```

## 姿态

`s.Pose` 接受一个 `s.Transform`，它的每个字段也各有一个属性（`s.X`、`s.RotateY`、`s.Perspective` 等）：

```go
type Transform struct {
	X, Y               float32
	XPercent, YPercent float32
	Scale              float32
	Rotate             float32
	OriginX, OriginY   s.Fraction
	ScaleX, ScaleY     float32
	SkewX, SkewY       float32
	RotateX, RotateY   float32
	Z                  float32
	Perspective        float32
}
```

- `X` 和 `Y` 以 DIP 为单位平移元素。
- `XPercent` 和 `YPercent` 按元素自身布局后宽度和高度的百分比平移，如 CSS 的 `translate(-50%, -100%)`：
  ```go
  ui.Box().Style(
  	s.Position(s.Absolute),
  	s.Left(at.X),
  	s.Top(at.Y-8),
  	s.TranslatePercent(-50, -100),
  ).Children(callout)
  ```
- `Scale` 围绕原点等比缩放（`0` 保持尺寸为 `1`）。
- `Rotate` 围绕原点按度数顺时针旋转。
- `OriginX` 和 `OriginY` 以元素盒子的比例设置变换原点（`s.Frac(0)` 为左上角，`s.Frac(1)` 为右下角；未设置时为中心 `0.5`）。
- `ScaleX` 和 `ScaleY` 缩放单个轴，再乘以 `Scale`（`0` 保持为 `1`）。
- `SkewX` 和 `SkewY` 按度数倾斜元素，如 CSS 的 `skew`。
- `RotateX` 和 `RotateY` 围绕穿过原点的水平轴和垂直轴，以度数在 3D 中转动元素；`Z` 把它移向观看者。
- `Perspective` 是观看者与元素之间的距离，以 DIP 为单位，如 CSS 的 `perspective()`（翻转卡片时 800 看起来比较自然）；没有它时，转动看起来只是变窄。每个元素把自己的 3D 姿态压平到父元素的平面中，如 CSS 扁平的 `transform-style`。

```go
var front = s.Of(s.Pose(s.Transform{Scale: 1, Perspective: 800}), s.BackfaceHidden(true),
	ui.Animate(&ui.Transition{Animation: ui.Smooth}))
var back = s.Of(s.Pose(s.Transform{RotateY: 180, Perspective: 800}), s.BackfaceHidden(true),
	ui.Animate(&ui.Transition{Animation: ui.Smooth}))
```

元素的姿态让背面朝向观看者时，`s.BackfaceHidden` 会隐藏它，并让它不接收指针：翻转卡片的两个面，背面比正面多转 180 度，每次只显示一面。

后面的属性优先，因此 `s.Pose(s.Transform{})` 会清除基础样式设置的姿态。

## 按顺序的变换

姿态总是先平移，再旋转、斜切和缩放，与其属性给出的顺序无关。`ui.Transforms` 则按给出的顺序组合一列 `s.Transform`，每一个作用在前面那些的结果上，2D 或 3D 均可，绕元素的 `s.Origin` 进行。列表中的每个 `s.Transform` 都是一个独立的姿态：每个只设一个字段，就可以把它读作一系列步骤。

```go
// 先转 45 度，再沿屏幕的 x 移动 100 DIP。
ui.Box().Style(ui.Transforms([]s.Transform{{Rotate: 45}, {X: 100}}))

// 一扇绕左边缘转动的门，从它前方 600 DIP 处看。
ui.Box().Style(s.Origin(0, 0.5), ui.Transforms([]s.Transform{{Perspective: 600}, {RotateY: -40}}))

// 先在 3D 中转动，再移向观察者，再以透视看它。
ui.Box().Style(ui.Transforms([]s.Transform{{RotateY: 40}, {Z: 50}, {Perspective: 600}}))
```

元素的姿态在其列表之后作用。`ui.Transforms` 也接受返回列表的函数、signal 或 memo；带 `Pose` 的 `ui.Transition` 会逐步把一个列表动画到另一个，较短的列表用不做任何事的步骤补长。空列表会去掉基础样式的 `ui.Transforms`。`s.BackfaceHidden` 在元素的列表（再加上其姿态）把它的背面转向观察者时隐藏它。

## 姿态动画

由于姿态是样式的一部分，状态（`s.Hover`、`s.Pressed`、`s.Focused`）、接受函数的属性（`s.X(func() float32 { ... })`）以及 `s.Enter`/`s.Exit`，都能借助 `ui.Transition` 平滑地播放动画（见[过渡](transitions.md)）：

```go
var tile = s.Of(
	s.Width(80),
	s.Height(50),
	s.Radius(8),
	s.Background(s.Palette.Surface),
	s.Hover(s.Y(-2), s.Scale(1.04)),
	s.Pressed(s.Scale(0.97)),
	ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
)

ui.Box().Style(tile).OnClick(open)
```

由信号控制姿态：

```go
expanded := ui.NewSignal(false)

ui.Box().Style(s.Dynamic(func() s.Attr {
	st := s.Of(
		s.Width(80),
		s.Height(50),
		s.Background(s.Palette.Accent),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
	)
	if expanded.Get() {
		st = s.Of(st, s.X(120), s.Rotate(15))
	}
	return st
}))
```

## 自定义绘制中的变换

在 `Element.Draw` 回调中，`Painter.Transform(m, fn)` 用一个以 DIP 为单位的投影 `ui.Matrix` 变换 `fn` 绘制的一切，包括填充、边框、文本、路径和图像：

```go
// Matrix maps (x, y) to ((A*x + C*y + X)/w, (B*x + D*y + Y)/w), w = G*x + H*y + 1.
m := ui.Matrix{A: 1, D: 1, X: 20, Y: 10}.Then(ui.Matrix{A: 1.2, D: 1.2})
p.Transform(m, func() {
	p.Fill(ui.Rect{W: 40, H: 40}, s.Palette.Accent, 6)
})
```

`ui.Identity` 是单位矩阵，`m.Then(n)` 组合出先 `m` 后 `n` 的变换。`G` 和 `H` 非零时应用 3D 透视（旋转指示器和游戏摄像机会用到）。

## 命中测试和渲染

指针的命中测试会把窗口坐标逐级反向经过每个元素（及其祖先）的 `Pose`，因此单击和悬停会到达控件显示的位置。`Element.Bounds()` 返回元素经其自身和祖先的姿态移动后显示的方框，`Element.LayoutBounds()` 返回布局给它的方框。`Element.LocalToWindow(x, y)` 把元素方框中的一点（从其左上角算起）经这些姿态映射到窗口，`Element.WindowToLocal(x, y)` 把一点映射回来；姿态把元素压成一条线时 `ok` 为 false：

```go
x, y := card.LocalToWindow(0, 0) // the card's top left corner, where its pose shows it
lx, ly, ok := card.WindowToLocal(x, y)
```

浮层、菜单和工具提示锚定在其锚点显示的位置，`ScrollIntoView` 和焦点也滚动到元素显示的位置。位于带姿态或缩放的面板中的 [Web 视图](web-view.md)，按自身尺寸排版页面，并随面板一起缩放。

Metal、Direct3D 11、OpenGL、WebGL 2 和 CPU 渲染器都能绘制带姿态的元素和投影的 `Painter.Transform` 矩阵，并保持填充、边框、阴影、文本、路径、图像和效果清晰。
