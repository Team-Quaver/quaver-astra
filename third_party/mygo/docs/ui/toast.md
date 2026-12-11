# Toast

<!-- preview toast 300 -->

`c.Toast` shows a brief message near the bottom of the window, as the
outcome of what the user just did. Get the window's `*ui.Context` with
`ui.Current()`:

```go
c := ui.Current()

ui.Button("Save").OnClick(func() {
	save()
	c.Toast("Saved")
})
```

`c.ToastAction` shows a message with an action button for twice as long
(8 seconds), such as Undo after deleting. Clicking the button closes the
toast and runs the action on the main thread:

```go
ui.Button("Delete").OnClick(func() {
	trash(note)
	c.ToastAction("Note deleted", "Undo", func() { restore(note) })
})
```

Adding a toast with an ID already showing replaces it and restarts its
timer. Up to three toasts show at once (the newest three), while older
ones wait hidden with their timers still running. Resting the pointer on
the toasts or focusing a toast's action button pauses all toast timers;
pressing Escape while focused on a toast's button closes that toast. The
pointer passes through the area around the toasts to the view behind.

Toasts use the window's clock, so in tests `tt.Advance` advances their
timers.

## Adding and closing toasts

`c.AddToast` shows a `ui.Toast` and returns its ID (`c.Toast` and
`c.ToastAction` are shorthands for it):

```go
id := c.AddToast(ui.Toast{
	Title:       "Uploading",
	Description: "report.pdf",
	Timeout:     -1, // stay until closed
})
// Later, when done:
c.CloseToast(id)
```

| Field | What it does |
|---|---|
| `ID` | Names the toast; adding one with the ID of an open toast replaces it and restarts its timer. Generated when empty. |
| `Title`, `Description` | The main line and optional secondary text. |
| `Type` | Kind of toast; `"error"` shows in `s.Palette.Danger` with `s.Palette.AccentText`. |
| `Timeout` | How long it shows: 4 seconds when zero, until closed when negative. |
| `Action`, `OnAction` | An optional button that closes the toast and runs `OnAction`. |
| `OnClose` | Runs when the toast closes (timeout, action, Escape or `CloseToast`). |

`c.CloseToast("")` closes every toast.

## Placing toasts

`ui.ToastViewport` keeps the theme's toasts and places the column holding
them where you want, rather than near the bottom: `viewport` gets the
column, in a layer over the window. Call it in the view, before toasts
show:

```go
ui.ToastViewport(func(v ui.Element) {
	v.Style(s.Margin(s.AutoMargin)) // in the middle of the window
})
```

## Custom toasts

`ui.ToastViewportBase` shows the toasts of `c.AddToast` with a look of
your own: `viewport` styles and places the column holding them, and
`toast` fills each one, from its fields and with its `ActionButton`,
`CloseButton` and `Dismiss`. Call it in the view, before toasts show:

```go
ui.ToastViewportBase(func(v ui.Element) {
	v.Style(s.Position(s.Absolute), s.Top(12), s.Right(12), s.Gap(8))
}, func(t ui.ToastParts) {
	t.Root.Style(s.Padding(10), s.Radius(10), s.Background(s.Palette.Surface))
	ui.Text(t.Title)
	if t.Action != "" {
		t.ActionButton().Children(func() { ui.Text(t.Action) })
	}
})
```

## Accessibility

Assistive technology sees each toast as a status (`RoleStatus`) named by
its title, holding its action button if present, and screen readers read
its title and description out as it shows.
