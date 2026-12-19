package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Icons of the containers' demos.
var (
	containersTerm    = icon(`<path d="m4 17 6-6-6-6M12 19h8"/>`)
	containersChevron = icon(`<path d="m9 18 6-6-6-6"/>`)
)

var (
	logBox  = s.Of(s.AlignSelf(s.Stretch), s.Height(150), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8))
	logBody = s.Of(s.Padding(10, 12), s.Gap(4))
	mono    = s.Of(s.Font("monospace"), s.FontSize(12))
)

func init() {
	containersScroll()
	containersGrid()
	containersSplit()
	containersCollapsible()
	containersAccordion()
	containersForm()
}

// containersScroll is a log whose new lines scroll into view.
func containersScroll() {
	demo("scroll", func() {
		c := ui.Current()
		var start []string
		for i := range 12 {
			start = append(start, fmt.Sprintf("Built package %d of 12", i+1))
		}
		lines := ui.NewSignalFunc(start, nil)
		var body ui.Element
		end := func() { body.Reveal(ui.Rect{Y: body.Bounds().H - 1, H: 1}) }
		ui.Row().Style(row).Children(func() {
			ui.Button("Add a line").OnClick(func() {
				ls := lines.Peek()
				lines.Set(append(ls[:len(ls):len(ls)], fmt.Sprintf("Line %d", len(ls)+1)))
				// Once laid out, the new line comes into view.
				c.After(0, end)
			})
			ui.Button("Top").OnClick(func() { body.Reveal(ui.Rect{H: 1}) })
			ui.Button("End").OnClick(end)
		})
		ui.ScrollView().Style(logBox).Label("Log").Children(func() {
			body = ui.Column().Style(logBody).Children(func() {
				ui.For(lines, func(s string) string { return s }, func(line string) {
					ui.Text(line).Style(mono)
				})
			})
		})
		status(func() string { return fmt.Sprintf("%d lines: new ones scroll into view", len(lines.Get())) })
	})
}

var (
	splitBox  = s.Of(framed, s.Height(200))
	sideList  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(8), s.Gap(2), s.Background(s.Palette.Surface))
	sideFile  = s.Of(s.Direction(s.Horizontal), s.Gap(6), s.Padding(5, 8), s.Radius(6), s.Align(s.Center), s.Cursor(s.CursorPointer))
	sideOpen  = s.Of(sideFile, s.Background(s.Palette.Selection))
	editorBox = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Gap(6))
	console   = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Start), s.Padding(10, 12), s.Gap(6), s.Background(s.Palette.Surface))
	fillBoth  = s.Of(s.Width(s.Fill), s.Height(s.Fill))
)

// containersTiles are the colors of the grid demo's tiles.
var containersTiles = []string{"#f97316", "#eab308", "#22c55e", "#14b8a6", "#3b82f6", "#8b5cf6", "#ec4899", "#ef4444"}

var (
	gridDemo  = s.Of(s.Direction(s.Horizontal), s.Gap(32), s.Align(s.Start))
	gridLeft  = s.Of(s.Width(260), s.Gap(10))
	gridTile  = s.Of(s.Height(36), s.Radius(8), s.Align(s.Center), s.Justify(s.Center))
	tileText  = s.Of(s.FontWeight(s.Bold), s.TextColor(s.RGB(255, 255, 255)))
	formGrid  = s.Of(s.Width(300), s.Columns(s.Tracks(s.FitContent(), s.Fr(1))), s.GapX(16), s.GapY(8), s.Align(s.Center))
	formTitle = s.Of(s.FontWeight(s.Bold), s.ColumnSpan(-1))
)

// containersGrid is a grid of tiles whose columns change, beside a form
// laid out in a grid of labels and fields.
func containersGrid() {
	demo("grid", func() {
		tiles, columns := ui.NewSignal(6), ui.NewSignal(3)
		email, bio := ui.NewSignal("ada@example.com"), ui.NewSignal("")
		ui.Row().Style(gridDemo).Children(func() {
			ui.Column().Style(gridLeft).Children(func() {
				ui.Box().Style(s.Dynamic(func() s.Attr {
					return s.Of(s.Columns(s.Repeat(columns.Get(), s.Fr(1))), s.Gap(8))
				})).Children(func() {
					ui.For(func() []int {
						out := make([]int, tiles.Get())
						for i := range out {
							out[i] = i
						}
						return out
					}, func(i int) int { return i }, func(i int) {
						bg := s.Background(s.Hex(containersTiles[i%len(containersTiles)]))
						ui.Column().Style(gridTile, bg).Children(func() {
							ui.Text(fmt.Sprint(i + 1)).Style(tileText)
						})
					})
				})
				ui.Row().Style(row).Children(func() {
					ui.Button("Add").Disabled(func() bool { return tiles.Get() >= 8 }).OnClick(func() { tiles.Update(func(n int) int { return n + 1 }) })
					ui.Button("Remove").Disabled(func() bool { return tiles.Get() <= 1 }).OnClick(func() { tiles.Update(func(n int) int { return n - 1 }) })
					ui.Button(func() string { return fmt.Sprintf("Columns: %d", columns.Get()) }).
						OnClick(func() { columns.Update(func(n int) int { return 2 + (n-1)%3 }) })
				})
			})
			ui.Box().Style(formGrid).Children(func() {
				ui.Text("Profile").Style(formTitle)
				ui.Text("Email").Style(muted)
				ui.TextInput(email).Label("Email")
				ui.Text("Bio").Style(muted)
				ui.TextArea(bio).Placeholder("A line or two").Label("Bio")
			})
		})
	})
}

// containersSplit is a sidebar beside an editor above a console.
func containersSplit() {
	files := []string{"main.go", "app.go", "view.go", "go.mod"}
	demo("split", func() {
		sidebar, editor := ui.NewSignal[float32](180), ui.NewSignal[float32](120)
		open := ui.NewSignal(0)
		ui.Split(sidebar, func() {
			ui.Column().Style(sideList).Children(func() {
				for i, name := range files {
					ui.Row().Style(s.Dynamic(func() s.Attr {
						if open.Get() == i {
							return sideOpen
						}
						return sideFile
					})).Label(name).OnClick(func() { open.Set(i) }).Children(func() {
						ui.Icon(iconFile)
						ui.Text(name).Style(noWrap)
					})
				}
			})
		}, func() {
			ui.SplitVertical(editor, func() {
				ui.Column().Style(editorBox).Children(func() {
					ui.Text(func() string { return files[open.Get()] }).Style(bold)
					ui.Text("package main\n\nfunc main() {}").Style(mono, muted)
				})
			}, func() {
				ui.Row().Style(console).Children(func() {
					ui.Icon(containersTerm).Style(muted)
					ui.Text("go run .").Style(mono)
				})
			}).Reset(120).Style(fillBoth)
		}).Reset(180).Style(splitBox)
		status(func() string {
			return fmt.Sprintf("Sidebar %.0f DIPs wide, editor %.0f DIPs high · double-click to reset", sidebar.Get(), editor.Get())
		})
	})
}

// containersCollapsible shows a disclosure.
func containersCollapsible() {
	demo("collapsible", func() {
		advanced, verbose, experimental := ui.NewSignal(true), ui.NewSignal(false), ui.NewSignal(true)
		details := ui.NewSignal(false)
		ui.Column().Style(s.Width(320), s.Gap(10)).Children(func() {
			ui.Collapsible("Advanced", advanced, func() {
				ui.Checkbox(verbose, "Verbose logging")
				ui.Checkbox(experimental, "Experimental features")
			})
			p := ui.CollapsibleBase(details)
			p.Trigger.Label("Details").Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.AlignSelf(s.Start)).Children(func() {
				ui.Icon(containersChevron).Style(s.Dynamic(func() s.Attr {
					if details.Get() {
						return s.Of(s.Scale(1), s.Rotate(90))
					}
					return s.Attr{}
				}))
				ui.Text("Details")
			})
			p.Panel(func(panel ui.Element) {
				ui.Text("CollapsibleBase shows its panel while open, for a look of your own.").
					Style(s.TextColor(s.Palette.TextMuted), s.Padding(4, 0, 0, 22))
			})
		})
	})
}

// containersAccordion keeps one section open at a time.
func containersAccordion() {
	demo("accordion", func() {
		name := ui.NewSignal("Ada's Mac")
		sync, analytics, crashes, beta := ui.NewSignal(true), ui.NewSignal(false), ui.NewSignal(true), ui.NewSignal(false)
		sections := []struct {
			title string
			open  *ui.Signal[bool]
			build func()
		}{
			{"General", ui.NewSignal(true), func() {
				ui.Field("Device name", func() { ui.TextInput(name) })
				ui.Checkbox(sync, "Sync settings")
			}},
			{"Privacy", ui.NewSignal(false), func() {
				ui.Checkbox(analytics, "Share analytics")
				ui.Checkbox(crashes, "Send crash reports")
			}},
			{"Advanced", ui.NewSignal(false), func() {
				ui.Checkbox(beta, "Join the beta channel")
			}},
		}
		// Opening a section closes the others.
		for i, s := range sections {
			ui.Watch(s.open.Get, func(open, _ bool) {
				if open {
					for j, o := range sections {
						if j != i {
							o.open.Set(false)
						}
					}
				}
			})
		}
		ui.Accordion(func() {
			for _, s := range sections {
				ui.AccordionItem(s.title, s.open, s.build)
			}
		}).Style(s.Width(380))
		status(func() string {
			for _, s := range sections {
				if s.open.Get() {
					return s.title + " open: opening another closes it"
				}
			}
			return "Every section closed"
		})
	})
}

// containersForm is a form whose labels line up, with a description, an
// error as the email is typed, and a fieldset.
func containersForm() {
	demo("form", func() {
		name, email, plan := ui.NewSignal("Ada Lovelace"), ui.NewSignal("ada"), ui.NewSignal("Pro")
		mail, sound := ui.NewSignal(true), ui.NewSignal(false)
		invalid := ui.NewMemo(func() string {
			if v := email.Get(); v != "" && !strings.Contains(v, "@") {
				return "Enter an email address."
			}
			return ""
		})
		ui.Form(func() {
			ui.Field("Name", func() { ui.TextInput(name) })
			ui.Field("Email", func() { ui.TextInput(email) }).Description("For receipts.").Error(invalid)
			ui.Field("Plan", func() { ui.Select(plan, []string{"Free", "Pro", "Team"}) })
			ui.Fieldset("Notifications", func() {
				ui.Field("Email", func() { ui.Checkbox(mail, "Weekly summary") })
				ui.Field("Sound", func() { ui.Switch(sound, "") })
			})
		}).Style(s.Width(400))
	})
}
