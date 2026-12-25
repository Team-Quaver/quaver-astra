# Rich text editor

<!-- preview rich-text-editor 300 -->

Package `ui/richtext` edits attributed text, as NSTextView does on macOS and
SwiftUI's `TextEditor` bound to an `AttributedString`. It supports:

- **Formats:** bold, italic, underline, strikethrough, inline code, fonts,
  sizes, and colors.
- **Links:** opened by a click, and set from the app or with ⌘K.
- **Paragraphs:** headings, bulleted, numbered, and task lists, nested
  quotations, blocks of code, tables, and alignment.
- **Attachments:** images and custom drawings inside lines, and app elements
  as standalone blocks.
- **Editing:** word-processor shortcuts, Markdown shortcuts, the Format menu,
  and undo that restores formats with text.
- **Exchange:** rich copy and paste (JSON, HTML, RTF, Markdown, plain text),
  and input methods composing in the typing attributes.

The editor is backed by a virtual [`ui.List`](list.md) of paragraphs, so it
lays out and paints only the paragraphs in view — typing in a 100,000-paragraph
document updates only the paragraph edited.

```go
import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

doc := richtext.NewDocument(richtext.NewText("Hello"))

richtext.Editor(doc, richtext.EditorOptions{
	Label:    "Note",
	OnChange: func() { save(doc.Text()) },
}).Style(s.Grow(1), s.Width(s.Fill))
```

The [notes example](../../examples/notes) is a notes app with a formatting
toolbar, a link popover, the Format menu, and JSON persistence.

## Text

A `richtext.Text` is an immutable value of paragraphs (`ParagraphStyle`) made
of styled runs (`Attributes`). Methods return a new `Text` sharing unchanged
structure, so keeping versions for undo, saving, or reading from another
goroutine is cheap and race-free.

```go
note := richtext.TextOf(
	richtext.Paragraph{Style: richtext.ParagraphStyle{Heading: 1}, Runs: []richtext.Run{{Text: "Groceries"}}},
	richtext.Paragraph{Style: richtext.ParagraphStyle{List: richtext.Tasks}, Runs: []richtext.Run{
		{Text: "Milk, "},
		{Text: "oat", Attributes: richtext.Attributes{Weight: 700}},
	}},
)
note = note.Format(0, 9, func(a *richtext.Attributes) { a.Color = s.RGB(37, 99, 235) })
note = note.ReplaceString(note.Len(), note.Len(), "\nBread", richtext.Attributes{})
```

Offsets count runes, newlines included.

- **Read:** `String`, `PlainText`, `Paragraphs`, `Runs`, `AttributesAt`,
  `ParagraphStyleAt`.
- **Transform:** `Replace`, `ReplaceString`, `Format`, `FormatParagraphs`.
- **Codecs:** `MarshalJSON`, `UnmarshalJSON`, `Markdown`, `HTML`,
  `ParseMarkdown`, `ParseHTML`, `ParseRTF`.

Zero `Attributes` inherit the editor's font, size, and color. `Code`, `Link`,
and `Tag` do not extend when typing at their edges. `ParagraphStyle.QuoteDepth`
tracks nested quotations independently from list `Indent` (`Quote: true` with
depth `0` means depth `1`). `ParagraphStyle.Align` uses `richtext.Alignment`
(`AlignStart`, `AlignCenter`, `AlignEnd`).

Lists and tables are stored flat: a list item's `Indent` is its nesting level,
and table rows are paragraphs whose `Row` is `HeaderRow` or `BodyRow` with
tab-separated cells and `Columns` alignment string (`l`, `c`, `r`, or `-`).

`ParagraphStyle.ID` lets you attach stable application IDs to paragraphs that
follow edits, survive undo/redo, and serialize to JSON. Use
`doc.IdentifyParagraphs(newID)` to assign IDs automatically to new paragraphs:

```go
doc := richtext.NewDocument(chapter)
doc.IdentifyParagraphs(func() string { return rand.Text() })
```

## Documents

A `richtext.Document` holds the current `Text`, selection, typing attributes,
and undo history. Use it on the main thread (post updates from other
goroutines with `c.Post`).

Read methods (`Text`, `Version`, `Selection`, `TypingAttributes`,
`Formatting`, `CanUndo`, `CanRedo`) are reactive: bindings, memos, and effects
that call them follow document changes automatically, so a formatting toolbar
stays in sync with the selection:

```go
f := ui.NewMemoFunc(doc.Formatting, func(a, b richtext.Formatting) bool { return a == b })
tool := s.Padding(4, 9)
toolOn := s.Of(tool, s.Background(s.Palette.Accent.Alpha(0.18)))

ui.Button("B").OnClick(doc.ToggleBold).Style(s.Dynamic(func() s.Attr {
	if f.Get().Bold == richtext.FormatOn {
		return toolOn
	}
	return tool
}))
```

`Formatting` reports each character format as `FormatOff`, `FormatOn`, or
`FormatMixed`, along with `Link`, `Paragraph`, and `ParagraphsMixed`.

| Method | What it does |
|---|---|
| `ToggleBold`, `ToggleItalic`, `ToggleUnderline`, `ToggleStrikethrough`, `ToggleCode` | toggles a format on the selection or typing attributes |
| `Format(fn)` | changes any run attribute |
| `SetLink(url)` | sets or removes (`""`) a link |
| `SetHeading(level)`, `ToggleList(kind)`, `ToggleQuote`, `ToggleCodeBlock`, `Indent(levels)`, `SetAlign(a)` | formats selected paragraphs |
| `FormatParagraphs(fn)` | changes any `ParagraphStyle` field |
| `ToggleChecked(i)` | toggles the task box at rune `i` |
| `InsertText`, `Insert`, `InsertAttachment` | replaces the selection |
| `Edit(fn)` | applies multiple operations as one undo step |
| `Undo`, `Redo`, `BreakUndoCoalescing` | navigates undo history |
| `UndoName`, `RedoName` | what the step Undo or Redo takes did, as "Typing" or "Format" for an Edit menu's "Undo Typing"; `Edit.Name` names an app's step |
| `SetText` | replaces the document and clears history |
| `IdentifyParagraphs(newID)` | assigns IDs to paragraphs without one |

```go
doc.Edit(func(e *richtext.Edit) {
	e.ReplaceString(0, 0, "Dear Ann,\n", richtext.Attributes{})
	e.Format(0, 8, func(a *richtext.Attributes) { a.Italic = true })
})
```

## The editor

`richtext.Editor(doc, opts...)` draws an editor with a text-area look
(background, border, corners, focus border, padding); `richtext.EditorBase`
omits those for custom framing.

`EditorOptions` configures:

- `Label` (default `"Rich text"`, in the window's language) and `Placeholder`;
- `Font` (family), `FontSize` (DIPs), and `LineHeight` (ems);
- `ReadOnly` (selectable, copyable, clickable links) and `NoMarkdown`
  (disables Markdown typing shortcuts);
- `OnChange func()` — runs after each edit made by the user in the editor;
- `OnLink func(url string)` — handles link clicks instead of opening `http`,
  `https`, and `mailto` URLs in the system browser;
- `OnLinkCommand func()` — handles ⌘K / Ctrl+K (for example to open a link
  popover);
- `TagStyle func(tag string) s.Attr` — styles runs carrying a `Tag`;
- `Theme *richtext.Theme` — customizes colors, headings, lists, code, tables,
  and spacing;
- `Menu func(m *ui.Menu)` — replaces the default context menu. A right-click
  outside the selection first puts the caret where it was clicked, and the
  editor takes the focus, so the menu's commands act there;
- `OnCommand func(name string) bool` — intercepts Edit/Format menu commands
  (such as `"paste"`, `"copy"`, `"bold"`); returning true consumes the command;
- `OnKey func(key ui.Key, mods ui.Modifiers) bool` — intercepts keys before
  the editor handles them (such as arrow/Enter/Escape keys for a completion
  popup);
- `HideMarker func(style richtext.ParagraphStyle) bool` — leaves list markers
  unpainted while keeping their space and click targets;
- `Spans func(p int, style richtext.ParagraphStyle, spans []ui.Span) []ui.Span`
  — draws paragraph `p` otherwise: it gets the spans the paragraph is drawn
  as and returns them split, colored or spaced, their text the same (a
  block of code highlighted by its language, words a spell checker marks).
  It is asked as a paragraph is laid out and again as it changes;
  `SpansVersion func() int`, such as a signal's `Get`, lays every paragraph
  out again when its value changes;
- `Space func(p int) float32` — leaves more room above paragraph `p`, or
  less (down to none) when negative, as a list opens a gap where a dragged
  item would go. Above a block of code, more room is a margin outside its
  background. The editor follows the signals it reads;
- `NoScrollbar` — draws no scroll bar of the editor's own, for an editor
  as tall as its text in a page that scrolls; a press where the bar would
  be goes to the text.

```go
spell := ui.NewSignal(0) // bumped as the spell checker finds more
richtext.Editor(doc, richtext.EditorOptions{
	SpansVersion: spell.Get,
	Spans: func(p int, st richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
		if st.CodeBlock {
			return highlight(spans) // split by token, each colored
		}
		return markMisspelled(p, spans)
	},
	Space: func(p int) float32 {
		if p == dropAt.Get() {
			return 32 // room where a dragged item would go
		}
		return 0
	},
})
```

The caret blinks, on the window's clock: the editor asks for no frame
between blinks, and none while its window is in the background. A drag
selecting past the editor's top or bottom scrolls the text, faster the
further out the pointer is, and stops at the end of the text.

A paragraph of more than a few thousand runes, such as a log pasted
whole, is laid out in chunks, each starting a line, so its lines break
as in one layout: typing in it lays out the chunk being edited, not the
whole paragraph.

### Shortcuts

| Action | macOS | Windows and Linux |
|---|---|---|
| Bold, italic, underline | ⌘B, ⌘I, ⌘U | Ctrl+B, Ctrl+I, Ctrl+U |
| Strikethrough | ⇧⌘X | Ctrl+Shift+X |
| Code | ⌘E | Ctrl+Shift+E |
| Link | ⌘K | Ctrl+K |
| Numbered, bulleted, task list | ⇧⌘7, ⇧⌘8, ⇧⌘L | Ctrl+Shift+7, 8, L |
| Indent, outdent | ⌘], ⌘[ (Tab / ⇧Tab in a list) | Ctrl+], Ctrl+[ |
| Align start, center, end | ⌘{, ⌘\|, ⌘} | Ctrl+L, Ctrl+E, Ctrl+R |
| Heading 1–6, body | ⌥⌘1–⌥⌘6, ⌥⌘0 | Ctrl+Alt+1–6, Ctrl+Alt+0 |
| Previous, next paragraph | ⌥↑, ⌥↓ | Ctrl+↑, Ctrl+↓ |
| Start, end of document | ⌘↑, ⌘↓ | Ctrl+Home, Ctrl+End |

Markdown shortcuts format as you type unless `NoMarkdown` is set: `# ` to
`###### `, `- `, `* `, `+ `, `1. `, `[ ] `, `[x] `, `> `, ```` ``` ````+Enter,
and inline `**bold**`, `*italic*`, `_italic_`, `` `code` ``, and
`~~strikethrough~~`.

The [Format menu roles](../menus.md#roles) (`RoleFormatMenu`, `RoleBold`, …)
route automatically to the focused rich text editor.

## Theme

`EditorOptions.Theme` overrides non-zero fields over `richtext.DefaultTheme()`,
whose colors use `s.Palette` tokens and automatically follow light and dark
appearances:

```go
violet := s.Hex("#7c3aed")
richtext.Editor(doc, richtext.EditorOptions{
	FontSize:   15,
	LineHeight: 22.0 / 15,
	Theme: &richtext.Theme{
		Link:             violet,
		Checkbox:         violet,
		ParagraphSpacing: 0.6,
		Headings: [6]richtext.HeadingStyle{
			{Size: 24.0 / 15, Weight: 800, LineHeight: 30.0 / 24},
		},
	},
})
```

Lengths are in ems relative to `FontSize`, except `Padding` and
`QuoteBarWidth` (in DIPs). `Indent` is how far a level of a list or of
indentation goes, and `QuoteIndent` how far a level of quotation goes, its bar
at its start (three quarters of `Indent` when zero). `TaskInset` moves a
task's text that many ems past its list's indent, its check box in the first em
of that room, lined up with a bullet's text (zero keeps the box in the indent).
`FirstLineIndent` indents
the first line of body paragraphs, and `ParagraphSpacing` adds space between
them.

## Geometry and scrolling

- `doc.VisibleParagraphs()` returns `[]richtext.ParagraphBox` (`Index`,
  `Start`, `Top`, `Height` in DIPs relative to the editor's top) for lining up
  a margin or gutter beside the editor.
- `doc.CaretRect()` returns `(ui.Rect, bool)` for the caret's box relative to
  the editor, useful for anchoring a completion popup (`/` or `@`).
- While the editor has the keyboard, the line of the caret stays where it is
  as paragraphs above it change height (a block growing, room opening with
  `Space`, a paragraph inserted by the app): the text above it moves
  instead, as browsers keep the focused element in place. Scrolled to the
  top, or without the keyboard, the top of the view stays.
- `doc.ScrollToParagraph(i, align)` scrolls paragraph `i` to `s.Start`,
  `s.Center`, `s.End`, or `0` (nearest) without moving the caret.
- `doc.ScrollBy(dy)` scrolls the editor by `dy` DIPs, as far as its text
  goes, and reports whether it moved: an app dragging something of its own
  over the text scrolls it near the edges.
- `doc.ContentHeight()` returns `(float32, bool)`, the height of the text
  with the room around it, to size an editor to its text:

```go
// Size the editor to its text, in a page that scrolls.
h := ui.NewSignal[float32](0)
richtext.EditorBase(doc, richtext.EditorOptions{
	NoScrollbar: true,
	OnChange: func() {
		if ch, ok := doc.ContentHeight(); ok {
			h.Set(ch)
		}
	},
}).Style(s.Dynamic(func() s.Attr { return s.Height(h.Get()) }))
```

## Tables

Tables lay out cells side by side with column widths computed from up to the
first 100 rows. Tab / Shift+Tab move across cells (adding a row at the end),
Enter adds a row (or exits on an empty last row), Backspace/Delete never merge
cells, and Up/Down move between rows when leaving a cell's lines. Copying a
table writes both `richtext.Format` and tab-separated plain text.

## Attachments and blocks

An attachment is a `richtext.ObjectReplacement` (U+FFFC) rune whose
`Attributes.Attachment` holds an `*richtext.Attachment`:

```go
photo, _ := ui.DecodeBitmap(data)
doc.InsertAttachment(&richtext.Attachment{Image: photo, Name: "Beach", Width: 240})
```

Set `Draw func(p *ui.Painter, r ui.Rect)` to paint custom inline chips (as
[`examples/notes`](../../examples/notes) does).

Set `Element func(width float32) ui.Element` to render an attachment alone in
a paragraph as an interactive block element (such as a card or chart). The
element is made while its paragraph is in view, given the text's width, the
first layout's too; Enter or Tab moves focus into it, and Escape returns
focus to the text:

```go
card := &richtext.Attachment{
	Name:   "Poll",
	Height: 44,
	Element: func(width float32) ui.Element {
		return ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button("Vote").OnClick(vote)
		})
	},
}
doc.InsertAttachment(card)
```

`KeepBuilt` makes the element whether its paragraph is in view or not, and
keeps it: a video playing or a form half filled keeps its state as the
text scrolls away, and the text around it keeps its place as it changes
height out of view:

```go
video := &richtext.Attachment{
	Name:      "Demo",
	Height:    180,
	KeepBuilt: true,
	Element:   func(width float32) ui.Element { return player(width) },
}
```

## Input methods

The editor is the client of the system's input methods over its whole
text, as NSTextView is: they read any range of it, compose in place of a
selection that spans paragraphs, mark and replace ranges anywhere (as
reconversion and phones' autocorrection do), and place their candidate
windows by the boxes of the ranges they ask for. What is composed shows
at the caret, underlined, in the typing attributes, without being in the
text until it is committed; the selection it replaced and the commit are
one step of undo. On-screen keyboards move the selection, as iOS's space
bar held down does. The focus leaving commits what is composed, as it
stands.

## Copy, paste, and Markdown

Copying writes `richtext.Format` (JSON), HTML, and plain text. Pasting reads
the richest available format: `richtext.Format`, HTML, RTF, Markdown
(`transfer.Markdown`), then plain text. Paste and Match Style (⇧⌥⌘V) pastes
plain text in the current typing attributes.

`Text.Markdown()` exports CommonMark with GitHub tables, task lists,
strikethrough, and inline formatting; `richtext.ParseMarkdown` reads it back
using `ui/markdown/parser`. Text the user didn't format comes back as it was
written: a code fence's info string (`ParagraphStyle.CodeInfo`, such as
`go`), line breaks within a paragraph (read as U+2028 line separators, which
the editor shows as line breaks), and inline HTML the editor doesn't show,
which it keeps as text. `Markdown()` adds a backslash only where a character
would otherwise read as Markdown, so the editor can stand in for a plain text
field whose Markdown is sent as typed.

## Accessibility

Assistive technology sees a text field named by `Label`, multiline, with
its text and selection, and the formats of its runs: fonts, weights,
italics, underlines, colors, links and headings, which screen readers
read as they move through the text. A block's element is inside it.
