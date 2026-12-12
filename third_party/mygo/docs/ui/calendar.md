# Calendar

<!-- preview calendar 340 -->

`ui.Calendar` returns a month's calendar choosing the day of a
`*Signal[time.Time]`, as SwiftUI's graphical date picker: a click chooses a
day, as the arrows do while the calendar has the keyboard focus; Page Up
and Page Down, or its buttons, move by months, with Shift by years, and
Home and End go to the first and the last day of the month. A day chosen keeps the time of day
and the location of the value.

```go
due := ui.NewSignal(time.Now())
ui.Calendar(due).Label("Due date")
```

It shows six weeks from the first day of the week of the user's regional
formats (`Context.Region`: Sunday in the United States, Monday in most of
Europe), the days of the months around in gray, and marks today. Its title
("January 2026", "2026年1月"), the names of the weekdays and the days' names
for assistive technology are CLDR's in the window's language, its days in
the language's digits; the buttons' names are
[MyGo's own strings](../i18n.md#mygos-own-strings). They follow the
language and the formats as they change.

For a date in a compact field, use a [date input](date-input.md), which
opens this calendar below it; for a range of days, from one to another, a
[range calendar](date-range.md).

## Browsing without choosing

`Browse` lets the user look about the calendar without choosing a day:
its buttons and Page Up and Page Down only show other months, and the
arrows, Home and End only move among the days, until a click, Enter or
Space chooses one. `OnChoose` runs with the day chosen, even when it was
the day chosen already, as a calendar in a [popover](popover.md) that
closes as a day is picked needs:

```go
more := ui.Button(func() string { return due.Get().Format("Jan 2") }).
	OnClick(func() { open.Set(!open.Peek()) })
ui.Popover(more, open, func(ui.Element) {
	ui.Calendar(due).Browse().OnChoose(func(time.Time) { open.Set(false) })
})
```

The calendar goes back to the value's month as the app sets another date.

## Accessibility

Assistive technology sees a table named by its month, whose days are
buttons named by their dates, the day chosen checked, and reads the day
chosen as the arrows move (the table's active descendant); with `Browse`,
the day the arrows are on.
