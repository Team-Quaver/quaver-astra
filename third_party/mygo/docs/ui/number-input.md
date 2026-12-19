# Number input

<!-- preview number-input 160 -->

`ui.NumberInput` makes a text input editing a `*ui.Signal[float64]` as a
number between two bounds, which Up and Down while focused, and the `−`
and `+` buttons beside it, change by a step. The buttons disable at the
bounds.

```go
copies := ui.NewSignal(2.0)
opacity := ui.NewSignal(0.5)

ui.NumberInput(copies, 1, 99, 1).Label("Copies")
ui.NumberInput(opacity, 0, 1, 0.05).Label("Opacity")
```

What is typed applies as soon as it parses as a number in range, rounded
to the decimals of the step, and formats with those decimals once the
input loses the focus. Bounds with more decimals than the step round
inward so the value stays within range. A value the app sets on the signal
replaces what was typed.

To react to a change, read the signal in a binding, `ui.Watch` or
`ui.Effect`.

A label beside the input can change the value too as the pointer drags
across it, as in design tools: give it `Scrub` with the same value, bounds
and step (see [scrub area](scrub-area.md)).

For a value the user only steps, use a [stepper](stepper.md); for one
chosen roughly, a [slider](slider.md); for an amount of money, which a
`float64` cannot hold exactly, a [decimal input](decimal-input.md).

## Accessibility

Assistive technology sees a group (`ui.RoleGroup`) named by its `Label`,
holding a text field with its bounds and current value and `Decrease` and
`Increase` buttons.
