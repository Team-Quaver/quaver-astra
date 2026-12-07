# Switch

<!-- preview switch 130 -->

`ui.Switch` makes a switch turning a `*ui.Signal[bool]` on and off, for a
setting that applies at once. A click flips it, as do Space and Enter
while it has the keyboard focus:

```go
sync := ui.NewSignal(true)
ui.Switch(sync, "Sync across devices")
```

To place the label separately, as on the left side of a settings row, pass
an empty label to `Switch` and name it with `Label` for assistive
technology:

```go
wifi := ui.NewSignal(true)
ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
	ui.Text("Wi-Fi").Style(s.Grow(1))
	ui.Switch(wifi, "").Label("Wi-Fi")
})
```

To run side effects when the switch changes, read the signal in a
`ui.Effect`. For a choice that applies when a form is saved, use a
[check box](checkbox.md). For a switch of your own design, use
`ui.SwitchBase(on)` (see [custom widgets](custom-widgets.md#headless-bases)).

## Accessibility

Assistive technology sees a switch, checked while on, named by its label
argument or `Label`.
