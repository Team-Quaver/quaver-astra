# Collapsible

<!-- preview collapsible 220 -->

`ui.Collapsible` creates a disclosure, as SwiftUI's `DisclosureGroup`: a
label beside an arrow, which a click opens and closes, as do Enter and
Space, showing below it what its function makes while a `*ui.Signal[bool]`
is true. The panel's elements are made as it opens and go as it closes.

```go
advanced := ui.NewSignal(false)
verbose := ui.NewSignal(false)
experimental := ui.NewSignal(false)

ui.Collapsible("Advanced", advanced, func() {
	ui.Checkbox(verbose, "Verbose logging")
	ui.Checkbox(experimental, "Experimental features")
})
```

For several sections stacked in a bordered box, use an
[accordion](accordion.md). For a disclosure of your own design,
`ui.CollapsibleBase(open)` gives a `Trigger` and a `Panel` without a look:

```go
co := ui.CollapsibleBase(open)
co.Trigger.Label("Details").Style(triggerStyle).Children(func() { ui.Text("Details") })
co.Panel(func(panel ui.Element) { ui.Text("…") })
```

The content opens and closes with motion, growing in and collapsing out
over 200 ms and moving what is below it (`s.Collapse` in its `Enter`
and `Exit`); where the desktop asks for less motion, it shows and hides
at once.

## Accessibility

Assistive technology sees a disclosure named by its label, expanded or
collapsed, which it opens and closes as a click does.
