# 图像

<!-- preview image 240 -->

`ui.Image` 显示一个 `*ui.Bitmap`，或按自身颜色显示一个 `*ui.SVG`；默认按其 DIP 尺寸显示，`Style` 给出别的尺寸时缩放以适应。

```go
//go:embed logo.png
var logoPNG []byte

var logo, _ = ui.DecodeBitmap(logoPNG)

ui.Image(logo).Fit(ui.Contain).Style(s.Width(64), s.Height(64))
```

## 位图

`ui.NewBitmap` 从 `image.Image` 创建位图，`ui.DecodeBitmap` 解码 PNG、JPEG 或 GIF（取第一帧），并按照片的 EXIF 方向把它们摆正。位图只需在视图之外创建一次：转换图像有开销，而且只要你还在使用位图，MyGo 就会把它保留在 GPU 上。`Size` 返回它的像素尺寸。

应用导入 WebP 和 BMP 的解码器后，也能解码这两种格式；不显示它们的应用不会把解码器打包进二进制文件：`DecodeBitmap` 解码在 `image` 包中注册过的格式。

```go
import (
	_ "golang.org/x/image/bmp"  // ui.DecodeBitmap decodes BMP
	_ "golang.org/x/image/webp" // and WebP
)
```

位图显示得比其像素小很多时（例如缩略图中的照片），会从它一再减半的副本绘制，这些副本在它第一次显示得那么小时生成：和原尺寸时一样平滑；如果 GPU 直接对整幅图片采样，只会取到部分像素，画面会闪烁。对于缩略图列表，`ui.DecodeBitmapScaled(data, maxSide)` 只保留缩略图那么多的像素。位图显示过一次后，`ReleasePixels` 会释放它在内存中的像素（GPU 仍保留着它们），需要时再重新生成；对于应用自己重新解码的位图，用 `ReleasePixelsWith(restore)`（见[绘制](drawing.md)）。

`Update` 在位图中显示另一幅图片，用于像视频那样变化的位图。尺寸相同时，它复用位图的纹理，并在下一帧重绘每个显示它的 `Image`，不运行绑定，也不重新布局。由 `image.NewRGBA` 创建的 `*image.RGBA` 会被直接采用而不复制：在下一次 `Update` 之前不要改动它的像素。在主线程上调用 `Update`；在 goroutine 中，通过 `Context.Post`（或 `Window.Update`）投递它：

```go
c := ui.Current()
go func() {
	for frame := range frames { // *image.RGBA, a new one each time
		c.Post(func() { bitmap.Update(frame) })
	}
}()
```

`ui.Video` 提前播放视频的帧，开箱即支持动画 GIF（`ui.NewGIFDecoder`）和动画 PNG（`ui.NewAPNGDecoder`），视频文件和流则通过 `ui/video` 播放。

位图显示得比其像素大时，默认会平滑混合相邻像素；`Pixelated` 则把每个像素绘制为清晰的色块，就像绘制像素画和游戏精灵那样：

```go
tiles, err := ui.DecodeBitmap(tilesPNG)
if err != nil {
	log.Fatal(err)
}
tiles.Pixelated()
ui.Image(tiles).Style(s.Width(64), s.Height(64)) // 16×16 pixels, each 4×4
```

### store 或信号中的图片

`ui.ImageSource`（`*Bitmap`、`*SVG` 或纹理）用 `==` 按身份比较：两个值是同一张图片时才相等。在应用的模型中把它保存为 `ImageSource`，没有图片时为 nil，并像任何可比较的值一样跟随它：`ui.NewSignal[ui.ImageSource](nil)`，或 store 的 `Select`，`Image` 可以直接接受它：

```go
type Shot struct {
	Note  string
	Thumb ui.ImageSource // nil until it is taken
}

ui.Image(st.Select(func(s *Shot) ui.ImageSource { return s.Thumb })).Fit(ui.Cover)
```

只有截图换了一张图片时，`Select` 才唤醒 `Image`：更新备注的 `Update`，或再次设置同一个位图的 `Update`，都不运行任何东西。像素变化的位图通过它的 `Update` 显示新像素，它重绘每个显示该位图的 `Image`，而不改变任何值，因此要比较的是身份，而不是像素，也不需要 `Equal`。改为保存 `*Bitmap` 也可以，但放在 `ImageSource` 中的 nil `*Bitmap` 不是 nil `ImageSource`：让字段保持 `ImageSource` 类型。

## 纹理

`ui.Image` 也能显示 `*native.Texture`：[原生模块](../native-modules.md#纹理)在 GPU 上向其中绘制的图像，例如视频的帧。窗口显示模块呈现的每一帧，不经过 CPU 复制，只重绘这个 `Image`，不重绘其他内容。纹理的尺寸是它最后一帧的尺寸，第一帧之前没有尺寸，所以用样式设置它的 `Image` 的尺寸：

```go
tex := native.NewTexture()
sub := player.Attach(tex)

ui.Image(tex).Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(12))
```

## 适应

`Fit` 指定图像如何填充它的元素：`ui.Contain`（默认值）保持宽高比放入其中，`ui.Cover` 覆盖整个盒子并裁掉多余部分，`ui.FillBox` 拉伸填满，`ui.ScaleDown` 按自身尺寸显示、放不下时才缩小，`ui.NaturalSize` 按自身尺寸居中显示并裁剪。`ObjectPosition(x, y)` 在 `Fit` 留出空间或裁剪图片时摆放图片，如 CSS 的 `object-position`：0 靠左或上边缘，1 靠右或下边缘，0.5 居中，即默认值。头像让照片上方的脸保持可见：

```go
ui.Image(photo).Fit(ui.Cover).ObjectPosition(0.5, 0.15).Style(s.Width(40), s.Height(40))
```

要让图像带圆角，把它放进一个裁剪的盒子：

```go
ui.Box().Style(s.Width(200), s.Height(130), s.Radius(8), s.Overflow(s.Clip)).Children(func() {
	ui.Image(photo).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
})
```

以 `s.Position(s.Absolute)` 放置、在某个方向两侧都有偏移的图像，会像盒子一样填满两者之间：除非它的样式设置了 `Width` 或 `Height`，图片自身的尺寸在那个方向让位。页面内容后面的背景：

```go
ui.Image(cover).Fit(ui.Cover).Style(s.Position(s.Absolute),
	s.Top(0), s.Right(0), s.Bottom(0), s.Left(0))
```

CSS 在这种情况下保留 `<img>` 自身的尺寸；MyGo 把图像当作普通元素，应用没有设置尺寸时由偏移决定它的尺寸。

要随信号变化显示另一张图片，就把来源的函数、信号或 memo（`func() ui.ImageSource`）而不是来源本身交给 `ui.Image`：它会跟随变化，并在样式没有设定尺寸时取所显示图片的尺寸；加上 `ContentTransition`，图片之间会交叉淡入淡出（见[过渡](transitions.md#内容过渡)）。要切换适应方式，把 `ui.Image` 放进 `ui.Dynamic` 或 `ui.Show`。

## SVG

`ui.ParseSVG` 解析 SVG，`ui.MustParseSVG` 解析作为程序一部分（例如嵌入文件）的 SVG，出错时会 panic。SVG 只需在视图之外解析一次。`Image` 按 SVG 自身的颜色、以 SVG 给出的尺寸（它的 `width` 和 `height`，或其 `viewBox`）显示它，除非 `Style` 设置了尺寸：

```go
ui.Image(illustration).Style(s.Width(240), s.Height(160))
```

要按文本颜色显示 SVG，例如作为图标，请使用[图标](icon.md)。

对 SVG 显示的每个尺寸，MyGo 只绘制一次，并在各帧之间复用结果。MyGo 绘制：

- 路径和基本形状、组、嵌套的 `svg` 元素、`use` 和 `symbol` 元素，以及变换；
- 颜色、`currentColor`、线性和径向渐变的填充和描边（及其连接、端点和虚线）、不透明度、裁剪路径和蒙版；
- 路径、线段、折线和多边形上的标记（`marker-start`、`marker-mid`、`marker-end` 和 `marker`）；
- 文本（`text`、`tspan` 和 `a`），由与窗口其他部分相同的文本栈排版和光栅化；
- 样式表和 `style` 属性、自定义属性（`var(...)`），以及跟随窗口主题（`Theme.Dark`）的 `@media (prefers-color-scheme: dark)` 查询；
- `<image>` 可以显示采用 Base64 或 URL 编码的 `data:image/svg+xml`，例如徽章里的标志。内嵌 SVG 使用自己的样式，需要提供 `viewBox` 或正数的 `width` 和 `height`。

`Unsupported` 会列出文档中存在的外部图像、位图、内嵌 SVG 里的图像引用、图案、滤镜、混合模式、沿路径的文本、SMIL 动画和 `@font-face`。

```go
svg, err := ui.ParseSVG(data)
if err != nil {
	return err
}
if missing := svg.Unsupported(); len(missing) > 0 {
	note = "Not shown: " + strings.Join(missing, ", ")
}
```

`SVG.Image(w, h, current)` 在窗口之外把 SVG 绘制为 `*image.RGBA`，例如用作菜单图标。在 `Draw` 回调中，`Painter.Image` 绘制位图、SVG 或纹理，`Painter.ImageRegion` 绘制位图中的一个矩形区域，可选 `ui.ImageOptions{FlipX, FlipY, Tint}`。

## 来自网络的图片

`ui/netimage` 从 URL 下载、缓存并显示图片，图片到达之前显示占位内容，到达后淡入：

```go
netimage.Image(url, netimage.Options{MaxSide: 240}).Style(s.Width(80), s.Height(80), s.Radius(8))
```

图片在内存有空间时留在内存中，并按服务器的缓存头在各次运行之间保存在磁盘上。`MaxSide` 限制保留的位图大小：取大约显示时的尺寸，这样缩略图列表就不会持有原尺寸的照片。`netimage.Load` 返回一个 `ui.Reader[ui.ImageSource]`，用于以其他方式绘制；`netimage.Preload` 提前下载，`netimage.Forget` 和 `netimage.Clear` 清除缓存的条目，`netimage.SetClient` 设置 HTTP 客户端。

## 辅助功能

辅助技术看到一个图像；为有意义的图像设置 `Label`。
