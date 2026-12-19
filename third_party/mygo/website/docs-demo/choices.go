package main

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	switches = s.Of(s.Width(240), s.Gap(10))
	wide     = s.Width(280)
)

func init() {
	demo("checkbox", func() {
		sync, hidden, reloads := ui.NewSignal(true), ui.NewSignal(false), ui.NewSignal(0)
		mail, calendar, messages := ui.NewSignal(true), ui.NewSignal(false), ui.NewSignal(true)
		// Showing hidden files reloads the list, as an app would.
		ui.Watch(hidden.Get, func(bool, bool) { reloads.Update(inc) })
		ui.Column().Style(column).Children(func() {
			ui.Checkbox(sync, "Sync across devices")
			ui.Checkbox(hidden, "Show hidden files")
			ui.CheckboxGroup("Notifications", func() {
				ui.Checkbox(mail, "Mail")
				ui.Checkbox(calendar, "Calendar")
				ui.Checkbox(messages, "Messages")
			})
		})
		status(func() string { return fmt.Sprintf("Reloaded %d times", reloads.Get()-1) })
	})

	demo("switch", func() {
		wifi, bluetooth := ui.NewSignal(true), ui.NewSignal(false)
		ui.Column().Style(switches).Children(func() {
			for _, sv := range []struct {
				label string
				on    *ui.Signal[bool]
			}{{"Wi-Fi", wifi}, {"Bluetooth", bluetooth}} {
				ui.Row().Style(row, s.Gap(12)).Children(func() {
					ui.Text(sv.label).Style(grow)
					ui.Switch(sv.on, "").Label(sv.label)
				})
			}
		})
		status(func() string {
			return fmt.Sprintf("Wi-Fi %s, Bluetooth %s", choicesOnOff(wifi.Get()), choicesOnOff(bluetooth.Get()))
		})
	})

	demo("radio", func() {
		size, align := ui.NewSignal("Medium"), ui.NewSignal(s.Center)
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(48), s.Align(s.Start)).Children(func() {
			ui.Column().Style(column).Children(func() {
				ui.Text("Size").Style(small)
				ui.RadioGroup(func() {
					for _, v := range []string{"Small", "Medium", "Large"} {
						ui.Radio(size, v, v)
					}
				}).Label("Size")
			})
			ui.Column().Style(column).Children(func() {
				ui.Text("Alignment").Style(small)
				ui.RadioGroup(func() {
					ui.Radio(align, s.Start, "Left")
					ui.Radio(align, s.Center, "Center")
					ui.Radio(align, s.End, "Right")
				}).Label("Alignment").Style(s.Direction(s.Horizontal), s.Gap(16))
			})
		})
		names := map[s.Alignment]string{s.Start: "left", s.Center: "center", s.End: "right"}
		status(func() string { return fmt.Sprintf("%s, aligned %s", size.Get(), names[align.Get()]) })
	})

	prices := map[string]string{"Free": "$0", "Pro": "$12", "Team": "$30"}
	demo("select", func() {
		plan := ui.NewSignal("Pro")
		ui.Row().Style(row, s.Gap(10)).Children(func() {
			ui.Text("Plan")
			ui.Select(plan, []string{"Free", "Pro", "Team"}).Label("Plan")
		})
		status(func() string { return fmt.Sprintf("%s: %s a month", plan.Get(), prices[plan.Get()]) })
		// Several choices, as a list's filter.
		labels := ui.NewSignalFunc([]string{"Bug", "Docs"}, slices.Equal[[]string])
		ui.Row().Style(row, s.Gap(10)).Children(func() {
			ui.Text("Labels")
			ui.MultiSelect(labels, []string{"Bug", "Docs", "Feature", "Question"}).Label("Labels").Placeholder("Any label")
		})
		status(func() string {
			if len(labels.Get()) == 0 {
				return "Showing every issue"
			}
			return "Showing issues labeled " + strings.Join(labels.Get(), " or ")
		})
	})

	demo("slider", func() {
		volume, quality := ui.NewSignal(35.0), ui.NewSignal(75.0)
		ui.Slider(volume, 0, 100).Label("Volume").Style(wide)
		status(func() string { return fmt.Sprintf("Volume: %.0f", volume.Get()) })
		ui.StepSlider(quality, 0, 100, 25).Label("Quality").Style(wide)
		status(func() string { return fmt.Sprintf("Quality: %.0f%%", quality.Get()) })
	})

	demo("range-slider", func() {
		minPrice, maxPrice := ui.NewSignal(200.0), ui.NewSignal(800.0)
		ui.RangeSlider(minPrice, maxPrice, 0, 1000, 10).Label("Price").Style(wide)
		ui.Text(func() string { return fmt.Sprintf("$%.0f – $%.0f", minPrice.Get(), maxPrice.Get()) })
	})

	demo("stepper", func() {
		copies := ui.NewSignal(2.0)
		ui.Row().Style(row, s.Gap(6)).Children(func() {
			ui.Text(func() string {
				if copies.Get() == 1 {
					return "1 copy"
				}
				return fmt.Sprintf("%.0f copies", copies.Get())
			})
			ui.Stepper(copies, 1, 99, 1).Label("Copies")
		})
	})

	demo("rating", func() {
		stars := ui.NewSignal(3)
		ui.Rating(stars, 5).Label("Rating")
		status(func() string {
			if stars.Get() == 0 {
				return "Not rated: click a star"
			}
			return fmt.Sprintf("Rated %d of 5", stars.Get())
		})
	})
}

// choicesOnOff names a switch's state.
func choicesOnOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}
