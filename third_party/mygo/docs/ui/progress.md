# Progress bar

<!-- preview progress 180 -->

`ui.ProgressBar` makes a bar filled to a value between 0 and 1. The value
is a `float64`, or a signal, a memo or a function giving one, which the
bar follows, repainting only itself as it changes:

```go
done := ui.NewSignal(2)
const total = 5
ui.ProgressBar(func() float64 {
	return float64(done.Get()) / float64(total)
}).Label("Uploading")
```

`NaN` draws empty; values above 1 draw full. The bar
stretches across its column and has a minimum width of 40 DIPs; give it
`s.Width` inside a row.

It fills in the theme's `Accent` color over a track in `s.Palette.Border`.
Use `Style` to change its track color, height or corner radius:

```go
ui.ProgressBar(progress).Style(
	s.Height(8),
	s.Radius(4),
	s.Background(s.Palette.Surface),
).Label("Syncing")
```

A negative value shows activity of unknown length, a segment sliding
across, from the right in a layout right to left:

```go
ui.ProgressBar(-1.0).Label("Connecting")
```

It moves only while it shows, and costs only its painting: the window
paints the bar again at the display's rate without running a binding or
laying anything out. For a spinning indicator that takes less room, use a
[spinner](spinner.md); for a level that is not progress, as a disk's use,
a [meter](meter.md).

## Accessibility

Assistive technology sees a progress indicator of the value from 0 to 1,
or of unknown length, named by its `Label`.
