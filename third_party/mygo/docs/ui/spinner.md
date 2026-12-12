# Spinner

<!-- preview spinner 120 -->

`ui.Spinner` makes an indicator of work of unknown length, as AppKit's
spinning progress indicator: spokes turning, in the theme's muted text
color, a little higher than the theme's font size.

```go
loading := ui.NewSignal(true)

ui.Show(loading, func() {
	ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Spinner().Label("Loading")
		ui.Text("Loading messages…")
	})
})
```

`Style` sizes it, as `s.Width(32), s.Height(32)` in an empty view, and colors
it with `TextColor`. It goes on turning when the desktop asks for less
motion, as the system's spinners do: it shows that something is going on.

It costs only its painting while it shows: its spokes move twelve times a
turn, each time on a timer of the window's clock that repaints it alone,
without running a binding or laying anything out. Taken out of the view,
it asks for no more frames.

## Accessibility

Assistive technology sees a progress indicator of unknown length, named by
its `Label`.
