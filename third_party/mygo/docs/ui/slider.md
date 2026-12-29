# Slider

<!-- preview slider 180 -->

`ui.Slider` makes a slider setting a `*ui.Signal[float64]` between a low
and a high value: dragging the knob or pressing on the track sets it, and
the arrow keys step by one twentieth of the range while it has the
keyboard focus, Home and End going to the ends.

```go
volume := ui.NewSignal(35.0)

ui.Slider(volume, 0, 100).Label("Volume").Style(s.Width(280))
ui.Textf("Volume: %.0f", volume)
```

The slider updates the signal directly as the user drags or steps it. To
react to changes, read the signal in a binding, `ui.Watch` or `ui.Effect`.

## Steps

`ui.StepSlider` sets the value to the low bound or a multiple of a step
from it, with a tick mark at each while they are few enough to tell apart,
as AppKit's sliders with tick marks: dragging snaps to them, the arrows
move by a step, and Home and End go to the ends.

```go
quality := ui.NewSignal(75.0)
ui.StepSlider(quality, 0, 100, 25).Label("Quality").Style(s.Width(280))
```

For two values, a low and a high one, use a
[range slider](range-slider.md). For exact numbers, use a [number input](number-input.md) or a
[stepper](stepper.md).

## Style

A slider defaults to 20 DIPs tall (28 with tick marks) and at least 80 DIPs wide; `Style` merges
over that look (`Width`, `Grow`), and `Disabled` takes a bool, signal, memo
or function giving one. For a slider of your own design,
`ui.SliderBase(value, lo, hi)` has the pointer, the keys and the
slider's role, and draws nothing: draw it from `value` (see
[custom widgets](custom-widgets.md#headless-bases)). Its `lo` and `hi`
take a number, or a signal, memo or function giving one, which it
follows, as a seek bar's duration. A `ui.SliderOptions`, as Base UI's
slider's props, makes it go up (`Orientation: ui.Vertical`, from `lo` at
the bottom, Up and Right raising it) and step (`Step`, which a press or a
drag snaps to and the arrows move by; `LargeStep` for Page Up and Page
Down):

```go
ui.SliderBase(app.gain, -12, 12, ui.SliderOptions{Orientation: ui.Vertical, Step: 0.5}).
	Label("Gain").Style(s.Width(24), s.Height(160)).
	Draw(func(p *ui.Painter, r ui.Rect) { app.drawFader(p, r, app.gain.Peek()) })
```

Only the primary button moves a slider. An `OnPointer` or `OnKey` given
to it runs before its own, which still drags it and takes the keys the
app's does not (see [Input](input.md#the-pointer)).

By default, a touch drag across the slider's axis can scroll its enclosing
container. For a dedicated scrubber that should keep dragging even when
the finger moves across that axis, call `DragAxis()` on the slider.

## Accessibility

Assistive technology sees a slider (`ui.RoleSlider`) of its range and
value, named by its `Label`, which it increments and decrements as the
arrow keys do.
