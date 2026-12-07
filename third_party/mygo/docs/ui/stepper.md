# Stepper

<!-- preview stepper 100 -->

`ui.Stepper` makes a pair of arrows changing a `*ui.Signal[float64]` by a
step between `lo` and `hi`, as AppKit's stepper beside a field. Clicking
an arrow steps up or down, as do Up/Right and Down/Left while the stepper
has the keyboard focus; Home and End jump to `lo` and `hi`. Values are
clamped to `[lo, hi]` and snapped to `step`, and each arrow dims at its
bound.

```go
copies := ui.NewSignal(2.0)
ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
	ui.Textf("%.0f copies", copies)
	ui.Stepper(copies, 1, 99, 1).Label("Copies")
})
```

For a number the user also types, use a [number input](number-input.md),
which has steppers of its own.

## Accessibility

Assistive technology sees a spin button reporting its range and value,
named by its `Label`, with Increment and Decrement arrows.
