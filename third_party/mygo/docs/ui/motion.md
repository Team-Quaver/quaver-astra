# Motion

<!-- preview motion 220 -->

Motion in MyGo lives below the view. Instead of reading animated numbers
in Go every frame, you describe target styles — through interactive states,
signal bindings, or `Enter` and `Exit` — and give a `*ui.Transition` with
`ui.Animate`. While a transition runs, the engine steps its
retained tracks and repaints (laying out only when `Size` animates),
without running bindings or components. Apps that use no `Transition` or
`ContentTransition` link none of the motion engine.

```go
var card = s.Of(
	s.Width(140),
	s.Height(80),
	s.Radius(12),
	s.Background(s.Palette.Surface),
	s.Hover(s.Background(s.Palette.SurfaceHover), s.Y(-4), s.Scale(1.02)),
	ui.Animate(&ui.Transition{Animation: ui.Snappy}),
)

ui.Box().Style(card).OnClick(open)
```

## Transitions

`ui.Animate` takes a `*ui.Transition`:

```go
type Transition struct {
	Animation Animation
	Colors, Opacity, Radius, Shadow, Pose bool
	Position, Size                        bool
	ClipInset                             bool
}
```

When an element's resolved style changes — from a state (`s.Hover`,
`s.Pressed`, `s.Focused`, `s.Disabled`, `s.Checked`), an attribute that
changes, or a theme switch — `Transition` animates the changed properties from
what the element currently shows to the new target:

- With none of the property flags set, `Transition` animates every
  paint-only property: `Colors` (background, border and text color),
  `Opacity`, `Radius` (`Radius` and each of `Corners`), `Shadow` (`Shadow`
  and `Shadows`, shadow by shadow, a missing one coming from or going to
  transparent), `ClipInset` and `Pose`.
- `ClipInset: true` animates `s.ClipInset` as a wipe revealing the
  element: between insets both in DIPs or both in percent, or to or from
  none.
- Setting one or more flags restricts the transition to those properties.
- `Position: true` glides an element from its previous place in its
  parent to its new layout position (for example, rows reordering in a
  `ui.For`), without laying out on each frame.
- `Size: true` animates width and height changes, laying out the element's
  contents at each intermediate size.
- Changes caused by resizing the window do not animate.

## Animations: springs and curves

`ui.Animation` configures how a transition moves to its target:

- **Springs** (when `Duration == 0`): the zero `Animation` is `ui.Smooth`
  (no overshoot); `ui.Snappy` adds a slight bounce (`0.15`) and
  `ui.Bouncy` a visible one (`0.3`). Springs are solved analytically and
  keep their velocity when retargeted mid-flight, so reversing direction
  mid-motion turns smoothly instead of stopping dead.
- **Curves** (when `Duration > 0`): move along `Ease` (`ui.EaseOut` when
  nil) over `Duration`. Built-in easings are `ui.Linear`, `ui.EaseIn`,
  `ui.EaseOut`, `ui.EaseInOut`, `ui.Bounce(ease)`,
  `ui.CubicBezier(x1, y1, x2, y2)`, or any `func(t float32) float32`.
- **`Delay`** waits before heading toward a new target.

`ui.SpringOptions` describes a spring either perceptually with `Duration`
(500 ms when zero) and `Bounce` (from -1 toward 1), or physically with
`Mass`, `Stiffness` and `Damping` (plus `Precision`, default `0.001`):

```go
gentle := ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: 0.1}}
stiff := ui.Animation{Spring: ui.SpringOptions{Stiffness: 400, Damping: 30}}
fade := ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseInOut}
```

A spring's `Duration` is its **period**, as SwiftUI's `duration`: the time
one swing of the spring would take undamped, not the time it takes to
come to rest. A spring of `Bounce` 0 covers 95% of its way in about three
quarters of `Duration` and 99% in about `Duration`, then creeps the rest,
resting after about one and a half times `Duration` (`SettleTime()` tells
when). So a spring of 300 ms is quicker than a 300 ms curve easing in
and out, which is halfway there at 150 ms; pick a spring's `Duration` by
how it looks, not from a curve's.

`SpringOptions.Progress(t)` and `SpringOptions.SettleTime()` evaluate a
spring directly (for example, when driving frame-by-frame video renders).

## Poses

`s.Pose` (and its parts `s.X`, `s.Scale`, `s.Rotate`, …) moves, scales
and rotates an element after
layout: siblings stay where layout placed them, and hit testing follows
the posed element.

- `X`, `Y`: translation in DIPs.
- `XPercent`, `YPercent`: translation as a percentage of the element's
  own width and height.
- `Scale`: uniform scale (`0` keeps `1`).
- `Rotate`: clockwise rotation in degrees.
- `OriginX`, `OriginY`: transform origin as `s.Fraction` of the box
  (center when unset).
- `ScaleX`, `ScaleY`, `SkewX`, `SkewY`: one axis's scale and slants.
- `RotateX`, `RotateY`, `Z`, `Perspective`: turns and moves in 3D (see
  [Transforms](transforms.md)), with `s.BackfaceHidden` for the two
  faces of a card turning over.

A later attribute wins: `s.Pose(s.Transform{})` takes away a pose set
before it.

```go
open := ui.NewSignal(false)
slide := s.Of(
	s.Width(120),
	s.Height(80),
	s.Radius(12),
	s.Background(s.Palette.Accent),
	ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
)

ui.Box().Style(s.Dynamic(func() s.Attr {
	if open.Get() {
		return s.Of(slide, s.X(200))
	}
	return slide
})).OnClick(func() { open.Set(!open.Peek()) })
```

## Entering and leaving

`s.Enter` and `s.Exit` animate elements appearing and disappearing
in `Show`, `For`, `Dynamic` and overlays (`Popover`, `Dialog`):

- **`Enter`** is merged over the element's style as its starting state
  when it mounts inside an existing parent (an initial page or dialog
  opening all at once does not trigger every child's `Enter`).
- **`Exit`** is the target style when the element is removed. While
  exiting, the element stays painted in place — taking no layout room,
  pointer input, keyboard focus or accessibility — until its tracks reach
  the `Exit` style, when it is removed. Its siblings take its room in the
  frame it starts leaving (gliding there if their `Transition` animates
  `Position`); `s.Collapse` in its `Exit` gives the room back over the
  animation instead. An element without an `Exit` and a `Transition` goes
  at once.
- On `ui.Dialog`, giving the panel `Transition`, `Enter` and `Exit`
  automatically fades the backdrop in and out alongside it.
- `s.Collapse` in an `Enter` or `Exit` grows the element in and
  collapses it out along its parent's direction, moving its siblings;
  `s.Blur` crosses through a blur.
- `Transition.ExitDuration`, `ExitEase` and `ExitDelay` time the way out
  apart from the way in; `AfterExits` holds an element appearing while
  its siblings leave until they are gone; `Element.ChildExit` sends the
  children leaving to a style chosen as they go, as a wizard's page
  going the way of the step that sent it away. It applies only to
  children that have an `Exit` of their own (and a `Transition`): one
  without goes at once.
- A row of a `For` whose key comes back while it leaves comes back from
  where it shows.

```go
var toastCard = s.Of(
	s.Padding(10, 14),
	s.Radius(8),
	s.Background(s.Palette.Surface),
	ui.Animate(&ui.Transition{Animation: ui.Snappy}),
	s.Enter(s.Opacity(0), s.Y(8), s.Scale(0.96)),
	s.Exit(s.Opacity(0), s.Y(-6)),
)

ui.Show(visible, func() {
	ui.Box().Style(toastCard).Children(func() { ui.Text("Saved") })
})
```

## Shared elements

`Transition.Match` gives an element an identity it shares with another,
as a photo's thumbnail in a grid and the photo in its detail view: an
element with a `Match` appearing where one with an equal `Match` showed
in the frame before comes from there, from its box and in its look, even
from another parent, as SwiftUI's `matchedGeometryEffect`. With `Fly` on
both, the new one fades in over the old one, which goes with it, fading
out; `ScaleContent` scales the element laid out once at its size rather
than laying out its content at each size on the way. Use a type of your
own for the identity:

```go
type photoID int

var thumb = ui.Animate(&ui.Transition{Animation: ui.Smooth, Match: photoID(p.ID)})
```

## Gestures

`Element.Draggable` lets the pointer move an element from its place by
an offset, a `*ui.Signal[ui.Point]`: the element follows the pointer
along `Axis`, held within `Bounds` (pulled past them, it goes less and
less far, as iOS's content does, unless `Rigid`), and once let go it
springs to where `Snap` chooses from where the throw would carry it.
Setting the offset moves it there too. A drag moves the element by a
pose and lays nothing out:

```go
offset := ui.NewSignal(ui.Point{})
ui.Box().Style(sheet).Draggable(offset, ui.DraggableOptions{
	Axis:   s.Vertical,
	Bounds: &ui.Rect{H: 400},
	Snap:   ui.Nearest(ui.Point{}, ui.Point{Y: 200}, ui.Point{Y: 400}),
})
```

`OnDragEnd` gets the pointer's velocity as it lets go, and `Dragging`
follows whether it drags. The offset is where the element goes; `Shown`,
a `*ui.Signal[ui.Point]`, follows where it shows, under the pointer and
then frame by frame as it glides to rest, as Framer Motion's `x` and `y`
motion values, and `OnSettle` runs as it comes to rest there, as
`onDragTransitionEnd`. A cover flow flung through its covers needs no
`OnPointer` of its own:

```go
at, shown := ui.NewSignal(ui.Point{}), ui.NewSignal(ui.Point{})
ui.Row().Style(coverRow).Draggable(at, ui.DraggableOptions{
	Axis:     s.Horizontal,
	Bounds:   &ui.Rect{X: -float32(len(covers)-1) * coverW, W: float32(len(covers)-1) * coverW},
	Snap:     func(p ui.Point) ui.Point { return ui.Point{X: float32(math.Round(float64(p.X/coverW))) * coverW} },
	Shown:    shown,                                       // the covers turn by it as it glides
	OnSettle: func(p ui.Point) { app.current.Set(int(-p.X / coverW)) },
})
```

Each frame of the glide runs only the bindings that read `Shown`; a
press catches the element on the way, and `OnSettle` waits for it to
rest. `ui.Project(value, velocity)` returns where a throw comes to rest
and `ui.Rubberband(value, lo, hi, size)` holds a value as iOS holds
content pulled past its edges, for gestures of your own.

## In view and scrolling

`Element.InView(ui.InViewOptions{Margin, Amount})` returns a
`ui.Reader[bool]` that follows whether some of the element (at least
`Amount` of it) showed in the last frame, within the scroll containers
and clips around it: to bring content in as it scrolls into view, or
load it as it nears. `Element.ScrollTo(x, y, ui.Smooth)` scrolls a
container smoothly, and `Element.ScrollIntoView` shows an element, at
`Align`, with an optional `Animation` (see [Scroll view](scroll.md)).

## Content transitions

`Element.ContentTransition` animates what an element shows as it
changes: a `ui.Text`'s, `ui.Textf`'s or `ui.Spans` paragraph's string, a
`ui.Icon`'s SVG, a `ui.Image`'s picture. By default, the old text
crossfades into the new text. With `Numeric: true`, only the characters
that changed roll up (when a number grows) or down (when it shrinks)
while unchanged characters stay still:

```go
ui.Textf("%d", count).
	Style(s.FontSize(32), s.FontWeight(s.Bold)).
	ContentTransition(ui.ContentTransition{Numeric: true, Animation: ui.Snappy})
```

With `Morph: true`, the characters both texts have move from where they
were to where they are, to their size and color, while the others fade
out or in, as Keynote's Magic Move by characters: words reflowing, a
title rewritten, letters rearranged. The characters pair along the
longest sequence the texts share, then with the nearest of the same
characters left. A text changing again on its way morphs from where its
characters show. A text with a `Transition.Match` morphs from the
characters of the text with the same `Match` that showed before, as its
box flies from that one's:

```go
type heading struct{}

title := s.Of(s.FontSize(13), ui.Animate(&ui.Transition{Animation: ui.Snappy, Match: heading{}}))
ui.Text(item.Name).Style(title).ContentTransition(ui.ContentTransition{Morph: true, Animation: ui.Snappy})
```

An `Icon` or `Image` given a function, signal or memo of its source
follows it; with a `ContentTransition`, the old icon shrinks away as the
new one grows in, as SwiftUI's replace symbol effect, and an image
crossfades:

```go
ui.Icon(func() *ui.SVG {
	if muted.Get() {
		return speakerOff
	}
	return speakerOn
}).ContentTransition(ui.ContentTransition{})
```

Content transitions run purely in paint frames: changing the content
runs the binding that gave it, and the frames that follow paint without
running a binding or laying anything out. Under Reduce Motion, they all
fall back to a crossfade. Apps that never call `ContentTransition` link
none of their code.

## Animated values

A transition animates what a style says. For a number a style cannot
say, such as a value a `Draw` paints with, a number a text shows, or a
pose a drag hands on to a spring, use an animated value: a `*ui.Animated`
moves to its targets on the window's frames, and whatever reads it with
`Get` (a style binding, `ui.Text`, a memo) follows it frame by frame.
Each frame runs only the bindings that read it, and the window asks for
frames only while one moves. To move or fade an element with it, bind
it to the element's pose or opacity instead (see
[Poses and opacity at paint](#poses-and-opacity-at-paint)):

```go
x := ui.NewAnimated(0, ui.Snappy)
ui.Box().Style(s.Dynamic(func() s.Attr {
	return s.Of(s.Width(40), s.Height(40), s.Background(s.Palette.Accent), s.X(x.Get()))
}))
ui.Button("Move").OnClick(func() { x.Set(200) })
```

- `ui.NewAnimated(v, animation)` starts at `v`. `Set(target)` heads to
  `target` with that animation, and `Animate(target, animation)` heads
  there with another one. A spring retargeted mid-flight keeps its
  velocity, even from a curve.
- `ui.AnimateTo(target, animation)` follows a function of signals,
  heading to each new value it returns. `ui.Spring(target, options...)`
  is `AnimateTo` with a spring:

  ```go
  open := ui.NewSignal(false)
  height := ui.AnimateTo(func() float32 {
  	if open.Get() {
  		return 240
  	}
  	return 0
  }, ui.Smooth)
  ```

- `Get` reads the value (tracked), `Peek` reads it untracked, and
  `Textf("%.0f", x)` shows it. `Target` is where it is heading,
  `Velocity` how fast it goes in units per second, and `Settled`
  (tracked) whether it rests. To act once a value arrives, watch
  `Settled`: `ui.Watch(x.Settled, func(rest, _ bool) { ... })`.
- `Jump(v)` moves it at once, as a drag does. Jumps close together give
  it the velocity a spring starts from after them. You can also set
  that velocity directly with `SpringOptions.Velocity`.
- `Stop` stops it where it is.
- `ui.Project(value, velocity)` is where a fling would carry a value as
  iOS's scroll views decelerate, and is useful for choosing a spring's
  target. `ui.Rubberband(value, lo, hi, dimension)` holds a dragged value
  within its bounds the way iOS holds content dragged past its edges.

An animated value belongs to the window whose view, handler or effect
makes it. It stops for good when the component, branch or row that made
it goes.

### Poses and opacity at paint

An attribute given a function reading an animated value runs a binding
each frame, and the engine merges, interns and compares the style, though
only a pose or an opacity changed. For those two, give the element the
value itself: `ui.LivePose` and `ui.LiveOpacity` apply it at paint, with
no binding, no style and no layout. Hit testing and assistive technology
find the element where it shows, partial redraws damage only where it
was and where it goes, and Reduce Motion applies as it does to the value:

```go
x := ui.NewAnimated(0, ui.Snappy)
fade := ui.NewAnimated(1, ui.Animation{Duration: 200 * time.Millisecond, NonMotion: true})
ui.Box().Style(card).Style(ui.LivePose(ui.AnimatedPose{X: x})).Style(ui.LiveOpacity(fade))
ui.Button("Move").OnClick(func() { x.Set(200); fade.Set(0.5) })
```

- `ui.LivePose` takes a `ui.AnimatedPose` of animated values (`X`, `Y`,
  `Scale`, `Rotate`; a nil part moves nothing), which move the element
  without running a binding. It also takes an `s.Transform`, or a
  function, signal or memo giving one, which runs a small binding that
  sets only the pose, for poses computed from several values:
  `ui.LivePose(func() s.Transform { return s.Transform{X: x.Get(), Rotate: 90 * k.Get()} })`.
- `ui.LiveOpacity` takes an animated value, a number, or a function,
  signal or memo of a `float32`.
- Give each once per element, out of states and `s.When`.
- They go over the style's pose and opacity, so that a `Transition`,
  `Enter` or `Exit` of the style still plays: translations and angles
  add, scales and opacities multiply, and an origin or a perspective
  given replaces the style's.

On an M5, 1,000 boxes each moved by its own animated value take about
0.23 ms a frame this way, and about 0.27 ms through an attribute given a
function each (`BenchmarkLivePose1000`, `BenchmarkAttrPose1000` in `ui`).

### Keyframes and loops

`ui.Keyframes(frames, options...)` plays a sequence of `ui.Keyframe`s
(`At`, `Value`, and the `Ease` of the segment arriving there), from the
first frame's value, and holds the last. `Play(frames, options...)`
plays it again, or plays other frames, from where it shows.
`ui.KeyframeOptions` takes `Repeat` (`ui.RepeatForever` for ever),
`Alternate`, `Delay` and `RepeatDelay`:

```go
pulse := ui.Keyframes([]ui.Keyframe{
	{At: 0, Value: 1},
	{At: 150 * time.Millisecond, Value: 1.2, Ease: ui.EaseOut},
	{At: 400 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
})
```

`ui.Loop(period, ease)` goes from 0 to 1 over and over, for as long as
its component lasts. A spinner turns by `360 * spin.Get()` degrees with
`spin := ui.Loop(time.Second, ui.Linear)`. `c.DisableAnimations()` does
not stop a loop, nor any sequence repeating for ever: it has no target to
go to at once. What repeats for ever, a loop, keyframes or a timeline,
holds still while the element it was made in is hidden, as in a page a
router keeps, and the window asks for no frames for it. It goes on from
where the time puts it as the element shows again.

### Timelines

A `*ui.Timeline` places tweens on one playhead, so that they play as a
choreography: one after the other, together, at times, or at labels.
`Tween` returns a memo of the tween's value at the playhead, which
bindings read:

```go
tl := ui.NewTimeline(ui.TimelineOptions{})
x := tl.Tween(ui.Tween{From: 0, To: 200, Duration: 400 * time.Millisecond, Ease: ui.EaseOut})
fade := tl.Tween(ui.Tween{From: 0, To: 1, Duration: 200 * time.Millisecond}, ui.WithPrevious(100*time.Millisecond))
tl.Label("settled")
y := tl.Tween(ui.Tween{From: 0, To: -20, Duration: 300 * time.Millisecond}, ui.AtLabel("settled", 0))

ui.Box().Style(s.Dynamic(func() s.Attr {
	return s.Of(s.Opacity(fade.Get()), s.Translate(x.Get(), y.Get()))
}))
```

- Placements: a tween starts after the one before it by default.
  `ui.AfterPrevious(offset)` and `ui.WithPrevious(offset)` place it after
  or with the one before, `ui.AtTime(t)` at a time, and
  `ui.AtLabel(name, offset)` at a label that `Label` placed.
- `ui.TimelineOptions` takes `Repeat`, `Alternate`, `Delay`,
  `RepeatDelay` and `Paused` (do not play at once).
- Methods: `Play`, `Pause`, `Restart`, `Reverse`, `Seek(d)` and
  `SeekProgress(p)` control the playhead. `Time`, `Progress` and
  `Settled` are tracked reads, and `Duration` and `Playing` are not.

### Animated colors

`ui.NewAnimatedColor(color, animation)` is a color that goes to the colors
`Set` gives it, as an animated number does, mixed as transitions mix
colors: with premultiplied alpha, so that a color fading in from
transparent keeps its hue, and in Oklab with `Animation.Oklab`. It is
for a color a style cannot say, such as one a `Draw` paints with; a
style's colors animate with its `Transition`. `ui.AnimateColorTo(target,
animation)` follows a function of signals:

```go
ink := ui.NewAnimatedColor(s.Palette.Text, ui.Animation{Duration: 200 * time.Millisecond})
chart := ui.Box().Draw(func(p *ui.Painter, r ui.Rect) { p.Fill(r, ink.Peek(), 4) })
ui.Watch(ink.Get, func(_, _ s.Color) { chart.Repaint() })
ui.Button("Alert").OnClick(func() { ink.Set(s.Palette.Danger) })
```

`Get`, `Peek`, `Target`, `Settled`, `Animate`, `Jump` and `Stop` work as
an animated number's. As changing a color moves nothing, it still
changes smoothly under Reduce Motion. At rest it is the color it was
given, so a color of the theme follows the theme.

Under Reduce Motion, animated values go to their targets at once,
keyframes and timelines end at their last values, and loops rest at 1.
Those that repeat for ever, loops included, play again once Reduce
Motion ends.
For values that move nothing on screen, such as an opacity, set
`Animation.NonMotion`, `KeyframeOptions.NonMotion` or
`TimelineOptions.NonMotion` to keep them animating.

## Frame loops

`ui.OnFrame(fn)` runs `fn` once a frame, paced by the display, for
simulations, games and drawings that move on their own. `fn` gets a
`ui.Frame` with the frame's time (`Now`) and the time since it last ran
(`Delta`), and returns whether to keep running. What it sets shows in the
same frame. The window asks for frames only while a loop runs:

```go
var dial ui.Element
angle := 0.0
spin := ui.OnFrame(func(f ui.Frame) bool {
	angle += 90 * f.Delta.Seconds()
	dial.Repaint()
	return true
})
dial = ui.Box().Style(s.Width(80), s.Height(80)).Draw(func(p *ui.Painter, r ui.Rect) {
	// paint at angle
})
ui.Button("Stop").OnClick(spin.Stop)
```

The returned `*ui.FrameLoop` has `Start`, `Stop` and `Running`, and goes
with the component that made it. All of a window's loops run in one batch
before the frame's transitions, so a binding that reads what several
loops set runs once a frame. A loop that only repaints a `Draw` runs no
binding and lays nothing out.

For a single drawing that moves with time, `Element.Draw` can also pace
itself with `p.Now()`, `p.AnimationFrame()` and `p.ReduceMotion()` (see
[Drawing](drawing.md#visible-area-states-and-frame-by-frame-animation)).
For work at a slower pace, the window's timers (`c.After`, see
[Views](views.md#the-windows-services)) repaint only when due.
`examples/blackhole` and `examples/confetti` move on frame loops;
`examples/wind` paces itself with timers.

## After a frame

`ui.AfterFrame(fn)` runs `fn` after each frame the window lays out and
presents, for as long as the component calling it lasts. It is for what is
placed by where the frame put other things, where no element is there to
attach to (`ui.AttachTo`, see [Overlays](overlays.md)), such as a menu
beside a caret that a `Draw` paints:

```go
at := ui.NewSignal(ui.Point{})
ui.AfterFrame(func() {
	r := canvas.Bounds()
	at.Set(ui.Point{X: r.X + caretX, Y: r.Y + caretY})
})
ui.Overlay(func() {
	ui.Text("Suggestions").Style(s.Position(s.Absolute), s.Dynamic(func() s.Attr {
		return s.Of(s.Left(at.Get().X), s.Top(at.Get().Y))
	}))
})
```

What `fn` sets shows in the next frame, and a signal set to the value it
has asks for none. `AfterFrame` asks for no frames itself: a window at
rest runs nothing. To follow an element's size alone, read `el.Size()`.

## Less motion, out-of-sight windows and testing

When the desktop asks for less motion (`c.Preferences().ReduceMotion`),
properties that move things (`Pose`, `Position`, `Size`) jump to their
targets at once, while `Colors`, `Opacity`, `Radius`, `Shadow` and text
crossfades still transition smoothly.

An app with a motion setting of its own, as "Reduce motion: System, On,
Off", passes it to `c.SetMotion`: `ui.MotionReduced` moves less where the
desktop asks for full motion, `ui.MotionFull` moves fully where it asks
for less (Windows' "Adjust for best performance" turns animations off for
every app), and `ui.MotionSystem`, the default, follows the desktop
again. `c.Preferences().ReduceMotion` then tells what the window does, and
every animation that follows it does as it says, wheel scrolling and
Markdown's reveal included:

```go
ui.Current().SetMotion(app.motion.Get()) // ui.MotionSystem, MotionReduced or MotionFull
```

Windows draw animation frames only while tracks are moving, and draw no
frames while the window is out of sight (hidden, minimized, on another
Space, or fully covered on macOS; background browser tab; minimized on
Windows and X11). Because transitions are solved by wall-clock time,
an animation running when a window hides resumes at where time puts it
when the window returns. Compute custom motion from timestamps rather
than frame counts, and keep polling or background work in goroutines
rather than `Draw`.

`c.DisableAnimations()` has the changes made until the next frame go to
their targets at once, as SwiftUI's `disablesAnimations`: for a change
that should not show as motion, as restoring a window's state or jumping
to a search result. `Animation.Oklab` mixes colors on the way in Oklab
rather than sRGB, so the midpoints of two saturated colors keep their
lightness.

In tests on `ui.Tester`, advance the clock with `t.Advance(d)`, inspect
`t.Animating()` (true while a transition, an animated value, a timeline
or a frame loop moves) and `t.FrameRequested()`, and toggle reduced
motion with `t.SetReduceMotion(true)`. A `ui.Recorder` runs frame loops
at the video's times.
