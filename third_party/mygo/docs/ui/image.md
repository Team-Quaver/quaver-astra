# Image

<!-- preview image 240 -->

`ui.Image` shows a `*ui.Bitmap`, or an `*ui.SVG` in its own colors, by
default at its size in DIPs, scaled to fit when `Style` gives it another
size.

```go
//go:embed logo.png
var logoPNG []byte

var logo, _ = ui.DecodeBitmap(logoPNG)

ui.Image(logo).Fit(ui.Contain).Style(s.Width(64), s.Height(64))
```

## Bitmaps

`ui.NewBitmap` makes a bitmap of an `image.Image`, and `ui.DecodeBitmap`
decodes PNG, JPEG or GIF (its first frame), turning photos upright as
their EXIF orientation says. Make bitmaps once, outside the view:
converting an image is not free, and MyGo keeps a bitmap on the GPU as
long as you use it. `Size` returns its pixel dimensions.

WebP and BMP decode too once the app imports their decoders, which apps
that show neither leave out of their binaries: `DecodeBitmap` decodes
the formats registered with package `image`.

```go
import (
	_ "golang.org/x/image/bmp"  // ui.DecodeBitmap decodes BMP
	_ "golang.org/x/image/webp" // and WebP
)
```

A bitmap shown much smaller than its pixels, as a photo in a thumbnail,
draws from copies of it halved again and again, made as it first shows
that small: as smooth as it is at its size, where a GPU sampling the
whole picture would show only some of its pixels, which shimmer. For a
list of thumbnails, `ui.DecodeBitmapScaled(data, maxSide)` keeps no more
than the thumbnails' pixels. Once a bitmap has shown, `ReleasePixels`
drops its pixels in memory, which the GPU holds, and makes them again
when something needs them; `ReleasePixelsWith(restore)` does so for a
bitmap the app decodes again itself (see [Drawing](drawing.md)).

`Update` shows another picture in a bitmap, for one that changes as video
does. Of the same size, it reuses the bitmap's texture and repaints every
`Image` showing it on the next frame, without running bindings or laying
out. An `*image.RGBA` made by `image.NewRGBA` is taken without a copy:
leave its pixels as they are until the next `Update`. Call `Update` on the
main thread; from a goroutine, post it through `Context.Post` (or
`Window.Update`):

```go
c := ui.Current()
go func() {
	for frame := range frames { // *image.RGBA, a new one each time
		c.Post(func() { bitmap.Update(frame) })
	}
}()
```

`ui.Video` plays a video's frames ahead of time, with animated GIFs
(`ui.NewGIFDecoder`) and animated PNGs (`ui.NewAPNGDecoder`) out of the
box, and video files and streams through `ui/video`.

`Pixelated` draws a bitmap shown larger than its pixels as crisp squares
of their colors, as pixel art and game sprites are drawn, where it would
otherwise blend neighbors smoothly:

```go
tiles, err := ui.DecodeBitmap(tilesPNG)
if err != nil {
	log.Fatal(err)
}
tiles.Pixelated()
ui.Image(tiles).Style(s.Width(64), s.Height(64)) // 16×16 pixels, each 4×4
```

### Pictures in a store or a signal

A `ui.ImageSource` (a `*Bitmap`, an `*SVG` or a texture) compares with
`==` by identity: two are equal when they are the same picture. Keep one
in the app's model as an `ImageSource`, nil for none, and follow it as
any comparable value: `ui.NewSignal[ui.ImageSource](nil)`, or a
`Select` of a store, which `Image` takes as it is:

```go
type Shot struct {
	Note  string
	Thumb ui.ImageSource // nil until it is taken
}

ui.Image(st.Select(func(s *Shot) ui.ImageSource { return s.Thumb })).Fit(ui.Cover)
```

The `Select` wakes the `Image` only when the shot holds another picture:
an `Update` of the note, or one that sets the same bitmap again, runs
nothing. A bitmap whose pixels change shows them through its `Update`,
which repaints every `Image` showing it without any value changing, so
identity is what to compare, never pixels, and no `Equal` is needed.
Holding a `*Bitmap` instead works too, but a nil `*Bitmap` in an
`ImageSource` is not a nil `ImageSource`: keep the field an
`ImageSource`.

## Textures

`ui.Image` also shows a `*native.Texture`, an image a
[native module](../native-modules.md#textures) draws into on the GPU, as
a video's frames: the window shows each frame the module presents, with
no copy through the CPU, painting the `Image` again and nothing else. A
texture's size is its last frame's, which it has none of before the
first, so size its `Image` with its style:

```go
tex := native.NewTexture()
sub := player.Attach(tex)

ui.Image(tex).Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(12))
```

## Fitting

`Fit` says how an image fills its element: `ui.Contain` (the default) fits
it inside keeping its aspect ratio, `ui.Cover` covers the box and crops
the rest, `ui.FillBox` stretches it, `ui.ScaleDown` shows it at its own
size unless that does not fit, and `ui.NaturalSize` at its own size,
centered and cropped. `ObjectPosition(x, y)` places the picture where
`Fit` leaves room around it or crops it, as CSS's `object-position`: 0 by
the left or top edge, 1 by the right or bottom, 0.5 in the middle, as by
default. An avatar keeps the face near the top of its photo in view:

```go
ui.Image(photo).Fit(ui.Cover).ObjectPosition(0.5, 0.15).Style(s.Width(40), s.Height(40))
```

To round an image's corners, put it in a clipping box:

```go
ui.Box().Style(s.Width(200), s.Height(130), s.Radius(8), s.Overflow(s.Clip)).Children(func() {
	ui.Image(photo).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
})
```

An image placed with `s.Position(s.Absolute)` and insets on both sides of
an axis fills between them, as a box does: its picture's size gives way
there unless its style sets a `Width` or `Height`. A backdrop behind a
page's content:

```go
ui.Image(cover).Fit(ui.Cover).Style(s.Position(s.Absolute),
	s.Top(0), s.Right(0), s.Bottom(0), s.Left(0))
```

CSS keeps an `<img>`'s own size there; MyGo treats an image as any
element, whose size the insets give when the app sets none.

To show another picture as a signal changes, give `ui.Image` a function,
signal or memo of its source (`func() ui.ImageSource`) rather than the
source: it follows it, at the size of the picture it shows unless its
style sizes it, and with a `ContentTransition` the pictures cross-fade
(see [Transitions](transitions.md#content-transitions)). To switch fits,
put `ui.Image` in `ui.Dynamic` or `ui.Show`.

## SVGs

`ui.ParseSVG` parses an SVG, and `ui.MustParseSVG` one that is part of the
program, such as an embedded file, panicking on error. Parse SVGs once,
outside the view. `Image` shows an SVG in its own colors at the size the
SVG gives (its `width` and `height`, or its `viewBox`) unless `Style`
sizes it:

```go
ui.Image(illustration).Style(s.Width(240), s.Height(160))
```

To show an SVG in the color of the text, as an icon, use [Icon](icon.md).

MyGo draws an SVG once for each size it shows at and reuses the result
across frames. MyGo draws:

- paths and the basic shapes, groups, nested `svg` elements, `use` and
  `symbol` elements, and transforms;
- fills and strokes (with their joins, caps and dashes) of colors,
  `currentColor` and linear and radial gradients, opacity, clip paths and
  masks;
- markers (`marker-start`, `marker-mid`, `marker-end` and `marker`) on
  paths, lines, polylines and polygons;
- text (`text`, `tspan` and `a`) laid out and rasterized by the same text
  stack as the rest of the window;
- style sheets and `style` attributes, custom properties (`var(...)`), and
  `@media (prefers-color-scheme: dark)` queries, which follow the window's
  theme (`Theme.Dark`);
- `<image>` with a Base64 or URL-encoded `data:image/svg+xml` source,
  such as a logo inside a badge. The embedded SVG has its own styles
  and needs a `viewBox` or positive `width` and `height`.

`Unsupported` lists external images, raster images, image references
inside embedded SVGs, patterns, filters, blend modes, text on a path,
SMIL animation, and `@font-face` when present.

```go
svg, err := ui.ParseSVG(data)
if err != nil {
	return err
}
if missing := svg.Unsupported(); len(missing) > 0 {
	note = "Not shown: " + strings.Join(missing, ", ")
}
```

`SVG.Image(w, h, current)` draws an SVG to an `*image.RGBA` outside a
window, as for a menu icon. In `Draw` callbacks, `Painter.Image` draws a
bitmap, an SVG or a texture, and `Painter.ImageRegion` draws a rectangle of a bitmap,
with optional `ui.ImageOptions{FlipX, FlipY, Tint}`.

## Pictures from the network

`ui/netimage` downloads, caches and shows pictures from URLs, with a
placeholder until they arrive and a fade in once they do:

```go
netimage.Image(url, netimage.Options{MaxSide: 240}).Style(s.Width(80), s.Height(80), s.Radius(8))
```

Pictures stay in memory while there is room and on disk across runs, as
their servers' caching headers say. `MaxSide` bounds the bitmap kept: give
about what it shows at, so a list of thumbnails does not hold full-size
photos. `netimage.Load` returns a `ui.Reader[ui.ImageSource]` to draw it
another way, `netimage.Preload` downloads ahead, `netimage.Forget` and
`netimage.Clear` evict cached entries, and `netimage.SetClient` sets the
HTTP client.

## Accessibility

Assistive technology sees an image; give meaningful images a `Label`.
