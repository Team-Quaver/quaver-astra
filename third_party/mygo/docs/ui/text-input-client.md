# Text-input primitives

<!-- preview text-input-client 200 -->

For a control with its own buffer, selection model, rendering or editing
policy — such as a code editor, rich text editor or terminal — attach a
`ui.TextInputClient` (or the lighter `ui.TextClient`) to an element:

```go
ui.Box().Style(boxStyle).
	Label("Document").
	Role(ui.RoleTextField).
	TextInputClient(app.input).
	OnKey(app.input.key).
	OnPointer(app.input.pointer).
	Draw(app.input.draw)
```

`Element.TextInputClient` makes the element focusable and connects your
state to the platform's input methods and text queries. Your client owns
its storage (a string, rope, gap buffer or paragraph store), selections,
marked text and undo history; MyGo does not flatten the document on each
edit or impose formatting policy. After mutating your state, call
`el.Repaint()` (or update signals bound by other elements).

The [text-input example](../../examples/text-input) shows a small
application-owned text field with composition, pointer selection,
Edit-menu commands and custom drawing. For large indexed documents,
`ui/editor` implements `TextInputClient` on a rope buffer that lays out
only visible lines — see the [text-buffer example](../../examples/text-buffer).

## `TextInputClient` contract

Pass a pointer to a client kept for the lifetime of the element. Its
methods run synchronously on the main thread, batched and untracked like
event handlers:

| Method | Purpose |
| --- | --- |
| `TextForRange(ui.TextInputRange) (string, ui.TextInputRange)` | Return the requested text and the actual clamped/adjusted range. |
| `Selection() ui.TextInputSelection` | Report the primary native selection (`Range` and `Reversed`). Extra carets stay in application state. |
| `MarkedRange() (ui.TextInputRange, bool)` | Report the preedit range in the document, or false when none exists. |
| `ReplaceText(*ui.TextInputRange, string)` | Commit text in an explicit range; a nil range means the marked range if present, otherwise the selection. |
| `SetMarkedText(*ui.TextInputRange, string, ui.TextInputRange)` | Replace preedit, keeping its marked range; the third argument is the selection relative to the newly marked text. |
| `UnmarkText()` | Clear marked status while keeping the text. Also called when focus is lost. |
| `BoundsForRange(ui.TextInputRange) (ui.Rect, ui.TextInputRange, bool)` | Return element-relative caret or text geometry and its actual range, or false if offscreen/unavailable. Focusing an element scrolls its caret bounds into view. |
| `IndexForPoint(ui.Point) (int, bool)` | Hit-test an element-relative point and return a document offset, or false. |

Ranges count **UTF-16 code units**, matching native text services
(`NSTextInputClient` on macOS, GTK surrounding text on Linux, IMM32 on
Windows). `ui.UTF16Len(s)` and `ui.UTF16ByteOffset(s, index)` convert
between UTF-16 units and UTF-8 byte offsets without splitting surrogate
pairs.

A `TextInputClient` may also implement optional interfaces and methods
recognized by the engine:

- `ui.TextInputSelectionSetter` (`SetTextSelection(ui.TextInputRange)`):
  lets on-screen keyboards move the selection.
- `ui.TextInputOptions` (`NoInputMethod() bool`, `ReadOnly() bool`):
  disables IME composition (for example in a modal editor's normal mode)
  or marks the field read-only.
- `PointerCursor(x, y float32) s.Cursor`: returns a cursor shape for the
  pointer's element-relative position (`0` falls back to the element's
  `s.Cursor`).
- `Command(name string, run bool) bool`: handles Edit and Format menu
  commands (`"copy"`, `"cut"`, `"paste"`, `"selectAll"`, `"delete"`,
  etc.) while focused; returns whether the command is enabled, and runs
  it when `run` is true.
- `PrimarySelectionText() string`: the text Linux's PRIMARY selection
  offers, which a middle click pastes in other apps and in MyGo's
  editable inputs (including `TextInputClient`, which receives the
  pasted text through `IndexForPoint` and `ReplaceText`, where its
  `PointerCursor`, if it has one, shows the text cursor), unless the
  desktop turned middle-click paste off. Without it, the
  focused client's `Selection()` range is offered; implement it to offer
  every selection of a multi-caret editor, or to return `""` for text
  that must not leave the app, as a password. The engine reads it after
  an event or a change of `Selection()`, not every frame, and offers
  nothing while text is marked (an input method composing).

Keyboard navigation, pointer selection, clipboard policy and rendering
belong to your element's `OnKey`, `OnPointer`, `OnScroll` and `Draw`
handlers. While assistive technology is reading the window, the engine
lazily reads the element's accessible value from `TextForRange`,
converts `Selection()` from UTF-16 code units to runes, and reflects
`TextInputOptions.ReadOnly()`; pair `TextInputClient` with
`Element.Role(ui.RoleTextField)`, `Element.Label`, `Element.Placeholder`,
`Element.Multiline`, and `Element.ReadOnly` as needed, and call
`Element.Repaint` when the client's text or selection changes.

## `TextClient`

Widgets that only need simple paragraph-level IME composition and a
caret rectangle — such as a terminal — can attach the
simpler `Element.TextClient(tc ui.TextClient)` instead:

```go
type TextClient interface {
	InsertText(s string, replace bool, from, to int)
	Compose(s string, caret int, replace bool, from, to int)
	EndComposition()
	TextInputState() ui.TextInputState
}
```

`ui.TextInputState` carries `Caret` (in window coordinates), `Text` (the
surrounding paragraph), `Start` and `End` (in runes), and `Multiline`.
A `TextClient` can also implement `PointerCursor(x, y float32) s.Cursor`,
`Command(name string, run bool) bool`, `KeyReleased(ui.KeyEvent) bool`,
and `PrimarySelectionText() string`, the selection offered as Linux's
PRIMARY (a terminal's, whose `TextInputState` has none).

## Retained text layout

`ui.ShapeText(text, style, width)` (or `c.ShapeText` / `p.ShapeText`)
produces a `*text.Layout` using Core Text, DirectWrite or Pango. Positive
`width` wraps lines; `0` breaks only at newlines. Cache layouts per
paragraph or line and reshape only what an edit touches:

```go
layout := ui.ShapeText(paragraph, s.FontSize(16), availableWidth)
x, y, h := layout.Caret(runeIndex)
idx := layout.IndexAt(pointerX, pointerY)
rects := layout.Selection(startRune, endRune)

// Inside Draw:
p.Text(layout, originX, originY, p.Theme().Text)
```

Use `p.TextColored(layout, x, y, fallback, colorAt)` for per-rune
coloring (such as syntax highlighting) and `p.Decorate(layout, x, y,
from, to, color, underline, strike)` for underlines and strikethroughs.
For single-line glyph-by-glyph placement, see `ui.Shape` and
`Painter.Glyphs` in [Text](text.md#fonts-and-shaping).

## Rich text layout

`ui.ShapeRichText(spans, style, width)` (or `c.ShapeRichText`, or
`p.ShapeRichText` in a `Draw`, in the window's theme font and size where
`style` names none, and in the painter's text system) lays a
`[]ui.Span` out as `ShapeText` lays a string, each span in the font its `Style` gives over
`style`'s, with its inline objects (`ObjectWidth`, `ObjectHeight`,
`ObjectDescent`, whose boxes are the layout's glyphs marked `Object`) and
its `BaselineShift`. Paint it with `p.TextSpans(layout, spans, x, y,
color)`, with its spans' colors, backgrounds and lines, or with
`p.TextColored`, giving each rune a color of your own. `ui.ShapeRichTextWith(spans, style, ui.TextShape{...})`
(or `c.ShapeRichTextWith`, or `p.ShapeRichTextWith` in a `Draw`, as
above) lays it out as the paragraphs of a rich text editor or of a book:

- `Align` aligns the lines within `Width`: `s.Start`, `s.Center` or
  `s.End`; `RTL` lays them out as in an element laid out right to left.
- `Justify` stretches every line `Width` wraps to `Width`, but the last of
  each paragraph, widening the spaces between its words and the room
  after Han characters and kana. `Align` places the last lines, and a line
  with nothing to widen, as a long word broken across lines. Whitespace
  ending a line hangs past `Width`, as the layout keeps it.
- `Indent` moves the text's first line in by that many DIPs from the
  side its paragraph starts at, and wraps it that much narrower, as CSS's
  `text-indent`; lines after a newline are not indented.
- `NoBreakWords` lets a word wider than `Width` overflow it rather than
  break; `Balance`, `Pretty` and `BreakAll` wrap as `s.Balance`,
  `s.Pretty` and `s.BreakAll` do.

```go
layout := ui.ShapeRichTextWith(spans, s.Of(s.FontSize(17), s.LineHeight(1.5)),
	ui.TextShape{Width: column, Justify: true, Indent: 17 * 1.2})
```

The layout does all of this itself, from the lines the system's engine
breaks, so a paragraph wraps, stretches and indents alike on every
platform. Its `Lines` give each line's box (`X` including the alignment
and the indent), baseline and runes, as a reader paginating finds where
the next page starts.

## Carets in mixed-direction text

For visual navigation, keep a `ui.TextCaretPosition` (`Index`, in runes,
and `Affinity`). `ui.TextDownstream` shows the caret at the edge of the
text after it, `ui.TextUpstream` at that of the text before it: the two
differ at a bidirectional boundary or a wrapped line. A layout's
`CaretAt` paints that edge, `PositionAt` keeps it when hit-testing, and
`MoveCaret(position, direction)` moves one grapheme left (negative) or
right (positive) as the text shows. `SelectionRanges(anchor, caret)`
maps a visual selection to `ui.RuneRange`s, which can have gaps in
mixed-direction text:

```go
caret = layout.MoveCaret(caret, 1)
for _, r := range layout.SelectionRanges(anchor, caret) {
	rects = append(rects, layout.Selection(r.Start, r.End)...)
}
// Use the same ranges for copy, deletion and replacement in your buffer.
```
