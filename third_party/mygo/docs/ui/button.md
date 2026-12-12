# Button

<!-- preview button 140 -->

`ui.Button` makes a push button showing a label, and `ui.PrimaryButton`
one in the accent color, for the main action of a window or a dialog.
`OnClick` runs on a click, or on Enter or Space while the button has the
keyboard focus: Enter clicks as it goes down, and Space holds the button
down (its `Pressed` style) and clicks as it goes up, unless the focus
left the button meanwhile:

```go
editing := ui.NewSignal(true)
ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
	ui.Button("Cancel").OnClick(func() { editing.Set(false) })
	ui.PrimaryButton("Save").OnClick(save)
})
```

The label is a string, or a signal, a memo or a function giving one, which
the button then follows:

```go
playing := ui.NewSignal(false)
ui.Button(func() string {
	if playing.Get() {
		return "Pause"
	}
	return "Play"
}).OnClick(func() { playing.Set(!playing.Peek()) })
```

## Content

A button lays out its children in a row and gives them its text color.
Give it other content, as an icon before the label, with `Children` and an
empty label:

```go
ui.PrimaryButton("").Label("Save").Children(func() {
	ui.Icon(saveIcon)
	ui.Text("Save").Style(s.NoWrap(true))
})
```

A button showing only an icon needs a `Label`, which names it for
assistive technology, and a `Tooltip`:

```go
ui.Button("").Label("Delete").Tooltip("Delete").OnClick(remove).Children(func() {
	ui.Icon(trashIcon)
})
```

## States

`Disabled` grays a button out: it takes neither clicks nor the focus. It
takes a bool, or a signal, memo or function of one, which it follows:

```go
ui.Button("Reset").Disabled(func() bool { return count.Get() == 0 }).OnClick(func() { count.Set(0) })
```

In a [toolbar](toolbar.md), buttons take no face of their own until
hovered. A default button that Enter presses wherever the focus is takes
the key with a [shortcut](input.md#shortcuts) too:

```go
ui.PrimaryButton("Sign in").OnClick(signIn)
ui.Shortcut(0, ui.KeyEnter, signIn)
```

A focused button keeps Enter and Space for itself, so the shortcut runs
only when the focus is elsewhere. A focused single-line text input takes
Enter too: give it `OnSubmit` as well, for Enter in a form's field.

## Style

The button returns its element, whose `Style` merges over the button's
own look: `ui.Button("Save").Style(s.Padding(10, 20), s.Radius(999))`. Its states are styles too, merged over it while they
apply:

```go
var pill = s.Of(
	s.Radius(999),
	s.Padding(6, 14),
	s.Hover(s.Background(s.Palette.AccentHover), s.TextColor(s.Palette.AccentText)),
)

ui.Button("Follow").Style(pill).OnClick(follow)
```

A button of your own design is a `ui.ButtonBase()`, a button without a
look that takes the focus and a click, which you style and fill: see
[custom widgets](custom-widgets.md#headless-bases).

## Accessibility

Assistive technology sees a button named by its text or its `Label`, which
it presses as a click does.
