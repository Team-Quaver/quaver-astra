# Overlays

Overlays render in layers above the window's content:
[`ui.Dialog`](dialog.md) over a dimmed backdrop,
[`ui.AlertDialog`](alert-dialog.md), [`ui.Popover`](popover.md) anchored
beside an element, [`ui.PreviewCard`](preview-card.md), [`ui.Select`](select.md) and
[`ui.Combobox`](combobox.md) popups, menus drawn in the window
(`PopoverMenu`, `PopoverMenuButton`, or `c.SetMenuPresentation(ui.PopoverMenus)`),
[`Element.Tooltip`](tooltip.md), and [`Context.Toast`](toast.md).

Because each overlay is its own layer root, opening or updating one lays
out and paints only the layer while the view behind it reuses its scene.

```go
menuOpen := ui.NewSignal(false)
renaming := ui.NewSignal(false)
name := ui.NewSignal("Notes")

more := ui.Button("More ▾").OnClick(func() { menuOpen.Set(!menuOpen.Peek()) })

ui.Popover(more, menuOpen, func(panel ui.Element) {
	ui.Button("Rename").OnClick(func() {
		menuOpen.Set(false)
		renaming.Set(true)
	})
})

ui.Dialog(renaming, func(panel ui.Element) {
	ui.Text("Rename").Style(s.FontWeight(s.Bold))
	ui.TextInput(name).OnSubmit(func() { renaming.Set(false) })
})
```

An overlay's content function runs each time its `open` signal becomes
`true`, and its elements and bindings are disposed when `open` becomes
`false`.

## Placement

`ui.Popover` accepts an optional `ui.Placement` after its callback to
choose which side of the anchor it opens on (`ui.SideBottom` by default,
or `SideTop`, `SideRight`, `SideLeft`), its alignment along that side
(`s.Start`, `s.Center`, `s.End`), and its `Offset` in DIPs (4 by default):

```go
ui.Popover(more, menuOpen, func(panel ui.Element) {
	// ...
}, ui.Placement{Side: ui.SideRight, Align: s.Start, Offset: 6})
```

When there is not enough room on the requested side, the popover flips to
the opposite side and shifts along the anchor to stay inside the window,
following the anchor as the window lays out or scrolls.
`EdgeMargin` is how far from the window's edges it stays: 4 DIPs when
it is 0, none when it is negative, as the insets of CSS anchor
positioning; a panel that scrolls is no taller than the room it has
there. `MatchWidth` makes the panel as wide as its anchor, following it
as it resizes: a field's list of suggestions, a menu under a full-width
button.

`panel.AttachedPlacement()` tells where a panel attached to an element
went as the window laid it out: its `Placement`, with the `Side` it
flipped to, as Floating UI's placement, for an arrow pointing at the
anchor or motion coming from it. A binding reading it follows it, after
the frame that laid the panel out; `Draw` reads that frame's. A
`Transition` with `Flip` mirrors the panel's `Enter` and `Exit` poses
to the side it went to from the frame it appears, so that a menu
coming down from `Y: -8` below its button comes up from `8` above it. A panel
that scales or turns (its style's `Pose`) does so around the middle of
its edge facing the anchor, unless its style sets `OriginX` or
`OriginY`, so that it grows out of the element it is attached to.

## Keyboard, focus and dismissal

- **Modal overlays (`Dialog`, `AlertDialog`).** Opening moves focus to the
  first focusable element inside the panel (or to the panel itself). Tab
  cycles within the modal, window shortcuts registered outside it are held,
  pointer input behind the backdrop is blocked, and assistive technology
  sees only the modal layer. Escape closes both; clicking the backdrop
  closes `Dialog` (while `AlertDialog` ignores outside clicks so the user
  picks a button). Closing returns focus to the element that held it when
  the dialog opened.
- **Popovers (`Popover`, `Select`, `Combobox`, drawn menus).** Escape
  closes the topmost overlay first (a select popup inside a dialog closes
  before the dialog). Clicking outside a `Popover` closes it and lets the
  click reach what is underneath (clicking the anchor itself does not
  double-toggle it). `Select` popups and menus swallow the outside click.
  `Placement.SwallowOutside` makes any panel it places take the click that
  dismisses it: it reaches neither the control under it nor the dialog the
  panel opened in, which stays open.
  When a popover closes while holding focus, focus returns to the previous
  element.

## Animating overlays

The theme's overlays (a popover, a dialog, a select's and a combobox's
options, a menu drawn in the window and a tooltip) show and go at once.
To animate one, give the `panel` passed to `ui.Dialog` or `ui.Popover` a
`Transition`, `Enter` and `Exit` style (`m.Style` for a drawn menu,
`c.SetTooltipStyle` for tooltips). While the system asks for less motion
(`Preferences.ReduceMotion`), they only fade. When closed, the layer stays
painted as a non-interactive ghost until its exit animation finishes. On
`ui.Dialog`, the backdrop fades in and out alongside the panel:

```go
var modalAnim = s.Of(
	ui.Animate(&ui.Transition{Animation: ui.Snappy}),
	s.Enter(s.Opacity(0), s.Y(8), s.Scale(0.96)),
	s.Exit(s.Opacity(0), s.Scale(0.96)),
)

ui.Dialog(open, func(panel ui.Element) {
	panel.Style(modalAnim)
	// ...
})
```

## Custom overlays

`ui.Overlay(fn)` renders elements above the window's content for as long
as its owner stays mounted (typically inside a `ui.Show`). Position its
children with `s.Position(s.Absolute)` in window DIPs; the pointer passes
through anywhere its children do not cover:

```go
ui.Show(offline, func() {
	ui.Overlay(func() {
		ui.Text("Offline").Style(
			s.Position(s.Absolute),
			s.Top(12),
			s.Right(12),
			s.Padding(4, 10),
			s.Radius(999),
			s.Background(s.Palette.Danger),
			s.TextColor(s.Palette.AccentText),
		)
	})
})
```

An overlay of your own gets the behavior of the theme's from three
methods of its elements:

- `OnPressOutside(fn)` runs `fn` as the pointer goes down outside the
  element and the overlays attached to it, or to its anchor, and lets the
  press go on to what is under it: a popover closes so.
- `OverlayShortcut(mods, key, fn)` takes a key wherever the focus is,
  the overlay on top first and before the window's shortcuts: Escape
  closes the topmost overlay so. An inert overlay, which ignores input
  and is hidden from screen readers (`IgnoreInput` and `AccessHidden`), as
  a popover still drawn as it closes, takes none: the key goes to the one
  under it. A tooltip, which ignores input alone, still closes on Escape.
- `Modal()` makes the element a modal backdrop, as `DialogBase`'s: the
  focus moves into it, Tab goes round inside it, the window's shortcuts
  made outside it wait, the pointer reaches nothing below it, and
  assistive technology sees it alone; the focus comes back as it goes.
  Make it in an `Overlay`: outside one, `Modal()` does nothing.

```go
ui.Show(open.Get, func() {
	ui.Overlay(func() {
		ui.Column().Style(sheet).
			OnPressOutside(func() { open.Set(false) }).
			OverlayShortcut(0, ui.KeyEscape, func() { open.Set(false) }).
			Children(content)
	})
})
```

Native [dialogs](../native.md#dialogs) work alongside native UI too: call
them from a goroutine and post the result back with `c.Post` so the main
thread never blocks.

## Attached to an element

`ui.AttachTo` makes a panel beside an element, for as long as the
component calling it lasts: inside a `Show`, while it shows. The panel
has no look and no behavior: it is placed as the `Placement` says, goes
to the other side where there is no room, stays in the window, and
follows the element as the window lays out and scrolls. Popovers and
tooltips are made of it.

```go
ui.Show(app.unread, func() {
	ui.AttachTo(inbox, ui.Placement{Side: ui.SideRight, Offset: 6}, func(panel ui.Element) {
		ui.Text("New mail").Style(s.Padding(4, 8), s.Radius(6), s.Background(s.Palette.Accent))
	})
})
```

### Themes of overlays

An overlay takes the theme of where it is opened: a popover, a drawn
menu, a tooltip, a dialog or the popup of a select or a combobox opened
from inside a `ui.Themed` shows in its theme, as a panel of
`ui.AttachTo` takes its element's, and one opened elsewhere keeps the
window's (see [Styling](styling.md#themes-for-part-of-a-view)).

## Headless overlays

The overlays have [bases](custom-widgets.md#headless-bases) without a
look, with their behavior and what assistive technology reads:

- `ui.PopoverBase(anchor, open, fn, place...)`: a popover's panel, which
  `fn` styles and fills.
- `ui.DialogBase(open, fn)`: a modal backdrop and panel, both for `fn` to
  style, the backdrop centering the panel unless its style places it,
  and fading with a panel that has `Enter` or `Exit` (see
  [dialog](dialog.md#style)).
- `ui.SelectBase(selected)` and `ui.MenuBase(open)`: a trigger and its
  popup of options or items, with submenus (see
  [select](select.md#headless) and
  [menu button](menu-button.md#headless)); `ui.ContextMenuBase(target,
  open)` opens a menu at the pointer.
- `ui.ComboboxBase(text)`: a text input and its popup of options, the
  input keeping the focus (see [combobox](combobox.md#headless)).
- `ui.TooltipBase(anchor, text, fn)`: a tooltip whose tip `fn` makes.
- `ui.PreviewCardBase(trigger, fn, options...)`: a preview card's panel,
  which `fn` styles and fills (see
  [preview card](preview-card.md#without-a-look)).
- `ui.ToastViewportBase(viewport, toast)`: the toasts of `c.AddToast` in
  a viewport and toasts of your own (see [toast](toast.md#custom-toasts)).

```go
ui.DialogBase(open, func(backdrop, panel ui.Element) {
	backdrop.Style(s.Justify(s.End), s.Background(s.RGBA(0, 0, 0, 0.3)))
	panel.Style(s.Padding(16), s.Background(s.Palette.Background), s.Radius(16))
	ui.Text("Share")
})
```
