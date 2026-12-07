package ui

import (
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
)

// dateLook is the look of calendars and date inputs, made as the first of them is
// (lazy).
type dateLook struct {
	calendarStyle    style.Attr
	calendarHead     style.Attr
	calendarTitle    style.Attr
	calendarArrow    style.Attr
	calendarWeek     style.Attr
	calendarWeekday  style.Attr
	calendarDayStyle style.Attr
	dateInputStyle   style.Attr
}

var dateLookOf lazy[dateLook]

func dateLooks() *dateLook {
	return dateLookOf.get(func() dateLook {
		return dateLook{
			calendarStyle:   style.Of(style.Gap(2), style.NoShrink(true), style.Radius(6)),
			calendarHead:    style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(4), style.Padding(0, 0, 4, 0)),
			calendarTitle:   style.FontWeight(style.Bold),
			calendarArrow:   style.Of(buttonStyle.get(), style.Padding(4, 10), style.MinHeight(24)),
			calendarWeek:    style.Direction(style.Horizontal),
			calendarWeekday: style.Of(style.Width(32), style.TextAlign(style.Center), style.FontSize(11), style.TextColor(style.Palette.TextMuted)),
			calendarDayStyle: style.Of(style.Width(32), style.Height(28), style.Radius(6), style.Align(style.Center), style.Justify(style.Center),
				style.Hover(style.Background(style.Palette.SurfaceHover)),
				style.Checked(style.Background(style.Palette.Accent), style.TextColor(style.Palette.AccentText))),
			dateInputStyle: style.Of(buttonStyle.get(), style.Justify(style.SpaceBetween), style.AlignSelf(style.Start), style.MinWidth(130), style.Padding(5, 8, 5, 10)),
		}
	})
}

// CalendarElement is a Calendar.
type CalendarElement struct {
	Element
	cal *calendar
}

// calendar is the state of a Calendar.
type calendar struct {
	// browse says that the keys and the buttons move the cursor without
	// choosing; choose runs as a day is chosen.
	browse bool
	choose func(day time.Time)
	grid   Element
	// changed runs as the user changes the date, for the OnChange of
	// the element the calendar is part of.
	changed func()
}

// Calendar returns a month's calendar choosing date's day, as SwiftUI's
// graphical date picker, in the window's language, its weeks starting on
// the first day of the user's regional formats (Context.Region): a click
// chooses a day, as the arrows do while the calendar has the focus, Page
// Up and Page Down or its buttons move by months, with Shift by years,
// and Home and End go to the first and the last day of the month. A day chosen keeps the time of
// day and the location of date. Assistive technology reads the day under
// the keys as they move. Browse makes the keys and the buttons move
// without choosing.
//
//	due := ui.NewSignal(time.Now())
//	ui.Calendar(due).Label("Due date")
func Calendar(date *Signal[time.Time]) *CalendarElement {
	c := cur()
	cal := &calendar{}
	el := calendarView(c, date, cal)
	cal.changed = func() { c.e.userChanged(el.id) }
	return &CalendarElement{Element: el, cal: cal}
}

// Browse lets the user move about the calendar without choosing a day:
// its buttons and Page Up and Page Down only show other months, and the
// arrows, Home and End only move among the days, until a click, Enter or
// Space chooses one, as in a date input's calendar. The calendar goes
// back to date's day as the app sets another.
func (cal *CalendarElement) Browse() *CalendarElement {
	cal.cal.browse = true
	return cal
}

// OnChoose runs fn with the day a click, Enter or Space chose, after it
// set the date, even when it was the day chosen already: a calendar in a
// popover closing as the user picks a day.
func (cal *CalendarElement) OnChoose(fn func(day time.Time)) *CalendarElement {
	cal.cal.choose = fn
	return cal
}

// Style sets the calendar's style, as Element.Style does.
func (cal *CalendarElement) Style(attrs ...style.Attr) *CalendarElement {
	cal.Element.Style(attrs...)
	return cal
}

// calendarView makes a calendar choosing date's day.
func calendarView(c *Context, date *Signal[time.Time], cal *calendar) Element {
	v := newCalView(c, date.Peek(), nil)
	cursor := v.cursor
	Watch(date.Get, func(d, _ time.Time) { cursor.Set(d) })
	chosenDay := NewMemo(func() int64 { return dayNumber(date.Get()) })
	chosen := NewSelector[int64](chosenDay)
	// set sets the date the user chose.
	set := func(next time.Time) {
		was := date.Peek()
		date.Set(next)
		if !next.Equal(was) && cal.changed != nil {
			cal.changed()
		}
	}
	choose := func(d time.Time) {
		next := withDay(date.Peek(), d)
		set(next)
		cursor.Set(next)
		if cal.choose != nil {
			cal.choose(next)
		}
	}
	move := func(d time.Time) {
		if cal.browse {
			cursor.Set(d)
		} else {
			set(withDay(date.Peek(), d))
		}
	}
	title := v.title(0)
	grid := c.add(kindBox).baseStyle(dateLooks().calendarStyle).Focusable().Role(RoleTable)
	defaultLabel(grid, title)
	cal.grid = grid
	v.keys(grid, move, choose, nil)
	grid.Children(func() {
		Row().Style(dateLooks().calendarHead).Children(func() {
			monthButton(c, v.f, true).OnClick(func() { move(v.monthsAway(-1)) })
			Text(title).Style(dateLooks().calendarTitle)
			monthButton(c, v.f, false).OnClick(func() { move(v.monthsAway(1)) })
		})
		v.weeks(0, func(i int64, day func() int64) Element {
			cell := c.add(kindBox).baseStyle(dateLooks().calendarDayStyle).Role(RoleButton)
			cell.Label(v.dayLabel(day))
			cell.Checked(func() bool { return chosen.Is(day()) })
			cell.Style(style.Dynamic(func() style.Attr {
				n := day()
				var s [3]style.Attr
				if dayOf(n).Month() != firstOf(v.first.Get()).Month() {
					s[0] = style.TextColor(style.Palette.TextMuted)
				}
				if v.atCursor.Is(n) {
					s[1] = style.Background(style.Palette.SurfaceHover)
				}
				if n == v.today {
					s[2] = style.Of(style.BorderWidth(1), style.BorderColor(style.Palette.Accent))
				}
				return style.Of(s[:]...)
			}))
			cell.OnClick(func() { choose(dayOf(day())) })
			cell.Children(func() { Text(v.dayNumeral(day)) })
			return cell
		})
	})
	v.follow(grid)
	return grid
}

// calView is what the months of a calendar share: the day the keys move
// from, the months shown and their days.
type calView struct {
	c *Context
	f *formats
	// cursor is the day the keys move from.
	cursor    *Signal[time.Time]
	cursorDay *Memo[int64]
	atCursor  *Selector[int64]
	// months is the number of months shown, one when nil; first is the
	// first of them, as year*12 + month-1, and shown what it was last.
	months *Signal[int]
	first  *Memo[int64]
	shown  int64
	// starts are the first days the months show, cells their days.
	starts [maxMonths]*Memo[int64]
	cells  [maxMonths][42]Element
	today  int64
}

// maxMonths is the most months a calendar shows side by side.
const maxMonths = 3

// newCalView returns the view of a calendar showing months months (one
// when nil) from at's, the cursor on at.
func newCalView(c *Context, at time.Time, months *Signal[int]) *calView {
	v := &calView{c: c, f: c.formatsOf(), cursor: NewSignal(at), months: months, today: dayNumber(c.Now())}
	v.cursorDay = NewMemo(func() int64 { return dayNumber(v.cursor.Get()) })
	v.atCursor = NewSelector[int64](v.cursorDay)
	v.shown = monthOf(at)
	cursorMonth := NewMemo(func() int64 { return monthOf(v.cursor.Get()) })
	// The months shown follow the cursor a page at a time: going before
	// them, the cursor's month is the last shown, after them the first.
	v.first = NewMemo(func() int64 {
		m, n := cursorMonth.Get(), int64(v.count())
		if m < v.shown {
			v.shown = m - n + 1
		} else if m >= v.shown+n {
			v.shown = m
		}
		return v.shown
	})
	return v
}

// count returns the number of months shown.
func (v *calView) count() int {
	if v.months == nil {
		return 1
	}
	return min(max(v.months.Get(), 1), maxMonths)
}

// monthOf returns t's month, as year*12 + month-1.
func monthOf(t time.Time) int64 {
	y, m, _ := t.Date()
	return int64(y)*12 + int64(m-1)
}

// firstOf returns the first day of the month m (as monthOf), at midnight
// UTC.
func firstOf(m int64) time.Time {
	y, mo := m/12, m%12
	if mo < 0 {
		y, mo = y-1, mo+12
	}
	return time.Date(int(y), time.Month(mo+1), 1, 0, 0, 0, 0, time.UTC)
}

// monthsAway returns the cursor delta months away: in the month asked for,
// on its last day when it has fewer days than the cursor's (AddDate turns
// February 31 into March), at the cursor's time of day.
func (v *calView) monthsAway(delta int) time.Time {
	cur := v.cursor.Peek()
	last := time.Date(cur.Year(), cur.Month()+time.Month(delta)+1, 0, 0, 0, 0, 0, time.UTC)
	return time.Date(last.Year(), last.Month(), min(cur.Day(), last.Day()),
		cur.Hour(), cur.Minute(), cur.Second(), cur.Nanosecond(), cur.Location())
}

// title returns month i's title, as "January 2026".
func (v *calView) title(i int) *Memo[string] {
	f := v.f
	return NewMemo(func() string {
		_, locale := f.get()
		m := v.first.Get() + int64(i)
		return f.formatted(fmtKey{locale, fmtMonthYear, m}, func() string {
			return i18n.FormatDate(locale, firstOf(m), i18n.DateOptions{Skeleton: "yMMMM"})
		})
	})
}

// dayLabel returns the name of the day a cell shows, for assistive
// technology: "January 5, 2026".
func (v *calView) dayLabel(day func() int64) func() string {
	f := v.f
	return func() string {
		n := day()
		_, locale := f.get()
		return f.formatted(fmtKey{locale, fmtDay, n}, func() string {
			return i18n.FormatDate(locale, dayOf(n), i18n.DateOptions{Skeleton: "yMMMMd"})
		})
	}
}

// dayNumeral returns the number a cell shows, in the language's digits.
func (v *calView) dayNumeral(day func() int64) func() string {
	f := v.f
	return func() string {
		_, locale := f.get()
		return f.number(locale, dayOf(day()).Day(), 1)
	}
}

// keys moves the cursor with the keys while grid has the focus: move
// takes the cursor to a day, choose chooses it (Enter and Space), and
// escape, if given, takes Escape.
func (v *calView) keys(grid Element, move, choose func(time.Time), escape func() bool) {
	e := v.c.e
	grid.OnKey(func(k KeyEvent) bool {
		if k.Mods == Shift && (k.Key == KeyPageUp || k.Key == KeyPageDown) {
			// Shift goes by years.
			if k.Key == KeyPageUp {
				move(v.monthsAway(-12))
			} else {
				move(v.monthsAway(12))
			}
			return true
		}
		if k.Mods != 0 {
			return false
		}
		cur := v.cursor.Peek()
		// Right to left, the days run from the right.
		switch e.lineKey(grid.id, k.Key) {
		case KeyLeft:
			move(cur.AddDate(0, 0, -1))
		case KeyRight:
			move(cur.AddDate(0, 0, 1))
		case KeyUp:
			move(cur.AddDate(0, 0, -7))
		case KeyDown:
			move(cur.AddDate(0, 0, 7))
		case KeyPageUp:
			move(v.monthsAway(-1))
		case KeyPageDown:
			move(v.monthsAway(1))
		case KeyHome:
			move(time.Date(cur.Year(), cur.Month(), 1, cur.Hour(), cur.Minute(), cur.Second(), cur.Nanosecond(), cur.Location()))
		case KeyEnd:
			move(time.Date(cur.Year(), cur.Month()+1, 0, cur.Hour(), cur.Minute(), cur.Second(), cur.Nanosecond(), cur.Location()))
		case KeyEnter, KeySpace:
			choose(cur)
		case KeyEscape:
			return escape != nil && escape()
		default:
			return false
		}
		return true
	})
}

// weeks makes the weekdays' names and the six weeks month i shows, each
// day's element made by cell with its index and its day number.
func (v *calView) weeks(m int, cell func(i int64, day func() int64) Element) {
	f := v.f
	start := NewMemo(func() int64 {
		region, _ := f.get()
		first := firstOf(v.first.Get() + int64(m))
		return dayNumber(first) - int64((int(first.Weekday())-int(region.FirstWeekday)+7)%7)
	})
	v.starts[m] = start
	Row().Style(dateLooks().calendarWeek).Children(func() {
		for i := range 7 {
			Text(func() string {
				region, locale := f.get()
				return i18n.Weekdays(locale, i18n.Short, true)[(int(region.FirstWeekday)+i)%7]
			}).Style(dateLooks().calendarWeekday).Role(RoleColumnHeader)
		}
	})
	for w := range 6 {
		Row().Style(dateLooks().calendarWeek).Role(RoleRow).Children(func() {
			for d := range 7 {
				i := int64(w*7 + d)
				v.cells[m][i] = cell(i, func() int64 { return start.Get() + i })
			}
		})
	}
}

// defaultLabel names el by label until the app names it: a calendar by
// its month, unless given a Label.
func defaultLabel(el Element, label *Memo[string]) {
	e := el.c.e
	id := el.id
	mine := ""
	Effect(func() {
		s := label.Get()
		if e.n(id).flags&flagRemoved != 0 {
			return
		}
		if x := e.x(id); x.label == mine {
			x.label = s
			e.mark(id, dirtyAccess)
		}
		mine = s
	})
}

// follow makes assistive technology read the day under the keys, as
// grid's active descendant.
func (v *calView) follow(grid Element) {
	e := v.c.e
	r := e.relOf(grid.id)
	Effect(func() {
		day := v.cursorDay.Get()
		if m := monthOf(v.cursor.Get()) - v.first.Get(); m >= 0 && m < int64(v.count()) {
			if start := v.starts[m]; start != nil {
				if i := day - start.Get(); i >= 0 && i < 42 {
					r.active = v.cells[m][i]
				}
			}
		}
		e.mark(grid.id, dirtyAccess)
	})
}

// monthButton makes a calendar's button going to the month before, back,
// or after, its arrow drawn.
func monthButton(c *Context, f *formats, back bool) Element {
	b := c.add(kindBox).baseStyle(dateLooks().calendarArrow).Focusable().Role(RoleButton)
	b.Label(func() string {
		if back {
			return f.texts().PreviousMonth()
		}
		return f.texts().NextMonth()
	})
	b.Children(func() {
		Box().Style(style.Width(6), style.Height(10), style.NoShrink(true)).Draw(func(p *Painter, r Rect) {
			tip, ends := float32(0.15), float32(0.85) // ‹
			if !back {
				tip, ends = ends, tip // ›
			}
			var path Path
			path.MoveTo(r.X+r.W*ends, r.Y+r.H*0.1).LineTo(r.X+r.W*tip, r.Y+r.H*0.5).LineTo(r.X+r.W*ends, r.Y+r.H*0.9)
			p.StrokePath(&path, 1.5, style.Palette.Text)
		})
	})
	return b
}

// DateInput returns a field showing date's day in the user's regional
// formats, as 1/5/2026 in the United States, which a calendar below it
// changes. A click, Enter, Space or Down opens the calendar, where a
// click chooses a day, as do the arrows and Enter; Page Up and Page
// Down, or its buttons, move by months, and Escape closes it. A day
// chosen keeps the time of day and the location of date.
//
//	ui.Field("Due", func() { ui.DateInput(due) })
func DateInput(date *Signal[time.Time]) Element {
	c := cur()
	e := c.e
	f := c.formatsOf()
	open := NewSignal(false)
	text := NewMemo(func() string {
		_, locale := f.get()
		d := date.Get()
		return f.formatted(fmtKey{locale, fmtShortDate, dayNumber(d)}, func() string {
			return i18n.FormatDate(locale, d, i18n.DateOptions{Skeleton: "yMd"})
		})
	})
	el := c.add(kindBox).baseStyle(dateLooks().dateInputStyle).Focusable().Role(RolePopUpButton)
	id := el.id
	Effect(func() {
		v := text.Get()
		if e.n(id).flags&flagRemoved == 0 {
			e.x(id).value = v
			e.mark(id, dirtyAccess)
		}
	})
	el.Children(func() {
		Text(text).Style(style.SingleLine(true))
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
		cal := &calendar{browse: true, choose: func(time.Time) { open.Set(false) }, changed: func() { e.userChanged(id) }}
		calendarView(c, date, cal).Focus()
	})
	return el
}

// dateIcon draws a calendar's page, the icon of a date input.
func dateIcon() {
	Box().Style(style.Width(14), style.Height(14), style.NoShrink(true)).Draw(func(p *Painter, r Rect) {
		c := style.Palette.TextMuted
		p.Border(Rect{r.X + 1, r.Y + 2, r.W - 2, r.H - 3}, c, 1.2, 2)
		p.Fill(Rect{r.X + 1, r.Y + 5, r.W - 2, 1.2}, c, 0)
	})
}
