# Layout

Elements lay out their children with flexbox in device-independent pixels
(DIPs). Layout properties are style attributes of package `style` (imported as
`s`):

```go
ui.Row().Style(s.Gap(8), s.Padding(12)).Children(func() {
	ui.Icon(folder)
	ui.Text("Documents").Style(s.Grow(1))
	ui.Text("12 items").Style(s.TextColor(s.Palette.TextMuted))
})
```

## Containers

- `ui.Column()` stacks its children from top to bottom and stretches them
  across its width (`s.Direction(s.Vertical)`, `s.Align(s.Stretch)`).
  `ui.Box()` is a column too.
- `ui.Row()` lays its children out side by side and centers them
  vertically (`s.Direction(s.Horizontal)`, `s.Align(s.Center)`).
- `ui.Spacer()` takes the free space along its parent's direction
  (`s.Grow(1)`), pushing siblings apart.
- `ui.Divider()` draws a 1 DIP line across its parent's direction.
- `ui.ScrollView()` scrolls its children vertically (`s.Overflow(s.Scroll)`):
  as high as they are, scrolling where its parent has less room; give it
  `s.Grow(1)` to fill the room its parent leaves. For long collections, [`List`](list.md), [`Table`](table.md),
  [`Tree`](tree.md) and [`GridView`](grid-view.md) mount only the rows in
  view.

Any element can set `s.Direction(s.Horizontal)` or
`s.Direction(s.Vertical)` in its style. `s.Reverse(true)` lays the children out the other way, a
row from its end and a column from its bottom, as CSS's `row-reverse` and
`column-reverse`: `Justify`'s `s.Start` is then the end or the bottom.

## Sizes

The size attributes (`s.Width`, `s.Height`, `s.MinWidth`, `s.MaxWidth`,
`s.MinHeight`, `s.MaxHeight`) take a `s.Length`:

- A positive number is DIPs: `s.Width(240)`.
- `s.Width(0)` sets 0 DIPs, as `s.Px(0)` does.
- `s.Percent(p)` takes a percentage of the parent's content box (when
  bounded).
- `s.Fill` takes 100% of the parent's content box.
- `s.Auto` sizes to the element's content (the default).

Along the axis a parent scrolls, its content box has no size, so
`s.Width(s.Fill)` in a column that scrolls sideways is the element's
content's width. A minimum in percent is of what the parent shows, its
scrollport, instead: `s.MinWidth(s.Fill)` makes the element at least as
wide as the scrollport and wider as its content needs, as CSS's
`min-width: 100%`, and a maximum in percent is of the scrollport too
(see [Scroll view](scroll.md)).

```go
var card = s.Of(
	s.Width(s.Fill),
	s.MaxWidth(540),
	s.MinWidth(0),
)
```

- `Grow` (`float32`) gives the element a share of remaining space along
  its parent's direction, starting from none of its own, like CSS's
  `flex: 1`.
- `Basis` is the size the element starts from along its parent's
  direction before it grows or shrinks, like CSS's `flex-basis`:
  `s.Basis(120)`, or `s.Basis(s.Percent(50))` of the parent.
- `Shrink` (`float32`, 1 unless set) is the element's share of what the
  children give up where space is tight, in proportion to its size, like
  CSS's `flex-shrink`. `s.NoShrink(true)`, as `s.Shrink(0)`, keeps the
  element from shrinking below its size.
- In a row too narrow for its children, the children shrink, but none
  below the `Width` it sets or its widest word, as CSS's `min-width:
  auto`: a button's label stays whole, a text wraps between its words, and
  a word wider than the room overflows rather than break. `MinWidth` sets
  that floor instead, and `s.MinWidth(0)` lets the element shrink to
  nothing. A text that does not wrap (`NoWrap`) keeps its whole width; a
  text `SingleLine` keeps on one line shrinks to nothing, cut with an
  ellipsis, and one `MaxLines` cuts keeps its widest word, as one that
  wraps.
- In a column too short for its children, they shrink, but none below the
  height of its content, unless it grows, scrolls, clips or sets
  `MinHeight`.

Borders and padding are included within an element's `Width` and `Height`
(`box-sizing: border-box`).

`AspectRatio` makes the height the width divided by it, as CSS's
`aspect-ratio`, and, where the parent sizes the element's width to its
content, as a column does, the width a `Height` it sets times it:

```go
ui.Image(poster).Style(s.Width(s.Fill), s.AspectRatio(16.0/9))
```

## Spacing

- `Padding` (`s.Edges`) sets the room inside the element's border around
  its children, built with `s.Pad`: one value for all four sides
  (`s.Pad(12)`), two for vertical and horizontal (`s.Pad(8, 16)`), or four
  for top, right, bottom and left (`s.Pad(8, 12, 8, 16)`). `s.Pad(0)`
  clears padding explicitly.
- `Gap` (`float32`) sets the space between children along the container's
  direction, between the lines of a wrapping container, and between the
  columns and rows of a [grid](grid.md). `GapX` and `GapY` set the room
  horizontally and vertically over it: a row's `GapX` is between its
  children, its `GapY` between its lines.
- `Margin` (`s.Edges`, built with `s.Pad` too) is the room outside the
  element's border, which its parent keeps around it, adding to the gap.
  A side of `s.AutoMargin` takes the room left on it, as CSS's
  `margin: auto`: a left margin of `s.AutoMargin` pushes the element and
  those after it to the end of a row.

```go
ui.Row().Style(s.Gap(8)).Children(func() {
	ui.Text("Inbox")
	ui.Button("Compose").Style(s.Margin(0, 0, 0, s.AutoMargin))
})
```

`Element.Dividers` draws a line between each two children of a row or a
column, in the middle of the gap between them (give it a `Gap` at least
as wide), as CSS's `column-rule`; a row that wraps draws them between the
children of each line, and a [List](list.md) below each row but the last:

```go
ui.Row().Style(s.Gap(13)).Dividers(s.Rule{Width: 1, Color: s.Palette.Border})
```

## Wrapping

`s.Wrap(true)` breaks the children onto more lines where they do not fit
along the direction, as tags and chips do. Each line is as high as its
highest child, children grow (`Grow`) into the room left on their own
line, and `AlignContent` places the lines across the direction: `s.Start`
(the default), `s.Center`, `s.End`, `s.Stretch` (the lines share the room
left) or the spaces. A [token field](token-field.md)'s chips wrap so.
`s.WrapReverse(true)` stacks the lines the other way: up in a row, toward
the start in a column.

```go
var tags = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.GapX(6), s.GapY(4))

ui.Row().Style(tags).Children(func() {
	ui.For(app.tags, func(t string) string { return t }, func(t string) {
		ui.Badge(t)
	})
})
```

## Alignment

One alignment type, `s.Align`, serves `Align`, `Justify` and `AlignSelf`:

- **`Justify`** places children along the container's direction:
  `s.Start` (default), `s.Center`, `s.End`, `s.SpaceBetween`,
  `s.SpaceAround` and `s.SpaceEvenly`.
- **`Align`** places children across the container's direction:
  `s.Stretch` (default for columns), `s.Start`, `s.Center` (default for
  rows) and `s.End`.
- **`AlignSelf`** overrides the parent's `Align` for a single child.
- **`s.Baseline`**, as a row's or a grid's `Align` or a child's `AlignSelf`, lines up
  the first lines of text of the children, as CSS's `baseline`: a label
  beside a larger number, or text beside a field. A child without text
  lines up its first child's baseline, or its bottom, unless it declares
  one: `el.Baseline(y)` puts it `y` DIPs below the element's top, as an
  icon beside text says where the text's baseline goes through it
  (`sfsymbols.Symbol` does).

```go
ui.Column().Style(
	s.Width(s.Fill),
	s.Height(s.Fill),
	s.Align(s.Center),
	s.Justify(s.Center),
	s.Gap(12),
).Children(func() {
	ui.Text("Welcome")
	ui.PrimaryButton("Continue").OnClick(next)
})
```

## Positioning

`s.Position(s.Absolute)` takes an element out of its parent's flow and
places it by `Top`, `Right`, `Bottom` and `Left` (`s.Length`, measured
from the parent's edges):

```go
ui.Box().Style(s.Width(44), s.Height(44), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
	ui.Icon(bell).Style(s.FontSize(24))
	ui.Badge("3").Style(s.Position(s.Absolute), s.Top(0), s.Right(0))
})
```

An inset below 0 places it past the parent's edge, as a badge hanging
over a corner: `s.Top(-6), s.Right(-6)`; `s.Offset(-6)` is such an
`s.Length`.

`Start` and `End` place it from the left and the right, swapped right to
left, over `Left` and `Right`. Placed from both sides, automatic margins
(`s.AutoMargin`) take the room left between them: on both sides they
center it, as CSS's.

On an element in the flow, `Top` and the others move it from where the
layout put it, without moving its siblings, as CSS's relative positioning
does: a badge raised a little above its text.

`Attach` takes the element out of the flow too and puts a point of it on
a point of its parent's padding box, which `Top`, `Right`, `Bottom` and
`Left` then move it from: `s.Attach(at, self)` with anchors such as
`s.AnchorTopRight` and `s.AnchorCenter`, or `s.AnchorTopEnd` and
`s.AnchorStart`, which follow the direction.

```go
// A badge centered on the top right corner of its parent.
ui.Badge("3").Style(s.Attach(s.AnchorTopRight, s.AnchorCenter))
```

`s.Position(s.Sticky)` leaves the element in the flow and holds it inside
the scroll containers around it while its parent shows, as CSS's
`position: sticky`: `Top`, `Right`, `Bottom` and `Left` (or `Start` and
`End`) say how far in from their edges it stays. A section's header stays
at the top of a list while its rows scroll under it, and the next header
pushes it away. A sticky element paints above the content that scrolls.

```go
ui.ScrollView().Style(s.Grow(1)).Children(func() {
	for _, day := range days {
		ui.Column().Children(func() {
			ui.Text(day.Title).Style(s.Position(s.Sticky), s.Top(0), s.Background(s.Palette.Background))
			for _, ev := range day.Events {
				eventRow(ev)
			}
		})
	}
})
```

Siblings paint in the order they were made, and later ones take the
pointer first where they overlap. `ZIndex` orders an element among its
siblings, as CSS's `z-index`: a higher value paints above them and takes
the pointer first, a negative one paints under them, still above the
parent's background. The layout, Tab and assistive technology follow the
tree.

```go
// Stacked avatars, the first on top.
for i, u := range users {
	ui.Image(u.Avatar).Style(s.ZIndex(int16(len(users)-i)), s.Margin(0, 0, 0, -8))
}
```

## Overflow and visibility

- **`Overflow`** controls children that extend past the box: `s.Visible`
  (default), `s.Clip` (clips to the box's rounded corners), `s.ClipX` and
  `s.ClipY` (clip at the left and right edges only, or the top and bottom
  only), `s.Scroll` (vertical scrolling), `s.ScrollX` (horizontal
  scrolling) and `s.ScrollBoth`. In a row, what clips sideways or scrolls
  shrinks below the width of its content.
- **`s.Invisible(true)`** hides the element and its children, which keep
  their room but paint nothing and take neither the pointer, the focus nor
  assistive technology, as CSS's `visibility: hidden`.
- **`Element.Hidden(v)`** hides an element and its children while `v`
  (a `bool`, signal, memo or function) is true: it takes no room, paints
  nothing, takes no input, and is hidden from assistive technology, while
  preserving its state, scroll position and signals for when it shows
  again. By contrast, `ui.Show` mounts and disposes its branch's elements
  each time the condition flips.

```go
ui.Column().Hidden(func() bool { return !showDetails.Get() }).Children(func() {
	ui.TextArea(notes)
})
```

To inspect layout boxes, padding and gaps live, open the
[inspector](inspector.md#showing-layouts) and toggle a container's layout
overlay, or call `Debug()` on an element to outline it and every
element inside it, with their padding and margins. To animate size or
position changes, see [Motion](motion.md).

## Grids

`Columns` and `Rows` lay the children out in a grid, as CSS grid does,
with tracks of DIPs, shares of the room and content: see [Grid](grid.md).

```go
var cards = s.Of(s.Columns(s.Repeat(3, s.Fr(1))), s.Gap(12))
```

## Right to left

`Padding`, `Margin` and `Borders` made with `.Logical()`, as
`s.Pad(0, 16, 0, 0).Logical()`, have their right as the end and their left
as the start: right to left, they swap. `Start` and `End` do the same for
positions, and the anchors ending in `Start` and `End` for `Attach`. See
[Right to left](right-to-left.md).
