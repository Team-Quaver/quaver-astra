# Sidebar

<!-- preview sidebar 280 -->

`ui.Sidebar` is a source list, as the sidebars of Finder and Mail: items
with icons, grouped in sections whose titles hide and show them, writing
the chosen item's ID to a `*ui.Signal[string]`. It scrolls when its items
do not fit. Give it a width with `Style`:

```go
mailbox := ui.NewSignal("inbox")
mailboxesShown := ui.NewSignal(true)
unread := ui.NewSignal(3)

ui.Sidebar(mailbox, func() {
	ui.SidebarSection("Mailboxes", mailboxesShown, func() {
		ui.SidebarItem("inbox", inboxIcon, "Inbox").Children(func() {
			ui.Show(func() bool { return unread.Get() > 0 }, func() {
				ui.Badge(func() string { return fmt.Sprint(unread.Get()) })
			})
		})
		ui.SidebarItem("sent", sentIcon, "Sent")
	})
	ui.SidebarSection("Tags", nil, func() {
		ui.SidebarItem("work", nil, "Work")
	})
}).Label("Mailboxes").Style(s.Width(220))
```

- `ui.SidebarItem(id, icon, label)` chooses `id`, showing `label` (a
  string, or a signal, a memo or a function giving one) after `icon`
  (`nil` for none). Add trailing elements, such as a
  [badge](badge.md), with `Children`.
- `ui.SidebarSection(title, open, fn)` shows the items `fn` makes under
  `title` (a string, or a signal, a memo or a function giving one) while
  `open` is true. Clicking the title toggles `open`, and a chevron appears
  on hover. Pass `nil` for `open` to keep the section always open.
- `ui.SidebarSectionWith(title, open, opts, fn)` is `SidebarSection` with
  options: `opts.Action` puts a small button beside the title, as the `+`
  by which Mail adds a mailbox. Its click runs `OnClick` and leaves the
  section as it was; `Label` names it for assistive technology and its
  tooltip.

  ```go
  ui.SidebarSectionWith("Feeds", nil, ui.SidebarSectionOptions{
  	Action: &ui.SidebarAction{Icon: plusIcon, Label: "New Feed", OnClick: newFeed},
  }, func() { ... })
  ```

## Choosing

A click chooses an item. While the sidebar has the focus, Up, Down, Home,
End and typing the first letters of an item choose among visible items;
Tab leaves the sidebar, as it is one stop. The chosen item shows in the
accent color while the sidebar has the focus and in a muted surface
otherwise, as AppKit's source lists do.

With a [router](navigation.md), keep a signal in sync with the router's
path so the sidebar follows Back and Forward and pushes when an item is
chosen:

```go
page := ui.NewSignal(ui.Untrack(router.Path))
ui.Effect(func() { page.Set(router.Path()) })
ui.Effect(func() {
	if p := page.Get(); p != "" && p != ui.Untrack(router.Path) {
		router.Push(p)
	}
})

ui.Sidebar(page, func() {
	ui.SidebarItem("/notes", nil, "Notes")
	ui.SidebarItem("/files", nil, "Files")
}).Label("Pages").Style(s.Width(220))
```

## Accessibility

Assistive technology sees a tree (`RoleTree`): sections are expandable
tree items holding their items, and the chosen item is marked checked.
