# Tooltip

<!-- preview tooltip 160 -->

`Tooltip` shows a tip once the pointer rests on an element, or when keyboard
focus moves to it from the keyboard, and sets the element's description for
assistive technology:

```go
ui.Button("").Label("Share").Tooltip("Share with others").OnClick(share).Children(func() {
	ui.Icon(shareIcon)
})
```

`Tooltip` takes a `string`, or a signal, memo, or function returning one,
which it follows while showing:

```go
ui.Button("Commit").
	Disabled(func() bool { return staged.Get() == 0 }).
	Tooltip(func() string {
		if staged.Get() == 0 {
			return "Stage changes to commit them"
		}
		return "Commit staged changes"
	}).
	OnClick(commit)
```

## Behavior

- **Timing.** A tip appears after the pointer rests on the element for `0.6`
  seconds (`Theme.TooltipDelay`), or immediately when keyboard focus lands on
  the element. Within two thirds of the delay (`0.4` seconds by default) after
  a tip hides, the next tip appears immediately, so moving across a toolbar
  feels instant.
- **Placement.** The tip goes above the element, centered (`SideTop`, offset
  `6`), or flips below it when there is no room above.
  [`TooltipPlacement`, `TooltipFollowsPointer` and `TooltipAtPointer`](#placement) place it
  otherwise.
- **Dismissal.** Moving the pointer off the element hides the tip. Pressing
  the element or pressing Escape hides it until the pointer (or focus) leaves
  and returns.
- **Scrolling.** The tip hides as the wheel or a touchpad scrolls its element,
  and shows again after the delay once the pointer moves. An element that the
  scroll brings under the pointer shows its tip once the scrolling stops and
  the delay passes.
- **Nesting and disabled elements.** Over nested elements, the innermost
  element's tip shows, and only one tip shows at a time. A disabled element
  still shows its tip under the pointer so it can explain why it is
  unavailable; it still takes no clicks or keyboard focus.

The tip uses `s.Palette.Text` as its background and `s.Palette.Background` for
its text.

## The delay

`Theme.TooltipDelay` controls how long the pointer rests before a tip appears:
`0` is `0.6` seconds, and a negative duration shows tips immediately:

```go
c := ui.Current()
t := *c.Theme()
t.TooltipDelay = 300 * time.Millisecond
c.SetTheme(&t)
```

`Theme.TooltipWarm` controls how long after a tip hides the next one appears
immediately: `0` is two thirds of the delay. A negative duration makes the
pointer rest on every element for the whole delay, even when it comes straight
from an element whose tip shows. That suits a dense list, where tips following
the pointer would cover the rows below.
[`ui.Themed`](styling.md#themes-for-part-of-a-view) sets it for the list alone,
while the toolbar above it keeps the default:

```go
c := ui.Current()
ui.Themed(func() *ui.Theme {
	t := *c.Theme()
	t.TooltipWarm = -1
	return &t
}).Style(s.Background(s.Transparent)).Children(func() {
	ui.For(files, key, func(f File) {
		ui.Text(f.Name).Tooltip(f.Path)
	})
})
```

The theme around the element the pointer comes to decides, and a tip shown for
keyboard focus always appears immediately.

## Placement

`TooltipPlacement` places an element's tip on another side, aligned
another way, or further from it, as any overlay's
[`ui.Placement`](overlays.md); it still flips where there is no room and
stays in the window:

```go
ui.Button("Back").Tooltip("Go back").TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4})
```

`TooltipFollowsPointer` has the tip follow the pointer while it is on the
element. With no axis, the tip goes by the pointer itself, so a wide row's
preview shows where the pointer is rather than over the row's middle.
Along `s.Horizontal` alone, it stays beside the element and follows the
pointer's x, as a chart's value above its plot does, and along
`s.Vertical` its y. A tip shown for the keyboard focus goes by the element:

```go
ui.For(results, key, func(r Result) {
	ui.Row().Style(s.Width(s.Fill)).Tooltip(r.Snippet).TooltipFollowsPointer()
})
chart.Tooltip(value).TooltipFollowsPointer(s.Horizontal)
```

`TooltipAtPointer` places the tip by the pointer as it opens and keeps it
there while the pointer moves on the element, as the system's own tooltips
do, so a rich preview of a list row doesn't slide around while it's read. It
opens where the pointer is again each time: after the pointer leaves and
comes back, or as it moves on to another element whose tip shows at once. It
takes the same axes as `TooltipFollowsPointer`, and a tip shown for the
keyboard focus goes by the element:

```go
ui.For(results, key, func(r Result) {
	ui.Row().Style(s.Width(s.Fill)).Tooltip(r.Snippet).TooltipAtPointer()
})
row.Tooltip(path).TooltipAtPointer(s.Horizontal).TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4})
```

All three work for `ui.TooltipBase`'s tips too.

## Custom tips

A tip shows and goes at once. `c.SetTooltipStyle` styles the window's
tips over the theme's look: their colors, radius and size, or motion of
their own (`ui.Animate` with `Enter` and `Exit` styles):

```go
ui.Current().SetTooltipStyle(s.Of(s.Radius(8), s.Background(s.Palette.Surface), s.TextColor(s.Palette.Text)))
```

`ui.TooltipBase(anchor, text, fn)` gives an element a tooltip whose tip
`fn` makes, with a look of your own, each time it shows; `text` still
describes the element to assistive technology:

```go
ui.TooltipBase(save, "Save (⌘S)", func(tip ui.Element) {
	tip.Style(s.Direction(s.Horizontal), s.Gap(6), s.Padding(4, 8), s.Radius(8), s.Background(s.Palette.Surface))
	ui.Text("Save")
	ui.Text("⌘S").Style(s.TextColor(s.Palette.TextMuted))
})
```

A disabled button showing why in its tooltip keeps the pointer with
`AccessDisabled` in place of `Disabled` (see
[accessibility](accessibility.md#states-and-visibility)).

## Cut text

`TooltipTruncated` shows an element's text whole as its tip, only while
the layout cuts it: a text ending in "…" (`MaxLines`), or one line
(`NoWrap`) wider than its box. On an element without text of its own, as
a button, it is the text inside it:

```go
ui.Text(file.Name).Style(s.MaxLines(1)).TooltipTruncated()
ui.Button(title).Style(s.MaxWidth(160), s.NoWrap(true), s.Overflow(s.Clip)).TooltipTruncated()
```

`Element.Truncated()` returns a reader that follows the same, for a view
that shows the whole text otherwise (see [Text](text.md)). Tips opened inside a `ui.Themed`
take its theme (see [Styling](styling.md#themes-for-part-of-a-view)).

## Accessibility

`Tooltip` sets the element's accessible description, which assistive
technology reads after its name, and renders the floating tip with
`RoleTooltip`. A tip that only repeats the name, as `Tooltip("Close")` on a
button named "Close", sets no description, so that it is not read twice.
