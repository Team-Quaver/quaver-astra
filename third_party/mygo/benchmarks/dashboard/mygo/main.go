// Command mygo-dashboard is MyGo's app of gui-bench's dashboard comparison,
// ported from gui-bench's apps/shared/dashboard.rs and its zgui app
// (https://github.com/zortax/gui-bench, Apache-2.0). It draws the spec of
// spec.go (dashboard.rs) as MyGo 1.0 apps are written: the views run once,
// every value is a signal, the parts are components (plain functions), the
// pages switch with ui.Show, the orders are a keyed ui.For, the active nav
// item is a ui.NewSelector, and the list scenario is ui.List. Rendering,
// scrolling and the scroll bars are the framework's defaults; nothing is
// cached or virtualized by the app.
//
//	mygo-dashboard --scenario app|list --rows N
//
// Parts built by hand, and deviations from the spec:
//
//   - Spinner (flag "spinner"): ui.Spinner draws spokes, so the turning
//     square is a Box whose Pose turns with ui.Loop(time.Second,
//     ui.Linear), made by a ui.Show while live is on, as docs/ui/motion.md
//     shows a spinner.
//   - Export menu: ui.MenuBase (MyGo's headless menu button, drawn in the
//     window) styled to the spec. PopoverMenuButton draws the theme's own
//     menu (its item heights, padding and motion), which takes no style.
//     The trigger is MenuBase's button styled as the primary button. It
//     opens as the pointer goes down on it, as MyGo's menu buttons do, and
//     a second press on it closes it, as does choosing an item. Items
//     highlight under the pointer (Hover) and with the keyboard (Focused).
//   - Segmented control: ui.SegmentedBase styled to the spec, which has
//     none of ui.Segmented's own border and 2 DIP gap.
//   - Switches: the built-in ui.Switch, whose track is 36x20 with a 16 DIP
//     knob (no style reaches the track), centered in the spec's 40x22 box,
//     which takes the clicks. The off track is the theme's Border
//     (0xd1d5db, SWITCH_OFF) mixed 15% toward its Text, 0xb4b9c0, the on
//     track the accent (PRIMARY), the knob sliding between in 140 ms.
//   - Check boxes: the built-in ui.Checkbox, whose box is 16 DIPs, not 18,
//     centered where the spec's box is (x 941..957), its label at x 968.
//   - Nav items and the AMOUNT title: ui.ButtonBase (MyGo's headless button)
//     styled as the spec says; MyGo's ui.Sidebar is a source list with the
//     look of Finder's.
//   - Rules: MyGo 1.0 has no per-side borders, so the top bar's bottom
//     rule, the sidebar's rule above the user, and the bottom rules of the
//     header and of every order row are 1 DIP boxes (absolute at the bottom
//     of their row, or in the column). No margins either: the spacing is
//     padding, gaps and fixed-width boxes.
//   - Message cards: MyGo 1.0 has no baseline alignment; the author and
//     the time sit on lines of the same 20 DIP height.
//   - Live timer: MyGo has no repeating timer; each tick schedules the next
//     with the window's clock (Context.After), from an Effect on the live
//     switch's signal, whose cleanup cancels it.
//   - Theme: the window's theme is locked to a light theme in the spec's
//     colors (accent PRIMARY, hover 0x4338ca as gpui-kit's, text, muted,
//     borders 0xd1d5db, 14 DIP text, radius 8), with no InactiveAccent, so
//     checked controls keep PRIMARY when the window is not the key window.
//   - Buttons: weight 500 (zgui-ui's buttons; gpui-kit's are 600), radius 8.
package main

import (
	"fmt"
	"log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func main() {
	sc := scenarioFromArgs("mygo-dashboard")
	view := appView(sc.rows)
	if sc.list {
		view = listView(sc.rows)
	}
	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:          sc.title(),
			Width:          windowW,
			Height:         windowH,
			UseContentSize: true,
			Content:        ui.View(view),
		})
		// Called once the first frame is drawn.
		w.OnReadyToShow(func() { fmt.Println("ready") })
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// col is a spec color.
func col(v uint32) s.Color { return s.RGB(uint8(v>>16), uint8(v>>8), uint8(v)) }

// shadowOf is a spec shadow.
func shadowOf(sh shadowSpec) s.BoxShadow {
	c := sh.color
	return s.BoxShadow{X: sh.x, Y: sh.y, Blur: sh.blur, Color: s.RGBA(uint8(c>>16), uint8(c>>8), uint8(c), sh.alpha)}
}

// primaryHover is the primary color under the pointer and pressed, one step
// darker than PRIMARY (gpui-kit's PRIMARY_HOVER).
const primaryHover = 0x4338ca

// theme is the light theme in the spec's colors, which the built-in
// controls draw in, as gpui-kit's apply_theme and zgui's TOKENS set theirs.
func theme() *ui.Theme {
	t := ui.LightTheme().WithAccent(col(colPrimary))
	t.Background = col(colCardBG)
	t.Surface = col(colSecondaryBG)
	t.SurfaceHover = col(colInputBG)
	t.SurfacePressed = col(colRule)
	t.Border = col(colInputBorder)
	t.Text = col(colText)
	t.TextMuted = col(colMuted)
	t.AccentHover = col(primaryHover)
	t.AccentPressed = col(primaryHover)
	t.AccentText = col(colPrimaryText)
	t.InactiveAccent = s.Color{}
	t.Radius = 8
	t.FontSize = fontSize
	return t
}

// dashboard is the state of the app scenario: a signal per value, made once
// by the view and passed to the components that show and change it.
type dashboard struct {
	rows int
	// active is the active nav item, which picks the page.
	active *ui.Signal[int]
	// search is the text of the search input.
	search *ui.Signal[string]
	// shown says whether the orders of statusAll[k] show.
	shown [4]*ui.Signal[bool]
	// compare shows the previous period in the chart; segment is the
	// chart's series.
	compare *ui.Signal[bool]
	segment *ui.Signal[int]
	// sorted sorts the orders by amount.
	sorted *ui.Signal[bool]
	// live is the live switch, tick the live tick the metric cards show.
	live *ui.Signal[bool]
	tick *ui.Signal[uint64]
	// menu is whether the export menu shows.
	menu *ui.Signal[bool]
}

func newDashboard(rows int) *dashboard {
	d := &dashboard{
		rows:    rows,
		active:  ui.NewSignal(0),
		search:  ui.NewSignal(""),
		compare: ui.NewSignal(false),
		segment: ui.NewSignal(0),
		sorted:  ui.NewSignal(false),
		live:    ui.NewSignal(false),
		tick:    ui.NewSignal[uint64](0),
		menu:    ui.NewSignal(false),
	}
	for k := range d.shown {
		d.shown[k] = ui.NewSignal(true)
	}
	return d
}

// reset puts every filter, the segment, the search and the sort back.
func (d *dashboard) reset() {
	for _, sh := range d.shown {
		sh.Set(true)
	}
	d.compare.Set(false)
	d.segment.Set(0)
	d.search.Set("")
	d.sorted.Set(false)
}

var (
	rootStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Stretch), s.Width(s.Fill), s.Height(s.Fill),
		s.Background(col(colPageBG)), s.FontSize(fontSize), s.TextColor(col(colText)),
	)
	mainStyle    = s.Of(s.Grow(1), s.MinWidth(0))
	contentStyle = s.Of(s.Grow(1), s.MinHeight(0))
	pageStyle    = s.Of(s.Padding(contentPadding), s.Gap(gap))
	emptyStyle   = s.Of(s.Padding(emptyTop, contentPadding, contentPadding, contentPadding), s.Align(s.Center))
	mutedText    = s.TextColor(col(colMuted))
)

// appView is the app scenario with rows orders and as many messages: the
// sidebar, the top bar, and the page of the active nav item in one scroll
// view.
func appView(rows int) func() {
	return func() {
		ui.Current().SetTheme(theme())
		d := newDashboard(rows)
		pg := ui.NewMemo(func() page { return pageOf(d.active.Get()) })
		ui.Row().Style(rootStyle).Children(func() {
			sidebar(d)
			ui.Column().Style(mainStyle).Children(func() {
				topbar(d)
				ui.ScrollView().Style(contentStyle).Children(func() {
					ui.Show(func() bool { return pg.Get() == pageOverview }, func() {
						overview(d)
					}, func() {
						ui.Show(func() bool { return pg.Get() == pageMessages }, func() {
							messagesPage(d.rows)
						}, emptyPage)
					})
				})
			})
		})
	}
}

// emptyPage is the page of the nav items without content.
func emptyPage() {
	ui.Column().Style(emptyStyle).Children(func() {
		ui.Text(emptyLabel).Style(mutedText)
	})
}

var listStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(col(colCardBG)), s.FontSize(fontSize), s.TextColor(col(colText)))

// listView is the list scenario: the orders' header over the full width,
// and MyGo's virtual list of rows orders, which makes only the rows in
// view.
func listView(rows int) func() {
	return func() {
		ui.Current().SetTheme(theme())
		sorted := ui.NewSignal(false)
		ui.Column().Style(listStyle).Children(func() {
			ordersHeader(sorted)
			ui.List(func() []int32 { return listOrder(rows, sorted.Get()) },
				func(i int32) int32 { return i },
				func(i int32, _ ui.ListRow) { orderRow(orderAt(int(i)), listRowStyle) }).
				RowHeight(orderRowHeight).
				RowStyle(s.Padding(0)).
				Style(s.Padding(0)).
				Label("Orders")
		})
	}
}
