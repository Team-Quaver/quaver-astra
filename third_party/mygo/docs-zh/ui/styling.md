# 样式与主题

元素的外观和布局是**样式属性**，传给 `Element.Style`。`style` 包（以 `s` 导入）为每个属性提供一个函数：`s.Width`、`s.Padding`、`s.Background`……，`s.Of` 把它们打包成一个可以命名和共享的值：

```go
import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var card = s.Of(
	s.Padding(18),
	s.Gap(12),
	s.Radius(10),
	s.Background(s.Palette.Background),
	s.BorderWidth(1),
	s.BorderColor(s.Palette.Border),
	s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, 0.06)}),
)

ui.Column().Style(card).Children(func() {
	// ...
})
```

- **后面的属性优先。** `s.Of(card, s.Radius(4))` 是圆角更小的卡片；列表中的属性包就是它的各个属性放在那个位置：`.Style(s.Width(10), card, s.Width(20))` 宽 20。
- **属性设置的就是给它的值**，`0` 和 `false` 也一样：`s.Padding(0)` 去掉按钮的内边距，`s.Italic(false)` 让斜体中的文本保持正体，`s.Width(0)` 宽度为零。没有属性设置的值保持控件或布局的默认值。
- **无类型常量会转换。** `s.Width(240)`、`s.Width(s.Fill)`、`s.Width(s.Percent(50))` 和 `s.Width(s.Auto)` 都是长度；`float32`、`float64` 或 `int` 类型的数值变量也会转换。
- **常量没有开销。** 常量属性不分配内存，`s.Of` 只解码一次它的属性：在 M5 上挂载一个带属性包的元素约 60 ns，一千行共享它时每行也是如此（`BenchmarkStyleMountShared`）。

属性包像列表一样合并到另一个之上：

```go
var activeCard = s.Of(card, s.BorderColor(s.Palette.Accent))
```

`Element.Style` 也这样合并：每次调用都合并到之前的调用之上，因此组件可以返回一个设好样式的元素，调用者再往上添加：

```go
card("Sales", body).Style(s.Width(340)) // 仍是卡片，宽 340
```

会变化的属性（见下文）自成一层：它变化时，仍在之前的属性之上、之后的属性之下。

每个窗口都会驻留不同的样式，因此使用同一样式的成千上万个元素共用一份。

## 会变化的属性

每个属性都接受一个值，或给出值的函数、`*ui.Signal` 或 `*ui.Memo`。元素用**一个绑定**跟随它，随读取的内容变化只写入这一个属性：

```go
ui.Box().Style(s.Width(func() s.Length { return s.Px(w.Get()) }), s.Background(tint))
```

`s.When(cond, attrs...)` 在 `cond` 为真时（一个 bool，或给出 bool 的函数、信号或 memo）启用一个属性包，只用一个绑定跟随条件；属性包只解码一次：

```go
ui.Text(t.Title).Style(title, s.When(t.Done, struck))
```

`s.Dynamic` 由再次运行的 Go 代码给出属性，适合用代码更容易表达的样式；它每次都解码返回的属性，所以优先使用传入函数的属性，以及配合预先创建的属性包的 `s.When`：

```go
ui.Box().Style(s.Dynamic(func() s.Attr {
	if online.Get() {
		return s.Of(dot, s.Background(s.Palette.Success))
	}
	return dot
}))
```

样式变化时，引擎逐个属性比较新旧样式，只做变化所需的工作：颜色变化只重绘，宽度变化会重新布局，字号变化会重新塑形文本（见[样式改动的开销](performance.md#样式改动的开销)）。

动画值（`ui.NewAnimated`）在绘制时移动姿态或改变不透明度，完全不运行绑定：`ui.LivePose(ui.AnimatedPose{X: x})` 和 `ui.LiveOpacity(fade)`（见[动效](motion.md)）。

状态、`s.Enter`、`s.Exit` 和 `s.When` 中的属性都是常量：状态中的状态，或状态中会变化的属性，会 panic，`mygo vet` 会报告它们。

## 盒子和文本属性

- **背景和边框：** `s.Background`、`s.BorderWidth`、`s.BorderColor`、`s.Radius`（在 macOS 上以连续曲线绘制，其他平台为圆弧），或用 `s.Radius(tl, tr, br, bl)` 分别设置各个角。边框位于元素尺寸之内（`border-box`）。
- **每边宽度不同的边框：** `s.BorderWidth(0, 0, 1, 0)`（标题下方的一条线），如同四个值的 CSS `border-width`；宽度为 0 的一边不绘制。`s.BorderStyle(s.Dashed)` 画出虚线，每段约为该边宽度的三倍，两端各有一段；`s.Solid` 是默认值。
- **渐变：** `ui.GradientFill` 绘制 `*ui.LinearGradient`、`*ui.RadialGradient`、`*ui.ConicGradient` 或 `*ui.Stripes` 来代替背景（条纹画在背景之上），`ui.BorderGradient` 绘制边框（见[渐变、阴影和圆角](#渐变阴影和圆角)）。
- **阴影：** `s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset}, more...)`，每个画在之前的之上；`[]s.BoxShadow`，或给出它的函数、信号或 memo，给出其中所有阴影，可以变化。
- **裁剪：** `s.ClipInset(s.Inset{Top, Right, Bottom, Left, Percent, Radius})` 把元素及其子元素裁剪到向内收缩的方框，如 CSS 的 `clip-path: inset()`；被隐藏的部分不接受单击。
- **不透明度：** `s.Opacity(0.5)`（`0` 到 `1`；未设置时不透明）把元素及其内部内容作为一个整体淡化，与 CSS 的 opacity 相同：相互重叠的子元素或叠在元素背景上的内容显示为一张该不透明度的图像，而不是彼此透出。
- **姿态：** `s.Pose(s.Transform{X, Y, XPercent, YPercent, Scale, Rotate, OriginX, OriginY})`，或它的一部分（`s.X`、`s.Y`、`s.Translate`、`s.Scale`、`s.Rotate`、`s.Origin`……），在绘制时移动、缩放和旋转元素，不影响布局（见[动效](motion.md#姿态)）。
- **光标：** `s.Cursor` 接受任何 `s.Cursor...` 值（`s.CursorPointer`、`s.CursorText`、`s.CursorGrab`、`s.CursorGrabbing`、`s.CursorMove`、`s.CursorResizeEW`、`s.CursorResizeNS`、`s.CursorResizeColumn`、`s.CursorResizeRow`、`s.CursorNotAllowed`、`s.CursorCrosshair`、`s.CursorNone`、`s.CursorProgress`、`s.CursorWait`、`s.CursorHelp`、`s.CursorCell`、`s.CursorZoomIn`、`s.CursorZoomOut`、`s.CursorAllScroll`、`s.CursorNoDrop`……）。
- **文本（由后代继承）：** `s.Font`、`s.FontSize`、`s.FontWeight`（`s.Thin` 100、`s.Light` 300、`s.Regular` 400、`s.Medium` 500、`s.Semibold` 600、`s.Bold` 700、`s.Black` 900）、`s.Italic`、`s.TextColor`、`s.LineHeight`（`FontSize` 的倍数）、`s.LetterSpacing`、`s.TextAlign`（`s.Start`、`s.Center`、`s.End`）、`s.NoWrap`、`s.Underline`、`s.Strikethrough`。由设置它的最近的元素给出，`false` 和 `0` 也一样。`s.MaxLines` 以 `"…"` 截断单个文本元素；`s.SingleLine` 让它保持在一行、以 `"…"` 截断，行可以把它缩到没有；两者都不被继承。

布局属性（`s.Width`、`s.Height`、`s.Padding`、`s.Gap`、`s.Align`、`s.Justify`、`s.Overflow`、`s.Position`……）见[布局](layout.md)。

## 渐变、阴影和圆角

渐变是独立的值：作为包变量只创建一次，这样不变的样式比较起来相同，不产生任何开销。

```go
var sunset = ui.LinearGradient{Angle: 135, Oklab: true, Stops: []ui.GradientStop{
	{Color: s.Hex("#f97316"), At: 0},
	{Color: s.Hex("#db2777"), At: 1},
}}

var card = s.Of(
	ui.GradientFill(sunset),
	s.Radius(16, 16, 4, 4),
	s.Shadow(
		s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.12)},
		s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.08)},
		s.BoxShadow{Y: 1, Color: s.RGBA(255, 255, 255, 0.5), Inset: true},
	),
)
```

- `ui.LinearGradient` 沿 `Angle`（同 CSS：0 向上，90 向右）从 `From` 到 `To` 延伸，或经过 `Stops`；`ui.RadialGradient` 从 `Center`（方框的比例位置）扩散到 `Radius` DIP，或扩散到最远的角；`ui.ConicGradient` 从 `Angle` 起围绕 `Center` 旋转。`Oklab: true` 在 Oklab 中混合它们的颜色，如 CSS 的 `in oklab`。
- `ui.Stripes{Color, Width, Gap, Angle}` 在背景之上绘制条纹，如进度条的条纹。
- `ui.BorderGradient` 用渐变绘制边框，画在背景之上，背景保持不变。
- 外阴影画在背景之下，内阴影（`Inset: true`）画在背景之上、边框之内，每个阴影都画在之前的阴影之上。

## 遮罩、图层和模糊

- `Element.Mask(layers...)` 按遮罩的 alpha 显示元素，如 CSS 的 `mask`：每个 `ui.Mask` 是一个横跨其方框（`ui.MaskBorderBox`、`ui.MaskPaddingBox` 或 `ui.MaskContentBox`）的渐变（`Image`），与其下方的遮罩合成（`ui.MaskAdd`、`ui.MaskSubtract`、`ui.MaskIntersect`、`ui.MaskExclude`），第一个位于其他遮罩之上。横跨边框盒的单个渐变在绘制时直接遮罩；多个图层则为每种尺寸生成一次遮罩。

```go
var fadeOut = ui.LinearGradient{Angle: 180, From: s.RGB(0, 0, 0), To: s.Transparent}

ui.ScrollView().Mask(ui.Mask{Image: fadeOut})
```

- `Element.Cache()` 把元素及其子元素绘制的内容保存在 GPU 的位图中，各帧把它当作一张图像绘制，如 Flutter 的 `RepaintBoundary`：用于绘制开销大、且旁边有内容在变化的静止子树。它的姿态和不透明度只移动位图；只有内部内容变化时才重新渲染。
- `Element.Blur(sigma)` 把元素及其子元素模糊 `sigma` DIP，如 CSS 的 `filter: blur()`，作用于与 `Cache` 所保存的相同的位图：信号或过渡改变模糊程度时，只重新模糊该位图，不重绘内部内容。

## 交互状态

交互状态是包含属性的属性，生效期间合并到元素的样式之上：`s.FocusWithin`、`s.Hover`、`s.Pressed`、`s.Focused`、`s.FocusVisible`、`s.Disabled`、`s.Checked`、`s.Invalid`，每个都在前面的之上。它们不需要绑定或事件处理器：

```go
var pill = s.Of(
	s.Padding(6, 14),
	s.Radius(999),
	s.Background(s.Palette.Surface),
	s.Hover(s.Background(s.Palette.SurfaceHover)),
	s.Pressed(s.Background(s.Palette.SurfacePressed)),
	s.Disabled(s.Opacity(0.45)),
)
```

无论元素怎样获得焦点，`Focused` 都会生效；`FocusVisible` 只在键盘（或辅助技术）给它焦点时生效，如同 CSS 的 `:focus-visible`，合并在 `Focused` 之上。用它做按 Tab 到达元素时显示、点击时不显示的焦点环或高亮：

```go
var swatch = s.Of(
	s.Radius(6),
	s.FocusVisible(s.BorderWidth(2), s.BorderColor(s.Palette.Focus)),
)
```

`FocusWithin` 在元素或其内部任何元素拥有焦点时生效，如同 CSS 的 `:focus-within`，无论焦点来自点击还是 Tab：例如输入框正在输入时点亮的字段边框。

`Checked` 在元素被选中（`.Checked(v)`）时生效，本身没有外观。`.Selected(v)` 选中元素，并给它主题中表示选择的外观：强调色（窗口未以活动状态绘制时变淡），文字使用强调色上的文字颜色。你自己的 `Checked` 样式绘制在它之上：

```go
ui.Row().Selected(func() bool { return current.Get() == id }).Children(func() {
	ui.Text(name)
})
```

### 分组状态

要根据外层元素的状态来设置内层元素的样式，用 `Element.Group()` 把外层元素设为分组，再给内层元素设 `s.GroupHover`、`s.GroupPressed` 或 `s.GroupFocusWithin`，如同 Tailwind 的 `group` 和 `group-hover:`。例如，行被悬停或键盘焦点在行内时才显示的操作按钮：

```go
var (
	row     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(4, 8))
	actions = s.Of(
		s.Opacity(0),
		s.GroupHover(s.Opacity(1)),
		s.GroupFocusWithin(s.Opacity(1)),
		ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}),
	)
)

ui.For(files, fileKey, func(f *File) {
	ui.Row().Group().Style(row).Children(func() {
		ui.Text(f.Name).Style(s.Grow(1))
		ui.Row().Style(actions).Children(func() {
			ui.Button("Rename").OnClick(func() { rename(f) })
			ui.Button("Delete").OnClick(func() { remove(f) })
		})
	})
})
```

- `GroupHover` 在指针位于分组之上时生效：在它自己的空间上，或在其内部的任何元素上。分组在整个盒子上跟随指针，与设了 `Hover` 样式的元素一样。
- `GroupPressed` 在分组或其内部的某个元素被按下时生效，无论是指针按下还是在拥有焦点的按钮上按住空格，如同 CSS 的 `:active`。
- `GroupFocusWithin` 在分组或其内部的某个元素拥有焦点时生效。
- 元素跟随离它**最近**的外层分组，因此分组可以嵌套：卡片的页脚跟随卡片，卡片中的行内元素跟随该行。（Tailwind 不带名字的 `group-hover:` 会匹配任何被悬停的祖先分组，所以它还提供了具名分组；跟随最近的分组就不需要名字。）元素自己的分组样式不跟随它自身，即使它是分组：它们跟随它外层的分组。

分组的状态先合并，元素自己的状态在其上，因此完整的顺序是 `GroupFocusWithin`、`GroupHover`、`GroupPressed`、`FocusWithin`、`Hover`、`Pressed`、`Focused`、`FocusVisible`、`Disabled`、`Checked`、`Invalid`：在 `Hover` 时变暗的按钮，在被悬停的行中仍会变暗。

分组状态的开销与元素自身的状态相同：不运行绑定，分组状态变化时只重新解析其内部带分组样式的元素的样式，每个分组在这些元素挂载、移动和卸载时维护它们的列表。参见[样式改动的开销](performance.md#样式改动的开销)。优先使用它们，而不是 `OnHover` 加信号和样式函数，后者每次变化都运行一个绑定并构建一整个样式。

内置控件在你的样式之下设置自己的基础样式，因此 `ui.Button("Save").Style(pill)` 会合并到按钮的默认样式之上。你设置的宽度或高度会取代控件在该方向上自己的最大值，例如 `ui.Dialog` 面板的 560 DIP，除非它是按内容确定的尺寸（`Auto`、`MinContent`、`MaxContent`、`Fit`）；你自己设置的最大值仍然有效。编写自己的可复用组件时，用 `Element.BaseStyle` 设置默认样式，让调用者可以用 `Element.Style` 覆盖它们。

状态的样式也逐个属性合并，你的在控件的之上。`ui.Link` 悬停时带下划线；给它一个悬停颜色，下划线仍然保留：

```go
ui.Link("Docs", url).Style(s.Hover(s.TextColor(s.Palette.Text)))
```

空的状态会去掉控件自己的：`s.Hover()` 让链接悬停时没有任何变化，`s.Enter(), s.Exit()` 让菜单打开和关闭时不移动。`s.Enter` 和 `s.Exit` 的合并方式与状态相同。

### 条件

`s.When(cond, attrs...)` 是应用自己的状态：`cond` 为真时它的属性生效，其中可以包含状态。

```go
var (
	selected = s.Of(s.Background(s.Palette.Selection), s.Hover(s.Background(s.Palette.Selection)))
	row      = s.Of(s.Padding(4, 8), s.Hover(s.Background(s.Palette.SurfaceHover)))
)

ui.Row().Style(row, s.When(func() bool { return picked.Get() == id }, selected))
```

## 颜色

用 `style` 包创建颜色：

- `s.RGB(r, g, b)` 和 `s.RGBA(r, g, b, alpha)`。
- `s.Hex("#2563eb")`（接受 `#rgb`、`#rgba`、`#rrggbb`、`#rrggbbaa`；输入无效时 panic）和 `s.ParseHex(str)`（返回错误）。
- `s.Transparent`，什么也没有的颜色。零值 `s.Color{}` 不是颜色：属性接到它时什么也不设置。
- `c.Alpha(a)` 缩放 alpha，同时保留主题令牌。
- `c.Mix(other, t)` 在 sRGB 中混合两种颜色，`c.MixOklab(other, t)` 在 Oklab 中混合，如 CSS 的 `color-mix(in oklab)`：两种饱和颜色之间的中间色更明亮。
- `c.Over(base)` 按渲染器混合颜色的方式把 `c` 画在 `base` 之上（source-over）：`s.RGBA(0, 0, 0, 0.06).Over(card)` 就是半透明的悬停色叠在卡片上呈现出的不透明颜色。底色半透明时，结果的不透明度是两者叠加后的不透明度。
- `s.Oklch(l, c, h)` 和 `s.P3(r, g, b)` 创建超出 sRGB 的颜色，如 CSS 的 `oklch()` 和 `color(display-p3)`。屏幕显示广色域的窗口（如 Mac 的 Display P3）在 GPU 上按原样绘制它们，包括填充、边框、阴影、渐变、文本和着色器的 uniform；在其他地方以及 CPU 上，它们绘制为最接近的 sRGB 颜色。

### 主题令牌和自适应颜色对

- **`s.Palette`** 指代当前主题的 22 种颜色：`Background`、`Surface`、`SurfaceHover`、`SurfacePressed`、`Border`、`Text`、`TextMuted`、`Accent`、`AccentHover`、`AccentPressed`、`AccentText`、`Danger`、`Warning`、`Success`、`Selection`、`Focus`、`Scrollbar`、`BorderStrong`、`Inverse` 和 `InverseText`（反转的主题，浅色主题中为深色，深色主题中为浅色，让工具提示和 toast 从下面的内容中突出），以及 `MenuHighlight` 和 `MenuHighlightText`（在窗口中绘制的菜单、选择器和组合框中高亮项的颜色，主题未设置时使用强调色）。
- **`s.LightDark(light, dark)`** 创建一个自适应颜色，在绘制时于浅色主题中解析为 `light`，在深色主题中解析为 `dark`，无需绑定（作为包变量只定义一次；最多追踪 224 个不同的颜色对）：

```go
var calloutBg = s.LightDark(s.Hex("#fef3c7"), s.Hex("#422006"))
```

颜色对按两侧分别混合：`calloutBg.Mix(s.Hex("#ffffff"), 0.2)` 是另一个颜色对，由混合后的浅色和深色组成（同样只混合一次）；`Over` 把颜色对画在某个颜色之上，或把某个颜色画在颜色对之上，也按两侧分别计算。`s.Palette` 令牌本身没有可供混合的颜色：先解析它。

`s.Palette` 令牌和 `s.LightDark` 颜色对在属性和 `ui.Painter` 中都会自动解析。自定义代码需要具体的 RGBA 值时，调用 `theme.Resolve(c)`：

```go
rgba := c.Theme().Resolve(s.Palette.Accent)
```

## 材质和效果

- `Element.Material(m)`（响应式材质用 `Element.MaterialFunc(fn)`）在边框之下绘制一个 `ui.Material` 来代替 `Background`，如 [Liquid Glass](../plugins/glass.md)。
- `Element.NativeGlass(spec)` 在支持的地方请求系统的玻璃效果（`c.NativeGlassSupported()`）。
- `Element.Effect(fx)` 通过 GPU 着色器效果渲染元素及其子元素（见[着色器](shaders.md)）。
- `Element.Mask`、`Element.Cache` 和 `Element.Blur`（见[遮罩、图层和模糊](#遮罩图层和模糊)）。

## 主题和偏好设置

默认情况下，每个窗口都用 `ui.LightTheme()` 和 `ui.DarkTheme()` 跟随系统的浅色或深色外观。在 `c := ui.Current()` 上自定义主题：

```go
c := ui.Current()
t := *ui.LightTheme()
t.Accent = s.Hex("#7c3aed")
t.AccentHover = s.Hex("#6d28d9")
t.AccentPressed = s.Hex("#5b21b6")
t.Radius = 8
c.SetTheme(&t)
```

- `c.Theme()` 返回窗口当前的 `*ui.Theme`。
- `c.SetTheme(t)` 把窗口锁定为 `t`；`c.SetTheme(nil)` 恢复跟随系统外观。
- `c.SetThemes(light, dark)` 以你自己的一对主题跟随系统的浅色/深色设置（`c.SetThemes(nil, nil)` 恢复默认值）。
- `ui.Theme` 包含 `Dark`、20 种调色板颜色、`Radius`、`FontSize`、`Font`、`Spacing`、`FocusRingWidth`、`FocusRingOffset`、`ScrollbarWidth`、`ScrollbarStyle`、`TooltipDelay`（默认 `0.6s`；为负时立即显示）和 `TooltipWarm`（一条提示隐藏后多久之内下一条立即显示；为负时从不）。
- `Theme.Space(n)` 返回主题 `Spacing`（默认 4 DIP）的 `n` 倍，`Theme.Rem(n)` 返回它 `FontSize` 的 `n` 倍，如同 CSS 的 `rem`，让应用自己的元素保持一致的比例：`Spacing` 更大的主题会把它们排得更开。内置控件也随所在主题（窗口的或 `Themed` 的）的 `Spacing` 缩放：它们按 4 设计的内边距、间距和尺寸随之变化（3 紧凑，5 宽松），你自己组件的基础样式（`Element.BaseStyle`）也一样；`Style` 设置的保持不变。

```go
t := ui.Current().Theme()
ui.Column().Style(s.Gap(t.Space(2)), s.Padding(t.Space(4)))
ui.Icon(star).Style(s.Width(t.Rem(1.25)))
```

- `Theme.Radius`（默认主题中为 6）决定所在主题（窗口的或 `Themed` 的）中内置控件的圆角：按钮、输入框、分段控件和标签页、菜单和弹出框，以及列表、树和表格的行。比按钮更圆或更方的圆角（菜单的 8、分段的 4）随之变化，最小为 0。用 `s.Radius` 在元素上设置的圆角保持不变。
- `ScrollbarStyle` 设置窗口中滚动条的样式（见[滚动视图](scroll.md#滚动条)）。
- 获得键盘焦点的控件会自动以 `Theme.Focus` 绘制焦点环，宽 `Theme.FocusRingWidth` 个 DIP（默认为 2），位于其边缘之外 `Theme.FocusRingOffset` 个 DIP（1）；元素自己的焦点环见[自定义控件](custom-widgets.md#焦点环和禁用外观)。

`c.Preferences()`（在 `Draw` 中为 `p.Preferences()`）返回桌面的辅助功能偏好设置，窗口会实时跟踪它们：

- `ReduceMotion`：用户希望减少动效（见[动效](motion.md)）。
- `ReduceTransparency`：用户希望用不透明的表面代替半透明材质。
- `HighContrast`：用户希望提高对比度。
- `Accent`：系统的强调色，系统没有强调色时不设置。
- `TextScale`：用户希望把文本放大多少，默认为 1（Windows 和 GNOME 的文本大小设置）。
- `Pointer` 和 `AnyPointer`：主指针以及最精确的指针有多精确（`PointerFine`、`PointerCoarse`、`PointerNone`），如 CSS 的 `pointer` 和 `any-pointer`；`Hover()` 和 `AnyHover()` 指出它们能否悬停，鼠标可以，手指不能。

应用没有设置自己的主题时，窗口的主题会跟随这些设置：强调色、`HighContrast` 下更明显的边框，以及放大 `TextScale` 倍的文本。你自己的主题可以用 `Theme.WithPreferences` 跟随它们，并用 `Theme.WithAccent` 采用你选择的强调色，连同它的悬停和按下色调以及其上的文字颜色：

```go
ui.Effect(func() {
	c.SetTheme(brand.WithPreferences(c.Preferences()))
})
```

不接收键盘输入的窗口以 `Theme.InactiveAccent` 绘制强调色（见[窗口](windows.md#活动隐藏和区域)）。

### 视图局部的主题

`ui.Themed(t)` 以主题 `t` 而不是窗口的主题显示它包含的内容：它是一个列，其中 `s.Palette` 的颜色按 `t` 解析，文本采用 `t` 的 `Font`、`FontSize` 和 `Text`，控件随 `t` 的 `Spacing` 缩放，并绘制 `t` 的 `Background`，除非样式另有设置（`s.Transparent` 保留其后的内容）。创建其元素时 `c.Theme()` 返回 `t`，绘制时 `p.Theme()` 返回 `t`，从其中打开的浮层、菜单、工具提示、对话框和弹出框也采用 `t`。它接受 `*ui.Theme`，或给出主题的函数、信号或 memo，并跟随其变化；`nil` 沿用外围的主题。在不接收键盘输入的窗口中，它的强调色和窗口的一样淡化为 `t` 的 `InactiveAccent`（此时 `p.Theme()` 是淡化后的副本）。主题选择器可以并排预览两种外观：

```go
ui.Row().Style(s.Gap(12)).Children(func() {
	for _, t := range []*ui.Theme{ui.LightTheme(), ui.DarkTheme()} {
		ui.Themed(t).Style(s.Grow(1), s.Padding(16), s.Gap(8), s.Radius(8)).Children(func() {
			ui.Text("Preview")
			ui.Button("OK")
		})
	}
})
```
