package ui

import (
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/internal/civil"
	"github.com/egoist/mygo/style"
)

// DateRange is a range of days, from the day of Start to the day of End,
// both included, as a RangeCalendar and a DateRangeInput choose it. The
// zero DateRange is no range.
//
//	orders := ui.NewSignal(ui.DateRange{Start: monday, End: sunday})
type DateRange struct {
	Start, End time.Time
}

// IsZero reports whether r is no range: both its ends zero.
func (r DateRange) IsZero() bool { return r.Start.IsZero() && r.End.IsZero() }

// Contains reports whether t falls on a day of r, each day read in its
// own time's location: an order placed on the range's last day is in it,
// whatever its time of day.
func (r DateRange) Contains(t time.Time) bool {
	lo, hi, ok := r.days()
	n := dayNumber(t)
	return ok && n >= lo && n <= hi
}

// days returns the day numbers of r's first and last days, in order, a
// zero end taking the other's day; ok is false for no range.
func (r DateRange) days() (lo, hi int64, ok bool) {
	switch {
	case r.IsZero():
		return 0, 0, false
	case r.Start.IsZero():
		lo = dayNumber(r.End)
		return lo, lo, true
	case r.End.IsZero():
		lo = dayNumber(r.Start)
		return lo, lo, true
	}
	lo, hi = dayNumber(r.Start), dayNumber(r.End)
	return min(lo, hi), max(lo, hi), true
}

// rangeLook is the look of range calendars, made as the first of them is.
type rangeLook struct {
	months, month, head, arrows, slot, cell, hover, mark style.Attr
}

var rangeLookOf lazy[rangeLook]

func rangeLooks() *rangeLook {
	return rangeLookOf.get(func() rangeLook {
		return rangeLook{
			months: style.Of(style.Direction(style.Horizontal), style.Gap(20)),
			month:  style.Gap(2),
			head:   style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.Justify(style.Center), style.MinHeight(24), style.Padding(0, 0, 4, 0)),
			arrows: style.Of(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Direction(style.Horizontal), style.Justify(style.SpaceBetween)),
			slot:   style.Of(style.Width(32), style.Height(28), style.NoShrink(true)),
			cell:   style.Of(style.Width(32), style.Height(28)),
			hover: style.Of(style.Width(32), style.Height(28), themedRadius(6),
				style.Hover(style.Background(style.Palette.SurfaceHover))),
			mark: style.Of(style.Width(32), style.Height(28), themedRadius(6), style.Align(style.Center), style.Justify(style.Center)),
		}
	})
}

// RangeCalendarElement is a RangeCalendar.
type RangeCalendarElement struct {
	Element
	rc *rangeCal
}

// rangeCal is the state of a RangeCalendar.
type rangeCal struct {
	months *Signal[int]
	choose func(r DateRange)
	// changed runs as the user changes the range, for the OnChange of
	// the element the calendar is part of.
	changed func()
}

// noDay is no day number: no range begun.
const noDay = -1 << 62

// RangeCalendar returns a calendar choosing a range of days, as Calendar
// does one day, in the window's language, its weeks starting on the first
// day of the user's regional formats: a click, Enter or Space on a day
// begins the range, the day under the pointer or the keys shows where it
// would end, and a second click, Enter or Space ends it, in either order.
// Escape drops a range begun. The arrows, Home and End move among the
// days, Page Up and Page Down or the buttons move by months, with Shift
// by years. Months shows more than one month side by side.
//
// The days chosen keep the times of day and the locations of the range
// before; a range chosen anew runs from midnight to midnight, local time.
//
//	stay := ui.NewSignal(ui.DateRange{})
//	ui.RangeCalendar(stay).Months(2).Label("Stay")
func RangeCalendar(r *Signal[DateRange]) *RangeCalendarElement {
	c := cur()
	rc := &rangeCal{months: NewSignal(1).OwnedWrite()} // Months sets it in the view
	el := rangeCalendarView(c, r, rc)
	rc.changed = func() { c.e.userChanged(el.id) }
	return &RangeCalendarElement{Element: el, rc: rc}
}

// Months shows n months side by side, one to three: two for a stay or a
// report over the end of a month. The buttons and Page Up and Page Down
// turn as many months at once as are shown.
func (rc *RangeCalendarElement) Months(n int) *RangeCalendarElement {
	rc.rc.months.Set(min(max(n, 1), maxMonths))
	return rc
}

// OnChoose runs fn with the range a second click, Enter or Space ended,
// after it set the range: a calendar in a popover closing as the user
// picks a range.
func (rc *RangeCalendarElement) OnChoose(fn func(r DateRange)) *RangeCalendarElement {
	rc.rc.choose = fn
	return rc
}

// Style sets the calendar's style, as Element.Style does.
func (rc *RangeCalendarElement) Style(attrs ...style.Attr) *RangeCalendarElement {
	rc.Element.Style(attrs...)
	return rc
}

// rangeCalendarView makes a calendar choosing the range r.
func rangeCalendarView(c *Context, r *Signal[DateRange], rc *rangeCal) Element {
	e := c.e
	at := r.Peek().Start
	if at.IsZero() {
		at = r.Peek().End
	}
	if at.IsZero() {
		at = c.Now()
	}
	v := newCalView(c, at, rc.months)
	f := v.f
	// anchor is the day a range begun begins on.
	anchor := NewSignal(int64(noDay))
	// own is the range the calendar set last, which leaves the cursor
	// where it is; a range the app sets brings the cursor to its first day.
	var own DateRange
	owned := false
	Watch(r.Get, func(next, _ DateRange) {
		if owned && next == own {
			owned = false
			return
		}
		owned = false
		anchor.Set(noDay)
		if lo, _, ok := next.days(); ok {
			v.cursor.Set(dayOf(lo))
		}
	})
	// span is the range shown: from the anchor to the cursor while a range
	// is begun, r otherwise.
	span := NewMemo(func() [2]int64 {
		if a := anchor.Get(); a != noDay {
			n := v.cursorDay.Get()
			return [2]int64{min(a, n), max(a, n)}
		}
		if lo, hi, ok := r.Get().days(); ok {
			return [2]int64{lo, hi}
		}
		return [2]int64{noDay, noDay}
	})
	pick := func(n int64) {
		a := anchor.Peek()
		if a == noDay {
			anchor.Set(n)
			return
		}
		old := r.Peek()
		next := DateRange{Start: rangeEnd(old.Start, min(a, n)), End: rangeEnd(old.End, max(a, n))}
		own, owned = next, true
		anchor.Set(noDay)
		r.Set(next)
		if next != old && rc.changed != nil {
			rc.changed()
		}
		_, locale := f.get()
		c.Announce(f.texts().SelectedRange(i18n.FormatDateRange(locale, dayOf(min(a, n)), dayOf(max(a, n)), i18n.DateOptions{Skeleton: "yMMMMd"})))
		if rc.choose != nil {
			rc.choose(next)
		}
	}
	page := func(delta int) {
		// The buttons turn a page of months, the cursor where it was on it.
		n := v.count()
		v.shown += int64(delta * n)
		v.cursor.Set(v.monthsAway(delta * n))
	}
	escape := func() bool {
		if anchor.Peek() == noDay {
			return false
		}
		anchor.Set(noDay)
		return true
	}
	label := NewMemo(func() string {
		n := v.count()
		if n == 1 {
			_, locale := f.get()
			m := v.first.Get()
			return f.formatted(fmtKey{locale, fmtMonthYear, m}, func() string {
				return i18n.FormatDate(locale, firstOf(m), i18n.DateOptions{Skeleton: "yMMMM"})
			})
		}
		_, locale := f.get()
		m := v.first.Get()
		return i18n.FormatDateRange(locale, firstOf(m), firstOf(m+int64(n-1)), i18n.DateOptions{Skeleton: "yMMMM"})
	})
	prompt := func() string {
		if anchor.Get() == noDay {
			return f.texts().RangeStartPrompt()
		}
		return f.texts().RangeEndPrompt()
	}

	grid := c.add(kindBox).baseStyle(dateLooks().calendarStyle).Focusable().Role(RoleGroup)
	defaultLabel(grid, label)
	v.keys(grid, v.cursor.Set, func(d time.Time) { pick(dayNumber(d)) }, escape)
	month := func(m int) {
		Column().Style(rangeLooks().month).Role(RoleTable).Label(v.title(m)).Children(func() {
			Row().Style(rangeLooks().head).Children(func() {
				Text(v.title(m)).Style(dateLooks().calendarTitle)
			})
			v.weeks(m, func(i int64, day func() int64) Element {
				var cell Element
				Box().Style(rangeLooks().slot).Children(func() {
					cell = c.add(kindBox).baseStyle(rangeLooks().cell).Role(RoleButton)
					id := cell.id
					// The days of the months around take no part: each shows
					// once, in its own month.
					shown := func() bool { return monthOf(dayOf(day())) == v.first.Get()+int64(m) }
					cell.Hidden(func() bool { return !shown() })
					name := v.dayLabel(day)
					cell.Label(func() string {
						if !shown() {
							return ""
						}
						return name()
					})
					cell.Description(prompt)
					cell.Checked(func() bool {
						n, s := day(), span.Get()
						return n >= s[0] && n <= s[1]
					})
					cell.Style(style.Dynamic(func() style.Attr {
						n, s := day(), span.Get()
						if n < s[0] || n > s[1] {
							return style.Of()
						}
						// The band rounds where it starts and ends, at the
						// ends of weeks and of the month.
						col := i % 7
						var r0, r1 float32
						if n == s[0] || col == 0 || dayOf(n).Day() == 1 {
							r0 = 6
						}
						if n == s[1] || col == 6 || dayOf(n+1).Day() == 1 {
							r1 = 6
						}
						e.readDirection(id)
						if e.rtlAt(id) {
							r0, r1 = r1, r0
						}
						return style.Of(style.Background(style.Palette.Accent.Alpha(0.16)), style.Radius(r0, r1, r1, r0))
					}))
					cell.OnClick(func() {
						v.cursor.Set(dayOf(day()))
						pick(day())
					})
					cell.OnHover(func(in bool) {
						// While a range is begun, the day under the pointer
						// shows where it would end.
						if in && anchor.Peek() != noDay {
							v.cursor.Set(dayOf(day()))
						}
					})
					cell.Children(func() {
						Box().Style(rangeLooks().hover).Children(func() {
							Box().Style(rangeLooks().mark, style.Dynamic(func() style.Attr {
								n, s := day(), span.Get()
								var a [2]style.Attr
								switch {
								case n == s[0] || n == s[1]:
									a[0] = style.Of(style.Background(style.Palette.Accent), style.TextColor(style.Palette.AccentText))
								case v.atCursor.Is(n):
									a[0] = style.Background(style.Palette.SurfaceHover)
								}
								if n == v.today {
									a[1] = style.Of(style.BorderWidth(1), style.BorderColor(style.Palette.Accent))
								}
								return style.Of(a[:]...)
							})).Children(func() { Text(v.dayNumeral(day)) })
						})
					})
				})
				return cell
			})
		})
	}
	grid.Children(func() {
		Row().Style(rangeLooks().months).Children(func() {
			month(0)
			for m := 1; m < maxMonths; m++ {
				Show(func() bool { return v.count() > m }, func() { month(m) })
			}
		})
		Row().Style(rangeLooks().arrows).Children(func() {
			monthButton(c, f, true).OnClick(func() { page(-1) })
			monthButton(c, f, false).OnClick(func() { page(1) })
		})
	})
	v.follow(grid)
	return grid
}

// rangeEnd returns the day n at the time of day and in the location of
// old, an end of the range before, or at midnight local time when old is
// zero.
func rangeEnd(old time.Time, n int64) time.Time {
	if old.IsZero() {
		y, m, d := dayOf(n).Date()
		return civil.Time(y, m, d, 0, 0, 0, 0, time.Local)
	}
	return withDay(old, dayOf(n))
}

// DateRangeInput returns a field showing the range r in the user's
// regional formats, as 10/3/2026 – 10/10/2026 in the United States, which
// a range calendar of two months below it changes: a filter of orders or
// a report from one day to another. A click, Enter, Space or Down opens
// the calendar, where a click, Enter or Space begins the range and
// another ends it and closes the calendar; Escape drops a range begun,
// then closes it. Without a range it shows "Choose dates".
//
//	ui.Field("Orders from", func() { ui.DateRangeInput(orders) })
func DateRangeInput(r *Signal[DateRange]) Element {
	c := cur()
	e := c.e
	f := c.formatsOf()
	open := NewSignal(false)
	text := NewMemo(func() string {
		_, locale := f.get()
		lo, hi, ok := r.Get().days()
		if !ok {
			return f.texts().ChooseDates()
		}
		return i18n.FormatDateRange(locale, dayOf(lo), dayOf(hi), i18n.DateOptions{Skeleton: "yMd"})
	})
	el := c.add(kindBox).baseStyle(dateLooks().dateInputStyle).Focusable().Role(RolePopUpButton)
	id := el.id
	Effect(func() {
		v := text.Get()
		if r.Get().IsZero() {
			v = ""
		}
		if e.n(id).flags&flagRemoved == 0 {
			if x := e.x(id); v != "" || x.acc != &emptyAcc {
				x.accOf().value = v
			}
			e.mark(id, dirtyAccess)
		}
	})
	el.Children(func() {
		Text(text).Style(style.SingleLine(true), style.When(func() bool { return r.Get().IsZero() }, style.TextColor(style.Palette.TextMuted)))
		dateIcon()
	})
	el.OnClick(func() { open.Set(!open.Peek()) })
	el.OnKey(func(k KeyEvent) bool {
		if k.Mods == 0 && (k.Key == KeyEnter || k.Key == KeySpace || k.Key == KeyDown) {
			open.Set(true)
			return true
		}
		return false
	})
	Popover(el, open, func(panel Element) {
		rc := &rangeCal{months: NewSignal(2), choose: func(DateRange) { open.Set(false) }, changed: func() { e.userChanged(id) }}
		rangeCalendarView(c, r, rc).Focus()
	})
	return el
}
