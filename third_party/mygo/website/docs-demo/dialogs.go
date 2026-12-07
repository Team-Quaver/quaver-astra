package main

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Icons of the dialogs' demos.
var (
	dialogsShare    = icon(`<circle cx="18" cy="5" r="3"/><circle cx="6" cy="12" r="3"/><circle cx="18" cy="19" r="3"/><path d="m8.6 13.5 6.8 4M15.4 6.5l-6.8 4"/>`)
	dialogsBookmark = icon(`<path d="m19 21-7-4-7 4V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2z"/>`)
	dialogsRuler    = icon(`<path d="M21.3 15.3 8.7 2.7a1 1 0 0 0-1.4 0L2.7 7.3a1 1 0 0 0 0 1.4l12.6 12.6a1 1 0 0 0 1.4 0l4.6-4.6a1 1 0 0 0 0-1.4z"/><path d="m7.5 10.5 2-2M10.5 13.5l2-2M13.5 16.5l2-2"/>`)
)

var (
	dialogButtons = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.End))
	dims          = s.Of(s.Width(240), s.Gap(12), s.Padding(4))
	dimRow        = s.Of(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center))
	dimLabel      = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(48))
	dimValue      = s.Of(s.FontSize(12), s.Width(28))
	popoverStage  = s.Of(s.Direction(s.Horizontal), s.Grow(1), s.AlignSelf(s.Stretch), s.Align(s.Start), s.Gap(24))
	layerStage    = s.Of(s.Grow(1), s.AlignSelf(s.Stretch), s.Align(s.Center), s.Justify(s.Center))
	layer         = s.Of(s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.FontSize(12))
	top           = s.Of(s.Grow(1), s.Align(s.Center), s.Gap(12))
)

func init() {
	demo("dialog", func() {
		name, renaming, draft := ui.NewSignal("Notes"), ui.NewSignal(false), ui.NewSignal("")
		rename := func() {
			name.Set(draft.Peek())
			renaming.Set(false)
		}
		ui.Button("Rename…").OnClick(func() {
			draft.Set(name.Peek())
			renaming.Set(true)
		})
		ui.Dialog(renaming, func(panel ui.Element) {
			ui.Text("Rename").Style(bold)
			ui.TextInput(draft).OnSubmit(rename).Label("Name").Focus()
			ui.Row().Style(dialogButtons).Children(func() {
				ui.Button("Cancel").OnClick(func() { renaming.Set(false) })
				ui.PrimaryButton("Rename").OnClick(rename)
			})
		})
		status(func() string { return "The folder is “" + name.Get() + "”" })
	})

	// The page's first example; the gallery shows a destructive one.
	demo("alert-dialog", func() {
		asking, trashed, canceled := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
		ui.Show(trashed, func() {
			ui.Button("Put Back").OnClick(func() { trashed.Set(false) })
		}, func() {
			ui.Button("Move to Trash").OnClick(func() {
				asking.Set(true)
				canceled.Set(true) // unless a button says otherwise
			})
		})
		ui.AlertDialog(asking, "Move “Notes” to the Trash?", "You can put it back from the Trash.",
			ui.AlertButton{Label: "Cancel"},
			ui.AlertButton{Label: "Move to Trash", OnClick: func() { trashed.Set(true); canceled.Set(false) }})
		status(func() string {
			switch {
			case trashed.Get():
				return "Moved “Notes” to the Trash"
			case canceled.Get() && !asking.Get():
				return "Canceled"
			}
			return ""
		})
	})

	// The popover starts open, so that the page shows its panel: the
	// dimensions of a layer, which the layer beside follows.
	demo("popover", func() {
		open := ui.NewSignal(true)
		width, height, radius := ui.NewSignal(160.0), ui.NewSignal(96.0), ui.NewSignal(12.0)
		ui.Row().Style(popoverStage).Children(func() {
			var b ui.Element
			b = ui.Button("").Label("Dimensions").OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
				ui.Icon(dialogsRuler)
				ui.Text("Dimensions").Style(noWrap)
			})
			ui.Popover(b, open, func(panel ui.Element) {
				ui.Column().Style(dims).Children(func() {
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text("Dimensions").Style(bold)
						ui.Text("Set the size of the layer.").Style(small)
					})
					field := func(label string, value *ui.Signal[float64], lo, hi float64) {
						ui.Row().Style(dimRow).Children(func() {
							ui.Text(label).Style(dimLabel)
							ui.Slider(value, lo, hi).Label(label).Style(grow)
							ui.Text(func() string { return fmt.Sprintf("%.0f", value.Get()) }).Style(dimValue)
						})
					}
					field("Width", width, 40, 260)
					field("Height", height, 30, 150)
					field("Radius", radius, 0, 48)
				})
			})
			ui.Column().Style(layerStage).Children(func() {
				ui.Column().Style(s.Dynamic(func() s.Attr {
					return s.Of(layer, s.Width(s.Length(width.Get())), s.Height(s.Length(height.Get())), s.Radius(float32(radius.Get())))
				})).Children(func() {
					ui.Text(func() string { return fmt.Sprintf("%.0f × %.0f", width.Get(), height.Get()) })
				})
			})
		})
	})

	// The card starts open, so that the page shows it: a mention in a
	// message, previewing who it names.
	demo("preview-card", func() {
		open, followed, opened := ui.NewSignal(true), ui.NewSignal(false), ui.NewSignal(false)
		ui.Column().Style(top).Children(func() {
			status(func() string {
				switch {
				case opened.Get():
					return "Opened Ada's profile"
				case followed.Get():
					return "Following @ada"
				}
				return "Rest the pointer on @ada"
			})
			ui.RichText(func() {
				ui.Text("Thanks to ")
				ada := ui.Link("@ada", "").OnClick(func() { opened.Set(true) })
				ui.PreviewCard(ada, func(panel ui.Element) {
					panel.Style(s.Width(260))
					ui.Row().Style(row).Children(func() {
						ui.Avatar("Ada Lovelace", nil)
						ui.Column().Style(s.Gap(2), grow).Children(func() {
							ui.Text("Ada Lovelace").Style(bold)
							ui.Text("@ada · London").Style(small)
						})
						ui.Button(func() string {
							if followed.Get() {
								return "Following"
							}
							return "Follow"
						}).OnClick(func() { followed.Set(!followed.Peek()) })
					})
					ui.Text("Writes the notes on the Analytical Engine, and the first program for it.")
				}, ui.PreviewCardOptions{Open: open})
				ui.Text(" for reviewing the notes.")
			})
		})
	})

	demo("tooltip", func() {
		tipped := ui.NewSignal("")
		ui.Row().Style(row).Children(func() {
			ui.Button("").Label("Share").Tooltip("Share with others").OnClick(func() { tipped.Set("Shared") }).
				Children(func() { ui.Icon(dialogsShare) })
			ui.Button("").Label("Bookmark").Tooltip("Add a bookmark").Children(func() { ui.Icon(dialogsBookmark) })
			ui.Button("").Label("Settings").Tooltip("Settings").Children(func() { ui.Icon(iconGear) })
			ui.Button("").Label("Save").Tooltip("Save the note  " + ui.ShortcutText(ui.Cmd, ui.KeyS)).
				OnClick(func() { tipped.Set("Saved") }).Children(func() { ui.Icon(iconSave) })
		})
		status(func() string {
			if t := tipped.Get(); t != "" {
				return t
			}
			return "Rest the pointer on a button"
		})
	})

	demo("toast", func() {
		c := ui.Current()
		notes, uploading := ui.NewSignal(3), ui.NewSignal("")
		ui.Column().Style(top).Children(func() {
			ui.Row().Style(row).Children(func() {
				ui.Button("Save").OnClick(func() { c.Toast("Saved") })
				ui.Button("Delete a note").Disabled(func() bool { return notes.Get() == 0 }).OnClick(func() {
					notes.Update(func(n int) int { return n - 1 })
					c.ToastAction("Note deleted", "Undo", func() { notes.Update(inc) })
				})
				ui.Show(func() bool { return uploading.Get() == "" }, func() {
					ui.Button("Upload").OnClick(func() {
						uploading.Set(c.AddToast(ui.Toast{Title: "Uploading", Description: "report.pdf", Timeout: -1}))
					})
				}, func() {
					ui.PrimaryButton("Finish upload").OnClick(func() {
						c.CloseToast(uploading.Peek())
						uploading.Set("")
						c.Toast("Uploaded report.pdf")
					})
				})
			})
			status(func() string { return fmt.Sprintf("%d notes", notes.Get()) })
		})
	})
}
