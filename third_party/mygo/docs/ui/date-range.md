# Date range

<!-- preview date-range 360 -->

`ui.RangeCalendar` returns a calendar choosing a range of days, from one
day to another, and `ui.DateRangeInput` a field showing the range, which
opens such a calendar below it: a filter of orders from one day to
another, a stay, a report over a quarter. Both change a
`*Signal[ui.DateRange]`, one value holding the range's first and last
days, which the calendar keeps in order.

```go
stay := ui.NewSignal(ui.DateRange{})
ui.RangeCalendar(stay).Label("Stay")

orders := ui.NewSignal(ui.DateRange{Start: monday, End: sunday})
ui.Field("Orders from", func() {
	ui.DateRangeInput(orders)
})
```

A click on a day begins the range, the day under the pointer shows where
it would end, and a second click ends it; a day picked before the first
turns the range around. The keys do the same while the calendar has the
keyboard focus: the arrows move among the days, Enter or Space begins
the range, the arrows show where it would end, and Enter or Space ends
it. Escape drops a range begun. Page Up and Page Down, or the buttons,
move by months, with Shift by years, and Home and End go to the first
and the last day of the month.

`DateRange.Start` and `End` are the range's first and last days, both
included; the zero `DateRange` is no range. `Contains` reports whether a
time falls on one of its days, whatever its time of day:

```go
visible := func(o Order) bool {
	r := orders.Get()
	return r.IsZero() || r.Contains(o.Placed)
}
```

The days chosen keep the times of day and the locations of the range
before, as a calendar's day does; a range chosen anew runs from midnight
of its first day to midnight of its last, local time.

The calendar looks as a [calendar](calendar.md) does, its weeks starting
on the first day of the user's regional formats and its names in the
window's language, and shows each day once, in its own month: the range
is a band rounded at its ends and at the ends of weeks and months, its
first and last days filled, mirrored right to left.

## Months side by side

`Months` shows two or three months side by side, for a range over the
end of a month; the buttons and Page Up and Page Down turn as many months
at once. The keys turn the page as they leave it: going before the
months shown, the day's month becomes the last shown, after them the
first.

```go
ui.RangeCalendar(stay).Months(2).Label("Stay")
```

## In a field

`DateRangeInput` shows the range as the user's regional formats write
two dates in numbers, "10/3/2026 – 10/10/2026" in the United States,
"03/10/2026 – 10/10/2026" in the United Kingdom, and "Choose dates"
without one. A click, Enter, Space or Down opens a calendar of two
months, with the keyboard focus on the range's first day; the second
day picked sets the range and closes it. Escape drops a range begun,
then closes the calendar.

`OnChoose` runs as a range is chosen, as a calendar in a
[popover](popover.md) of the app's own needs:

```go
ui.Popover(chip, open, func(ui.Element) {
	ui.RangeCalendar(stay).Months(2).OnChoose(func(ui.DateRange) { open.Set(false) })
})
```

## Accessibility

Assistive technology sees a group named by its `Label`, or by the months
it shows, holding a table for each month named by the month, whose days
are buttons named by their dates, the days of the range checked. It
reads the day under the keys as they move (the group's active
descendant), described as "Choose the first day of the range" until a
range is begun and "Choose the last day of the range" after, and reads
out the range chosen, as "Selected range: October 3 – 10, 2026".

`DateRangeInput` is a pop-up button whose value is the range, named by
its `Label` or its [field](form.md), expanded while the calendar is open.
