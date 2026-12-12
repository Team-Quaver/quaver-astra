package main

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The orders' styles.
var (
	ordersStyle = s.Of(cardStyle, s.Overflow(s.Clip))
	headerStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Height(tableHeaderHeight), s.Padding(0, colOrder), s.NoShrink(true),
		s.Background(col(colTableHeaderBG)), s.TextColor(col(colMuted)), s.FontSize(12), s.FontWeight(s.Semibold),
	)
	headerRule = s.Of(bottomRule, s.Background(col(colRule)))
	// The column cells, by the widths between the spec's column offsets;
	// the amount takes the rest and ends 24 DIPs inside the row.
	cellOrder    = s.Of(s.Width(colCustomer-colOrder), s.NoShrink(true), s.NoWrap(true))
	cellCustomer = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(colStatus-colCustomer), s.Gap(40-avatar), s.NoShrink(true))
	cellStatus   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(colProgress-colStatus), s.NoShrink(true))
	cellProgress = s.Of(s.Width(progressWidth), s.NoShrink(true))
	cellAmount   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Grow(1), s.MinWidth(0), s.Height(s.Fill))
	sortStyle    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Width(sortWidth), s.Height(s.Fill), s.NoShrink(true))
	sortedStyle  = s.Of(sortStyle, s.TextColor(col(colPrimary)))
	noWrap       = s.NoWrap(true)

	rowStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Height(orderRowHeight), s.Padding(0, colOrder), s.NoShrink(true),
		s.Background(col(colCardBG)), s.Hover(s.Background(col(colRowHover))),
	)
	// listRowStyle fills the list's row across.
	listRowStyle = s.Of(rowStyle, s.Grow(1))
	rowRule      = s.Of(bottomRule, s.Background(col(colRowRule)))
	numberStyle  = s.Of(cellOrder, s.TextColor(col(colMuted)))
	amountText   = s.Of(s.FontWeight(s.Semibold), s.NoWrap(true))
	trackStyle   = s.Of(s.Width(progressWidth), s.Height(progressHeight), s.Radius(progressHeight/2), s.Background(col(colTrack)))
	fillStyle    = s.Of(s.Height(progressHeight), s.Radius(progressHeight/2), s.Background(col(colPrimary)))

	avatarStyles = func() (st [len(avatarColors)]s.Attr) {
		for i, c := range avatarColors {
			st[i] = s.Of(
				s.Width(avatar), s.Height(avatar), s.Radius(avatar/2), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				s.Background(col(c)), s.TextColor(col(0xffffff)), s.FontSize(11), s.FontWeight(s.Semibold),
			)
		}
		return
	}()
	pillStyles = func() (st [4]s.Attr) {
		for _, k := range statusAll {
			bg, fg := k.colors()
			st[k] = s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Height(22), s.Padding(0, 10), s.Radius(11), s.NoShrink(true),
				s.Background(col(bg)), s.TextColor(col(fg)), s.FontSize(12), s.FontWeight(s.Semibold), s.NoWrap(true),
			)
		}
		return
	}()
)

// avatarIndex is the index of an avatar color, for its style.
func avatarIndex(c uint32) int { return slices.Index(avatarColors[:], c) }

// ordersCard is the orders card of the overview: the header and one real
// row per order that passes the filters, a keyed For, so a filter or a sort
// keeps and moves the rows rather than making them anew.
func ordersCard(d *dashboard) {
	orders := ordersOf(d.rows)
	shown := ui.NewMemoFunc(func() []order {
		var st [4]bool
		for k, sh := range d.shown {
			st[k] = sh.Get()
		}
		q := d.search.Get()
		out := make([]order, 0, len(orders))
		for _, o := range orders {
			if visible(o, st, q) {
				out = append(out, o)
			}
		}
		return arranged(out, d.sorted.Get())
	}, slices.Equal)
	ui.Column().Style(ordersStyle).Children(func() {
		ordersHeader(d.sorted)
		ui.For(shown, func(o order) int { return o.number }, func(o order) {
			orderRow(o, rowStyle)
		})
	})
}

// ordersHeader is the column titles; a click on AMOUNT flips sorted, and
// the title is PRIMARY while the orders are sorted.
func ordersHeader(sorted *ui.Signal[bool]) {
	ui.Row().Style(headerStyle).Children(func() {
		ui.Text(columns[0]).Style(cellOrder)
		ui.Text(columns[1]).Style(cellCustomer, noWrap)
		ui.Text(columns[2]).Style(cellStatus, noWrap)
		ui.Text(columns[3]).Style(cellProgress, noWrap)
		ui.Row().Style(cellAmount).Children(func() {
			ui.ButtonBase().Label(columns[sortColumn]).Style(s.Dynamic(func() s.Attr {
				if sorted.Get() {
					return sortedStyle
				}
				return sortStyle
			})).OnClick(func() { sorted.Set(!sorted.Peek()) }).Children(func() {
				ui.Text(columns[sortColumn]).Style(noWrap)
			})
		})
		ui.Box().Style(headerRule)
	})
}

// orderRow is one order: the number, the customer with the avatar, the
// status pill, the progress bar and the amount, over the row's bottom rule.
func orderRow(o order, st s.Attr) {
	ui.Row().Style(st).Children(func() {
		ui.Text(o.numberText()).Style(numberStyle)
		ui.Row().Style(cellCustomer).Children(func() {
			ui.Box().Style(avatarStyles[avatarIndex(o.avatar)]).Children(func() { ui.Text(o.initials) })
			ui.Text(o.customer).Style(noWrap)
		})
		ui.Row().Style(cellStatus).Children(func() {
			ui.Row().Style(pillStyles[o.status]).Children(func() { ui.Text(o.status.label()) })
		})
		ui.Box().Style(cellProgress).Children(func() {
			ui.Box().Style(trackStyle).Children(func() {
				ui.Box().Style(fillStyle, s.Width(progressWidth*float32(o.progress)/100))
			})
		})
		ui.Row().Style(cellAmount).Children(func() { ui.Text(o.amount()).Style(amountText) })
		ui.Box().Style(rowRule)
	})
}

// The message cards' styles.
var (
	feedStyle    = s.Of(s.Padding(contentPadding), s.Gap(messageGap))
	messageStyle = s.Of(cardStyle, s.Direction(s.Horizontal), s.Align(s.Start), s.Padding(messagePadY, messagePadX), s.Gap(messageTextX-messagePadX-messageAvatar))
	msgAvatars   = func() (st [len(avatarColors)]s.Attr) {
		for i, c := range avatarColors {
			st[i] = s.Of(
				s.Width(messageAvatar), s.Height(messageAvatar), s.Radius(messageAvatar/2), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				s.Background(col(c)), s.TextColor(col(0xffffff)), s.FontSize(13), s.FontWeight(s.Semibold),
			)
		}
		return
	}()
	msgText   = s.Of(s.Grow(1), s.MinWidth(0))
	msgHead   = s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(8))
	msgAuthor = s.Of(s.FontWeight(s.Semibold), s.LineHeight(messageLine/fontSize), s.NoWrap(true))
	msgTime   = s.Of(s.FontSize(13), s.LineHeight(messageLine/13.0), s.TextColor(col(colMuted)), s.NoWrap(true))
	msgBody   = s.LineHeight(messageLine / fontSize)
)

// messagesPage is the feed of rows message cards. The messages never
// change, so a plain loop makes them, once.
func messagesPage(rows int) {
	ui.Column().Style(feedStyle).Children(func() {
		for _, m := range messagesOf(rows) {
			messageCard(m)
		}
	})
}

// messageCard is one message: the avatar, the author and the time, and the
// body, which wraps at the card's padding.
func messageCard(m message) {
	ui.Row().Style(messageStyle).Children(func() {
		ui.Box().Style(msgAvatars[avatarIndex(m.avatar)]).Children(func() { ui.Text(m.initials) })
		ui.Column().Style(msgText).Children(func() {
			ui.Row().Style(msgHead).Children(func() {
				ui.Text(m.author).Style(msgAuthor)
				ui.Text(m.time).Style(msgTime)
			})
			ui.Text(m.body).Style(msgBody)
		})
	})
}
