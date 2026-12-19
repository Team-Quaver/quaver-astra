# Toggle

<!-- preview toggle 150 -->

`ui.Toggle` makes a button that stays pressed while a `*ui.Signal[bool]` is
true, as Bold in an editor's toolbar: a click presses it or lets it go, as
do Space and Enter while it has the keyboard focus.

```go
inspector := ui.NewSignal(false)
ui.Toggle(inspector, "Inspector")
```

Give it other content, as an icon, with `Children` and an empty label, and
name it with `Label`:

```go
ui.Toggle(bold, "").Label("Bold").Tooltip("Bold").Children(func() { ui.Icon(boldIcon) })
```

## Toggle groups

`ui.ToggleGroup` draws the toggles and buttons inside it joined, as the
segments of one control, as Bold, Italic and Underline, the toggles pressed
raised from its track. They are one stop of Tab, which comes back to the
one that had the focus last, and the arrows move the focus among them, as
do Home and End; in a [toolbar](toolbar.md), the arrows go on past its
ends to the toolbar's other controls.

```go
ui.ToggleGroup(func() {
	ui.Toggle(bold, "B")
	ui.Toggle(italic, "I")
	ui.Toggle(underline, "U")
}).Label("Style")
```

By default each toggle is as wide as its label. `FillEqually` stretches
the group across its parent and shares the width equally among its
toggles, as a [segmented control's](segmented.md) does:

```go
ui.ToggleGroup(func() {
	ui.Toggle(off, "Off")
	ui.Toggle(always, "On, always")
}).FillEqually().Label("Mode")
```

For a choice of one among several, as a view mode, use a
[segmented control](segmented.md).

## Without a look

`ui.ToggleBase(on)` is a toggle without a look: an element that turns its
signal over when clicked, `Checked` while on, for a toggle of your own
design (`s.Checked(…)` in its style); see
[custom widgets](custom-widgets.md).

## Accessibility

Assistive technology sees a toggle button, checked while pressed, named by
its label or `Label`, and a toggle group as a group named by its `Label`.
