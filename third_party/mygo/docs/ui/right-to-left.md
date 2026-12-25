# Right to left

A window of native UI reads in the direction of the app's language:
right to left in Arabic, Hebrew, Persian and Urdu, left to right
otherwise. Set `MYGO_DIRECTION=rtl` (or `ltr`) to try a layout without
translating the app; native UI, web pages (`mygo.dir`) and the system's
own widgets agree on it (see [Languages](../i18n.md)).

Right to left:

- a `ui.Row` lays its children out from the right, and the `Start` of
  `Justify`, `Align`, `AlignSelf` and `TextAlign` is the right;
- a grid's columns (`Columns`) go from the right, and a
  [`GridView`](grid-view.md)'s items fill its rows from the right;
- an absolute element placed from neither side goes to the right;
- scrolling sideways starts at the right, and the vertical scroll bar is
  on the left;
- controls mirror what points along the line: arrows and chevrons, the
  fill of sliders and progress bars, switches, the Left and Right keys
  of tabs, segmented controls, radio groups, lists, grid views, the cells of a
  [table](table.md) and steppers, which
  way a [router](navigation.md)'s pages slide and which of Alt+Left and
  Alt+Right goes back, and where menus and popovers open; a range
  slider fills from the right, its pointer and keys mirrored, and a split
  view's first pane is on the right, Left and dragging its divider left
  widening it;
- paragraphs without a strongly directional character, as numbers, read
  right to left; the others take the direction of their first strong
  character either way.

As in Godot, the coordinate system is not mirrored: X still grows to the
right, in `ui.Rect`, in `Draw`'s painter and in pointer positions, and
what is physical stays so, as in CSS: `Left`, `Right`, the left and right
of `Padding`, scroll offsets. Text, images and icons are not mirrored;
draw what must point the other way after reading `c.Direction()`.

## Logical edges

What should follow the direction says so, as CSS's logical properties:

- `Start` and `End` place an absolute or sticky element from the left and
  the right, the right and the left right to left, over `Left` and
  `Right`.
- `Padding`, `Margin` and `Borders` made with `.Logical()` have their
  right as the end and their left as the start:
  `s.Pad(0, 16, 0, 0).Logical()` is room at the end.
- `s.Attach`'s anchors ending in `Start` and `End` (`s.AnchorTopEnd`,
  `s.AnchorStart`…) follow the direction.
- A `ui.ScrollState`'s `X()` counts from the start of the content, at the
  right right to left.

```go
// A close button at the end of a card's header, room for it at the end.
ui.Row().Style(s.Padding(s.Pad(8, 40, 8, 12).Logical())).Children(func() {
	ui.Text(title)
	ui.Button("Close").Style(s.Position(s.Absolute), s.InsetEnd(8), s.Top(8))
})
```

## An element's direction

`Element.Direction` lays an element and what is inside it out in a
direction, whatever the direction around it: `ui.LeftToRight` keeps a
code sample, a phone number or a media player's controls left to right
in a right-to-left window, as Flutter's `Directionality` does. Give it
right after making the element, before its children, as widgets read the
direction as they are made:

```go
ui.Row().Direction(ui.LeftToRight).Children(func() {
	ui.Button("Previous")
	ui.Button("Play")
	ui.Button("Next")
})
```

The popovers, menus, tooltips and dialogs opened from inside it take its
direction too.

`c.Direction()` returns the direction of the element being made, for
widgets of your own that draw what points along the line.

## Trying it

The [inspector](inspector.md)'s toolbar has an **RTL** button that
lays the window out right to left, and back, while the app runs; the
inspector itself stays left to right. In tests, `tt.SetDirection(ui.RightToLeft)`
lays a `ui.Tester`'s window out right to left.

Bidirectional text works in either direction: `ui.Text` and `ui.Shape`
order Arabic, Hebrew and mixed-direction runs with Unicode's
bidirectional algorithm (`ui.Glyph.RTL` marks right-to-left glyphs), and
`ui/richtext` aligns paragraphs to the direction of their text.
