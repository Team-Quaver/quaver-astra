package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

// scatterPoint is a point of the scatter plot: a car's weight and fuel use.
type scatterPoint struct{ weight, use float64 }

var (
	chartMonths = []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	// chartColors color the series, in light and dark windows alike.
	chartColors = []s.Color{s.Hex("#3b82f6"), s.Hex("#10b981"), s.Hex("#f59e0b"), s.Hex("#ec4899")}
	// The visits of the stacked areas, by week, from three sources.
	chartSources = []string{"Search", "Social", "Direct"}
	chartVisits  = [][]float64{
		{30, 34, 38, 36, 42, 47, 45, 52, 58, 55, 61, 66},
		{12, 15, 13, 19, 24, 22, 28, 31, 27, 35, 38, 36},
		{20, 19, 22, 21, 23, 22, 25, 24, 27, 26, 28, 30},
	}
	chartPlatforms = []string{"macOS", "Windows", "Linux", "Browsers"}
	chartShares    = []float64{46, 31, 14, 9}
	// bars grow and shrink to new values.
	chartMove = &ui.Transition{Animation: ui.Animation{Duration: 350 * time.Millisecond}, Position: true, Size: true}
)

// newSales returns the Sales chart's data, the same at every start.
func newSales() []float64 {
	r := rand.New(rand.NewPCG(1, 2))
	sales := make([]float64, len(chartMonths))
	for i := range sales {
		sales[i] = 40 + 50*math.Sin(float64(i)/3.5) + 20*r.Float64()
	}
	return sales
}

// newScatter returns the scatter plot's points, the same at every start.
func newScatter() [3][]scatterPoint {
	r := rand.New(rand.NewPCG(1, 2))
	var s [3][]scatterPoint
	for k := range s {
		for range 24 {
			w := 1100 + 450*float64(k) + 170*r.NormFloat64()
			s[k] = append(s[k], scatterPoint{w, 3 + w/420 + 0.9*r.NormFloat64()})
		}
	}
	return s
}

var (
	axisText  = s.Of(s.NoWrap(true), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	plot200   = s.Height(200)
	chartCard = s.Of(s.Width(340), s.MinWidth(0))
	legendRow = s.Of(s.Direction(s.Horizontal), s.Gap(14), s.Wrap(true))
	swatch    = s.Of(s.Width(10), s.Height(10), s.Radius(3))
	chartsRow = s.Of(s.Direction(s.Horizontal), s.Gap(16), s.Wrap(true), s.Align(s.Start))
)

// axisLabel is the look of the labels of the charts' axes.
func axisLabel() func(chart.Side, chart.Tick) {
	return func(_ chart.Side, tick chart.Tick) { ui.Text(tick.Label).Style(axisText) }
}

// gridLines paints a line across the plot at each tick of y, and along it
// at each of x.
func gridLines(area ui.Element, x, y []chart.Tick) {
	area.Draw(func(p *ui.Painter, r ui.Rect) {
		for _, tick := range y {
			p.Line(r.X, chart.Y(r, tick.At), r.X+r.W, chart.Y(r, tick.At), 1, p.Theme().Border)
		}
		for _, tick := range x {
			p.Line(chart.X(r, tick.At), r.Y, chart.X(r, tick.At), r.Y+r.H, 1, p.Theme().Border)
		}
	})
}

// legend shows the series' names by their colors.
func legend(names []string) {
	ui.Row().Style(legendRow).Children(func() {
		for i, name := range names {
			ui.Row().Style(row, s.Gap(6)).Children(func() {
				ui.Box().Style(swatch, s.Background(chartColors[i]))
				ui.Text(name).Style(small)
			})
		}
	})
}

func (g *gallery) charts() {
	ui.Text("Package ui/chart has scales, axes and marks without a look: the marks are elements styled here, " +
		"and lines, areas and slices paths these cards paint.").Style(muted)
	for _, pair := range [][2]func(){
		{func() { card("Sales", func() { g.salesChart() }).Style(chartCard) }, func() { card("Live data", func() { g.liveChart() }).Style(chartCard) }},
		{func() { card("Visits by source", func() { g.stackedChart() }).Style(chartCard) }, func() { card("Weight and fuel use", func() { g.scatterChart() }).Style(chartCard) }},
		{func() { card("Users by platform", func() { g.donutChart() }).Style(chartCard) }, func() { card("Latency across orders of magnitude", func() { g.latencyChart() }).Style(chartCard) }},
		{func() { card("Signed changes around zero", func() { g.signedChart() }).Style(chartCard) }, func() {}},
	} {
		ui.Row().Style(chartsRow).Children(func() { pair[0](); pair[1]() })
	}
}

// salesChart is a bar chart whose bars grow to new values, show tooltips
// and choose a month when clicked, with the value above the one chosen.
func (g *gallery) salesChart() {
	sales := ui.NewSignalFunc(newSales(), slices.Equal)
	month := ui.NewSignal(-1)
	ui.Row().Style(row).Children(func() {
		ui.Text(func() string {
			if m := month.Get(); m >= 0 {
				return fmt.Sprintf("%s: $%.1fk", chartMonths[m], sales.Get()[m])
			}
			return "Click a bar to choose its month."
		}).Style(muted, grow)
		ui.Button("Shuffle").OnClick(func() {
			s := make([]float64, len(chartMonths))
			for i := range s {
				s[i] = 10 + 110*rand.Float64()
			}
			sales.Set(s)
		})
	})
	x := chart.NewBand(chartMonths...).Padding(0.3, 0.1)
	// The scale moves to new sales' as the bars grow to them: its grid
	// lines and the axis's labels slide along, and the bars, bound to
	// the scale it heads for, move with a Transition of the same length.
	y := chart.AnimateLinear(func() chart.Linear {
		_, hi := chart.Extent(sales.Get()...)
		y := chart.NewLinear(0, hi).Nice(4)
		y.Format = func(v float64) string {
			if v == 0 {
				return "$0"
			}
			return fmt.Sprintf("$%.0fk", v)
		}
		return y
	}, chartMove.Animation)
	// Every other month is labeled, so that the labels keep apart.
	var months []chart.Tick
	for i, tick := range x.Ticks() {
		if i%2 == 0 {
			months = append(months, tick)
		}
	}
	axes := chart.Axes{Label: axisLabel(), Gap: 6, Ticks: func(side chart.Side) []chart.Tick {
		switch side {
		case chart.Left:
			return y.Ticks(4)
		case chart.Bottom:
			return months
		}
		return nil
	}}
	chart.Plot(axes, func(area ui.Element) {
		area.Draw(func(p *ui.Painter, r ui.Rect) {
			for _, tick := range y.Ticks(4) {
				p.Line(r.X, chart.Y(r, tick.At), r.X+r.W, chart.Y(r, tick.At), 1, p.Theme().Border)
			}
		})
		for i := range chartMonths {
			ui.Box().Style(s.Dynamic(func() s.Attr {
				fill := s.Palette.Accent
				if m := month.Get(); m >= 0 && m != i {
					fill = s.Palette.Accent.Alpha(0.35)
				}
				return s.Of(chart.RectStyle(x.Band(i), y.Target().Span(0, sales.Get()[i])), s.Radius(3), s.Background(fill),
					s.Cursor(s.CursorPointer), ui.Animate(chartMove))
			})).Label(chartMonths[i]).Tooltip(func() string { return fmt.Sprintf("%s: $%.1fk", chartMonths[i], sales.Get()[i]) }).
				OnClick(func() {
					if month.Peek() == i {
						month.Set(-1)
					} else {
						month.Set(i)
					}
				})
		}
		ui.Dynamic(func() {
			if i := month.Get(); i >= 0 {
				v := sales.Get()[i]
				chart.Anchor(x.At(i), y.Target().At(v), s.Center, s.End, func() {
					ui.Text(fmt.Sprintf("%.0f", v)).Style(axisText, s.FontWeight(s.Bold), s.Padding(0, 0, 4, 0))
				})
			}
		})
	}).Label("Sales by month").Style(plot200)
}

// liveChart is a line of the last minute of samples, which a goroutine
// adds to every second, with the point under the pointer, or the arrows,
// chosen.
func (g *gallery) liveChart() {
	selected := ui.NewSignal(-1)
	y := chart.NewLinear(0, 1)
	y.Format = func(v float64) string { return fmt.Sprintf("%.0f%%", 100*v) }
	yt := y.Ticks(4)
	// The points, where they are in the plot, follow the samples.
	type points struct {
		xs, ys []float32
		end    time.Time
	}
	pts := ui.NewMemoFunc(func() points {
		samples, end := g.samples.Get(), g.now.Get().Truncate(time.Second)
		x := chart.NewTime(end.Add(-59*time.Second), end)
		n := len(samples)
		p := points{xs: make([]float32, n), ys: make([]float32, n), end: end}
		for i, v := range samples {
			p.xs[i], p.ys[i] = x.At(end.Add(time.Duration(i-n+1)*time.Second)), y.At(v)
		}
		return p
	}, nil)
	at := func(i int) time.Time {
		p := pts.Peek()
		return p.end.Add(time.Duration(i-len(p.xs)+1) * time.Second)
	}
	describe := func(i int) string {
		return fmt.Sprintf("%s: %.0f%%", at(i).Format("15:04:05"), 100*g.samples.Peek()[i])
	}
	ui.Text(func() string {
		if i := selected.Get(); i >= 0 && i < len(pts.Get().xs) {
			return describe(i)
		}
		return "Point at the line, or focus it and use the arrows."
	}).Style(muted)
	ui.Dynamic(func() {
		end := pts.Get().end
		xt := chart.NewTime(end.Add(-59*time.Second), end).Ticks(4)
		chart.Plot(chart.Axes{Left: yt, Bottom: xt, Label: axisLabel(), Gap: 6}, func(area ui.Element) {
			area.Draw(func(p *ui.Painter, r ui.Rect) {
				t := p.Theme()
				for _, tick := range yt {
					p.Line(r.X, chart.Y(r, tick.At), r.X+r.W, chart.Y(r, tick.At), 1, t.Border)
				}
				pp := pts.Peek()
				if len(pp.xs) < 2 {
					return
				}
				p.FillPath(chart.Area(r, pp.xs, nil, pp.ys, chart.CurveMonotone), t.Accent.Alpha(0.12))
				p.StrokePath(chart.Line(r, pp.xs, pp.ys, chart.CurveMonotone), 2, t.Accent)
			})
			chart.Select(area, chart.Selection{Index: selected, Xs: func() []float32 { return pts.Get().xs },
				Label: "Live samples", Describe: describe})
			ui.Dynamic(func() {
				p := pts.Get()
				if i := selected.Get(); i >= 0 && i < len(p.xs) {
					chart.RuleX(p.xs[i], 1).Style(s.Background(s.Palette.TextMuted))
					chart.Point(p.xs[i], p.ys[i], 10, 10).Style(s.Radius(5), s.Background(s.Palette.Accent), s.BorderWidth(2), s.BorderColor(s.Palette.Background))
				}
			})
		}).Style(plot200)
	})
}

// stackedChart piles three series of areas up, as values or as shares.
func (g *gallery) stackedChart() {
	stacking := ui.NewSignal(0)
	ui.Segmented(stacking, "Values", "Shares").Label("Stacking").Style(s.AlignSelf(s.Start))
	weeks := len(chartVisits[0])
	x := chart.NewLinear(1, float64(weeks))
	x.Format = func(v float64) string { return fmt.Sprintf("W%.0f", v) }
	xt := x.Ticks(6)
	xs := make([]float32, weeks)
	for i := range xs {
		xs[i] = x.At(float64(i + 1))
	}
	ui.Dynamic(func() {
		how := chart.StackStandard
		if stacking.Get() == 1 {
			how = chart.StackNormalized
		}
		stacked := chart.Stack(chartVisits, how)
		hi := 0.0
		for _, seg := range stacked[len(stacked)-1] {
			hi = max(hi, seg.Hi)
		}
		y := chart.NewLinear(0, hi).Nice(4)
		if how == chart.StackNormalized {
			y = chart.NewLinear(0, 1)
			y.Format = func(v float64) string { return fmt.Sprintf("%.0f%%", 100*v) }
		}
		yt := y.Ticks(4)
		chart.Plot(chart.Axes{Left: yt, Bottom: xt, Label: axisLabel(), Gap: 6}, func(area ui.Element) {
			area.Draw(func(p *ui.Painter, r ui.Rect) {
				for _, tick := range yt {
					p.Line(r.X, chart.Y(r, tick.At), r.X+r.W, chart.Y(r, tick.At), 1, p.Theme().Border)
				}
				for s, series := range stacked {
					lo, hi := make([]float32, weeks), make([]float32, weeks)
					for i, seg := range series {
						lo[i], hi[i] = y.At(seg.Lo), y.At(seg.Hi)
					}
					p.FillPath(chart.Area(r, xs, lo, hi, chart.CurveMonotone), chartColors[s].Alpha(0.75))
					p.StrokePath(chart.Line(r, xs, hi, chart.CurveMonotone), 1.5, chartColors[s])
				}
			})
		}).Label("Visits by source").Style(s.Height(180))
	})
	legend(chartSources)
}

// scatterChart shows cars as points, by weight and fuel use, in three
// classes, each point with a tooltip.
func (g *gallery) scatterChart() {
	scatter := newScatter()
	legend([]string{"Small", "Midsize", "Large"})
	var weights, uses []float64
	for _, class := range scatter {
		for _, p := range class {
			weights, uses = append(weights, p.weight), append(uses, p.use)
		}
	}
	x := chart.NewLinear(chart.Extent(weights...)).Nice(4)
	y := chart.NewLinear(chart.Extent(uses...)).Nice(4)
	x.Format = func(v float64) string { return fmt.Sprintf("%.1f t", v/1000) }
	y.Format = func(v float64) string { return fmt.Sprintf("%.0f L", v) }
	xt, yt := x.Ticks(4), y.Ticks(4)
	chart.Plot(chart.Axes{Left: yt, Bottom: xt, Label: axisLabel(), Gap: 6}, func(area ui.Element) {
		gridLines(area, xt, yt)
		for k, class := range scatter {
			for _, p := range class {
				chart.Point(x.At(p.weight), y.At(p.use), 9, 9).
					Style(s.Radius(4.5), s.Background(chartColors[k].Alpha(0.8)), s.BorderWidth(1), s.BorderColor(chartColors[k])).
					Tooltip(fmt.Sprintf("%.0f kg, %.1f L/100 km", p.weight, p.use))
			}
		}
	}).Label("Weight and fuel use of cars").Style(plot200)
}

var (
	donutRow   = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(28), s.GapY(16), s.Align(s.Center))
	donutMid   = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center))
	donutValue = s.Of(s.FontSize(24), s.FontWeight(s.Bold))
	donutKeys  = s.Gap(8)
	donutName  = s.Of(s.FontSize(13), s.Width(70))
	donutShare = s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
)

// donutChart divides a ring among platforms, growing the slice under the
// pointer, whose share shows in the middle.
func (g *gallery) donutChart() {
	slices := chart.Pie(chartShares, 0.025)
	const size, inner, outer = 180, 56, 86
	hover := ui.NewSignal(-1)
	ui.Row().Style(donutRow).Children(func() {
		ring := ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true)).Label("Users by platform").
			OnPointerMove(func(x, y float32) {
				i, ok := chart.SliceAt(slices, x-size/2, y-size/2, inner, outer)
				if !ok {
					i = -1
				}
				hover.Set(i)
			}).
			OnHover(func(in bool) {
				if !in {
					hover.Set(-1)
				}
			}).
			Draw(func(p *ui.Painter, r ui.Rect) {
				for i, s := range slices {
					out := float32(outer - 4)
					if i == hover.Peek() {
						out = outer
					}
					p.FillPath(chart.Sector(r.X+size/2, r.Y+size/2, inner, out, s), chartColors[i])
				}
			})
		ring.Children(func() {
			ui.Column().Style(donutMid).Children(func() {
				ui.Text(func() string {
					if h := hover.Get(); h >= 0 {
						return fmt.Sprintf("%.0f%%", chartShares[h])
					}
					return "4.2M"
				}).Style(donutValue)
				ui.Text(func() string {
					if h := hover.Get(); h >= 0 {
						return chartPlatforms[h]
					}
					return "users"
				}).Style(small)
			})
		})
		ui.Effect(func() {
			hover.Get()
			ring.Repaint()
		})
		ui.Column().Style(donutKeys).Children(func() {
			for i, name := range chartPlatforms {
				ui.Row().Style(row).Children(func() {
					ui.Box().Style(swatch, s.Background(chartColors[i]))
					ui.Text(name).Style(donutName)
					ui.Text(fmt.Sprintf("%.0f%%", chartShares[i])).Style(donutShare)
				})
			}
		})
	})
}

// latencyChart keeps the same data and domain while switching scales,
// so the small samples become visible on the logarithmic axis.
func (g *gallery) latencyChart() {
	logScale := ui.NewSignal(true)
	ui.Checkbox(logScale, "Logarithmic scale")
	ui.Text("Same samples and domain, in milliseconds.").Style(small)
	labels := []string{"Local", "Cache", "Read", "API", "Job", "Batch"}
	values := []float64{.02, .2, 2, 20, 200, 800}
	x := chart.NewBand(labels...).Padding(.2, .1)
	linear, logarithmic := chart.NewLinear(.01, 1000), chart.NewLog(.01, 1000)
	ui.Dynamic(func() {
		at, yt := linear.At, linear.Ticks(4)
		if logScale.Get() {
			at, yt = logarithmic.At, logarithmic.Ticks(4)
		}
		xs, ys := make([]float32, len(values)), make([]float32, len(values))
		chart.Plot(chart.Axes{Left: yt, Bottom: x.Ticks(), Label: axisLabel(), Gap: 6}, func(area ui.Element) {
			gridLines(area, nil, yt)
			for i, v := range values {
				xs[i], ys[i] = x.At(i), at(v)
				chart.Point(xs[i], ys[i], 8, 8).Style(s.Radius(4), s.Background(s.Palette.Accent)).
					Label(labels[i] + " latency").Tooltip(fmt.Sprintf("%s: %g ms", labels[i], v))
			}
			area.Draw(func(p *ui.Painter, r ui.Rect) {
				for _, tick := range yt {
					p.Line(r.X, chart.Y(r, tick.At), r.X+r.W, chart.Y(r, tick.At), 1, p.Theme().Border)
				}
				p.StrokePath(chart.Line(r, xs, ys, chart.CurveLinear), 2, p.Theme().Accent)
			})
		}).Label("Latency in milliseconds").Style(plot200)
	})
}

func (g *gallery) signedChart() {
	region := ui.NewSignal(0)
	ui.Segmented(region, "c=1", "c=10", "c=100").Label("Linear region")
	ui.Text("SymLog keeps zero and both signs; c sets the linear region.").Style(small)
	values := []float64{-800, -100, -10, -1, -.1, 0, .1, 1, 10, 100, 800}
	ui.Dynamic(func() {
		y := chart.NewSymLog(-1000, 1000)
		y.Constant = []float64{1, 10, 100}[region.Get()]
		yt := y.Ticks(2)
		xs, ys := make([]float32, len(values)), make([]float32, len(values))
		chart.Plot(chart.Axes{Left: yt, Label: axisLabel(), Gap: 8}, func(area ui.Element) {
			for i, v := range values {
				xs[i], ys[i] = float32(i)/float32(len(values)-1), y.At(v)
				chart.Point(xs[i], ys[i], 8, 8).Style(s.Radius(4), s.Background(chartColors[1])).
					Label(fmt.Sprintf("Change %+g", v)).Tooltip(fmt.Sprintf("Change: %+g", v))
			}
			area.Draw(func(p *ui.Painter, r ui.Rect) {
				for _, tick := range yt {
					p.Line(r.X, chart.Y(r, tick.At), r.X+r.W, chart.Y(r, tick.At), 1, p.Theme().Border)
				}
				p.StrokePath(chart.Line(r, xs, ys, chart.CurveLinear), 2, chartColors[1])
			})
		}).Label("Signed changes").Style(plot200)
	})
}
