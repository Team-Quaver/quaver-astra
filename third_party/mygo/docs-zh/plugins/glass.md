# 玻璃

`glass` 插件在原生 UI 中绘制 Liquid Glass，即 macOS 26 及更高版本的材质：元素下方的内容透过它呈现磨砂效果，边缘附近像透过镜片边沿一样弯曲，细细的边沿带有高光。插件还绘制 macOS 的滚动边缘，让滚入栏下方的内容逐渐淡出或被磨砂（[滚动边缘](#滚动边缘)）；也可以不用玻璃，直接模糊元素下方的内容，均匀模糊或沿渐变逐渐减弱（[模糊](#模糊)）。MyGo 用插件的着色器在 GPU 或 CPU 上绘制这些效果，因此在 macOS、Windows 和 Linux 上外观一致。插件完全用 Go 编写：没有 JavaScript 包，也无需调用 `mygo.Use`。`examples/liquid-glass` 应用演示了它：交互式按钮、滚动边缘、清晰度、模糊，以及网页上方的系统玻璃。

```go
import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

ui.Row().Style(s.Padding(8, 16), s.Gap(8), s.Radius(22)).
	Material(glass.Glass{}).
	Children(func() {
		ui.Text("On glass")
	})
```

`glass.Glass` 是一种材质（`ui.Material`）：`Material` 用它代替背景填充元素，它的 `Radius` 决定形状，子元素绘制在玻璃上。材质随信号变化时，使用 `Element.MaterialFunc`。透过玻璃显示的是同一窗口中先绘制在它下方的内容：它之前的元素（例如在用 `s.Position(s.Absolute)` 放在其上方的工具栏下滚动的内容），以及其他玻璃。

```go
ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(64, 16, 16, 16)).Children(func() { /* ... */ })
	// The toolbar floats over the content, which scrolls under it.
	ui.Row().Style(
		s.Position(s.Absolute), s.Top(12), s.Left(12), s.Right(12),
		s.Padding(6), s.Radius(26),
	).Material(glass.Glass{}).Children(func() {
		// ...
	})
})
```

## 样式

- **`glass.Regular`** 是默认样式，会磨砂透出的内容并将其提亮（深色模式下压暗），让玻璃上的内容在任何背景上都清晰可读：用于栏、按钮和面板。与 macOS 一样，窗格越大，磨砂效果越强。
- **`glass.Clear`** 几乎不模糊透出的内容，也很少调整色调：用于照片和视频上方的玻璃，玻璃上的内容自带对比度。

`Tint` 按颜色的 alpha 值把玻璃染向该颜色，用于醒目的按钮：`glass.Glass{Tint: s.Palette.Accent}`，文本用 `s.Palette.AccentText`。`Interactive` 让玻璃在元素（或其内部的内容）被按下时稍微变大，并在悬停时点亮边沿，如 AppKit 的交互式玻璃在 macOS 27 上那样：无论尺寸如何，在 150 ms 内左右各变大约 1.1 DIP、上下各 0.45 DIP。AppKit 还会把内容也拉伸约一个像素，这里的子元素则不会。手指或笔按下时，还会像 UIKit 的交互式玻璃那样在按压位置添加柔和的光，并把较小的玻璃（短边不足 160 DIP）整体稍微提亮：松手后两者在约半秒内淡出，光同时向外扩散；鼠标按下只放大玻璃，不显示这些光。按下事件会送达接收按下的元素，例如带 `OnClick` 的元素：

```go
ui.Row().Style(s.Padding(8, 16), s.Radius(20)).
	Role(ui.RoleButton).Focusable().
	Material(glass.Glass{Tint: s.Palette.Accent, Interactive: true}).
	OnClick(func() {
		// ...
	}).
	Children(func() {
		ui.Text("Done").Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.AccentText))
	})
```

`Clarity` 的取值范围为 0 到 1，让侧边栏、检查器这样大的窗格更通透，下方内容可以透过它阅读：0（默认值）是 macOS 的材质，不做改变；0.5 将最大模糊量从 10 DIP 降为 5 DIP，浅色模式下将黑色映射到 35%，深色模式下将白色映射到 60%，增强边沿高光，并让最后 48 DIP 弯曲；1 接近全透明，最大模糊 2 DIP，浅色模式下黑色映射到 20%，深色模式下黑色映射到 10%、白色映射到 85%。每半段范围在这些值之间线性过渡。不超过 100 DIP 的窗格无论清晰度如何都保持原有材质，清晰度在 200 DIP 以内逐渐生效：`glass.Glass{Clarity: 0.5}`。透明玻璃本就很少调整透出内容的色调；对它来说，清晰度只点亮边沿、弯曲边框。

在绘制中，`glass.Paint(p, r, radius, g)` 在绘制器此前绘制的内容之上绘制一块玻璃。

## 合并的窗格

`glass.NewGroup` 把一行元素放在同一个玻璃表面上，如 AppKit 的 `NSGlassEffectContainerView` 那样：几乎接触的窗格融合为一个，整个表面周围只有一圈边框，彼此移开时又会分离。

```go
cut := s.Of(s.Width(76), s.Height(44), s.Align(s.Center), s.Justify(s.Center))

g := glass.NewGroup(glass.Group{Radius: 22})
g.Style(s.Gap(6)).Children(func() {
	g.Pane(ui.Box().Style(cut).Children(func() { ui.Text("Cut") }))
	g.Pane(ui.Box().Style(cut).Children(func() { ui.Text("Copy") }))
})
```

`Merge` 为 0 时取 24 DIP，表示窗格融合的平滑程度：它连接相距最多约 12 DIP 的窗格；`Merge` 为负数则让它们保持分开。一个组最多容纳 8 个窗格。这些元素与普通行中的一样，保留各自的背景、边框和点击区域；玻璃在它们后面绘制，并在它们重新布局时跟随它们，例如由信号驱动动画的间距移动它们时。

## Web 视图上的原生玻璃

在 macOS 26 及更高版本上，`Glass{Native: true}` 请求使用系统的 `NSGlassEffectView`，而不是着色器：

```go
ui.Row().Style(
	s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0),
	s.Height(60), s.Radius(18),
).Material(glass.Glass{Native: true})
```

系统的玻璃放在窗口内容之下、`ui.WebView` 的页面之上，在那里采样页面，因此 webview 上方的原生 UI 工具栏能得到真正的 Liquid Glass，如 macOS 自己的工具栏那样。在其他地方，以及开启“降低透明度”时，由着色器绘制，而着色器看不到页面的任何内容。原生玻璃采样的是绘制表面之下的内容：webview 的页面，或窗口的材质；它从不采样帧自身绘制的元素，因为内容是玻璃之上的一个绘制表面。要在任意原生 UI 上使用原生窗格，就需要把帧绘制到两个绘制表面中，让玻璃夹在它们之间，而 MyGo 不这样做；这类情况由着色器绘制。

## 辅助功能

开启“降低透明度”后，`Glass`、`Blur` 和 `ScrollEdge` 改为绘制不透明表面：玻璃使用主题的 `Surface`，模糊和滚动边缘使用主题的 `Background`。开启“提高对比度”后，玻璃的边沿高光更强，不透明的玻璃还会加上边框。

## 滚动边缘

`glass.ScrollEdge` 是 macOS 26 及更高版本的滚动边缘效果，一种材质，用于盖在内容边缘上的元素：内容在一排控件下方滚动，这层材质让控件从内容中突显出来，就像 SwiftUI 用 `scrollEdgeEffectStyle` 绘制 `safeAreaBar` 那样：

```go
ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(64, 16, 16, 16)).Children(func() { /* ... */ })
	// The content fades into the background under the bar.
	ui.Box().Style(
		s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(74),
	).Material(glass.ScrollEdge{})
	// Buttons of glass float over it.
	ui.Row().Style(
		s.Position(s.Absolute), s.Top(12), s.Left(12), s.Right(12), s.Gap(6),
	).Children(func() {
		// ...
	})
})
```

- **Soft** 是默认样式，让内容滚过的背景渐渐盖住内容：栏边缘处背景为 85%，到元素另一边缘降至零，不做模糊。与 macOS 一样，让元素高度为栏高再加 10 DIP。
- **`Hard`** 均匀地磨砂栏下的内容：模糊约 6 DIP，颜色饱和度提高四分之一，再叠上 82% 的背景，沿元素另一边缘有一条细线，浅色模式下是 10% 的黑色，深色模式下是 7% 的白色。让元素高度等于栏高。

`Bottom` 把栏放在元素底部，`Background` 设置内容滚过的背景，未设置时为主题的 `Background`。先绘制边缘，再绘制浮在它上面的内容；没有指针处理器的元素会让点击和滚动穿过它，到达下方的内容。

这些数值取自 macOS 27，依据 SwiftUI 在测试图案上的绘制结果测得：在它的图层中，软边缘在一个从 85% 降至零的渐变遮罩下重放窗口背景，范围超出栏 10 点；硬边缘先模糊内容（高斯半径 6，饱和度 1.25 再加 0.03），再以 82.45% 在其上重放背景。浅色和深色模式下，灰色内容的每一行与 AppKit 的差异都在 1/255 以内；饱和的颜色最多相差 0.05，因为 AppKit 在显示器更广的色彩空间中混合，而 MyGo 的渲染器在 sRGB 中混合。macOS 的窗口工具栏另有自己的边缘，即均匀模糊后叠加 60% 的背景，原生 UI 的栏没有它。

## 模糊

`glass.Blur` 是背景模糊，也是一种材质：元素下方的内容透过它显示，模糊 `Radius` DIP（标准差，与 CSS 的 `blur()` 所取的一样），没有着色、边沿或阴影。

`Mask` 让它成为渐进模糊：一个 `LinearGradient`，其 alpha 表示每个位置按 `Radius` 的多少模糊，如 CSS 的 `mask-image` 那样。渐变不透明的地方，透出的内容按 `Radius` 模糊；半透明的地方模糊得少一些；透明的地方完全不模糊；渐变的颜色不显示。这样，栏下的内容在栏的边缘处模糊得最多，离它越远越少。

```go
ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(64, 16, 16, 16)).Children(func() { /* ... */ })
	// What scrolls under the toolbar blurs, the more the nearer the top.
	ui.Box().Style(
		s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(88),
	).Material(glass.Blur{Radius: 6, Mask: &ui.LinearGradient{
		From: s.RGB(0, 0, 0), To: s.Transparent, Angle: 180, Start: 0.3, End: 1,
	}})
	// Buttons of glass float over it.
	ui.Row().Style(
		s.Position(s.Absolute), s.Top(12), s.Left(12), s.Right(12), s.Gap(6),
	).Children(func() {
		// ...
	})
})
```

这里，模糊在条带顶部 30% 的范围内完全生效，并在下方逐渐淡出；条带没有指针处理器，因此指针可以到达它下方的内容。先绘制模糊，再绘制浮在它上面的内容：其上的玻璃会透出模糊后的内容。`Start` 和 `End` 沿渐变放置它的颜色，与其他地方一样；`End` 保持 0 会把两者都放在 `Start`，形成硬边缘。

变化的模糊分步绘制：每一步把上一步绘制的结果再模糊一些，在所需模糊量大于该步自身模糊量的位置显示，在两步之间与下一步混合；从两个像素起，模糊量每翻一倍加一步，在 Retina 显示器上 12 DIP 对应五步。两步之间的像素显示两种模糊的混合，如 Core Animation 的可变模糊在其金字塔层级之间那样，也如 Web 上渐进模糊堆叠的 `backdrop-filter` 图层那样。如果渐变在窗口中部某个元素的边缘处不透明，而不是在窗口边缘，那么该边缘几个像素内的模糊，会与逐像素按各自模糊量处理的结果略有不同，因为每一步读取的都是元素周围未模糊的内容。

## 它如何做到像 macOS

玻璃以 macOS 27 的玻璃为准，依据 AppKit 的 `NSGlassEffectView` 测量，并采用 Liquid Glass 开源复刻版本的光学特性：

- **边框。** 表面在中间是平的，沿 Apple 的方圆形轮廓在最后 36 DIP（最多为窗格的一半）内向下弯曲到边缘。垂直向下的光进入时发生折射，如同穿过折射率为 1.5 的玻璃，因此边缘附近的内容来自更靠内的位置：边沿映出它内侧紧邻的内容，如镜片那样。
- **材质。** 普通玻璃把透出的内容最多模糊 10 DIP，窗格越大模糊越多，并映射其亮度：浅色模式下黑色到 54%、白色到 100%，深色模式下到 15% 和 51%，同时保留颜色。透明玻璃在此基础上再加八分之一。
- **光。** 在距边缘一个像素以内，边沿朝上或朝下处受光，朝两侧处带阴影：形成一条细线，与 AppKit 的一样。
- **没有阴影。** `NSGlassEffectView` 和玻璃边框样式的按钮都不投射阴影：窗格的边缘只有它的边沿。

## 性能

每个窗格读取下方内容，求平均并模糊，再用各自的着色器绘制：GPU 上只需几次小范围的渲染；下方任何内容变化时（例如在栏下滚动的内容），窗格都会随之变化。窗口在没有 GPU、用 CPU 绘制时（见[渲染](../ui/rendering.md)），窗格下方的变化会重绘窗格及其模糊在周围波及的范围。渐进模糊的每一步都在其显示的区域这样做：在 M5 的 CPU 上，对 1360×176 像素的条带做模糊量为 24 的渐变模糊耗时 9 ms，均匀模糊耗时 1.7 ms；在 GPU 上，每一步只需几次小范围的渲染。
