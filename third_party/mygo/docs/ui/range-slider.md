# Range slider

<!-- preview range-slider 120 -->

`ui.RangeSlider` makes a slider of two knobs setting a low and a high
`*ui.Signal[float64]` between two bounds, as a price range: each knob takes
the keyboard focus, which Tab moves between, and the arrows, Home and End
move it while it has the focus; a press on the track moves the knob nearest
to it, and dragging moves the one pressed. The knobs do not cross.

```go
minPrice, maxPrice := ui.NewSignal(200.0), ui.NewSignal(800.0)

ui.RangeSlider(minPrice, maxPrice, 0, 1000, 10).Label("Price")
ui.Text(func() string { return fmt.Sprintf("$%.0f – $%.0f", minPrice.Get(), maxPrice.Get()) })
```

A step above 0 snaps the values to the low bound and multiples of the step
from it, with tick marks while they are few enough to tell apart; 0 leaves
them free, the arrows stepping by a hundredth of the range. For a single
value, use a [slider](slider.md), or `ui.StepSlider` for one of steps.

## Accessibility

Assistive technology sees a group of two sliders, named by the range
slider's `Label` and "minimum" and "maximum", of the step their keys move
by.
