# Checkbox

<!-- preview checkbox 220 -->

`ui.Checkbox` makes a check box toggling a `*ui.Signal[bool]`, with a
label: a click on the box or its label checks or unchecks it, as do Space
and Enter while it has the keyboard focus.

```go
sync := ui.NewSignal(true)
showHidden := ui.NewSignal(false)

ui.Checkbox(sync, "Sync across devices")
ui.Checkbox(showHidden, "Show hidden files")
```

The check box updates the signal itself when the user toggles it. Read the
signal in a binding to update the view, or in `ui.Effect` or `ui.Watch` to
act on changes:

```go
ui.Effect(func() {
	reload(showHidden.Get())
})
```

`OnChange` runs only after the user toggles it, not when the app sets the
signal: the way to mark a document edited, or to save a setting the user
changed. Every widget that edits a value has it, a text input and a
slider as a check box, a list or a table as its rows are chosen, and a
widget of your own runs it with `SetChanged`:

```go
ui.Checkbox(sync, "Sync across devices").OnChange(app.saveSettings)
```

An empty label omits the text beside the box; name it with `Label` for
assistive technology:

```go
ui.Checkbox(selected, "").Label("Select row")
```

## Groups

Group related check boxes in a column with `ui.RoleGroup` and a `Label`
naming the group:

```go
ui.Text("Notifications").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
ui.Column().Style(s.Gap(6), s.Padding(0, 0, 0, 12)).
	Role(ui.RoleGroup).Label("Notifications").Children(func() {
	ui.Checkbox(mail, "Mail")
	ui.Checkbox(calendar, "Calendar")
	ui.Checkbox(messages, "Messages")
})
```

## States and style

`Disabled` takes a bool, or a signal, memo or function giving one, which
it follows. `Style` merges over the check box's own row style. For a check
box of your own design, use `ui.CheckboxBase(checked)`, or
`ui.CheckboxStateBase(state)` for one that can be mixed: see
[custom widgets](custom-widgets.md#headless-bases).

## Accessibility

Assistive technology sees a check box (`ui.RoleCheckBox`) named by its
label (or `Label`), checked or not, which it toggles as a click does.
