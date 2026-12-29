# Styling and themes

An element's look and layout are **style attributes**, given to
`Element.Style`. Package `style` (imported as `s`) has an attribute for
each property, `s.Width`, `s.Padding`, `s.Background`, …, and `s.Of`
makes a bundle of them, a value to name and share:

```go
import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var card = s.Of(
	s.Padding(18),
	s.Gap(12),
	s.Radius(10),
	s.Background(s.Palette.Background),
	s.BorderWidth(1),
	s.BorderColor(s.Palette.Border),
	s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, 0.06)}),
)

ui.Column().Style(card).Children(func() {
	// ...
})
```

- **Later attributes win.** `s.Of(card, s.Radius(4))` is a card with
  square-ish corners, and a bundle inside a list is its attributes in
  its place: `.Style(s.Width(10), card, s.Width(20))` is 20 wide.
- **An attribute sets exactly its value**, `0` and `false` included:
  `s.Padding(0)` takes away a button's padding, `s.Italic(false)` keeps
  a text upright inside italics, and `s.Width(0)` is zero wide. A
  property no attribute sets keeps the widget's default, or the
  layout's.
- **Untyped constants convert.** `s.Width(240)`, `s.Width(s.Fill)`,
  `s.Width(s.Percent(50))` and `s.Width(s.Auto)` are all lengths; a
  number variable of type `float32`, `float64` or `int` converts too.
- **Constants cost nothing.** An attribute of a constant allocates
  nothing, and `s.Of` decodes its attributes once: mounting an element
  given a bundle costs about 60 ns on an M5, the same for each of a
  thousand rows sharing it (`BenchmarkStyleMountShared`).

A bundle merges over another as a list does:

```go
var activeCard = s.Of(card, s.BorderColor(s.Palette.Accent))
```

`Element.Style` merges the same way: each call merges over the ones
before it, so a component can return a styled element and its caller
can add to it:

```go
card("Sales", body).Style(s.Width(340)) // still a card, 340 wide
```

An attribute that changes (below) is a layer of its own: as it changes,
it stays over the attributes before it and under the ones after it.

Each window interns distinct styles, so thousands of elements using the
same style share one copy.

## Attributes that change

Every attribute takes a value, or a function, `*ui.Signal` or `*ui.Memo`
giving one. The element follows it with **one binding**, which writes
that property alone as what it reads changes:

```go
ui.Box().Style(s.Width(func() s.Length { return s.Px(w.Get()) }), s.Background(tint))
```

`s.When(cond, attrs...)` switches a bundle on while `cond` is true (a
bool, or a function, signal or memo of one), with one binding of the
condition; the bundle is decoded once:

```go
ui.Text(t.Title).Style(title, s.When(t.Done, struck))
```

`s.Dynamic` gives attributes from Go that runs again, for a style
easier said as code; it decodes what it returns each time, so prefer
attributes given functions, and `s.When` over bundles made once:

```go
ui.Box().Style(s.Dynamic(func() s.Attr {
	if online.Get() {
		return s.Of(dot, s.Background(s.Palette.Success))
	}
	return dot
}))
```

When a style changes, the engine compares it with the old one property
by property and does only what changed needs: a color repaints, a width
lays out, a font size reshapes the text (see [What a style change
costs](performance.md#what-a-style-change-costs)).

An animated value (`ui.NewAnimated`) moves a pose or an opacity at paint
time, with no binding at all: `ui.LivePose(ui.AnimatedPose{X: x})` and
`ui.LiveOpacity(fade)` (see [Motion](motion.md)).

The attributes of states, `s.Enter`, `s.Exit` and `s.When` are constants:
a state inside a state, or an attribute that changes inside one,
panics, and `mygo vet` reports it.

## Box and text properties

- **Background and border:** `s.Background`, `s.BorderWidth`,
  `s.BorderColor`, `s.Radius` (drawn with continuous curves on macOS,
  circular arcs elsewhere), or `s.Radius(tl, tr, br, bl)` for corners of
  their own. Borders sit inside the element's size (`border-box`).
- **Borders of their own width on each side:** `s.BorderWidth(0, 0, 1, 0)`
  (a line below a header), as CSS's `border-width` with four values; a
  side of width 0 draws nothing. `s.BorderStyle(s.Dashed)` draws dashes
  about three times as long as the side is wide, with a dash at both
  ends; `s.Solid` is the default.
- **Gradients:** `ui.GradientFill` paints a `*ui.LinearGradient`,
  `*ui.RadialGradient`, `*ui.ConicGradient` or `*ui.Stripes` in place of
  the background (stripes over it), and `ui.BorderGradient` the border
  (see [Gradients, shadows and corners](#gradients-shadows-and-corners)).
- **Shadow:** `s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset}, more...)`,
  each painted over those before it; a `[]s.BoxShadow`, or a function,
  signal or memo of one, gives as many as it holds, which may change.
- **Clip:** `s.ClipInset(s.Inset{Top, Right, Bottom, Left, Percent, Radius})`
  clips the element and its children to its box inset, as CSS's
  `clip-path: inset()`; what it hides takes no clicks.
- **Opacity:** `s.Opacity(0.5)` (`0` to `1`; unset is opaque) fades the
  element and what is inside it as one, as CSS's opacity: children
  overlapping one another or the element's background show as one image
  at that opacity, not each through the others.
- **Pose:** `s.Pose(s.Transform{X, Y, XPercent, YPercent, Scale, Rotate, OriginX, OriginY})`,
  or a part of it (`s.X`, `s.Y`, `s.Translate`, `s.Scale`, `s.Rotate`,
  `s.Origin`, …), moves, scales and turns the element at paint time
  without affecting layout (see [Motion](motion.md#poses)); on a run of
  a [`RichText`](text.md#rich-text) it poses that run's words alone,
  in 3D too, the words beside them where they were.
- **Cursor:** `s.Cursor` takes any `s.Cursor...` value (`s.CursorPointer`,
  `s.CursorText`, `s.CursorGrab`, `s.CursorGrabbing`, `s.CursorMove`,
  `s.CursorResizeEW`, `s.CursorResizeNS`, `s.CursorResizeColumn`,
  `s.CursorResizeRow`, `s.CursorNotAllowed`, `s.CursorCrosshair`,
  `s.CursorNone`, `s.CursorProgress`, `s.CursorWait`, `s.CursorHelp`,
  `s.CursorCell`, `s.CursorZoomIn`, `s.CursorZoomOut`, `s.CursorAllScroll`,
  `s.CursorNoDrop`, …).
- **Text (inherited by descendants):** `s.Font`, `s.FontSize`,
  `s.FontWeight` (`s.Thin` 100, `s.Light` 300, `s.Regular` 400,
  `s.Medium` 500, `s.Semibold` 600, `s.Bold` 700, `s.Black` 900),
  `s.Italic`, `s.TextColor`, `s.LineHeight` (multiple of `FontSize`),
  `s.LetterSpacing`, `s.TextAlign` (`s.Start`, `s.Center`, `s.End`),
  `s.NoWrap`, `s.Underline`, `s.Strikethrough`. The nearest element that
  sets one gives it, `false` and `0` too. `s.MaxLines` clamps a single
  text element with `"…"`, and `s.SingleLine` keeps it on one line cut
  with `"…"`, which a row shrinks to nothing; neither is inherited.

Layout attributes (`s.Width`, `s.Height`, `s.Padding`, `s.Gap`,
`s.Align`, `s.Justify`, `s.Overflow`, `s.Position`, …) are documented in
[Layout](layout.md).

## Gradients, shadows and corners

A gradient is a value of its own: make it once, as a package variable,
so that a style that does not change compares as the same and costs
nothing.

```go
var sunset = ui.LinearGradient{Angle: 135, Oklab: true, Stops: []ui.GradientStop{
	{Color: s.Hex("#f97316"), At: 0},
	{Color: s.Hex("#db2777"), At: 1},
}}

var card = s.Of(
	ui.GradientFill(sunset),
	s.Radius(16, 16, 4, 4),
	s.Shadow(
		s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.12)},
		s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.08)},
		s.BoxShadow{Y: 1, Color: s.RGBA(255, 255, 255, 0.5), Inset: true},
	),
)
```

- `ui.LinearGradient` runs along `Angle` (CSS's: 0 up, 90 to the right)
  from `From` to `To`, or through `Stops`; `ui.RadialGradient` spreads
  from `Center` (a fraction of the box) to `Radius` DIPs, or to the
  farthest corner; `ui.ConicGradient` turns around `Center` from `Angle`.
  `Oklab: true` mixes their colors in Oklab, as CSS's `in oklab`.
- `ui.Stripes{Color, Width, Gap, Angle}` paints stripes over the
  background, as a progress bar's.
- `ui.BorderGradient` paints the border with a gradient, over the
  background, which keeps its own.
- Outer shadows paint under the background, inner ones (`Inset: true`)
  over it, inside the border, each over those before it.

## Masks, layers and blur

- `Element.Mask(layers...)` shows the element as much as the alpha of its
  masks, as CSS's `mask`: each `ui.Mask` a gradient (`Image`) across its
  box (`ui.MaskBorderBox`, `ui.MaskPaddingBox` or `ui.MaskContentBox`),
  composited with those under it (`ui.MaskAdd`, `ui.MaskSubtract`,
  `ui.MaskIntersect`, `ui.MaskExclude`), the first over the others. One
  gradient across the border box masks as it paints; layers make a mask
  once for each size.

```go
var fadeOut = ui.LinearGradient{Angle: 180, From: s.RGB(0, 0, 0), To: s.Transparent}

ui.ScrollView().Mask(ui.Mask{Image: fadeOut})
```

- `Element.Cache()` keeps what the element paints, with its children, in
  a bitmap of the GPU that frames draw as one image, as Flutter's
  `RepaintBoundary`: for a still subtree that costs much to paint, near
  something that changes. Its pose and opacity move the bitmap; it renders
  again only as what is inside it changes, or as its pose scales it, at
  the size it shows at (in steps while an animation scales it), so that
  it stays sharp. Its text keeps its subpixels (ClearType on Windows)
  only over an opaque background painted inside it, its own
  (`s.Background`) or a child's, not over what lies under it in the
  window: give a cached element over an opaque background that
  background too, or its text is smoothed in grayscale.
- `Element.Blur(sigma)` blurs the element and its children by `sigma`
  DIPs, as CSS's `filter: blur()`, from a bitmap of them as `Cache` keeps:
  a blur a signal or a transition moves blurs that bitmap again, without
  painting what is inside. On a run of a
  [`RichText`](text.md#rich-text) it blurs that run's words alone,
  under its pose, the words beside them crisp.

## Interactive states

Interactive states are attributes holding attributes, merged over the
element's style while they apply: `s.FocusWithin`, `s.Hover`,
`s.Pressed`, `s.Focused`, `s.FocusVisible`, `s.Disabled`, `s.Checked`,
`s.Invalid`, each over those before it. They require no bindings or
event handlers:

```go
var pill = s.Of(
	s.Padding(6, 14),
	s.Radius(999),
	s.Background(s.Palette.Surface),
	s.Hover(s.Background(s.Palette.SurfaceHover)),
	s.Pressed(s.Background(s.Palette.SurfacePressed)),
	s.Disabled(s.Opacity(0.45)),
)
```

`Focused` applies however the element got the focus; `FocusVisible`
applies only while the keyboard (or assistive technology) gave it, as
CSS's `:focus-visible`, merged over `Focused`. Use it for a ring or a
highlight that shows as Tab reaches the element but not as a click does:

```go
var swatch = s.Of(
	s.Radius(6),
	s.FocusVisible(s.BorderWidth(2), s.BorderColor(s.Palette.Focus)),
)
```

`FocusWithin` applies while the element or anything inside it has the
focus, as CSS's `:focus-within`, whether a click or Tab gave it: a
field's frame lit while its input is typed in.

`Checked` applies while the element is checked (`.Checked(v)`), with no
look of its own. `.Selected(v)` checks the element and gives it the
theme's look of a choice: the accent, faded in a window not drawn as
active, with the accent's text color. A `Checked` style of yours draws
over it:

```go
ui.Row().Selected(func() bool { return current.Get() == id }).Children(func() {
	ui.Text(name)
})
```

### Group states

To style an element by the state of an element around it, make the
outer element a group with `Element.Group()`, and give the inner one
`s.GroupHover`, `s.GroupPressed` or `s.GroupFocusWithin`, as Tailwind's
`group` and `group-hover:`. A row's actions that show while the row is
hovered, or while the keyboard is inside it:

```go
var (
	row     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(4, 8))
	actions = s.Of(
		s.Opacity(0),
		s.GroupHover(s.Opacity(1)),
		s.GroupFocusWithin(s.Opacity(1)),
		ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}),
	)
)

ui.For(files, fileKey, func(f *File) {
	ui.Row().Group().Style(row).Children(func() {
		ui.Text(f.Name).Style(s.Grow(1))
		ui.Row().Style(actions).Children(func() {
			ui.Button("Rename").OnClick(func() { rename(f) })
			ui.Button("Delete").OnClick(func() { remove(f) })
		})
	})
})
```

- `GroupHover` applies while the pointer is over the group: over its own
  room or over anything inside it. A group follows the pointer over its
  whole box, as an element with a `Hover` style does.
- `GroupPressed` applies while the group, or something inside it, is
  pressed, by the pointer or by Space on a focused button, as CSS's
  `:active`.
- `GroupFocusWithin` applies while the group, or something inside it, has
  the focus.
- An element follows the **nearest** group around it, so groups nest: a
  card's footer follows the card, and a row inside the card follows the
  row. (Tailwind's unnamed `group-hover:` matches any hovered ancestor
  group, which is why it also has named groups; following the nearest
  makes names unnecessary.) An element's own group styles do not follow
  itself, even if it is a group: they follow the group around it.

The group's states merge first and the element's own over them, so the
whole order is `GroupFocusWithin`, `GroupHover`, `GroupPressed`,
`FocusWithin`, `Hover`, `Pressed`, `Focused`, `FocusVisible`, `Disabled`,
`Checked`, `Invalid`: a button that darkens on its own `Hover` still
darkens inside a hovered row.

Group states cost what the element's own states cost: no binding runs,
and a change of the group's state restyles only the elements inside it
that have group styles, which each group keeps a list of as they mount,
move and unmount. See [What a style change costs](performance.md#what-a-style-change-costs).
Prefer them to `OnHover` with a signal and a style function, which run a
binding per change and build a whole style each time.

Built-in widgets set their own base style underneath yours, so
`ui.Button("Save").Style(pill)` merges over the button's defaults. A width
or height you set takes the place of the widget's own maximum along that
axis, as a `ui.Dialog` panel's 560 DIPs, unless it is a size of the
content (`Auto`, `MinContent`, `MaxContent`, `Fit`); a maximum you set
still holds. When
writing a reusable component of your own, set its defaults with
`Element.BaseStyle` so callers can override them with `Element.Style`.

The styles of states merge property by property too, yours over the
widget's, as the rest does. A `ui.Link` is underlined on hover; giving it a
hover color keeps the underline:

```go
ui.Link("Docs", url).Style(s.Hover(s.TextColor(s.Palette.Text)))
```

An empty state takes the widget's away: `s.Hover()` gives a link no
hover look, and `s.Enter(), s.Exit()` keeps a menu from moving as it
opens and closes. `s.Enter` and `s.Exit` merge as the states do.

### Conditions

`s.When(cond, attrs...)` is a state of the app's own: its attributes
apply while `cond` is true, and may hold states.

```go
var (
	selected = s.Of(s.Background(s.Palette.Selection), s.Hover(s.Background(s.Palette.Selection)))
	row      = s.Of(s.Padding(4, 8), s.Hover(s.Background(s.Palette.SurfaceHover)))
)

ui.Row().Style(row, s.When(func() bool { return picked.Get() == id }, selected))
```

## Colors

Create colors with package `style`:

- `s.RGB(r, g, b)` and `s.RGBA(r, g, b, alpha)`.
- `s.Hex("#2563eb")` (accepts `#rgb`, `#rgba`, `#rrggbb`, `#rrggbbaa`;
  panics on invalid input) and `s.ParseHex(str)` (returns an error).
- `s.Transparent`, the color of nothing. The zero `s.Color{}` is no
  color: an attribute given it sets nothing.
- `c.Alpha(a)` scales alpha while preserving theme tokens.
- `c.Mix(other, t)` mixes two colors in sRGB, and `c.MixOklab(other, t)`
  in Oklab, as CSS's `color-mix(in oklab)`: brighter between saturated
  colors.
- `c.Over(base)` paints `c` over `base` as the renderers blend them
  (source-over): `s.RGBA(0, 0, 0, 0.06).Over(card)` is the opaque color
  a translucent hover shows as over the card. Over a translucent base,
  the result is as opaque as the two together.
- `s.Oklch(l, c, h)` and `s.P3(r, g, b)` make colors that reach beyond
  sRGB, as CSS's `oklch()` and `color(display-p3)`. A window whose screen
  shows a wide gamut (a Mac's Display P3) draws them as they are, on the
  GPU, in fills, borders, shadows, gradients, text and shaders' uniforms;
  elsewhere, and on the CPU, they draw as their nearest sRGB colors.

### Theme tokens and adaptive pairs

- **`s.Palette`** names the 22 colors of the active theme: `Background`,
  `Surface`, `SurfaceHover`, `SurfacePressed`, `Border`, `Text`,
  `TextMuted`, `Accent`, `AccentHover`, `AccentPressed`, `AccentText`,
  `Danger`, `Warning`, `Success`, `Selection`, `Focus`, `Scrollbar`,
  `BorderStrong`, `Inverse` with `InverseText`: the theme turned over,
  dark in a light theme and light in a dark one, as tooltips and toasts
  stand out from what they are over, and `MenuHighlight` with
  `MenuHighlightText`: the item highlighted in a drawn menu, a select or a
  combobox, the accent unless the theme sets them.
- **`s.LightDark(light, dark)`** creates an adaptive color that resolves
  to `light` in light themes and `dark` in dark themes at paint time,
  without bindings (define pairs once as package variables; up to 224
  distinct pairs are tracked):

```go
var calloutBg = s.LightDark(s.Hex("#fef3c7"), s.Hex("#422006"))
```

A pair mixes on each side: `calloutBg.Mix(s.Hex("#ffffff"), 0.2)` is
another pair, of the light color mixed and of the dark one (mix it once,
too), and `Over` paints a pair over a color, or a color over a pair, on
each side the same way. A `s.Palette` token has no color of its own to
mix: resolve it first.

Both `s.Palette` tokens and `s.LightDark` pairs resolve automatically in
attributes and in `ui.Painter`. When custom code needs concrete RGBA values,
call `theme.Resolve(c)`:

```go
rgba := c.Theme().Resolve(s.Palette.Accent)
```

## Materials and effects

- `Element.Material(m)` (or `Element.MaterialFunc(fn)` for reactive
  materials) paints a `ui.Material` in place of `Background`, under the
  border — for example, [Liquid Glass](../plugins/glass.md).
- `Element.NativeGlass(spec)` requests system glass where supported
  (`c.NativeGlassSupported()`).
- `Element.Effect(fx)` renders the element and its children through a GPU
  shader effect (see [Shaders](shaders.md)).
- `Element.Mask`, `Element.Cache` and `Element.Blur` (see
  [Masks, layers and blur](#masks-layers-and-blur)).

## Themes and preferences

By default, every window follows the system's light or dark appearance
using `ui.LightTheme()` and `ui.DarkTheme()`. Customize the theme on
`c := ui.Current()`:

```go
c := ui.Current()
t := *ui.LightTheme()
t.Accent = s.Hex("#7c3aed")
t.AccentHover = s.Hex("#6d28d9")
t.AccentPressed = s.Hex("#5b21b6")
t.Radius = 8
c.SetTheme(&t)
```

- `c.Theme()` returns the window's active `*ui.Theme`.
- `c.SetTheme(t)` locks the window to `t`; `c.SetTheme(nil)` resumes
  following the system appearance.
- `c.SetThemes(light, dark)` follows the system's light/dark setting with
  your own pair of themes (`c.SetThemes(nil, nil)` resets to defaults).
- `ui.Theme` holds `Dark`, the 20 palette colors, `Radius`, `FontSize`,
  `Font`, `Spacing`, `FocusRingWidth`, `FocusRingOffset`,
  `ScrollbarWidth`, `ScrollbarStyle`, `TooltipDelay` (default `0.6s`;
  negative shows immediately) and `TooltipWarm` (how long after a tip the
  next shows immediately; negative never).
- `Theme.Space(n)` returns `n` units of the theme's `Spacing` (4 DIPs by
  default), and `Theme.Rem(n)` `n` times its `FontSize`, as CSS's `rem`,
  to size an app's own elements in step: a theme with a larger
  `Spacing` spaces them out. The built-in widgets follow the `Spacing`
  of the theme they show in, the window's or a `Themed`'s, too: their
  paddings, gaps and sizes, made for 4,
  scale with it (3 compact, 5 roomy), as do the base styles of your own
  components (`Element.BaseStyle`). What `Element.Style` sets stays as it
is.

```go
t := ui.Current().Theme()
ui.Column().Style(s.Gap(t.Space(2)), s.Padding(t.Space(4)))
ui.Icon(star).Style(s.Width(t.Rem(1.25)))
```

- `Theme.Radius` (6 in the default themes) rounds the corners of the
  built-in controls in the theme, the window's or a `Themed`'s: buttons,
  fields, segmented controls and tabs, menus and popovers, list, tree and
  table rows. Corners made rounder or squarer than a button's (a menu's 8,
  a segment's 4) move with it, to no less than 0. A radius set with
  `s.Radius` on an element stays as it is.
- `ScrollbarStyle` styles the window's scroll bars (see
  [Scroll view](scroll.md#scroll-bars)).
- Keyboard-focused controls automatically draw a focus ring in
  `Theme.Focus`, `Theme.FocusRingWidth` DIPs wide (2 by default) and
  `Theme.FocusRingOffset` DIPs outside their edge (1); see [Custom
  widgets](custom-widgets.md#focus-rings-and-disabled-looks) for an
  element's own.

`c.Preferences()` (and `p.Preferences()` inside `Draw`) returns the
desktop's accessibility preferences, which the window tracks live:

- `ReduceMotion`: the user prefers less motion (see [Motion](motion.md)).
- `ReduceTransparency`: the user prefers opaque surfaces over translucent
  materials.
- `HighContrast`: the user prefers higher contrast.
- `Accent`: the system's accent color, unset where it has none.
- `TextScale`: how much larger the user wants text, 1 by default (the
  text size settings of Windows and GNOME).
- `Pointer` and `AnyPointer`: how accurate the primary pointer and the
  most accurate one are (`PointerFine`, `PointerCoarse`, `PointerNone`),
  as CSS's `pointer` and `any-pointer`; `Hover()` and `AnyHover()` tell
  whether they hover, as a mouse does and a finger does not.

While the app sets no theme of its own, the window's theme follows them:
the accent, stronger borders under `HighContrast`, and text `TextScale`
times larger. A theme of your own follows them with
`Theme.WithPreferences`, and takes an accent of your choice, with its
hover and pressed shades and the text on it, with `Theme.WithAccent`:

```go
ui.Effect(func() {
	c.SetTheme(brand.WithPreferences(c.Preferences()))
})
```

A window not taking the keyboard draws the accent in
`Theme.InactiveAccent` (see [Windows](windows.md#active-hidden-and-region)).

### Component theme values

A component library can keep a value on a theme with `ui.NewThemeKey[T]`.
Create the key once and share its pointer. Two keys of the same type
hold independent values.

```go
var rimWidth = ui.NewThemeKey[float32]()

func preview() {
	theme := rimWidth.With(ui.LightTheme(), 2)
	ui.Themed(theme).Children(func() {
		ui.Box().Style(s.Width(80), s.Height(32)).Draw(func(p *ui.Painter, r ui.Rect) {
			width, ok := rimWidth.Lookup(p.Theme())
			if !ok {
				width = 1
			}
			p.Border(r, s.Palette.Border, width, 4)
		})
	})
}
```

`With` returns a new theme and leaves its input unchanged. `WithAccent`,
`WithPreferences` and the copy used when a window becomes inactive keep
the values. `Lookup` returns the zero value and false for a missing key
or nil theme. A stored zero value still returns true. Treat reference
values such as slices and maps as immutable across copies.

### Themes for part of a view

`ui.Themed(t)` shows what it holds in the theme `t` rather than the
window's: a column whose `s.Palette` colors resolve in `t`, whose texts
take `t`'s `Font`, `FontSize` and `Text`, whose widgets follow `t`'s
`Spacing`, and which paints `t`'s
`Background` unless styled otherwise (`s.Transparent` keeps what is
behind it). `c.Theme()` returns `t` while its elements are made and
`p.Theme()` while they paint, and the popovers, menus, tooltips, dialogs
and popups opened from inside it take `t` too. It takes a `*ui.Theme`,
or a function, signal or memo giving one, which it follows; `nil` keeps
the theme around it. In a window not taking the keyboard, its accent
fades to `t`'s `InactiveAccent`, as the window's does (`p.Theme()` is
then that faded copy). A theme picker previews both looks side by side:

```go
ui.Row().Style(s.Gap(12)).Children(func() {
	for _, t := range []*ui.Theme{ui.LightTheme(), ui.DarkTheme()} {
		ui.Themed(t).Style(s.Grow(1), s.Padding(16), s.Gap(8), s.Radius(8)).Children(func() {
			ui.Text("Preview")
			ui.Button("OK")
		})
	}
})
```
