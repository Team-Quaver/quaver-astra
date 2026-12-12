package main

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	demo("calendar", func() {
		due := ui.NewSignal(time.Date(2026, 10, 15, 9, 0, 0, 0, time.UTC))
		ui.Calendar(due).Label("Due date")
		status(func() string { return "Due " + due.Get().Format("Monday, January 2, 2006") })
	})

	demo("date-input", func() {
		birthday := ui.NewSignal(time.Date(1990, 4, 12, 0, 0, 0, 0, time.UTC))
		meeting := ui.NewSignal(time.Date(2026, 10, 15, 14, 30, 0, 0, time.UTC))
		// The fields go at the top, leaving room for the calendar below them.
		ui.Column().Style(s.Grow(1), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(24)).Children(func() {
				ui.Field("Birthday", func() { ui.DateInput(birthday) })
				ui.Field("Meeting", func() {
					ui.Row().Style(row).Children(func() {
						ui.DateInput(meeting).Label("Date")
						ui.TimeInput(meeting).Label("Time")
					})
				})
			})
			status(func() string {
				return "Born on " + birthday.Get().Format("January 2, 2006") + ", meeting on " + meeting.Get().Format("Mon, Jan 2 at 15:04")
			})
		})
	})

	demo("date-range", func() {
		stay := ui.NewSignal(ui.DateRange{Start: time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC), End: time.Date(2026, 10, 16, 0, 0, 0, 0, time.UTC)})
		orders := ui.NewSignal(ui.DateRange{})
		// The field goes at the top, leaving room for its calendar below it.
		ui.Row().Style(s.Direction(s.Horizontal), s.Grow(1), s.Gap(32), s.Align(s.Start)).Children(func() {
			ui.RangeCalendar(stay).Label("Stay")
			ui.Column().Style(s.Gap(12), s.Align(s.Start)).Children(func() {
				ui.Field("Orders from", func() { ui.DateRangeInput(orders) })
				status(func() string {
					r := stay.Get()
					return fmt.Sprintf("Stay of %d nights from %s", int(r.End.Sub(r.Start).Hours()/24), r.Start.Format("Mon, Jan 2"))
				})
				status(func() string {
					if r := orders.Get(); !r.IsZero() {
						return "Orders from " + r.Start.Format("Jan 2") + " to " + r.End.Format("Jan 2")
					}
					return "All orders"
				})
			})
		})
	})

	demo("time-input", func() {
		alarm := ui.NewSignal(time.Date(2026, 10, 15, 7, 30, 0, 0, time.UTC))
		ui.Row().Style(row).Children(func() {
			ui.Icon(iconBell).Style(muted)
			ui.TimeInput(alarm).Label("Alarm")
		})
		status(func() string { return "The alarm rings at " + alarm.Get().Format("3:04 PM") })
	})

	demo("color-picker", func() {
		tint, background := ui.NewSignal(s.Hex("#E11D48")), ui.NewSignal(s.Hex("#FDF2F8"))
		// The well goes at the top, leaving room for its picker below it.
		ui.Row().Style(s.Direction(s.Horizontal), s.Grow(1), s.Gap(24), s.Align(s.Start)).Children(func() {
			ui.ColorPicker(background).Label("Background")
			ui.Column().Style(s.Gap(12), s.Align(s.Start)).Children(func() {
				ui.Field("Tint", func() { ui.ColorWell(tint) })
				ui.Column().Style(s.Dynamic(func() s.Attr {
					return s.Of(s.Width(180), s.Padding(16), s.Gap(4), s.Radius(10), s.Background(background.Get()),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border))
				})).Children(func() {
					ui.Text("Hello").Style(s.Dynamic(func() s.Attr { return s.Of(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(tint.Get())) }))
					ui.Text("Tint on background").Style(s.Dynamic(func() s.Attr { return s.Of(s.FontSize(12), s.TextColor(tint.Get())) }))
				})
				status(func() string { return datesHex(tint.Get()) + " on " + datesHex(background.Get()) })
			})
		})
	})
}

// datesHex is a color in hex, as the color picker shows it.
func datesHex(c s.Color) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}
