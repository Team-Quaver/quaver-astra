# Markdown

<!-- preview markdown 440 -->

Package `ui/markdown` shows Markdown in native UI: CommonMark, GitHub's
tables, task lists, strikethrough, autolinks, alerts, footnotes, and math. It
is built for the replies of language models streaming in token by token: each
block is keyed by where it starts in the source, so appending text updates
only the last block, half-written syntax shows as what it will become, and
new text reveals smoothly, fading in.

```go
import "github.com/egoist/mygo/ui/markdown"

// Kept in the app's state, shared by views of a kind.
var opts markdown.Options

// In the view:
markdown.View(readme, &opts)
```

`View` shows a finished document. `src` is a `string`, or a signal, memo, or
function returning one, which the view follows, parsing and updating only the
blocks that changed. `opts` may be `nil`.

## Streaming replies

`Stream` shows Markdown that is still being written until `done` becomes true.
Both `src` and `done` can be values, signals, memos, or functions:

```go
type Message struct {
	ID   int
	Text *ui.Signal[string]
	Done *ui.Signal[bool]
}

markdown.Stream(msg.Text, msg.Done, &opts)
```

Appending text parses only the outermost block still open before it, or only
the new lines when no block is open: a token costs the same at the end of a
long reply as at its start, and earlier blocks are neither recreated, shaped,
nor painted again.

While `done` is false, the end of the reply shows what its half-written syntax
will most likely become, without changing the text: `**bol` is bold, an
unclosed code span is code, `$$x_i` (and `$x_i` with `parser.ExtDollarMath`)
is math whose `_` and `*` stay TeX rather than emphasis,
`[the docs](https://ex` is a pending link (not clickable yet), and an open
code fence shows as code. Lines that could still turn into something else
(such as `-` or `==` under a paragraph, or a table header before its delimiter
row) wait for what follows. Once `done` is true, the view shows the document
exactly as `View` does, while finishing any text still revealing.

### Pace and fade

Tokens arrive in bursts. `Stream` reveals text at an even pace instead, a word
at a time, catching up within 250 ms, with each unit fading in over 300 ms.
`Options.Reveal` configures this:

```go
opts.Reveal = &markdown.Reveal{
	Unit:    markdown.ByLine,         // a line at a time, once complete
	CatchUp: 400 * time.Millisecond,  // text waits at most this long
	Fade:    500 * time.Millisecond,  // and fades in over this
}
```

`ByWord` (the default), `ByCharacter`, `BySentence`, `ByLine`, and
`ByParagraph` show one unit at a time, the last three only once complete: a
sentence ends at `.`, `!`, `?`, or `…` followed by a space or newline, an
ideographic full stop (`。`, `！`, `？`), or the end of a line. `AtOnce` shows
text immediately without pacing. A negative `Fade` turns fading off, as does
the desktop's Reduce Motion.

### Once a reply has shown

The last bytes of a reply arrive before its last words finish revealing and
fading in. `ViewElement.Revealed()` returns a `ui.Reader[bool]` that is true
once all received text is shown and done fading, so a chat can show a reply's
timestamp or actions after the fade finishes:

```go
md := markdown.Stream(msg.Text, msg.Done, &opts)
ui.Show(func() bool { return msg.Done.Get() && md.Revealed().Get() }, func() {
	ui.Text(msg.Time).Style(s.TextColor(s.Palette.TextMuted))
})
```

Text shown at once (`AtOnce`, `View`, or an edit) is revealed immediately;
without a fade, once its last unit shows. More text makes it false again. For
a `Stream`, also check `msg.Done.Get()` so actions wait until the stream ends.

## A chat

Show each message as a row of a [list](list.md) and scroll to the end as
tokens arrive when the user is already at the bottom. See
[`examples/markdown-chat`](../../examples/markdown-chat) for a complete
streaming chat example.

### Line breaks

CommonMark reads a single newline within a paragraph as a space, so the
lines of a message written as a list of short lines run together.
`Options.PreserveLineBreaks` shows them as the line breaks they are, as
the chat apps show them: a paragraph's lines keep their own lines, in
the lists and quotes of the document alike, and the text copied keeps
them. The Markdown copied keeps them as hard breaks, so that what is
pasted elsewhere shows them too. The source of the document is
untouched.

## Selecting and copying

A view's text is one selection across its blocks, as in a browser. Copy
puts the selected text on the clipboard, with blank lines between
paragraphs, a list's items on lines of their own and a table's cells
separated by tabs; as HTML, so that it pastes with its formatting into a
[rich text editor](rich-text-editor.md), mail or a word processor; and as
Markdown (`transfer.Markdown`). The context menu's Copy as Markdown, and
Shift+Cmd+C (Shift+Ctrl+C on Linux and Windows), copy the source of the
selection, completing the emphasis, code and links it cuts through, or the
whole document when nothing is selected. Text keeps its selection as a
reply streams in.

Use `Options.Menu` to add actions after Copy as Markdown. The callback
receives the selected Markdown when the menu opens, or an empty string
when nothing is selected. For example, a chat can offer to quote the
selection in a reply without changing the clipboard. A view with
`ShareSelection` leaves the menu to its container and skips the callback.

```go
opts.Menu = func(m *ui.Menu, selection string) {
	if selection != "" {
		m.Separator()
		m.Item("Quote").OnClick(func() { quote(selection) })
	}
}
```

`ShareSelection` leaves the selection to a `Selectable` container around
the view, as one across a chat's messages. A view sharing the selection
within another, as one a `Code` hook makes of a block of Markdown, shares
that view's, whose Copy as Markdown copies its text as the Markdown of its
own source.

A container that is no view copies the views sharing its selection as
they copy their own (text with blocks apart, HTML and Markdown) when its
`CopyData` is `markdown.CopyData`, and the app's own rows between them as
their text, a block each. `markdown.CopyMarkdown` gives the Markdown of
its selection, for its own Copy as Markdown:

```go
var msg ui.Element
msg = ui.Column().Selectable().CopyData(markdown.CopyData).
	ContextMenu(func(m *ui.Menu) {
		m.EditItems()
		m.Item("Copy as Markdown").OnClick(func() {
			ui.Current().Clipboard().SetText(markdown.CopyMarkdown(msg.SelectedTexts()))
		})
	}).
	Children(func() {
		markdown.Stream(reply, done, &markdown.Options{ShareSelection: true})
		toolCalls()
	})
```

### Finding in a view

`HighlightText` marks what a [`ui.TextHighlight`](find-bar.md#finding-in-texts)
finds in what the view shows, not in its source: in paragraphs, headings,
lists, quotes, tables and code blocks alike, under the glyphs, leaving the
source and what Copy and Copy as Markdown copy as they are. It follows a
reply as it streams in. With `ui.FindBar`, it is a find in the document:

```go
found := &ui.TextHighlight{
	Terms:   func() []string { return []string{query.Get()} },
	Current: func() int { return match.Get() },
}
ui.FindBar(finding, query, found.Count, match)
markdown.View(doc, nil).HighlightText(found)
```

## Links, mentions, and images

By default, `#anchor` links scroll within the view, and `http`, `https`,
and `mailto` addresses open in the system browser. Other links, including
relative paths and `javascript:` URLs, do nothing. In `OnLink`, return
`true` to handle or ignore a link and `false` to keep the default action.
This handler opens one guide in the app and leaves other links to the view.

```go
opts.OnLink = func(url string) bool {
	if url != "guide.md" {
		return false
	}
	showGuide()
	return true
}
```

- `LinkColor` colors a link's text by its destination (including mentions,
  references, and code links) in place of `Theme.Link` when it returns true:

  ```go
  opts.LinkColor = func(dest string) (markdown.Color, bool) {
  	return s.Hex("#6b7280"), isCitation(dest)
  }
  ```

- `Resolve` turns mentions (`@octocat`) and references (`#123`) into links by
  returning `(dest, true)`.
- `CodeLink` turns inline code spans (such as `` `src/app.go:12` ``) into
  links by returning `(dest, true)`.
- `markdown.Slug(text)` returns GitHub's heading anchor slug for a heading's
  text.

The view follows what `LinkColor`, `Resolve`, and `CodeLink` answer: when a
signal they read changes, as the set of pages a reader has visited, the
paragraphs whose links they color or make otherwise are made anew.

A link shows a tooltip while the pointer rests on it, or as the keyboard's
focus comes to it: its title, or its address where its text is not the
address itself (an autolink shows none). `Preview` replaces the tip of every
link, mentions and references included, with one of the app's, given the
link's destination: a function filling the tip, as `ui.TooltipBase`'s does,
or nil for the plain tip. It runs as the tip shows, so it shows what the app
has at hand, such as a page's title it fetched before, and fetches the rest
in the background. The tip's text also describes the link to assistive
technology.

`LinkMenu` gives each link a [context menu](context-menu.md) of its own,
given its destination, such as Copy Path and Reveal in Finder for a file
a chat's reply links. It replaces the menu of the `Selectable` container
around the view, and `EditItems` puts the text's Copy and Select All back
in it. Links to `#a-heading`, footnote references, and a link whose
destination is still streaming in keep the menu around them:

```go
opts.LinkMenu = func(m *ui.Menu, url string) {
	m.Item("Copy Path").OnClick(func() { copyPath(url) })
	m.Item("Reveal in Finder").OnClick(func() { reveal(url) })
	m.Separator()
	m.EditItems()
}
```

### Anchors

When `OnLink` is nil or returns `false`, a link to `#a-heading` scrolls
only the view where you clicked, even if several views share the same
`*markdown.Options`. Footnote references always go to their footnote
without calling `OnLink`, and focus a return link beside it, which
scrolls back to the exact reference that opened it and gives it the
keyboard focus again, even when a footnote is referenced more than once.
`Anchor`
opens a document at a heading or HTML anchor, as a docs reader opens
`guide.md#install`:
a function, such as a signal's `Get`, returning its slug or `<a id="…">` /
`<a name="…">` anchor with or without
the `#`. As on GitHub, a heading whose slug an earlier one has takes
`-1`, `-2` and on: the second `## Install` is `#install-1`. Explicit HTML
anchors (`<a id="goals"></a>` or `<a name="goals"></a>`) in headings,
paragraphs, tables, or standalone anchor lines resolve when no heading
matches that slug. The view
scrolls the target to the top of the scroll containers
around it as the document first shows, as another document replaces it,
and as `Anchor` changes; a target still streaming in is scrolled to as it
shows. `ViewElement.ScrollToAnchor` scrolls to one at any time, and
reports whether the document has it:

```go
anchor := ui.NewSignal("#install")
opts.Anchor = anchor.Get

md := markdown.View(guide, &opts)
// Later, from a table of contents:
md.ScrollToAnchor("configuration")
```

`AnchorBlock` finds the block an anchor names, for `Anchor`,
`ScrollToAnchor`, and the links the view follows itself. Given the view's
document (see [the parser](#the-parser)) and the anchor without its `#`,
it returns the block's index, or -1 for the heading of that slug. A notes
app goes to the paragraph ending in `^block-id`, as Obsidian's
`[[note#^block-id]]` does:

```go
opts.AnchorBlock = func(d *parser.Document, name string) int {
	if !strings.HasPrefix(name, "^") {
		return -1 // a heading's slug
	}
	for i := 1; i < d.Len(); i++ {
		if d.Block(i).Kind == parser.Paragraph && strings.HasSuffix(strings.TrimSpace(d.Lines(i)), " "+name) {
			return i
		}
	}
	return -1
}
```

A table's row or cell scrolls the table into view. The document is the
view's: read it, never change it.

### Table of contents

`md.Headings()` returns the displayed document's top-level Markdown
headings in order, with each heading's `Text`, `Level`, and `Anchor`.
The anchors use the view's built-in numbering for duplicate names,
including names taken by headings within a quote or list. Pass an anchor
to `md.ScrollToAnchor` to navigate from a sidebar.

```go
ui.For(md.Headings, func(h markdown.Heading) string { return h.Anchor }, func(h markdown.Heading) {
	ui.Button(h.Text).Style(s.Margin(0, 0, 0, float32(h.Level-1)*12)).
		OnClick(func() { md.ScrollToAnchor(h.Anchor) })
})
```

The list follows edits to the source and headings as a stream reveals
them. The view reads its existing parsed document and updates the list
only when the headings change.

### Link icons

`LinkIcon` puts an icon at the start of a link's text, from its
destination and the size of the text around it: an `InlineObject`, a box
`Width` wide, `Height` above the baseline and `Depth` below it, which
`Draw` paints. The icon clicks as the link, stays on the line of the
link's first word, and copies as nothing. When it returns false the link
has none, and a link still streaming in has none yet:

```go
opts.LinkIcon = func(dest string, size float32) (markdown.InlineObject, bool) {
	if !strings.HasPrefix(dest, "http") {
		return markdown.InlineObject{}, false
	}
	return markdown.InlineObject{
		Width: size * 1.2, Height: size * 0.86, Depth: size * 0.14,
		Draw: func(p *ui.Painter, r ui.Rect) {
			p.Icon(globe, ui.Rect{X: r.X, Y: r.Y, W: size, H: size}, linkColor)
		},
	}, true
}
```

Images show their description until `LoadImage` loads them on a background
goroutine; without `LoadImage`, views load nothing from the network or disk.
`markdown.FileImages(dir)` loads PNG, JPEG, GIF, and SVG files relative to
`dir`. A paragraph containing only images displays them at their natural size,
up to the width of the view, keeping their shape as they shrink:

```go
opts.LoadImage = markdown.FileImages(filepath.Dir(docPath))
```

An app that fetches and decodes images itself, with its own authorization,
size limits or cache, gives them with `SetImage`. Views sharing the options
show one at once, with or without `LoadImage`; views already showing or
waiting for that image show it next, and a load still running doesn't
replace it. A nil image forgets it, so views made after load it again:

```go
opts.SetImage("https://example.com/chart.png", ui.NewBitmap(decoded))
```

## Task lists

Task list items (`- [ ]` and `- [x]`) show check boxes. Without `OnTask`, they
are display-only. With `OnTask`, clicking a box (or pressing Space or Enter
while it has focus) calls `OnTask(line, checked)` with the 1-based line number
in the source and the requested state. The box reflects the source, so update
the Markdown signal in `OnTask`:

```go
opts.OnTask = func(line int, checked bool) {
	lines := strings.SplitAfter(note.Peek(), "\n")
	mark := "[ ]"
	if checked {
		mark = "[x]"
	}
	l := lines[line-1]
	i := strings.Index(l, "[")
	lines[line-1] = l[:i] + mark + l[i+3:]
	note.Set(strings.Join(lines, ""))
}
```

## Code

Fenced code is highlighted with the tokenizers of package `ui/syntax`, one
line at a time from the previous line's state, laid out in 32-line chunks so
streaming code updates only its last chunk. Each block shows its language and
a Copy button (disabled while the fence is still open), and scrolls sideways
unless `Options.WrapCode` is true. Tabs in code stop every 4 columns.

`CodeBlock` replaces `markdown.DefaultCodeBlock` for every code block, and
`Code` replaces blocks of specific languages (such as `"mermaid"`). Both run
once when the block appears; read `b.Code()` and `b.Open()` inside bindings or
`ui.Dynamic` to follow a streaming block:

```go
opts.Code = map[string]func(*markdown.CodeBlockView){
	"mermaid": func(b *markdown.CodeBlockView) {
		ui.Dynamic(func() {
			if b.Open() {
				markdown.DefaultCodeBlock(b) // still streaming
				return
			}
			ui.Image(renderDiagram(b.Code()))
		})
	},
}
opts.CodeBlock = func(b *markdown.CodeBlockView) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Text(b.Language).Style(s.FontWeight(s.Bold))
		b.Body()       // highlighted, selectable code
		b.CopyButton() // copy button
	})
}
```

Called in the hook itself, or in a branch of `ui.Show`, `b.Code()` and
`b.Open()` are read once, which development builds [report](views.md): a block
that appears while it streams would stay as it was then.

Code is indented with tabs of four columns, as in editors; a hook sets
`b.TabSize` before it makes the block for other stops, as for a
language written with two:

```go
opts.CodeBlock = func(b *markdown.CodeBlockView) {
	if b.Language == "js" {
		b.TabSize = 2
	}
	markdown.DefaultCodeBlock(b)
}
```

`SourceLine` is the line of the view's source a block starts on, from 1:
its opening fence, or indented code's first line. Line k of a fenced
block's code is line `SourceLine()+k` of the source, so a block shown as
a view of the Markdown in it passes that view's tasks to the outer
view's `OnTask` at their lines in the source:

```go
opts.Code = map[string]func(*markdown.CodeBlockView){
	"tasks": func(b *markdown.CodeBlockView) {
		start := b.SourceLine()
		markdown.View(b.Code, &markdown.Options{OnTask: func(line int, checked bool) {
			opts.OnTask(start+line, checked)
		}})
	},
}
```

## Math and HTML

Math between `$$…$$`, `\[…\]`, or `\(…\)` shows as its TeX in the code font
(`$…$` too with `parser.ExtDollarMath`, excluding currency). `Options.Math`
renders display math blocks instead, re-running in a `ui.Dynamic` as the TeX
changes.

Raw HTML blocks show as text by default so replies cannot hide content,
except blocks consisting solely of empty HTML anchors (`<a id="…"></a>`,
`<a name="…"/>`), which stay hidden unless `Options.HTML` renders them.
`Options.HTML` renders HTML blocks instead (such as `<details>` or `<think>`).
Within inline text, formatting tags (`<b>`, `<i>`, `<u>`, `<s>`, `<code>`,
`<kbd>`, `<mark>`, `<sub>`, `<sup>`, and `<br>`) apply automatically; an
`<img>` shows its `alt` as a Markdown image within text does, the
`<picture>` and `<source>` tags around it show as nothing, and HTML anchor
tags (`<a id="…">`, `<a name="…">`, without `href`) and their closing
`</a>` show as nothing while serving as anchor targets.

`InlineMath` makes math within text an `InlineObject` of the paragraph,
from its TeX and the size of the text around it, which wraps with the
words. Copied as text or Markdown, it is its source, such as `$x_i$`.
When it returns false, the math shows as TeX. It is asked whenever its
paragraph changes, as each frame of one streaming in, so keep what it
makes:

```go
opts.InlineMath = func(tex string, size float32) (markdown.InlineObject, bool) {
	f, err := formula(tex, size) // laid out once, kept by TeX and size
	if err != nil {
		return markdown.InlineObject{}, false
	}
	return markdown.InlineObject{Width: f.W, Height: f.Ascent, Depth: f.Descent, Draw: f.Draw}, true
}
```

## Custom blocks

`Block` is asked first for each block, given the view's document and the
block's index, and makes the block in its place when it returns true; a
block it leaves shows as without it. It is asked again as the block
changes, as one streaming in does, and what it made before goes:

```go
opts.Block = func(d *parser.Document, i int) bool {
	b := d.Block(i)
	if b.Kind != parser.Quote || !strings.HasPrefix(d.Lines(i), "Note:") {
		return false
	}
	callout(d.Lines(i))
	return true
}
```

## Front matter

The metadata at the start of a document, YAML between `---` lines or TOML
between `+++` lines, is read with the `parser.ExtFrontmatter` extension,
which `Default` leaves out: a reply that opens with a thematic break is
not front matter. `EnableFrontmatter` turns the extension on, keeping the
others (or `Default` when none are set), and shows the metadata as a
collapsible block of code, closed at first:

```go
opts.EnableFrontmatter()
```

With `parser.ExtFrontmatter` alone, the view reads the metadata and hides
it, and the app does not link the collapsible block. `Block` shows it as
the app likes instead, from the block's `Info` (`yaml` or `toml`) and
`Lines`, the metadata between the fences. Metadata selected alone copies
as its lines, as code does.

## Styling

A view inherits the window's theme and appearance (light and dark), and
follows them as they change, the text size too. `Theme` overrides only the
non-zero fields over `markdown.DefaultTheme(c.Theme())`:

```go
opts.Theme = &markdown.Theme{
	FontSize:     15,
	Link:         s.Hex("#7c3aed"),
	CodeFont:     "JetBrains Mono",
	BlockSpacing: 1,
	Headings: [6]markdown.HeadingStyle{
		{Size: 1.8, Weight: s.Bold, Rule: true},
		{Size: 1.4, Rule: true},
	},
}
```

A `Theme` configures fonts and line heights (`Font`, `FontSize`, `LineHeight`,
`CodeFont`, `CodeLineHeight`), colors (`Text`, `Muted`, `Link`, `Strong`,
`Code`, `CodeBackground`, `Rule`, `Mark`, `Checkbox`), weights
(`StrongWeight`, `LinkWeight`), code sizes (`CodeSize`, `InlineCodeSize`),
the room between a code span's background and the text beside it
(`InlineCodeMargin`, 0.125em by default, none beside a space or at a
line's ends nor beside Latin punctuation or the blank half of full-width
punctuation's cell, negative for none at all), the room inside it at
each end of the code (`InlineCodePadding`, none by default), spacing (`BlockSpacing`, `ItemSpacing`, `ListIndent`), headings (`Headings`),
block quotes and GitHub alerts (`QuoteBar`, `QuoteText`, `QuoteBarWidth`,
`Alerts`), code blocks (`CodeBlockBackground`, `CodeBlockBorder`,
`CodeBlockRadius`, `CodeBlockPadding`, `CodeColors` /
`markdown.DefaultCodeColors()`), and tables (`TableBorder`, `TableHeader`,
`TableStripe`, `TableCellPadding`, `TableMaxColumn`). Lengths in ems scale
with `FontSize`.

## Accessibility

Lists and items have `RoleList` and `RoleListItem`, tables have `RoleTable`,
`RoleRow`, `RoleColumnHeader`, and `RoleCell`, task boxes have `RoleCheckBox`
with checked state (focusable and interactive when `OnTask` is set), images
are named by their alt text (`RoleImage`), and code blocks are groups named by
their language with a Copy code button. Front matter is a group named
Front matter, whose header is a disclosure, expanded while open.

## The parser

The parser is a standalone package, `ui/markdown/parser`, with no `ui` or
third-party dependencies. `Parse` parses a string, `Append` appends text, and
`Edit` edits a range, re-parsing only what changed:

```go
d := parser.Parse(src)
d.Append(token)
for i := range d.Children(0) { // top-level blocks
	b := d.Block(i)
	if b.Kind == parser.CodeBlock {
		fmt.Println(b.Language(), d.Lines(i))
	}
}
html := d.HTML()
```

Blocks and inlines are flat slices in document order, each with byte bounds
(`Start`, `End`) and `Next`. `Inlines` parses a block's inlines lazily on
first read. `parser.New(ext)` selects extensions (including
`parser.ExtFrontmatter`, `parser.ExtDollarMath`, and `parser.ExtTagFilter`,
which escapes raw `<script>`, `<style>`, `<iframe>`, etc. in `HTML()`), and
`SetStreaming` enables streaming completion.

It passes all 652 examples of the CommonMark 0.31.2 specification and GitHub's
extensions in linear time, and relaxes `*` and `~~` emphasis rules next to CJK
characters and full-width punctuation so `**结论。**后文` renders bold.

<!-- repository-only:start -->

## Run the benchmarks and tests

```sh
CGO_ENABLED=0 GOMAXPROCS=1 go test ./ui/markdown/... -run '^$' -bench . -benchmem
go test ./ui/markdown/... -v
```

<!-- repository-only:end -->
