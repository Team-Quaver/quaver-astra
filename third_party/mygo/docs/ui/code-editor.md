# Code editor

<!-- preview code-editor 320 -->

Package `ui/editor` is a code editor and a [diff viewer](diff-viewer.md) for
native UI, designed after Zed's: syntax highlighting, several carets and
selections, soft wraps, folding, finding and replacing, completions, hovers,
diagnostics and inlay hints from the app or a language server, ranges shown as
something else, blocks between lines, and the commands and keys of code
editors. It lays out and paints only the lines in view, so a file of a million
lines scrolls and edits as one of ten.

```go
import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Kept by the app.
buf := editor.NewBuffer(source)
buf.SetLanguage(editor.LanguageFor("main.go"))
st := &editor.State{Buffer: buf, WrapGuides: []int{100}}

// In the view:
editor.View(st).Style(s.Grow(1), s.Width(s.Fill)).Focus()
```

A `State` holds the editor's buffer, options, and state (selections, folds,
scroll position). Zero values of option fields are the defaults, those of Zed.
`View(st)` makes a retained editor element: style it with `Style`, and call
`Focus()` to type in it immediately.

Because `View` is retained, changing option fields on `st` after it is mounted
takes effect when you call `st.Refresh()` (methods that change the `State`
refresh automatically, those that only read it don't). Bindings that read
`st.Version()`, `st.Selections()`, `st.Selection()`, `st.Cursor()`,
`st.CursorPos()`, or `st.SelectedText()` follow edits and cursor moves
automatically, as in a status bar:

```go
ui.Text(func() string {
	pos := st.CursorPos()
	return fmt.Sprintf("Ln %d, Col %d · %d lines", pos.Line+1, pos.Col+1, st.Buffer.LineCount())
}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
```

The [code editor example](../../examples/code-editor) edits files of several
languages, with completions, snippets, hovers, TODO diagnostics, gutter
changes, Markdown live preview, and a diff view.

## Buffers

A `Buffer` holds the text, its undo history, and its language. Several editors
and both sides of a diff can share one buffer: an edit in one shows in the
others, their carets moving with the text around them, and undo takes back the
buffer's last edit whichever editor made it.

```go
buf.Edit(editor.Edit{Start: 0, End: 0, Text: "// Generated.\n"})
buf.Transact(func() { // one step of undo
	buf.Edit(editor.Edit{Start: a, End: b, Text: name})
	buf.Edit(editor.Edit{Start: c, End: d, Text: name})
})
if buf.Modified() {
	if _, err := buf.WriteTo(file); err == nil {
		buf.MarkSaved()
	}
}
```

Offsets count bytes of UTF-8, and a `Pos` is a 0-based line and byte column:
`Pos` and `Offset` convert between them, and `Line`, `Slice`, and `String`
read the text. `Set` replaces the text as an undoable edit, and `Reset`
replaces it without history.

Typing in a row is one step of undo, until the caret moves or a pause of
300 ms; `EndGroup` ends the step where the app ends a burst of typing
itself, as when it saves. `EditJoined` makes edits part of the step the
last edit went into, which undo takes back with it, as a closing tag
renamed with the opening one typed in; once undo, redo, `EndGroup`,
`Reset` or a caret moved by the user has closed that step, they make one
of their own. A save that writes a `Snapshot` while typing goes on passes
it to `MarkSavedAt`, so that the text typed since leaves the buffer
modified:

```go
s := buf.Snapshot()
go func() {
	if err := save(s); err == nil {
		win.Update(func() { buf.MarkSavedAt(s) })
	}
}()
```

`OnEdit` tells a function of each version of the text, in order, as a
language server kept in step needs: the text before and after it, and the
ranges it replaced, whatever made it (an editor, undo, `Reset` or
`EditRemote`). It is told after the edit, one call at a time, by the
goroutine that made it, an editor's once the command or the typing that
made it is done, before the edit's method returns. When another goroutine
is telling the buffer's functions already, that one tells it as soon as
it is made: before or after the edit's method returns, and between two
edits of an editor's command. It may edit the buffer, which it hears of
once it returns:

```go
off := buf.OnEdit(func(old, new editor.Snapshot, changes []editor.Change) {
	server.DidChange(new.Version(), changes, new)
})
defer off()
```

Each step of undo has a name for an Edit menu's "Undo Typing", as
NSUndoManager's action names: `UndoName` and `RedoName` return it, and ""
for a step without one. The editor names the steps it makes in the
window's language (Typing, Paste, Cut, Move Lines, Indent, Replace,
Completion, …). An app names its own with `NameStep`, in `Transact` or
after an `Edit`:

```go
buf.Transact(func() {
	buf.NameStep("Rename Symbol")
	buf.Edit(edits...)
})
undo.SetLabel("Undo " + buf.UndoName())
```

`EditRemote` applies edits made elsewhere (such as from another device or a
merge) outside the undo history. Undo and redo keep working on the buffer's
own steps on top of those edits:

```go
buf.Edit(editor.Edit{Start: 0, End: 0, Text: "// Mine.\n"})
buf.EditRemote(editor.Edit{Start: end, End: end, Text: "// Theirs.\n"})
buf.Undo() // takes back "// Mine.", and "// Theirs." stays
```

A step that overlaps a remote edit leaves the history while the text stays as
it is; pass minimal diff ranges rather than replacing the whole text. Carets,
selections, folds, diagnostics, and inlays move through remote edits as
through any edit, and `Modified` still compares against the last `MarkSaved`.

Lines end in `\n` internally; `\r\n` and `\r` endings are remembered per line
and written back by `WriteTo`. `LineEnding` returns the predominant ending,
`MixedLineEndings` reports mixed endings, and `SetLineEnding` converts every
line:

```go
ending := map[string]string{"\n": "LF", "\r\n": "CRLF", "\r": "CR"}[buf.LineEnding()]
if buf.MixedLineEndings() {
	ending = "Mixed"
}
```

For tools that reorder complete lines, `Snapshot.LineEndingAt(i)` gives
each line's terminator, with an empty string for a line without one.
`EditWithLineEndings` takes the endings in each replacement's `Text`.
Use the same LF-normalized byte offsets as for `Edit`. Here, two
replacements swap the first two terminated lines and keep their breaks
distinct, even next to an empty line.

```go
s := buf.Snapshot()
if s.LineEndingAt(1) != "" {
	buf.EditWithLineEndings(
		editor.Edit{Start: 0, End: s.LineStart(1), Text: s.Line(1) + s.LineEndingAt(1)},
		editor.Edit{Start: s.LineStart(1), End: s.LineStart(2), Text: s.Line(0) + s.LineEndingAt(0)},
	)
}
```

The explicit endings are saved and undoable, including edits that only
change line endings. `Edit` and `Set` use the replaced breaks' endings
in order, then the local line's ending, as pasting does.

The buffer uses a persistent rope of chunks; a `Snapshot` is an immutable
version safe to read from any goroutine without locks. Call `c.Post` (or
`Window.Update`) when editing from another goroutine.

## Editing

The editor follows Zed's keybindings (Control replaces Command on Linux and
Windows):

- **Several carets.** Cmd+D selects the next occurrence of the selection or
  word; Cmd+Shift+L selects all occurrences; Cmd+Alt+Up and Down add a caret
  above or below; Alt+click adds a caret, and Alt+Shift+drag selects a column.
  Escape collapses back to one caret; Cmd+U undoes a selection change.
- **Selections by structure.** Ctrl+Shift+Right expands selection outward from
  word to string or brackets; Ctrl+Shift+Left shrinks it back.
- **Lines.** Alt+Up and Down move lines, Alt+Shift+Up and Down duplicate them,
  Cmd+Shift+K deletes them, Ctrl+J joins them, Cmd+/ toggles comments, Cmd+]
  and Cmd+[ indent/outdent, and Cmd+Enter opens a line below.
- **Typing.** Brackets and quotes auto-close and wrap selections; Enter keeps
  and adjusts indentation and continues line comments; closing brackets or
  keywords such as `end` outdent as typed.
- **Folding.** Gutter markers fold indented blocks or runs of imports;
  Cmd+Alt+[ and ] fold and unfold, Cmd+K Cmd+0 folds all, Cmd+K Cmd+J unfolds
  all, and Cmd+K Cmd+1 to 9 fold by level.
- **Finding.** Cmd+F opens the find bar (case, whole word, regex, in
  selection); Cmd+Alt+F opens replace; Cmd+G steps to the next match; Ctrl+G
  opens Go to Line. In narrow editors the bar drops the match count and
  secondary controls to fit.
- **The pointer.** Double-click selects a word, triple-click selects a line,
  dragging extends by unit and scrolls near edges, and Cmd+click goes to a
  definition.

`Run` executes a command, and `Bindings` adds or overrides key bindings
(including chords via `ThenMods` and `ThenKey`). Binding a key to
`editor.NoCommand` yields it to the app's own shortcuts. `CommandNamed` looks
up a command by name (such as `"selectNext"`):

```go
st.Bindings = []editor.Binding{
	{Mods: ui.Cmd, Key: ui.KeyP, Command: editor.NoCommand}, // the app's
	{Mods: ui.Cmd | ui.Shift, Key: ui.KeyD, Command: editor.DuplicateSelection},
}

ui.Button("Sort lines").OnClick(func() {
	st.Run(editor.SortLines)
})
```

Programmatic control on `State`:

- `Selections`, `Selection`, `SetSelections`, `Select`, `Cursor`, `CursorPos`,
  `SelectedText`, `Insert`, `GoTo`, and `ScrollTo`;
- `Find`, `FindMatches`, `FindQuery`, and `SetFindQuery`;
- `Fold`, `Unfold`, `Folded`, and `FoldImports`;
- `Composing` and `MarkedRange`: whether an input method is composing text,
  and the bytes it composes at the newest selection. Bindings reading them
  follow the composition, so a live preview built with `SetReplacements` can
  keep its markers as they are until it commits or cancels;
- `Focused`, `VisibleLines`, `ScrollY`, `SetScrollY`, `ScrollX`, `MaxScrollX`,
  `SetScrollX`, `ViewportHeight`, and `LineTop` (`LineTop(buf.LineCount())`
  is the total content height).

`OnInput` intercepts `editor.InputEvent` values (keys, `editor.InputText`,
`editor.InputCommand`, pointer, scroll) before the editor handles them;
returning true consumes the event. `NoInputMethod` disables system IMEs while
focused so keys reach `OnInput` directly as `editor.InputText` (useful for
modal editing such as Vim's normal mode; browsers cannot disable IMEs):

```go
st.CursorShape = editor.CursorBlock // normal mode
st.NoInputMethod = true
st.OnInput = func(ev editor.InputEvent) bool {
	if ev.Kind == editor.InputText {
		return vim.normalKeys(ev.Text)
	}
	return false
}
```

## Options

- `SoftWrap` wraps lines at the editor's width or `WrapColumn`; CJK wrapping
  respects opening and closing punctuation. `WrapIndent` is where the rows
  after a line's first start: as far in as the line (`WrapIndentSame`, the
  default), at the left edge (`WrapIndentNone`), or a level deeper
  (`WrapIndentDeeper`).
- `TextAlign` places the rows of lines in that width: `style.Start` (the
  default), `style.Center` or `style.End`, as a word processor aligns
  paragraphs; `style.SpaceBetween` justifies them, widening the spaces
  between the words of each row of a wrapped line but its last, and not of
  a row with right-to-left text. The spaces a row ends with do not count, a row wider than the room stays at the
  start, and indent guides show only at the start.
- `LineNumbers` (`LineNumbersOn`, `LineNumbersRelative`, `LineNumbersOff`),
  `GutterDigits` (3 when zero), `GutterPadding` (the space between the
  gutter and the text: 4 DIPs with a gutter and 8 without when zero, none
  when negative), `GutterMarks`, and `OnGutterClick`. A `GutterMark` is a
  dot in its `Color`, or with `Icon` set to `GutterError`, `GutterWarning`,
  `GutterInfo` or `GutterBookmark` that icon, for which the gutter widens
  (a bookmark beside another icon on its line is a small dot); its
  `Tooltip` shows as an element's tooltip does while the pointer rests on
  the mark. `GutterMarkColumn` keeps the icons' column from the start, so
  the text does not move as the first is set; `GutterMarkHint` shows a
  mark faintly on the line under the pointer that has none, offering one,
  with its `Tooltip`; and `OnGutterMarkClick` gets a click in the icons'
  column, which then does not reach `OnGutterClick`.
- In `View`, `Theme.ActiveLineGutter` fills the gutter on lines with a caret,
  including wrapped rows. `DiffView` uses its diff gutter styling even when
  `DiffState.Editable` is enabled. `Theme.GutterBorder` draws a separator
  inside the gutter's right edge in place of the outermost indent guide. Both
  colors default to transparent.
- `Theme.Transparent` leaves `Theme.Background` unpainted in `View` and
  `DiffView`, so what the app draws behind them shows through. Keep
  `Background` the color to expect there: the tints of changed lines are made
  for it, and the pinned scope headers stay filled with it.
- `LineBackgrounds` and `TextBackgrounds` fill lines or byte ranges under the
  text and selections; recompute them when `st.Version()` changes.
- `TabSize` and `Indent` (`IndentAuto`, `IndentSpaces`, `IndentTabs`,
  `IndentDetect`, plus standalone `DetectIndent`).
- `Whitespace` (`WhitespaceSelection`, `WhitespaceNone`, `WhitespaceAll`,
  `WhitespaceTrailing`, `WhitespaceBoundary`).
- Invisible characters show as a space in a box of the theme's `Warning`
  color, as VS Code's `editor.unicodeHighlight.invisibleCharacters` does:
  controls but tab, format characters such as zero-width spaces and the
  controls of bidirectional text, line and paragraph separators, and the
  blanks VS Code lists. A right-to-left override then reorders nothing,
  so code reads in the order a compiler reads it, which Trojan Source
  (CVE-2021-42574) hides code from reviewers with. Spaces other than
  U+0020 (the no-break space, U+2000 to U+200A, U+202F, U+205F) are
  outlined where they are; the ideographic space U+3000 is not. What shapes
  text shows as it is: joiners and non-joiners in Indic conjuncts and
  joining scripts (RFC 5892's CONTEXTJ), emoji ZWJ sequences, variation
  selectors after what they vary, a flag's tags, and a byte order mark
  opening the text. Diffs box them on both sides, unified diffs in deleted
  lines too. `NoInvisibleCharacters` (of `State` and `DiffState`) leaves
  them all to the font.
- `WrapGuides` (e.g. `[]int{80, 100}`) and `NoIndentGuides`.
- `NoStickyScroll`: by default the header lines of the scopes around the
  view's top, five at most, stay there as it scrolls, as VS Code's sticky
  scroll; clicking one brings its line into the text. Brackets make the
  scopes, or indentation in a language of `IndentScopes`, as Python and
  YAML.
- `BracketColors` colors the brackets of nested pairs by their depth, as VS
  Code's bracket pair colorization: the two of a pair share a color, and the
  four colors (`Theme.Brackets`) start over past the fourth. Brackets in
  strings and comments are left alone.
- `KeepFoldMarkers` keeps fold markers visible when the pointer leaves the
  gutter. By default only folded lines keep their markers. `NoFolding`
  turns folding off and hides them all.
- `ReadOnly`, `Placeholder`, `Label`, `NoAutoClose`, `NoActiveLine`,
  `NoScrollPastEnd`, `ScrollMargin` (3 when zero; negative removes
  margin).
- `NoExtendCommentsAtEnd` leaves a line comment when Enter is pressed at
  its end: the new line keeps the indentation, without the comment's
  marker. Enter before the rest of a comment still keeps that rest
  commented.
- `FitContent` sizes the editor to the height of its lines for embedding
  inside a scroll view; find and go-to-line bars stick to the visible top.
- `KeepScrollbars`, `NoScrollbars`, and `Scrollbar` (`editor.ScrollbarStyle`):

  ```go
  st.Scrollbar = editor.ScrollbarStyle{
  	TrackWidth: 14, ThumbWidth: 14, Square: true, Flush: true, MinLength: 20,
  	Thumb:  s.RGBA(121, 121, 121, 0.4),
  	Hover:  s.RGBA(100, 100, 100, 0.7),
  	Active: s.RGBA(191, 191, 191, 0.4),
  }
  ```

- `ScrollMarks` adds bookmarks or other app marks to the vertical scroll bar.
  Each `editor.ScrollMark` colors a zero-based, end-exclusive range of lines
  `[Start, End)` (up to the first 2,000 marks). Update the ranges and call
  `st.Refresh()` when editing moves the lines they refer to. Marks share a
  lane with diagnostics, which draw over them:

  ```go
  st.ScrollMarks = []editor.ScrollMark{
  	{Start: 24, End: 25, Color: bookmarkColor},
  }
  st.Refresh()
  ```

- `NoScrollbarCarets` hides the caret marks on the vertical scroll bar while
  keeping its thumb and the marks of changes, matches, and diagnostics.
- `Font` (`editor.Font`) and `LineHeight` (13 DIP monospace, 1.5× by default).
- `CursorShape` (`CursorBar`, `CursorBlock`, `CursorUnderline`, `CursorNone`).
- `SmoothCaret` glides focused carets to nearby positions reached with the
  keys. Edits, selection drags, scrolling jumps, and reduced motion place
  the caret immediately.
- `DiffBase` (`*editor.Buffer`) shows added/changed/deleted markers in the
  gutter (Cmd+F8 next change, Cmd+Alt+Z revert change).
- `ChangeColumn` keeps room for those markers while `DiffBase` is not set, so
  the text stays put when a base read after the file arrives.
- `ContextMenu func(m *ui.Menu)` appends custom items to the context menu.

## Minimap

`editor.Minimap(st)` shows the text of an editor's `State` small beside it,
in the colors of its syntax, with the rows in view lit. It has a row for
each row of the editor, so wrapped lines and folds match. A text taller
than it scrolls in it with the editor. A click brings the row clicked to
the top of the view; a drag or the wheel scrolls. Assistive technology
reads the editor and leaves the minimap out, as VS Code does.

```go
ui.Row().Children(func() {
	editor.View(st).Style(s.Grow(1), s.Height(s.Fill))
	editor.Minimap(st).Style(s.Width(86), s.Height(s.Fill))
})
```

## Languages and highlighting

`LanguageFor`, `LanguageForText` (checks shebangs), `LanguageNamed`, and
`Languages` come from package `ui/syntax` (re-exported by `ui/editor`). Over
35 languages are built in, including Go, JavaScript, TypeScript, JSON, Python,
Rust, C, C++, Java, Kotlin, Scala, Swift, Dart, C#, shell, YAML, TOML, SQL, R,
Ruby, Lua, PHP, CSS, HTML, ERB, Svelte, XML, Markdown, diff, Dockerfile,
Makefile, Protobuf, GraphQL, Zig, Nix, Jinja, and HCL.

### Custom languages

Describe a language of your own by its comments, strings, words, and operators,
and `editor.NewLexer` makes its tokenizer, the same one most built-in languages
use:

```go
tokenizer, err := editor.NewLexer(editor.LexerRules{
	LineComments:  []string{"--"},
	BlockComments: [][2]string{{"--[[", "]]"}},
	Strings: []editor.StringRule{
		{Open: "[[", Close: "]]", Multiline: true},
		{Open: `"`, Close: `"`, Escape: '\\'},
		{Open: "'", Close: "'", Escape: '\\'},
	},
	Words: map[string]editor.TokenKind{
		"function": editor.TokenKeyword,
		"local":    editor.TokenKeyword,
		"end":      editor.TokenKeyword,
		"nil":      editor.TokenConstant,
	},
	Calls:     true, // name( is a function
	Operators: "+-*/%^#=<>~:",
})
if err != nil {
	return err
}
lang := &editor.Language{
	Name:           "Lua",
	Extensions:     []string{".lua"},
	LineComment:    "--",
	Brackets:       []editor.BracketPair{{Open: "(", Close: ")"}, {Open: "{", Close: "}"}},
	IncreaseIndent: regexp.MustCompile(`\b(then|do|else|function\b.*\))\s*$`),
	DecreaseIndent: regexp.MustCompile(`^\s*(end|else|elseif|until)\b`),
	Tokenizer:      tokenizer,
}
st.Buffer.SetLanguage(lang)
```

`LexerRules` also covers interpolations, string prefixes, nested comments,
annotations, and case-insensitive keywords. The rules are plain data, so an app
can read them from files its users add, in a format of its own: `NewLexer`
returns an error for rules it can't follow. `LanguageFor` and `Languages` know
the built-in languages only, so match files with your own languages first. The
built-in languages are linked into an app only when it looks one up, or shows
patches or Markdown.

For a language rules can't describe, write the tokenizer with
`editor.TokenizerFunc`:

```go
lang := &editor.Language{
	Name:        "Notes",
	Extensions:  []string{".notes"},
	LineComment: "#",
	Tokenizer: editor.TokenizerFunc(func(line string, state uint64, tokens []editor.Token) ([]editor.Token, uint64) {
		kind := editor.TokenText
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			kind = editor.TokenComment
		}
		return append(tokens, editor.Token{End: len(line), Kind: kind}), 0
	}),
}
```

### Highlighters

To highlight with an incremental parser such as tree-sitter instead of a
line-by-line tokenizer, set an `editor.HighlighterFunc` as `Language.Tokenizer`:

```go
lang := &editor.Language{
	Name:      "Go",
	Tokenizer: editor.HighlighterFunc(func(snap editor.Snapshot, invalidate func()) editor.Highlighter {
		return newTreeSitterHighlighter(snap, invalidate)
	}),
}
```

A `Highlighter` implements `Edit(old, new Snapshot, changes []Change)`,
`Highlight(last int, budget time.Duration) bool`, and
`Tokens(i int, text string, dst []Token) ([]Token, bool)`. Parsers can work in
the background on immutable snapshots and call `invalidate()` when ready. A
highlighter may also implement `SyntaxSelector`, `Folder`, `BracketMatcher`,
and `Indenter`.

### Semantic highlighting

What a language server or a parser knows beyond the tokenizer goes in
`State.SemanticTokens`: byte ranges of the text, each with a `TokenKind`
whose color in the theme shows over the tokenizer's. Where they overlap,
the one starting later shows.

```go
st.SemanticTokens = []editor.SemanticToken{
	{Start: 4, End: 9, Kind: editor.TokenFunction},
}
```

Set another slice to change them, as when the server answers for a new
`st.Version()`; a slice changed in place is not read again.

## Completions, hovers, and diagnostics

Answer editor requests immediately or asynchronously via `c.Post`:

```go
c := ui.Current()
st.OnCompletion = func(r editor.CompletionRequest) {
	go func() {
		items := lsp.Complete(r.Offset)
		c.Post(func() { st.ShowCompletions(r.Offset-len(r.Prefix), items) })
	}()
}
st.OnHover = func(r editor.HoverRequest) {
	if doc, start, end, ok := lsp.Hover(r.Offset); ok {
		st.ShowHover(start, end, doc, nil)
	}
}
st.SetDiagnostics(buf.Version(), lsp.Diagnostics())
```

- `OnCompletion` / `ShowCompletions` — filters and ranks completions as typing
  continues; Enter or Tab inserts the selection.
- `OnHover` / `ShowHover(start, end, text, build)` — triggers after
  `HoverDelay` (600 ms default) or Cmd+K Cmd+I (`NoPointerHover` disables
  pointer hover).
- `SetDiagnostics(version, ds)` — draws wavy underlines, adds messages to
  hovers, and marks the vertical scroll bar; diagnostics track edits made
  since `version`.
- `SetInlays` shows inline hints; `SetSuggestion` shows ghost text accepted
  with Tab.
- `OnDefinition` runs on Cmd+click (or Alt+click when `MultiCursorModifier` is
  `ui.Cmd`) and F12; `NoDefinitionClick` and `NoDefinitionLink` customize link
  behavior.
- `ShowPopup(offset, func(panel ui.Element))` opens a focusable panel below
  `offset` (handle keys on `panel.OnKey`); Escape, an outside press, an edit,
  or `ClosePopup` closes it and returns focus to the editor.
- `Rect(offset)`, `TextX()`, and `OffsetAt(p)` convert between byte offsets
  and coordinates in the editor's content box.
- For overlays, measure x in DIPs from the left edge of the editor's content
  box, inside its border and padding.
  `GutterWidth()` gives the gutter's right edge, fixed during horizontal
  scrolling. `ColumnX(col)` gives the scrolled x of a zero-based guide column
  before pixel rounding.

## Replacing ranges

`SetReplacements` displays byte ranges as custom text, a custom element
(`Content func(e ui.Element, r editor.Replacement)`), or nothing while keeping
the underlying buffer unchanged. Re-apply replacements in an `ui.Effect`
tracking `st.Version()` and `st.Selections()` (as in a Markdown live preview):

```go
ui.Effect(func() {
	st.Version()
	st.Selections()
	ui.Untrack(func() struct{} {
		var rs []editor.Replacement
		for _, m := range marks(buf) {
			if !onCaretLine(m) {
				rs = append(rs, editor.Replacement{Start: m.Start, End: m.End})
			}
		}
		rs = append(rs, editor.Replacement{
			Start: box.Start, End: box.End, Label: "Not done", Interactive: true,
			Content: func(e ui.Element, r editor.Replacement) {
				e.Children(func() {
					ui.Box().Role(ui.RoleCheckBox).Label("Not done").
						Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).
						OnClick(func() {
							buf.Edit(editor.Edit{Start: r.End - 2, End: r.End - 1, Text: "x"})
						}).Children(func() { ui.Text("☐") })
				})
			},
		})
		st.SetReplacements(rs)
		return struct{}{}
	})
})
```

Carets step over a visible replacement as a single character and skip hidden
ranges; `Width` sets the element's width (a square of row height when 0), and
`Interactive` lets clicks reach the element instead of the text.

## Blocks between lines

`SetBlocks` inserts elements above or below lines (such as images or rendered
tables) without altering the buffer:

```go
blocks := []editor.Block{{
	Line: img.Line, Height: 200, Label: img.Alt,
	Content: func(e ui.Element, b editor.Block) {
		e.Children(func() {
			ui.Image(img.Source).Style(s.Width(320))
		})
	},
}}
st.SetBlocks(blocks)
```

Only blocks in view are built; `Height` estimates off-screen height until
measured. Setting blocks again rebuilds their elements with `Content`,
unless a block has a `Key`: a block set again with the same `Key`, even on
another line, keeps its element and what it holds, such as an input's
focus and caret, and `Content` doesn't run again:

```go
st.SetBlocks([]editor.Block{{
	Line: cell.Line, Key: cell.ID, Interactive: true,
	Content: func(e ui.Element, b editor.Block) {
		e.Children(func() { ui.TextInput(cell.Draft) })
	},
}})
```
 Pairing a `Block` with an empty `Replacement` spanning full lines
shows the block in place of those lines (as in
[`examples/code-editor/preview.go`](../../examples/code-editor/preview.go)).

## Line styles

`SetLineStyles` draws individual lines in other fonts or line heights (such as
Markdown headings):

```go
var styles []editor.LineStyle
for _, h := range headings(buf) {
	styles = append(styles, editor.LineStyle{
		Line: h.Line,
		Font: editor.Font{Size: 28 - 3*float32(h.Level), Weight: 700},
	})
}
st.SetLineStyles(styles)
```

Zero fields of `Font` and `LineHeight` inherit from the editor.

## Code snippets

A completion's `Insert` is always plain text. For templates with tab stops,
parse once with `editor.ParseSnippet` and pass it on `Completion.Snippet` or
`st.InsertSnippet`:

```go
snippet, err := editor.ParseSnippet("for ${1:index}, ${2:value} := range ${3:items} {\n\t$0\n}")
if err != nil {
	return err
}
st.ShowCompletions(start, []editor.Completion{{
	Label: "forrange", Kind: editor.CompletionSnippet, Snippet: snippet,
}})
// Or insert directly at the current selections:
st.InsertSnippet(snippet)
```

Supports `$1`, `${1}`, `${1:default}`, mirrored stops, escaped `$`, `{`, `}`,
`\`, and final stop `$0`. Tab visits stops in numeric order (with `0` last),
Shift+Tab goes back, and Escape exits snippet mode.

## Styling

### Themes

`State.Theme` overrides colors over `editor.DefaultTheme(c.Theme())`, which
follows the window's light or dark theme:

```go
th := editor.DefaultTheme(ui.Current().Theme())
th.Tokens[editor.TokenKeyword] = editor.TokenStyle{Color: s.RGB(0xc6, 0x78, 0xdd), Bold: true}
st.Theme = th
```

Besides `Color`, `Bold` and `Italic`, a `TokenStyle` can draw a token
`Underline`d or with a `Strikethrough`, in another `Font` family (inline
code in prose), at a `SizeScale` of the line's font size, and raised or
lowered by `BaselineShift` (superscripts and subscripts):

```go
th.Tokens[editor.TokenCode].Font = "monospace"
th.Tokens[editor.TokenDeleted].Strikethrough = true
```

Decorations are painted over the shaped text, so changing only them (or
`Color`) lays nothing out again. Rows keep the line's height: use
`SetLineStyles` for larger lines, as headings.

### Bars and popups

`RenderFindBar`, `RenderGoToLine`, `RenderCompletions`, and `RenderHover`
customize the editor's built-in parts in place of `editor.DefaultFindBar`,
`editor.DefaultGoToLine`, `editor.DefaultCompletions`, and
`editor.DefaultHover`:

```go
st.RenderFindBar = func(bar ui.Element, f *editor.FindBar) {
	bar.Style(
		s.Direction(s.Horizontal), s.Gap(8), s.Padding(6),
		s.Background(s.Palette.Surface), s.Radius(12),
		s.Shadow(s.BoxShadow{Y: 4, Blur: 12, Color: s.RGBA(0, 0, 0, 0.2)}),
	).Children(func() {
		f.QueryInput(ui.TextInput(f.Query()).Placeholder("Search")).Style(s.Width(180))
		ui.Button(".*").Checked(f.Regexp()).OnClick(func() {
			f.Regexp().Set(!f.Regexp().Peek())
		})
		ui.Text(f.Status()).Style(s.TextColor(s.Palette.TextMuted))
		ui.Button("Next").OnClick(f.Next)
	})
}

st.RenderHover = func(panel ui.Element, h *editor.HoverCard) {
	editor.DefaultHover(panel, h)
	panel.Style(s.Background(hoverColor))
}
```

- `FindBar`: `Query()`, `Replacement()`, `CaseSensitive()`, `WholeWord()`,
  `Regexp()`, `InSelection()`, `Replacing()`, `Status()`, `Invalid()`, and
  `Size()` are `*ui.Signal`s; `QueryInput` and `ReplacementInput` attach
  bar keys to `*ui.TextInputElement`; `Matches`, `Next`, `Previous`,
  `SelectAll`, `Replace`, `ReplaceAll`, and `Close` act on matches.
- `GoToLineBar`: `Text()`, `Status()`, and `Range()` are `*ui.Signal[string]`;
  `Input` wires the input; `Cursor`, `LineCount`, `Target`, `Go`, and `Close`.
- `CompletionMenu`: `Items()`, `Selected()` (`*ui.Signal[int]`), `Prefix()`,
  `Item(i)` (returns a clickable row element), `Choose(i)`, `Close()`,
  `Font()`, `LineHeight()`, `Theme()`.
- `HoverCard`: `Diagnostics()`, `Text()`, `Content()`, `Range()`, `Font()`,
  `Theme()`.

The completions and the hover are built again as the theme changes, so colors
read from `Theme()` stay the editor's.

## Accessibility

Assistive technology sees a multi-line text field (`RoleTextField`) named by
`Label` with the buffer's text, selection, and line bounds, replacements named
by their `Label`, completions as a `RoleList`, and the find bar as a group
labeled Find. Input methods compose inline at the caret.
