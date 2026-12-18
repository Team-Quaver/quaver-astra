# 图表

<!-- preview chart 300 -->

`ui/chart` 包构建没有自身外观的图表，就像 Web 上 visx 这类无外观的库那样，并提供 Swift Charts 的各个组成部分：把数据映射到绘图区并选取规整刻度的标度、四周带坐标轴的绘图区、可像其他元素一样设置样式的标记、供 `Draw` 函数使用的折线、面积和饼图扇区路径、堆叠、降采样，以及由指针和键盘移动的选择。每一种颜色、尺寸和字体都由你决定。

```go
import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

x := chart.NewBand(months...).Padding(0.3, 0.15)
_, hi := chart.Extent(sales...)
y := chart.NewLinear(0, hi).Nice(4)
ticks := y.Ticks(4)

chart.Plot(chart.Axes{Left: ticks, Bottom: x.Ticks(), Gap: 6}, func(area ui.Element) {
	area.Draw(func(p *ui.Painter, r ui.Rect) {
		for _, tick := range ticks { // grid lines
			py := chart.Y(r, tick.At)
			p.Line(r.X, py, r.X+r.W, py, 1, p.Theme().Border)
		}
	})
	for i, v := range sales {
		chart.Rect(x.Band(i), y.Span(0, v)).
			Style(s.Radius(4), s.Background(s.Palette.Accent)).
			Tooltip(fmt.Sprintf("%s: %.0f", months[i], v))
	}
}).Label("Sales by month").Style(s.Height(200))
```

绘图区上的位置是它的比例，从 `0` 到 `1`：x 方向从左边缘算起，y 方向从底部向上，与数值增长的方向一致。标度把数据转换为比例；标记按绘图区的百分比定位自己，因此绘图区改变大小时它们会随之调整，无需重新创建；`Draw` 函数会收到绘图区的盒子，`chart.X(r, f)` 和 `chart.Y(r, f)` 把比例换算成其中的点。

## 标度

- `chart.NewLinear(lo, hi)` 映射数字。`Nice(n)` 把定义域向外扩展到约 `n` 个刻度的规整值，`Ticks(n)` 返回这些刻度：间隔为 1、2 或 5 乘以 10 的幂，小数位数按步长需要而定，或者由 `Format` 标注。`At(v)` 是某个值的位置，`Span(a, b)` 是两个值之间的区间，例如柱子从 0 到它的值，`Invert(f)` 是某个比例处的值，例如指针下方的值。`Clamp` 把定义域之外的值限制在两端；`chart.Extent(values...)` 返回最小值和最大值。
- `chart.NewLog(lo, hi)` 让相等的比值有相等的距离：1、10 和 100 等距。两端必须同时为正或同时为负；反向的定义域也可以。`Base` 默认为 10（2 和 `math.E` 也可以）；它改变刻度和 `Nice()`，不改变位置。`Nice()` 会扩展到基数的整数次幂。`Ticks(n)` 只是密度提示：基数为整数且定义域较短时，会包含次级倍数，它们太拥挤时省略标签。设置了 `Format` 时，标注每个刻度。定义域上下限相同时，只在该值处生成一个刻度，基数不是整数时也一样。
- `chart.NewSymLog(lo, hi)` 包含负值和零，使用 `sign(v) * log1p(abs(v)/c)`。`Constant` 就是 `c`，为零时取 `1`：即零附近近似线性的区域的大小；数值更大的部分按对数处理。`Ticks(n)` 和 `Nice(n)` 按原始单位选取规整的数，再按非线性关系放置。计数不是正数，或者取整请求无法落在稳定的定义域上时，原始定义域保持不变。
- `chart.NewBand(labels...)` 为每个标签分配一个带（band），就像柱状图的柱子：`Band(i)` 是第 i 个的区间，`At(i)` 是它的中间，`Width()` 是它们的宽度，`Index(f)` 是某个比例处的带。`Padding(inner, outer)` 在带之间和带周围留出空间，单位是带步长的比例。它的 `Ticks()` 是各个标签，位于各自带的中间。
- `chart.NewTime(from, to)` 映射时间。它的刻度落在这些时间所在时区的规整时间上，按跨度选取：秒、一刻钟、午夜、星期日、每月或每年的第一天；每个刻度的标签是自上一个较粗单位的规整时间以来发生变化的部分（`"2026"`、`"Mar"`、`"Mar 5"`、`"14:00"`、`":30"`）。`Nice(n)` 把定义域向外扩展到这些规整时间。

刻度是 `chart.Tick` 值（`At`、`Value`、`Label`）：标度不标注的坐标轴，可以自己创建刻度。

### 宽范围与带符号的数据

```go
latency := chart.NewLog(0.01, 1000) // milliseconds, five orders of magnitude
position := latency.At(0.1)         // 0.2 of the plot
value := latency.Invert(0.5)        // about 3.162 ms

changes := chart.NewSymLog(-1000, 1000)
changes.Constant = 10
baseline := changes.At(0)           // 0.5; zero is valid
bar := changes.Span(0, -100)        // a signed bar around that baseline
```

两种标度都有 `At`、`Invert`、`Span`、`Clamp` 和 `Format`，和 `Linear` 一样。让定义域保持在数据单位中；对每个样本应用 `At`，然后使用普通的标记和路径。对数标度上的柱子需要非零的基线：围绕零的柱子请用 `SymLog`。NaN 样本作为缺失值传播，折线和面积路径会在那里留出空隙。不启用 `Clamp` 时，符号不对的值在对数标度上得到 NaN，零则映射到绘图区之外的无穷远处。启用 `Clamp` 时，定义域之外的值（包括零）停在两端。

定义域必须是有限的。对数定义域不能接触或跨过零，它的非零基数必须有限且大于 1，symlog 标度的非零常数必须有限且为正。无效的标度给出 NaN 位置，也没有刻度；`Nice` 不会改动它们。在 float64 的极限处，如果下一个幂无法表示，对数标度的 `Nice` 会保留一个端点。Gallery 的 Charts 页面比较了线性和对数的延迟，还可以调整 symlog 的线性区域。

### 固定颜色阈值

`chart.NewThreshold(100, 300)` 把有限数值分为三档：小于 100、从 100 到小于 300、300 及以上。延迟热图可用它表示服务目标。在不同筛选条件和时间窗口中复用同一个标度，每种颜色就始终代表同一个区间。`NewThreshold` 将传入的值复制到 `Threshold.Cutoffs`。调用方需保证阈值有限且严格递增。

```go
latency := chart.NewThreshold(100, 300) // 毫秒
palette := []s.Color{s.RGB(0, 128, 0), s.RGB(255, 128, 0), s.RGB(255, 0, 0)}
columns := chart.NewLinear(0, float64(len(samples)))
chart.Plot(chart.Axes{}, func(area ui.Element) {
	for i, v := range samples {
		if bucket, ok := latency.Index(v); ok {
			chart.Rect(columns.Span(float64(i), float64(i+1)), chart.Span{Lo: 0, Hi: 1}).
				Style(s.Background(palette[bucket]))
		}
	}
}).Style(s.Height(32))
```

NaN 或无穷大的样本在 `Index` 中没有对应档位，可以显示为缺失数据。用 `Len` 和 `Bounds(i)` 从同一套阈值生成图例。区间包含下限，排除上限，两端的负无穷和正无穷表示该端没有界限。在仪表盘中给区间添加文字标签，便于用户理解颜色的含义。

## 绘图区及其坐标轴

`chart.Plot` 布置绘图区，`chart.Axes` 为哪一侧提供刻度，哪一侧就有坐标轴：`Left` 和 `Right` 沿高度排列，`Top` 和 `Bottom` 沿宽度排列。图表是一个三列三行的[网格](grid.md)，绘图区在中间的单元格，坐标轴在它周围，各自与标签一样宽（或一样高）：标签参与布局，因此坐标轴占用所需的空间，剩余空间归绘图区：给图表一个高度（或 `s.Height(s.Fill)` / `s.Grow(1)`），并设置 `Axes.Gap`，在标签与绘图区之间留出空间。`Axes.Label` 创建每个标签，并让它以对应的刻度为中心；默认是普通的单行文本。自定义的标签请用 `NoWrap` 保持在一行：

```go
label := func(side chart.Side, tick chart.Tick) {
	ui.Text(tick.Label).Style(s.NoWrap(true), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
}
chart.Plot(chart.Axes{Left: y.Ticks(4), Bottom: x.Ticks(), Label: label, Gap: 6}, build).
	Style(s.Height(200))
```

`build` 函数会收到 `area`，这是一个元素，可以设置样式（背景、边框，或绘制网格线和路径的 `Draw` 函数），也可以向其中添加标记。

## 标记

标记是绘图区中的元素，按绘图区的百分比定位：像任何元素一样设置样式、为辅助技术命名、添加工具提示，并处理它们的点击。

- `chart.Rect(x, y)` 覆盖 x 方向上的一段和 y 方向上的一段：柱子、范围带，或热图的单元格。
- `chart.RectStyle(x, y)` 返回 `Rect` 用于定位的属性，以便把标记的位置和大小绑定到信号，并用 [`Transition`](transitions.md) 为它们添加动画。
- `chart.Point(x, y, w, h)` 宽 `w`、高 `h` DIP，以一个点为中心：散点图的点，或选择所在的点。
- `chart.RuleX(x, width)` 是横跨绘图区的竖线，`chart.RuleY(y, height)` 是横线：阈值或平均值。
- `chart.Anchor(x, y, h, v, build)` 把 `build` 添加的内容放在一个点上，尺寸不限：`s.Center` 让它以该点为中心，`s.Start` 把它的左边缘（`h`）或上边缘（`v`）放在那里，`s.End` 则放右边缘或下边缘，因此 `s.Center, s.End` 会把标签显示在柱子上方。

```go
selected := ui.NewSignal(-1)
for i, v := range sales {
	chart.Rect(x.Band(i), y.Span(0, v)).
		Style(s.Background(s.Palette.Accent), s.Radius(4)).
		OnClick(func() { selected.Set(i) })
	chart.Anchor(x.At(i), y.At(v), s.Center, s.End, func() {
		ui.Text(fmt.Sprint(v)).Style(s.NoWrap(true), s.FontSize(11), s.Padding(0, 0, 4, 0))
	})
}
```

用 `chart.RectStyle` 和 `ui.Transition` 绑定的标记，会在信号变化时平滑移动：

```go
var barMove = &ui.Transition{
	Animation: ui.Animation{Duration: 300 * time.Millisecond},
	Position:  true,
	Size:      true,
}
var barStyle = s.Of(s.Radius(4), s.Background(s.Palette.Accent), ui.Animate(barMove))

for i := range months {
	ui.Box().Style(s.Dynamic(func() s.Attr {
		return s.Of(chart.RectStyle(x.Band(i), y.Span(0, sales.Get()[i])), barStyle)
	})).Tooltip(func() string {
		return fmt.Sprintf("%s: %.0f", months[i], sales.Get()[i])
	})
}
```

### 会移动的标度

新数据需要另一个定义域时，`chart.AnimateLinear` 生成一个标度，它按 `ui.Animation` 的设定，逐帧从当前显示的定义域移到新的定义域，这样用它放置的网格线、标签和标记会滑到新的位置，而不是跳过去。在绑定和 `Draw` 函数中像读取信号一样读取它：`Get` 是这一帧的标度，`Target` 是它要去的标度，`Ticks(n)` 是目标标度的刻度，放在当前标度上，新的刻度从它们的值原本所在的位置进入。桌面要求减少动态效果时，定义域会立即改变。

`Axes.Ticks` 在绑定中给出坐标轴的刻度，取代 `Left`、`Right`、`Top` 和 `Bottom`：它读取的内容变化时，绘图只重新生成刻度变化了的坐标轴，绘图区和其中的标记保持不变。绑定到目标标度、并由与标度动画时长相同的 `Transition` 移动的柱子，会与网格线同步移动，而且它们的绑定每次变化只运行一次，而不是每帧都运行：

```go
y := chart.AnimateLinear(func() chart.Linear {
	_, hi := chart.Extent(sales.Get()...)
	return chart.NewLinear(0, hi).Nice(4)
}, barMove.Animation)

axes := chart.Axes{Gap: 6, Ticks: func(side chart.Side) []chart.Tick {
	switch side {
	case chart.Left:
		return y.Ticks(4) // slide with the scale
	case chart.Bottom:
		return x.Ticks()
	}
	return nil
}}
chart.Plot(axes, func(area ui.Element) {
	area.Draw(func(p *ui.Painter, r ui.Rect) {
		for _, tick := range y.Ticks(4) {
			p.Line(r.X, chart.Y(r, tick.At), r.X+r.W, chart.Y(r, tick.At), 1, p.Theme().Border)
		}
	})
	for i := range months {
		ui.Box().Style(s.Dynamic(func() s.Attr {
			return s.Of(chart.RectStyle(x.Band(i), y.Target().Span(0, sales.Get()[i])), barStyle)
		}))
	}
}).Style(s.Height(200))
```

## 折线与面积

`chart.Line(r, xs, ys, curve)` 返回穿过各点的折线路径，`chart.Area(r, xs, lo, hi, curve)` 返回两条线之间区域的路径，供绘图区的 `Draw` 函数描边和填充。`xs` 和 `ys` 是比例，与标度返回的一样；`lo` 为 nil 时表示绘图区底部；NaN 会在该处断开折线或面积，用于缺失值。曲线决定如何连接各点：`chart.CurveLinear` 用直线，`chart.CurveMonotone` 平滑连接，且不超出所连接各点的值，`chart.CurveStepAfter`、`chart.CurveStepBefore` 和 `chart.CurveStep` 用阶梯连接。

```go
area.Draw(func(p *ui.Painter, r ui.Rect) {
	t := p.Theme()
	p.FillPath(chart.Area(r, xs, nil, ys, chart.CurveMonotone), t.Accent.Alpha(0.15))
	p.StrokePath(chart.Line(r, xs, ys, chart.CurveMonotone), 2, t.Accent)
})
```

### 实时数据

一条有数千个样本、随新样本到来逐帧重绘的折线，需要的点比样本少：`chart.MinMax` 按顺序保留每个像素列中最低和最高的样本，以及每一段的端点，这样折线看起来不变，狭窄的尖峰也仍会显示。它的 `xs` 是从不减小的比例；NaN 或无穷大会断开折线。它写入你传入的切片，`chart.LineInto` 写入你传入的路径，因此保留它们的视图在预热之后绘制时不再分配内存。原始样本要保留，供选择和读数使用。

`Painter.StrokePolyline` 以圆角连接和圆角端点描边以 DIP 为单位的各点，效果与 `StrokePath` 一样，但对每帧都变化的折线更快：在 GPU 上，它把每一段画成圆角矩形，而不是在 CPU 上把整条线栅格化为遮罩。在段与段重叠的地方，抗锯齿的边缘可能比 `StrokePath` 的略粗。半透明的线以及没有 GPU 时的绘制会走 `StrokePath` 的路径，因为在那里重叠的段会显得更深；只有一段的半透明线没有可重叠的部分，在 GPU 上依然很快。

```go
// bx, by and points live in the view's state, reused every frame.
area.Draw(func(p *ui.Painter, r ui.Rect) {
	bx, by = chart.MinMax(bx, by, xs, ys, int(math.Ceil(float64(r.W*p.Scale()))))
	points = points[:0]
	for i, x := range bx {
		points = append(points, [2]float32{chart.X(r, x), chart.Y(r, by[i])})
	}
	p.StrokePolyline(points, 2, p.Theme().Accent)
})

// Repaint only the plot area as new samples arrive:
ui.Effect(func() {
	samples.Get()
	area.Repaint()
})
```

要定期流式更新，用 `c.After` 安排一次节拍，在其中更新样本并调用 `area.Repaint()`，坐标轴和周围的 UI 都不受影响。[`examples/chart-streaming`](../../examples/chart-streaming) 滚动显示三条各含 15,000 个样本的波形，每条每秒 1,000 个样本；`-mode path`、`-mode raw` 和 `-mode index` 用于比较不同的绘制策略。

## 堆叠

`chart.Stack(series, how)` 把各系列堆叠起来，就像堆叠柱状图和堆叠面积图显示的那样：`series[s][i]` 是第 s 个系列的第 i 个值，结果的 `[s][i]` 是它在第 i 个堆叠中覆盖的 `Segment`。`chart.StackStandard` 把值从 0 向上堆叠，负值从 0 向下堆叠；`chart.StackNormalized` 按占堆叠总和的份额堆叠，从 0 到 1；`chart.StackCenter` 围绕 0 堆叠，形成流图。

```go
stacked := chart.Stack([][]float64{search, direct}, chart.StackStandard)
for si, series := range stacked {
	for i, seg := range series {
		chart.Rect(x.Band(i), y.Span(seg.Lo, seg.Hi)).Style(s.Background(colors[si]))
	}
}
```

## 饼图与环形图

`chart.Pie(values, pad)` 按各值的顺序从十二点钟方向起分配一个圆，相邻扇区之间留出 `pad` 弧度，`chart.Sector(cx, cy, inner, outer, slice)` 返回一个扇区的路径：`inner` 为 0 时是楔形，否则是环形图的一块。`chart.SliceAt` 找到相对于圆心的某个点所在的扇区，`chart.Polar` 找到某个角度处的点，即扇区标签所在的位置：

```go
slices := chart.Pie(shares, 0.03)
hovered := ui.NewSignal(-1)

var ring ui.Element
ring = ui.Box().Style(s.Width(160), s.Height(160)).Label("Users by platform").
	OnPointerMove(func(x, y float32) {
		if i, ok := chart.SliceAt(slices, x-80, y-80, 50, 80); ok {
			hovered.Set(i)
		} else {
			hovered.Set(-1)
		}
	}).
	OnHover(func(in bool) {
		if !in {
			hovered.Set(-1)
		}
	}).
	Draw(func(p *ui.Painter, r ui.Rect) {
		for i, sl := range slices {
			outer := float32(76)
			if i == hovered.Peek() {
				outer = 80
			}
			p.FillPath(chart.Sector(r.X+80, r.Y+80, 50, outer, sl), colors[i])
		}
	})
ui.Effect(func() {
	hovered.Get()
	ring.Repaint()
})
```

## 选择

`chart.Select` 让绘图区从 `xs`（按升序排列）的各点中选择一个：指针位于绘图区上时，选离指针最近的点；指针离开后则不选（`-1`）。绘图区作为 Tab 的一个停留点获得键盘焦点；Left、Right、Home 和 End 移动选择，Escape 清除选择。在 `ui.Dynamic` 中用标记显示选择：

```go
sel := ui.NewSignal(-1)
describe := func(i int) string { return fmt.Sprintf("%s: %.1f °C", hours[i], temps[i]) }

chart.Select(area, chart.Selection{
	Index:    sel,
	Xs:       func() []float32 { return xs },
	Label:    "Temperature",
	Describe: describe,
})

ui.Dynamic(func() {
	i := sel.Get()
	if i < 0 {
		return
	}
	chart.RuleX(xs[i], 1).Style(s.Background(s.Palette.TextMuted))
	chart.Point(xs[i], ys[i], 10, 10).Style(s.Radius(5), s.Background(s.Palette.Accent))
	chart.Anchor(xs[i], 1, s.Center, s.Start, func() {
		ui.Text(describe(i)).Style(
			s.NoWrap(true), s.Padding(3, 8), s.Radius(6), s.Background(s.Palette.Surface),
		)
	})
})
```

对于带标度的点，`xs` 是它们的中间；`chart.Nearest` 为你自己的选择找到离某个比例最近的点，带标度的 `Index` 则找到对应的带。

## 对不断增长的数据重复查询

`MinMax` 是无状态的，接受绘图区的比例。对于大部分保持不变的大量历史数据，改为每个系列保留一个 `MinMaxIndex`。`Update` 借用完整的原始 X 和 Y 切片，只为新追加的后缀建立索引；`Query` 把 X 映射为所请求视口的比例，Y 保持不变：

```go
var index chart.MinMaxIndex
var dx, dy []float32
var path ui.Path

// After appending samples to rawX and rawY:
index.Update(rawX, rawY)

// In the plot's Draw callback, with finite float32 viewport bounds lo < hi:
dx, dy = index.Query(dx, dy, lo, hi, int(math.Ceil(float64(r.W*p.Scale()))))
p.StrokePath(chart.LineInto(&path, r, dx, dy, chart.CurveLinear), 2, color)
```

`StrokePolyline` 也可以使用这些比例，只需先用 `chart.X` 和 `chart.Y` 换算。原始样本要保留，以便精确读取光标处的值；降采样后的点只是绘制用的几何形状。

在每一段有限值内，X 必须不减小。两个输入中的 NaN 和无穷大都会断开折线。`Query` 先用 float32 计算 `(x-lo)/(hi-lo)`（包括其舍入），再分配像素列，并保留 `MinMax` 的规则：相等极值取第一个、保持时间顺序、保留边界的相邻点。无效的边界、溢出的跨度或非正的像素宽度会返回空输出。

已建立索引的样本不要修改。追加导致的重新分配没有问题，但替换数据、编辑数据或删除其前缀，都需要先 `Reset`，再对保留下来的历史调用 `Update`。`Reset` 会释放所有借用的切片和索引内存。对于滑动窗口，请自行限制历史的长度并定期重建，就像 [`examples/chart-streaming`](../../examples/chart-streaming) 那样。不要复制已填充的索引，也不要并发访问它；输出不得与输入共用内存。平移、缩放和 DPI 变化只需再查询一次，无需重建。

索引为每个完整的 16 样本块、以及其上每对完整的块，各存储两个原始样本位置。构建为 O(N)，追加 K 个新样本的均摊开销为 O(K)，存储为 O(N/16 + R)，其中 R 是有限值段的数量。查询对每一段做二分查找，跳过完全位于一个像素列内的块，并扫描跨越像素列边界的块。对于少量数据、单次查询、经常编辑的样本或非常多的空隙，请优先使用 `MinMax`。

### 按当前视口设置 Y 轴范围

`index.YExtent(lo, hi)` 返回视口内采样的精确 Y 值上下界，包含 X 的两个端点和重复的 X 值。它复用 `Query` 的索引，在绘图前就能调用，也无需提供像素宽度。视口内没有有限样本或边界无效时，返回 `ok == false`。

```go
y := chart.NewLinear(0, 1) // 应用的默认刻度
if minY, maxY, ok := index.YExtent(lo, hi); ok {
	y = chart.NewLinear(float64(minY), float64(maxY)).Nice(5)
}
```

这个范围表示视口内的采样值。曲线也可能使用 `Query` 为绘图保留的相邻点，在两个采样点之间穿过视口。这种情况由应用决定如何设置轴范围。查询检查每段有限值，复用完整块的极值，只逐个读取匹配范围两端的样本。

## 辅助功能

用 `Label` 命名图表（或它的绘图区），并为辅助技术需要读取的交互标记命名，例如柱子的月份和值。选中点 `i` 时，`Select` 把绘图区的辅助功能标签设为 `Selection.Describe(i)`，否则设为 `Selection.Label`；方向键、Home 或 End 移到一个点时，屏幕阅读器会读出这个点，因为它们不会再次读出已获得焦点的元素的名称。

这个包没有提供的功能：缩放和平移、图例（请自己用行构建），以及避免重叠的标签。
