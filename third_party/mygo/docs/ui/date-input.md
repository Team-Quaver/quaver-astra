# Date input

<!-- preview date-input 320 -->

`ui.DateInput` returns a field showing a `*Signal[time.Time]` as the user's
regional formats write a date in numbers, as 1/5/2026 in the United States,
05/01/2026 in the United Kingdom or 2026/1/5 in China, which a
[calendar](calendar.md) below it changes. A click, Enter, Space or Down
opens the calendar, with the keyboard focus on the date, where a click
chooses a day, as do the arrows and Enter; Page Up and Page Down, or its
buttons, move by months, and Escape closes it. A day chosen keeps the time
of day and the location of the value.

```go
birthday := ui.NewSignal(time.Date(1990, 4, 12, 0, 0, 0, 0, time.Local))
ui.Field("Birthday", func() {
	ui.DateInput(birthday)
})
```

With a [time input](time-input.md) beside it, the two edit one `time.Time`:

```go
ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8)).Children(func() {
	ui.DateInput(meeting).Label("Date")
	ui.TimeInput(meeting).Label("Time")
})
```

For a range of days, from one to another, use a
[date range input](date-range.md#in-a-field).

## Accessibility

Assistive technology sees a pop-up button whose value is the date, named by
its `Label` or its [field](form.md), expanded while the calendar is open,
and the calendar.
