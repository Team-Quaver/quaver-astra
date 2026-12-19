# Badge

<!-- preview badge 180 -->

`ui.Badge` makes a short text in a pill, as a count of unread messages
beside a [sidebar](sidebar.md)'s item. Its text is a string, or a signal,
a memo or a function giving one, which the badge follows:

```go
unread := ui.NewSignal(3)
ui.SidebarItem("inbox", inboxIcon, "Inbox").Children(func() {
	ui.Show(func() bool { return unread.Get() > 0 }, func() {
		ui.Badge(func() string { return fmt.Sprint(unread.Get()) })
	})
})
```

It returns its element: `Style` colors it, as a badge in the accent color
for what needs attention:

```go
ui.Badge("New").Style(
	s.Background(s.Palette.Accent),
	s.TextColor(s.Palette.AccentText),
)
```

## Accessibility

Assistive technology reads its text with the item it is in.
