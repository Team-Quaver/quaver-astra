# Segmented control

<!-- preview segmented 200 -->

`ui.Segmented` makes a segmented control showing labels, bound to a
`*ui.Signal[int]` holding the index of the chosen segment, as a switch
between views. A click chooses a segment, as do the arrow keys, Home and
End while a segment has the keyboard focus, wrapping around and skipping
disabled segments.

```go
view := ui.NewSignal(0)
ui.Segmented(view, "List", "Grid").Label("View")
ui.TabPanels(view, listView, gridView)
```

## Full width

By default each segment is as wide as its label. `FillEqually` makes the
control as wide as its parent (`s.Width(s.Fill)`) and shares the width
equally among its segments, truncating labels that do not fit with an
ellipsis:

```go
appearance := ui.NewSignal(0)
ui.Segmented(appearance, "Light", "Dark", "System").FillEqually().Label("Appearance")
```

A `Style` setting `s.Width` after `FillEqually`, such as
`Style(s.Width(320))`, sets the control's width while the segments
still share it equally.

## Individual segments

`Segmented` returns a `*ui.ChoiceElement`. `Choice(i)` returns the element
of segment `i`, to disable or style it:

```go
seg := ui.Segmented(mode, "Local", "Cloud", "Offline").Label("Mode")
seg.Choice(2).Disabled(func() bool { return !offlineReady.Get() })
```

For segments with icons or a look of your own, `ui.SegmentedBase(selected)`
gives a `Group` row in which `Segment()` makes each segment without a
look, with the keys and roles of `Segmented`; the chosen one is `Checked`:
see [custom widgets](custom-widgets.md#headless-bases).

## Accessibility

Assistive technology sees a radio group, named by its `Label`, of radio
buttons named by their labels, with the chosen segment checked.
