# Dialog

<!-- preview dialog 260 -->

`ui.Dialog` shows a modal panel over the dimmed window while a
`*ui.Signal[bool]` is true. Its function receives `panel`, to style or
label, and makes the dialog's content each time it opens; its elements go
when it closes. Clicking outside the panel or pressing Escape sets the
signal to false.

```go
renaming := ui.NewSignal(false)
name := ui.NewSignal("Notes")
rename := func() {
	saveName(name.Peek())
	renaming.Set(false)
}

ui.Button("Rename…").OnClick(func() { renaming.Set(true) })
ui.Dialog(renaming, func(panel ui.Element) {
	panel.Label("Rename")
	ui.Text("Rename").Style(s.FontWeight(s.Bold))
	ui.TextInput(name).OnSubmit(rename).Label("Name").Focus()
	ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
		ui.Button("Cancel").OnClick(func() { renaming.Set(false) })
		ui.PrimaryButton("Rename").OnClick(rename)
	})
})
```

The panel is between 280 and 560 DIPs wide, its content wrapping within
that. A width you give it is the width it takes, wider than 560 included,
as a large settings dialog's. A width under 280 still gets 280, unless you
give the panel a `MinWidth` too, and a `MaxWidth` you give it bounds the
width you give. A width of its content (`MaxContent`, `Fit`) stays within
560. The 280 and the 560 are for the default `Spacing` of 4 and scale with
the [theme's](styling.md#themes-and-preferences), and in a window too
narrow for the 280 the panel gets less, to stay inside it.

```go
ui.Dialog(settings, func(panel ui.Element) {
	panel.Style(s.Width(960), s.Height(640))
	// ...
})
```

## A dialog for a value

`ui.DialogFor` shows a dialog for each value a signal holds other than its
zero value: a dialog for the item being edited, open while
`*ui.Signal[*Contact]` holds one. Its function receives the value, and
makes the content from it. Clicking outside the panel or pressing Escape
sets the signal back to its zero value, and setting it so closes the
dialog. Another value while the dialog shows closes it and opens one for
the new value. The value can be a pointer (`nil` while nothing shows), an
ID (`""`) or an index (`0`).

```go
editing := ui.NewSignal[*Contact](nil)

ui.Button("Edit").OnClick(func() { editing.Set(contact) })
ui.DialogFor(editing, func(c *Contact, panel ui.Element) {
	name := ui.NewSignal(c.Name)
	ui.Text("Edit " + c.Name).Style(s.FontWeight(s.Bold))
	ui.TextInput(name).Label("Name")
	ui.PrimaryButton("Save").OnClick(func() {
		c.Name = name.Peek()
		editing.Set(nil)
	})
})
```

The content holds the value it was made with, so a closing dialog keeps
showing it while its `Exit` transition plays.

## The keyboard

A dialog keeps the keyboard: as it opens, focus moves to its first
focusable element unless an element inside calls `.Focus()` as it is
made. Tab cycles through the dialog's elements, and shortcuts registered
outside the dialog wait while it is open. Everything behind the dialog is
inert. When the dialog closes, focus returns to the element that had it
before it opened. See [overlays](overlays.md).

To ask about something important with standard buttons and no closing on
an outside click, use an [alert dialog](alert-dialog.md).

## Style

`panel.Style` merges over the dialog's default look (`s.MinWidth(280)`,
`s.MaxWidth(560)`, padding, border, radius and shadow):

```go
ui.Dialog(open, func(panel ui.Element) {
	panel.Style(s.Width(360), s.Padding(24), s.Radius(16))
	ui.Text("Welcome").Style(s.FontSize(20), s.FontWeight(s.Bold))
})
```

If `panel`'s style includes `Enter` or `Exit`
[transitions](transitions.md), the backdrop fades in and out with it.
`ui.DialogBase(open, fn)` is a dialog without a look: `fn` styles the
backdrop and the panel. The backdrop centers the panel until its style
says otherwise, as a sheet sliding from the bottom does with `Justify:
s.End`, and fades with a panel that has `Enter` or `Exit`, as `Dialog`'s
does:

```go
ui.DialogBase(open, func(backdrop, panel ui.Element) {
	backdrop.Style(s.Justify(s.End), s.Background(s.RGBA(0, 0, 0, 0.3)))
	panel.Style(s.Padding(16), s.Background(s.Palette.Background), s.Radius(16),
		ui.Animate(&ui.Transition{Pose: true}), s.Enter(s.Y(40)), s.Exit(s.Y(40)))
	ui.Text("Share")
})
```

To keep the backdrop from fading, give it `s.Enter()` and `s.Exit()`.

`Dialog`, `DialogFor`, `DialogBase` and the other overlays return nothing,
as they show only while their signal is true or holds a value: style, label or key the panel that `fn`
gets (`panel.Key("share")` for [automation](../plugins/automation.md)).
`fn` runs each time the dialog opens, so its elements, and the signals
and memos made in it, are new each time: keep what must outlast a close,
as a draft, outside it.

## Beyond the window

A dialog draws inside its window and clips to its edges: one opened in a
small flyout is no wider than the flyout. Open a window modal to the
flyout instead, which shows over it and closes with it (see
[a dialog over a flyout](../windows.md#a-dialog-over-a-flyout)).

## Accessibility

Assistive technology sees a dialog (named by `panel.Label`), and nothing
behind it while it shows.
