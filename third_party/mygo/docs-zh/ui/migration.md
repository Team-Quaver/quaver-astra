# 迁移到 1.0 的 `ui`

MyGo 1.0 用一个保留式、基于信号的引擎取代了即时模式的 `ui` 引擎。在 1.0 之前，你的视图函数（`func(c *ui.Context)`）每帧都运行，任何东西变化时都重建整棵树。在 1.0 中，视图（`func()`）在窗口打开时**只运行一次**；元素只要保持挂载就一直存在，只有绑定到变化信号的属性才会更新、布局和绘制。

## 变化一览

| 1.0 之前（即时模式） | 1.0（保留式，基于信号） |
|---|---|
| `func(c *ui.Context)` 每帧运行 | `func()` 只运行一次；窗口服务通过 `c := ui.Current()` 获取 |
| `ui.Column(c)`、`ui.Button(c, "Save")` | `ui.Column()`、`ui.Button("Save")`（隐式的父元素栈） |
| 普通结构体字段或 `ui.Local(el, key, init)` | `ui.NewSignal(v)`、`ui.NewSignalFunc(v, eq)`、`ui.NewMemo(fn)` |
| `if ui.Button(c, "Save").Clicked() { ... }` | `ui.Button("Save").OnClick(func() { ... })` |
| 绑定的指针（`ui.TextInput(c, &draft)` + `.Submitted()`） | 信号（`ui.TextInput(draft).OnSubmit(...)`、`ui.Checkbox(done, "Done")`、`ui.Slider(vol, 0, 1)`） |
| 视图主体中的普通 `if` 和 `for` | `ui.Show`、`ui.For`、`ui.Dynamic` |
| 链式样式方法（`.Padding(16).Gap(8).Bold()`） | 样式属性 `.Style(s.Padding(16), s.Gap(8), s.FontWeight(s.Bold))`，配合 `s "github.com/egoist/mygo/style"`，用 `s.Of` 打包 |
| `ui.Grid(c).ColumnTracks(ui.FitContent(), ui.Fr(1)).ColumnSpan(2)`、`.Wrap()`、`.GapX(8)` | 在子元素或容器的样式中给出 `s.Columns(s.Tracks(s.FitContent(), s.Fr(1)))`、`s.ColumnSpan(2)`、`s.Wrap(true)`、`s.GapX(8)` |
| `if row.Hovered() { row.Background(t.SurfaceHover) }` | `s.Hover(s.Background(s.Palette.SurfaceHover))`（还有 `s.Pressed`、`s.Focused`、`s.FocusVisible`、`s.Disabled`、`s.Checked`、`s.Invalid`） |
| `t := c.Theme(); ...Background(t.Surface)` | `s.Palette.Surface`、`s.LightDark(light, dark)` 和 `t.Resolve(color)` |
| 用 `ui.Handle` + `.Bind(&h)` 跨帧保持标识 | `ui.Element` 与元素存在得一样久（`.Ref(&el)`、`el.Focus()`、`el.Bounds()`、`el.Valid()`） |
| `ui.Local` + `io.Closer` / `OnUnmount` | `ui.Effect` 和 `ui.OnCleanup` |
| 从 goroutine 调用 `c.Services()` / `win.Update(...)` | 在启动 goroutine 之前获取 `c := ui.Current()`，然后调用 `c.Post(func() { ... })`（或 `win.Update`） |
| `ui.Text(c, fmt.Sprintf("%d items", app.n))` | `ui.Textf("%d items", count)` 或 `ui.Text(func() string { ... })` |
| `Draw` 在每帧重建时运行 | `Draw` 不跟踪信号；用 `Peek` 读取，并从 `Effect` 或处理器中调用 `el.Repaint()` |

## 静默的变化

1.0 的大多数变化会让构建失败，编译器会指出它们。下面这些不会，或者编译器的错误指错了方向：名称还在，意思却变了；或者调用保留了签名，做的却是别的事。逐一检查你的应用用到的每一项。

### 意思变了的名称

旧 `ui` 的这些名称仍然存在，却用于别的东西，所以你得到的错误说的是新东西：

| 1.0 之前 | 1.0 |
|---|---|
| `ui.Effect`，着色器效果（`el.Effect(fx)`） | `ui.ElementEffect`；`ui.Effect(fn)` 在函数读取的信号变化时再次运行它 |
| `ui.Current`，一种 aria-current（`ui.CurrentPage`……） | `ui.AccessCurrent`；`ui.Current()` 返回窗口的 `*ui.Context` |
| `ui.Placement`，时间线中补间开始的位置（`ui.AtTime`……） | `ui.TweenPlacement`；`ui.Placement{Side, Align, Offset}` 放置浮层和菜单 |
| `ui.Transition`，路由器的页面如何相互替换（`ui.TransitionFade`……） | `ui.PageTransition`（`ui.PageAuto`、`ui.PageFade`、`ui.PageMatch`、`ui.PageNone`）；`ui.Transition` 为元素的样式添加动画（见[动画](#动画)） |
| `ui.Selector`，`ListState.Selection` 接收的类型 | 多选用 `*ui.Set[K]`；`ui.Selector[K]`（`ui.NewSelector`）告诉许多读取者信号是否等于它们的键 |
| `ui.Transform`，二维或三维变换 | `ui.Matrix`；`p.Transform(m, fn)` 是绘制器的方法 |

```go
// Pre-1.0
var fx ui.Effect = wave.Effect(opts)
var place ui.Placement = ui.AtTime(500 * time.Millisecond)
router.Transition = ui.TransitionFade

// 1.0
var fx ui.ElementEffect = wave.Effect(opts)
var place ui.TweenPlacement = ui.AtTime(500 * time.Millisecond)
router.Transition = ui.PageFade
```

### 调用不变，行为改变

下面这些原样（或几乎原样）就能编译，做的却是别的事：

- **零值的 `ui.Matrix` 会把平面压扁。** 零值的 `ui.Transform` 什么也不改变；未设置的 `ui.Matrix` 经 `p.Transform` 什么也画不出来。从 `ui.Identity` 开始，或从 `ui.Translation`、`ui.Rotation`、`ui.Scaling` 或 `ui.Skewing` 开始。
- **`style.Color{R, G, B, A}` 字面量会被样式属性忽略。** `style.Color` 内部有一个未导出的 `set` 标记，样式属性用它区分未设置的零色与显式设置的颜色。结构体字面量会使 `set` 保持 false（`IsSet() == false`），因此 `s.Background(s.Color{R: 255, A: 255})` 能通过编译但什么也不画。请使用 `s.RGB`、`s.RGBA`、`s.Hex`、`s.Oklch`、`s.P3` 或 `s.Transparent` 构造颜色。
- **`s.Palette.X.Mix(…)` 和 `.Over(…)` 会按黑色混合。** 调色板令牌是绘制时才解析的符号占位，其 RGB 通道全为 0：只有 `.Alpha(…)` 会保留令牌。在 `s.Palette` 颜色上调用 `.Mix`、`.MixOklab` 或 `.Over` 会与黑色混合。混合颜色请使用 `c.Theme()` 的具体颜色（例如 `t.Surface.Mix(t.Accent, 0.2)`），先用 `c.Theme().Resolve(s.Palette.X)` 解析，或使用 `s.LightDark(light, dark)`。
- **`ui.Auto`（自动外边距）变成了 `s.AutoMargin`，不是 `s.Auto`。** `s.Auto` 是 `style.Length`（`s.Width(s.Auto)`）；自动外边距请用 `s.AutoMargin`（`s.Margin(0, 0, 0, s.AutoMargin)`）。
- **`p.Stroke(r, color, radius, width)` 变成了 `p.Border(r, color, width, radius)`。** 半径和宽度交换了位置，两者都是 `float32`：只改调用的名称，边框的宽度就会等于原来圆角的半径。
- **`Tab()` 和 `Segment()` 不接收索引。** `TabsParts.Tab(i)` 和 `SegmentedParts.Segment(i)` 变成了 `Tab()` 和 `Segment()`：第一次调用创建标签页 0，下一次创建标签页 1。按索引的顺序创建它们。
- **`el.Focus()` 只给一次焦点。** 以前每帧调用它，焦点就一直留在元素上；现在它在调用时给一次焦点，不返回任何东西。在视图中用 `el.AutoFocus()`，它在元素首次显示时聚焦元素；在处理器中调用 `Focus()`。
- **`TimelineOptions.Paused` 只让时间线以暂停状态开始。** 以前设置它时播放头停住不动；现在时间线一直停住，直到调用 `Play()`。在处理器中用 `tl.Pause()` 和 `tl.Play()` 暂停和播放它。
- **`ui.Transition` 默认为更少的属性添加动画。** 旧的 `ElementTransition` 不指定属性时为所有属性添加动画，包括位置和尺寸；不指定属性的 `ui.Transition` 只为绘制的部分添加动画（颜色、不透明度、圆角半径、阴影、裁剪、姿态），位置和尺寸只在指定时才有动画（`Position: true`、`Size: true`）。它的零值 `Animation` 是 `ui.Smooth` 的弹簧，而不是 200 ms 的缓出。`mygo migrate-ui` 会保留 `ElementTransition` 字面量原来的效果：字面量未指定属性时，它写上 `Position`、`Size`、`Colors` 和 `Shadow`；未设置 `Duration` 时，它写上 200 ms 的缓出。
- **`ui.DecodeBitmap` 读取 PNG、JPEG 和 GIF。** WebP 和 BMP 返回错误（`DecodeImage` 和 `DecodeBitmapScaled` 也一样）：这些格式的 Markdown 图片显示替代文本，网络图片显示占位。
- **`ui.TouchStationary` 已移除**，因此 `TouchEnded` 是 2，`TouchCanceled` 是 3：以数字保存的阶段含义变了。
- **`ScrollIntoViewOptions` 只有一个 `Align`**，同时用于两个轴，取代 `Block` 和 `Inline`；零值只滚动到刚好显示出元素为止。
- **窗口的值像信号一样读取。** `c.Theme()`、`c.Preferences()`、`c.Zoom()`、`c.Modifiers()` 和 `c.Direction()` 保留签名：在绑定、记忆值或副作用中读取时会被跟随；在只运行一次的视图主体中读取，得到的是视图创建时的值。`c.Size()`、`c.SafeArea()`、`c.WindowActive()` 以及其他会变化的值返回 `ui.Reader`（见[窗口的上下文](#窗口的上下文)）。
- **语言变化可能让视图重新创建。** 主体原样显示的消息（`ui.Text(locales.Title())`、按钮或复选框的标签）会就地跟随语言，就像以前视图每帧运行时每条消息那样。主体若用这种语言生成了别的文本（与其他文本拼接的消息、`fmt.Sprintf`、用 `c.Locale()` 格式化的日期），语言变化时就会重新创建：应用的信号和它交给控件的状态保持不变，但主体自己创建的信号和打开的菜单会重新开始。要保留它们，就在绑定中生成这样的文本（见[语言变化时](../i18n.md#语言变化时)）。
- **布局给出的信息在视图主体中是空的。** `el.Bounds()`、`el.Shown()`、`el.InView(…)` 和 `el.Truncated()` 描述上一帧；视图在第一帧之前运行。在处理器、绑定或副作用中读取它们。`el.Bounds()` 只读取一次，不被跟随：要跟随元素尺寸的绑定读取 `el.Size()`，一个 `ui.Reader[ui.Size]`。
- **行函数每行只运行一次。** `ListRow.Index()` 和 `Selected()` 在绑定中会被跟随；在行函数的主体中读取，得到的是行创建时的值。
- **`Recorder.Frame(at, fn)` 不再构建视图。** 视图只运行一次；`fn` 在帧之前修改状态，什么也没改变的帧返回前一帧的场景。
- **在读取信号之前因普通值而返回的 watch 再也不会运行。** 旧的视图每帧都运行，所以 `if !dragging { return }` 会在下一帧再次读取 `dragging`。`ui.Watch` 的 compute、`Effect` 或记忆值只跟随上一次运行读取过的信号：第一次运行就因普通 Go 值而返回的，什么信号也没读，什么也不依赖，之后再也不会运行，即使 `dragging` 变为 true 也不会。先读取信号，或把这个值放进信号（见[副作用](data.md#副作用以及信号在哪里写入)）。开发构建会记录这样的 `Watch` 或 `Effect` 及其创建位置，`Tester.StaticEffects()` 返回这些位置，`mygo vet` 会标出这种简单形式。
- **并行的测试轮流运行。** 进程中的所有视图共享一张信号图，所以调用 `t.Parallel` 并使用 `Tester`、`Recorder` 或信号的测试，要先调用 `ui.TakeTurn(t)`；之后它会等待在它之前取得轮次的测试结束（见[测试](testing.md#并行的测试)）。
- **`Tester` 的时钟从一个固定时刻开始**：`time.Unix(1_000_000, 0)`，而不是当前时间，读取时间的代码（`c.Now`、`Painter.Now`）每次运行结果都相同。`TesterOptions.Now` 可以让它从别的时刻开始。每个发送输入的步骤都以一帧结束，把时钟推进 16 ms；`Advance(d)` 推进 `d` 再加上这一帧。

在 `ui` 之外的包中（见 [`ui` 之外的包](#ui-之外的包)）：

- **`ui/editor`：设置字段，然后调用 `Refresh`。** 编辑器在创建时读取 `State` 和 `DiffState` 的字段；之后修改的字段，要调用 `st.Refresh()`（`d.Refresh()`）才会显示。方法会自己刷新。
- **`ui/command`：用 `command.NewState()` 创建状态。** `Open` 和 `Query` 是信号，零值的 `command.State` 会 panic。
- **`ui/markdown` 在每个块显示时读取它的选项**，并且每个块只运行一次 `CodeBlock` 和 `Code`。没有 `OnLink` 时，指向路径的链接不再经过外围的 `ui.Router`。
- **`ui/richtext` 的 `Document` 用于主线程。** 它以前有互斥锁；在 goroutine 中用 `c.Post` 投递编辑。
- **`ui/mobile`：`Zoom.Rotation` 以度为单位**，而不是弧度。
- **`ui/netimage.Image(url)` 加载创建它时的 URL。** 它不再跟随变化的 URL：用 URL 作为元素的键。
- **`plugins/glass`：`Group.Merge` 为 0 表示 24**，即默认的融合程度；负的 `Merge` 让窗格保持分开，就像以前的 0。
- **`plugins/render`：合成的视图只运行一次**，而不是每帧都运行：随帧变化的内容放进绑定，变化的音量用 `VolumeFunc`。
- **`plugins/terminal` 在窗口的快捷键之前收到按键**：`Options.OnKey` 最先看到它们，然后是终端的键绑定和程序，只有它们留下的按键才会到达 `ui.Shortcut`（macOS 上的 Command 键仍然交给应用的快捷键）。
- **`plugins/updater` 的 `Plugin` 和 `New` 显示原 `updater/native` 的原生 UI 窗口**，它已移除，由网页绘制的窗口也已移除：使用 webview 和更新器的应用现在会链接原生 UI。

## 用 `mygo migrate-ui` 迁移

`mygo migrate-ui [dir]` 把目录（默认为当前目录）下的 Go 文件从旧 API 改写为 1.0 的写法。默认情况下，它只列出将要更改的文件和将要留下的 TODO；加上 `-write` 再运行一次才会应用更改，之后请审阅差异。它跳过 `go build ./...` 不包含的内容（以 `.` 或 `_` 开头的目录、`testdata`，以及其他模块，例如放在应用之下的 worktree），以及 `vendor`、`node_modules` 和 `build`；第二次运行不会再改动任何东西。

它改写机械性的部分：

- 去掉 `c *ui.Context` 参数，以及 `ui` 调用和你自己接收上下文的函数的 `c` 参数（`ui.Box(c)` 变成 `ui.Box()`）。仍在使用 `c` 的视图以 `c := ui.Current()` 开头。
- 元素上的一串样式方法变成一次传入属性的 `Style` 调用：`.Padding(16).Gap(8).Bold()` 变成 `.Style(s.Padding(16), s.Gap(8), s.FontWeight(s.Bold))`，并把 `style` 包导入为 `s`（文件中 `s` 已被占用时则用包名）。`.Radius(0)` 变成 `s.Radius(0)`，透明色变成 `s.Transparent`。
- 移动了位置的名称随之更改：`ui.Hex`、`ui.RGBA`、各种对齐方式以及 `style` 包的其他值（`ui.Auto` 变成 `s.AutoMargin`，`ui.ScrollAlign` 变成 `s.Alignment`），颜色保留它们的方法（`Alpha`、`Mix`、`Over`）；主题的颜色（`t.Surface`、`c.Theme().Accent`）变成 `s.Palette` 的颜色，但在 `.Mix`、`.MixOklab` 或 `.Over` 中除外（调色板令牌在其中会按黑色混合）。改名的元素换用新名称（`ui.Scroll` 改为 `ui.ScrollView`，`ui.Progress` 改为 `ui.ProgressBar`）。
- 简单的 `if el.Clicked() { … }`（没有初始化语句，没有 `else`，也没有从中 `return` 或 `break`）变成 `el.OnClick(func() { … })`，`Submitted()` 变成 `OnSubmit`，`c.Shortcut(mods, key)` 变成 `ui.Shortcut(mods, key,
  func() { … })`。`c.Key(k)` 变成元素上的 `.Key(k)`。
- `ui.Text(fmt.Sprintf(…))` 变成 `ui.Textf(…)`。
- 网格变成带 `s.Columns` 的盒子（`ui.Grid(c).Columns(3)` 是一个带 `s.Columns(s.Repeat(3, s.Fr(1)))` 的 `ui.Box`，`ColumnTracks` 和 `RowTracks` 变成 `s.Tracks(…)`），网格的子元素保留它们的 `s.ColumnStart`、`s.ColumnSpan`、`s.RowStart` 和 `s.RowSpan`。行上的 `.Wrap()` 变成 `s.Wrap(true)`；`.Gradient(from, to, angle)` 变成 `ui.GradientFill(ui.LinearGradient{…})`。
- 变成文本输入的样式属性的方法随之改写：`.PlaceholderColor(c)`、`.CaretWidth(w)`、`.CaretColor(c)`。`.Style(…)` 放在元素自身类型的方法之后，比如文本输入的 `.Placeholder(…)`（见[某类元素自己的方法先调用](#某类元素自己的方法先调用)）。
- `ui.ScrollHorizontal(c)` 和 `ui.ScrollBoth(c)` 变成带 `s.Direction(s.Horizontal), s.Overflow(s.ScrollX)` 或 `s.Overflow(s.ScrollBoth)` 的 `ui.ScrollView()`。
- 1.0 用于别的东西的名称换用新名称（`ui.ElementEffect`、`ui.AccessCurrent`、`ui.AccessRole`、`ui.PageTransition` 和 `ui.PageFade`……、`ui.Matrix`，其中 `ui.Transform{}` 变成 `ui.Identity`），其他改了名的也一样（`ui.KeyboardKind`……）。
- `p.Stroke(r, c, radius, width)` 变成 `p.Border(r, c, width, radius)`，`p.Transform(t, ox, oy, fn)` 变成 `p.Transform(t.Around(ox, oy), fn)`。
- `TabsBase` 和 `SegmentedBase` 去掉数量参数，`Tab(i)` 和 `Segment(i)` 去掉索引。
- `.Shrink(0)` 变成 `s.NoShrink(true)`，其他系数变成 `s.Shrink(f)`：`s.Shrink(1)` 也一样，它让保持自身尺寸的控件（如复选框或标签页）可以收缩，就像 `.Shrink(1)` 以前那样。
- `.Transition(ui.ElementTransition{…})` 变成 `ui.Animate(&ui.Transition{…})`，保留原来的动画效果（见[静默的变化](#调用不变行为改变)）；带有 `Enter` 或 `Exit` 的会留下 TODO，因为它们已改为属性 `s.Enter` 和 `s.Exit`。
- `plugins/updater/native` 的 `Plugin` 和 `New` 变成 `plugins/updater` 的，它们显示更新器的窗口。
- 其他包中：`doc.SetAlign(ui.Center)` 变成 `doc.SetAlign(richtext.AlignCenter)`，`richtext.DefaultTheme(t)` 变成 `richtext.DefaultTheme()`，`glass.NewGroup(c)` 变成 `glass.NewGroup(glass.Group{})`，以指针形式传入的可选颜色（`&t.Surface`）变成值。
- 由 `ui.Span` 字面量组成的 `ui.RichText(c, spans…)` 变成由 `ui.Text` 文本段组成的 `ui.RichText(func() { … })`，它的 `.Children(fn)` 移入其中；以其他方式给出的文本段变成 `ui.Spans(…)`。每个 `ui.Span` 字面量的外观移入它的 `Style`（见[富文本](#富文本)）。

需要你做决定的地方，会在上方加一条 `// TODO(mygo 1.0): …` 注释，命令会列出每一条及其文件和行：

- 处理器修改、而视图现在只读取一次的状态：把它放进信号，并把信号或函数交给显示它的元素；
- 传给输入控件的指针（`ui.TextInput(&draft)`），它们现在接收信号；
- 创建元素并依赖状态（应用的字段、指针、包级变量、`ui` 的查询，或由它们得到的局部变量）的 `if`、`for` 和 `switch` 语句，它们现在只运行一次：改用 `ui.Show`、`ui.For` 或 `ui.Dynamic`。只依赖普通参数、常量或字面量的保持原样；
- 已经移除的轮询和 API（`Hovered()`、`DoubleClicked()`、`ui.Local`、`ui.Handle`……），以及取代它们的写法（见 [1.0 不包含的内容](#10-不包含的内容)）；
- 在元素创建之后对它调用的样式方法；
- 传入会变化的值的样式方法，比如应用的字段或某一帧的 `Interpolate`：它们变成的属性只创建一次，所以改为传一个函数（`s.Width(func() s.Length { … })`）；
- 它能找到的[静默的变化](#静默的变化)：按旧索引顺序调用的 `Tab()` 和 `Segment()`、`Focus()`、`AlertDialog` 的返回值、`Switch` 的标签、`TooltipBase` 的文本、`ui.Placement`、`ui.Selector`、`ui.Pose` 的 `Fade`、`c.Size()`、`c.WindowActive()`、`el.InView()` 和 `el.Truncated()` 返回的读取器，以及 `c.After(d)`；
- 富文本在 1.0 中以其他方式实现的部分：`DrawObjects`，以及文本段的 `Lang` 或 `NoLetterSpacing`。

用点号导入 `ui` 的文件保持原样。处理完 TODO 后，运行 `mygo vet`。

## 用 `mygo vet` 检查

`mygo vet [dir]` 先运行 Go vet，再检查原生 UI 中 1.0 模型可能引发的错误（见 [CLI](../cli.md#mygo-vet)）。每条发现都带有文件和行：

- **在绑定之外读取。** 在视图或组件主体中调用信号的 `Get`（记忆值的、`Selector` 的 `Is`、`Async` 或路由器的读取），只在元素创建时运行一次，此后不再更新：把信号或函数传给属性，在 `Show`、`For`、`Dynamic`、`Watch` 或 `Effect` 中读取它，或者确实只需读取一次时用 `Peek`。用 `fmt` 格式化 `*ui.Signal` 也是一样。这是 `Tester.Untracked` 的静态版本。
- **在视图之外创建元素。** 在处理器、goroutine、`init` 或包变量中创建元素会 panic；在绑定的函数（属性的、`Effect` 的）中创建，则每次变化都会重新创建。应修改信号，让 `Show`、`For` 或 `Dynamic` 创建它。
- **`Draw` 读取信号。** `Draw` 不跟踪：用 `Peek`，并从 `Effect` 中调用 `el.Repaint()`。
- **在 goroutine 或 `init` 中调用 `ui.Current()`。** 在窗口的线程之外调用它会 panic：在视图中、启动 goroutine 之前获取它，再用 `Post` 投递回来。
- **在处理器之外写入。** 在绑定运行时设置信号会导致循环或闪烁；在视图主体或 `Effect` 中设置会在应用运行时被报告（`Tester.OwnedWrites`）；在 goroutine 中设置则会产生竞争。在处理器或 `Watch` 的 apply 中写入，在创建信号时就给它值，或用 `Post` 投递写入。在主体或副作用中调用 `ui.Refresh` 同样会被报告。
- **在绑定中创建信号。** 在属性的函数中调用 `ui.NewSignal`，每次变化都会创建一个新信号。
- **在读取信号之前就返回的 watch。** `ui.Watch` 的 compute 或 `ui.Effect` 一开始就用 `if` 判断一个在别处被赋值的捕获变量并返回，此前没有读取任何信号：如果第一次运行在那里返回，它就什么也不依赖，之后再也不会运行。只会标出这种简单形式（调用了函数的条件可能读取了信号）；它是 `Tester.StaticEffects` 的静态对应。
- **不稳定的 `For` 键。** 常量键，或函数所得条目的地址，会让每一行都相同，或每次都是新的一行。
- **会 panic 的属性。** 状态中的状态（`s.Hover(s.Pressed(…))`）、状态中的 `s.Enter` 或 `s.Exit`，状态或 `s.When` 中会变化的属性（传入函数、信号或 memo 的属性，`s.When`、`s.Dynamic`、`ui.LiveOpacity`、`ui.LivePose`），以及与更多值一起传入的函数、信号或 memo（`s.Padding(fn, 8)`）。

这些检查会跟踪哪个函数在哪里运行：传给 `OnClick` 的函数字面量是处理器，传给 `Text` 属性的是绑定，传给 `go` 的是 goroutine；具名函数按其调用者赋予它的角色检查，角色未知时则完全不检查，因此发现很少出错。测试（`_test.go` 文件）不检查。

## 迁移前后

1.0 之前的一个小计数器和可筛选列表：

```go
// Pre-1.0
type App struct {
	count int
	draft string
	items []string
}

func (a *App) view(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Padding(16).Gap(8).Children(func() {
		ui.Text(c, fmt.Sprintf("%d", a.count)).FontSize(32).Bold()
		if ui.PrimaryButton(c, "+").Clicked() {
			a.count++
		}
		if ui.TextInput(c, &a.draft).Placeholder("Add item").Submitted() && a.draft != "" {
			a.items = append(a.items, a.draft)
			a.draft = ""
		}
		if len(a.items) == 0 {
			ui.Text(c, "Empty").TextColor(t.TextMuted)
		} else {
			for i, it := range a.items {
				ui.Text(c.Key(i), it)
			}
		}
	})
}
```

同一个视图在 1.0 中：

```go
// 1.0
import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	page  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(8))
	big   = s.Of(s.FontSize(32), s.FontWeight(s.Bold))
	muted = s.TextColor(s.Palette.TextMuted)
)

type Item struct {
	ID   int
	Name string
}

func appView() {
	count := ui.NewSignal(0)
	draft := ui.NewSignal("")
	items := ui.NewSignalFunc([]Item(nil), nil)
	add := func() {
		if text := draft.Peek(); text != "" {
			items.Update(func(xs []Item) []Item { return append(xs, Item{ID: len(xs), Name: text}) })
			draft.Set("")
		}
	}

	ui.Column().Style(page).Children(func() {
		ui.Textf("%d", count).Style(big)
		ui.PrimaryButton("+").OnClick(func() { count.Update(func(n int) int { return n + 1 }) })
		ui.TextInput(draft).Placeholder("Add item").OnSubmit(add)
		ui.Show(func() bool { return len(items.Get()) == 0 }, func() {
			ui.Text("Empty").Style(muted)
		}, func() {
			ui.For(items, func(it Item) int { return it.ID }, func(it Item) {
				ui.Text(it.Name)
			})
		})
	})
}
```

## 1.0 不包含的内容

下面这些 1.0 之前的 API 在 1.0 中有意没有同名的对应：

| 1.0 之前 | 1.0 |
|---|---|
| `el.Hovered()`、`el.Pressed()`、`el.Clicked()`、`Changed()`、`Submitted()` | `Hover`/`Pressed` 样式、`.OnHover`、`.OnPress`、`.OnClick`、信号的 `Effect` 或 `Watch`、`.OnSubmit` |
| `el.DoubleClicked()` | `.OnPointer(func(ev ui.PointerEvent) { … })`，判断 `ev.Kind == ui.PointerPress && ev.Clicks == 2` |
| `el.RightClicked()` | `.ContextMenu(func(m *ui.Menu) { … })`，或 `ev.Button == 1` 的 `.OnPointer` |
| `ui.Local`、`ui.Handle`、`OnUnmount` | 组件中的 `ui.NewSignal`、带 `.Ref(&el)` 的 `ui.Element`、`ui.OnCleanup` |
| `ui.ToastBase(c, t)` | `ui.ToastViewportBase(viewport, toast)`：`toast` 得到每条提示的 `ToastParts`；用 `c.AddToast` 添加提示 |
| `p.MeasureText(width, spans…)`、`c.MeasureText` | `ui.ShapeText(s, style, width)`（在 `Draw` 中用 `p.ShapeText`），以及排版结果的 `Width` 和 `Height` |
| `p.TextLine(l, x, y, colorAt)` | `p.TextColored(l, x, y, color, colorAt)` |
| `ui.Grid`、`ui.Fr`、`ui.GridState` | 带 `s.Columns`（`s.Tracks`、`s.Fr`）的 `ui.Box`；很长的虚拟化网格用 `ui.GridView` |

下面这些保留下来，采用 1.0 的形式：`TruncateMiddle`、`TruncateStart` 和 `PreserveSpaces` 是 `ui.Element` 的方法；`MaxLength` 和 `OnPaste` 是文本输入和文本区域的方法，文本区域也有 `Keyboard`、`ReturnKey` 和 `Autofill`；文本输入和文本区域的 `TextRanges` 接收列表 `.TextRanges([]ui.TextRange{r1, r2})`，或给出它的函数、信号或 memo，并随文本变化而跟随；文本区域的 `TrackLines()` 返回 `ui.Reader[ui.TextLines]`，有同样的 `Count`、`Top`、`Height`、`At` 和 `Rows`，以及文本区域的 `Origin` 和 `ScrollY`：在 `Draw` 中读取它，并在它变化时重绘（`ui.Effect(func() { lines.Get(); gutter.Repaint() })`）；`PlaceholderColor` 和 `CaretWidth` 是样式属性；`CheckboxState`、`SelectBaseOpen`（接收 `*ui.Signal[bool]`）、`el.Selected(v)`（强调色外观，它也可以跟随函数、信号或 memo）、`TextInputBufferBase`、`TextAreaBufferBase`、`ui.ImageSize`、`ui.SafeToOpen`、`SVG.WithDark` 和 `Painter.StrokePathConicGradient` 保留原名。

## 按领域的变化

其余的变化按你的应用做的事情排列。编译器报错的地方，在这里查找那个名称。

### 窗口的上下文

`c := ui.Current()` 给出窗口的服务。窗口打开期间会变化的东西像信号一样读取：`c.Size()`、`c.SafeArea()`、`c.TitleBar()`、`c.WindowActive()`、`c.WindowHidden()`、`c.Vibrancy()` 和 `c.Region()` 返回 `ui.Reader`，在绑定中调用它的 `Get` 就会跟随它。

```go
// Pre-1.0
w, _ := c.Size()
if w < 600 {
	ui.Text(c, "narrow")
}
if !c.WindowActive() {
	title.TextColor(t.TextMuted)
}

// 1.0
size := c.Size()
ui.Text(func() string {
	if size.Get().Width < 600 {
		return "narrow"
	}
	return "wide"
})
active := c.WindowActive()
ui.Text("Inbox").Style(s.Dynamic(func() s.Attr {
	if active.Get() {
		return s.Attr{}
	}
	return s.TextColor(s.Palette.TextMuted)
}))
```

`c.Theme()`、`c.Locale()`、`c.Preferences()`、`c.Zoom()`、`c.Modifiers()` 和 `c.Direction()` 保留签名，像信号一样读取：在绑定、记忆值和副作用中会被跟随；在只运行一次的视图主体中读取，得到的是读取时的值（语言除外：读取它的主体会在语言变化时重新创建，见[静默的变化](#调用不变行为改变)）。用 `s.Palette` 设置样式，而不是主题的颜色：它无需绑定就会跟随主题。

| 1.0 之前 | 1.0 |
|---|---|
| `c.After(d)`，请求稍后的一帧 | `c.After(d, fn)` 届时运行 `fn`，并返回取消它的函数 |
| `c.AnimationFrame()`、`c.Invalidate()` | 修改信号；动画值（`ui.NewAnimated`、`ui.Spring`）或 `ui.OnFrame` 在变化期间请求帧；在 `Draw` 中用 `p.RepaintNext()` |
| `win.Invalidate()`（`*mygo.Window`），用来显示 goroutine 修改的状态 | 把状态放进信号，在 `c.Post` 或 `win.Update` 中设置它们：`Invalidate` 仍能编译，但只会重绘，不会再次运行任何视图（`migrate-ui` 会在每处调用留下 TODO） |
| `c.Services()` 的 `ReadClipboard()`、`ClipboardFormats()`、`ReadClipboardData(formats…)` 和 `WriteClipboardData(data)` | `c.Clipboard().Text()`、`.Formats()`、`.Data(formats…)` 和 `.SetData(data)`；它的 `WriteClipboard` 和 `OpenURL` 变成上下文的方法 |
| `c.OnShortcut(mods, key, fn)`、`c.OnWindowShortcut(…)` | `ui.Shortcut(mods, key, fn)`，它与创建它的组件存在得一样久 |
| `c.Focused(h)`、`c.FocusWithin(h)`、`c.Resolve(h)` | 在 `ui.Element` 本身上：在绑定中读取 `el.Focused()`、`el.FocusWithin()` 和 `el.FocusVisible()`，焦点移动时绑定会重新运行，或用 `el.OnFocus(fn)`；用属性 `s.Focused` 和 `s.FocusVisible` 为焦点设置样式 |
| `c.Router()` | 你创建的 `*ui.Router`，或页面函数得到的 `*ui.Route` |
| `c.MenuPresentation()`、`c.Valid()` | 已移除（`SetMenuPresentation` 和 `TextSystem` 保留） |

```go
// Pre-1.0
if ui.Button(c, "Copy").Clicked() {
	c.WriteClipboard(text)
	app.copied = true
	c.After(2 * time.Second) // and check the time on the next build
}

// 1.0
ui.Button("Copy").OnClick(func() {
	c.Clipboard().SetText(text)
	copied.Set(true)
	c.After(2*time.Second, func() { copied.Set(false) })
})
```

### 列表、表格、树和网格

`ui.List`、`ui.Table`、`ui.OutlineTable`、`ui.Tree` 和 `ui.GridView` 与 `ui.For` 一样，接收条目本身（切片，或切片的函数、信号或记忆值）和一个键函数，取代 `ListState` 和行数。行函数得到条目。`ListState` 以前保存的东西变成了列表返回的元素的方法：`.Select(sig)` 和 `.SelectMany(set)`（键的 `*ui.Signal[K]` 和 `*ui.Set[K]`，取代 `ListState.Selection` 和 `ui.Selection[K]`）、`.FollowEnd()`、`.FollowAnimation(a)`、`.MoveAnimation(a)`、`.KeepOffset(v)`、`.RowHeight(h)`、`.Reorder(fn)` 和 `.EndReached(fn)`。`el.ItemKey(fn)` 变成键函数，`el.Selection(sel)` 变成 `.Select` 或 `.SelectMany`，`RowWidth` 和 `ScrollWith` 是列表的方法，`ListState.Choose(row)` 变成对传给 `.Select` 的信号调用 `Set`。

```go
// Pre-1.0
app.list.Key = func(i int) any { return app.files[i].Path }
app.list.Selection = &app.chosen // ui.Selection[string]
ui.List(c, &app.list, len(app.files), func(i int) {
	ui.Text(c, app.files[i].Name)
})

// 1.0
chosen := ui.NewSet[string]()
ui.List(files, func(f File) string { return f.Path }, func(f File, r ui.ListRow) {
	ui.Text(f.Name)
}).SelectMany(chosen)
```

`ListRow` 有 `Index()`、`Selected()`、`Focused()` 和 `Element()`；在绑定中读取 `Index()`、`Selected()` 和 `Focused()`。它的 `Hovered`、`Pressed`、`Emphasized`、`ListFocused` 和 `PointerPosition` 已移除：用列表的 `.RowStyle(s.Hover(…))` 设置行的样式。选中的行使用强调色，列表没有焦点时为灰色（`.SelectionColor` 可以改变它；`ListState.KeepAccent` 变成 `.KeepAccent()`）。`RowClicked` 和 `RowDoubleClicked` 变成 `.OnActivate(func(item T))`，用于 Enter 和双击，或者在行的元素上加处理器。

`ui.Table(c, &state, cols, n, func(row, col int))` 变成 `ui.Table(items, key, cols, func(item T, col int))`。`ui.OutlineTable` 和 `ui.Tree` 在键之后接收 `children func(T) []T`。由元素构建的树（`ui.Tree(c, fn)` 配合 `ui.TreeItem(c, label, &open, fn)`）和带 `OutlineState` 的 `ui.Outline` 都变成数据驱动的 `ui.Tree`；哪些条目展开由键的 `*ui.Set[K]` 表示（`.Expanded(set)`），默认是树自己的。`ui.TreeBase` 接收与 `ui.Tree` 相同的参数，但没有它的外观。

```go
// 1.0
ui.Tree(roots, func(n *Node) string { return n.Path }, func(n *Node) []*Node { return n.Kids },
	func(n *Node, r ui.TreeRow) { ui.Text(n.Name) }).Select(current)
```

`ui.GridView(c, &state, n, cellW, cellH, func(i int))` 变成 `ui.GridView(items, key, func(item T, r ui.ListRow)).CellSize(cellW, cellH)`。`Breadcrumbs`、`Select`、`Combobox`、`Autocomplete` 和 `TokenField` 除了切片，也接收条目的函数、信号或记忆值。

### 警告框、浮层和对话框

`ui.AlertDialog` 不再返回被点击按钮的索引：每个按钮是一个带有其动作的 `ui.AlertButton`。`AlertDialogWith` 变成 `ui.AlertButton{Destructive: true}`，`AlertDismissed` 已移除（Escape 关闭警告框，不运行任何东西）。

```go
// Pre-1.0
switch ui.AlertDialog(c, &app.asking, "Save changes?", "Your changes are lost if you don't save them.", "Don't Save", "Save") {
case 0:
	app.discard()
case 1:
	app.save()
}

// 1.0
ui.AlertDialog(asking, "Save changes?", "Your changes are lost if you don't save them.",
	ui.AlertButton{Label: "Don't Save", OnClick: app.discard},
	ui.AlertButton{Label: "Save", OnClick: app.save})
```

`ui.Popover` 的函数得到面板，可选的 `ui.Placement` 指定它的位置。`ui.Modal(c, &open, fn)` 变成 `ui.Dialog(open, func(panel ui.Element))`。`Popover`、`PopoverBase`、`Dialog`、`DialogBase` 和 `AlertDialog` 不返回任何东西：它们在信号为 true 时显示。`el.Dismissed()` 已移除：读取信号。

```go
// Pre-1.0
more := ui.Button(c, "More")
if more.Clicked() {
	app.open = !app.open
}
ui.Popover(c, more, &app.open, func() { ui.Button(c, "Rename") })

// 1.0
more := ui.Button("More").OnClick(func() { open.Set(!open.Peek()) })
ui.Popover(more, open, func(panel ui.Element) {
	ui.Button("Rename")
}, ui.Placement{Side: ui.SideRight})
```

`el.Attach(at, self)` 变成属性 `s.Attach(at, self)`，`el.AttachTo(target, at, self)` 变成 `ui.AttachTo(target, ui.Placement{…}, func(panel ui.Element) { … })`，放在 `Show` 中，在它显示期间存在。`AttachEdgeMargin` 变成 `Placement.EdgeMargin`；`AttachedAnchors` 和 `AttachedOrigin` 变成 `el.AttachedPlacement()`。`el.PressedOutside()`、`PressedInside()` 和 `FocusLeft()` 变成 `.OnPressOutside(fn)`、`.OnPressInside(fn)` 和 `.OnFocusLeave(fn)`；`el.OverlayShortcut(mods, key)` 接收要运行的函数。

`ToastParts.Left()` 和 `Toast.Data` 已移除；提示的各部分（`Title`、`Description`、`Type`、`Action`、`Timeout`……）是字段。

### 菜单和无外观的基础

这些基础返回指针、接收信号，它们的 `Popup` 接收面板的函数和可选的 `ui.Placement`，不返回任何东西：

- `MenuParts.CheckItem(checked bool)` 变成 `CheckItem(*ui.Signal[bool])`，`RadioItem(selected bool)` 变成 `RadioItem(sig, value)`：由菜单勾选和设置它们。`Submenu(item, fn)` 和 `SubmenuItem()` 变成 `Submenu()`，它返回子菜单自己的 `*MenuParts`。`Group(fn)` 把这一行作为 `ui.Element` 交给它的函数。`Open()` 已移除（读取你的信号）；`Close()` 和 `Separator()` 是新增的。菜单项的 `KeepOpen()` 保留。
- `MenuItem.Chosen()` 和 `Highlighted()` 变成 `OnClick(fn)` 和 `OnHighlight(fn)`。`MenuItemContent.Highlighted` 是 `Reader[bool]`；它的 `Context`、`Muted` 和 `Text` 已移除。
- `el.PopoverMenu(build, opts)` 不接收选项：用 `m.Style(…)` 设置菜单的样式。`PopoverMenuButtonOptions.Panel` 和 `Item` 是属性，`Open` 是 `*ui.Signal[bool]`，`At` 和 `Self` 合为一个 `Placement`。
- `SelectParts.Highlight` 和 `SetOpen` 已移除（用 `Close()`，自己的打开信号用 `SelectBaseOpen`）。`ComboboxParts.Chosen()` 变成 `Highlighted()`，它的 `Input` 是 `*ui.TextInputElement`，`Filter()` 和 `Empty(fn)` 是新增的。
- `CollapsibleParts.Panel(fn func())` 变成 `Panel(func(panel ui.Element))`，`Progress()` 已移除：用 `Transition` 为面板添加动画。`AccordionParts.Item(*bool)` 变成 `Item(*ui.Signal[bool])`。
- `TabsBase` 和 `SegmentedBase` 不接收数量，`Tab()` 和 `Segment()` 不接收索引（见[静默的变化](#调用不变行为改变)）。`SegmentedParts.Track` 变成 `Group`。
- `TooltipBase(anchor, fn)` 还接收提示的文本，它同时为辅助技术给锚点命名。
- `ui.NativeGlassMaterial` 和 `ui.MaterialBuilder` 变成 `el.NativeGlass(spec)` 和 `el.MaterialFunc(fn)`。

```go
// Pre-1.0
t := ui.TabsBase(c, &app.tab, len(names))
t.List.Children(func() {
	for i, name := range names {
		t.Tab(i).Children(func() { ui.Text(c, name) })
	}
})

// 1.0
t := ui.TabsBase(selected)
t.List.Children(func() {
	for _, name := range names {
		t.Tab().Children(func() { ui.Text(name) })
	}
})
```

### 带新参数的控件

| 1.0 之前 | 1.0 |
|---|---|
| `ui.Switch(c, &on)` | `ui.Switch(on, "Sync")`：带一个标签，与 `Checkbox` 一样 |
| `ui.Breadcrumbs(c, path, &chosen)` + `.Changed()` | `ui.Breadcrumbs(path, func(i int) { … })` |
| `ui.FindBar(c, &open, &query, matches, &current)` | `ui.FindBar(open, query, func() int { … }, current)`，不返回任何东西 |
| `ui.Image(c, src)`，其中 `src ui.ImageSource` | `ui.Image(func() ui.ImageSource { return src })`：`Image` 接收 `*ui.Bitmap`、`*ui.SVG` 或纹理，或 `ImageSource` 的函数、信号或记忆值，而不是接口值 |
| `ui.Video(c, player)` | `ui.Video(player)`，一个 `*ui.ImageElement` |
| `el.Draggable(&offset, opts)`、`Axis: ui.Horizontal` | `el.Draggable(offset, opts)`，接收 `*ui.Signal[ui.Point]`，`Axis: s.Horizontal`；`Shown` 跟随它滑动时显示的位置，`OnSettle` 告知它已停下 |
| `ui.SliderBase(c, &v, lo, hi).Step(st).Vertical()` | `ui.SliderBase(v, lo, hi, ui.SliderOptions{Step: st, Orientation: ui.Vertical})`；`lo` 和 `hi` 可以是信号或函数 |
| `el.PullToRefresh(&state)` 返回 true | `el.PullToRefresh(refreshing, fn)` |
| `el.FocusBind(&field, value)`、`ui.FocusedValue(c, &field)` | `el.FocusBind(sig, value)`；读取信号 |
| `el.Ref(&ref)`，接收 `ui.Ref` | `el.Ref(&el2)`，接收 `ui.Element` |
| 标记字段上的 `el.Query(&q)` | `Query(sig)`，`*ui.TokenFieldElement` 的方法 |
| 日历上的 `el.Browse()` | `*ui.CalendarElement` 的方法 |
| `el.Mixed()` | `el.AccessMixed(v)`，或 `ui.CheckboxState(sig, label)` 配合 `ui.CheckMixed` |
| `el.IsDisabled()` | 在 `Draw` 中用 `p.Disabled()`，它也考虑包含该元素的各层元素 |
| `el.PassThrough()` | `el.PassThrough(true)`，或像 `IgnoreInput` 一样跟随的函数、信号或 memo |
| `el.Password()`、`el.Grayscale()` | `*ui.TextInputElement` 上的 `.Password(true)`、`*ui.ImageElement` 上的 `.Grayscale(true)`（或 `BoolValue`：函数、信号或 memo），在 `Style` 之前调用 |
| `el.ReplaceText(start, end, s)` | 不变，是 `*ui.TextInputElement` 和 `*ui.TextAreaElement` 的方法：在 `ui.TextInput` 返回的元素上调用它，用 `.Ref` 或变量保存该元素 |
| `el.Composing()` | 不变，是 `*ui.TextInputElement` 和 `*ui.TextAreaElement` 的方法，绑定会跟随它 |
| `ui.KeyboardType`、`ui.ReturnKeyType`、`ui.Capitalization` | `ui.KeyboardKind`、`ui.ReturnKeyKind`、`ui.CapitalizeKind` |
| `ui.Align`、`ui.Cursor`、`ui.BorderStyle`、`ui.Pose` | `style.Alignment`、`style.CursorShape`、`style.LineStyle`（`s.Solid`、`s.Dashed`）、`style.Transform`（它们在 `style` 中的旧名称现在是属性函数） |
| `TextRange.Weight`（`int`） | `style.Weight` |
| `SelectedText.ID` | `SelectedText.Element` |

属性接收一个值，或者要跟随的东西。文本接收字符串，或字符串的函数、信号或记忆值；数字（`Meter`、`Blur`、`Range`……）接收 `int`、`float32` 或 `float64`，或 `func() float64` 或 `*ui.Signal[float64]`，但不接收 `func() float32` 或 `*ui.Signal[float32]`：在函数中转换。`ui.Icon` 和 `ui.Themed` 以同样的方式接收 SVG 和主题。

### 某类元素自己的方法先调用

文本输入和文本区域的方法（`Placeholder`、`OnSubmit`、`OnTextKey`、`OnPaste`、`Password`、`MaxLength`、`ReadOnly`、`Keyboard`、`ReturnKey`、`Autofill`、`AutoComplete`、`Autocorrect`、`Capitalize`、`Search`、`TextSelection`、`SetTextSelection`），图片的方法（`Fit`、`Grayscale`），选项的方法（`FillEqually`、`Choice`）和分栏的方法（`Gap`、`Limits`、`Reset` 和 `Second`，以前是 `SplitGap`、`SplitLimits`、`SplitReset` 和 `SplitSecond`）属于元素自己的类型，例如 `*ui.TextInputElement`。`ui.Element` 的方法（如 `Style`、`OnClick` 或 `Label`）返回普通的 `ui.Element`：先调用类型自己的方法。列表、表格、树和网格有自己的 `Style`，它保留它们的类型。

```go
// Pre-1.0
ui.TextInput(c, &app.query).Padding(4).Placeholder("Search").Submitted()

// 1.0
ui.TextInput(query).Placeholder("Search").OnSubmit(search).Style(field)
```

图片的 `ObjectPosition` 也是 `ui.Image` 返回的 `*ui.ImageElement` 的方法：在 `Style` 之前调用。

### 取代轮询的事件

除了 [1.0 不包含的内容](#10-不包含的内容)中的轮询：

| 1.0 之前 | 1.0 |
|---|---|
| `el.Shortcut(mods, key)`（焦点在元素内时的按键） | `el.OnShortcut(mods, key, fn)`，或 `el.OnKey(func(ev ui.KeyEvent) bool { … })`，返回它是否处理了这个键 |
| `el.ClickModifiers()` | 在元素的 `OnClick` 中调用 `ui.Current().Modifiers()`：点击按下时按住的键，键盘触发的点击则没有 |
| `el.Clicks()`、`PressedButton()`、`PressedPointer()`、`PressCanceled()` | `el.OnPointer(func(ev ui.PointerEvent))`：`ev.Clicks`、`ev.Mods`、`ev.Button`、`ev.Pointer`、`ev.Pressure`、`ev.Kind == ui.PointerCancel` |
| `el.PointerPosition()` | `el.OnPointerMove(func(x, y float32))`、`el.OnHover(func(in bool))` |
| `el.LongPressed()`、`el.Touches()` | `el.OnLongPress(fn)`、`el.OnTouch(func(ui.Touch))` |
| `el.Dragged()` | `el.OnPointer(fn)`：按下会捕获指针，指针的移动以元素框内的 `ui.PointerMove` 事件到来 |
| `DragOffset()`、`DragVelocity()`、`Dragging()`、`DragEnded()`、`DragMissed()` | `el.Draggable(offset, ui.DraggableOptions{Dragging: …, OnDragEnd: …})`、`el.OnDragging(fn)`、`el.OnDragMissed(fn)` |
| `ui.Drop[T](el)`、`ui.DragOver[T](el)` | `el.OnDrop(func(v T, at ui.Point))`、`el.OnDragOver(func(v T, over bool))` |
| `ui.DropData(el, opts)`、`ui.DataDragOver(el, opts)`、`el.DroppedFiles()`、`el.FileDragOver()` | `el.OnDataDrop(opts, fn)`、`el.OnDataDragOver(fn)`、`el.OnFileDrop(fn)`、`el.OnFileDragOver(fn)` |
| `el.WindowDoubleClicked()` | `el.OnWindowDoubleClick(fn)` |
| `el.OnChange(fn)`、`el.SetChanged()` | 不变，只针对用户的编辑；对信号使用 `ui.Watch` 或 `ui.Effect`，也会跟随应用的写入 |
| `el.Highlighted()` | `MenuItem.OnHighlight(fn)`、`ComboboxParts.Highlighted()` |
| `el.HandleInput(fn)`、`HandleTextInput(client)`、`TextCaret(r)`、`TextAnchorCaret` | `OnPointer`、`OnKey`、`OnScroll`、`OnPinch`、`OnTouch`；`el.TextInputClient(client)`、`el.TextClient(tc)` |
| `el.InputMethod(on)` | `TextInput(v).InputMethod(on)`、`TextArea(v).InputMethod(on)`；自绘编辑器：在其 `TextInputClient` 上实现 `ui.TextInputOptions` 的 `NoInputMethod()` |
| `InputEvent` 的 `DX`、`DY`、`Momentum`、`Precise`、`Scale`、`Rotation`、`PhysicalKey`、`Start`、`End`、`Time`；`InputPointerMove`、`InputScroll`、`InputSelect`、`InputZoom` | `ui.ScrollEvent`（`OnScroll`）、`ui.Pinch`（`OnPinch`）、`KeyEvent.Physical` 与 `InputEvent.Physical`（用 `OnPointer`、`OnScroll`、`OnPinch` 取代已移除的 `InputKind` 常量） |

```go
// Pre-1.0
if row.Clicks() == 2 && row.ClickModifiers()&ui.Shift != 0 {
	app.open(f)
}
if v, ok := ui.Drop[File](folder); ok {
	app.move(v)
}

// 1.0
row.OnPointer(func(ev ui.PointerEvent) {
	if ev.Kind == ui.PointerPress && ev.Clicks == 2 && ev.Mods&ui.Shift != 0 {
		app.open(f)
	}
})
folder.OnDrop(func(v File, at ui.Point) { app.move(v) })
```

### 动画

以前，动画由元素以一个键保存，并返回这一帧的值。在 1.0 中，动画值在组件中创建一次，在绑定中用 `Get` 读取，绑定会逐帧跟随它。

| 1.0 之前 | 1.0 |
|---|---|
| `el.AnimateTo(key, target, a)`、`el.Animate(key, target, d)`、`el.AnimateWith(…)` | `ui.AnimateTo(func() float32 { … }, a)`，或 `x := ui.NewAnimated(v, a)` 和 `x.Set(target)` |
| `el.Spring(key, target, opts…)` | `ui.Spring(func() float32 { … }, opts…)` |
| `el.AnimateColor(key, c, a)` | `ui.AnimateColorTo(func() style.Color { … }, a)`、`ui.NewAnimatedColor` |
| `el.Keyframes(key, frames, opts)` 配合 `KeyframeOptions.Run` | `ui.Keyframes(frames, opts…)`；用 `.Play(frames)` 再次播放 |
| `el.Loop(key, period, ease)` | `ui.Loop(period, ease)` |
| `el.Jump`、`Velocity`、`Settled`、`Arrived` | `(*ui.Animated).Jump`、`.Velocity()`、`.Settled()` |
| `el.Timeline(key, ui.TimelineOptions{Run, Reverse, Seek, Progress})` | `tl := ui.NewTimeline(opts)`，并在处理器中调用 `tl.Restart()`、`tl.Reverse()`、`tl.Seek(d)`、`tl.SeekProgress(p)` |
| `tl.Tween(tw, at…)` 返回 `float32`；`tl.Arrived()` | 一个 `*ui.Memo[float32]`，位置用 `ui.TweenPlacement`；`tl.Playing()`、`tl.Settled()` |
| `el.Translate`、`TranslatePercent`、`TranslateZ`、`Rotate`、`RotateX`、`RotateY`、`Scale`、`Skew`、`Perspective`、`TransformOrigin`、`Transform(t)`、`AnimatePose(pose, a)` | 属性 `s.Translate`、`s.TranslatePercent`、`s.TranslateZ`、`s.Rotate`、`s.RotateX`、`s.RotateY`、`s.Scale`、`s.Skew`、`s.Perspective`、`s.Origin`，或 `s.Pose(s.Transform{…})`，由 `ui.Animate` 添加动画；`ui.LivePose` 在绘制时移动它。姿态总是先平移，再旋转、斜切和缩放：要按调用的顺序变换，把它们按那个顺序交给 `ui.Transforms([]s.Transform{{…}, {…}})` |
| `el.BackfaceHidden()` | `s.BackfaceHidden(true)` |
| `ui.Pose{Fade: f}` | `s.Opacity(1 - f)`：`s.Transform` 没有 `Fade` |
| `el.Transition(ui.ElementTransition{Duration, Ease, …})` | `ui.Animate(&ui.Transition{Animation: …, Colors: true, Position: true, …})`，对于没有 `Enter` 或 `Exit` 的字面量，`mygo migrate-ui` 会写出它，并指定原来添加动画的属性（`Transition` 默认为哪些属性添加动画，见[静默的变化](#调用不变行为改变)） |
| `ui.Motion{…}`（`Enter`、`Exit`） | `s.Enter(…)` 和 `s.Exit(…)`；`ChildExit` 接收属性；`Motion.Flip` 变成 `Transition.Flip` |
| `ContentTransition{Numeric: true, Down: true}` | `ContentTransition{Numeric: true}` 随数字变大或变小向上或向下滚动；`Animation` 是值，不是指针 |
| `CollapsibleParts.Progress()` | 已移除 |
| `el.Transitioning()` 返回 `bool` | 一个 `Reader[bool]` |

```go
// Pre-1.0
x := panel.Spring("x", target(app.open))
panel.Translate(x, 0)

// 1.0
x := ui.Spring(func() float32 {
	if open.Get() {
		return 0
	}
	return -200
})
ui.Box().Style(s.Dynamic(func() s.Attr { return s.X(x.Get()) }))
```

悬停时上浮、出现时淡入的卡片：

```go
// 1.0
card := s.Of(
	s.Background(s.Palette.Surface),
	s.Hover(s.Y(-2)),
	s.Enter(s.Opacity(0), s.Y(8)),
	ui.Animate(&ui.Transition{Pose: true, Opacity: true, Colors: true}),
)
```

### 滚动和显示的内容

| 1.0 之前 | 1.0 |
|---|---|
| `ui.ScrollHorizontal(c)`（一行）和 `ui.ScrollBoth(c)` | `ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX))`，以及 `s.Overflow(s.ScrollBoth)` |
| `var st ui.ScrollState`，带字段 `X`、`Y`、`MaxX`、`MaxY` | `st := ui.NewScrollState()`，带方法 `X()`、`Y()`、`MaxX()`、`MaxY()`，在绑定中读取；`.TrackScroll(st)` 把它绑定到容器。它的 `Handle` 已移除。 |
| `st.ScrollTo(x, y, a)` | `st.ScrollTo(x, y)`，动画可选 |
| `el.ScrollIntoView()`、`el.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollCenter, Inline: …})` | `el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})`：选项是必需的，不返回任何东西 |
| `ui.ScrollStart`、`ScrollCenter`、`ScrollEnd`、`ScrollNearest`、`ui.ScrollAlign` | `s.Start`、`s.Center`、`s.End`，零值表示最近，类型为 `style.Alignment` |
| `el.ScrollSnap(ui.SnapMandatory)`、`ui.SnapNone` | `el.ScrollSnap(s.SnapMandatory)`；不设置即为无 |
| `el.ScrollbarInsets(top, right, bottom, left)` | `el.ScrollbarInsets(s.Edges{…})` |
| `el.InView()`，带 `InViewAmount` 和 `InViewMargin` | `el.InView(ui.InViewOptions{Amount, Margin})`，一个 `Reader[bool]` |
| `el.Truncated()` 返回 `bool` | 一个 `Reader[bool]` |
| 每帧调用 `el.Focus()` 以保持焦点，并且链式调用 | 在视图中用 `el.AutoFocus()`；在处理器中调用 `el.Focus()` 只给一次焦点，不返回任何东西 |

### 没有同名属性的样式方法

大多数样式方法对应同名的属性，`mygo migrate-ui` 会移动它们。下面这些不是：

| 1.0 之前 | 1.0 |
|---|---|
| `el.WidthPercent(p)`、`BasisPercent`、`LeftPercent` 以及其他 `…Percent` | `s.Width(s.Percent(p))`、`s.Basis(s.Percent(p))`…… |
| `el.Fill()`、`FillWidth()`、`FillHeight()` | `s.Width(s.Fill)`、`s.Height(s.Fill)` |
| `el.Size(w, h)` | `s.Width(w), s.Height(h)`（`el.Size()` 读取元素的尺寸） |
| `el.AlignItems(a)`、`el.Center()` | `s.Align(a)`；`s.Align(s.Center), s.Justify(s.Center)` |
| `el.Bold()` | `s.FontWeight(s.Bold)` |
| `el.Clip()`、`Absolute()`、`Sticky()` | `s.Overflow(s.Clip)`、`s.Position(s.Absolute)`、`s.Position(s.Sticky)` |
| `el.Border(w, c)` | `s.BorderWidth(w), s.BorderColor(c)` |
| `el.Row()`、`el.Column()` | `s.Direction(s.Horizontal)`、`s.Direction(s.Vertical)` |
| `el.Start(v)`、`el.End(v)` | `s.InsetStart(v)`、`s.InsetEnd(v)`（`s.Start` 和 `s.End` 是对齐方式） |
| `ui.Auto`（自动外边距） | `s.AutoMargin`（`s.Auto` 是 `style.Length`） |
| `el.GridRows(n)` | `s.Rows(s.Repeat(n, s.Fr(1)))` |
| `el.Shrink(0)` | `s.NoShrink(true)` |
| `el.ClipInset(…)`、`ClipInsetPercent(…)` | `s.ClipInset(s.Inset{…})` |
| `el.ClipX()`、`el.ClipY()` | `s.Overflow(s.ClipX)`、`s.Overflow(s.ClipY)` |
| `el.InsetShadow(…)` | 带内阴影（`Inset: true`）的 `s.Shadow` |
| `el.NoShadow()` | `s.Shadow(s.BoxShadow{})` |
| `el.BorderStartWidth(w)`、`BorderEndWidth(w)` | `s.BorderWidth(s.Pad(top, end, bottom, start).Logical())` |
| `el.LinearGradient(…)`、`RadialGradient(…)`、`ConicGradient(…)` | `ui.GradientFill(ui.LinearGradient{…})`（以及 `RadialGradient`、`ConicGradient`） |
| `el.BorderLinearGradient(…)`、`BorderConicGradient(…)` | `ui.BorderGradient` |
| `el.Stripes(color, width, gap, angle)` | `ui.GradientFill(ui.Stripes{Color, Width, Gap, Angle})` |
| `el.Masks(layers…)`、`MaskLinearGradient(…)`、`MaskRadialGradient(…)`、`MaskConicGradient(…)`；`ui.MaskImage` | `el.Mask(layers…)`，其中 `Mask.Image` 是渐变：`ui.LinearGradient{…}`、`ui.RadialGradient{…}`、`ui.ConicGradient{…}` |
| `el.TextShadow(x, y, blur, c)`、`TextStroke(w, c)`；`ui.NewTextShadow`、`ui.NewTextStroke` | 属性 `ui.TextShadow(x, y, blur, c)` 和 `ui.TextStroke(w, c)` |
| `el.Dividers(width, color)` | `el.Dividers(s.Rule{Width, Color})` |
| 文本区域上的 `el.Lines(min, max)` | `ui.TextArea(draft).Lines(min, max)`，在 `Style` 之前调用 |
| `el.FocusRingColor(c)` | 不变，接收 `style.Color` |

### 绘制

| 1.0 之前 | 1.0 |
|---|---|
| `p.Text(x, y, str, size, color)` | `l := p.ShapeText(str, s.FontSize(size), width)`，然后 `p.Text(l, x, y, color)` |
| `ui.ShapeText(s, font, w)`、`ui.ShapeRichText(spans, font, w)`、`ui.ShapeRichTextWith(spans, font, shape)`、`Font.LineHeight` | `ui.ShapeText(str, st, w)`、`ui.ShapeRichText(spans, st, w)` 和 `ui.ShapeRichTextWith(spans, st, shape)`，接收一个属性或属性包（`s.Of(s.Font(…), s.FontSize(…), s.LineHeight(…))`），`mygo migrate-ui` 会把 `ui.Font{…}` 改写成它；排版结果的类型不导出，所以把它保存在变量中，而不是字段中 |
| `p.TextLayout(…)`、`ui.TextLayout` | `ShapeText`，以及 `p.Text` 或 `p.TextColored`；它的排版结果将 `Width`、`Height` 和 `Lines` 暴露为字段（不再是方法），`Caret(i)` 和 `CaretAt(p)` 返回 `(x, y, h float32)` 而非 `ui.Rect`，`IndexAt(x, y)` 和 `PositionAt(x, y)` 接收 `(float32, float32)` 而非 `ui.Point`，`MoveCaret`、`SelectionRanges`、`PreviousBoundary`、`NextBoundary` 和 `Selection(start, end)`（取代 `SelectionRects`）以 rune 计数，而不是 UTF-16 单元（`TextBuffer` 的 `UTF16Offset` 和 `RuneOffset` 可以换算） |
| `TextShape.Direction` | `TextShape.RTL` |
| `p.Stroke(r, c, radius, width)` | `p.Border(r, c, width, radius)`：**最后两个参数交换** |
| `p.FocusRing(r, [4]float32{…})` | `p.FocusRing(r, radius)`，一个半径 |
| `p.Transform(t, ox, oy, fn)`，接收 `ui.Transform` | `p.Transform(m.Around(ox, oy), fn)`，接收 `ui.Matrix` |
| `ui.RotationX`、`RotationY`、`Translation3D`、`TranslationZ`、`Perspective` | 三维变换用元素的 `s.Pose`；用 `Then` 按自己的顺序组合的三维变换，用其 `ui.Transforms` |
| `p.After(d)` | `p.RepaintAfter(d)`，由 `mygo migrate-ui` 改写；动画期间用 `p.RepaintNext()` |
| `p.ImageRegion(b, src, dst, opts)` | 选项是可选的 |
| `r.Contains(x, y)` | `r.Contains(ui.Point{X: x, Y: y})` |
| 接收 `ui.Effect` 的 `el.Effect(fx)` | 不变，接收 `ui.ElementEffect` |

```go
// 1.0
ui.Box().Draw(func(p *ui.Painter, r ui.Rect) {
	p.Border(r, s.Palette.Border, 1, 6) // width, then radius
	p.Transform(ui.Rotation(45).Around(r.X+r.W/2, r.Y+r.H/2), func() {
		p.Fill(r, s.Palette.Accent, 4)
	})
	l := p.ShapeText("Hi", s.FontSize(13), r.W)
	p.Text(l, r.X, r.Y, s.Palette.Text)
})
```

### 辅助功能

`ui.Role` 变成 `ui.AccessRole`，`ui.Current`（aria-current）变成 `ui.AccessCurrent`；`ui.Role…` 和 `ui.Current…` 常量保留名称。`ui.RoleAuto` 已移除：不设置角色即可。`Access…` 属性（`AccessDisabled`、`AccessHidden`、`Label`、`Description`、`Busy`……）和以前一样接收普通值，也可以接收要跟随的函数或信号，`el.Range(min, max, value)` 接收任意数字类型。

### 路由器

`Route.HideTabs()` 接收是否隐藏标签页：`r.HideTabs(true)`，或函数或信号。`Route.Title` 接收字符串，或字符串的函数、信号或记忆值。`Router.Transition` 是 `ui.PageTransition`（`ui.PageFade`……）。`Router.Handle` 和 `c.Router()` 已移除；`router.InSystemStack(c)` 不接收上下文。

### 测试和录制

`ui.Tester` 的指针方法接收 `ui.Point`，它的按键方法与窗口的一致：

| 1.0 之前 | 1.0 |
|---|---|
| `ui.NewTester(view, 400, 300)`，尺寸为 `int` | `ui.NewTester(view, 400, 300)`，尺寸为 `float32`，`view` 是 `func()` |
| `tt.Access("Save")` | `tt.AccessNamed("Save")`；`AccessAll()` 是整棵树 |
| `tt.ClickAt(x, y)`、`RightClickAt`、`Release`、`FingerDown`、`FingerMove`、`FingerUp`、`WebViewAt`、`DragFiles`、`DropFiles` | 不变，改用 `ui.Point{X: x, Y: y}` |
| `tt.Press(x, y)`、`PressButton(b, x, y)`、`ReleaseButton(b, x, y)` | `tt.Press(p, mods)`、`PressButton(p, button, clicks)`、`ReleaseButton(p, button)` |
| `tt.Move(x, y)` | `tt.MoveTo(p)`，或 `tt.Hover("text")` |
| `tt.Scroll(x, y, dx, dy)`、`tt.Wheel(x, y, dx, dy)`、`tt.Pinch(x, y, s)` | `tt.Scroll(p, dx, dy)`、`tt.Wheel(p, dx, dy, precise, mods)`、`tt.Pinch(p, s)` |
| `tt.KeyDown(k)`、`tt.KeyUp(k)`、`KeyAt`、`TypeKey(mods, k, text)` | `tt.KeyPress(mods, k)`、`tt.KeyUp(mods, k)` 或 `tt.KeyRelease(mods, k)`、`tt.Key(mods, k)`、`tt.Type(text)` |
| `tt.TouchDown`、`TouchMove`、`TouchUp(id, x, y)`、`TouchCancel(id)` | `tt.Touch(id, phase, p)`、`tt.FingerCancel()` |
| `tt.ClickWith(mods, s)`、`ClickAtWith` | `tt.Press(p, mods)` 和 `tt.Release(p)`（`CancelPress` 保留） |
| `tt.SetSize(w, h)`、`tt.Now()`、`tt.FramePending()` | `tt.Resize(w, h)`、`tt.Advance(d)`（时钟，从 `time.Unix(1_000_000, 0)` 开始）、`tt.FrameRequested()`（等待中的定时器不算请求的帧：`tt.Timers()`、`tt.NextTimer()`） |
| `tt.CodeDown`、`CodeUp`、`Command` | 不变，返回窗口是否处理了它 |
| `ui.NewRecorder(view, opts)`；`rec.Frame(at)` 构建视图 | 视图只运行一次；`rec.Frame(at, fn)` 先运行 `fn` 修改状态 |

### `ui` 之外的包

`mygo migrate-ui` 会去掉跨包调用中的 `c` 参数，并把 `ui.Color` 和各种对齐方式移到 `style` 包。如果迁移目录同时包含组件和调用方，且两者属于同一个 Go 模块，迁移器还能识别返回 `ui.Element` 的导出函数。例如，`widgets.Muted(c, msg).FontSize(12)` 会变成 `widgets.Muted(msg).Style(s.FontSize(12))`。

请手动检查其他模块的元素上的样式调用（如 `editor.View(st).Fill()`）、传给控件的指针和 `.Changed()` 等轮询调用。

#### Markdown（`ui/markdown`）

`View` 和 `Stream` 返回 `*markdown.ViewElement`，并跟随源文本的信号、记忆值或函数。`Stream` 接收一个 `done` 值，在回复的整个生命周期中使用：完成后不再切换到 `View`。`markdown.Revealed(el)` 变成元素的 `Revealed()` 读取器。

```go
// Pre-1.0
if msg.done {
	md = markdown.View(c, msg.text, &app.md)
} else {
	md = markdown.Stream(c, msg.text, &app.md)
}
if msg.done && markdown.Revealed(md) {
	ui.Text(c, msg.time)
}

// 1.0
md := markdown.Stream(msg.Text, msg.Done, &app.md)
ui.Show(func() bool { return msg.Done.Get() && md.Revealed().Get() }, func() {
	ui.Text(msg.Time)
})
```

`Options.Anchor` 是视图跟随的函数（`app.md.Anchor = anchor.Get`）。`AnchorVersion` 已移除：调用 `v.ScrollToAnchor("install")` 再次滚动。

视图在显示每个块时读取它的 `Options`：在创建视图之前设置它们。`CodeBlock` 和 `Code` 每个块只运行一次，所以要在绑定中读取 `b.Code` 和 `b.Open()`（现在是方法），以跟随正在写入的块；`CodeBlockView.Index` 已移除。`Block`、`Math`、`HTML` 和 `Preview` 不接收上下文。

```go
// 1.0
app.md.Code = map[string]func(b *markdown.CodeBlockView){
	"mermaid": func(b *markdown.CodeBlockView) {
		ui.Show(b.Open, func() { markdown.DefaultCodeBlock(b) }, func() { ui.Text(b.Code) })
	},
}
```

`Options.OnLink` 的签名从 `func(url string)` 改为 `func(url string) bool`。要保留原有行为，请在所有分支中返回 `true`，包括忽略链接时。返回 `false` 则交给视图处理，效果与未设置 `OnLink` 相同。视图在浏览器中打开 http、https 和 mailto 链接，滚动到 `#anchor` 指向的位置，忽略其他链接。指向路径的链接不再经过外围的 `ui.Router`，请在 `OnLink` 中处理。

`Resolve`、`LinkColor` 和 `CodeLink` 在段落显示或变化时被询问，而不是每帧都被询问。`Theme.CodeColors` 是 `*markdown.CodeColors`（`markdown.DefaultCodeColors()`，GitHub 的颜色），不再是 `*editor.Theme`。字重是 `style.Weight`。图片按 PNG、JPEG、GIF 和 SVG 解码。

#### 代码编辑器（`ui/editor`）

编辑器是保留式的：它在创建时读取 `State` 和 `DiffState` 的字段。修改字段后调用 `Refresh`；方法会自己刷新。

```go
// Pre-1.0
st.ReadOnly = true // showed on the next frame

// 1.0
st.ReadOnly = true
st.Refresh()
```

查找栏的值是信号：`f.Query()`、`Replacement()`、`CaseSensitive()`、`WholeWord()`、`Regexp()`、`InSelection()`、`Replacing()` 和 `Status()`，以及 `GoToLineBar.Text()`。`SetReplacing(on)` 变成 `f.Replacing().Set(on)`。`QueryInput`、`ReplacementInput` 和 `GoToLineBar.Input` 接收 `ui.TextInput(f.Query())` 返回的 `*ui.TextInputElement`。`CompletionMenu.Selected()` 是 `*ui.Signal[int]`。`ShowPopup` 和 `ShowHover` 在面板打开时构建一次面板。

语言位于新的 `ui/syntax` 包中；`editor.Language`、`Token`、`TokenKind` 和 `Tokenizer` 是它的别名，因此使用这些名称的代码仍能编译。`Language.Highlighter` 已移除：把高亮器设为分词器。

```go
// Pre-1.0
lang := &editor.Language{Name: "Go", Highlighter: newParser}

// 1.0
lang := &editor.Language{Name: "Go", Tokenizer: editor.HighlighterFunc(newParser)}
```

编辑器有自己的 `editor.Font`、`editor.ScrollbarStyle` 和 `editor.InputEvent`（带 `editor.InputKeyDown`、`editor.InputText`……），取代 `ui` 的对应类型；`editor.Font` 没有 `Lang`、`LineHeight`、`Thicken` 或 `Antialiased`。`OnInput` 不再看到按键释放、输入法组合的内容或物理按键。

#### 富文本编辑器（`ui/richtext`）

`Editor(…).Changed()` 变成 `EditorOptions.OnChange`。`EditorOptions.TagStyle` 从 `func(tag string, s *ui.Span)` 改为 `func(tag string) style.Attr`。`Font` 是字体族，旁边有 `FontSize` 和 `LineHeight`。`HideMarker` 只接收段落的样式，`SpansVersion` 是编辑器跟随的函数，例如信号的 `Get`：

```go
// 1.0
richtext.Editor(doc, richtext.EditorOptions{
	Font: "Georgia", FontSize: 15,
	OnChange:     func() { app.save(doc.Text()) },
	SpansVersion: spell.Get,
}).Style(s.Grow(1))
```

对齐方式是 `richtext.Alignment`：`doc.SetAlign(richtext.AlignCenter)`（`AlignStart`、`AlignEnd`），`ParagraphStyle.Align` 也一样，保存方式与以前相同。`ScrollToParagraph` 接收 `style.Alignment`（0 只滚动必要的距离）。`DefaultTheme()` 不接收主题。

现在 `Document` 像信号一样在主线程上使用：在其他 goroutine 中用 `c.Post` 投递编辑。`CaretRect` 和 `VisibleParagraphs` 报告上一帧的布局，所以 `ScrollBy` 之后，它们要到下一帧之后才变化。`Attachment` 的 `Element` 只创建一次，使用当时的宽度。

#### 手机控件（`ui/mobile`）

每个以前接收指针的控件都改为接收信号：`Sheet`、`ActionSheet` 和 `Drawer` 接收 `*ui.Signal[bool]`；`BottomBar`、`Wheel`、`PageView` 和 `PageDots` 接收 `*ui.Signal[int]`；`DatePicker` 和 `TimePicker` 接收 `*ui.Signal[time.Time]`；`Zoomable` 接收 `*ui.Signal[mobile.Zoom]`。`PageState` 和 `ZoomState` 已移除，`Switch` 接收标签。

```go
// Pre-1.0
mobile.PageView(c, &app.pages, 3, func(i int) { pages[i](c) })
mobile.PageDots(c, app.pages.Page, 3)
mobile.Switch(c, &app.wifi)
app.zoom.Reset()

// 1.0
page := ui.NewSignal(0)
mobile.PageView(page, 3, func(i int) { pages[i]() })
mobile.PageDots(page, 3)
mobile.Switch(wifi, "Wi-Fi")
zoom.Set(mobile.Zoom{})
```

`Zoom.Rotation` 以度为单位（以前是弧度）。可选的颜色（`SheetOptions.Background`、`TopBarOptions.Background`、`SwipeAction.Color`）是 `style.Color` 值，零值表示默认值，而不是指针。`ListRow(…).Clicked()` 变成 `.OnClick(fn)`，`BottomBar` 和 `Wheel` 的 `Changed()` 变成对信号的 `ui.Watch`。在 Material 上，`DatePicker` 显示滚轮，而不是日历。

#### 命令面板、图表、网络图片

```go
// Pre-1.0
if id, ok := command.Palette(c, &app.pal, app.commands); ok {
	app.run(id)
}

// 1.0
pal := command.NewState()
command.Palette(pal, app.commands, func(id string) { app.run(id) })
```

用 `command.NewState()` 创建状态：`Open` 和 `Query` 是信号，零值的 `command.State` 会 panic。`command.Palette` 接收条目的切片、函数、信号或记忆值（`ui.ListValue[Item]`），`command.Shortcut` 是 `ui.KeyShortcut` 的别名。

`chart.Select` 接收 `chart.Selection` 并返回绘图区；`chart.Anchor` 接收 `style.Alignment` 值，图的标签间距是 `Axes.Gap`：

```go
// 1.0
sel := ui.NewSignal(-1)
chart.Plot(chart.Axes{Left: y.Ticks(4), Gap: 6}, func(area ui.Element) {
	chart.Select(area, chart.Selection{Index: sel, Xs: func() []float32 { return xs }, Describe: describe})
}).Style(s.Height(200))
```

标记只创建一次：数据会变化时，给 `Style` 一个返回 `chart.RectStyle(…)` 的函数，或用 `chart.AnimateLinear` 缩放。

`netimage.Image(url)` 加载创建它时的 URL：URL 变化时，用 URL 作为元素的键（`ui.For`、`ui.Dynamic`）。`netimage.Load(url)` 返回图片的读取器，不返回错误：`ui.Image(netimage.Load(url).Get)`。`Options.Placeholder` 是 `style.Color`，默认为主题的边框颜色。在 `ui/shader` 中，`Values.Color` 和 `Options.Uniforms` 接收 `style.Color`。

#### 视频（`plugins/render`）

合成的视图只运行一次，所以随帧变化的内容放进绑定。`Frame.Index` 是方法，`Shift` 返回一个帧，它的 `Shows()` 表示它是否播放，变化的音量用 `VolumeFunc`。`Sequence` 和 `Layer` 不接收上下文；序列的视图在序列开始时运行。

```go
// Pre-1.0
View:
func(c *ui.Context, f render.Frame) {
	ui.Text(c, "Hello").Opacity(float32(f.Interpolate([]float64{0, 20}, []float64{0, 1})))
	f.Audio(music, render.AudioOptions{Volume: f.Interpolate([]float64{0, 30}, []float64{0, 1})})
}

// 1.0
View:
func(f render.Frame) {
	ui.Text("Hello").Style(s.Dynamic(func() s.Attr {
		return s.Opacity(float32(f.Interpolate([]float64{0, 20}, []float64{0, 1})))
	}))
	f.Audio(music, render.AudioOptions{VolumeFunc: func() float64 {
		return f.Interpolate([]float64{0, 30}, []float64{0, 1})
	}})
}
```

#### 其他插件

- **glass**：`glass.NewGroup(glass.Group{Radius: 22})` 返回这一行；它的 `Pane` 把元素放到玻璃上。`Merge` 为 0 现在表示默认值 24：要让窗格保持分开，用负的 `Merge`。`BuildMaterial`、`NativeGlass` 和 `Group.PaintMaterial` 变成 `Glass.AttachMaterial(el)`。
- **loading**：指示器不接收上下文，`Options.Paused` 是函数（`Paused: idle.Get`）。
- **terminal**：`View(t)` 在窗口的快捷键之前收到按键（见[静默的变化](#调用不变行为改变)）。
- **game**：`View(g)`；`Camera.Transform` 返回 `ui.Matrix`：`p.Transform(cam.Transform(r), draw)`。
- **sfsymbols**：`Symbol(name)` 不接收上下文，颜色是 `style.Color`；在 `.Style` 之前调用 `.Size`，并把 `sfsymbols.Image` 的结果放在函数中传给 `ui.Image`（`ui.Image(func() ui.ImageSource { return src })`）。
- **updater**：`plugins/updater/native` 已移除。`updater.Plugin` 和 `updater.New(opts)` 显示它的原生 UI 窗口，由网页绘制的窗口已移除。

## 富文本

1.0 之前，`ui.RichText(c, spans...)` 接受 `ui.Span`，每个 span 的外观由它自己的字段设置，`Children` 中的文本元素延续它的文字。在 1.0 中，`RichText` 由在它内部创建的元素组成，如同 HTML 的行内元素组成段落：它内部的 `ui.Text`、`ui.Textf` 或 `ui.Link` 是它文字中的一段，其 `Style` 叠加在段落的样式之上，并跟随自己的信号。

```go
// Before 1.0
ui.RichText(c,
	ui.Span{Text: "Saved "},
	ui.Span{Text: name, Weight: 600},
	ui.Span{Text: " to "},
	ui.Span{Text: "Documents", Color: t.Accent, Underline: true},
)
ui.RichText(c).Children(func() {
	ui.Text(c, "Read ")
	ui.Link(c, "the guide", url)
	ui.Text(c, " to get started.")
})

// 1.0
ui.RichText(func() {
	ui.Text("Saved ")
	ui.Text(name).Style(s.FontWeight(s.Semibold))
	ui.Text(" to ")
	ui.Text("Documents").Style(s.TextColor(s.Palette.Accent), s.Underline(true))
})
ui.RichText(func() {
	ui.Text("Read ")
	ui.Link("the guide", url)
	ui.Text(" to get started.")
})
```

由数据生成的文本段，如语法高亮器的记号，用 `ui.Spans`：`[]ui.Span`，或者它们的函数、信号、memo 或 `Async`，并跟随其变化。在 `RichText` 内部，它们延续段落的文字；单独使用时自成一个段落，与旧的 `RichText(c, spans...)` 相同：

```go
// Before 1.0
ui.RichText(c, tokens...)

// 1.0
ui.Spans(tokens)
```

1.0 的 `ui.Span` 只有 `Text`、一个由属性组成的 `Style`，以及应用自己排版的布局所用的内联对象（`ObjectWidth`、`ObjectHeight`、`ObjectDescent`，用于 `ui.ShapeRichText`）。其他字段变成它 `Style` 中的属性，或移到取代它的文本段上：

| 1.0 之前的 `ui.Span` | 1.0 |
|---|---|
| `Font`、`Size`、`Weight`、`Italic`、`Color` | `s.Font`、`s.FontSize`、`s.FontWeight`、`s.Italic`、`s.TextColor` |
| `Underline`、`WavyUnderline`、`DottedUnderline`、`Strikethrough`、`DecorationColor`、`DecorationThickness`、`UnderlineOffset` | 同名的属性（`s.Underline`……） |
| `Background`、`Radius`、`LetterSpacing`、`BaselineShift` | 同名的属性（`s.Background`……） |
| `Features` | `s.FontFeatures` |
| `Shadow`、`Stroke` | `ui.TextShadow`、`ui.TextStroke` |
| `PaddingX`、`PaddingY`、`PaddingStart` | `s.Padding`：左右内边距占用行内空间，两者中较大的在开头；上下内边距只影响绘制（`s.Pad(y, x)`） |
| `Lang` | 设在 `RichText` 上的 `Lang`，它的文本段都采用 |
| `NoLetterSpacing` | `s.LetterSpacing(0)` |

文本所含内容的方法，以及在其中绘制的对象，也已移除：

| 1.0 之前 | 1.0 |
|---|---|
| `RichText(c).Children(fn)` | `ui.RichText(fn)` |
| 带 `.DrawObjects(fn)` 的 `ui.Span{Text: "\uFFFC", ObjectWidth: w, …}` | `RichText` 内部的一个元素，立在文字之间：`ui.Box().Style(s.Width(w), s.Height(h)).Draw(fn)`，用 `s.BaselineShift` 把它移到基线以下 |
| `ui.TextObject`、`TextLayout.Objects()` | 布局中标记为 `Object` 的字形 |
| 链接自己的菜单或工具提示 | 在 `RichText` 内部的 `Text` 或 `Link` 上调用 `.ContextMenu(…)`、`.Tooltip(…)` 或 `ui.TooltipBase(run, …)` |

`Text` 内部不含元素：在它上面调用 `Children` 会 panic，并提示改用 `RichText`。`ui.Span` 不能用 `==` 比较。文本段、链接和句中的元素见[文本](text.md#富文本)。

## 关键步骤

### 1. 把视图中可变的状态移入信号

把视图读取的结构体字段换成 `*ui.Signal[T]`（可比较类型用 `ui.NewSignal`，切片、映射以及包含它们的结构体用 `ui.NewSignalFunc`）。派生值变成 `*ui.Memo[T]`（`ui.NewMemo` / `ui.NewMemoFunc`）。组件自己的局部状态在组件函数内部创建；在组件或窗口之间共享的状态放在应用的结构体上，并传进去。

### 2. 用处理器和信号绑定取代轮询

去掉 `.Clicked()`、`.Changed()`、`.Submitted()`、`.Hovered()` 和 `.Pressed()` 检查：

- 动作变成回调：`.OnClick`、`.OnSubmit`、`.OnHover`、`.OnPointer`、`.OnKey`、`.OnFocus` 和 `ui.Shortcut(mods, key, fn)`。
- 编辑类控件直接接收信号（`ui.TextInput(draft)`、`ui.Checkbox(done, "Done")`、`ui.Switch(on, "Sync")`、`ui.Slider(vol, 0, 1)`）。用绑定、记忆值、`ui.Effect` 或 `ui.Watch` 对变化作出反应。
- 交互外观变成属性的状态（`s.Hover`、`s.Pressed`、`s.Focused`、`s.Disabled`、`s.Checked`），它们无需运行任何绑定就会更新。

### 3. 用 `Show`、`For` 和 `Dynamic` 取代条件和循环控制流

组件中的普通 `if` 和 `for` 只在挂载时运行一次。把依赖状态的分支和循环换成：

- `ui.Show(cond, then, otherwise...)`，用于条件子树。
- `ui.For(items, key, row)`，用于带键的集合（键未变的行保持挂载并就地移动；把每行中可变的字段放进各自的信号，这样编辑只更新受影响的属性）。
- `ui.Dynamic(func() { ... })`，在普通 Go 的 `if`/`switch`/`for` 更清楚时使用；让它保持小巧，因为变化时它的整棵子树都会重新挂载，而它读取的每个信号都算作变化，即使只是为了构建子元素而读取（例如为 `Enter` 姿态读取窗口大小）。用 `ui.DynamicOn(key, func(k K) { ... })` 只在 `key` 变化时重新挂载。
- `ui.List`、`ui.Table`、`ui.Tree` 和 `ui.GridView`，用于很长的虚拟化集合。

### 4. 把链式样式转换为样式属性

在 `"github.com/egoist/mygo/ui"` 旁边导入 `s "github.com/egoist/mygo/style"`。在包级别用 `s.Of(...)` 定义可复用的属性包，并同样组合它们：`s.Of(card, s.BorderColor(…))`，后面的属性优先。把样式中的 `c.Theme().X` 换成 `s.Palette.X` 令牌（自定义的浅色/深色颜色对用 `s.LightDark(light, dark)`），它们无需绑定就会跟随主题变化。和链式方法一样，`.Style(…)` 的多次调用会叠加：组件可以返回已设好样式的元素，调用者的 `.Style(s.Width(340))` 合并到它之上。

### 5. 从组件签名中去掉 `c *ui.Context`

从组件和元素构造函数中移除 `c *ui.Context` 参数。组件需要窗口服务（`Theme`、`SetTheme`、`Post`、`After`、`Clipboard`、`Toast`、`OpenURL`、`Preferences`）时，在函数开头或处理器/副作用中调用 `c := ui.Current()`。在启动 goroutine 之前获取 `c`。

### 6. 取代 `ui.Handle` 和 `ui.Local`

- `ui.Element` 不再在一帧之后失效：直接保存它，或用 `.Ref(&el)` 获取它，以便在处理器中调用 `el.Focus()` 或 `el.Bounds()`。句柄的 `Focus` 和 `RequestFocus` 变成 `el.Focus()`，`FocusWith(opts)` 变成 `el.Focus(opts)`，`SelectAll()` 变成 `el.Focus()` 再对文本输入调用 `SetTextSelection(0, math.MaxInt)`；`CancelFocus` 已移除，因为焦点会立即给出。
- 用组件内部的局部 `ui.NewSignal` 值取代 `ui.Local`，用 `ui.OnCleanup` 取代 `io.Closer` / `OnUnmount`。

## 常见陷阱

- **在视图主体中只读取一次信号。** 组件只运行一次，所以写 `ui.Text(fmt.Sprintf("%d", count.Get()))` 只会读取 `count` 一次，此后不再更新。把信号传给 `ui.Textf("%d", count)`（注意：`ui.Textf` 的参数接收信号或记忆值，不接收 `func()`），或者把闭包传给 `ui.Text(func() string { ... })`。开发构建会连同文件和行记录不被跟踪的读取，[检查器](inspector.md)在 **Issues** 下列出它们，`Tester.Untracked()` 返回它们，让测试自动发现：

  ```go
  if u := tt.Untracked(); len(u) > 0 {
  	t.Fatalf("untracked signal reads: %v", u)
  }
  ```

  有意只读取一次信号时（例如初始化局部状态），用 `sig.Peek()` 或 `ui.Untrack(...)`。
- **在读取信号之前因普通值而返回。** compute 以 `if !dragging { return }` 开头、`dragging` 是普通 Go 变量的 `ui.Watch`，在 `dragging` 为 false 时不读取任何信号，因此什么也不依赖，之后再也不会运行。先读取信号，或把 `dragging` 变成信号。`Tester.StaticEffects()` 返回这类 `Watch` 或 `Effect` 的创建位置。
- **属性会设置零。** `s.Padding(0)`、`s.Radius(0)` 和 `s.Italic(false)` 会设置它们的属性，覆盖控件和祖先的；不给出属性则保留控件的。
- **在视图之外创建元素。** 在 `OnClick` 处理器或 goroutine 中调用 `ui.Text(...)` 或 `ui.Button(...)` 会 panic。应修改信号，让 `Show`、`For` 或 `Dynamic` 更新这棵树。
- **信号中的切片和映射。** `ui.NewSignal` 要求可比较的类型。用 `ui.NewSignalFunc(init, equal)`（或传 `nil`，每次 `Set` 都通知）；使用相等函数时，修改之前先克隆，这样 `Set` 才能看到一个不同的值。

## 验证

在 `ui.Tester` 上运行你的测试套件，在每个 UI 测试结束时断言 `len(tt.Untracked()) == 0`（以及 `tt.StaticEffects()`、`tt.OwnedWrites()` 为空），在热路径上检查 `tt.Stats()`（见[性能](performance.md#计数预算)），并在 CI 中运行 `mygo vet`（见上文）。
