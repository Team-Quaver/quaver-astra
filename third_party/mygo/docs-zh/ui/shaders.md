# 着色器

着色器在 GPU 上计算一个矩形中每个像素的颜色，依据是像素的位置、应用每帧传给它的值，以及它读取的图像：会动的噪声和渐变、逐像素打光的纹理、掠过窗口的涟漪。`ui/shader` 包编译以 Go 语法编写的着色器，并在绘制窗口的 GPU 渲染器（Metal、Direct3D 11、OpenGL 或 WebGL 2）上绘制它们；没有可用的 GPU 渲染器时在 CPU 上绘制，像素在舍入误差内相同。

```go
import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

var waves = shader.MustCompile(`package main

var Time float

func Fragment(dst vec4, pos vec2) vec4 {
	v := 0.5 + 0.5*sin(pos.x/20+Time)
	return vec4(v*0.2, v*0.4, v, 1)
}
`)

ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
	waves.Draw(p, r, shader.Options{
		Uniforms: map[string]any{"Time": p.Now().Sub(start).Seconds()},
	})
	p.AnimationFrame()
})
```

`Draw` 填充绘制器的一个矩形，和绘制器绘制的其他内容一样被裁剪、变换和淡化；`Options.Radius` 为它加圆角。

## 文本、路径和图标

着色器也可以代替颜色填充形状，就像渐变那样，也像 SwiftUI 用着色器填充形状或文本那样：`FillPath` 和 `StrokePath` 绘制 `ui.Path`，`Text` 绘制一行文本，`Fill` 在你指定的方框中绘制一个函数所绘制的任意文本、路径和图标：

```go
var circle ui.Path
circle.Circle(60, 60, 50)

ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
	opts := shader.Options{Uniforms: map[string]any{"Time": p.Now().Sub(start).Seconds()}}
	waves.FillPath(p, &circle, opts)
	waves.Text(p, 140, 40, "Hello", 48, opts)
	waves.Fill(p, ui.Rect{X: 140, Y: 100, W: 200, H: 40}, opts, func() {
		l := p.ShapeText("and more", s.Of(s.FontSize(24), s.FontWeight(s.Bold)), 200)
		p.Text(l, 140, 100, s.RGB(0, 0, 0))
		p.Icon(star, ui.Rect{X: 300, Y: 100, W: 24, H: 24}, s.RGB(0, 0, 0))
	})
})
```

每个像素显示着色器的颜色乘以形状覆盖它的比例，文本的边缘按平台对该颜色文本的方式校正。`pos` 遍历形状的方框（路径的方框外扩描边宽度的一半、文本的方框，或 `Fill` 接受的方框），`rectSize()` 返回该方框的尺寸；emoji 保留自己的颜色，`Fill` 的函数绘制的矩形和图像照常绘制。

## 一次绘制多个四边形

节点编辑器、白板笔画、MIDI 音符和粒子都是每帧变化的成千上万个小形状：每个用一次 `Draw` 绘制的话，CPU 整帧都在构建它们的命令。`DrawInstances` 在一次调用中绘制它们全部，每个四边形是一个以 DIP 为单位的矩形，带有几个供着色器读取的自有浮点数：

```go
var dots = shader.MustCompile(`package main

func Fragment(dst vec4, pos vec2) vec4 {
c := vec4(instanceData(0), instanceData(1), instanceData(2), 1)
d := length(pos-rectSize()/2) / (rectSize().x / 2)
return c * (1 - smoothstep(instanceData(3), 1, d))
}
`)

ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
	rects := make([]ui.Rect, 0, len(particles))
	data := make([]float32, 0, 4*len(particles))
	for _, pt := range particles {
		rects = append(rects, ui.Rect{X: pt.X - 6, Y: pt.Y - 6, W: 12, H: 12})
		data = append(data, pt.R, pt.G, pt.B, 0.6) // color, then where the glow starts
	}
	dots.DrawInstances(p, shader.Instances{Rects: rects, Data: data, Stride: 4}, shader.Options{})
})
```

每个四边形的绘制效果与用 `Draw` 单独绘制它的矩形相同：`pos` 从它的角开始，`rectSize()` 返回它的尺寸，`Options.Radius` 为它加圆角，选项中的 uniform 和图像对所有四边形都相同。在着色器中，`instanceData(i)` 返回四边形自有的第 `i` 个浮点数，取自 `Data[index*Stride:]`，`instanceIndex()` 返回它在 `Rects` 中的索引；用 `Draw` 绘制时两者都为 0。

GPU 渲染器用一次实例化绘制来绘制它们（Metal、Direct3D 11、OpenGL 和 WebGL 2 都是如此），数据随每个四边形的实例传递；CPU 渲染器则逐个绘制，如同同样多次的 `Draw`，像素相同。一次调用最多绘制 `shader.MaxInstances` 个四边形（65,536），每个最多 `shader.MaxInstanceStride` 个浮点数（16）；超出时 `DrawInstances` 会 panic，`Data` 的长度不等于 `len(Rects)*Stride` 时，以及着色器读取背景（它只绘制一个矩形）时也一样。

## 元素上的效果

着色器也可以根据元素渲染的内容来绘制该元素，如同 SwiftUI 的 `colorEffect`、`distortionEffect` 和 `layerEffect`。着色器的入口函数代替 `Fragment` 说明是哪一种：

```go
// The content's colors, changed pixel by pixel.
func ColorEffect(pos vec2, color vec4) vec4

// Where to read the content for the pixel at pos.
func DistortionEffect(pos vec2) vec2

// The pixel's color, from the content read anywhere.
func LayerEffect(pos vec2) vec4
```

`Element.Effect` 接受着色器的 `Effect`：

```go
var (
	wave = shader.MustCompile(`package main

var Time float

func DistortionEffect(pos vec2) vec2 {
return pos + vec2(0, 6*sin(pos.x/12+Time))
}
`)
	timeVar = wave.Uniform("Time")
)

values := wave.NewValues()
var label ui.Element
ui.Text("Wavy").Style(s.FontSize(24)).Ref(&label).Effect(wave.Effect(shader.Options{
	Values:          values,
	MaxSampleOffset: ui.Point{Y: 6},
}))

// Changing a uniform and calling Repaint repaints the effect alone,
// without rendering the element's content layer again.
ui.Effect(func() {
	values.Float(timeVar, phase.Get())
	label.Repaint()
})
```

只有元素的样式、子元素或尺寸变化时，元素及其子元素才会重新渲染到 GPU 上的图层中；通过 `Values` 更改效果自己的 uniform 并调用 `Repaint`，只会重绘效果。`pos` 从元素方框的角开始，`rectSize()` 返回方框的尺寸。`LayerEffect` 用 `layerAt(p)` 读取内容在 `p` 处的像素，或用 `layerSample(p)` 读取像素之间的混合值，`p` 和 `pos` 一样以 DIP 为单位；`DistortionEffect` 用 `layerSample` 读取内容。渲染范围之外的内容读作透明：`Options.MaxSampleOffset` 在方框周围多渲染相应的范围，供读取或移动那么远像素的效果使用，效果会覆盖整个范围。对于单击、焦点和辅助功能，元素保持在原处：只有显示出来的内容改变。效果的着色器读取自己的图像 0 到 2；图像 3 是内容。

## 背景

着色器可以读取窗口在它后面绘制的内容，如同 Flutter 带着色器的 `BackdropFilter`：磨砂玻璃、透镜、跟随下方滚动内容的着色。`backdropAt(p)` 返回背景在 `p` 处的像素，`backdropSample(p)` 混合 `p` 周围的像素，`p` 和 `pos` 一样以 DIP 为单位；`Options.BackdropBlur` 先对背景做模糊，其值为以 DIP 为单位的标准差：

```go
var frost = shader.MustCompile(`package main

var Tint vec4

func Fragment(dst vec4, pos vec2) vec4 {
b := backdropSample(pos)
return mix(b, Tint, Tint.a)
}
`)

ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
	frost.Draw(p, r, shader.Options{
		BackdropBlur: 12,
		Uniforms:     map[string]any{"Tint": s.RGBA(255, 255, 255, 0.3)},
		Radius:       16,
	})
})
```

渲染器像为 glass 插件的面板那样，每帧捕获背景，因此它会跟随后方移动的任何内容。元素的效果也能读取背景。读取背景的着色器绘制矩形（`Draw`、`Effect`），而不是形状（`Fill`），并读取自己的图像 0、1 和 3；图像 2 是背景。

## 语言

着色器是一个 package main 的 Go 文件。它的函数 `Fragment` 返回像素的颜色，为预乘形式（每个颜色分量都乘以 alpha）：

```go
func Fragment(dst vec4, pos vec2) vec4
```

`dst` 是像素中心在窗口中的像素坐标，`pos` 是同一点相对于矩形左上角的 DIP 坐标。`Fragment` 可以只接受 `dst`，也可以不接受参数。

这门语言是 [Ebitengine 的 Kage](https://ebitengine.org/en/documents/shader.html)，MyGo 的编译器派生自它的编译器：采用 Go 的语法，有以下类型：

| 类型 | |
| --- | --- |
| `bool`、`int`、`uint`、`float` | 32 位标量 |
| `vec2`、`vec3`、`vec4` | 浮点向量，支持分量重排（`v.xy`、`c.rgb`） |
| `ivec2` 到 `ivec4`、`uvec2` 到 `uvec4` | int 和 uint 向量 |
| `mat2`、`mat3`、`mat4` | 按列存储的浮点矩阵 |
| `[N]T` | 以上任一类型的数组 |

支持自定义函数、`if`、`for` 循环（边界不必是常量，也可以对 int 使用 `range`）、常量，以及 GLSL 的内置函数：`sin`、`cos`、`atan2`、`pow`、`exp`、`sqrt`、`abs`、`floor`、`fract`、`mod`、`min`、`max`、`clamp`、`mix`、`step`、`smoothstep`、`length`、`distance`、`dot`、`cross`、`normalize` 等。int 和 uint 是两种整数，和 Go 中一样只在移位中混用；uint 会回绕，哈希需要这一点：

```go
func pcg(v uint) uint {
	s := v*747796405 + 2891336453
	w := ((s >> ((s >> 28) + 4)) ^ s) * 277803737
	return (w >> 22) ^ w
}
```

`discard()` 让像素保持原样。`dfdx`、`dfdy` 和 `fwidth` 在 GPU 上给出一个值到下一个像素的变化量，在 CPU 上为零。

## Uniform

包级别的导出变量是 uniform：应用在每次绘制时按名称在 `Options.Uniforms` 中设置的值。数字设置标量；数字的切片或数组设置向量、矩阵（按列）或数组（按元素顺序）；`style.Color`（`s.RGBA`、`s.Palette.Accent`）设置 `vec3` 或 `vec4`，按窗口的主题解析，分量范围为 0 到 1，不预乘；超出 sRGB 的颜色（`s.Oklch`、`s.P3`）在窗口绘制广色域的地方，分量会超出 0 到 1（扩展 sRGB），在其他地方则取最接近的 sRGB 颜色。选项中没有给出的 uniform 为零。

```go
var Taps [6]vec4 // x, y, when, how hard
var Count int
```

```go
taps := make([]float32, 0, 24)
for _, t := range ripples {
	taps = append(taps, t.x, t.y, t.at, t.force)
}
fx.Draw(p, r, shader.Options{Uniforms: map[string]any{"Taps": taps, "Count": len(ripples)}})
```

对于每帧都要设置的值，`Values` 通过只查找一次的变量来设置它们，每次绘制既不用 map，也不做转换，不分配内存：

```go
var (
	timeVar = waves.Uniform("Time") // panics for a name the shader lacks
	tintVar = waves.Uniform("Tint")
	values  = waves.NewValues()
)

values.Float(timeVar, float32(t)).Color(tintVar, s.Palette.Accent)
waves.Draw(p, r, shader.Options{Values: values})
```

每个设置方法都会检查变量的类型（`Float`、`Vec2` 到 `Vec4`、`Int`、`Uint`、`Bool`，以及用于向量、矩阵和数组的 `Floats`、`Ints` 和 `Uints`），类型不符时 panic，数字过多时也一样；绘制会复制这些值，因此一个 `Values` 可以服务每次绘制。`Options.Uniforms` 随后用它包含的名称覆盖这些值。

## 图像

着色器从 `Options.Images` 读取最多四个 `*ui.Bitmap` 图像，以像素为单位，从图像左上角算起：

| 函数 | |
| --- | --- |
| `image0At(p vec2) vec4` | `p` 处的像素，图像之外为透明 |
| `image0Sample(p vec2) vec4` | `p` 周围四个像素的混合值，超出边缘时取边缘值 |
| `image0Size() vec2` | 图像的像素尺寸 |

以及 `image1At` 到 `image3At` 等。`rectSize()` 返回着色器填充的矩形的尺寸（以 DIP 为单位），`pixelScale()` 返回每 DIP 的像素数。

绘制到[画布](drawing.md#画布)中的着色器可以作为另一个着色器的输入，就像效果的多个处理遍那样：一遍在少量采样点上计算一个场并写入一个小画布，下一遍在窗口的每个像素上采样读取它（`Canvas.Bitmap`）：

```go
field := ui.NewCanvas(cols, rows)

box.Draw(func(p *ui.Painter, r ui.Rect) {
	field.Draw(p, func(cp *ui.Painter) {
		windShader.Draw(cp, ui.Rect{W: float32(cols), H: float32(rows)}, shader.Options{Uniforms: wind})
	})
	glyphShader.Draw(p, r, shader.Options{Images: [4]*ui.Bitmap{field.Bitmap(), atlas}})
})
```

## 错误和开销

`Compile` 报告着色器的错误及其所在的行；着色器只编译一次，用 `MustCompile` 作为包变量。`Compile` 大约需要一毫秒：它检查着色器，并把它翻译为 GPU 的语言（Metal、HLSL 或 GLSL），之后由 GPU 驱动编译。在 macOS 和 Windows 上，`Compile` 在单独的 goroutine 中启动这次编译，使包级别的着色器在第一帧之前就绪；这两个平台（以及 Linux 上的 Mesa）会把编译好的管线缓存到磁盘，供以后启动时使用。

着色器在 GPU 上绘制的开销很小，无论它对每个像素做多少计算；在 CPU 上（软件渲染器和 `ui.Tester`）它以解释方式运行，每个像素需要几微秒：整个窗口需要数秒。覆盖窗口大部分区域的着色器可以询问 `p.Accelerated()`，它在这种情况下为 false，在 GPU 渲染器于 CPU 上绘制时（WARP、llvmpipe、SwiftShader）也为 false，然后少画一些，或者什么都不画：

```go
ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
	if !p.Accelerated() {
		return // a backdrop, which the window does without
	}
	backdrop.Draw(p, r, shader.Options{})
})
```

uniform 被设为非数字的值时，`Draw` 会 panic。
