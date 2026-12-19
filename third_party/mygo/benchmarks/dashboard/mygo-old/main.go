// Command mygo-old-dashboard is gui-bench's dashboard benchmark in MyGo
// before 1.0: the immediate-mode native UI of package ui at commit
// 6c848a1d2817 of main, where one view function builds the whole window
// anew for every frame from the app's state.
//
// It is ported from gui-bench's apps/shared/dashboard.rs and its zgui app
// (https://github.com/zortax/gui-bench, Apache-2.0). The geometry, colors,
// texts and data are spec.go's, shared with MyGo 1.0's app (../mygo).
//
//	mygo-old-dashboard --scenario app|list --rows N
//
// It follows gui-bench's rule (IDIOMS.md): the toolkit's own scroll
// container, text input, check boxes, switches, buttons, menu, virtual
// list and animation; one view function, as the toolkit's docs teach; its
// defaults for rendering and scrolling; and no caching of its own. The
// toolkit documents an opt-in cache for still subtrees (Element.Cache), and
// reading Hovered in a Draw callback so that a hover repaints without
// building the view (docs/ui/performance.md): the app uses neither, and
// styles hover as docs/ui/styling.md teaches, from Hovered as the view
// builds.
//
// Parts built by hand / deviations from the spec:
//
//   - Segmented control: ui.Segmented has one look (a bordered track,
//     segments as wide as their labels, every label in Text), so the chart's
//     control is ui.SegmentedBase, the toolkit's segmented control without a
//     look, which its docs give for segments of one's own look, styled as the
//     spec's.
//   - Check boxes: ui.Checkbox sizes its box from the theme's Spacing (4
//     units: 16 DIPs). The filter's check boxes build in ui.Themed with
//     Spacing 4.5, so the box is the spec's 18 DIPs; the rest of the window
//     keeps Spacing 4, which gives the switches the spec's 18 DIP knob 2 DIPs
//     inside.
//   - Switches: ui.Switch is 36x20 with an off track of the theme's Border
//     mixed with its Text. They are sized 40x22, and their track is recolored
//     from SWITCH_OFF to PRIMARY along the knob's own 140 ms animation.
//   - Export menu: Element.PopoverMenuButton on a primary button, the menu
//     the toolkit draws in the window, its panel and items restyled through
//     PopoverMenuButtonOptions (Panel, Item) to the spec's.
//   - Spinner: a box turned by Element.Loop and Rotate, as the toolkit's
//     docs turn a spinner; ui.Spinner draws spokes, not the spec's square.
//   - Live timer: the tick is the time live has been on, in 100 ms steps,
//     with Context.After asking for the frame of the next tick, as the
//     docs time a clock's next second; the spinner's Loop draws every frame
//     meanwhile anyway.
//   - List order: the list scenario keeps listOrder's indices in the app's
//     state, sorted again when the sorting toggles, as a million rows
//     cannot be sorted for every frame. The app scenario filters and sorts
//     its orders as its view builds, every frame.
//   - Nav items and the AMOUNT title are ui.ButtonBase, the toolkit's button
//     without a look.
package main

import (
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// dashboard is the app's state, which the view reads for every frame.
type dashboard struct {
	sc       scenario
	orders   []order
	messages []message

	theme      ui.Theme // the window's
	checkTheme ui.Theme // the filter's check boxes'

	active  int // the nav item
	search  string
	shown   [4]bool // for statusAll
	compare bool
	segment int
	sorted  bool

	live      bool
	liveSince time.Time

	list    ui.ListState
	listIdx []int32
}

func newDashboard(sc scenario) *dashboard {
	d := &dashboard{sc: sc, shown: [4]bool{true, true, true, true}}
	if sc.list {
		d.listIdx = listOrder(sc.rows, false)
	} else {
		d.orders = ordersOf(sc.rows)
		d.messages = messagesOf(sc.rows)
	}
	// The theme in the spec's colors, as gpui-kit's apply_theme and zgui's
	// TOKENS set theirs: light whatever the system's appearance, and the
	// accent kept in a window the user is not in.
	t := *ui.LightTheme().WithAccent(rgb(colPrimary))
	t.InactiveAccent = t.Accent
	t.Background = rgb(colCardBG)
	t.Surface = rgb(colSecondaryBG)
	t.SurfaceHover = rgb(colInputBG)
	t.SurfacePressed = rgb(colRule)
	t.Border = rgb(colInputBorder)
	t.Text = rgb(colText)
	t.TextMuted = rgb(colMuted)
	t.FontSize = fontSize
	t.Radius = 8
	d.theme = t
	d.checkTheme = t
	d.checkTheme.Spacing = float32(checkSize) / 4
	return d
}

// reset brings back every filter, the segment, the search and the sorting.
func (d *dashboard) reset() {
	d.shown = [4]bool{true, true, true, true}
	d.compare = false
	d.segment = 0
	d.search = ""
	d.sorted = false
}

func rgb(v uint32) ui.Color { return ui.RGB(uint8(v>>16), uint8(v>>8), uint8(v)) }

func rgba(v uint32, a float32) ui.Color { return ui.RGBA(uint8(v>>16), uint8(v>>8), uint8(v), a) }

func shadow(e ui.Element, s shadowSpec) ui.Element {
	return e.Shadow(s.x, s.y, s.blur, 0, rgba(s.color, s.alpha))
}

// card gives e the look of every card.
func card(e ui.Element) ui.Element {
	return shadow(e.Background(rgb(colCardBG)).Radius(cardRadius), shadowCard).Shrink(0)
}

func (d *dashboard) view(c *ui.Context) {
	c.SetTheme(&d.theme)
	if d.sc.list {
		d.listView(c)
		return
	}
	ui.Row(c).Fill().AlignItems(ui.Stretch).Background(rgb(colPageBG)).Children(func() {
		d.sidebar(c)
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			d.topbar(c)
			ui.Scroll(c).Grow(1).MinHeight(0).Padding(contentPadding).Children(func() {
				switch pageOf(d.active) {
				case pageOverview:
					d.overview(c)
				case pageMessages:
					d.feed(c)
				default:
					ui.Column(c).AlignItems(ui.Center).Children(func() {
						ui.Text(c, emptyLabel).TextColor(rgb(colMuted)).MarginTop(emptyTop - contentPadding)
					})
				}
			})
		})
	})
}

// sidebar: the brand, the nav items and the user at the bottom.
func (d *dashboard) sidebar(c *ui.Context) {
	ui.Column(c).Width(sidebarWidth).Shrink(0).Background(rgb(colSidebarBG)).Children(func() {
		ui.Row(c).Height(topbarHeight).Shrink(0).PaddingLeft(20).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(logoSize, logoSize).Radius(logoRadius).Background(rgb(colLogo)).Shrink(0)
			ui.Text(c, appName).FontSize(titleFont).FontWeight(600).TextColor(rgb(colCardBG)).SingleLine()
		})
		ui.Column(c).Shrink(0).MarginTop(navTop-topbarHeight).Padding(0, navX).Gap(navStride - navHeight).Children(func() {
			for i, name := range navItems {
				item := ui.ButtonBase(c.Key(i)).Label(name).Justify(ui.Start).Height(navHeight).
					Padding(0, 12, 0, 16).Gap(12).Radius(navRadius).TextColor(rgb(colSidebarText))
				if item.Clicked() {
					d.active = i
				}
				on := i == d.active
				// No transition: the hover color shows on the frame the
				// pointer arrives.
				switch {
				case on:
					item.Background(rgb(colNavActive))
				case item.Hovered():
					item.Background(rgb(colNavHover))
				}
				item.Children(func() {
					icon := uint32(colNavIcon)
					if on {
						icon = colNavIconOn
					}
					ui.Box(c).Size(navIcon, navIcon).Radius(4).Background(rgb(icon)).Shrink(0)
					ui.Text(c, name).SingleLine()
					if i == badgeItem {
						ui.Row(c).MarginLeft(ui.Auto).Height(20).Padding(0, 7).Radius(10).Shrink(0).
							AlignItems(ui.Center).Background(rgb(colBadgeBG)).Children(func() {
							ui.Text(c, strconv.Itoa(badgeCount)).FontSize(12).FontWeight(600).TextColor(rgb(colCardBG)).SingleLine()
						})
					}
				})
			}
		})
		// The rule at y 720 and the avatar at y 740, held at the bottom.
		ui.Row(c).Shrink(0).MarginTop(ui.Auto).Height(windowH-userRuleY).Padding(19, 20, 0, 20).Gap(12).
			AlignItems(ui.Start).BorderWidth(1, 0, 0, 0).BorderColor(rgb(colSidebarRule)).Children(func() {
			initials(c, userInitials, userAvatar, 13, colUser)
			ui.Column(c).Height(userAvatar).Justify(ui.Center).Children(func() {
				ui.Text(c, userName).TextColor(rgb(colCardBG)).FixedLineHeight(18).SingleLine()
				ui.Text(c, userRole).FontSize(12).TextColor(rgb(colSidebarMuted)).FixedLineHeight(14).SingleLine()
			})
		})
	})
}

// initials builds a circle of size in color holding text in white.
func initials(c *ui.Context, text string, size, font float32, color uint32) {
	ui.Row(c).Size(size, size).Radius(size / 2).Shrink(0).Center().Background(rgb(color)).Children(func() {
		ui.Text(c, text).FontSize(font).FontWeight(600).TextColor(rgb(colCardBG)).SingleLine()
	})
}

// topbar: the title, the search, the live switch with its spinner, the
// export menu and the avatar.
func (d *dashboard) topbar(c *ui.Context) {
	// The 1 DIP top padding balances the bottom border, so the controls
	// center on y 32.
	ui.Row(c).Height(topbarHeight).Shrink(0).Padding(1, topbarTitleX-sidebarWidth, 0, topbarTitleX-sidebarWidth).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(rgb(colRule)).Background(rgb(colTopbarBG)).Children(func() {
		ui.Text(c, navItems[d.active]).Grow(1).MinWidth(0).FontSize(titleFont + 4).FontWeight(600).SingleLine()
		ui.TextInput(c.Key("search"), &d.search).Placeholder(searchPlaceholder).Label(searchPlaceholder).
			Size(searchWidth, controlH).Shrink(0).Background(rgb(colInputBG))
		if switchOf(ui.Switch(c.Key("live"), &d.live).Label(liveLabel).MarginLeft(liveX-searchX-searchWidth), d.live).Changed() && d.live {
			d.liveSince = c.Now()
		}
		// The spinner turns once a second while live is on.
		if d.live {
			spin := ui.Box(c.Key("spinner")).Size(spinnerSize, spinnerSize).Shrink(0).MarginLeft(spinnerX - liveX - switchW).
				Radius(spinnerRadius).Background(rgb(colPrimary))
			spin.Rotate(spin.Loop("spin", spinnerPeriodMs*time.Millisecond, ui.Linear) * 360)
		} else {
			ui.Box(c.Key("no spinner")).Size(spinnerSize, spinnerSize).Shrink(0).MarginLeft(spinnerX - liveX - switchW)
		}
		export := ui.PrimaryButton(c.Key("export"), exportLabel).Size(exportWidth, controlH).
			MarginLeft(exportX - spinnerX - spinnerSize).FontWeight(600)
		shadow(export, shadowSmall)
		export.PopoverMenuButton(func(m *ui.Menu) {
			for _, label := range menuItems {
				m.Item(label)
			}
		}, ui.PopoverMenuButtonOptions{Panel: menuPanel, Item: menuItem})
		ui.Row(c).MarginLeft(topAvatarX - exportX - exportWidth).Children(func() {
			initials(c, userInitials, controlH, 13, colUser)
		})
	})
}

// switchOf gives a switch the spec's size, and its track SWITCH_OFF that
// turns PRIMARY as the knob slides over, on its own animation.
func switchOf(sw ui.Element, on bool) ui.Element {
	sw.Size(switchW, switchH).Radius(switchH / 2).Shrink(0)
	at := float32(0)
	if on {
		at = 1
	}
	pos := sw.Animate("track", at, 140*time.Millisecond)
	return sw.Background(rgb(colSwitchOff).Mix(rgb(colPrimary), pos))
}

// menuPanel is the export menu's panel: x 1100..1260 from y 54.
func menuPanel(p ui.Element) {
	p.MinWidth(0).Width(menuWidth).Padding(menuPadding).Radius(8).Background(rgb(colCardBG)).
		Border(1, rgb(colRule)).NoShadow()
	shadow(p, shadowCard)
}

// menuItem is an item of the export menu: MENU_HOVER under the pointer.
func menuItem(it ui.Element) {
	it.Height(menuItemHeight).Padding(0, 12).Radius(6).TextColor(rgb(colText)).Background(ui.Transparent)
	if it.Highlighted() {
		it.Background(rgb(colMenuHover))
	}
}

// overview: the metric cards, the chart and the filters, and the orders.
func (d *dashboard) overview(c *ui.Context) {
	var tick uint64
	if d.live {
		interval := liveIntervalMs * time.Millisecond
		on := c.Now().Sub(d.liveSince)
		tick = uint64(on / interval)
		c.After(time.Duration(tick+1)*interval - on)
	}
	ui.Column(c).Gap(gap).Children(func() {
		ui.Row(c).Shrink(0).Gap(gap).Children(func() {
			for k := range kpis {
				d.metric(c, k, tick)
			}
		})
		ui.Row(c).Shrink(0).Height(row2Height).Gap(gap).AlignItems(ui.Stretch).Children(func() {
			d.chart(c)
			d.filters(c)
		})
		d.ordersCard(c)
	})
}

// metric is metric card k at live tick tick.
func (d *dashboard) metric(c *ui.Context, k int, tick uint64) {
	m := kpis[k]
	card(ui.Column(c)).Grow(1).Basis(0).MinWidth(0).Height(kpiHeight).Padding(18, cardPadding, 0, cardPadding).Children(func() {
		ui.Text(c, m.label).FontSize(13).FixedLineHeight(16).TextColor(rgb(colMuted)).SingleLine()
		ui.Text(c, kpiValue(k, tick)).MarginTop(6).FontSize(24).FixedLineHeight(32).FontWeight(700).SingleLine()
		bg, fg := uint32(colUpBG), uint32(colUpText)
		if !m.up {
			bg, fg = colDownBG, colDownText
		}
		ui.Row(c).AlignSelf(ui.Start).MarginTop(6).Height(22).Padding(0, 8).Radius(11).AlignItems(ui.Center).
			Background(rgb(bg)).Children(func() {
			ui.Text(c, m.delta).FontSize(12).FontWeight(600).TextColor(rgb(fg)).SingleLine()
		})
		// The sparkline: bottoms on card y 92, the right end 20 DIPs inside.
		ui.Row(c).Absolute().Right(cardPadding).Bottom(kpiHeight - 92).Gap(sparkStep - sparkBarWidth).AlignItems(ui.End).Children(func() {
			for _, h := range m.spark {
				ui.Box(c).Size(sparkBarWidth, h).Radius(2).Background(rgb(colSpark)).Shrink(0)
			}
		})
	})
}

// chart: the title, the segmented control and the bars.
func (d *dashboard) chart(c *ui.Context) {
	card(ui.Column(c)).Grow(1).Basis(0).MinWidth(0).Padding(16, cardPadding, cardPadding, cardPadding).Children(func() {
		ui.Row(c).Shrink(0).Height(32).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, chartTitle).FontSize(titleFont).FixedLineHeight(24).FontWeight(600).SingleLine()
			seg := ui.SegmentedBase(c.Key("segments"), &d.segment, len(segments))
			seg.Track.Padding(2).Radius(8).Background(rgb(colSegmentTrack)).Label("Period").Children(func() {
				for i, name := range segments {
					s := seg.Segment(i).Size(segmentWidth, segmentHeight).Radius(6).Label(name)
					color := uint32(colMuted)
					if i == d.segment {
						color = colText
						shadow(s.Background(rgb(colCardBG)), shadowSmall)
					}
					s.Children(func() {
						ui.Text(c, name).FontSize(13).FontWeight(600).TextColor(rgb(color)).SingleLine()
					})
				}
			})
		})
		ui.Box(c).Shrink(0).MarginTop(24).Height(plotBottom - plotTop).Clip().Children(func() {
			for _, y := range gridLines {
				ui.Box(c).Absolute().Left(0).Right(0).Top(y - plotTop).Height(1).Background(rgb(colGrid))
			}
			ui.Row(c).FillHeight().AlignItems(ui.Stretch).Children(func() {
				for i := range chartBars {
					ui.Box(c).Width(chartSlot).Shrink(0).Children(func() {
						if d.compare {
							ui.Box(c).Absolute().Left(3).Bottom(0).Size(8, previousHeight(d.segment, i)).
								Radius(4, 4, 0, 0).Background(rgb(colBarPrevious))
							ui.Box(c).Absolute().Left(13).Bottom(0).Size(8, barHeight(d.segment, i)).
								Radius(4, 4, 0, 0).Background(rgb(colBar))
						} else {
							ui.Box(c).Absolute().Left(4).Bottom(0).Size(17, barHeight(d.segment, i)).
								Radius(4, 4, 0, 0).Background(rgb(colBar))
						}
					})
				}
			})
		})
	})
}

// filters: a check box per status, the compare switch, Reset and Apply.
func (d *dashboard) filters(c *ui.Context) {
	card(ui.Column(c)).Width(filtersWidth).Padding(cardPadding).Children(func() {
		ui.Text(c, filtersTitle).FontSize(titleFont).FixedLineHeight(24).FontWeight(600).SingleLine()
		ui.Themed(c, &d.checkTheme).Background(ui.Transparent).Shrink(0).MarginTop(12).Children(func() {
			for _, s := range statusAll {
				ui.Checkbox(c.Key(s), &d.shown[s.filterRow()], s.label()).Height(checkStride).Gap(10).AlignItems(ui.Center)
			}
		})
		ui.Row(c).Shrink(0).MarginTop(12).Height(28).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, compareLabel).FixedLineHeight(20).SingleLine()
			switchOf(ui.Switch(c.Key("compare"), &d.compare).Label(compareLabel), d.compare)
		})
		ui.Row(c).MarginTop(ui.Auto).Gap(applyX - resetX - buttonWidth).Justify(ui.End).Children(func() {
			ui.Button(c.Key("reset"), resetLabel).Size(buttonWidth, controlH).FontWeight(600).OnClick(d.reset)
			shadow(ui.PrimaryButton(c.Key("apply"), applyLabel).Size(buttonWidth, controlH).FontWeight(600), shadowSmall)
		})
	})
}

// columnWidths are the widths of the columns but the amount's, which
// takes the rest.
var columnWidths = [4]float32{colCustomer - colOrder, colStatus - colCustomer, colProgress - colStatus, progressWidth}

// ordersHead builds the column titles in row, and reports a click on the
// amount title, which is PRIMARY while sorted.
func ordersHead(c *ui.Context, row ui.Element, sorted bool) (clicked bool) {
	row.Height(tableHeaderHeight).Shrink(0).Padding(0, colOrder).AlignItems(ui.Stretch).
		BorderWidth(0, 0, 1, 0).BorderColor(rgb(colRule)).Background(rgb(colTableHeaderBG)).
		FontSize(12).FontWeight(600).TextColor(rgb(colMuted)).Children(func() {
		for k, w := range columnWidths {
			ui.Row(c).Width(w).Shrink(0).AlignItems(ui.Center).Children(func() {
				ui.Text(c, columns[k]).SingleLine()
			})
		}
		ui.Row(c).Grow(1).MinWidth(0).Justify(ui.End).AlignItems(ui.Stretch).Children(func() {
			title := ui.ButtonBase(c.Key("sort")).Width(sortWidth).Justify(ui.End)
			clicked = title.Clicked()
			// The click flips the sorting after this pass.
			if sorted != clicked {
				title.TextColor(rgb(colPrimary))
			}
			title.Children(func() { ui.Text(c, columns[sortColumn]).SingleLine() })
		})
	})
	return clicked
}

// orderRow builds order o in row: ROW_HOVER under the pointer, at once.
func orderRow(c *ui.Context, row ui.Element, o order) {
	row.Height(orderRowHeight).Shrink(0).Padding(0, colOrder).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(rgb(colRowRule)).Background(rgb(colCardBG))
	if row.Hovered() {
		row.Background(rgb(colRowHover))
	}
	row.Children(func() {
		ui.Row(c).Width(columnWidths[0]).Shrink(0).Children(func() {
			ui.Text(c, o.numberText()).TextColor(rgb(colMuted)).SingleLine()
		})
		ui.Row(c).Width(columnWidths[1]).Shrink(0).Gap(12).AlignItems(ui.Center).Children(func() {
			initials(c, o.initials, avatar, 11, o.avatar)
			ui.Text(c, o.customer).SingleLine()
		})
		ui.Row(c).Width(columnWidths[2]).Shrink(0).Children(func() {
			bg, fg := o.status.colors()
			ui.Row(c).Height(22).Padding(0, 10).Radius(11).AlignItems(ui.Center).Background(rgb(bg)).Children(func() {
				ui.Text(c, o.status.label()).FontSize(12).FontWeight(600).TextColor(rgb(fg)).SingleLine()
			})
		})
		ui.Row(c).Width(columnWidths[3]).Shrink(0).Children(func() {
			ui.Box(c).Size(progressWidth, progressHeight).Radius(progressHeight / 2).Background(rgb(colTrack)).Children(func() {
				ui.Box(c).WidthPercent(float32(o.progress)).FillHeight().Radius(progressHeight / 2).Background(rgb(colPrimary))
			})
		})
		ui.Row(c).Grow(1).MinWidth(0).Justify(ui.End).Children(func() {
			ui.Text(c, o.amount()).FontWeight(600).SingleLine()
		})
	})
}

// ordersCard: the header and a row for every order that passes the
// filters, all of them built.
func (d *dashboard) ordersCard(c *ui.Context) {
	rows := make([]order, 0, len(d.orders))
	for _, o := range d.orders {
		if visible(o, d.shown, d.search) {
			rows = append(rows, o)
		}
	}
	card(ui.Column(c)).Clip().Children(func() {
		if ordersHead(c, ui.Row(c.Key("head")), d.sorted) {
			d.sorted = !d.sorted
		}
		for _, o := range arranged(rows, d.sorted) {
			orderRow(c, ui.Row(c.Key(o.number)), o)
		}
	})
}

// feed: the messages page, a card per message.
func (d *dashboard) feed(c *ui.Context) {
	ui.Column(c).Gap(messageGap).Children(func() {
		for _, m := range d.messages {
			card(ui.Row(c)).Padding(messagePadY, messagePadX).Gap(messageTextX - messagePadX - messageAvatar).AlignItems(ui.Start).Children(func() {
				initials(c, m.initials, messageAvatar, 13, m.avatar)
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Baseline).Children(func() {
						ui.Text(c, m.author).FontWeight(600).FixedLineHeight(messageLine).SingleLine()
						ui.Text(c, m.time).FontSize(13).FixedLineHeight(messageLine).TextColor(rgb(colMuted)).SingleLine()
					})
					ui.Text(c, m.body).FixedLineHeight(messageLine)
				})
			})
		}
	})
}

// listView: the list scenario, the orders' header over the toolkit's
// virtual list of the orders.
func (d *dashboard) listView(c *ui.Context) {
	ui.Column(c).Fill().Background(rgb(colCardBG)).Children(func() {
		if ordersHead(c, ui.Row(c.Key("head")), d.sorted) {
			d.sorted = !d.sorted
			d.listIdx = listOrder(d.sc.rows, d.sorted)
		}
		ui.List(c, &d.list, len(d.listIdx), func(r int) {
			orderRow(c, ui.Row(c), orderAt(int(d.listIdx[r])))
		}).Grow(1).MinHeight(0)
	})
}

func main() {
	sc := scenarioFromArgs("mygo-old-dashboard")
	d := newDashboard(sc)
	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:          sc.title(),
			Width:          windowW,
			Height:         windowH,
			UseContentSize: true,
			Content:        ui.View(d.view),
		})
		// Called once the first frame is drawn.
		w.OnReadyToShow(func() { fmt.Println("ready") })
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
