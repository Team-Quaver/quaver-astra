# Popover

<!-- preview popover 240 -->

`ui.Popover` shows a panel beside an anchor element while a
`*ui.Signal[bool]` is true. Its function receives `panel`, to style, and
makes the panel's content each time it opens; its elements go when it
closes. A press outside the panel or Escape sets the signal to false.
An outside press goes on to what is under the pointer, as with web
popovers, except a press on the anchor itself, so an anchor button that
toggles the signal cleanly closes the popover.

```go
open := ui.NewSignal(false)

more := ui.Button("More ▾").OnClick(func() { open.Set(!open.Peek()) })
ui.Popover(more, open, func(panel ui.Element) {
	ui.Button("Rename").OnClick(func() {
		open.Set(false)
		renaming.Set(true)
	})
	ui.Button("Duplicate").OnClick(func() {
		open.Set(false)
		duplicate()
	})
})
```

By default, the panel shows below the anchor, flips above it when there
is not enough room below, shifts along the window to stay in view, and
follows the anchor as the window lays out and scrolls. If the anchor is
hidden or removed while open, the popover closes.

Tab moves from the anchor into the popover's elements and then on to what
follows the anchor; anchored on a link of a `ui.RichText`, it comes after
all of the paragraph's links. If the popover closes while focus is inside
it, focus returns to the element that had it when it opened. See
[overlays](overlays.md).

## Placement and style

Pass an optional `ui.Placement` to put the panel on another side
(`ui.SideBottom`, `ui.SideTop`, `ui.SideRight`, `ui.SideLeft`), aligned
by `s.Start`, `s.Center` or `s.End`, at `Offset` DIPs from the anchor
(4 DIPs when zero). `panel.Style` merges over the popover's default look
(padding, border, radius and shadow):

```go
ui.Popover(anchor, open, func(panel ui.Element) {
	panel.Style(s.Width(240), s.Padding(12), s.Radius(12))
	filters()
}, ui.Placement{Side: ui.SideRight, Align: s.Center, Offset: 8})
```

`ui.PopoverBase` takes the same arguments and gives a panel without a
look, for a popover of your own design; `ui.AttachTo` places a panel by
an element without opening or closing it (see
[overlays](overlays.md#attached-to-an-element)).

For a menu of items, use a [menu button](menu-button.md) or
[`PopoverMenuButton`](menu-button.md#drawn-in-the-window); for a tip, a
[tooltip](tooltip.md). A popover clips to its window: for a panel that
extends outside the window, use a [flyout](../windows.md#flyouts).

## Accessibility

Assistive technology sees the anchor as expanded while the popover is
open, and the panel as a popup (`RolePopup`).
