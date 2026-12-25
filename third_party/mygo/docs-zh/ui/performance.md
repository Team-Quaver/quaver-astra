# 性能

在 MyGo 1.0 中，一帧的开销取决于**哪些内容变了**，而不是窗口里有多少元素。

## 保留式引擎如何保持快速

- **视图只运行一次。** 组件在挂载时构建自己的元素，之后不会因无关的更新而重建。
- **不含指针的热节点。** 元素的布局和绘制记录存放在一个扁平切片中，以 32 位索引相互链接；样式用 ID 而不是结构体表示，字符串和闭包放在旁表中。Go 的垃圾回收器不会扫描元素树。
- **驻留的样式。** 每个窗口为每种不同的样式只保留一份：用同一个组合的几千行共用一个条目和一个 4 字节的 ID，组合会记住它。
- **分层的脏标记。** 每个节点在低 16 位存放自己的脏标记，在高 16 位存放其子树所有标记的并集。布局和绘制只需读一个字，就能跳过干净的子树。
- **场景重放和整像素移动。** 绘制时，未变化的子树直接复制它的一段场景操作（`Reused`）。按整设备像素移动的子树，如 `List` 中滚动的行或编辑器中的文本行，会复制并平移它的操作而不重新绘制（`Moved`），渲染器只重绘受损的区域。
- **在视图之下处理交互。** 悬停、按下、焦点、滚动和 `ui.Transition` 的轨道直接更新节点，不运行绑定。

## 什么会创建绑定

每个动态属性创建一个响应式绑定，它只订阅上次运行时读取过的信号：

| 写法 | 创建的绑定 | 变化时的工作 |
|---|---|---|
| 普通值（`ui.Text("Save")`、`.Disabled(false)`、`.Style(card)`） | 0 | — |
| 状态（`s.Hover`、`s.Pressed`、`s.Focused`、`s.FocusWithin`、`s.Disabled`、`s.Checked`） | 0 | 只重绘受影响的节点（尺寸变了才重新布局） |
| 分组状态（`Element.Group` 之下的 `GroupHover`、`GroupPressed`、`GroupFocusWithin`） | 0 | 只重新解析该分组中带分组样式的元素的样式 |
| `s.Palette.X` 和 `s.LightDark(a, b)` 颜色 | 0 | 主题变化时重绘，不运行绑定 |
| `ui.Text(sig)`、`ui.Textf("%d", sig)`、`.Disabled(fn)`、`.Style(fn)` | 1 | 只运行这个绑定；先比较结果再标脏 |
| `ui.NewSelector(sig)` / `ui.NewSet` | 每行 1 个 | 只唤醒成员关系变化的 2 行 |
| `ui.For(items, key, row)` | 整个列表 1 个 | 保留或移动未变化的键；只挂载新键 |
| `ui.Dynamic(fn)` | 1 | `fn` 读取的任一信号变化时拆除并重建 `fn` 中的一切，应保持精简 |
| `ui.DynamicOn(key, fn)` | 1 | 仅在 `key` 的值变化时重建 `fn` 中的一切 |

对于长集合，使用虚拟化的控件（`ui.List`、`ui.Table`、`ui.Tree`、`ui.GridView`），它们只挂载视口中的行，而不是一开始就挂载所有条目。

## 一次变化的开销

在 Apple M5 上用 `ui/framecost_bench_test.go` 测量，场景是 `TextInput` 下方 `ScrollView` 中的 3,000 个未虚拟化的行（每行一个绑定的标签和一个按钮）：

| 步骤 | 1.0 之前（即时模式） | 1.0（保留式 + 信号） |
|---|---|---|
| 一个标签变化 | 7.0 ms（构建每个元素） | **0.11 ms**（1 个绑定，绘制 3 个节点） |
| 在输入框中键入一个键 | 8.0 ms（2 次构建） | **6 µs**（1 个绑定，测量 0 个） |
| 指针划过各行 | 0.27 ms | **0.10 ms**（0 个绑定，绘制 7 个节点） |
| 挂载 3,000 行，首帧 | — | **9.3 ms**（每行 7.5 KB） |

仅看响应式核心（`internal/reactive`，Apple M5，3,000 行）：更新一个绑定的标签会运行 1 个绑定，约 30 ns，0 次分配；通过 `ui.NewSelector` 移动选择会运行 2 个绑定，约 240 ns；挂载和销毁行每行约 110 ns、5 次分配。

## 样式改动的开销

元素解析后的样式发生变化时（动态样式返回了新值、某个状态或分组状态开始或停止生效、主题改变了调色板颜色），引擎会逐个属性比较新旧样式（`ui/style.go` 中的 `styleDiff`），只重做变化的属性所需的工作。从最便宜到最贵：

| 开销 | 属性 | 重做的工作 |
|---|---|---|
| **重绘** | `s.Background`、`s.BorderColor`、`s.BorderStyle`、`s.Radius`、`ui.GradientFill`、`ui.BorderGradient`、`s.Shadow`、`s.ClipInset`、`s.Cursor`、`s.BackfaceHidden`、`s.Blur`、`s.ZIndex` | 元素重新绘制。不重新布局，子元素的操作从上一帧复制。在图层中（`Cache`、`Blur`、`Effect`）时，图层重新渲染。 |
| **姿态** | `s.Pose`、`s.X`、`s.Y`、`s.Translate`、`s.TranslatePercent`、`s.TranslateZ`、`s.Scale`、`s.ScaleX`、`s.ScaleY`、`s.Rotate`、`s.RotateX`、`s.RotateY`、`s.Skew`、`s.Origin`、`s.Perspective`、`ui.Transforms`、`s.Opacity` | 元素及其内部的一切以新的姿态或不透明度重新绘制；不重新布局。在图层中时，只移动或淡化图层的位图。命中测试和 Web 视图跟随新的姿态。 |
| **文本绘制** | `s.TextColor`、`s.Underline`、`s.Strikethrough`、`s.WavyUnderline`、`s.DottedUnderline`、`s.DecorationColor`、`s.DecorationThickness`、`s.UnderlineOffset`、`s.TextBackground`、`ui.TextStroke`、`ui.TextShadow`、`s.SelectionColor`、`s.CaretColor`、`s.PlaceholderColor`、`s.CaretWidth` | 元素和其内部继承该属性的文本重新绘制，保留已有的塑形。不重新布局。 |
| **布局** | `s.Direction`、`s.Reverse`、`s.Width`、`s.Height`、`s.MinWidth`、`s.MinHeight`、`s.MaxWidth`、`s.MaxHeight`、`s.Padding`、`s.PaddingTop`、`s.PaddingRight`、`s.PaddingBottom`、`s.PaddingLeft`、`s.PaddingX`、`s.PaddingY`、`s.PaddingStart`、`s.PaddingEnd`、`s.Margin`、`s.MarginTop`、`s.MarginRight`、`s.MarginBottom`、`s.MarginLeft`、`s.MarginX`、`s.MarginY`、`s.MarginStart`、`s.MarginEnd`、`s.Gap`、`s.GapX`、`s.GapY`、`s.Wrap`、`s.WrapReverse`、`s.Grow`、`s.NoShrink`、`s.Basis`、`s.Shrink`、`s.AspectRatio`、`s.Align`、`s.Justify`、`s.AlignSelf`、`s.AlignContent`、`s.Columns`、`s.Rows`、`s.AutoRows`、`s.AutoColumns`、`s.AutoFlow`、`s.JustifyItems`、`s.JustifySelf`、`s.ColumnStart`、`s.RowStart`、`s.ColumnSpan`、`s.RowSpan`、`s.Order`、`s.Size`、`s.Insets`、`s.Position`、`s.Top`、`s.Right`、`s.Bottom`、`s.Left`、`s.InsetStart`、`s.InsetEnd`、`s.Attach`、`s.Overflow`、`s.SnapAlign`、`s.SnapAlignX`、`s.SnapAlignY`、`s.BorderWidth`、`s.Collapse` | 元素重新布局，其祖先在尺寸变化的范围内也重新布局；移动了的内容重新绘制。文本保留塑形，只在宽度变化时重新断行。 |
| **文本布局** | `s.Font`、`s.FontSize`、`s.FontWeight`、`s.Italic`、`s.LineHeight`、`s.LetterSpacing`、`s.TextAlign`、`s.MaxLines`、`s.NoWrap`、`s.SingleLine`、`s.FixedLineHeight`、`s.FontFeatures`、`s.TabSize`、`s.Balance`、`s.Pretty`、`s.BreakAll`、`s.TextBoxTrim`、`s.TextBoxEdge`、`s.Ellipsis`、`s.BaselineShift` | 内部继承该属性的文本重新塑形，然后按“布局”一行重新布局。设在容器上时，会让其内部的每段文本重新塑形。 |
| **可见性** | `s.Invisible` | 元素及其内部的一切重新绘制（或停止绘制），辅助技术重新读取窗口。不重新布局：不可见的元素保留它的空间。 |
| **解析** | `s.HitSlop`、`s.HitSlopTop`、`s.HitSlopRight`、`s.HitSlopBottom`、`s.HitSlopLeft`、`s.HitSlopX`、`s.HitSlopY`、`s.HitSlopStart`、`s.HitSlopEnd`、`s.Hover`、`s.Pressed`、`s.Focused`、`s.FocusVisible`、`s.Disabled`、`s.Checked`、`s.Invalid`、`s.FocusWithin`、`s.GroupHover`、`s.GroupPressed`、`s.GroupFocusWithin`、`ui.Animate`、`s.Enter`、`s.Exit` | 它们本身不产生开销。某个状态生效时，它的样式所设的属性按上面各行计算开销，状态变化不运行绑定。`ui.Animate` 在两个样式之间为变化的属性做动画。 |

`ui/stylecost_test.go` 中的 `TestStyleCostTable` 会对照引擎检查这张表，让它在新增属性时保持准确。

更便宜的是在**绘制时**给出的姿态或不透明度，与样式分开：`ui.LivePose` 和 `ui.LiveOpacity` 配合动画值（`ui.NewAnimated`、`ui.AnimatedPose`）直接写入元素绘制的内容，不产生样式、不做比较、不运行绑定。在 Apple M5 上测量 1,000 个每帧都在移动的盒子（`ui/animated_bench_test.go`，`GOMAXPROCS=1`）：

| 姿态如何移动 | 基准测试 | 每帧 | 绑定 |
|---|---|---|---|
| `ui.LivePose(ui.AnimatedPose{…})`，动画值 | `BenchmarkLivePose1000` | 0.23 ms | 0 |
| `s.X(func() float32 { … })` | `BenchmarkAttrPose1000` | 0.27 ms | 1,000 |
| `s.Dynamic(func() s.Attr { return s.X(…) })` | `BenchmarkAnimatedPose1000` | 0.27 ms | 1,000 |
| `ui.LivePose(func() s.Transform { … })` | `BenchmarkFuncPose1000` | 0.28 ms | 1,000 |

接受函数的属性每帧运行一个绑定，再次驻留并比较元素的样式；绘制时的值这些都不用做。

分组状态的开销与元素自身的状态相同。3,000 行中，每行的操作按钮在该行被悬停时显示（`ui/framecost_bench_test.go`）：

| 操作按钮如何跟随行的悬停 | 基准测试 | 每次移动 | 绑定 | 重新解析样式 |
|---|---|---|---|---|
| `Row().Group()` 之下的 `GroupHover` | `BenchmarkRows3000GroupHover` | 0.12 ms | 0 | 2 |
| `OnHover` 设置一个信号，样式函数读取它 | `BenchmarkRows3000OnHoverStyle` | 0.12 ms | 2 | 2 |

因此，要让改动保持便宜：

- **共享样式。** 把组合定义为包级变量（`var card =
  s.Of(…)`）：组合只解码一次、驻留一次，以一个 4 字节的 ID 比较。每次在函数中创建的组合要再次解码、哈希和比较。
- **优先使用状态和分组状态，而不是样式函数。** `Hover`、`Pressed`、`FocusWithin`、`GroupHover` 等由引擎解析，不运行绑定，只影响带有它们的元素。
- **用绘制时的值做动画。** 每帧都在变化的内容，使用配合动画值的 `ui.LivePose`/`ui.LiveOpacity`，或状态之间的 `ui.Transition`，而不是每帧返回新姿态的样式函数。
- **改动能达到目的的最便宜属性。** 用 `s.Opacity` 淡出而不是收起 `s.Height`，用 `s.Pose` 移动而不是改 `s.Margin` 或 `s.Left`，用 `s.TextColor` 变色而不是切换 `s.FontWeight`。

## 计数预算

挂钟时间随机器和负载而变，因此 MyGo 在测试中用 `Tester.Stats()` 给出的**精确工作计数**检查性能：

- `Frames`：布局并绘制的帧数。
- `Made`：创建的节点数。
- `Measured`、`Arranged`、`Shaped`：测量、排布的节点数，以及重新塑形的文本排版数。
- `Painted`：重新绘制的节点数。
- `Reused`：从上一个场景复制的未变化子树数。
- `Moved`：复制并按整设备像素平移的未变化子树数。
- `Bindings`：执行的绑定和 effect 数。
- `Restyled`：解析后的样式发生变化的元素数，来自新的样式，或元素为之设了样式的状态（它自己的或其分组的）。

```go
func TestCounterBudget(t *testing.T) {
	tt := ui.NewTester(counter, 400, 300)
	before := tt.Stats()

	if err := tt.Click("Increment"); err != nil {
		t.Fatal(err)
	}
	got := tt.Stats()
	if got.Made-before.Made != 0 {
		t.Errorf("made %d nodes on increment, want 0", got.Made-before.Made)
	}
	if got.Shaped-before.Shaped != 1 {
		t.Errorf("shaped %d texts, want 1", got.Shaped-before.Shaped)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}
```

运行时，[检查器](inspector.md#性能与问题)的 **Performance** 标签页会显示窗口每一帧的这些计数（不含检查器自己的面板）。

<!-- repository-only:start -->

## 运行基准测试

在 MyGo 仓库根目录下：

```sh
CGO_ENABLED=0 GOMAXPROCS=1 go test ./ui -run '^$' \
  -bench '^Benchmark(Rows|AnimatedPose1000$|LivePose1000$|AttrPose1000$|FuncPose1000$)' \
  -benchmem -count=6 -benchtime=300ms
```

计时运行时不要同时编译或运行其他测试。

<!-- repository-only:end -->
