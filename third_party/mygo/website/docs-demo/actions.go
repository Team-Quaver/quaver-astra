package main

import (
	"fmt"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	demo("button", func() {
		saved, editing := ui.NewSignal(0), ui.NewSignal(true)
		ui.Row().Style(row).Children(func() {
			ui.Button("Cancel").Disabled(func() bool { return !editing.Get() }).OnClick(func() { editing.Set(false) })
			ui.PrimaryButton("").Label("Save").OnClick(func() {
				saved.Update(inc)
				editing.Set(true)
			}).Children(func() {
				ui.Icon(iconSave)
				ui.Text("Save").Style(noWrap)
			})
			ui.Button("").Label("Delete").Tooltip("Delete").OnClick(func() { saved.Set(0) }).
				Children(func() { ui.Icon(iconTrash) })
		})
		status(func() string {
			if !editing.Get() {
				return "Canceled: Save again to edit"
			}
			return fmt.Sprintf("Saved %d times", saved.Get())
		})
	})
}

// Icons of the demos of actions.
var (
	actionsIconDots = icon(`<circle cx="5" cy="12" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/>`)
	actionsIconLock = icon(`<rect x="4" y="11" width="16" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>`)
	actionsIconPin  = icon(`<path d="M12 17v5M9 10.8V4h6v6.8l2 3.2H7z"/>`)
)

func init() {
	demo("link", func() {
		details := ui.NewSignal(false)
		ui.Link("Privacy policy", "https://example.com/privacy")
		ui.RichText(func() {
			ui.Text("Read ")
			ui.Link("the guide", "https://github.com/egoist/mygo/tree/main/docs/ui")
			ui.Text(" to get started.")
		})
		ui.Link(func() string {
			if details.Get() {
				return "Hide details"
			}
			return "Show details"
		}, "").OnClick(func() { details.Set(!details.Peek()) })
		status(func() string {
			if details.Get() {
				return "A link with no URL is a text that is clicked"
			}
			return "Links with URLs open a tab"
		})
	})
}

func init() {
	demo("menu-button", func() {
		sort, last := ui.NewSignal("Name"), ui.NewSignal("")
		ui.Row().Style(row).Children(func() {
			ui.MenuButton("Sort by", func(m *ui.Menu) {
				for _, by := range []string{"Name", "Date", "Size"} {
					m.Item(by).Checked(sort.Peek() == by).OnClick(func() { sort.Set(by); last.Set("") })
				}
			})
			ui.Button("").Label("More").Tooltip("More").Children(func() { ui.Icon(actionsIconDots) }).Menu(func(m *ui.Menu) {
				m.Item("Duplicate").OnClick(func() { last.Set("Duplicate") })
				m.Item("Delete").OnClick(func() { last.Set("Delete") })
			})
		})
		status(func() string {
			if l := last.Get(); l != "" {
				return "Chose " + l
			}
			return "Sorted by " + sort.Get()
		})
	})
}

func init() {
	demo("split-button", func() {
		last, dirty := ui.NewSignal(""), ui.NewSignal(true)
		ui.Row().Style(row).Children(func() {
			save := ui.SplitButton("Save")
			save.Button.Disabled(func() bool { return !dirty.Get() }).OnClick(func() { last.Set("Saved"); dirty.Set(false) })
			save.Arrow.Menu(func(m *ui.Menu) {
				m.Item("Save As…").OnClick(func() { last.Set("Saved as…") })
				m.Item("Save a Copy…").OnClick(func() { last.Set("Saved a copy") })
				m.Item("Revert").Disabled(!dirty.Peek()).OnClick(func() { last.Set("Reverted"); dirty.Set(false) })
			})
			run := ui.PrimarySplitButton("Run")
			run.Button.OnClick(func() { last.Set("Ran Debug"); dirty.Set(true) })
			run.Arrow.PopoverMenuButton(func(m *ui.Menu) {
				for _, target := range []string{"Debug", "Release", "Tests"} {
					m.Item("Run " + target).OnClick(func() { last.Set("Ran " + target); dirty.Set(true) })
				}
			})
		})
		status(func() string {
			if l := last.Get(); l != "" {
				return l
			}
			return "Save, or a choice of the arrows' menus"
		})
	})
}

// actionsNote is a note of the context menu's demo.
type actionsNote struct {
	name, folder   string
	pinned, locked bool
}

func actionsNotes() []actionsNote {
	return []actionsNote{
		{name: "Groceries", folder: "Personal", pinned: true},
		{name: "Meeting notes", folder: "Work"},
		{name: "Passwords", folder: "Personal", locked: true},
	}
}

var (
	notesBox = s.Of(s.Width(320), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8), s.Padding(4))
	noteRow  = s.Of(s.Direction(s.Horizontal), s.Height(32), s.Padding(0, 10), s.Gap(8), s.Radius(6), s.Align(s.Center),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	noteName   = s.Of(s.Grow(1), s.NoWrap(true))
	noteFolder = s.Of(s.NoWrap(true), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
)

func init() {
	folders := []string{"Personal", "Work", "Archive"}
	demo("context-menu", func() {
		// The notes are a store: a note's row is kept as the note changes,
		// and only what shows the part that changed is updated.
		notes := ui.NewStore(actionsNotes())
		last := ui.NewSignal("Right-click a note for its menu")
		keyOf := func(n actionsNote) string { return n.name }
		ui.Show(func() bool { return len(notes.Get()) == 0 }, func() {
			ui.Button("Restore the notes").OnClick(func() {
				notes.Set(actionsNotes())
				last.Set("Restored the notes")
			})
		}, func() {
			ui.Column().Style(notesBox).Children(func() {
				ui.ForStore(notes, keyOf, func(note *ui.Store[actionsNote]) {
					name := note.Peek().name // the key: it stays
					ui.Row().Style(noteRow).Label(name).ContextMenu(func(m *ui.Menu) {
						now := note.Peek() // the menu is built as it opens
						m.Item("Rename").Shortcut(0, ui.KeyF2).OnClick(func() { last.Set("Chose Rename for " + name) })
						m.Item("Pinned").Checked(now.pinned).OnClick(func() {
							note.Update(func(n *actionsNote) { n.pinned = !n.pinned })
							if now.pinned {
								last.Set("Unpinned " + name)
							} else {
								last.Set("Pinned " + name)
							}
						})
						m.Submenu("Move to", func(m *ui.Menu) {
							for _, f := range folders {
								m.Item(f).Checked(f == now.folder).OnClick(func() {
									note.Update(func(n *actionsNote) { n.folder = f })
									last.Set("Moved " + name + " to " + f)
								})
							}
						})
						m.Separator()
						m.Item("Delete").Disabled(now.locked).OnClick(func() {
							notes.Update(func(ns *[]actionsNote) {
								*ns = slices.DeleteFunc(*ns, func(n actionsNote) bool { return n.name == name })
							})
							last.Set("Deleted " + name)
						})
					}).Children(func() {
						ui.Icon(iconFile)
						ui.Text(name).Style(noteName)
						ui.Show(note.Select(func(n *actionsNote) bool { return n.locked }), func() {
							ui.Icon(actionsIconLock).Style(muted)
						})
						ui.Show(note.Select(func(n *actionsNote) bool { return n.pinned }), func() {
							ui.Icon(actionsIconPin).Style(s.TextColor(s.Palette.Accent))
						})
						ui.Text(note.Select(func(n *actionsNote) string { return n.folder })).Style(noteFolder)
					})
				})
			})
		})
		status(last)
	})
}

// actionsIconUnderline is the toggle demo's underline.
var (
	actionsIconList = icon(`<path d="M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01"/>`)
	actionsIconGrid = icon(`<rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/><rect x="14" y="14" width="7" height="7" rx="1"/>`)
)

var actionsIconUnderline = icon(`<path d="M6 4v6a6 6 0 0 0 12 0V4M4 20h16"/>`)

func init() {
	demo("toggle", func() {
		inspector, bold, italic, underline := ui.NewSignal(false), ui.NewSignal(true), ui.NewSignal(false), ui.NewSignal(false)
		ui.Row().Style(row, s.Gap(12)).Children(func() {
			ui.Toggle(inspector, "Inspector")
			ui.ToggleGroup(func() {
				for _, t := range []struct {
					on   *ui.Signal[bool]
					name string
					icon *ui.SVG
				}{{bold, "Bold", iconBold}, {italic, "Italic", iconItalic}, {underline, "Underline", actionsIconUnderline}} {
					ui.Toggle(t.on, "").Label(t.name).Tooltip(t.name).Children(func() { ui.Icon(t.icon).Style(icon16) })
				}
			}).Label("Style")
		})
		ui.Text("The quick brown fox").Style(s.Dynamic(func() s.Attr {
			st := s.FontSize(18)
			if bold.Get() {
				st = s.Of(st, s.FontWeight(s.Bold))
			}
			if italic.Get() {
				st = s.Of(st, s.Italic(true))
			}
			if underline.Get() {
				st = s.Of(st, s.Underline(true))
			}
			return st
		}))
		status(func() string {
			if inspector.Get() {
				return "Inspector shown"
			}
			return "Inspector hidden"
		})
	})
}

var (
	files     = []string{"Notes", "Photos", "Music", "Drafts"}
	listBox   = s.Of(s.Width(260), s.Height(116), s.Gap(2))
	listItem  = s.Of(s.Direction(s.Horizontal), s.Height(26), s.Padding(0, 8), s.Gap(8), s.Radius(6), s.Align(s.Center), s.Background(s.Palette.Surface))
	gridBox   = s.Of(s.Direction(s.Horizontal), s.Width(260), s.Height(116), s.Gap(8), s.Align(s.Start))
	gridItem  = s.Of(s.Width(59), s.Height(72), s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Radius(8), s.Background(s.Palette.Surface))
	gridLabel = s.Of(s.NoWrap(true), s.FontSize(12))
)

func init() {
	demo("segmented", func() {
		view := ui.NewSignal(0)
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(12)).Children(func() {
			ui.Segmented(view, "List", "Grid").Label("View")
			// The same choice, in icons of your own look.
			seg := ui.SegmentedBase(view)
			seg.Group.Label("View").Style(s.Direction(s.Horizontal), s.Padding(3), s.Radius(8), s.Background(s.Palette.Surface))
			seg.Group.Children(func() {
				for i, ic := range []*ui.SVG{actionsIconList, actionsIconGrid} {
					seg.Segment().Label([]string{"List", "Grid"}[i]).
						Style(s.Padding(4, 10), s.Radius(6), s.Checked(s.Background(s.Palette.Background))).
						Children(func() { ui.Icon(ic) })
				}
			})
		})
		ui.TabPanels(view, func() {
			ui.Column().Style(listBox).Children(func() {
				for _, name := range files {
					ui.Row().Style(listItem).Children(func() {
						ui.Icon(iconFolder)
						ui.Text(name).Style(noWrap)
					})
				}
			})
		}, func() {
			ui.Row().Style(gridBox).Children(func() {
				for _, name := range files {
					ui.Column().Style(gridItem).Children(func() {
						ui.Icon(iconFolder)
						ui.Text(name).Style(gridLabel)
					})
				}
			})
		})
	})
}

var (
	toolbarBox = s.Of(s.Width(460), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8), s.Overflow(s.Clip))
	chapter    = s.Of(s.Padding(12, 16), s.Gap(8))
)

func init() {
	demo("toolbar", func() {
		router := ui.NewRouter("/1")
		bold, italic, shared := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(0)
		ui.Column().Style(toolbarBox).Children(func() {
			ui.Toolbar(func() {
				ui.BackButton(router)
				ui.ForwardButton(router)
				ui.ToggleGroup(func() {
					ui.Toggle(bold, "Bold")
					ui.Toggle(italic, "Italic")
				})
				ui.Spacer()
				ui.Button("Share").OnClick(func() { shared.Update(inc) })
			}).Label("Format")
			ui.Divider()
			router.View(func(r *ui.Route) {
				if !r.Match("/{n}") {
					return
				}
				n, _ := strconv.Atoi(r.Param("n"))
				ui.Column().Style(chapter).Children(func() {
					ui.Textf("Chapter %d: the fox jumps over the lazy dog.", n).Style(s.Dynamic(func() s.Attr {
						st := s.Attr{}
						if bold.Get() {
							st = s.Of(st, s.FontWeight(s.Bold))
						}
						st = s.Of(st, s.Italic(italic.Get()))
						return st
					}))
					ui.Link("Next chapter", strconv.Itoa(n+1))
				})
			}).Style(s.Height(72))
		})
		status(func() string {
			if n := shared.Get(); n > 0 {
				return fmt.Sprintf("Shared %d times", n)
			}
			return "Next chapter, then Back"
		})
	})
}
