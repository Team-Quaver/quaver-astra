// Package chart builds charts in native UI without a look of their own,
// as headless libraries do on the web: scales that map data onto a plot
// and pick round ticks, a plot with axes around it, marks that are
// elements you style as any other, paths of lines, areas and pie slices
// for Draw functions, stacking, downsampling, and a selection that the
// pointer and the keyboard move.
//
//	x := chart.NewBand(months...).Padding(0.3, 0.15)
//	y := chart.NewLinear(0, 120).Nice(4)
//	chart.Plot(chart.Axes{Left: y.Ticks(4), Bottom: x.Ticks(), Gap: 6}, func(area ui.Element) {
//		for i, v := range sales {
//			chart.Rect(x.Band(i), y.Span(0, v)).Style(s.Background(s.Palette.Accent), s.Radius(4))
//		}
//	}).Style(s.Height(200))
//
// Positions along a plot are fractions of it, from 0 to 1: along x from its
// left edge, and along y from its bottom up, the way values grow. Marks
// place themselves in percentages of the plot, so they follow it as it
// resizes without being made again; Draw functions get the plot's box,
// and X and Y turn fractions into points in it.
//
// Data that changes often, as a stream of samples, draws best in the
// area's Draw function, with Line, Area or Painter.StrokePolyline: have
// the area repaint as the data changes, which paints the plot alone.
//
//	area.Draw(func(p *ui.Painter, r ui.Rect) { p.StrokePath(chart.Line(r, xs, ys, chart.CurveLinear), 2, blue) })
//	ui.Effect(func() { samples.Get(); area.Repaint() })
package chart

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Side is a side of a plot, where an axis goes.
type Side int

const (
	Left Side = iota
	Right
	Top
	Bottom
)

// Axes are the ticks along the sides of a plot, whose labels go beside it:
// a scale's Ticks, or ticks of your own.
type Axes struct {
	Left, Right, Top, Bottom []Tick
	// Ticks, when set, gives the ticks of each side in place of Left,
	// Right, Top and Bottom, in a binding: as what it reads changes, the
	// plot makes the axes whose ticks changed again, while its area and
	// the marks in it stay, so that they move as their bindings and
	// Transitions say, as with a scale that AnimateLinear moves.
	Ticks func(side Side) []Tick
	// Label makes the label of a tick on a side, centered on the tick;
	// nil shows its Label as text on one line. Labels of the top and
	// bottom axes are as high as their first.
	Label func(side Side, t Tick)
	// Gap is the room between the labels and the area, in DIPs.
	Gap float32
}

// Plot makes a plot with the axes around it, and returns it to style, as
// with a height: build makes what goes in its area, the middle of it,
// which it gets to style too, as with a background or a Draw function
// painting grid lines, and to add marks to.
//
//	chart.Plot(chart.Axes{Left: y.Ticks(5), Gap: 8}, func(area ui.Element) {
//		area.Draw(func(p *ui.Painter, r ui.Rect) {
//			for _, tick := range y.Ticks(5) {
//				p.Line(r.X, chart.Y(r, tick.At), r.X+r.W, chart.Y(r, tick.At), 1, s.Palette.Border)
//			}
//		})
//	}).Style(s.Height(160))
//
// The plot is a grid of three columns and three rows: its area is the
// middle cell, the left and right axes the columns beside it, as wide as
// their labels, and the top and bottom axes the rows above and below it,
// as high as theirs.
//
// Name the plot's area for assistive technology with Label.
func Plot(axes Axes, build func(area ui.Element)) ui.Element {
	label := axes.Label
	if label == nil {
		label = func(_ Side, t Tick) { ui.Text(t.Label).Style(style.NoWrap(true)) }
	}
	root := ui.Box().BaseStyle(plotGrid)
	root.Children(func() {
		area := ui.Box().BaseStyle(plotArea)
		area.Children(func() { build(area) })
		for side, ticks := range [...][]Tick{Left: axes.Left, Right: axes.Right, Top: axes.Top, Bottom: axes.Bottom} {
			side := Side(side)
			if axes.Ticks == nil {
				if len(ticks) > 0 {
					axis(side, ticks, label).Style(axisCell(side, axes.Gap))
				}
				continue
			}
			ticks := ui.NewMemoFunc(func() []Tick { return axes.Ticks(side) }, slices.Equal)
			ui.Dynamic(func() {
				if t := ticks.Get(); len(t) > 0 {
					axis(side, t, label).Style(axisCell(side, axes.Gap))
				}
			})
		}
	})
	return root
}

var (
	// plotGrid is a plot's grid: the area in the middle, the axes
	// around it, each as wide or high as its labels.
	plotGrid = style.Of(
		style.Columns(style.Tracks(style.FitContent(), style.Fr(1), style.FitContent())),
		style.Rows(style.Tracks(style.FitContent(), style.Fr(1), style.FitContent())),
	)
	plotArea = style.Of(style.ColumnStart(2), style.RowStart(2), style.MinWidth(0), style.MinHeight(0))
)

// axisCell places the axis of a side in its cell, gap clear of the area.
func axisCell(side Side, gap float32) style.Attr {
	switch side {
	case Left:
		return style.Of(style.ColumnStart(1), style.RowStart(2), style.Padding(0, gap, 0, 0))
	case Right:
		return style.Of(style.ColumnStart(3), style.RowStart(2), style.Padding(0, 0, 0, gap))
	case Top:
		return style.Of(style.ColumnStart(2), style.RowStart(1), style.Padding(0, 0, gap, 0))
	}
	return style.Of(style.ColumnStart(2), style.RowStart(3), style.Padding(gap, 0, 0, 0))
}

// axis lays out the labels of ticks along a side of the plot: each in a
// box of no width (or height) at its tick, which centers it there, with
// spaces between them that grow by the fractions of the plot between the
// ticks. The labels stay in the layout, so the axis is as wide (or as
// high) as they need.
func axis(side Side, ticks []Tick, label func(Side, Tick)) ui.Element {
	vertical := side == Left || side == Right
	// Where each tick is from the axis's start: the left, or the top.
	pos := func(t Tick) float32 {
		if vertical {
			return 1 - t.At
		}
		return t.At
	}
	sorted := slices.Clone(ticks)
	slices.SortStableFunc(sorted, func(a, b Tick) int {
		switch pa, pb := pos(a), pos(b); {
		case pa < pb:
			return -1
		case pa > pb:
			return 1
		}
		return 0
	})
	const eps = 1e-4
	var e ui.Element
	if vertical {
		e = ui.Column()
	} else {
		e = ui.Row()
	}
	// What is beside the area takes the size of its labels; what grows
	// is the spaces between them, which shrink to nothing at once.
	space := func(grow float32) {
		ui.Box().Style(style.Grow(max(grow, 1e-6)), style.Width(0), style.Height(0))
	}
	return e.Children(func() {
		prev := float32(0)
		for _, t := range sorted {
			p := pos(t)
			if p < -eps || p > 1+eps {
				continue
			}
			p = max(prev, min(1, p))
			space(p - prev)
			var slot style.Attr
			switch side {
			case Left:
				slot = style.Of(style.Direction(style.Horizontal), style.Height(0), style.Align(style.Center), style.Justify(style.End), style.NoShrink(true))
			case Right:
				slot = style.Of(style.Direction(style.Horizontal), style.Height(0), style.Align(style.Center), style.NoShrink(true))
			case Top:
				slot = style.Of(style.Width(0), style.Align(style.Center), style.Justify(style.End), style.NoShrink(true))
			default:
				slot = style.Of(style.Width(0), style.Align(style.Center), style.NoShrink(true))
			}
			ui.Box().Style(slot).Children(func() { label(side, t) })
			prev = p
		}
		space(1 - prev)
	})
}

// percent turns a fraction into a percentage of the plot.
func percent(f float32) style.Length { return style.Percent(100 * f) }

// RectStyle is the style placing a mark over the stretch x along the plot
// and y up it, as Rect places it: return it from a function of signals,
// with a look merged over it, for a mark that follows them.
//
//	ui.Box().Style(s.Dynamic(func() s.Attr { return s.Of(chart.RectStyle(x.Band(i), y.Span(0, v.Get())), bar) }))
func RectStyle(x, y Span) style.Attr {
	x0, x1 := min(x.Lo, x.Hi), max(x.Lo, x.Hi)
	y0, y1 := min(y.Lo, y.Hi), max(y.Lo, y.Hi)
	return style.Of(style.Position(style.Absolute), style.Left(percent(x0)), style.Width(percent(x1-x0)),
		style.Top(percent(1-y1)), style.Height(percent(y1-y0)))
}

// Rect places a mark over the stretch x along the plot and y up it, as a
// bar, a band of a range or a cell of a heat map: an element in the plot's
// area, which you style as any other, and name for assistive technology.
// Make it in the function of Plot.
//
//	chart.Rect(x.Band(i), y.Span(0, v)).Style(s.Background(s.Palette.Accent), s.Radius(4)).Tooltip(label)
func Rect(x, y Span) ui.Element {
	return ui.Box().BaseStyle(RectStyle(x, y))
}

// Anchor makes what build makes at the point at x along the plot and y up
// it, of any size, as a label over a bar: h and v place it. Center
// centers it on the point, Start puts its left (h) or top (v) edge there,
// and End its right or bottom edge, so that End, End shows it above and to
// the left of the point. It returns the element holding what build makes.
//
//	chart.Anchor(x.At(i), y.At(v), s.Center, s.End, func() {
//		ui.Text(label).Style(s.NoWrap(true))
//	})
func Anchor(x, y float32, h, v style.Alignment, build func()) ui.Element {
	var inner ui.Element
	// A box of no size at the point, which places its content across
	// both ways: across the row for v, across the column for h.
	ui.Row().Style(style.Position(style.Absolute), style.Left(percent(x)), style.Top(percent(1-y)),
		style.Width(0), style.Height(0), style.Align(v)).Children(func() {
		inner = ui.Column().Style(style.Width(0), style.Align(h), style.NoShrink(true)).Children(build)
	})
	return inner
}

// Point places a mark of w by h DIPs centered on the point at x along the
// plot and y up it, as a dot of a scatter plot or the point a selection is
// on, and returns it to style.
//
//	chart.Point(x.At(v.Weight), y.At(v.Height), 8, 8).Style(s.Radius(4), s.Background(s.Palette.Accent))
func Point(x, y, w, h float32) ui.Element {
	var mark ui.Element
	Anchor(x, y, style.Center, style.Center, func() {
		mark = ui.Box().BaseStyle(style.Width(w), style.Height(h), style.NoShrink(true))
	})
	return mark
}

// RuleX places a vertical line of width DIPs across the plot at x along
// it, as a threshold or the selection of a line chart, and returns it to
// color with a Background; RuleY a horizontal one at y up it.
func RuleX(x, width float32) ui.Element {
	var rule ui.Element
	ui.Column().Style(style.Position(style.Absolute), style.Left(percent(x)), style.Top(0), style.Bottom(0),
		style.Width(0), style.Align(style.Center)).Children(func() {
		rule = ui.Box().BaseStyle(style.Width(width), style.Height(style.Fill))
	})
	return rule
}

// RuleY places a horizontal line of height DIPs across the plot at y up
// it.
func RuleY(y, height float32) ui.Element {
	var rule ui.Element
	ui.Row().Style(style.Position(style.Absolute), style.Top(percent(1-y)), style.Left(0), style.Right(0),
		style.Height(0), style.Align(style.Center)).Children(func() {
		rule = ui.Box().BaseStyle(style.Height(height), style.Width(style.Fill))
	})
	return rule
}

// Selection is what Select chooses from, and where it keeps the choice.
type Selection struct {
	// Index is the point chosen, -1 for none.
	Index *ui.Signal[int]
	// Xs returns where the points are, fractions along the plot in
	// ascending order.
	Xs func() []float32
	// Label names the plot's area for assistive technology while no point
	// is chosen, and Describe tells of a point, "March: 42 sales", which
	// names it while that point is chosen.
	Label    string
	Describe func(i int) string
}

// Select makes the plot's area choose one of the points of s: the one
// nearest the pointer while it is over the area, and none once it leaves.
// The area takes the keyboard focus, as one stop of Tab, where the left
// and right arrows, Home and End move the choice, and Escape clears it;
// screen readers read out the point the keys come to (s.Describe).
// Show the choice with marks that follow s.Index, as a rule, a point and
// a label by it:
//
//	sel := ui.NewSignal(-1)
//	chart.Select(area, chart.Selection{Index: sel, Xs: func() []float32 { return xs }, Describe: describe})
//	ui.Dynamic(func() {
//		if i := sel.Get(); i >= 0 {
//			chart.RuleX(xs[i], 1).Style(s.Background(s.Palette.Border))
//		}
//	})
func Select(area ui.Element, s Selection) ui.Element {
	index := s.Index
	n := func() int { return len(s.Xs()) }
	c := ui.Current()
	move := func(i int) {
		k := n()
		if k == 0 {
			return
		}
		i = max(0, min(k-1, i))
		if i != index.Peek() && s.Describe != nil {
			// The keys came to a point: screen readers read it out, as
			// they do not read a focused element's name again.
			c.Announce(s.Describe(i))
		}
		index.Set(i)
	}
	// keys tells that the keys moved the choice since the pointer did: the
	// pointer chooses again as it moves, not while it rests.
	keys := false
	area.Focusable().OnKey(func(k ui.KeyEvent) bool {
		if k.Mods != 0 || n() == 0 {
			return false
		}
		i := index.Peek()
		switch k.Key {
		case ui.KeyRight:
			if i < 0 {
				move(0)
			} else {
				move(i + 1)
			}
		case ui.KeyLeft:
			if i < 0 {
				move(n() - 1)
			} else {
				move(i - 1)
			}
		case ui.KeyHome:
			move(0)
		case ui.KeyEnd:
			move(n() - 1)
		case ui.KeyEscape:
			if i < 0 {
				return false
			}
			index.Set(-1)
		default:
			return false
		}
		keys = true
		return true
	})
	area.OnPointerMove(func(x, _ float32) {
		keys = false
		if w := area.Bounds().W; w > 0 && n() > 0 {
			index.Set(Nearest(s.Xs(), x/w))
		}
	})
	area.OnHover(func(in bool) {
		if !in && !keys {
			index.Set(-1)
		}
	})
	area.Label(func() string {
		if i := index.Get(); i >= 0 && s.Describe != nil && i < n() {
			return s.Describe(i)
		}
		return s.Label
	})
	return area
}
