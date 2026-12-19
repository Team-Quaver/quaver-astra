# Alert dialog

<!-- preview alert-dialog 240 -->

`ui.AlertDialog` asks about something important over the dimmed window
while a `*ui.Signal[bool]` is true: a title, an optional message, and
`ui.AlertButton` buttons. The last button that is not `Destructive` is
the default, in the accent color, with the focus, so Enter clicks it.
Clicking a button closes the alert and runs its `OnClick`. Escape closes
the alert without choosing a button; a press outside the alert does
nothing.

```go
asking := ui.NewSignal(false)

ui.Button("Move to Trash").OnClick(func() { asking.Set(true) })
ui.AlertDialog(asking, "Move “Notes” to the Trash?", "You can put it back from the Trash.",
	ui.AlertButton{Label: "Cancel"},
	ui.AlertButton{Label: "Move to Trash", OnClick: trash},
)
```

For a dialog with your own content, use a [dialog](dialog.md); for a
choice the user can undo, act at once and offer Undo in a
[toast](toast.md).

## Destructive actions

Set `Destructive: true` on an `AlertButton` for an action that deletes
data or cannot be undone. A destructive button shows its label in
`s.Palette.Danger` and is never made the default: the last non-destructive
button, such as Cancel, takes the accent look and the initial focus so
Enter keeps the data. Color alone tells nothing to assistive technology:
name the button after what it does, such as `"Delete"` rather than `"OK"`.

```go
ui.AlertDialog(asking, "Delete “Notes”?", "You can't undo this.",
	ui.AlertButton{Label: "Cancel"},
	ui.AlertButton{Label: "Delete", Destructive: true, OnClick: deleteNote},
)
```

## Accessibility

Assistive technology sees an alert dialog named by its title and
described by its message, with nothing behind it while it shows.
