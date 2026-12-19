package main

import (
	"fmt"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// galleryTask is a task of the Drag and drop card.
type galleryTask struct {
	name string
	done *ui.Signal[bool]
}

var (
	bin = s.Of(s.Grow(1), s.Width(0), s.Gap(6), s.Padding(10), s.Radius(8), s.MinHeight(150),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	binOver = s.Of(bin, s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
	task    = s.Of(s.Padding(7, 10), s.Radius(6), s.Background(s.Palette.Background), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border), s.Cursor(s.CursorPointer))
	value    = s.Of(s.Width(48), s.TextAlign(s.End))
	rangeRow = s.Of(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center))
	rowLabel = s.Width(64)
	splitBox = s.Of(s.Height(140), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6), s.Overflow(s.Clip))
	pane     = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(10), s.Gap(6))
	toolbar  = s.Of(s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8))

	// The widgets built on bases: a segmented control, a pill and a select.
	soft     = s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.15)}
	segments = s.Of(s.Direction(s.Horizontal), s.Padding(3), s.Radius(999), s.Background(s.Palette.Surface))
	segment  = s.Of(s.Padding(5, 14), s.Radius(999), s.Cursor(s.CursorPointer),
		s.Checked(s.Background(s.Palette.Background), s.Shadow(soft)))
	pill = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(5, 12), s.Radius(999),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Cursor(s.CursorPointer),
		s.Checked(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.BorderColor(s.Palette.Accent)))
	trigger = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(6, 10), s.Radius(8),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Cursor(s.CursorPointer))
	panel = s.Of(s.Padding(4), s.Radius(10), s.Background(s.Palette.Background), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border), s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.15)}))
	option = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(6, 10), s.Radius(6),
		s.Focused(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText)))
)

func (g *gallery) controls() {
	c := ui.Current()
	card("Choices", func() {
		agree, notify, size := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal("Medium")
		plan, tier := ui.NewSignal(1), ui.NewSignal("Pro")
		toppings := ui.NewSignalFunc([]string{"Cheese"}, slices.Equal[[]string])
		ui.Checkbox(agree, "I agree to the terms")
		ui.Row().Style(row, s.Gap(10)).Children(func() {
			ui.Switch(notify, "").Label("Notifications")
			ui.Text(func() string {
				if notify.Get() {
					return "Notifications on"
				}
				return "Notifications off"
			})
		})
		ui.Segmented(plan, "Free", "Pro", "Team").Label("Plan")
		ui.Row().Style(row, s.Gap(10)).Children(func() {
			ui.Text("Size")
			ui.Select(size, []string{"Small", "Medium", "Large", "Extra large"}).Label("Size")
		})
		ui.Row().Style(row, s.Gap(10)).Children(func() {
			ui.Text("Toppings")
			ui.MultiSelect(toppings, []string{"Cheese", "Mushrooms", "Olives", "Onions", "Peppers"}).
				Label("Toppings").Placeholder("No toppings")
		})
		ui.RadioGroup(func() {
			for _, t := range []string{"Free", "Pro", "Team"} {
				ui.Radio(tier, t, t)
			}
		}).Label("Tier").Style(s.Direction(s.Horizontal), s.Gap(18))
	})
	card("Search and choose", func() {
		search, font, city := ui.NewSignal(""), ui.NewSignal("Helvetica"), ui.NewSignal("")
		tags := ui.NewSignalFunc([]string{"go", "native"}, slices.Equal[[]string])
		ui.SearchField(search).Label("Search").Style(s.Width(220))
		ui.Row().Style(row, s.Gap(10)).Children(func() {
			ui.Combobox(font, []string{"Avenir", "Courier", "Futura", "Georgia", "Gill Sans", "Helvetica", "Menlo", "Optima", "Palatino", "Times"}).
				Label("Font").Style(s.Width(200))
			ui.Autocomplete(city, []string{"Amsterdam", "Berlin", "Lisbon", "London", "Madrid", "Paris", "Prague", "Rome", "Vienna"}).
				Placeholder("City").Label("City").Style(s.Width(200))
		})
		ui.TokenField(tags, []string{"design", "go", "native", "performance", "release", "typescript"}).Label("Tags").
			Style(s.AlignSelf(s.Stretch))
		ui.Text("Type to filter; Up and Down move, Enter chooses. In the tags, Enter or a comma adds a tag, and Backspace takes out the last.").Style(muted)
	})
	card("Shortcuts", func() {
		launcher := ui.NewSignal(ui.KeyShortcut{Mods: ui.Alt, Key: ui.KeySpace})
		palette := ui.NewSignal(ui.KeyShortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyP})
		ui.Row().Style(row, s.Gap(10)).Children(func() {
			ui.Text("Show launcher").Style(s.Width(110))
			ui.ShortcutRecorder(launcher).Label("Show launcher").Style(s.Width(180))
		})
		ui.Row().Style(row, s.Gap(10)).Children(func() {
			ui.Text("Commands").Style(s.Width(110))
			ui.ShortcutRecorder(palette).Label("Commands").Style(s.Width(180))
		})
		ui.Text("Click a field and press a key with a modifier. Escape stops, Backspace clears; the menus' shortcuts are refused.").Style(muted)
	})
	card("Verification code", func() {
		code := ui.NewSignal("")
		ui.OneTimeCodeInput(code).Label("Verification code")
		ui.Text(func() string {
			if c := code.Get(); len(c) == 6 {
				return "Code " + c + " entered."
			}
			return "Type or paste the code: Backspace deletes, the arrows move between the boxes."
		}).Style(muted)
	})
	card("Drag and drop", func() {
		tasks := []galleryTask{{"Write the docs", ui.NewSignal(false)}, {"Fix the layout", ui.NewSignal(false)},
			{"Ship it", ui.NewSignal(false)}, {"Plan the release", ui.NewSignal(true)}}
		ui.Row().Style(twoUp, s.Gap(12)).Children(func() {
			for col, title := range []string{"To do", "Done"} {
				done := col == 1
				over := ui.NewSignal(false)
				ui.Column().Style(s.Dynamic(func() s.Attr {
					if over.Get() {
						return binOver
					}
					return bin
				})).Label(title).
					OnDrop(func(t *galleryTask, _ ui.Point) { t.done.Set(done) }).
					OnDragOver(func(t *galleryTask, on bool) { over.Set(on && t.done.Peek() != done) }).
					Children(func() {
						ui.Text(title).Style(s.FontWeight(s.Semibold))
						for i := range tasks {
							t := &tasks[i]
							ui.Show(func() bool { return t.done.Get() == done }, func() {
								ui.Row().Style(task).Label(t.name).Drag(t).Children(func() { ui.Text(t.name) })
							})
						}
					})
			}
		})
		ui.Text("Drag a task to the other column; Escape gives up.").Style(small)
	})
	card("Groups and paths", func() {
		mail, calendar, messages := ui.NewSignal(true), ui.NewSignal(false), ui.NewSignal(false)
		ui.CheckboxGroup("Notifications", func() {
			ui.Checkbox(mail, "Mail")
			ui.Checkbox(calendar, "Calendar")
			ui.Checkbox(messages, "Messages")
		})
		path := []string{"Macintosh HD", "Users", "ada", "Documents", "Reports"}
		depth := ui.NewSignal(4)
		ui.Breadcrumbs(func() []string { return path[:depth.Get()+1] }, depth.Set).Label("Folder")
		ui.Show(func() bool { return depth.Get() < len(path)-1 }, func() {
			ui.Button(func() string { return "Open " + path[depth.Get()+1] }).OnClick(func() { depth.Update(inc) })
		})
	})
	card("Disclosure", func() {
		advanced, verbose := ui.NewSignal(false), ui.NewSignal(false)
		general, privacy, keyboard, share := ui.NewSignal(true), ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
		ui.Collapsible("Advanced options", advanced, func() {
			ui.Checkbox(verbose, "Verbose logging")
			ui.Text("The content is made as the section opens, and goes as it closes.").Style(muted)
		})
		ui.Accordion(func() {
			ui.AccordionItem("General", general, func() { ui.Text("Startup, appearance and updates.") })
			ui.AccordionItem("Privacy", privacy, func() { ui.Checkbox(share, "Share usage data") })
			ui.AccordionItem("Keyboard", keyboard, func() {
				ui.Text("Up and Down move between the headers, as do Home and End; Enter and Space open and close them.").Style(muted)
			})
		})
	})
	card("Ranges", func() {
		volume, copies, quality := ui.NewSignal(35.0), ui.NewSignal(1.0), ui.NewSignal(75.0)
		width := ui.NewSignal(320.0)
		low, high := ui.NewSignal(100.0), ui.NewSignal(350.0)
		ui.Row().Style(rangeRow).Children(func() {
			ui.Slider(volume, 0, 100).Label("Volume").Style(grow)
			ui.Text(func() string { return fmt.Sprintf("%3.0f%%", volume.Get()) }).Style(value)
		})
		ui.ProgressBar(func() float64 { return volume.Get() / 100 }).Label("Volume")
		ui.Row().Style(rangeRow).Children(func() {
			ui.Text("Copies")
			ui.NumberInput(copies, 1, 99, 1).Label("Copies")
		})
		ui.Row().Style(rangeRow).Children(func() {
			// Dragging the label across changes the width, as in design
			// tools: Shift by ten, Alt finer.
			ui.Text("Width").Style(rowLabel).Scrub(width, 0, 4000, 1)
			ui.NumberInput(width, 0, 4000, 1).Label("Width")
			ui.Text("Drag the label").Style(muted)
		})
		ui.Row().Style(rangeRow).Children(func() {
			ui.Text("Quality").Style(rowLabel)
			ui.StepSlider(quality, 0, 100, 25).Label("Quality").Style(grow)
			ui.Text(func() string { return fmt.Sprintf("%3.0f%%", quality.Get()) }).Style(value)
		})
		ui.Row().Style(rangeRow).Children(func() {
			ui.Text("Price").Style(rowLabel)
			ui.RangeSlider(low, high, 0, 500, 10).Label("Price").Style(grow)
			ui.Text(func() string { return fmt.Sprintf("$%.0f–%.0f", low.Get(), high.Get()) }).Style(s.Width(72), s.TextAlign(s.End))
		})
		ui.Row().Style(rangeRow).Children(func() {
			ui.Text("Syncing").Style(rowLabel)
			ui.ProgressBar(-1.0).Label("Syncing").Style(grow)
		})
	})
	card("Dates, times and colors", func() {
		meeting := ui.NewSignal(time.Date(2026, 10, 15, 14, 30, 0, 0, time.Local))
		due := ui.NewSignal(time.Date(2026, 10, 29, 0, 0, 0, 0, time.Local))
		tint := ui.NewSignal(s.Hex("#2563eb"))
		dueOpen := ui.NewSignal(false)
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(20), s.Align(s.Start)).Children(func() {
			ui.Calendar(meeting).Label("Meeting")
			ui.Column().Style(s.Gap(12)).Children(func() {
				ui.Form(func() {
					ui.Field("Time", func() { ui.TimeInput(meeting) })
					ui.Field("Tint", func() { ui.ColorWell(tint) })
					ui.Field("Due", func() {
						chip := ui.Button(func() string { return due.Get().Format("Jan 2") }).
							OnClick(func() { dueOpen.Set(!dueOpen.Peek()) }).Style(s.AlignSelf(s.Start))
						// Browse pages through the months without choosing,
						// so the popover closes only on a day picked.
						ui.Popover(chip, dueOpen, func(ui.Element) {
							ui.Calendar(due).Browse().OnChoose(func(time.Time) { dueOpen.Set(false) })
						})
					})
				})
				ui.Text(func() string { return meeting.Get().Format("Monday, January 2 at 15:04") }).
					Style(s.Dynamic(func() s.Attr { return s.TextColor(tint.Get()) }))
			})
		})
	})
	card("Date ranges", func() {
		stay := ui.NewSignal(ui.DateRange{Start: time.Date(2026, 10, 29, 0, 0, 0, 0, time.Local), End: time.Date(2026, 11, 3, 0, 0, 0, 0, time.Local)})
		report := ui.NewSignal(ui.DateRange{})
		ui.Column().Style(s.Gap(12), s.Align(s.Start)).Children(func() {
			ui.Field("Report", func() { ui.DateRangeInput(report) })
			ui.RangeCalendar(stay).Months(2).Label("Stay")
			ui.Text(func() string {
				r := stay.Get()
				return fmt.Sprintf("%d nights from %s", int(r.End.Sub(r.Start).Round(time.Hour).Hours()/24), r.Start.Format("Monday, January 2"))
			}).Style(s.TextColor(s.Palette.TextMuted))
		})
	})
	card("Indicators", func() {
		stars, battery := ui.NewSignal(4), ui.NewSignal(35.0)
		ui.Row().Style(rangeRow).Children(func() {
			ui.Spinner().Label("Syncing")
			ui.Text("Syncing…").Style(muted, grow)
			ui.Rating(stars, 5).Label("Rating")
		})
		disk := 412.0
		ui.Textf("Disk: %.0f of 500 GB", disk).Style(small)
		ui.Meter(disk, 0, 500, &ui.MeterLevels{Warning: 400, Critical: 475}).Label("Disk")
		ui.Text(func() string { return fmt.Sprintf("Battery: %.0f%%", battery.Get()) }).Style(small)
		ui.Row().Style(row, s.Gap(10)).Children(func() {
			ui.Meter(battery, 0, 100, &ui.MeterLevels{Warning: 20, Critical: 10}).Label("Battery").Style(grow)
			ui.Stepper(battery, 0, 100, 5).Label("Battery level")
		})
		ui.Row().Style(row).Children(func() {
			for _, name := range []string{"Ada Lovelace", "Grace Hopper", "Alan Turing", "Margaret Hamilton"} {
				ui.Avatar(name, nil).Tooltip(name)
			}
		})
	})
	card("Buttons", func() {
		ui.Row().Style(row).Children(func() {
			ui.PrimaryButton("Save").OnClick(func() { c.Toast("Saved") })
			ui.Button("Cancel")
			ui.Button("Disabled").Disabled(true)
			ui.MenuButton("Export", func(m *ui.Menu) {
				for _, as := range []string{"PDF", "PNG", "SVG"} {
					m.Item("As " + as).OnClick(func() { c.Toast("Exported as " + as) })
				}
			})
			share := ui.SplitButton("Share")
			share.Button.OnClick(func() { c.Toast("Shared") })
			share.Arrow.Menu(func(m *ui.Menu) {
				m.Item("Copy Link").OnClick(func() { c.Toast("Copied the link") })
				m.Item("Share by Email…").OnClick(func() { c.Toast("Shared by email") })
			})
			ui.Link("Open mygo.dev", "https://github.com/egoist/mygo")
		})
		ui.Text("Tab moves the focus; Enter or Space presses the focused button.").Style(muted)
	})
	card("Toolbar", func() {
		bold, italic, underline, inspector := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
		layout := ui.NewSignal(0)
		ui.Toolbar(func() {
			create := ui.SplitButton("New")
			create.Button.OnClick(func() { c.Toast("New document") })
			create.Arrow.PopoverMenuButton(func(m *ui.Menu) {
				for _, from := range []string{"Letter", "Report", "Résumé"} {
					m.Item("New " + from).OnClick(func() { c.Toast("New " + from) })
				}
			})
			ui.Button("Open")
			ui.ToggleGroup(func() {
				ui.Toggle(bold, "Bold")
				ui.Toggle(italic, "Italic")
				ui.Toggle(underline, "Underline")
			}).Label("Style")
			ui.Segmented(layout, "List", "Grid", "Columns").Label("View")
			ui.Spacer()
			ui.Toggle(inspector, "Inspector")
		}).Label("Document").Style(toolbar)
		ui.Text("Tab stops once in the toolbar, and the arrows move between its controls.").Style(muted)
	})
	card("Tabs and panes", func() {
		tab, split := ui.NewSignal(0), ui.NewSignal[float32](160)
		ui.Tabs(tab, "Files", "Search", "History")
		ui.Split(split, func() {
			ui.Column().Style(pane, s.Background(s.Palette.Surface)).Children(func() {
				ui.TabPanels(tab, func() {
					for _, name := range []string{"main.go", "go.mod", "README.md"} {
						ui.Text(name).Style(oneLine)
					}
				}, func() { ui.Text("Results") }, func() {
					ui.Text("Yesterday")
					ui.Text("Last week")
				})
			})
		}, func() {
			ui.Column().Style(pane).Children(func() {
				ui.Text("Drag the divider, double-click it to reset, or focus it and press the arrows.").Style(muted)
			})
		}).Reset(160).Style(splitBox)
	})
	card("Built on bases", func() {
		ui.Text("Bases are the widgets without their look: the pointer, the keys, the focus and accessibility, styled anew.").Style(muted)
		period, pinned, fruit := ui.NewSignal(0), ui.NewSignal(false), ui.NewSignal("Apple")
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(16), s.Wrap(true), s.Align(s.Center)).Children(func() {
			// A segmented control on TabsBase.
			tabs := ui.TabsBase(period)
			tabs.List.Label("Period").Style(segments).Children(func() {
				for _, name := range []string{"Day", "Week", "Month"} {
					tabs.Tab().Label(name).Style(segment).Children(func() { ui.Text(name) })
				}
			})
			// A pill that toggles, on SwitchBase.
			ui.SwitchBase(pinned).Label("Starred").Style(pill).Children(func() {
				ui.Icon(starIcon)
				ui.Text("Starred")
			})
			// A select with check marks, on SelectBase.
			sel := ui.SelectBase(fruit)
			sel.Trigger.Label("Fruit").Style(trigger).Children(func() {
				ui.Text(fruit)
				ui.Icon(chevronIcon).Style(muted)
			})
			sel.Popup(func(p ui.Element) {
				p.Style(panel)
				for _, f := range []string{"Apple", "Banana", "Cherry", "Durian"} {
					sel.Item(f).Label(f).Style(option).Children(func() {
						ui.Icon(checkIcon).Style(s.Dynamic(func() s.Attr { return s.Invisible(fruit.Get() != f) }))
						ui.Text(f)
					})
				}
			})
		})
	})
}
