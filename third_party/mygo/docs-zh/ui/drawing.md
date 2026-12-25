# 绘制

`Element.Draw` 在元素的背景之后、子元素之前直接绘制到元素的盒子中，使用以窗口 DIP 为单位的 `*ui.Painter`：

```go
ui.Box().Style(s.Height(120)).Draw(func(p *ui.Painter, r ui.Rect) {
	var wave ui.Path
	for i := 0; i <= 100; i++ {
		x := r.X + r.W*float32(i)/100
		y := r.Y + r.H/2 + 40*float32(math.Sin(float64(i)/8))
		if i == 0 {
			wave.MoveTo(x, y)
		} else {
			wave.LineTo(x, y)
		}
	}
	p.StrokePath(&wave, 2, s.Palette.Accent)
})
```

`Draw` 函数在绘制阶段运行，而不是在响应式跟踪的作用域中运行，因此它不订阅信号。在 `Draw` 中用 `Peek` 读取信号，并在绘制内容变化时调用 `el.Repaint()`，例如在 `ui.Effect` 或事件处理器中：

```go
var box ui.Element
ui.Box().Ref(&box).Style(s.Height(40)).Draw(func(p *ui.Painter, r ui.Rect) {
	p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * float32(level.Peek()), H: r.H}, s.Palette.Accent, 4)
})
ui.Effect(func() {
	level.Get()
	box.Repaint()
})
```

传给 `Painter` 方法的颜色可以是 `s.Palette` 令牌或 `s.LightDark` 颜色对；绘制器会自动按窗口的主题解析它们。`p.Theme()` 返回窗口的 `*ui.Theme`；绘制代码需要检查颜色通道时，`p.Theme().Resolve(c)` 把颜色解析为具体的 RGBA 值。

`Element.DrawOver` 在元素的子元素之后、在元素的框内绘制，例如图片上的边框或图标上的徽标；`Draw` 在子元素之前绘制。

## 形状和填充

- `p.Fill(r, c, radius)` 和 `p.FillRadii(r, [4]float32{tl, tr, br, bl}, c)` 填充圆角矩形。
- `p.FillGradient(r, ui.LinearGradient{From: a, To: b, Angle: 135}, radius)` 用线性渐变填充圆角矩形，渐变可以是两种颜色或一组 `Stops`，在 sRGB 中混合，设置 `Oklab: true` 时在 Oklab 中混合。`p.FillRadialGradient(r, ui.RadialGradient{…}, radius)` 和 `p.FillConicGradient(r, ui.ConicGradient{…}, radius)` 用另外两种渐变填充，与元素的 `Gradient` 一样（见[样式](styling.md#渐变阴影和圆角)）。`p.FillRadialGradientRadii(r, g, radii)` 则像 `p.FillRadii` 一样，为每个角分别指定半径。
- `p.Border(r, c, width, radius)` 绘制内侧边框，`p.StrokeDashed(r, c, radius, width)` 绘制虚线边框，例如拖放区域的边框。
- `p.Shadow(r, radius, x, y, blur, spread, c)` 投射盒子阴影，`p.InsetShadow(r, radius, x, y, blur, spread, c)` 则在矩形边缘内侧投射内阴影。各角半径不同的矩形（如 `p.FillRadii` 填充的）用 `p.ShadowRadii(r, radii, …)` 和 `p.InsetShadowRadii(r, radii, border, …)`，内阴影位于 `border` DIP 宽的边框之内，与具有相同半径、边框和阴影的元素绘制的像素一致。
- `p.Line(x0, y0, x1, y1, width, c)` 绘制水平或垂直的线。
- `p.Clip(r, radius, fn)` 把 `fn` 绘制的一切裁剪到圆角矩形中，`p.ClipPath(&path, fn)` 则按路径的 `FillRule` 裁剪到路径内部，边缘经过平滑。裁剪可以嵌套，并随 `p.Transform` 旋转；路径的裁剪是一个蒙版，对它绘制的每种形状和尺寸只生成一次：

```go
var star ui.Path
star.MoveTo(50, 0).LineTo(61, 35).LineTo(98, 35).LineTo(68, 57).LineTo(79, 91).
	LineTo(50, 70).LineTo(21, 91).LineTo(32, 57).LineTo(2, 35).LineTo(39, 35).Close()
p.ClipPath(&star, func() {
	p.FillGradient(r, ui.LinearGradient{From: gold, To: orange, Angle: 135}, 0)
})
```

## 路径和折线

用 `ui.Path`（`MoveTo`、`LineTo`、`QuadTo`、`CubeTo`、`Circle`、`Close`、`Reset`、`Bounds`）以 DIP 为单位构建矢量形状，并用 `p.FillPath`、`p.StrokePath`、`p.FillPathGradient`、`p.StrokePathGradient`、`p.FillPathConicGradient` 或 `p.FillPathRadialGradient` 绘制它们。

描边默认使用圆形端点和连接：

- `Path.Cap` 设置 `ui.RoundCap`、`ui.ButtCap` 或 `ui.SquareCap`。
- `Path.Join` 设置 `ui.RoundJoin`、`ui.MiterJoin`（超过 `Path.MiterLimit` 时改为斜切，默认为 4）或 `ui.BevelJoin`。
- `Path.Dash(offset, lengths...)` 以虚线描边，`Trim` 动画时虚线的相位保持不变。
- `Path.Trim(from, to)` 保留路径长度从 `from` 到 `to` 的那一部分：

```go
edge := (&ui.Path{}).MoveTo(r.X, r.Y+r.H/2).LineTo(r.X+r.W, r.Y+r.H/2)
p.StrokePath(edge.Cap(ui.ButtCap).Dash(0, 6, 4), 1.5, s.Palette.TextMuted)
```

`ui.ParsePath(d)` 把 SVG 路径数据（图标的 `d` 属性）读成路径：绝对和相对命令、平滑曲线和圆弧，以及像 SVG 那样连在一起书写的数字。出错时，它像 SVG 绘制时那样返回出错之前的路径，并返回错误；`ui.MustParsePath` 则直接 panic，用于应用自带的数据：

```go
var check = ui.MustParsePath("M4 12l5 5L20 6")
```

路径渐变接收 `ui.LinearGradient`（带 `From`/`To` 或 `Stops`、`Angle`、`Start`、`End` 和 `Oklab: true`）、`ui.ConicGradient`（带 `Stops`、`Center`、`Angle` 和 `Oklab: true`）或 `ui.RadialGradient`（带 `Stops`、`Center`、以 DIP 为单位的 `Radius`，不设时到最远的角，以及 `Oklab: true`），覆盖路径的边界：

```go
p.FillPathGradient(&area, ui.LinearGradient{
	Angle: 180,
	Oklab: true,
	Stops: []ui.GradientStop{
		{Color: s.Palette.Accent.Alpha(0.35), At: 0},
		{Color: s.Palette.Accent.Alpha(0), At: 1},
	},
})
```

### 填充规则和命中测试

路径默认按非零环绕规则（`ui.NonZero`）填充。`Path.FillRule(ui.EvenOdd)` 填充被包围奇数次的点，无论环绕方向如何都能做出圆环和镂空：

```go
cx, cy := r.X+r.W/2, r.Y+r.H/2
donut := (&ui.Path{}).Circle(cx, cy, r.W/2).Circle(cx, cy, r.W/4).FillRule(ui.EvenOdd)
p.FillPath(donut, s.Palette.Accent)
```

`Path.Contains(x, y)` 按填充规则报告 `(x, y)` 是否位于填充的路径之内，用于检查 `OnPointer` 事件命中了饼图的哪一块或地图的哪个区域。

### 折线

对于每帧都会变化的线，例如流式图表，`p.StrokePolyline(points, width, c)` 用圆形端点和连接绘制一条 `[][2]float32` 折线，遇到 NaN 或无穷大的点时断开。在 GPU 上，不透明的折线把各段直接绘制为圆角胶囊，而不是每帧光栅化一个新的路径蒙版。

## 文本和字形

用 `p.ShapeText(text, style, width)`（或 `c.ShapeText` / `ui.ShapeText`，`width == 0` 表示不换行）排版一个段落，并用 `p.Text(layout, x, y, color)` 绘制它：

```go
ui.Box().Style(s.Width(200), s.Height(40)).Draw(func(p *ui.Painter, r ui.Rect) {
	l := p.ShapeText("42%", s.FontWeight(s.Semibold), 0)
	p.Text(l, r.X+(r.W-l.Width)/2, r.Y+(r.H-l.Height)/2, s.Palette.TextMuted)
})
```

`p.TextColored(layout, x, y, baseColor, colorAt)` 按字符覆盖颜色，`p.Decorate(layout, x, y, from, to, color, underline, strike)` 在一段字符范围上绘制下划线和删除线。

`p.RichText(x, y, width, spans...)` 像 `RichText` 显示它们那样绘制 `[]ui.Span`，片段未设置的字体和文字颜色取主题的，并返回它所占的大小：每个片段的 `Background`（由其 `Padding` 和 `Radius` 加内边距、圆角）、`TextColor`、`Underline`、`Strikethrough`（波浪线、点线，用其 `DecorationColor`）、`TextShadow` 和 `TextStroke`。`p.TextSpans(layout, spans, x, y, color)` 以同样方式，用其片段绘制 `ui.ShapeRichText` 或 `ui.ShapeRichTextWith` 的排版：

```go
spans := []ui.Span{
	{Text: "⌘K", Style: s.Of(s.Background(s.Palette.Surface), s.Padding(0, 4), s.Radius(4))},
	{Text: " to search", Style: s.TextColor(s.Palette.TextMuted)},
}
ui.Box().Style(s.Height(24)).Draw(func(p *ui.Painter, r ui.Rect) {
	l := ui.ShapeRichText(spans, s.FontSize(12), 0)
	p.TextSpans(l, spans, r.X+(r.W-l.Width)/2, r.Y, s.Palette.Text)
})
```

对于基于网格的文本，例如终端，`ui.Shape(str, font)` 用 `ui.Font`（`Family`、`Size`、`Weight`、`Italic`、`Features`、`Lang`、`Thicken`、`Antialiased`）塑形单行文本，并按视觉顺序返回 `[]ui.Glyph`（`Cluster`、`Runes`、`X`、`Advance`、`RTL`）。调整每个字形的 `X`，然后用 `p.Glyphs(glyphs, x, baselineY, color)` 绘制。在它之前调用 `p.GlyphShadow(glyphs, x, baselineY, color, dx, dy, blur, shadow)` 会像 `ui.TextShadow` 那样投射字形的阴影；有多个阴影时每个调用一次，最后一个最先调用，如同 CSS 的 `text-shadow`。`p.GlyphStroke(glyphs, x, baselineY, color, width, stroke)` 会像 `ui.TextStroke` 那样描出字形的轮廓：在它们之前调用时，描边的一半露在字形周围；在之后调用时，它还会盖住字形的边缘，如同 CSS 的 `-webkit-text-stroke`。`font.Metrics()` 返回 `Ascent`、`Descent`、`LineGap`，以及 `CapHeight` 和 `XHeight`，即大写 H 和小写 x 在基线以上的高度（字体未提供时为估计值）；`p.Scale()` 返回每 DIP 的设备像素数。`ui.Shape` 不缓存输出，因此跨帧绘制时要保留这个切片。

## 图像和图标

- `p.Icon(svg, r, color)` 绘制一个以 `color` 着色的 `*ui.SVG`。
- `p.Image(src, r, fit)` 绘制一个 `*ui.Bitmap` 或 `*ui.SVG`，用 `ui.Contain`、`ui.Cover`、`ui.FillBox`、`ui.ScaleDown` 或 `ui.NaturalSize` 适应。
- `p.ImageRegion(bitmap, src, dst, opts...)` 把子矩形 `src`（以位图像素为单位）绘制到 `dst`（以 DIP 为单位）中，可选 `ui.ImageOptions{FlipX, FlipY, Tint}`。可见裁剪区域之外的区域会自动剔除。

```go
icons, _ := ui.DecodeBitmap(iconsPNG) // 16×16 tiles in a row
tile := func(i int) ui.Rect { return ui.Rect{X: float32(i * 16), W: 16, H: 16} }

box.Draw(func(p *ui.Painter, r ui.Rect) {
	p.ImageRegion(icons, tile(3), ui.Rect{X: r.X, Y: r.Y, W: 24, H: 24},
		ui.ImageOptions{Tint: s.Palette.TextMuted})
})
```

`ui.DecodeBitmap` 解码 PNG、JPEG 和 GIF，并按照片的 EXIF 方向把它们摆正。`ui.DecodeBitmapScaled(data, maxSide)` 解码为任一边都不超过 `maxSide` 像素的位图，正是缩略图列表所需要的；`ui.DecodeImage(data)` 对 SVG 数据返回 `*ui.SVG`，对其他数据返回 `*ui.Bitmap`。位图显示过一次后，`b.ReleasePixels()` 会释放它在内存中的像素，GPU 仍保留着它们：CPU 渲染器需要时，会从创建位图的来源重新生成。由应用不再保留的图像创建的位图，或被 `Update` 改变过的位图，会保留像素。对于应用自己能重新生成的位图（用它自己的解码器解码，或由 `DecodeBitmapScaled` 解码），`b.ReleasePixelsWith(restore)` 同样会释放像素：`restore` 返回摆正的图片，比位图大的会缩小到位图的尺寸。

```go
thumb, _ := ui.DecodeBitmapScaled(data, 256)
// 显示过一次后：
thumb.ReleasePixelsWith(func() (image.Image, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
})
```

解码器给出的 YUV 视频帧无需在 CPU 上转换即可显示：`b.UpdateYUV(&ui.YUVImage{Format: ui.NV12, Width: w, Height: h,
Matrix: ui.BT709, Planes: …, Strides: …})`（或 `ui.I420`、`ui.BT601`、`ui.BT2020`、`FullRange`）让 GPU 在绘制时转换它们。

## 变换

`p.Transform(m, fn)` 用一个射影 `ui.Matrix`（`A, B, C, D, X, Y, G,
H`，`ui.Identity` 是单位矩阵，`m.Then(n)` 组合为先 `m` 后 `n`）变换 `fn` 绘制的一切（填充、边框、文本、路径、图像）：

```go
p.Transform(ui.Matrix{A: 1, D: 1, X: r.X, Y: r.Y}, func() {
	p.Fill(ui.Rect{W: 40, H: 40}, s.Palette.Accent, 6)
})
```

`ui.Translation(x, y)`、`ui.Scaling(sx, sy)`、`ui.Rotation(degrees)`（顺时针，因为 y 轴向下）和 `ui.Skewing(x, y)` 构造常用的矩阵，`m.Around(x, y)` 让 `m` 绕某一点旋转或缩放：

```go
p.Transform(ui.Rotation(angle).Around(r.X+r.W/2, r.Y+r.H/2), func() {
	p.FillPath(&needle, s.Palette.Accent)
})
```

变换可以嵌套。`p.Transform` 不变换输入坐标：在 `OnPointer` 中映射指针事件时，要对视图变换求逆。

## 画布

`*ui.Canvas` 是供绘制器绘制的位图。窗口在 GPU 上绘制时，画布也在 GPU 上绘制（渲染到纹理）。把很少变化的内容一次性绘制进画布，例如图表的网格或地图的地面，之后每帧以显示一张图像的代价显示它。着色器通道也可以绘制到画布中，由下一个通道读取；画布还可以按自己的分辨率绘制、缩放后显示，例如清晰放大的像素画：

```go
grid := ui.NewCanvas(400, 300) // pixels
drawn := false
ui.Box().Style(s.Width(400), s.Height(300)).Draw(func(p *ui.Painter, r ui.Rect) {
	if !drawn {
		drawn = true
		grid.Draw(p, func(cp *ui.Painter) {
			for x := float32(0); x < 400; x += 20 {
				cp.Line(x, 0, x, 300, 1, s.Palette.Border)
			}
		})
	}
	p.Image(grid.Bitmap(), r, ui.FillBox)
})
```

- `ui.NewCanvas(w, h)` 创建一个 `w×h` 像素的透明画布。`Size` 返回它的尺寸。
- `cv.Draw(p, fn)` 清空画布，并在 `p`（`Draw` 函数的绘制器）绘制的那一帧中让 `fn` 以画布的像素为单位在其中绘制。`fn` 的绘制器能绘制任何绘制器能绘制的内容：形状、路径、文本、图像、其他画布和着色器，可在变换和裁剪之下绘制。画布保留最后一次绘制的内容，直到再次绘制；再次绘制它不会排版或绘制任何其他内容。
- `cv.Bitmap()` 让它在任何能显示位图的地方显示：`Image` 元素、`p.Image` 或 `p.ImageRegion`，以及 `ui/shader` 的 `Options.Images`。把位图设为 `Pixelated`，即可清晰地放大像素画。

`p.Accelerated()` 报告这一帧是否在 GPU 上绘制。只有 GPU 才能足够快地绘制的内容，例如每帧覆盖整个窗口的着色器，在没有 GPU 时应绘制更简单的内容。如果在一帧呈现时 GPU 消失或恢复，窗口会重新绘制。`ui.Tester` 在 CPU 上绘制。`examples/blackhole` 通过三个着色器通道把场景绘制到画布中，`examples/wind` 把风场绘制到每个采样一个像素的画布中，供字形的着色器读取。

## 可见区域、状态和逐帧动画

在 `Draw` 中：

- `p.Visible()` 返回在外围滚动容器和裁剪之内的可见矩形（以窗口 DIP 为单位），这样很高的自定义绘制只需绘制显示出来的部分。
- `p.Hovered()` 和 `p.Pressed()` 报告正在绘制的元素的指针状态，并在这些状态变化时自动安排重绘，无需任何绑定。`p.PressedAt()` 还会返回按压开始时在元素局部 DIP 中的位置，包括在子元素上发生的按压，`p.PressedBy()` 则报告按下的是鼠标、笔还是手指。按压变化时同样会自动安排重绘。
- `p.Preferences()` 报告 `ReduceMotion`、`ReduceTransparency` 和 `HighContrast`，`p.Theme()` 是元素绘制所用的主题：在 `ui.Themed` 内即为它的主题。
- `p.FocusRing(r, radius)` 围绕 `r` 绘制主题的焦点环，供焦点环围绕自身一部分的控件使用（见[自定义控件](custom-widgets.md#焦点环和禁用外观)）。
- `p.Now()` 返回这一帧的时间戳，`p.ReduceMotion()` 报告系统是否偏好减少动效，`p.AnimationFrame()`（或 `p.RepaintNext()`）安排元素在下一个显示帧重绘：

```go
ui.Box().Style(s.Height(4)).Draw(func(p *ui.Painter, r ui.Rect) {
	if p.ReduceMotion() {
		p.Fill(r, s.Palette.Accent, 2)
		return
	}
	p.AnimationFrame()
	x := r.X + (r.W-20)*float32(p.Now().UnixMilli()%1000)/1000
	p.Fill(ui.Rect{X: x, Y: r.Y, W: 20, H: r.H}, s.Palette.Accent, 2)
})
```

`Draw` 动画只绘制该元素及其祖先，不运行绑定，也不重新布局；元素被滚出视图或窗口不可见时，它便停止请求帧。

`p.AnimationFrameRate(fps)` 是用于以下绘制的 `AnimationFrame`：每秒 `fps` 帧时看起来与按显示器刷新率一样流畅，例如转动的唱片、缓慢的波浪或电平表。窗口按这个频率重绘它，而不是每次刷新都重绘（ProMotion 显示器上每秒 120 次），并在可以的地方（macOS）让显示器也按这个频率刷新，以节省电量。这个频率会向上取整为显示器能均匀显示的值：120 Hz 显示器上为每秒 60、40 或 30 帧。窗口按其中请求最快的频率绘制。

`p.RepaintAfter(d)` 在 `d` 之后重绘元素，用于到那时才变化的绘制，例如显示分钟的时钟，或每秒走 8 步的加载指示器：那一帧只重绘它，不运行绑定，也不布局。每次 `Draw` 绘制时都调用它，为下一次变化做准备；一次绘制中请求的多个时间，以最早的为准。测试用 `tt.Advance(d)` 推进时间：

```go
ui.Box().Draw(func(p *ui.Painter, r ui.Rect) {
	now := p.Now()
	app.drawClock(p, r, now)
	p.RepaintAfter(now.Truncate(time.Minute).Add(time.Minute).Sub(now))
})
```

对于每帧推进状态的模拟和绘制，用调用 `Repaint` 的帧循环（`ui.OnFrame`，见[动效](motion.md#帧循环)）。

自定义材质和 GPU 着色器见 [`Element.Material`](styling.md#材质和效果)、[着色器](shaders.md)和 [Liquid Glass](../plugins/glass.md)。样式上的声明式过渡见[动效](motion.md)。

## 图层的画布

1.0 之前，画布有两个部分供 `Element.Effect`、`Cache` 和 `Blur` 绘制图层：区域，即画布左上角的一部分，图层按元素的缩放比例绘制在其中，而画布按步长做得更大一些；以及缓存，它把子树绘制的内容与上一次绘制的内容比较，以跳过再次绘制。两者都不是 `Canvas` 的 API，应用总是整体绘制画布，并自行选择何时绘制。

1.0 的图层保留了区域：图层的画布按 64 像素的步长创建，内容绘制在左上角的部分中；图层增大或缩小几个像素时（例如尺寸动画），保留它的画布和纹理，只有内容超出画布，或画布大出两个步长时，才在原处重新创建。缓存已移除：保留式引擎从变化的内容（样式、子元素、尺寸、`Repaint`）就知道子树绘制的内容是否改变，因此图层只在那时重新绘制，无需比较。
