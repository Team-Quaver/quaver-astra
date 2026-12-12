package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The sidebar's styles.
var (
	sidebarStyle = s.Of(s.Width(sidebarWidth), s.NoShrink(true), s.Background(col(colSidebarBG)))
	brandStyle   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(topbarHeight), s.Padding(0, 0, 0, 20), s.Gap(12), s.NoShrink(true))
	logoStyle    = s.Of(s.Width(logoSize), s.Height(logoSize), s.Radius(logoRadius), s.Background(col(colLogo)), s.NoShrink(true))
	brandName    = s.Of(s.FontSize(titleFont), s.FontWeight(s.Semibold), s.TextColor(col(colCardBG)), s.NoWrap(true))
	navStyle     = s.Of(s.Padding(navTop-topbarHeight, navX, 0, navX), s.Gap(navStride-navHeight), s.NoShrink(true))
	navItem      = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Gap(12), s.Height(navHeight), s.Padding(0, 12, 0, 16),
		s.Radius(navRadius), s.TextColor(col(colSidebarText)), s.NoWrap(true),
		s.Hover(s.Background(col(colNavHover))),
	)
	// The active item keeps its color under the pointer.
	navActive  = s.Of(navItem, s.Background(col(colNavActive)), s.Hover(s.Background(col(colNavActive))))
	navIconOff = s.Of(s.Width(navIcon), s.Height(navIcon), s.Radius(4), s.Background(col(colNavIcon)), s.NoShrink(true))
	navIconOn  = s.Of(navIconOff, s.Background(col(colNavIconOn)))
	badgeStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Height(20), s.Padding(0, 7), s.Radius(10),
		s.Background(col(colBadgeBG)), s.TextColor(col(colCardBG)), s.FontSize(12), s.FontWeight(s.Semibold), s.NoShrink(true),
	)
	sidebarRule = s.Of(s.Height(1), s.Background(col(colSidebarRule)), s.NoShrink(true))
	userStyle   = s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Height(windowH-userRuleY-1), s.Padding(19, 20, 0, 20), s.Gap(12), s.NoShrink(true))
	userAvatarS = s.Of(
		s.Width(userAvatar), s.Height(userAvatar), s.Radius(userAvatar/2), s.Align(s.Center), s.Justify(s.Center),
		s.Background(col(colUser)), s.TextColor(col(colPrimaryText)), s.FontSize(13), s.FontWeight(s.Semibold), s.NoShrink(true),
	)
	userText     = s.Of(s.Height(userAvatar), s.Justify(s.Center))
	userNameS    = s.Of(s.TextColor(col(colCardBG)), s.LineHeight(18.0/14), s.NoWrap(true))
	userRoleS    = s.Of(s.FontSize(12), s.TextColor(col(colSidebarMuted)), s.LineHeight(14.0/12), s.NoWrap(true))
	spacerStyle  = s.Grow(1)
	topbarAvatar = s.Of(userAvatarS, s.Width(controlH), s.Height(controlH), s.Radius(controlH/2))
)

// sidebar is the dark sidebar: the brand, the nav items, the user.
func sidebar(d *dashboard) {
	isActive := ui.NewSelector(d.active)
	ui.Column().Style(sidebarStyle).Children(func() {
		ui.Row().Style(brandStyle).Children(func() {
			ui.Box().Style(logoStyle)
			ui.Text(appName).Style(brandName)
		})
		ui.Column().Style(navStyle).Children(func() {
			for i, name := range navItems {
				navButton(d, isActive, i, name)
			}
		})
		ui.Box().Style(spacerStyle)
		ui.Box().Style(sidebarRule)
		ui.Row().Style(userStyle).Children(func() {
			ui.Box().Style(userAvatarS).Children(func() { ui.Text(userInitials) })
			ui.Column().Style(userText).Children(func() {
				ui.Text(userName).Style(userNameS)
				ui.Text(userRole).Style(userRoleS)
			})
		})
	})
}

// navButton is nav item i: its icon, its label and, on one item, the badge.
// A click makes it the active item.
func navButton(d *dashboard, isActive *ui.Selector[int], i int, name string) {
	ui.ButtonBase().Label(name).Style(s.Dynamic(func() s.Attr {
		if isActive.Is(i) {
			return navActive
		}
		return navItem
	})).OnClick(func() { d.active.Set(i) }).Children(func() {
		ui.Box().Style(s.Dynamic(func() s.Attr {
			if isActive.Is(i) {
				return navIconOn
			}
			return navIconOff
		}))
		ui.Text(name)
		if i == badgeItem {
			ui.Spacer()
			ui.Row().Style(badgeStyle).Children(func() { ui.Text("3") })
		}
	})
}

// The top bar's styles.
var (
	topbarStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Height(topbarHeight), s.NoShrink(true),
		s.Padding(1, topbarTitleX-sidebarWidth, 1, topbarTitleX-sidebarWidth),
		s.Background(col(colTopbarBG)),
	)
	bottomRule = s.Of(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(1))
	topRule    = s.Of(bottomRule, s.Background(col(colRule)))
	titleStyle = s.Of(s.Grow(1), s.MinWidth(0), s.FontSize(titleFont+4), s.FontWeight(s.Semibold), s.NoWrap(true))
	searchS    = s.Of(
		s.Width(searchWidth), s.Height(controlH), s.Padding(8, 12), s.Radius(8), s.NoShrink(true),
		s.Background(col(colInputBG)), s.BorderColor(col(colInputBorder)),
	)
	// switchBox is the spec's box of a switch, in which the built-in switch
	// is centered.
	switchBox    = s.Of(s.Width(switchW), s.Height(switchH), s.Justify(s.Center), s.NoShrink(true))
	spinnerSlot  = s.Of(s.Width(spinnerSize), s.Height(spinnerSize), s.NoShrink(true))
	spinnerStyle = s.Of(s.Width(spinnerSize), s.Height(spinnerSize), s.Radius(spinnerRadius), s.Background(col(colPrimary)))
	primaryBtn   = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Height(controlH), s.Padding(0), s.Radius(8),
		s.Background(col(colPrimary)), s.BorderColor(col(colPrimary)), s.TextColor(col(colPrimaryText)), s.FontWeight(s.Medium),
		s.Shadow(shadowOf(shadowSmall)), s.NoShrink(true),
		s.Hover(s.Background(col(primaryHover)), s.BorderColor(col(primaryHover))),
		s.Pressed(s.Background(col(primaryHover)), s.BorderColor(col(primaryHover))),
	)
	exportStyle = s.Of(primaryBtn, s.Width(exportWidth))
	menuPanel   = s.Of(
		s.Width(menuWidth), s.Padding(menuPadding), s.Radius(8), s.Background(col(colCardBG)),
		s.BorderWidth(1), s.BorderColor(col(colRule)), s.Shadow(shadowOf(shadowCard)),
	)
	menuItem = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Height(menuItemHeight), s.Padding(0, 12), s.Radius(6),
		s.TextColor(col(colText)), s.NoWrap(true),
		s.Hover(s.Background(col(colMenuHover))),
		s.Focused(s.Background(col(colMenuHover))),
	)
)

// space is a fixed gap of w DIPs in a row.
func space(w s.Length) { ui.Box().Style(s.Width(w), s.NoShrink(true)) }

// topbar is the white bar above the content: the page's title, the search
// input, the live switch with its spinner, the export menu, the avatar.
func topbar(d *dashboard) {
	liveTicker(d)
	ui.Row().Style(topbarStyle).Children(func() {
		ui.Text(func() string { return navItems[d.active.Get()] }).Style(titleStyle)
		ui.TextInput(d.search).Placeholder(searchPlaceholder).Style(searchS)
		space(liveX - searchX - searchWidth)
		ui.Switch(d.live, "").Label(liveLabel).Style(switchBox)
		space(spinnerX - liveX - switchW)
		ui.Box().Style(spinnerSlot).Children(func() {
			ui.Show(d.live, spinner)
		})
		space(exportX - spinnerX - spinnerSize)
		exportMenu(d)
		space(topAvatarX - exportX - exportWidth)
		ui.Box().Style(topbarAvatar).Children(func() { ui.Text(userInitials) })
		ui.Box().Style(topRule)
	})
}

// spinner is the square that turns once a second at a constant speed while
// it shows.
func spinner() {
	turn := ui.Loop(spinnerPeriodMs*time.Millisecond, ui.Linear)
	ui.Box().Style(s.Dynamic(func() s.Attr {
		return s.Of(spinnerStyle, s.Rotate(360*turn.Get()))
	}))
}

// liveTicker advances the live tick every 100 ms while the live switch is
// on, on the window's clock, and puts it back to 0 when it goes off. MyGo
// has no repeating timer: each tick schedules the next (Context.After) at
// the interval's next deadline, so the ticks keep their pace.
func liveTicker(d *dashboard) {
	c := ui.Current()
	const every = liveIntervalMs * time.Millisecond
	ui.Watch(d.live.Get, func(live, _ bool) {
		if !live {
			d.tick.Set(0)
			return
		}
		next := c.Now().Add(every)
		var cancel func()
		var step func()
		step = func() {
			d.tick.Update(func(t uint64) uint64 { return t + 1 })
			next = next.Add(every)
			cancel = c.After(next.Sub(c.Now()), step)
		}
		cancel = c.After(every, step)
		ui.OnCleanup(func() { cancel() })
	})
}

// exportMenu is the export button and the menu it opens under it, drawn in
// the window.
func exportMenu(d *dashboard) {
	m := ui.MenuBase(d.menu)
	m.Trigger.Label(exportLabel).Style(exportStyle).Children(func() { ui.Text(exportLabel) })
	m.Popup(func(panel ui.Element) {
		panel.Style(menuPanel)
		for _, label := range menuItems {
			m.Item().Label(label).Style(menuItem).Children(func() { ui.Text(label) })
		}
	})
}
