package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The cards' styles.
var (
	cardStyle = s.Of(s.Radius(cardRadius), s.Background(col(colCardBG)), s.Shadow(shadowOf(shadowCard)), s.NoShrink(true))
	cardTitle = s.Of(s.FontSize(titleFont), s.FontWeight(s.Semibold), s.LineHeight(24.0/titleFont), s.NoWrap(true))

	kpisStyle = s.Of(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Height(kpiHeight), s.Gap(gap), s.NoShrink(true))
	kpiStyle  = s.Of(cardStyle, s.Width(0), s.Grow(1), s.MinWidth(0), s.Padding(18, cardPadding, 0, cardPadding), s.Gap(6))
	kpiLabel  = s.Of(s.FontSize(13), s.LineHeight(16.0/13), s.TextColor(col(colMuted)), s.NoWrap(true))
	kpiValueS = s.Of(s.FontSize(24), s.LineHeight(32.0/24), s.FontWeight(s.Bold), s.NoWrap(true))
	deltaUp   = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.AlignSelf(s.Start), s.Height(22), s.Padding(0, 8), s.Radius(11),
		s.FontSize(12), s.FontWeight(s.Semibold), s.Background(col(colUpBG)), s.TextColor(col(colUpText)), s.NoWrap(true),
	)
	deltaDown  = s.Of(deltaUp, s.Background(col(colDownBG)), s.TextColor(col(colDownText)))
	sparkStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.End), s.Gap(sparkStep-sparkBarWidth),
		s.Position(s.Absolute), s.Right(cardPadding), s.Bottom(20),
	)

	row2Style  = s.Of(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Height(row2Height), s.Gap(gap), s.NoShrink(true))
	chartStyle = s.Of(cardStyle, s.Width(0), s.Grow(1), s.MinWidth(0), s.Padding(16, cardPadding, cardPadding, cardPadding), s.Gap(plotTop-264))
	chartHead  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Height(32), s.NoShrink(true))
	segTrack   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(2), s.Radius(8), s.Background(col(colSegmentTrack)), s.NoShrink(true))
	segStyle   = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Width(segmentWidth), s.Height(segmentHeight), s.Radius(6),
		s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(col(colMuted)), s.NoWrap(true), s.NoShrink(true),
		s.Hover(s.TextColor(col(colText))),
		s.Checked(s.Background(col(colCardBG)), s.TextColor(col(colText)), s.Shadow(shadowOf(shadowSmall))),
	)
	plotStyle = s.Of(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Height(plotBottom-plotTop), s.Overflow(s.Clip), s.NoShrink(true))
	gridStyle = s.Of(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Height(1), s.Background(col(colGrid)))
	slotStyle = s.Of(s.Width(chartSlot), s.NoShrink(true))
	barStyle  = s.Of(s.Position(s.Absolute), s.Bottom(0), s.Background(col(colBar)), s.Radius(4, 4, 0, 0))
	prevStyle = s.Of(barStyle, s.Left(3), s.Width(8), s.Background(col(colBarPrevious)))

	filtersStyle = s.Of(cardStyle, s.Width(filtersWidth), s.Padding(cardPadding))
	checkStyle   = s.Of(
		s.AlignSelf(s.Start), s.Height(checkStride), s.Padding(0, 0, 0, 1), s.Gap(11), s.LineHeight(20.0/fontSize),
	)
	compareRow  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Height(28), s.NoShrink(true))
	actionsRow  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Height(controlH), s.Gap(applyX-resetX-buttonWidth), s.NoShrink(true))
	secondaryBt = s.Of(
		s.Width(buttonWidth), s.Height(controlH), s.Padding(0), s.Radius(8), s.FontWeight(s.Medium),
		s.Background(col(colSecondaryBG)), s.BorderColor(col(colSecondaryBdr)), s.NoShrink(true),
	)
	applyStyle = s.Of(primaryBtn, s.Width(buttonWidth))
)

// gapBox is a fixed gap of h DIPs in a column.
func gapBox(h s.Length) { ui.Box().Style(s.Height(h), s.NoShrink(true)) }

// overview is the overview page: the metric cards, the chart and filter
// cards, and the orders.
func overview(d *dashboard) {
	ui.Column().Style(pageStyle).Children(func() {
		ui.Row().Style(kpisStyle).Children(func() {
			for k := range kpis {
				metricCard(d, k)
			}
		})
		ui.Row().Style(row2Style).Children(func() {
			revenueChart(d)
			filterCard(d)
		})
		ordersCard(d)
	})
}

// metricCard is metric card k: its value follows the live tick.
func metricCard(d *dashboard, k int) {
	m := kpis[k]
	ui.Column().Style(kpiStyle).Children(func() {
		ui.Text(m.label).Style(kpiLabel)
		ui.Text(func() string { return kpiValue(k, d.tick.Get()) }).Style(kpiValueS)
		delta := deltaUp
		if !m.up {
			delta = deltaDown
		}
		ui.Row().Style(delta).Children(func() { ui.Text(m.delta) })
		ui.Row().Style(sparkStyle).Children(func() {
			for _, h := range m.spark {
				ui.Box().Style(s.Width(sparkBarWidth), s.Height(s.Length(h)), s.Radius(2), s.Background(col(colSpark)))
			}
		})
	})
}

// revenueChart is the chart card: the title, the segmented control and the
// plot, whose bars follow the segment and compare.
func revenueChart(d *dashboard) {
	ui.Column().Style(chartStyle).Children(func() {
		ui.Row().Style(chartHead).Children(func() {
			ui.Text(chartTitle).Style(cardTitle)
			seg := ui.SegmentedBase(d.segment)
			seg.Group.Label("Period").Style(segTrack).Children(func() {
				for _, name := range segments {
					seg.Segment().Label(name).Style(segStyle).Children(func() { ui.Text(name) })
				}
			})
		})
		ui.Row().Style(plotStyle).Children(func() {
			for _, y := range gridLines {
				ui.Box().Style(gridStyle, s.Top(y-plotTop))
			}
			for i := range chartBars {
				plotSlot(d, i)
			}
		})
	})
}

// plotSlot is slot i of the plot: the previous period's bar, shown with
// compare, and the bar of the chosen series.
func plotSlot(d *dashboard, i int) {
	ui.Box().Style(slotStyle).Children(func() {
		ui.Box().Hidden(func() bool { return !d.compare.Get() }).Style(s.Dynamic(func() s.Attr {
			return s.Of(prevStyle, s.Height(s.Length(previousHeight(d.segment.Get(), i))))
		}))
		ui.Box().Style(s.Dynamic(func() s.Attr {
			h := s.Length(barHeight(d.segment.Get(), i))
			if d.compare.Get() {
				return s.Of(barStyle, s.Left(13), s.Width(8), s.Height(h))
			}
			return s.Of(barStyle, s.Left(4), s.Width(17), s.Height(h))
		}))
	})
}

// filterCard is the filter card: a check box per status, the compare
// switch, and Reset and Apply.
func filterCard(d *dashboard) {
	ui.Column().Style(filtersStyle).Children(func() {
		ui.Text(filtersTitle).Style(cardTitle)
		gapBox(checkTop - 216 - cardPadding - 24)
		for k, st := range statusAll {
			ui.Checkbox(d.shown[k], st.label()).Style(checkStyle)
		}
		gapBox(compareY - checkTop - 4*checkStride)
		ui.Row().Style(compareRow).Children(func() {
			ui.Text(compareLabel).Style(s.LineHeight(20.0/fontSize), s.NoWrap(true))
			ui.Switch(d.compare, "").Label(compareLabel).Style(switchBox)
		})
		ui.Spacer()
		ui.Row().Style(actionsRow).Children(func() {
			ui.Button(resetLabel).Style(secondaryBt).OnClick(d.reset)
			ui.PrimaryButton(applyLabel).Style(applyStyle)
		})
	})
}
