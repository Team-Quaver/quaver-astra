# Charts

<!-- preview chart 300 -->

Package `ui/chart` builds charts without a look of their own, as headless
libraries such as visx do on the web, with the parts of Swift Charts:
scales that map data onto a plot and pick round ticks, a plot with axes
around it, marks that are elements you style as any other, paths of lines,
areas and pie slices for `Draw` functions, stacking, downsampling, and a
selection that the pointer and the keyboard move. Every color, size and font
is yours.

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

Positions on a plot are fractions of it, from `0` to `1`: along x from its
left edge, and along y from its bottom up, the way values grow. Scales turn
data into fractions; marks place themselves in percentages of the plot, so
they follow the plot as it resizes without being made again; `Draw` functions
get the plot's box, and `chart.X(r, f)` and `chart.Y(r, f)` turn fractions
into points in it.

## Scales

- `chart.NewLinear(lo, hi)` maps numbers. `Nice(n)` rounds the domain out to
  the round values of about `n` ticks, and `Ticks(n)` returns them: 1, 2 or 5
  times a power of ten apart, with as many decimals as the step needs, or
  labeled by `Format`. `At(v)` is where a value is, `Span(a, b)` the stretch
  between two, as a bar's from 0 to its value, and `Invert(f)` the value at a
  fraction, as under the pointer. `Clamp` keeps values outside the domain at
  its ends; `chart.Extent(values...)` returns the smallest and the largest.
- `chart.NewLog(lo, hi)` gives equal ratios equal distances: 1, 10 and 100 are
  equally spaced. Both ends must be positive or both negative; reversed
  domains work too. `Base` defaults to 10 (2 and `math.E` work too); it
  changes ticks and `Nice()`, not the positions. `Nice()` extends to whole
  powers of the base. `Ticks(n)` is a density hint: short domains with integer
  bases include minor multiples, whose labels are omitted when crowded.
  `Format` labels every tick when set. Constant domains get one tick at their
  value, including noninteger bases.
- `chart.NewSymLog(lo, hi)` includes negative values and zero, using
  `sign(v) * log1p(abs(v)/c)`. `Constant` is `c`, `1` when zero: the size of
  the nearly linear region around zero; larger magnitudes are logarithmic.
  `Ticks(n)` and `Nice(n)` choose round numbers in the original units, placed
  nonlinearly. A nonpositive count, or a nice request that does not settle on
  a stable domain, leaves the original domain unchanged.
- `chart.NewBand(labels...)` gives each label a band, as the bars of a bar
  chart: `Band(i)` is the i-th's stretch, `At(i)` its middle, `Width()` their
  width, and `Index(f)` the band at a fraction. `Padding(inner, outer)` leaves
  room between the bands and around them, in fractions of a band's step. Its
  `Ticks()` are the labels, in the middle of their bands.
- `chart.NewTime(from, to)` maps times. Its ticks fall on round times in the
  times' location, chosen for the span: seconds, quarters of an hour,
  midnights, Sundays, the firsts of months or years; each is labeled with what
  changed since the last round time of the coarser unit (`"2026"`, `"Mar"`,
  `"Mar 5"`, `"14:00"`, `":30"`). `Nice(n)` rounds the domain out to those
  round times.

Ticks are `chart.Tick` values (`At`, `Value`, `Label`): make your own for axes
a scale does not mark.

### Wide ranges and signed data

```go
latency := chart.NewLog(0.01, 1000) // milliseconds, five orders of magnitude
position := latency.At(0.1)         // 0.2 of the plot
value := latency.Invert(0.5)        // about 3.162 ms

changes := chart.NewSymLog(-1000, 1000)
changes.Constant = 10
baseline := changes.At(0)           // 0.5; zero is valid
bar := changes.Span(0, -100)        // a signed bar around that baseline
```

Both scales have `At`, `Invert`, `Span`, `Clamp` and `Format`, as `Linear`
does. Keep the domain in data units; apply `At` to each sample, then use
normal marks and paths. A logarithmic bar needs a nonzero baseline: use
`SymLog` for bars around zero. NaN samples propagate as missing values, which
line and area paths leave as gaps. Without clamping, values of the wrong sign
give NaN on a log scale and zero maps to infinity off its plot. With `Clamp`,
out-of-domain values, including zero, stay at the ends.

Domains must be finite. A log domain cannot touch or cross zero, its nonzero
base must be finite and greater than 1, and a symlog scale's nonzero constant
must be finite and positive. Invalid scales give NaN positions and no ticks;
`Nice` leaves them unchanged. At the float64 limits, log `Nice` retains an
edge if the next power is unrepresentable. The gallery's Charts page compares
linear and log latencies and lets you adjust the symlog linear region.

### Fixed color thresholds

`chart.NewThreshold(100, 300)` classifies finite values into three
buckets: below 100, from 100 up to 300, and 300 or above. Use the same
scale across filters and time windows to keep the meaning of colors
stable, as in a latency heat map with service targets. `NewThreshold`
copies the supplied values into `Threshold.Cutoffs`. Keep the cutoffs
finite and strictly increasing.

```go
latency := chart.NewThreshold(100, 300) // milliseconds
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

`Index` gives no bucket for NaN or infinity, so those cells can show
a missing-data style. Use `Len` and `Bounds(i)` to build a legend from
the same thresholds. The lower limit is inclusive and the upper limit
is exclusive. Negative and positive infinity in those bounds indicate
an open end. On a dashboard, add text labels for the ranges so that
their meaning is available alongside the colors.

## The plot and its axes

`chart.Plot` lays the plot's area out with an axis on each side that
`chart.Axes` gives ticks to: `Left` and `Right` along the height, `Top` and
`Bottom` along the width. The plot is a [grid](grid.md) of three columns and
three rows, the area in the middle cell and the axes around it, each as wide
(or high) as its labels: they stay in the layout, so the axes take the room
they need and the area takes the rest: give the plot a height (or
`s.Height(s.Fill)` / `s.Grow(1)`), and set `Axes.Gap` for room between the labels
and the area. `Axes.Label` makes each label, centered on its tick; it is plain
single-line text by default. Keep custom labels on one line with `NoWrap`:

```go
label := func(side chart.Side, tick chart.Tick) {
	ui.Text(tick.Label).Style(s.NoWrap(true), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
}
chart.Plot(chart.Axes{Left: y.Ticks(4), Bottom: x.Ticks(), Label: label, Gap: 6}, build).
	Style(s.Height(200))
```

The `build` function receives `area`, an element to style (background, border,
or a `Draw` function painting grid lines and paths) and add marks to.

## Marks

Marks are elements in the area, placed in percentages of it: style them, name
them for assistive technology, give them tooltips, and handle their clicks as
any element.

- `chart.Rect(x, y)` covers a stretch along x and up y: a bar, a band of a
  range, or a cell of a heat map.
- `chart.RectStyle(x, y)` returns the positioning attributes of a `Rect`, to
  bind a mark's position and size to signals and animate them with a
  [`Transition`](transitions.md).
- `chart.Point(x, y, w, h)` is `w` by `h` DIPs, centered on a point: a dot of
  a scatter plot or the point a selection is on.
- `chart.RuleX(x, width)` is a vertical line across the plot, and
  `chart.RuleY(y, height)` a horizontal one: a threshold or an average.
- `chart.Anchor(x, y, h, v, build)` places what `build` adds at a point, of
  any size: `s.Center` centers it there, `s.Start` puts its left (`h`) or top
  (`v`) edge there, and `s.End` its right or bottom edge, so `s.Center, s.End`
  shows a label above a bar.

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

A mark bound with `chart.RectStyle` and a `ui.Transition` moves smoothly as
its signal changes:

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

### Scales that move

When new data needs another domain, `chart.AnimateLinear` makes a scale that
moves from the domain it shows to the new one, frame by frame, as a
`ui.Animation` says, so that the grid lines, labels and marks placed with it
slide to their new places rather than jumping. Read it in bindings and `Draw`
functions as a signal: `Get` is the scale in this frame, `Target` the one it
heads for, and `Ticks(n)` the target's ticks placed on the scale as it is,
new ones coming in from where their values were. While the desktop asks for
less motion, the domain changes at once.

`Axes.Ticks` gives the axes' ticks in a binding, in place of `Left`, `Right`,
`Top` and `Bottom`: as what it reads changes, the plot makes the axes whose
ticks changed again, while its area and the marks in it stay. Bars bound to
the target scale and moved by a `Transition` as long as the scale's animation
keep pace with the grid lines, and their bindings run once per change, not
each frame:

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

## Lines and areas

`chart.Line(r, xs, ys, curve)` returns the path of a line through points, and
`chart.Area(r, xs, lo, hi, curve)` the path of the area between two lines, for
a `Draw` function of the area to stroke and fill. `xs` and `ys` are fractions,
as scales return; nil `lo` is the bottom of the plot, and a NaN breaks the
line or the area there, for missing values. The curve joins the points:
`chart.CurveLinear` with straight lines, `chart.CurveMonotone` smoothly
without going past the values of the points it joins, and
`chart.CurveStepAfter`, `chart.CurveStepBefore` and `chart.CurveStep` in
steps.

```go
area.Draw(func(p *ui.Painter, r ui.Rect) {
	t := p.Theme()
	p.FillPath(chart.Area(r, xs, nil, ys, chart.CurveMonotone), t.Accent.Alpha(0.15))
	p.StrokePath(chart.Line(r, xs, ys, chart.CurveMonotone), 2, t.Accent)
})
```

### Live data

A line of thousands of samples, redrawn every frame as new ones arrive, needs
fewer points than it has samples: `chart.MinMax` keeps the lowest and highest
sample of each pixel column, in their order, and the ends of each run, so that
the line looks the same and narrow spikes still show. Its `xs` are fractions
that never decrease; a NaN or infinity breaks the line. It writes into the
slices you pass, and `chart.LineInto` into the path you pass, so a view
keeping them draws without allocating once warm. Keep the raw samples for
selections and readings.

`Painter.StrokePolyline` strokes points in DIPs with round joins and caps, as
`StrokePath` would, faster for lines that change every frame: on a GPU it
draws each segment as a rounded rectangle, rather than rasterizing the whole
line into a mask on the CPU. Where segments overlap, their antialiased edges
can look a little bolder than `StrokePath`'s. Translucent lines, and drawing
without a GPU, take `StrokePath`'s way, since overlapping segments would show
darker there; a translucent line of one segment has none to overlap and stays
fast on a GPU.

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

For periodic streaming updates, schedule a tick with `c.After` that updates
the samples and calls `area.Repaint()`, leaving the axes and surrounding UI
untouched. [`examples/chart-streaming`](../../examples/chart-streaming)
scrolls three waveforms of 15,000 samples at 1,000 samples a second each;
`-mode path`, `-mode raw`, and `-mode index` compare drawing strategies.

## Stacks

`chart.Stack(series, how)` piles series up, as stacked bars and areas show
them: `series[s][i]` is the i-th value of the s-th series, and the result's
`[s][i]` the `Segment` it covers in the i-th stack. `chart.StackStandard`
piles values up from 0, and negative values down from it;
`chart.StackNormalized` in shares of the stack's sum, from 0 to 1; and
`chart.StackCenter` around 0, as a streamgraph.

```go
stacked := chart.Stack([][]float64{search, direct}, chart.StackStandard)
for si, series := range stacked {
	for i, seg := range series {
		chart.Rect(x.Band(i), y.Span(seg.Lo, seg.Hi)).Style(s.Background(colors[si]))
	}
}
```

## Pies and donuts

`chart.Pie(values, pad)` divides a circle among values, in their order from
twelve o'clock, with `pad` radians between them, and
`chart.Sector(cx, cy, inner, outer, slice)` returns the path of a slice: a
wedge with `inner` 0, a piece of a donut otherwise. `chart.SliceAt` finds the
slice at a point relative to the center, and `chart.Polar` the point at an
angle, where a slice's label goes:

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

## Selection

`chart.Select` makes the area choose one of the points in `xs` (in ascending
order): the one nearest the pointer while it is over the area, and none (`-1`)
once it leaves. The area takes the keyboard focus as one stop of Tab; Left,
Right, Home, and End move the choice, and Escape clears it. Show the choice
with marks inside `ui.Dynamic`:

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

For the points of a band scale, `xs` are their middles; `chart.Nearest` finds
the point nearest a fraction for selections of your own, and a band's `Index`
the band.

## Repeated queries of growing data

`MinMax` is stateless and takes plot fractions. For large histories that
mostly stay unchanged, keep a `MinMaxIndex` per series instead. `Update`
borrows the full raw X and Y slices and indexes only their appended suffix;
`Query` maps X to fractions for the requested viewport and leaves Y unchanged:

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

`StrokePolyline` can use these same fractions after converting them with
`chart.X` and `chart.Y`. Keep the raw samples for precise cursor readings;
reduced points are drawing geometry.

X must be nondecreasing within each finite run. NaN and infinity in either
input break the line. `Query` uses float32 `(x-lo)/(hi-lo)`, including its
rounding, before assigning pixel columns, and preserves `MinMax`'s first equal
extremum, time order, and boundary neighbors. Invalid bounds, an overflowing
span, or a nonpositive pixel width return empty output.

Do not modify existing samples while indexed. Reallocation from appending is
fine, but replacing data, editing it, or removing its prefix requires `Reset`
followed by `Update` of the retained history. `Reset` releases all borrowed
slices and index memory. Bound your own history and rebuild periodically for a
sliding window, as [`examples/chart-streaming`](../../examples/chart-streaming)
does. Do not copy a populated index or access it concurrently; output must not
alias input. Pan, zoom, and DPI changes need only another query, without a
rebuild.

The index stores two original sample positions per completed 16-sample block
and per completed pair of blocks above it. Construction is O(N), append
amortizes to O(K) for K new samples, and storage is O(N/16 + R), where R is
the finite-run count. Queries binary-search each run, skip whole blocks inside
a pixel column, and scan blocks crossing a column boundary. For small data, a
single query, frequently edited samples, or very many gaps, prefer `MinMax`.

### Scaling Y to the current viewport

`index.YExtent(lo, hi)` returns exact Y bounds of the samples whose X lies
within the viewport, including both endpoints and duplicate X values. It
uses the same index as `Query`, works before drawing or choosing a pixel
width, and reports `ok == false` when the viewport contains no finite sample
or its bounds are invalid.

```go
y := chart.NewLinear(0, 1) // the app's fallback scale
if minY, maxY, ok := index.YExtent(lo, hi); ok {
	y = chart.NewLinear(float64(minY), float64(maxY)).Nice(5)
}
```

The extent describes sampled values inside the viewport. A curve can also
pass through the viewport between samples, using the neighbors `Query`
keeps for drawing. Use the app's scale policy for that case. The extent
query checks each finite run, reads stored extrema for complete blocks,
and visits individual samples at the ends of the matching ranges.

## Accessibility

Name the plot (or its area) with `Label`, and name any interactive marks
assistive technology should read, such as a bar's month and value. `Select`
sets the area's accessible label to `Selection.Describe(i)` while point `i` is
chosen and `Selection.Label` otherwise, and screen readers read out the point
the arrow keys, Home or End come to, as they do not read a focused element's
name again.

What the package leaves out: zooming and panning, legends (build your own
rows), and collision-avoiding labels.
