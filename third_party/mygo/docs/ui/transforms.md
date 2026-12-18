# Transforms

<!-- preview transforms 200 -->

A pose (`s.Pose`, or its parts `s.X`, `s.Scale`, `s.Rotate`, …) moves, scales and rotates an element and
everything inside it where it paints, after layout: the elements around
it stay where the layout put them, and pointer input follows where the
element shows, including through nested poses.

```go
var card = s.Of(
	s.Width(180),
	s.Height(110),
	s.Padding(12),
	s.Gap(8),
	s.X(40), s.Scale(1.05), s.Rotate(8),
)

ui.Column().Style(card).Children(func() {
	ui.Text("Transformed controls")
	ui.TextInput(name)
})
```

## Pose

`s.Pose` takes an `s.Transform`, whose fields each have an attribute of
their own (`s.X`, `s.RotateY`, `s.Perspective`, …):

```go
type Transform struct {
	X, Y               float32
	XPercent, YPercent float32
	Scale              float32
	Rotate             float32
	OriginX, OriginY   s.Fraction
	ScaleX, ScaleY     float32
	SkewX, SkewY       float32
	RotateX, RotateY   float32
	Z                  float32
	Perspective        float32
}
```

- `X` and `Y` translate the element in DIPs.
- `XPercent` and `YPercent` translate by a percentage of the element's
  own laid-out width and height, as CSS's `translate(-50%, -100%)`:
  ```go
  ui.Box().Style(
  	s.Position(s.Absolute),
  	s.Left(at.X),
  	s.Top(at.Y-8),
  	s.TranslatePercent(-50, -100),
  ).Children(callout)
  ```
- `Scale` scales uniformly around the origin (`0` keeps size `1`).
- `Rotate` rotates clockwise in degrees around the origin.
- `OriginX` and `OriginY` set the transform origin as fractions of the
  element's box (`s.Frac(0)` is top-left, `s.Frac(1)` is bottom-right;
  unset is the center `0.5`).
- `ScaleX` and `ScaleY` scale one axis, times `Scale` (`0` keeps `1`).
- `SkewX` and `SkewY` slant the element by degrees, as CSS's `skew`.
- `RotateX` and `RotateY` turn the element in 3D, in degrees, around its
  horizontal and vertical axes through the origin; `Z` moves it toward
  the viewer.
- `Perspective` is how far the viewer is from the element, in DIPs, as
  CSS's `perspective()` (800 looks natural for a card turning over);
  without it, a turn only looks narrower. Each element flattens its 3D
  pose into its parent's plane, as CSS's flat `transform-style`. A run
  of a [`RichText`](text.md#rich-text) turns its words so, about their
  box, as a letter of a title flipping in.

```go
var front = s.Of(s.Pose(s.Transform{Scale: 1, Perspective: 800}), s.BackfaceHidden(true),
	ui.Animate(&ui.Transition{Animation: ui.Smooth}))
var back = s.Of(s.Pose(s.Transform{RotateY: 180, Perspective: 800}), s.BackfaceHidden(true),
	ui.Animate(&ui.Transition{Animation: ui.Smooth}))
```

`s.BackfaceHidden` hides an element, and takes it from the pointer,
while its pose turns its back to the viewer: the two faces of a card
turning over, the back turned 180 degrees more than the front, show one
at a time.

A later attribute wins, so `s.Pose(s.Transform{})` clears a pose a base
style set.

## Transforms in order

A pose always moves, then turns, slants and scales, whatever order its
attributes are given in. `ui.Transforms` composes a list of
`s.Transform`s in the order given instead, each acting on what those
before it made, in 2D or in 3D, around the element's `s.Origin`. Each
`s.Transform` of the list is a pose of its own: set one field of each to
read it as a list of steps.

```go
// Turned 45 degrees, then moved 100 DIPs along the screen's x.
ui.Box().Style(ui.Transforms([]s.Transform{{Rotate: 45}, {X: 100}}))

// A door swinging on its left edge, seen from 600 DIPs in front of it.
ui.Box().Style(s.Origin(0, 0.5), ui.Transforms([]s.Transform{{Perspective: 600}, {RotateY: -40}}))

// Turned in 3D, then moved toward the viewer, then seen in perspective.
ui.Box().Style(ui.Transforms([]s.Transform{{RotateY: 40}, {Z: 50}, {Perspective: 600}}))
```

The element's pose acts after its list. `ui.Transforms` takes a function,
signal or memo of the list too, and a `ui.Transition` with `Pose`
animates a list to another step by step, the shorter one made longer
with steps that do nothing. An empty list takes away the `ui.Transforms`
of a base style. `s.BackfaceHidden` hides the element while its list,
and then its pose, turn its back to the viewer.

## Animating poses

Because a pose is part of the style, states (`s.Hover`, `s.Pressed`,
`s.Focused`), attributes given functions (`s.X(func() float32 { ... })`) and
`s.Enter`/`s.Exit` all animate smoothly with a `ui.Transition` (see [Transitions](transitions.md)):

```go
var tile = s.Of(
	s.Width(80),
	s.Height(50),
	s.Radius(8),
	s.Background(s.Palette.Surface),
	s.Hover(s.Y(-2), s.Scale(1.04)),
	s.Pressed(s.Scale(0.97)),
	ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
)

ui.Box().Style(tile).OnClick(open)
```

With a signal controlling the pose:

```go
expanded := ui.NewSignal(false)

ui.Box().Style(s.Dynamic(func() s.Attr {
	st := s.Of(
		s.Width(80),
		s.Height(50),
		s.Background(s.Palette.Accent),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
	)
	if expanded.Get() {
		st = s.Of(st, s.X(120), s.Rotate(15))
	}
	return st
}))
```

## Transforms in custom drawing

Inside an `Element.Draw` callback, `Painter.Transform(m, fn)` transforms
everything `fn` paints — fills, borders, text, paths and images — by a
projective `ui.Matrix` in DIPs:

```go
// Matrix maps (x, y) to ((A*x + C*y + X)/w, (B*x + D*y + Y)/w), w = G*x + H*y + 1.
m := ui.Matrix{A: 1, D: 1, X: 20, Y: 10}.Then(ui.Matrix{A: 1.2, D: 1.2})
p.Transform(m, func() {
	p.Fill(ui.Rect{W: 40, H: 40}, s.Palette.Accent, 6)
})
```

`ui.Identity` is the identity matrix, and `m.Then(n)` composes `m`
followed by `n`. Non-zero `G` and `H` apply 3D perspective (used by
spinners and game cameras).

## Hit-testing and rendering

Pointer hit-testing unposes window coordinates back through each
element's `Pose` (and its ancestors' poses), so clicks and hovers reach
controls where they appear. `Element.Bounds()` returns the box the
element shows in, as its pose and its ancestors' move it, and
`Element.LayoutBounds()` the box the layout gave it.
`Element.LocalToWindow(x, y)` maps a point of the element's box, from
its top left corner, to the window through those poses, and
`Element.WindowToLocal(x, y)` maps one back, with `ok` false where a
pose flattens the element to a line:

```go
x, y := card.LocalToWindow(0, 0) // the card's top left corner, where its pose shows it
lx, ly, ok := card.WindowToLocal(x, y)
```

Popovers, menus and
tooltips anchor to where their anchor shows, and `ScrollIntoView` and
the focus scroll to where an element shows. A [web
view](web-view.md) in a posed or scaled panel shows its page laid out at
its own size and scaled with the panel.

Metal, Direct3D 11, OpenGL, WebGL 2 and the CPU renderer all draw posed
elements and projective `Painter.Transform` matrices, keeping fills,
borders, shadows, text, paths, images and effects sharp.
