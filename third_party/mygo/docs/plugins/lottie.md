# Lottie

The Go-only `plugins/lottie` package plays a bounded subset of Lottie JSON
in native UI. It renders vector shapes through MyGo's public painter;
it does not need a JavaScript runtime, an npm package, a native library,
or registration with `mygo.Use`.

## Load and show

Load once, keep one player per place it shows, and show it with
`lottie.View`, an element. The player starts automatically. The element
is the composition's size in DIPs unless its style says otherwise; the
composition fits inside it with its aspect ratio preserved and is
centered, and nothing it draws shows outside its own rectangle, as in
other Lottie players. Paths are rasterized at the size they are drawn, so
a small composition drawn large stays sharp.

```go
import (
    _ "embed"

    "github.com/egoist/mygo/plugins/lottie"
    s "github.com/egoist/mygo/style"
    "github.com/egoist/mygo/ui"
)

//go:embed success.json
var data []byte

// During initialization; handle the error before showing the view:
animation, err := lottie.Load(data)
if err != nil {
    return err
}
player := animation.NewPlayer(lottie.PlayerOptions{Loop: true})

// In a view, with that same player:
lottie.View(player).Label("Saved").Style(s.Width(200), s.Height(200))
```

Assistive technology sees the element as an image: name it with
`Label`, and put essential state in text as well.

`Load` owns the decoded data. An animation can be shared by several
players, each with its own clock. `Width`, `Height`, `FrameRate`, and
`Duration()` describe the composition. Editing the exported metadata
does not change playback. A zero-value player draws nothing.

To draw a player in an element of your own, beside other drawing, call
its `Draw` from the element's `Draw`, and call the element's `Repaint`
after changing the player while it is paused:

```go
ui.Box().Style(s.Width(200), s.Height(200)).Draw(player.Draw)
```

## Playback

`NewPlayer()` plays once. `NewPlayer(lottie.PlayerOptions{Loop: true})`
repeats, and `Paused: true` starts it paused on its first frame. `Speed`
is a positive multiplier; zero, negative and non-finite values use 1.
`Duration()` returns composition time, independent of speed.

| Method | Behavior |
| --- | --- |
| `Play()` | Resume from the current position. At the end of a one-shot animation, reset or seek before playing again. |
| `Pause()` | Hold the last painted position. |
| `Seek(time.Duration)` | Choose a composition time, clamped between zero and duration. Keep the playing or paused state. |
| `Reset()` | Seek to zero, keeping the playing or paused state. |
| `Position()` | The composition time it shows. |
| `Playing()` | Whether it is playing: not paused, and looping or not at its end. |
| `Draw(*ui.Painter, ui.Rect)` | Draw the current frame and ask for another paint while playback is active. |

A player is used on the main thread, as `ui.Timeline` is: control it from
handlers, and the views that show it paint the change.

```go
ui.Button("Replay").OnClick(func() {
    player.Reset()
    player.Play()
})
```

The clock comes from `Painter.Now()`. No timer or goroutine is started:
each frame paints the player again, without running a binding or laying
anything out, and none is asked for while it is paused, over or out of
view. Pause and seek establish a fresh clock anchor at the next paint, so
time spent paused does not advance the animation. A one-shot player holds
the last frame and stops asking for frames. With reduced motion enabled,
a player does not advance and asks for no animation frames: it shows the
first frame, or the one `Seek` or `Reset` chose.

## Supported JSON

This first version is intended for simple shape assets. Exporting an
arbitrary After Effects project is not sufficient to guarantee compatibility.
`Load` reports an error for recognized features that change rendering but
are outside the subset, with a layer/group/property context.

| Area | Supported |
| --- | --- |
| Composition | Width and height that are positive whole numbers (`100` or `100.0`; `100.5` is rejected), a positive frame rate, in and out points. |
| Layers | 2D shape layers (`ty: 4`), solid layers (`ty: 1`), precomposition layers (`ty: 0`) and null layers (`ty: 3`). A layer shows from its in point up to its out point, not at it, as in lottie-web (lottie-ios also shows it at its out point). Null layers and hidden layers (`hd: true`) draw nothing; they matter only as parents. A layer's start time (`st`) and time stretch (`sr`) change only what a precomposition shows: every layer's keyframes and in and out points are in its composition's frames, as lottie-web and lottie-ios read them, so on other layers they change nothing. |
| Solid layers | A rectangle from (0, 0) to the solid's size (`sw`, `sh`), filled with its color (`sc`: `#rrggbb`, as exporters write it, or `#rgb`), under the layer's transform and opacity. The size must be given and not negative; a solid of no size draws nothing. Other CSS colors, and hex colors with an alpha, are rejected. |
| Parenting | A layer whose `parent` is another layer's `ind` moves with it: its transform is inside its parent's, inside its parent's parent's, and so on, all sampled at the same frame. Only the layer's own in and out points, visibility and opacity decide whether and how it shows; its parents' don't, as in After Effects and lottie-web. Parents don't change the drawing order, which stays the order of the layers. A `parent` naming no layer is no parent, as in lottie-web and lottie-ios. Links stay within a composition: a precomposition layer can have a parent and be one, among the layers around it, and the layers inside it link among themselves. |
| Precompositions | A precomposition layer (`ty: 0`) shows the asset whose `id` its `refId` names, one with `layers`: a composition of its own, with its own order, parent links, in and out points and nested precompositions, at most 16 deep. Its frame is the frame around less the layer's start time `st`, divided by its time stretch `sr` (1 when missing; 0 is rejected), as in lottie-web's `CompElement`; a negative stretch plays it backwards. With a time remapping (`tm`), its frame is instead the remapping's value, in seconds, times the root composition's frame rate (an asset's own `fr` is ignored), `st` and `sr` then changing nothing; where that is the layer's out point, it is the frame before, as in lottie-web, so that a remapping to the end shows the last frame. The remapping's keyframes, like the layer's transform's, are in the frames around. What is inside is placed by the layer's transform and its parents', and clipped to the layer's rectangle, from (0, 0) to its `w` and `h`, which must be given, as lottie-ios requires (lottie-web clips everything away without them): to a rectangle when the transform keeps one, to the quadrilateral it makes of it when it rotates, and to their intersection inside another precomposition. A rectangle of no area shows nothing. The layer's opacity multiplies into each shape inside (see below). Every layer showing an asset shares one reading of it, its static outlines built once. An asset that contains itself, through others or not, an id that no asset or several have, and an asset without layers, such as an image (`p`, `u`), are errors when a layer that draws shows them; assets that no such layer shows are not read, whatever they are. A hidden or transparent precomposition, or one outside its in and out points, samples nothing inside. |
| Geometry | Cubic Bezier paths, rounded rectangles, ellipses; compound paths with nonzero or even-odd fill. A path runs in the order of its vertices, whatever its `d` (0 to 3), which lottie-web and lottie-ios ignore. A rectangle or an ellipse runs clockwise (`d: 1` or `d: 2`) or the other way (`d: 3`); without `d` it runs clockwise, as in lottie-ios (lottie-web runs such a rectangle the other way). A rectangle starts at its top right corner, below the corner's curve, and goes down its right side, and an ellipse starts at its top, as in lottie-web and lottie-ios, which decides where a trim starts. A negative width or height mirrors the shape, so that it runs the other way; a rectangle's roundness is at most half its shorter side. |
| Styles | Solid fills and strokes, with opacity, width, cap, join and miter limit (4 when `ml` is missing). A style paints all the geometry listed before it in its group, that of nested groups too, under their transforms, as in lottie-web: geometry and styles may come in any order, and several styles may paint the same geometry, at most 16 the same shape or group. The item listed first is on top, styles and nested groups alike. A stroke's width is in its own group's coordinates: the transforms of nested groups move only their geometry's points, and their opacity applies only to their own styles. Groups nest at most 32 deep. Hidden items are skipped, whatever they are, as in lottie-ios (lottie-web still applies a hidden trim). |
| Trim paths | A trim (`tm`), with its start `s`, end `e` and offset `o`, static or keyframed, cuts the geometry listed before it in its group, that of nested groups too, as lottie-web's trim modifier does. Every style that paints that geometry paints what is left, a style listed before the trim too; a fill fills each piece as if it were closed. Start and end are percentages of the length, clamped to 0 to 100; the offset is in degrees, 360 the whole length, and a cut it carries past the end wraps around to the start, in one piece across the start of a closed path. A start after the end cuts as if they were swapped, a start equal to the end leaves nothing, and 0 to 100 without an offset leaves the geometry as it was, closed paths closed. Simultaneously (`m: 1`), each shape is cut on its own, its subpaths end to end; individually (`m: 2`), the shapes are laid end to end, in the order they are listed, and cut as one. Several trims cut one after the other, in the order they are listed, at most 8 the same shape. Lengths are measured along the curves, in each shape's own coordinates, before any group's transform, as in lottie-web. A trim whose values are static and whose geometry doesn't change is cut once, by `Load`; the others every frame. |
| Transform | Anchor, position, scale, rotation and opacity on layers and nested groups. A position split into `x` and `y` (`p.s: true`) animates each on its own; its `z`, like a third component of any 2D value, is ignored. Static zero skew fields are accepted. |
| Properties | Static and keyframed scalar, 2D point, color and path values; hold, linear and cubic temporal Bezier easing, including back and overshoot easing (`y` controls outside 0 to 1; `x` controls are clamped to 0 to 1). Path morphs preserve vertex count and closed/open state. Whether a property is keyframed is decided by its value, as in lottie-web: `k` is keyframes when it is a list of objects. Its `a` flag, which exporters don't always set to match, is ignored. |
| Easing per component | Controls written as arrays (`"o": {"x": [0.2, 0.6], "y": [0, 0]}`) ease each component on its own curve: a point's `x` and `y`, a color's channels. Component n uses entry n of each control, or entry 0 where a control has fewer, as lottie-web does; entries beyond the value's components are ignored, such as the third of a scale exported as `[100, 100, 100]`. A scalar uses the first entry. A path has a single curve: the entries of its keyframes' controls must agree. |
| Spatial tangents | A keyframe of a 2D point with an out tangent `to` and an in tangent `ti` (exporters write them for positions and anchors: a layer's, a group's, a rectangle's, an ellipse's) moves along the cubic Bezier from its value, through value + `to` and next value + `ti`, to the next value. Its eased progress is a fraction of the curve's length, which `Load` measures once, so the motion keeps an even speed along the curve; it starts and ends exactly on the keyframes' values. Easing that overshoots holds the value at the end of the curve it passes. Without tangents, or with zero ones, a value moves in a straight line. |

Every number that `Load` reads as a value must be within ±10,000,000
(1e7): the composition's size, frame rate and in and out points, layers'
in and out points, `ind` and `parent`, solids' sizes, and every
coordinate, size, scale, angle, color, opacity, width, miter limit,
trim's start, end and offset, keyframe time and easing control. `Load`
rejects a composition with a number beyond that. Easing that overshoots
can still carry a value past it, or a chain of large scales overflow;
`Draw` skips what it then cannot draw rather than fail. Overshooting
values stay valid: opacity and color channels are clamped to their
ranges, a trim's start and end to 0 to 100, and a stroke whose width
falls to zero or below is not drawn.

Numbers that `Load` reads as whole ones (a layer's type `ty`, `ind`,
`parent` and `ddd`, a keyframe's hold `h`, a stroke's cap and join, a
fill rule, a shape's direction, a trim's mode) may be written as floats,
as some exporters write every number: `4.0` reads as 4, and `4.5` is an
error.

`Load` resolves parent links once. A `parent` that several layers'
`ind` is, links that form a cycle, and a chain of more than 32 ancestors
are errors, which name the layer. A null or hidden layer that is the
ancestor of a layer that draws is read for its transform, which must be
in the subset like any (2D, without skew, auto-orient or expressions);
what else it carries (masks, effects, mattes, blend modes, time
remapping, a precomposition's asset) would change only how it draws
itself, and is ignored. Every layer's `ind` is read, to resolve links;
null and hidden layers that place no layer that draws are otherwise
skipped, whatever they contain.

`Load` bounds the work of a frame, counting a precomposition's layers and
shapes again for each layer that shows it, nested ones multiplied: at
most 10,000 layers and 262,144 (2^18) shape items (geometry, styles,
trims and groups). A document beyond them is an error, as one that shows
an asset twice in an asset shown twice, and so on, would draw 2^n layers
from a few kilobytes. Of lottie-ios's 189 sample files, the deepest nest
4 deep and the largest expands to 1,139 layers.

A group may have one transform (`tr`); several are rejected. Spatial
tangents on values other than 2D points (a rotation, a color) are
rejected, and so is easing per component on a keyframe that moves along
spatial tangents, which has a single curve, as in lottie-web. Colors
interpolate channel by channel in the JSON color space.

Unsupported features include images, text, masks, mattes, blend modes,
effects, layer styles (`sy`, such as drop shadows), expressions, 3D, auto-orient, time remapping on layers other
than precompositions, gradients, repeaters and other shape operators.

A stroke scales with its transforms, unevenly where they scale unevenly,
as in After Effects.

Opacity multiplies each primitive's alpha, as lottie-web's canvas
renderer does. Overlapping children or a fill and stroke in a translucent
group, or the layers inside a translucent precomposition, can therefore
look different from After Effects' isolated compositing: they show
through each other where After Effects shows only the top one. This
version does not allocate an offscreen layer to isolate group or
precomposition opacity. There is no claim of full Lottie conformance.

## Example and tests

Run `go run ./examples/lottie` for an original embedded orbit-badge
animation with play, pause, reset and seek controls: a check mark drawn
by a trim path on a badge, both parented to a pulsing null, and two dots
orbiting along spatial tangents, one precomposition shown twice, the
second time stretched. The fixture is under
the repository's license and uses no third-party artwork.

`go test ./plugins/lottie` uses deterministic `ui.Tester` rendering and
clock advancement to check pixels, timing, controls, reduced motion and
validation. It also draws six of lottie-ios's sample files (its logo, a
heart, a pin, a watermelon, a letter of its typeface and a time
remapping) at 25, 50 and 75 percent and compares each frame with
lottie-ios's own snapshot of it: at least 99% of the pixels must match.
Native window behavior and GPU output require a desktop run.

To measure how much of a collection of real files the subset plays, point
`LOTTIE_CORPUS` at a directory of them:

```sh
LOTTIE_CORPUS=path/to/samples go test -v -run Corpus ./plugins/lottie
```

The test loads every Lottie document under it (a JSON object with
`layers`), draws frames across each that loads, and fails if any panics.
It logs the share that loads, in all and per top-level folder, and the
first error of each file that doesn't, like errors grouped, most frequent
first. Without the variable it is skipped.
