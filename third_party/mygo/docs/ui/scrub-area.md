# Scrub area

<!-- preview scrub-area 160 -->

`Scrub` makes an element a scrub area: dragging the pointer across it
changes a `*ui.Signal[float64]`, as the labels beside number fields in
design tools and audio and video editors do. It takes the same value,
bounds and step as the [number input](number-input.md) beside it, which
shows each new value as the drag goes.

```go
width := ui.NewSignal(320.0)

ui.Row().Children(func() {
	ui.Text("W").Scrub(width, 0, 4000, 1)
	ui.NumberInput(width, 0, 4000, 1).Label("Width")
})
```

Each 2 DIPs the pointer moves change the value by the step, held between
the bounds and rounded to the step's decimals, as the number input holds
it. Moving right raises it, or left in a right-to-left layout. Past a
bound the value stays, and it turns back as soon as the pointer does. With
Shift held, a drag moves by ten steps; with Alt (Option on macOS), ten
times slower, a step every 20 DIPs, since the value keeps the step's
decimals.

The pointer shows the left-right resize cursor over the element and while
it drags, and the drag goes on past the window's edge until the button is
released. A press that changes the value clicks nothing; one that does not
clicks the element as usual. A disabled element drags nothing.

`ui.ScrubOptions` changes the drag:

```go
ui.Text("Gain").Scrub(gain, -24, 24, 0.5, ui.ScrubOptions{
	Axis:   s.Vertical, // up raises the value
	Pixels: 4,          // DIPs for each step, 2 by default
	OnScrubEnd: func(from, to float64) {
		history.Push(from, to) // one undo for the whole drag
	},
})
```

`Scrubbing` follows whether the pointer holds the element, from its press
to its release, as to show the value larger while it does. `OnScrubEnd`
runs once as the pointer lets go after a drag that changed the value,
with the values before and after it, however many it went through. A
press the system cancels puts the value back and ends nothing.

On a touch screen a finger moving along the axis drags, and one moving
across it scrolls what is around, however narrow the element is.

The cursor moves with the pointer: it is not hidden or held in place while
it drags, so a drag stops at the edge of the screen. For a range of more
steps than the screen is wide, Shift moves ten at a time.

## Accessibility

The scrub area is no control of its own: the element stays what it was,
and assistive technology reads a text as text, with no press. The
[number input](number-input.md) beside it is the control, which its keys
step and assistive technology increments and decrements.
