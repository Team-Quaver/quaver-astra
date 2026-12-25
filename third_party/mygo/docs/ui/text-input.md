# Text input

<!-- preview text-input 250 -->

`ui.TextInput` makes a single-line text field editing a
`*ui.Signal[string]`, and `ui.TextArea` a multi-line one. Typing writes to
the signal; read it in a binding, memo or `ui.Effect` to react to edits.

```go
name := ui.NewSignal("")
notes := ui.NewSignal("")

ui.TextInput(name).
	Placeholder("Name").
	OnSubmit(func() { greet(name.Peek()) }).
	Label("Name").
	Style(s.Width(320))

ui.TextArea(notes).
	Placeholder("Notes, on as many lines as you like").
	Label("Notes").
	Style(s.Width(320), s.MinHeight(80), s.MaxHeight(160))
```

## Options

Both `*ui.TextInputElement` and `*ui.TextAreaElement` embed `ui.Element`
and take:

- `Lines(min, max)`, on a `TextArea`, makes it as high as its text from
  `min` lines up to `max`, past which it scrolls, as a message field grows
  with what is typed: `ui.TextArea(draft).Lines(1, 8)`. Its `MinHeight`
  (the theme's 80 DIPs) still holds it: `s.MinHeight(0)` lets it be one
  line high.
- `Placeholder(s)` shows muted text while the field is empty, and names
  the field for assistive technology if no `Label` is set.
- `OnSubmit(fn)` runs `fn` on Enter in a `TextInput`, and on Cmd+Enter
  (Ctrl+Enter on Windows and Linux) in a `TextArea`.
- `ReadOnly(v)` keeps the text from being edited while true, hiding the
  caret while still allowing focus, selection, scrolling and copying. It
  takes a `bool`, or a signal, memo or function giving one.
- `InputMethod(v)` sets whether the system's input methods compose text
  in the field, on by default. Turned off, keys type the characters of
  the keyboard's layout and nothing is composed, as a field a security
  key types a one-time code into wants with Pinyin on; turning it off
  while composing drops what was composed. It takes a `bool`, or a
  signal, memo or function giving one. Browsers cannot turn input
  methods off, and iOS and Android ignore it.
- `Disabled(v)` grays the field out and prevents clicks and focus.
- `Style` overrides the field's look (padding, width, height, border,
  focused border color, font).

To focus a field from a handler, keep a reference with `Ref` and call
`Focus`:

```go
var search ui.Element
ui.TextInput(query).Placeholder("Search").Ref(&search)
ui.Shortcut(ui.Cmd, ui.KeyF, func() { search.Focus() })
```

## Sizing and scrolling

A `TextInput` stays on one line and scrolls horizontally to keep the caret
in view.

A `TextArea` wraps lines at its width and is a line high for each
paragraph of its text, three lines at least, and its `MinHeight` (80
DIPs by default): the text it wraps past that scrolls vertically with a
scroll bar, keeping the caret in view, as does all of it past an
`s.Height` or `s.MaxHeight`. Each keystroke shapes only the paragraph it changes, and a text
area given a height lays out only the paragraphs in view and the
caret's: the heights of the others are estimated until they show, so a
text of many thousands of paragraphs opens, scrolls and takes keys as
fast as a short one.

## Styled runs

`TextRanges(v)` styles runs of a field's text, as a message field shows
the mentions in what is typed: each `ui.TextRange` gives runes `Start`
up to `End` a `Color`, a `Weight`, and a box: a `Background` with
`Radius`, a border (`BorderWidth`, `BorderColor`) and `PaddingX`, room
before its first rune and after its last that carets, selections and
clicks go by. It takes a list, or a function, signal or memo giving one,
which it follows as the text changes:

```go
draft := ui.NewSignal("")
ui.TextInput(draft).TextRanges(func() []ui.TextRange {
	var out []ui.TextRange
	for _, m := range mentions(draft.Get()) {
		out = append(out, ui.TextRange{Start: m.Start, End: m.End,
			Color: s.Palette.Accent, Background: s.Palette.Selection, Radius: 4, PaddingX: 2})
	}
	return out
})
```

Ranges count runes and may overlap and nest, as the attributes of an
attributed string: each of `Color` and `Weight` is that of the last
range given that sets it, and the box that of the last range with a
fill, border or padding. A range draws its box as one whatever other
ranges color its runes, and breaks it where its line wraps or, in a
`TextArea`, where a newline ends its paragraph, padded and rounded only
at its ends, as CSS's `box-decoration-break: slice`. Calls add up, the
ranges of each given after those of the calls before. A password shows
none, and an input method's composition shows unstyled at the caret, or
inside the box of a range around it.

## Painting beside the lines

`TrackLines()` returns a `ui.Reader[ui.TextLines]` of where a
`TextArea` laid out its lines and how far it scrolled them, as of the
window's last frame, for a gutter of line numbers or marks beside the
text. The lines are the text's, between newlines: `Count()`, `Top(i)`
from the top of the first line (`Top(Count())` is the text's height),
`At(y)` the line at a height, and `Rows(i)`, where the rows of a line
the area wraps start, in runes. `Origin` is where the first line starts
inside the area's box, and `ScrollY` how far it scrolled: line `i` shows
at `Origin.Y + Top(i) - ScrollY`. It changes after a frame that moved
the lines, as an edit, a new width or a scroll do:

```go
area := ui.TextArea(code)
lines := area.TrackLines()
gutter := ui.Box().Style(s.Width(36), s.Overflow(s.Clip))
gutter.Draw(func(p *ui.Painter, r ui.Rect) {
	l := lines.Get()
	for i := l.At(l.ScrollY); i < l.Count(); i++ {
		y := r.Y + l.Origin.Y + l.Top(i) - l.ScrollY
		if y > r.Y+r.H {
			break
		}
		p.Text(p.ShapeText(strconv.Itoa(i+1), s.FontSize(11), 0), r.X+4, y, s.Palette.TextMuted)
	}
})
ui.Effect(func() { lines.Get(); gutter.Repaint() })
```

The area lays out the lines in view and those around them; the heights
of the others are estimated until they show, as the scroll bar's are.

## Scrolling the text

`area.ScrollTo(x, y)` scrolls the text to `y` DIPs from its start, as
`TrackLines().Get().ScrollY` reports it, to restore a reading position or
to follow a preview beside a source pane. Given an animation, as
`area.ScrollTo(0, y, ui.Smooth)`, it glides there. The next paint clamps
the offset to the text, laying out only the lines that come into view.
The caret, the selection and an input method's composition stay where
they are; typing or moving the caret then brings the caret into view as
usual. A `NoWrap` area scrolls sideways to `x` too. When the two panes
wrap differently, map a source line to its offset with `TextLines.Top`:

```go
lines := area.TrackLines()
area.ScrollTo(0, lines.Get().Top(line))
```

## Long texts: TextBuffer

A `*ui.TextBuffer` holds a text in a persistent tree of chunks: an edit
copies the chunks it touches, not the whole text, and a `Snapshot` keeps
a version of it, readable from any goroutine, for nothing.
`ui.TextAreaBuffer(buf)` and `ui.TextInputBuffer(buf)` edit one as
`TextArea` and `TextInput` edit a signal, without ever copying it whole:

```go
doc := ui.NewTextBuffer(contents)

ui.TextAreaBuffer(doc).Style(s.Width(style.Fill), s.Height(style.Fill))

// Saving in the background, from the version as it is now.
snap := doc.Snapshot()
go func() { f, _ := os.Create(path); snap.WriteTo(f); f.Close() }()
```

Offsets count runes: `Len`, `Slice`, `Replace`, `LineCount`, and a
snapshot's `Line`, `LineRange` and `LineAt`. `UTF16Offset`, `RuneOffset`,
`TextForRange` and `ReplaceUTF16` convert the system's text services'
UTF-16 offsets. `Set` and `Restore` replace the text, which the views
take as the app's (their undo history goes); edits views follow are made
on the main thread, in handlers and effects, or posted there with
`Context.Post`. `Version` counts the edits, and `Edits` returns it too,
following it in a binding, as a status line showing the text's length.

## Editing

Text inputs follow platform editing conventions:

- Pointer selection: click to place the caret, drag or Shift+click to
  select, double-click for a word, triple-click for a paragraph, and drag
  afterward to extend by words or paragraphs.
- Keyboard navigation: arrows by grapheme cluster, Option+arrows on macOS
  (Ctrl+arrows elsewhere) by word, Home/End (and Cmd+Left/Right on macOS)
  to the ends of the line, Option+Up/Down on macOS (Ctrl+Up/Down
  elsewhere) by paragraph, and Cmd+Up/Down (Ctrl+Home/End elsewhere) to
  the ends of the text. Add Shift to select. In a `TextArea`, Up, Down,
  Page Up and Page Down move by wrapped lines and pages. On macOS the
  Control keys of Emacs work as in the system's text fields: Control-A
  and -E to the ends of the paragraph, -K deletes to its end, -B, -F,
  -P and -N move, -H and -D delete a character.
- Clipboard and history: Cmd+A, C, X, V, Z and Shift+Cmd+Z (plus Ctrl+Y on
  Windows and Linux) select all, copy, cut, paste, undo and redo. On
  Windows and Linux, Ctrl+Insert, Shift+Insert and Shift+Delete copy,
  paste and cut too; with nothing selected, Shift+Delete deletes as
  Delete. A `TextInput` replaces line breaks in pasted text with spaces.
- Input methods (IME): composition is displayed underlined at the caret.
  The system's input methods read the whole text, and where each part of
  it shows, as in the system's own text fields: reconversion, the
  candidate window placed under the word, and an on-screen keyboard
  moving the caret. A composition is one step of the undo history.
- The Edit menu's Undo, Redo, Cut, Copy, Paste, Delete and Select All act
  on the field with the focus, and are enabled as they can act. Its
  context menu has the platform's editing commands; `ContextMenu`
  replaces it, and `Menu.EditItems` puts them in a menu of the app's own:

```go
ui.TextArea(notes).ContextMenu(func(m *ui.Menu) {
	m.Item("Insert Date").OnClick(insertDate)
	m.Separator()
	m.EditItems()
})
```

The caret blinks on the window's clock while the window has the
keyboard, and stops, asking for no frames, while it does not. It stays
shown once it has blinked for 30 seconds without a key or a move of the
caret, so that an idle window sleeps.

The editor keeps its caret, selection and undo history itself. Setting the
signal from the app updates the displayed text, clears any composition and
redo history, and clamps the caret and selection to the new length.
`TextSelection` reads the selection, in runes, and `SetTextSelection`
sets it, as an app completing the word being typed puts the caret after
it.

## Keys before the field takes them

`OnTextKey(fn)` has `fn` see the keys that type no text (Enter, Tab,
Escape, Backspace, Delete, the arrows, and those with Cmd or Ctrl) before
the field takes them; it reports whether it took the key, which then
does nothing else. `k.Text()` reads the text as the key comes and
`k.SetText` replaces it. A chat's composer sends with Enter and breaks
the line with Shift+Enter:

```go
ui.TextArea(draft).OnTextKey(func(k ui.TextKey) bool {
	if k.Key != ui.KeyEnter || k.Mods != 0 {
		return false
	}
	send(k.Text())
	k.SetText("")
	return true
})
```

While an input method composes, its keys are its own. `Composing()`
reports whether one does, and a binding reading it follows it, as a
hint that hides while the user picks a candidate.

## On-screen keyboards

`TextInput` accepts hints for on-screen keyboards:

- `Keyboard(k)`: `ui.KeyboardDefault`, `ui.KeyboardEmail`,
  `ui.KeyboardNumber`, `ui.KeyboardDecimal`, `ui.KeyboardPhone`,
  `ui.KeyboardURL`, `ui.KeyboardSearch`, `ui.KeyboardASCII`.
- `ReturnKey(k)`: `ui.ReturnDefault`, `ui.ReturnDone`, `ui.ReturnGo`,
  `ui.ReturnNext`, `ui.ReturnSearch`, `ui.ReturnSend`.
- `Capitalize(k)`: `ui.CapitalizeDefault`, `ui.CapitalizeNone`,
  `ui.CapitalizeWords`, `ui.CapitalizeSentences`,
  `ui.CapitalizeCharacters`.
- `Autocorrect(on)` turns corrections on or off.
- `Autofill(k)`: `ui.AutofillNone`, `ui.AutofillUsername`,
  `ui.AutofillPassword`, `ui.AutofillNewPassword`,
  `ui.AutofillOneTimeCode`, `ui.AutofillEmail`, `ui.AutofillName`,
  `ui.AutofillPhone`, `ui.AutofillAddress`, `ui.AutofillPostalCode`,
  `ui.AutofillCreditCard`.

On macOS and Windows, `ui.KeyboardASCII`, `ui.KeyboardEmail`, `ui.KeyboardURL`,
`ui.KeyboardNumber`, `ui.KeyboardDecimal` and `ui.KeyboardPhone` start the
focused field in alphanumeric mode with the input method available, and
restore the user's input mode when the field loses focus.

`TextArea` accepts `Capitalize` and `Autocorrect`.

```go
ui.TextInput(email).
	Placeholder("Email").
	Keyboard(ui.KeyboardEmail).
	ReturnKey(ui.ReturnNext).
	Capitalize(ui.CapitalizeNone).
	Autocorrect(false).
	Autofill(ui.AutofillEmail)
```

`ui.TextInputBase(value)` and `ui.TextAreaBase(value)` edit as
`TextInput` and `TextArea` do in an element without a look, which you
style.

## Accessibility

Assistive technology sees a text field named by its `Label` (or its
`Placeholder`), with its current value, and can select, insert or replace
its text unless it is read-only.
