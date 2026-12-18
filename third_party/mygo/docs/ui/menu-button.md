# Menu button

<!-- preview menu-button 120 -->

`ui.MenuButton` makes a button showing a label and a down arrow that
opens a menu below it on a click, or on Enter, Space, Down or Up while
focused. The build function runs each time the menu opens, reading the
app's current state (`Peek` for signals: the system's menus don't change
as they show, and a drawn menu
[follows](context-menu.md#following-the-apps-state) what it reads with
`Get`); each item's `OnClick` runs after the menu closes:

```go
sortBy := ui.NewSignal("Name")

ui.MenuButton("Sort by", func(m *ui.Menu) {
	for _, by := range []string{"Name", "Date", "Size"} {
		m.Item(by).Checked(sortBy.Peek() == by).OnClick(func() { sortBy.Set(by) })
	}
})
```

## Items

Menu buttons take the same `*ui.Menu` items as
[context menus](context-menu.md#items): `Item`, `OnClick`, `Checked`,
`Radio`, `Disabled`, `Shortcut`, `Subtitle`, `Tooltip`, `Separator`,
`Submenu`, and (for drawn menus) `Danger`, `Trailing` and `MaxWidth`.

## Any button

`Element.Menu` attaches the same menu to any button, such as an icon-only
button:

```go
ui.Button("").Label("More").Tooltip("More").Children(func() {
	ui.Icon(dotsIcon)
}).Menu(func(m *ui.Menu) {
	m.Item("Duplicate").OnClick(duplicate)
	m.Item("Delete").OnClick(deleteItem)
})
```

## Drawn in the window

`ui.PopoverMenuButton` and `Element.PopoverMenuButton` take the same
build function and always draw the menu in the window with the theme's
look, matching [`PopoverMenu`](context-menu.md#drawn-in-the-window). One
menu function can serve both a row's right-click menu and its ⋯ button:

```go
menu := func(m *ui.Menu) {
	m.Item("Rename").Shortcut(0, ui.KeyF2).OnClick(func() { rename(note) })
	m.Item("Pinned").Checked(note.Pinned.Peek()).OnClick(func() {
		note.Pinned.Set(!note.Pinned.Peek())
	})
	m.Separator()
	m.Item("Delete").Danger().Disabled(note.Locked.Peek()).OnClick(func() { deleteNote(note) })
}

ui.Row().PopoverMenu(menu).Children(func() {
	ui.Text(note.Title).Style(s.Grow(1))
	ui.Button("").Label("More").Children(func() {
		ui.Icon(dotsIcon)
	}).PopoverMenuButton(menu)
})
```

To draw every `Menu` and `ContextMenu` of a window in the window without
changing individual call sites, call
`c.SetMenuPresentation(ui.PopoverMenus)` (see
[every menu of a window](context-menu.md#every-menu-of-a-window)).

`c.PopoverMenuOpen()` reports whether a menu shows drawn in the window,
whichever element it is of: an app showing controls on the row under the
pointer keeps them there until the menu opened from the row closes. A
binding, memo or effect reading it runs again as that changes. The menus
the system shows do not count. To know of one button's menu alone, give it
`Open` (see [below](#placement-opening-and-styling)).

A drawn menu opens below the button (or above it where the window lacks
room), closes when the button is clicked again, and uses the same
keyboard navigation as `PopoverMenu`: Up, Down, Home, End, Page Up, Page
Down and typing move among items; Right and Left open and close submenus;
Enter and Space choose; Escape, Tab and outside presses close the menu
and return focus to the button.

Pressing the button, moving to an item and releasing chooses the item in
one gesture, as the system's menu buttons do.

### Placement, opening and styling

`ui.PopoverMenuButtonOptions`, after the build function, place the menu
elsewhere, let the app open and close it, and style it. `Placement` places
the menu as a [popover](popover.md#placement-and-style)'s panel is placed:
`s.Align(s.End)` lines it up with the button's end, for a ⋯ button at the
window's end, `Side: ui.SideTop` puts it above, and `Side: ui.SideRight`
after it. It still goes to the other side where the window has no room.
`Open`, a `*ui.Signal[bool]`, is whether the menu shows: the button sets
it as the user opens and closes the menu, and the app sets it to open the
menu, or to close it, as when what it acts on goes away in the
background. A menu the app opens takes the focus, with no item
highlighted, and gives it back as it closes; a disabled button opens none
and sets `Open` back to false. A window shows one drawn menu at a time:
another opening closes it.

`Panel` styles the menu's panel, and each submenu's, over the theme's
look, as `Menu.Style` does, for a menu that wears an app's own surface;
`Item` styles the row of each item, under the highlight, as
`Menu.ItemStyle` does; `Separator` styles the line of each separator, as
`Menu.SeparatorStyle` does. The menu's own styles go over the options':

```go
moreOpen := ui.NewSignal(false)

ui.Button("").Label("More").Children(func() {
	ui.Icon(dotsIcon)
}).PopoverMenuButton(menu, ui.PopoverMenuButtonOptions{
	Placement: ui.Placement{Align: s.End},
	Open:      moreOpen,
	Panel:     s.Of(s.Background(s.Hex("#1f2937")), s.Radius(12)),
	Item:      s.Of(s.Padding(2, 8), s.Radius(6)),
	Separator: s.Margin(4, 8),
})

// Later, on an event from elsewhere:
moreOpen.Set(false)
```

### Headless

`ui.MenuBase(open)` is a menu button without a look: its `Trigger` opens
the menu that `Popup` makes, with `Item`, `CheckItem`, `RadioItem` and
`Separator`, each styled and filled by the app. The item with the focus is
the highlighted one, for its `Focused` style:

```go
m := ui.MenuBase(open)
m.Trigger.Label("More").Children(func() { ui.Icon(dots) })
m.Popup(func(panel ui.Element) {
	panel.Style(s.Padding(4), s.Radius(8), s.Background(s.Palette.Background))
	m.Item().Style(itemStyle).OnClick(app.duplicate).Children(func() { ui.Text("Duplicate") })
	m.Separator().Style(s.Height(1), s.Background(s.Palette.Border))
	m.CheckItem(wrap).Style(itemStyle).Children(func() { ui.Text("Wrap Lines") })
	share := m.Submenu()
	share.Trigger.Style(itemStyle).Children(func() { ui.Text("Share") })
	share.Popup(func(panel ui.Element) {
		panel.Style(s.Padding(4), s.Radius(8), s.Background(s.Palette.Background))
		share.Item().Style(itemStyle).OnClick(app.mail).Children(func() { ui.Text("Mail") })
	})
})
```

`Element.MenuBase(open)` attaches the same menu to an element the app
made, keeping its look: a [split button](split-button.md#built-by-the-app)
arrow, or any other element that opens an app-built menu.

`Submenu`, made in the menu's `Popup`, returns the parts of a submenu:
its `Trigger` is an item of the menu that opens it beside it as the
pointer moves onto it or clicks it, and for Right, Enter or Space on its
first item; Left and Escape close it, the focus back on its item, and
choosing one of its items closes every menu. The pointer crossing the
menu's other items as it heads for the submenu keeps it open, as macOS's
menus do.

`Group(fn)` makes a row of items that the keys take as one: Up and Down
stop on it at its item checked, Left and Right move among its items.
Choosing an item closes the menu unless the item `KeepOpen`s it, as a row
of radio items switching the theme while the menu shows it:

```go
m.Group(func(row ui.Element) {
	row.Label("Theme").Style(s.Gap(4))
	for _, th := range []string{"Light", "Dark", "System"} {
		m.RadioItem(theme, th).KeepOpen().Style(itemStyle).Children(func() { ui.Text(th) })
	}
})
```

## Testing

In tests, `tt.Click` opens the button's menu. For system menus,
`tt.Menu`, `tt.ChooseMenuItem` and `tt.CloseMenu` inspect and choose
items; for drawn menus (`PopoverMenuButton`, `PopoverMenus`, or
`tt.SetSystemMenus(false)`), items are elements found with `tt.HasText`
and chosen with `tt.Click`.

## Accessibility

Assistive technology sees a menu button (`RoleMenuButton`), expanded
while its menu shows, and the menu with its items, check box items and
radio items.
