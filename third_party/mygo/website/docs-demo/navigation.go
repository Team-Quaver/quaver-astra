package main

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Icons of the navigation demos.
var (
	navInbox = icon(`<path d="M22 12h-6l-2 3h-4l-2-3H2"/><path d="M5.5 5.1 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.5-6.9A2 2 0 0 0 16.8 4H7.2a2 2 0 0 0-1.7 1.1z"/>`)
	navSent  = icon(`<path d="m22 2-7 20-4-9-9-4z"/><path d="M22 2 11 13"/>`)
	navDraft = icon(`<path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z"/>`)
	navTag   = icon(`<path d="M12.6 2.6A2 2 0 0 0 11.2 2H4a2 2 0 0 0-2 2v7.2a2 2 0 0 0 .6 1.4l8.7 8.7a2.4 2.4 0 0 0 3.4 0l6.6-6.6a2.4 2.4 0 0 0 0-3.4z"/><circle cx="7.5" cy="7.5" r=".5"/>`)
)

var (
	// navFrame is a bordered box taking the preview's width, which holds
	// a demo's window-like part: a sidebar and its page, a router's pages.
	navFrame   = s.Of(s.AlignSelf(s.Stretch), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10), s.Overflow(s.Clip))
	tabsBox    = s.Of(s.AlignSelf(s.Stretch), s.Gap(12))
	tabPanel   = s.Of(s.Gap(10), s.Padding(0, 4), s.Height(64))
	mailPage   = s.Of(s.Grow(1), s.Padding(16), s.Gap(8), s.Align(s.Start), s.Background(s.Palette.Background))
	pageTitle  = s.Of(s.FontSize(16), s.FontWeight(s.Bold))
	folderRow  = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.Center))
	routerPage = s.Of(s.Grow(1), s.Padding(16), s.Gap(10), s.Background(s.Palette.Background))
	navBar     = s.Padding(6, 8)
)

func init() {
	demo("tabs", func() {
		tab := ui.NewSignal(0)
		notify, sounds := ui.NewSignal(true), ui.NewSignal(false)
		dark, compact := ui.NewSignal(false), ui.NewSignal(true)
		logging := ui.NewSignal(false)
		ui.Column().Style(tabsBox).Children(func() {
			ui.Tabs(tab, "General", "Appearance", "Advanced")
			ui.TabPanels(tab, func() {
				ui.Checkbox(notify, "Show notifications")
				ui.Checkbox(sounds, "Play sounds")
			}, func() {
				ui.Checkbox(dark, "Dark sidebar")
				ui.Checkbox(compact, "Compact rows")
			}, func() {
				ui.Checkbox(logging, "Write a debug log")
				status("Changes apply after a restart")
			}).Style(tabPanel)
		})
	})

	names := map[string]string{"inbox": "Inbox", "drafts": "Drafts", "sent": "Sent", "work": "Work", "family": "Family"}
	demo("sidebar", func() {
		mailbox, mailboxesShown, unread := ui.NewSignal("inbox"), ui.NewSignal(true), ui.NewSignal(3)
		ui.Row().Style(navFrame, s.Direction(s.Horizontal), s.Height(240), s.Align(s.Stretch)).Children(func() {
			ui.Sidebar(mailbox, func() {
				ui.SidebarSection("Mailboxes", mailboxesShown, func() {
					ui.SidebarItem("inbox", navInbox, "Inbox").Children(func() {
						ui.Show(func() bool { return unread.Get() > 0 }, func() {
							ui.Badge(func() string { return fmt.Sprint(unread.Get()) })
						})
					})
					ui.SidebarItem("drafts", navDraft, "Drafts")
					ui.SidebarItem("sent", navSent, "Sent")
				})
				ui.SidebarSection("Tags", nil, func() {
					ui.SidebarItem("work", navTag, "Work")
					ui.SidebarItem("family", navTag, "Family")
				})
			}).Label("Mailboxes").Style(s.Width(200))
			ui.Column().Style(mailPage).Children(func() {
				ui.Text(func() string { return names[mailbox.Get()] }).Style(pageTitle)
				ui.Dynamic(func() {
					switch {
					case mailbox.Get() != "inbox":
						status("No messages")
					case unread.Get() > 0:
						status(fmt.Sprintf("%d unread messages", unread.Get()))
						ui.Button("Mark all as read").OnClick(func() { unread.Set(0) })
					default:
						status("No unread messages")
					}
				})
			})
		})
	})

	folders := map[string][]string{
		"Macintosh HD": {"Applications", "Library", "Users"},
		"Users":        {"ada", "Shared"},
		"ada":          {"Desktop", "Documents", "Downloads"},
		"Documents":    {"Notes", "Projects"},
		"Projects":     {"MyGo", "Website"},
	}
	demo("breadcrumbs", func() {
		path := ui.NewSignalFunc([]string{"Macintosh HD", "Users", "ada", "Documents"}, slices.Equal)
		ui.Breadcrumbs(path, func(i int) { path.Set(slices.Clone(path.Peek()[:i+1])) }).Label("Path")
		ui.Row().Style(folderRow).Children(func() {
			ui.Dynamic(func() {
				p := path.Get()
				subfolders := folders[p[len(p)-1]]
				for _, name := range subfolders {
					ui.Button("").Label(name).OnClick(func() {
						path.Set(append(slices.Clone(path.Peek()), name))
					}).Children(func() {
						ui.Icon(iconFolder)
						ui.Text(name).Style(noWrap)
					})
				}
				if len(subfolders) == 0 {
					status("No folders")
				}
			})
		})
		status(func() string { return "/" + strings.Join(path.Get()[1:], "/") })
	})

	demo("history-buttons", func() {
		router := ui.NewRouter("/")
		ui.Column().Style(navFrame, s.Height(200)).Children(func() {
			ui.Toolbar(func() {
				ui.BackButton(router)
				ui.ForwardButton(router)
				ui.Text(router.Title).Style(bold)
			}).Style(navBar)
			ui.Divider()
			router.View(func(r *ui.Route) {
				ui.Column().Style(routerPage).Children(func() {
					switch {
					case r.Match("/"):
						r.Title("Home")
						status("Open a page, then go back and forward")
						ui.Link("Notes", "/notes")
						ui.Link("Files", "/files")
					case r.Match("/notes"):
						r.Title("Notes")
						ui.Link("Groceries", "/notes/groceries")
						ui.Link("Ideas", "/notes/ideas")
					case r.Match("/notes/{id}"):
						r.Title("Note")
						ui.Text("The note “" + r.Param("id") + "”")
					case r.Match("/files"):
						r.Title("Files")
						ui.Link("Report.pdf", "/files/report")
					default:
						r.Title("File")
						ui.Text("A file")
					}
				})
			})
		})
	})
}
