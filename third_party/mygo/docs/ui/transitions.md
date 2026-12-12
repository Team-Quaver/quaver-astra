# Transitions

<!-- preview transitions 230 -->

`ui.Animate` animates changes to an element's resolved style —
whether driven by an attribute that changes, a state (`s.Hover`,
`s.Pressed`, `s.Focused`, `s.Disabled`, `s.Checked`), a theme change,
or layout movement. Your view declares where things belong; the engine
retains animation tracks on the element and steps them on paint frames
without re-running bindings or components.

```go
var rowStyle = s.Of(
	s.Padding(8),
	s.Background(s.Palette.Surface),
	s.Hover(s.Background(s.Palette.SurfaceHover)),
	ui.Animate(&ui.Transition{Animation: ui.Snappy, Position: true, Colors: true, Opacity: true, Pose: true}),
	s.Enter(s.Opacity(0), s.Y(-8)),
	s.Exit(s.Opacity(0), s.X(24)),
)

ui.Column().Style(s.Gap(6)).Children(func() {
	ui.For(items, func(it Item) int { return it.ID }, func(it Item) {
		ui.Row().Style(rowStyle).Children(func() {
			ui.Text(it.Title).Style(s.Grow(1))
			ui.Button("Remove").OnClick(func() { remove(it.ID) })
		})
	})
})
```

Rows added enter smoothly, rows removed exit without taking layout room,
and the remaining rows glide into their new positions.

Apps whose styles never set a `*ui.Transition` or `ContentTransition`
link none of the animation engine.

## Animations

`ui.Transition` takes a `ui.Animation` (when left zero, it uses
`ui.Smooth`):

- **Springs** (`Duration == 0`): physics-based springs that preserve
  velocity when retargeted mid-flight. Use the built-in presets
  `ui.Smooth`, `ui.Snappy` and `ui.Bouncy`, or configure
  `ui.SpringOptions{Duration, Bounce}` (or physical `Mass`, `Stiffness`,
  `Damping`, plus `Precision`).
- **Curves** (`Duration > 0`): run for `Duration` along `Ease`
  (`ui.EaseOut` when nil; also `ui.Linear`, `ui.EaseIn`, `ui.EaseInOut`,
  `ui.Bounce(ease)`, and `ui.CubicBezier(x1, y1, x2, y2)`).
- **`Delay`**: holds a change for `Delay` before starting toward the new
  target.
- **`Oklab`**: mixes colors on the way in Oklab rather than sRGB, so the
  midpoints of two saturated colors keep their lightness and saturation.

```go
var (
	quickFade = &ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}}
	springy   = &ui.Transition{Animation: ui.Snappy}
	staggered = &ui.Transition{Animation: ui.Animation{Spring: ui.Snappy.Spring, Delay: 40 * time.Millisecond}}
)
```

## What animates

`ui.Transition` chooses which properties animate:

```go
type Transition struct {
	Animation Animation
	Colors, Opacity, Radius, Shadow, Pose bool
	Position, Size                        bool
	Width, Height                         bool

	ExitDuration time.Duration
	ExitEase     Easing
	ExitDelay    time.Duration
	AfterExits   bool

	Match        any
	Fly          bool
	ScaleContent bool
}
```

- When none of the booleans are set, all five paint-only properties
  animate: `Colors` (background, border and text colors), `Opacity`,
  `Radius`, `Shadow` and `Pose`.
- `Position` glides the element when layout moves it within its parent
  (such as rows of a `ui.For` reordering). Moving with a scrolling parent
  is not a position change.
- `Size` animates width and height, laying out the element's content at
  each intermediate size. `Width` or `Height`, in its place, animates one
  of them alone, as CSS's `transition-property` names one: the other
  follows the layout at once, as a panel springing open while the split
  view holding it is dragged taller.

Neither `Position` nor `Size` (nor `Width` or `Height`) animates unless
explicitly enabled, and changes caused by resizing the window never
animate.

```go
var (
	sidebarOpen = ui.NewSignal(true)
	sidebarTr   = &ui.Transition{Animation: ui.Snappy, Size: true}
)

ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
	ui.Column().Style(s.Dynamic(func() s.Attr {
		w := float32(56)
		if sidebarOpen.Get() {
			w = 240
		}
		return s.Of(s.Width(w), s.Overflow(s.Clip), ui.Animate(sidebarTr))
	})).Children(sidebar)
	ui.Column().Style(s.Grow(1)).Children(mainPane)
})
```

## Coming and going (`Enter` and `Exit`)

`s.Enter` is merged over the element's style as the starting state
when it first appears, and `s.Exit` is merged as the target state
when it leaves (`ui.Show`, `ui.For`, `ui.Dynamic`, or closing an overlay
like `Dialog` or `Popover`):

```go
var popupStyle = s.Of(
	s.Background(s.Palette.Surface),
	s.Radius(12),
	s.Padding(16),
	ui.Animate(&ui.Transition{Animation: ui.Snappy}),
	s.Enter(s.Opacity(0), s.Y(6), s.Scale(0.95)),
	s.Exit(s.Opacity(0), s.Y(6), s.Scale(0.95)),
)
```

An element animates from `Enter` only when its parent was already laid
out in the previous frame, so a page or dialog opening all at once does
not animate every descendant inside it. When an element leaves, it stays
rendered while animating to `Exit`, taking no layout room, no pointer or
keyboard input, and hidden from assistive technology; a `Dialog`'s
backdrop fades automatically with its panel.

The layout of what leaves:

- **It takes no room.** As it starts leaving, its siblings are laid out
  as if it were gone, at once: they move into its place in that frame (or
  glide there, if their `Transition` animates `Position`), while it is
  painted where it was laid out last, over or under them, as its `Exit`
  takes it. A list whose leaving row should push the others as it goes
  gives that row `Collapse` in its `Exit`, which hands its room back over
  the animation instead.
- **Only what has an `Exit` and a `Transition` lingers.** An element
  without them goes in the frame it is removed (what is inside a leaving
  element goes with it, as it shows).
- **`ChildExit` applies only to children that have an `Exit`.** It
  replaces the `Exit` they leave to, not whether they leave animated: a
  child without an `Exit` and a `Transition` goes at once under a
  `ChildExit` as elsewhere.

- `s.Collapse` in an `Enter` or `Exit` takes the element's room away
  along its parent's direction, its content clipped rather than laid out
  smaller, so it grows in and collapses out, moving its siblings; as a
  style that changes, it opens and closes a panel.
- `s.Blur` blurs the element and what is inside it by that many
  DIPs, for an `Enter` or `Exit` crossing through a blur. The element
  renders into a layer, which is then drawn blurred with its `Pose` and
  `Opacity`, so it comes into focus as it fades in where its pose puts
  it:

  ```go
  var toastStyle = s.Of(
  	s.Background(s.Palette.Surface),
  	s.Padding(12),
  	ui.Animate(&ui.Transition{Animation: ui.Smooth}),
  	s.Enter(s.Opacity(0), s.Blur(8)),
  	s.Exit(s.Opacity(0), s.Blur(8), s.TranslatePercent(0, 20)),
  )
  ```
- `ExitDuration`, `ExitEase` and `ExitDelay` time the way out apart from
  the way in (a negative `ExitDelay` does not wait for the animation's
  `Delay`).
- `AfterExits` holds an element appearing while siblings of it leave: it
  takes its place unseen and comes in once they are gone, so its parent
  shows one at a time.
- `Element.ChildExit(v)` sends the children leaving the element to `v`
  rather than to their own `Exit`, for a way out only known as they go:

```go
ui.Box().ChildExit(s.Dynamic(func() s.Attr {
	return s.Of(s.Opacity(0), s.X(-40*dir.Get()))
})).Children(step)
```

A row of a `For` whose key comes back while it leaves comes back from
where it shows, and goes on to its place.

## Shared elements (`Match`)

`Match` gives an element an identity it shares with another, as a
photo's thumbnail in a grid and the photo in its detail view: an element
with a `Match` appearing where one with an equal `Match` showed in the
frame before comes from there, from its box and in its look, even from
another parent. `Fly` on both fades the new one in over the old one,
which goes with it, fading out; `ScaleContent` shows the change of size
by scaling the element laid out once, so its text keeps its lines. Use a
type of your own for the identity, so it is no other's. A
[router](navigation.md) with `PageMatch` lets pages' elements match.

## Content transitions

`Element.ContentTransition` animates what an element shows as it
changes: the string of a `ui.Text`, `ui.Textf` or `ui.Spans`, the SVG
of a `ui.Icon`, the picture of a `ui.Image`. By default the old text
crossfades to the new one; with `Numeric: true`, only the characters that
changed roll up or down while unchanged digits stay still:

```go
ui.Textf("%d", count).
	Style(s.FontSize(32), s.FontWeight(s.Bold)).
	ContentTransition(ui.ContentTransition{Numeric: true, Animation: ui.Snappy})
```

With `Morph: true`, the characters the old and the new text share move
from where they were to where they are, growing or shrinking to their
size and going to their color, while those of the old text alone fade
out and those of the new fade in, as Keynote's Magic Move by characters.
A `RichText` morphs too, as the words of the texts inside it change, and
so does a paragraph of `ui.Spans`, its characters going to the colors of
their runs, its lines and highlights fading:

```go
ui.Text(func() string {
	if expanded.Get() {
		return "Daily deals"
	}
	return "Deals"
}).ContentTransition(ui.ContentTransition{Morph: true, Animation: ui.Snappy})
```

A text with a `Match` and a `Morph`, appearing where another with the
same `Match` and a `Morph` showed, morphs from that one's characters as
its box comes from that one's: a card's title becomes the detail page's
heading, letter by letter. It does not fade in, even with `Fly`: its
characters do.

An `Icon` or an `Image` given a function, signal or memo follows it. With
a `ContentTransition`, the old icon shrinks away as the new one grows in,
as SwiftUI's replace symbol effect, and an image's old picture fades out
as the new one fades in:

```go
ui.Icon(func() *ui.SVG {
	if playing.Get() {
		return pauseIcon
	}
	return playIcon
}).ContentTransition(ui.ContentTransition{Animation: ui.Snappy})

ui.Image(func() ui.ImageSource { return photos[shown.Get()] }).
	Fit(ui.Cover).
	ContentTransition(ui.ContentTransition{})
```

An image takes the size of the picture it shows, unless its style sizes
it. Changing its content runs only the binding that gave it: the frames
of the transition paint, and lay out nothing.

## Reduced motion

While the desktop asks for less motion (`c.Preferences().ReduceMotion`,
or `tt.SetReduceMotion(true)` in tests), `Pose`, `Position` and `Size`
snap immediately, and `ContentTransition` crossfades instead of rolling,
morphing or scaling icons.
`Colors`, `Opacity`, `Radius` and `Shadow` still animate smoothly so
fades play in place. Frames are only requested while tracks are moving.

`c.DisableAnimations()` has the changes made until the next frame go to
their targets at once, transitions, router pages and all: for a change
that should not show as motion, as restoring a window's state. A theme
change then takes its colors at once too, instead of cross-fading them;
called in a watch of `c.Theme()`, it ends the cross-fades the change
began, so that the window takes the system's new appearance in one frame.

## Whether an element moves

`Element.Transitioning()` returns a reader of whether the element's
transition, or a spring of its `Draggable`, moved it, changed its colors
or its pose in the window's last frame. It changes after the frame that
set the element moving or brought it to rest, as a pager settling a page
only once its spring arrived:

```go
moving := page.Transitioning()
ui.Watch(moving.Get, func(on, _ bool) {
	if !on {
		settle()
	}
})
```
