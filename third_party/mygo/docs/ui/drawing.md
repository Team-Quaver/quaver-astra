# Drawing

`Element.Draw` paints directly into an element's box after its background
and before its children, with a `*ui.Painter` in DIPs of the window:

```go
ui.Box().Style(s.Height(120)).Draw(func(p *ui.Painter, r ui.Rect) {
	var wave ui.Path
	for i := 0; i <= 100; i++ {
		x := r.X + r.W*float32(i)/100
		y := r.Y + r.H/2 + 40*float32(math.Sin(float64(i)/8))
		if i == 0 {
			wave.MoveTo(x, y)
		} else {
			wave.LineTo(x, y)
		}
	}
	p.StrokePath(&wave, 2, s.Palette.Accent)
})
```

A `Draw` function runs during paint, not in a reactive tracking scope, so
it does not subscribe to signals. Read signals with `Peek` inside `Draw`
and call `el.Repaint()` when what it draws changes, for example from a
`ui.Effect` or an event handler:

```go
var box ui.Element
ui.Box().Ref(&box).Style(s.Height(40)).Draw(func(p *ui.Painter, r ui.Rect) {
	p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * float32(level.Peek()), H: r.H}, s.Palette.Accent, 4)
})
ui.Effect(func() {
	level.Get()
	box.Repaint()
})
```

Colors passed to `Painter` methods may be `s.Palette` tokens or
`s.LightDark` pairs; the painter resolves them against the window's theme
automatically. `p.Theme()` returns the window's `*ui.Theme`, and
`p.Theme().Resolve(c)` resolves a color to concrete RGBA values when your
drawing code inspects its channels.

`Element.DrawOver` paints in the element's box after its children, as a
frame over a picture or a badge over an icon; `Draw` paints before them.

## Shapes and fills

- `p.Fill(r, c, radius)` and `p.FillRadii(r, [4]float32{tl, tr, br, bl}, c)`
  fill rounded rectangles.
- `p.FillGradient(r, ui.LinearGradient{From: a, To: b, Angle: 135}, radius)`
  fills a rounded rectangle with a linear gradient, of two colors or of
  `Stops`, mixed in sRGB or, with `Oklab: true`, in Oklab.
  `p.FillRadialGradient(r, ui.RadialGradient{…}, radius)` and
  `p.FillConicGradient(r, ui.ConicGradient{…}, radius)` fill with the
  other kinds, as an element's `Gradient` does (see
  [Styling](styling.md#gradients-shadows-and-corners)).
  `p.FillRadialGradientRadii(r, g, radii)` gives each corner its own
  radius, as `p.FillRadii` does.
- `p.Border(r, c, width, radius)` draws an inside border, and
  `p.StrokeDashed(r, c, radius, width)` a dashed one, as a drop zone's.
- `p.Shadow(r, radius, x, y, blur, spread, c)` casts a box shadow, and
  `p.InsetShadow(r, radius, x, y, blur, spread, c)` an inner one, inside
  the rectangle's edges. `p.ShadowRadii(r, radii, …)` and
  `p.InsetShadowRadii(r, radii, border, …)` paint those of a rectangle
  whose corners have radii of their own, as `p.FillRadii` fills one, the
  inner one within a border `border` DIPs wide, the pixels an element
  with those radii, that border and shadows paints.
- `p.Line(x0, y0, x1, y1, width, c)` draws a horizontal or vertical line.
- `p.Clip(r, radius, fn)` clips everything `fn` paints to a rounded
  rectangle, and `p.ClipPath(&path, fn)` to the inside of a path, by its
  `FillRule`, smoothed at its edges. Clips nest, and turn with
  `p.Transform`; a path's clip is a mask made once for each shape and size
  it is drawn at:

```go
var star ui.Path
star.MoveTo(50, 0).LineTo(61, 35).LineTo(98, 35).LineTo(68, 57).LineTo(79, 91).
	LineTo(50, 70).LineTo(21, 91).LineTo(32, 57).LineTo(2, 35).LineTo(39, 35).Close()
p.ClipPath(&star, func() {
	p.FillGradient(r, ui.LinearGradient{From: gold, To: orange, Angle: 135}, 0)
})
```

## Paths and polylines

Build vector shapes in DIPs with `ui.Path` (`MoveTo`, `LineTo`, `QuadTo`,
`CubeTo`, `Circle`, `Close`, `Reset`, `Bounds`) and paint them with
`p.FillPath`, `p.StrokePath`, `p.FillPathGradient`,
`p.StrokePathGradient`, `p.FillPathConicGradient` or
`p.FillPathRadialGradient`.

A stroke has round ends and joins by default:

- `Path.Cap` sets `ui.RoundCap`, `ui.ButtCap` or `ui.SquareCap`.
- `Path.Join` sets `ui.RoundJoin`, `ui.MiterJoin` (beveled past
  `Path.MiterLimit`, default 4) or `ui.BevelJoin`.
- `Path.Dash(offset, lengths...)` strokes in dashes, keeping their phase
  as `Trim` animates.
- `Path.Trim(from, to)` keeps the fraction of the path's length from
  `from` to `to`:

```go
edge := (&ui.Path{}).MoveTo(r.X, r.Y+r.H/2).LineTo(r.X+r.W, r.Y+r.H/2)
p.StrokePath(edge.Cap(ui.ButtCap).Dash(0, 6, 4), 1.5, s.Palette.TextMuted)
```

`ui.ParsePath(d)` reads SVG path data (an icon's `d` attribute) into a
path: absolute and relative commands, smooth curves and arcs, numbers
run together as SVG writes them. In error, it returns the path up to the
error, as SVG draws it, and the error; `ui.MustParsePath` panics instead,
for data the app holds:

```go
var check = ui.MustParsePath("M4 12l5 5L20 6")
```

Path gradients take `ui.LinearGradient` (with `From`/`To` or `Stops`,
`Angle`, `Start`, `End` and `Oklab: true`), `ui.ConicGradient` (with
`Stops`, `Center`, `Angle` and `Oklab: true`) or `ui.RadialGradient`
(with `Stops`, `Center`, `Radius` in DIPs, the farthest corner without
one, and `Oklab: true`), across the path's bounds:

```go
p.FillPathGradient(&area, ui.LinearGradient{
	Angle: 180,
	Oklab: true,
	Stops: []ui.GradientStop{
		{Color: s.Palette.Accent.Alpha(0.35), At: 0},
		{Color: s.Palette.Accent.Alpha(0), At: 1},
	},
})
```

### Fill rules and hit testing

A path fills by the non-zero winding rule (`ui.NonZero`) by default.
`Path.FillRule(ui.EvenOdd)` fills points enclosed an odd number of times,
making rings and cutouts regardless of winding direction:

```go
cx, cy := r.X+r.W/2, r.Y+r.H/2
donut := (&ui.Path{}).Circle(cx, cy, r.W/2).Circle(cx, cy, r.W/4).FillRule(ui.EvenOdd)
p.FillPath(donut, s.Palette.Accent)
```

`Path.Contains(x, y)` reports whether `(x, y)` lies inside the filled path
by its fill rule, for checking which segment of a pie or region of a map
an `OnPointer` event hit.

### Polylines

For lines that change every frame, such as streaming charts,
`p.StrokePolyline(points, width, c)` draws a `[][2]float32` polyline with
round caps and joins, breaking on NaN or infinite points. On the GPU,
opaque polylines draw segments directly as rounded capsules instead of
rasterizing a new path mask each frame.

Each `StrokePath` and `FillPath` is a coverage mask of the path's bounds,
in an atlas the frame shares. Many large paths that change every frame,
as the wires of a node editor while it pans and zooms or dashes that
move, can need more mask than the atlas holds: those paths then draw on
the CPU into a layer of the frame, and log it once. Only paths draw
there; text and fills painted after them still draw on the GPU. To keep
such wires off the CPU, flatten them and stroke them with
`StrokePolyline`, opaque: for dashed wires, cut the dashes yourself and
put a NaN point between them, which breaks the line, so that each dash
draws as round-capped segments without a mask:

```go
nan := float32(math.NaN())
var pts [][2]float32
for _, d := range dashes(wire, phase, 6, 4) { // [][2]float32 per dash
	pts = append(append(pts, d...), [2]float32{nan, nan})
}
p.StrokePolyline(pts, 2, s.Palette.Accent)
```

## Text and glyphs

Lay out a paragraph with `p.ShapeText(text, style, width)` (or
`c.ShapeText` / `ui.ShapeText`, with `width == 0` for no wrap) and paint
it with `p.Text(layout, x, y, color)`. The style's `s.MaxLines` and
`s.SingleLine` cut it as they cut a `Text`, ending in `…` (or
`s.Ellipsis`), and `layout.Truncated` reports the cut; `s.NoWrap` keeps
each paragraph on one line:

```go
ui.Box().Style(s.Width(200), s.Height(40)).Draw(func(p *ui.Painter, r ui.Rect) {
	l := p.ShapeText("42%", s.FontWeight(s.Semibold), 0)
	p.Text(l, r.X+(r.W-l.Width)/2, r.Y+(r.H-l.Height)/2, s.Palette.TextMuted)
})
```

The layout is a `*ui.TextLayout`. Shaping is cached, so shaping in every
`Draw` is cheap; a control that paints a lot of text, or reads its carets
and lines between draws, can keep the layout in a field instead and shape
it again only when its text, style or width changes:

```go
type gauge struct{ label *ui.TextLayout }

func (g *gauge) setText(v string) { g.label = ui.ShapeText(v, s.FontWeight(s.Semibold), 0) }
```

`p.TextColored(layout, x, y, baseColor, colorAt)` overrides per-rune
colors, and `p.Decorate(layout, x, y, from, to, color, underline, strike)`
draws underlines and strikethroughs over a rune range.

`p.RichText(x, y, width, spans...)` paints `[]ui.Span` as a `RichText`
shows them, in the theme's font and text color where the spans leave
them, and returns the size it took: each span's `Background` (padded
and rounded by its `Padding` and `Radius`), `TextColor`, `Underline`,
`Strikethrough` (wavy, dotted, in its `DecorationColor`), `TextShadow`
and `TextStroke`. `p.TextSpans(layout, spans, x, y, color)` paints a
layout of `ui.ShapeRichText` or `ui.ShapeRichTextWith` so, with its
spans:

```go
spans := []ui.Span{
	{Text: "⌘K", Style: s.Of(s.Background(s.Palette.Surface), s.Padding(0, 4), s.Radius(4))},
	{Text: " to search", Style: s.TextColor(s.Palette.TextMuted)},
}
ui.Box().Style(s.Height(24)).Draw(func(p *ui.Painter, r ui.Rect) {
	l := ui.ShapeRichText(spans, s.FontSize(12), 0)
	p.TextSpans(l, spans, r.X+(r.W-l.Width)/2, r.Y, s.Palette.Text)
})
```

For grid-based text such as a terminal, `ui.Shape(str, font)` shapes a
single line with `ui.Font` (`Family`, `Size`, `Weight`, `Italic`,
`Features`, `Lang`, `Thicken`, `Antialiased`) and returns `[]ui.Glyph` in
visual order (`Cluster`, `Runes`, `X`, `Advance`, `RTL`). Adjust each
glyph's `X` and paint with `p.Glyphs(glyphs, x, baselineY, color)`.
`p.GlyphShadow(glyphs, x, baselineY, color, dx, dy, blur, shadow)`,
painted before them, casts their shadow as `ui.TextShadow` casts text's;
call it once per shadow, the last first, for several, as CSS's
`text-shadow`. `p.GlyphStroke(glyphs, x, baselineY, color, width, stroke)`
strokes their outlines as `ui.TextStroke` strokes text's: painted before
them, half the stroke shows around them; after, it covers their edges
too, as CSS's `-webkit-text-stroke`.
`font.Metrics()` returns `Ascent`, `Descent` and `LineGap`, and
`CapHeight` and `XHeight`, how high a capital H and an x reach above the
baseline (estimated where the font doesn't say); `p.Scale()` returns
device pixels per DIP. `ui.Shape` does not cache its output, so
keep the slice when painting across frames.

## Images and icons

- `p.Icon(svg, r, color)` draws a `*ui.SVG` tinted in `color`.
- `p.Image(src, r, fit)` draws a `*ui.Bitmap` or `*ui.SVG` fitted with
  `ui.Contain`, `ui.Cover`, `ui.FillBox`, `ui.ScaleDown` or
  `ui.NaturalSize`.
- `p.ImageRegion(bitmap, src, dst, opts...)` draws a sub-rectangle `src`
  (in bitmap pixels) into `dst` (in DIPs), with optional
  `ui.ImageOptions{FlipX, FlipY, Tint}`. Regions outside the visible clip
  are culled automatically.

```go
icons, _ := ui.DecodeBitmap(iconsPNG) // 16×16 tiles in a row
tile := func(i int) ui.Rect { return ui.Rect{X: float32(i * 16), W: 16, H: 16} }

box.Draw(func(p *ui.Painter, r ui.Rect) {
	p.ImageRegion(icons, tile(3), ui.Rect{X: r.X, Y: r.Y, W: 24, H: 24},
		ui.ImageOptions{Tint: s.Palette.TextMuted})
})
```

`ui.DecodeBitmap` decodes PNG, JPEG and GIF, turning photos upright as
their EXIF orientation says. `ui.DecodeBitmapScaled(data, maxSide)` decodes
to a bitmap no longer than `maxSide` pixels on either side, as a list of
thumbnails needs, and `ui.DecodeImage(data)` returns a `*ui.SVG` for SVG
data and a `*ui.Bitmap` for the others. Once a bitmap has shown,
`b.ReleasePixels()` drops its pixels in memory, which the GPU holds: the
CPU renderer makes them again from what the bitmap was made of when it
needs them. A bitmap made of an image the app no longer keeps, or changed
by `Update`, keeps them. `b.ReleasePixelsWith(restore)` drops them too,
for a bitmap the app can make again itself (decoded with a decoder of its
own, or by `DecodeBitmapScaled`): `restore` returns the picture upright,
and one larger than the bitmap is shrunk to its size.

```go
thumb, _ := ui.DecodeBitmapScaled(data, 256)
// once it has shown:
thumb.ReleasePixelsWith(func() (image.Image, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
})
```

Frames of video in YUV, as decoders give them, show without a conversion
on the CPU: `b.UpdateYUV(&ui.YUVImage{Format: ui.NV12, Width: w, Height: h,
Matrix: ui.BT709, Planes: …, Strides: …})` (or `ui.I420`, `ui.BT601`,
`ui.BT2020`, `FullRange`) has the GPU convert them as it draws.

## Transforms

`p.Transform(m, fn)` transforms everything `fn` paints (fills, borders,
texts, paths, images) by a projective `ui.Matrix` (`A, B, C, D, X, Y, G,
H`, where `ui.Identity` is the identity and `m.Then(n)` composes `m`
followed by `n`):

```go
p.Transform(ui.Matrix{A: 1, D: 1, X: r.X, Y: r.Y}, func() {
	p.Fill(ui.Rect{W: 40, H: 40}, s.Palette.Accent, 6)
})
```

`ui.Translation(x, y)`, `ui.Scaling(sx, sy)`, `ui.Rotation(degrees)`
(clockwise, as y goes down) and `ui.Skewing(x, y)` make the usual
matrices, and `m.Around(x, y)` has `m` turn or scale about a point:

```go
p.Transform(ui.Rotation(angle).Around(r.X+r.W/2, r.Y+r.H/2), func() {
	p.FillPath(&needle, s.Palette.Accent)
})
```

Transforms nest. Input coordinates are not transformed by `p.Transform`:
invert your view transform when mapping pointer events in `OnPointer`.

## Canvases

A `*ui.Canvas` is a bitmap that a painter draws into. Where the window
draws on a GPU, the canvas is drawn there too (render to texture). Draw
what seldom changes into one once, such as a chart's grid or a map's
ground, and show it every frame for the price of an image. Shader passes
can also draw into canvases that the next pass reads, and a canvas can
draw at a resolution of its own and be shown scaled, such as pixel art
scaled up crisply:

```go
grid := ui.NewCanvas(400, 300) // pixels
drawn := false
ui.Box().Style(s.Width(400), s.Height(300)).Draw(func(p *ui.Painter, r ui.Rect) {
	if !drawn {
		drawn = true
		grid.Draw(p, func(cp *ui.Painter) {
			for x := float32(0); x < 400; x += 20 {
				cp.Line(x, 0, x, 300, 1, s.Palette.Border)
			}
		})
	}
	p.Image(grid.Bitmap(), r, ui.FillBox)
})
```

- `ui.NewCanvas(w, h)` makes a transparent canvas of `w×h` pixels.
  `Size` returns its size.
- `cv.Draw(p, fn)` clears the canvas and has `fn` paint into it, in the
  canvas's pixels, during the frame that `p` (a `Draw` function's
  painter) paints. `fn`'s painter paints what any painter does: shapes,
  paths, text, images, other canvases, and shaders, under transforms and
  clips. The canvas keeps what was drawn last until it is drawn again,
  and drawing it again lays out and paints nothing else.
- `cv.Bitmap()` shows it wherever a bitmap shows: an `Image` element,
  `p.Image` or `p.ImageRegion`, and `ui/shader`'s `Options.Images`. Make
  the bitmap `Pixelated` to scale pixel art up crisply.

`p.Accelerated()` reports whether the frame draws on a GPU. A drawing
that only a GPU draws fast enough, such as shaders over the whole window
every frame, draws something plainer where it does not. If the GPU goes
away or comes back while a frame presents, the window paints again. A
`ui.Tester` draws on the CPU. `examples/blackhole` draws its scene into
canvases in three shader passes, and `examples/wind` draws its wind's
field into a canvas of a pixel per sample that the glyphs' shader reads.

## Visible area, states and frame-by-frame animation

Inside `Draw`:

- `p.Visible()` returns the visible rectangle in window DIPs inside
  enclosing scroll containers and clips, so tall custom drawings paint
  only what shows.
- `p.Hovered()` and `p.Pressed()` report the pointer state of the element
  being painted and schedule a repaint automatically when those states
  change, without any binding. `p.PressedAt()` also returns where the press
  began in the element's local DIPs, including a press inside one of its
  children, and `p.PressedBy()` reports whether a mouse, pen or finger is
  pressing it. Both schedule a repaint as the press changes.
- `p.Preferences()` reports `ReduceMotion`, `ReduceTransparency` and
  `HighContrast`, and `p.Theme()` is the theme the element paints in: a
  `ui.Themed`'s inside one.
- `p.FocusRing(r, radius)` draws the theme's focus ring around `r`, for a
  widget whose ring goes around a part of it (see [Custom
  widgets](custom-widgets.md#focus-rings-and-disabled-looks)).
- `p.Now()` returns the frame's timestamp, `p.ReduceMotion()` reports
  whether the system prefers less motion, and `p.AnimationFrame()` (or
  `p.RepaintNext()`) schedules the element to repaint on the next display
  frame:

```go
ui.Box().Style(s.Height(4)).Draw(func(p *ui.Painter, r ui.Rect) {
	if p.ReduceMotion() {
		p.Fill(r, s.Palette.Accent, 2)
		return
	}
	p.AnimationFrame()
	x := r.X + (r.W-20)*float32(p.Now().UnixMilli()%1000)/1000
	p.Fill(ui.Rect{X: x, Y: r.Y, W: 20, H: r.H}, s.Palette.Accent, 2)
})
```

A `Draw` animation paints only that element and its ancestors without
running bindings or laying out, and stops asking for frames while the
element is scrolled out of view or the window is out of sight.

`p.AnimationFrameRate(fps)` is `AnimationFrame` for a drawing that looks
as smooth at `fps` frames a second as at the display's rate, as a record
turning, a slow wave or a level meter: the window paints it that often
rather than at each refresh (120 a second on ProMotion displays), and
has the display refresh as often where it can (macOS), for less power.
The rate rounds up to one the display shows evenly: 60, 40 or 30 a
second of a 120 Hz display's. The window draws at the fastest anything
in it asks for.

`p.RepaintAfter(d)` paints the element again `d` from now, for a drawing
that changes then and not before, as a clock showing minutes or a
spinner stepping 8 times a second: that frame paints it alone, without
running bindings or laying out. Call it each time `Draw` paints, for
the next change; the earliest time asked for in one painting wins.
Tests move the time with `tt.Advance(d)`:

```go
ui.Box().Draw(func(p *ui.Painter, r ui.Rect) {
	now := p.Now()
	app.drawClock(p, r, now)
	p.RepaintAfter(now.Truncate(time.Minute).Add(time.Minute).Sub(now))
})
```

For
simulations and drawings that step state every frame, use a frame loop
(`ui.OnFrame`, see [Motion](motion.md#frame-loops)) that calls
`Repaint`.

For custom materials and GPU shaders, see [`Element.Material`](styling.md#materials-and-effects),
[Shaders](shaders.md), and [Liquid Glass](../plugins/glass.md). For
declarative transitions on styles, see [Motion](motion.md).

## Canvases of layers

Before 1.0, canvases had two parts that `Element.Effect`, `Cache` and
`Blur` drew their layers with: a region, the canvas's top left part that
a layer drew into at the element's scale in a canvas made a step larger,
and a cache, which compared what the subtree painted with what it painted
last to skip drawing it again. Neither was an API of `Canvas`, and an app
draws a canvas whole, as it chooses when.

In 1.0 the layers keep regions: a layer's canvas is made in steps of 64
pixels, its content draws into the top left part, and a layer that grows
or shrinks by a few pixels, as an animation of its size does, keeps its
canvas and its texture; only a canvas it outgrows, or two steps too large,
is made anew in place. The cache went: the retained engine knows from
what changed (a style, a child, a size, a `Repaint`) whether what a
subtree paints changed, so a layer draws again only then, with nothing to
compare.
