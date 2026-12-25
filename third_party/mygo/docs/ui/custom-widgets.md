# Custom widgets

A custom widget in MyGo is a plain Go function that makes retained
elements, keeps its own state in signals, styles itself with the attributes
of package `style` (imported as `s`), and handles input through callbacks.
It runs once when mounted, so it needs no `Local` store or element key
juggling.

```go
var spoilerBase = s.Of(
	s.Padding(2, 6),
	s.Radius(4),
	s.Cursor(s.CursorPointer),
)

// Spoiler hides text until clicked, or pressed with Enter or Space.
func Spoiler(text string) ui.Element {
	shown := ui.NewSignal(false)
	return ui.Box().
		BaseStyle(spoilerBase).
		Style(s.Dynamic(func() s.Attr {
			if shown.Get() {
				return s.Background(s.Palette.Surface)
			}
			return s.Background(s.Palette.Text)
		})).
		Focusable().
		Role(ui.RoleButton).
		Label("Reveal spoiler").
		OnClick(func() { shown.Set(!shown.Peek()) }).
		Children(func() {
			ui.Text(text)
		})
}
```

Use `Element.BaseStyle` for a widget's default look when callers should be
able to override its properties with `.Style(...)`. `BaseStyle` sits underneath
`Style`, just as built-in widgets' styles do; call it before `Style`.

## Effects and cleanup

When a widget starts background work — a goroutine, a ticker, a network
stream or a subscription — capture `c := ui.Current()` before starting the
goroutine, publish updates on the main thread with `c.Post`, and register
teardown with `ui.OnCleanup`:

```go
// Feed shows lines read from url while it is mounted.
func Feed(url string) ui.Element {
	c := ui.Current()
	lines := ui.NewSignalFunc([]string(nil), nil)
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	go readLines(ctx, url, func(line string) {
		c.Post(func() {
			lines.Update(func(ls []string) []string { return append(ls, line) })
		})
	})
	return ui.Column().Children(func() {
		ui.For(lines, func(line string) string { return line }, func(line string) {
			ui.Text(line)
		})
	})
}
```

- `ui.OnCleanup` runs on the main thread when the owner that mounted the
  widget is disposed: a `Show` branch hiding, a `For` row leaving, a
  `Dynamic` rebuilding, an overlay closing, a router dropping an old page,
  or the window closing.
- Cleanups registered inside a `ui.Effect` also run before that effect
  runs again.
- Cancel background work and return promptly rather than blocking the main
  thread waiting for a goroutine to exit.
- Virtual collections (`List`, `Table`, `Tree`, `GridView`) mount only the
  rows in view, disposing rows as they scroll away and remounting them
  when they return. Keep state that outlives a row in the app's model.

## Custom painting

Paint directly into an element's box with `Element.Draw(func(p *ui.Painter,
r ui.Rect))`. Because `Draw` runs during the paint pass rather than a
reactive tracking scope, it does not subscribe to signals: read signals
with `Peek` inside `Draw` and call `el.Repaint()` from a `ui.Effect` or
handler whenever what it paints changes:

```go
func ProgressRing(progress *ui.Signal[float64]) ui.Element {
	el := ui.Box().BaseStyle(s.Width(32), s.Height(32)).Role(ui.RoleProgress)
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		var ring ui.Path
		ring.Circle(r.X+r.W/2, r.Y+r.H/2, min(r.W, r.H)/2-2)
		p.StrokePath(&ring, 3, s.Palette.Border)
		p.StrokePath(ring.Trim(0, float32(progress.Peek())), 3, s.Palette.Accent)
	})
	ui.Effect(func() {
		progress.Get()
		el.Repaint()
	})
	return el
}
```

See [Drawing](drawing.md) for paths, gradients, text shaping, images and
transforms.

## Custom sizing and virtual layout

For a leaf widget that computes its own intrinsic size (for example, a
paragraph row in a rich text editor or a chart plot), use
`Element.Measure`:

```go
el := ui.Box().Measure(func(maxW, maxH float32) (w, h float32) {
	return measureContent(maxW, maxH)
})
```

`Measure` returns the content size within `maxW` by `maxH` (padding and
border are added around it). Call `el.Relayout()` when the data affecting
its size changes.

For a container that creates, positions and removes its own children as
the user scrolls — such as `ui/editor` managing visible lines of a large
file — implement `ui.Placer` (`ContentSize() (w, h float32)` and
`Place(w, h float32)`) and attach it with `Element.Placer(p)`:

- Inside `Place`, size children with `child.MeasureWithin(maxW, maxH)`,
  place them with `child.Place(x, y, w, h)`, and discard children that
  left the viewport with `child.Remove()`.
- A signal `Place` sets lays out what reads it in the same frame: what it
  changes outside the element lays out after `Place` returns, and what it
  changes inside, which `Place` already placed, has the element place its
  children again in the same frame. Setting the room's size in a signal
  that the children's styles read is fine, though handing the size to the
  children with `child.Place` is cheaper: it needs no second round.
- Call `el.Relayout()` when what the placer places or its `ContentSize`
  changed: it places its children again without laying out ancestors and,
  where the element is sized by its content and `ContentSize` returns
  another size, measures it again and lays out what is around it, in the
  same frame. Setting the `Placer` again is not needed for that.
- Call `el.Shown()` inside `Place` if the element is sized to its content
  inside an outer scroll container; the engine will call `Place` again
  whenever the visible slice changes. `el.Reveal(rect)` scrolls enclosing
  scroll containers to bring a sub-rectangle into view.

`Place` places the element's children, or elements inside plain boxes
it placed, as `ui/editor` places its lines in a box over the whole
editor. It never places a scroll container's child from outside the
container: a scroll view knows how far it scrolls by laying out what it
holds itself, and does not scroll over what was placed past it. A Placer
that holds a scroll view places the scroll view, and the scroll view's
child, if it places what it holds, has a `Placer` of its own, as large
as what it holds (`ContentSize`). The inspector's builds log such a
`Place`, once for each place in the code.

## Custom text editors

For custom text widgets that manage their own buffer, caret, selection and
input methods (IME):

- `Element.TextClient(tc)` connects a simpler paragraph-level `ui.TextClient`
  (`InsertText`, `Compose`, `EndComposition`, `TextInputState`). Optional
  methods `PointerCursor(x, y float32) s.Cursor`, `Command(name string,
  run bool) bool` (for Edit/Format menu commands), and
  `KeyReleased(ui.KeyEvent) bool` are detected automatically.
- `Element.TextInputClient(client)` connects a full UTF-16 range-based
  `ui.TextInputClient` (`TextForRange`, `Selection`, `MarkedRange`,
  `ReplaceText`, `SetMarkedText`, `UnmarkText`, `BoundsForRange`,
  `IndexForPoint`), with optional `ui.TextInputSelectionSetter`,
  `ui.TextInputOptions`, `PointerCursor`, and `Command`. Pair with
  `OnKey`, `OnPointer` and `Draw`.

## Accessibility and input

Give custom widgets a [`Role`](accessibility.md#roles), a `Label`, and
`Checked`/`Disabled` states, the states and ranges of
[their own](accessibility.md), and, for one that keeps its own text or
draws parts with no element, `Element.AccessText` and
`Element.AccessChildren` ([custom descriptions](accessibility.md#custom-descriptions)). Handle input with
`Focusable`, `OnClick`, `OnPointer`, `OnPointerMove`, `OnKey`, `OnKeyUp`,
`OnScroll`, `OnHover` and `OnFocus` (see [Input](input.md)).

## Focus rings and disabled looks

A focusable element draws the theme's focus ring around its box while
the focus came from the keyboard. `FocusRing(false)` turns it off,
`FocusRingOffset(d)` sets how far outside its edge it goes, in DIPs
(negative draws it inside), and `FocusRingColor(c)` colors it otherwise
than `Theme.Focus`. A widget whose ring goes around a part of it turns
its own off and draws one with `p.FocusRing(r, radius)` while
`FocusVisible()` reports that the focus came from the keyboard:

```go
var pos float32 // 0 to 1
knob := ui.Box().Style(track).Focusable().FocusRing(false)
knob.Draw(func(p *ui.Painter, r ui.Rect) {
	thumb := ui.Rect{X: r.X + pos*(r.W-r.H), Y: r.Y, W: r.H, H: r.H}
	p.Fill(thumb, s.Palette.Accent, r.H/2)
	if knob.FocusVisible() {
		p.FocusRing(thumb, r.H/2)
	}
})
```

A widget that shows the keyboard's focus with a look of its own in place
of a ring, as a border, turns the ring off and gives its style a
`s.FocusVisible` style: `.FocusRing(false).Style(s.FocusVisible(s.BorderColor(s.Palette.Focus)))`.

A disabled element shows at half its opacity with what is inside it, or
the share its theme's `DisabledOpacity` gives (0.64, say, for a design
system's), unless its `Disabled` style sets an opacity of its own (the
theme's `DisableAutoDimming` turns this off for all); what is inside it is
disabled too, and its `Disabled` styles apply. `DimDisabled(false)` keeps
it opaque, for a widget that shows it is
disabled with a look of its own: its drawing reads `p.Disabled()`, true
while it, or an element it is inside, is disabled, and paints again as
that changes.

## Headless bases

The built-in widgets are bases with the theme's look: a base has the
widget's behavior, keys and what assistive technology reads, and no look
of its own, as Base UI's components, so a widget of your own design
behaves as the built-in one does. `ui.Button` is `ui.ButtonBase` with a
background, a border and a text:

```go
ui.ButtonBase().Label("Close").OnClick(close).
	Style(s.Padding(6), s.Radius(6), s.Hover(s.Background(s.Palette.SurfaceHover))).
	Children(func() { ui.Icon(xmark) })
```

A base of one element returns it; a base of several returns its parts
(`…Parts`), which the app styles and fills:

| Base | Parts |
|---|---|
| `ButtonBase()` | the button |
| `CheckboxBase(checked)`, `CheckboxStateBase(state)`, `SwitchBase(on)` | the box, `Checked` while on; `CheckboxStateBase` can be mixed (`CheckOff`, `CheckOn`, `CheckMixed`) |
| `SliderBase(value, lo, hi, options)` | the slider, set by the pointer and the keys, across or up (`SliderOptions{Orientation, Step, LargeStep}`); draw it from `value` |
| `TextInputBase(value)`, `TextAreaBase(value)` | the field, editing as `TextInput` and `TextArea` do |
| `TabsBase(selected)` | `List`, and `Tab()` for each tab; `Reorder(move)` and `OnClose(close)` let the user drag and close them, with a `CloseButton()` in each |
| `SegmentedBase(selected)` | `Group`, and `Segment()` for each segment |
| `CollapsibleBase(open)` | `Trigger`, and `Panel(fn)` |
| `AccordionBase()` | `Root`, and `Item(open)` for each section's `Trigger` and `Panel` |
| `TreeBase(roots, key, children, row)` | the tree, whose `row` makes the whole row |
| `MenuBase(open)`, `ContextMenuBase(target, open)` | `Trigger`, and `Popup(fn)` with `Item()`, `CheckItem(checked)`, `RadioItem(selected, value)`, `Separator()`, `Group(fn)`, `Submenu()`; an item's `KeepOpen()` |
| `SelectBase(selected)` | `Trigger`, and `Popup(fn)` with `Item(value)` |
| `ComboboxBase(text)` | `Input`, and `Popup(fn)` or `Inline(fn)` with `Item(value)` and `Empty(fn)` (see [combobox](combobox.md#headless)) |
| `PopoverBase(anchor, open, fn)`, `DialogBase(open, fn)`, `TooltipBase(anchor, text, fn)`, `PreviewCardBase(trigger, fn)`, `ToastViewportBase(viewport, toast)` | see [overlays](overlays.md#headless-overlays) |

`Element.MenuBase(open)` makes an element the app made, as a split
button's arrow, a menu button with the same parts, keeping its look.

A base that holds a label beside something is a row, as it was before
1.0: `ButtonBase` (centering what it holds) and so a menu's or a select's
`Trigger`, `CheckboxBase`, the `Item` of a menu, a select or a combobox,
and the `List` and `Group` of tabs and segments and each `Tab()` and
`Segment()`. A `Style` with `s.Direction(s.Vertical)` makes one a column.

States show through the style: `Checked` on a chosen tab, a checked box
or an option chosen, `Focused` on the highlighted item of a menu or a
select, `Checked` on the highlighted option of a combobox, whose field
keeps the focus, `Disabled` on what cannot be used.

`ui.ToggleBase` and `ui.RadioBase` are the toggle and the radio button
without a look ([toggle](toggle.md#without-a-look),
[radio](radio.md#without-a-look)).
