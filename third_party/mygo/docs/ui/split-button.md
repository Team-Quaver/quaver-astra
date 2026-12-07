# Split button

<!-- preview split-button 120 -->

`ui.SplitButton` makes a button joined to an arrow that opens a menu of
related actions, as Save beside Save As…, Run beside Run with…, or New
beside New from template…. It is one control, drawn as a
[button](button.md) is: one face and one border around its two segments,
with a line between them, each lighting up apart as the pointer hovers and
presses it. `ui.PrimarySplitButton` is one in the accent color, as
`ui.PrimaryButton` is.

It returns its parts, a `ui.SplitButtonParts` of three elements: `Button`,
the leading segment, shows the label and does the action its `OnClick`
gives it, from a click, or Enter or Space while it has the keyboard focus;
`Arrow`, the trailing segment, opens the menu that its `Menu` gives it, the
[system's](menu-button.md), below it as a menu button's:

```go
save := ui.SplitButton("Save")
save.Button.OnClick(app.save)
save.Arrow.Menu(func(m *ui.Menu) {
	m.Item("Save As…").OnClick(app.saveAs)
	m.Item("Save a Copy…").OnClick(app.saveCopy)
})
```

The menu takes the items of [context menus](context-menu.md), built each
time it opens.

## Drawn in the window

`Arrow.PopoverMenuButton` gives it a menu MyGo draws in the window with the
theme's look, as [`PopoverMenuButton`](menu-button.md) does, with the same
function and keys:

```go
run := ui.PrimarySplitButton("Run")
run.Button.OnClick(func() { app.run(app.target.Peek()) })
run.Arrow.PopoverMenuButton(func(m *ui.Menu) {
	for _, target := range app.targets {
		m.Item("Run " + target).OnClick(func() { app.run(target) })
	}
})
```

## Content and states

Give the button other content, as an icon before the label, with
`Button.Children`, and name it with `Button.Label`. `Group`, which holds
the two segments, lays out among its siblings as a button does: a size or
an alignment goes in its `Style`.

`Group.Disabled` disables the whole control: neither segment takes clicks
or the focus, and both show grayed out. `Button.Disabled` disables the
action alone, and the arrow still opens the menu, as Save does while there
is nothing new to save but Save As… is still there. Both take a bool, or a
function, signal or memo giving one:

```go
save := ui.SplitButton("Save")
save.Group.Disabled(app.saving)
save.Button.Disabled(func() bool { return !app.dirty.Get() })
```

In a [toolbar](toolbar.md), it takes no face of its own until the pointer
is over it, as the toolbar's buttons: then its face shows, and the
segment under the pointer a shade deeper. When the toolbar has no room
for it, its overflow menu lists its two segments: choosing the button's
does the action, and the arrow's ("More options", or its `Label`) opens
its menu as a submenu.

## Keyboard

A split button is one stop of Tab, which goes to the segment that had the
focus last, the button at first, or the arrow while the button is
disabled. Left and Right move the focus between its segments, as do Home
and End; in a toolbar, they go on to its other controls. Enter and Space
click the button while it has the focus, and open the menu while the arrow
has it, as do Up and Down; Alt+Down opens the menu from the button too.

## Accessibility

Assistive technology sees a group holding a button and a menu button, the
usual model of a split button: the button named by its text or its `Label`,
and the menu button named "More options", in the app's language, until
`Arrow.Label` names it, expanded while its menu shows. `Group.Label` names
the group.

## In tests

The segments are found by their names: `tt.Click("Save")` clicks the
button, and `tt.Click("More options")`, or the arrow's own `Label`, opens
the menu, which `tt.Menu` lists and `tt.ChooseMenuItem` chooses from
(`tt.SetSystemMenus(true)`), or, drawn in the window, whose items
`tt.Click` chooses. See [testing](testing.md).
