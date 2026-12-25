# Text

`ui.Text` shows text that wraps at the width it gets. It takes a string,
or a signal, memo or `func() string`, which it then follows. `ui.Textf`
formats arguments with `fmt.Sprintf` and automatically follows any signal
or memo arguments:

```go
ui.Text("Settings").Style(s.FontSize(20), s.FontWeight(s.Bold))
ui.Textf("%d files, %s", count, size).Style(s.TextColor(s.Palette.TextMuted))
```

To format values computed from signals without passing the signal
directly, pass a function to `ui.Text`:

```go
ui.Text(func() string {
	return fmt.Sprintf("%d unread", count.Get())
})
```

## Style

Text properties are style attributes, inherited by every text inside
an element (except `MaxLines` and `SingleLine`, which apply to the text
element itself);
the nearest element that sets one gives it, `false` and `0` too:

- `s.Font`: family name or comma-separated fallback list (e.g.
  `"monospace"`, `"Inter, Noto Sans JP"`). Empty inherits, falling back
  to the theme's `Font` and then the system interface font.
- `s.FontSize`: size in DIPs.
- `s.FontWeight`: `s.Thin` (100), `s.Light` (300), `s.Regular` (400),
  `s.Medium` (500), `s.Semibold` (600), `s.Bold` (700), `s.Black` (900).
- `s.Italic`: italic face.
- `s.TextColor`: a `style.Color` (`s.Palette.Text`, `s.Palette.TextMuted`,
  `s.LightDark`, `s.Hex`, etc.).
- `s.LineHeight`: line height as a multiple of `FontSize` (0 keeps the
  font's default).
- `s.LetterSpacing`: extra spacing between characters in DIPs.
- `s.TextAlign`: `s.Start`, `s.Center` or `s.End`.
- `s.Underline` and `s.Strikethrough`: text decorations, also usable in
  states such as `s.Hover(s.Underline(true))`.
- `s.MaxLines`: limits wrapping to that many lines, truncating with `…`.
  A row too narrow for it shrinks it no narrower than its widest word.
- `s.SingleLine`: keeps the text on one line, truncating it with `…`, and
  lets a row shrink it to nothing: a label that gives way to what is beside
  it.
- `s.NoWrap`: keeps text on a single line per paragraph, breaking only at
  newlines.
- `s.FixedLineHeight`: the height of a line in DIPs, whatever the font
  size, over `LineHeight`: rows of text that line up with a grid, or a
  display title set tight. As CSS's `line-height` in px, a line takes that
  height even under its font's ascent and descent, with the font's box
  centred on it, and a run that falls back to a taller font, as Urdu's
  Nastaliq beside a Latin font, doesn't make it taller: their ink reaches
  past the line. Inline elements still make room for themselves.
- `s.WavyUnderline` and `s.DottedUnderline`: an underline in a wave, as spell
  checkers mark a word, or in dots. `s.DecorationColor`,
  `s.DecorationThickness` and `s.UnderlineOffset` set the color, the
  thickness and the place below the baseline of its underlines and
  strikethroughs, as CSS's `text-decoration-color`,
  `text-decoration-thickness` and `text-underline-offset`.
- `s.TextBackground`: fills the lines of the text behind it, as a
  highlight.
- `ui.TextStroke(width, color)` strokes the glyphs'
  outlines under them, a halo that keeps a label readable over a chart
  or a photo, and `ui.TextShadow(x, y, blur, color)`
  casts a shadow of them. Apps that make none link none of their
  painting.
- `s.FontFeatures`: OpenType features by tag, or `tag=value`, comma
  separated: `"tnum"` gives digits of one width for numbers that change,
  `"liga=0"` turns ligatures off.
- `s.TabSize`: tab stops every that many spaces of the font from the
  start of each line, as CSS's `tab-size`. Without it, tabs stop where
  the system's text engine puts them, which differs between systems.
- `s.Balance` wraps lines of about the same length, as CSS's
  `text-wrap: balance`, a heading of two lines splitting near its middle;
  `s.Pretty` keeps the last line of each paragraph from holding a single
  word, as `text-wrap: pretty`; `s.Ellipsis` ends text `MaxLines` or
  `SingleLine` cuts in
  place of `…`. Like `MaxLines` and `SingleLine`, they apply to the
  element's own text.
- `s.BreakAll` breaks lines between any two graphemes, within words too,
  as CSS's `word-break: break-all` and the systems' character wrapping:
  a log line, a path or JSON fills each line rather than moving a long
  word to the next. A letter with its marks or an emoji stays whole, the
  spaces ending a line hang, and selecting or copying gives the text as
  it is. `NoWrap` wins over it. The text inside the element takes it, as
  a log view sets it once on its list.
- `s.TextBoxTrim` trims the top of the text's first line, the bottom of
  its last, or both (`s.TrimStart`, `s.TrimEnd`, `s.TrimBoth`) to the
  edges of its fonts that `s.TextBoxEdge` gives, as CSS's `text-box-trim`
  and `text-box-edge`, so that the element's padding is the room around
  the glyphs, whatever font the system gives the text:
  `s.TextBoxEdge(s.EdgeCap, s.EdgeAlphabetic)` from the top of its
  capitals to its baseline, a label centred on its capitals in a badge;
  `s.EdgeIdeographic` the ideographic em box that Han characters, kana and
  hangul are set in, of the font they fall back to, as Chinese in a Latin
  interface font; `s.EdgeText` (the default) the font's ascent and
  descent; `s.EdgeEx` the top of an x. The lines keep their height, moving
  up with the first, and the element is shorter by what it trims; ink may
  reach past it. `s.TextBoxTrim` applies to the element's own text, and
  text inputs don't trim theirs; `s.TextBoxEdge` is inherited. Apps that
  trim none link none of it.
- `s.SelectionColor`: the highlight of selected text in place of the
  theme's `Selection`, as text on a colored bubble needs one that shows
  on it; `s.CaretColor`: the color of a text input's caret.

```go
var heading = s.Of(
	s.FontSize(24),
	s.FontWeight(s.Bold),
	s.LineHeight(1.25),
	s.MaxLines(2),
)

ui.Text("Everything you need to ship a desktop app").Style(heading)
```

Text in Arabic, Hebrew and other right-to-left scripts shapes and orders
according to Unicode's bidirectional algorithm, using the direction of
each paragraph's first strongly directional character.

`Element.Truncated()` returns a reader of whether the element's text was
cut with an ellipsis in the window's last frame, by `MaxLines` or a line
too narrow for it; on an element without text of its own, as a button,
whether a text inside it is. It changes after the frame that cut the
text or let it fit, as a tooltip shows the whole name only when it is
cut:

```go
name := ui.Text(file.Name).Style(s.MaxLines(1))
cut := name.Truncated()
```

## Selection

`Selectable` lets the user select text within a `ui.Text`, `ui.Textf` or
`ui.RichText` element by dragging, double-clicking a word or
triple-clicking a paragraph, or with Shift and the arrows, and copy it
with Cmd+C (Ctrl+C on Linux and Windows) or the Edit menu's Copy; Cmd+A
selects all of it. Dragging near the edges of the scroll container it is
in, or past them, scrolls it, faster nearer, the selection following the
text coming in. Its context menu has Copy and Select All. On Linux the
selection is also offered as the PRIMARY selection, which a middle click
pastes in other apps and in MyGo's editable inputs (unless the desktop
turned middle-click paste off), as GTK's widgets do; the clipboard stays
as it was:

```go
ui.Text(apiKey).Style(s.Font("monospace")).Selectable()
```

The selection highlight uses the theme's `Selection` color and clears
when another element takes the focus.

On a container, `Selectable` gives its texts one selection, from one to
the next in the order they were built, as a page of a document or a chat
transcript: a drag crosses paragraphs, Shift with the arrows moves on
into the next text (Up and Down keep their column; Home, End, Ctrl+Home
and Ctrl+End, or Cmd+Up and Cmd+Down on macOS, go to the ends), and Copy
joins the selected parts with newlines:

```go
ui.Column().Selectable().Children(func() {
	ui.Text("First paragraph.")
	ui.RichText(func() {
		ui.Text("A ")
		ui.Text("styled").Style(s.FontWeight(s.Bold))
		ui.Text(" one.")
	})
	ui.Text("Posted 2 hours ago").Unselectable()
	ui.Button("Reply")
})
```

The texts of controls (buttons, text inputs, links) keep the control's
interaction, `Unselectable` keeps a text or a container out, and a
`Selectable` container inside has a selection of its own. A press on a
link of a `RichText` opens it; beside it, it selects. A press on a text
gives that text the focus, which assistive technology reads; the
container takes it back as that text goes. The selection shows while
the container or one of its texts has the focus and the window has the
keyboard, and it goes as a text it holds is removed, hidden, disabled or
changed (text added at its end, as a reply being written, keeps it).

`CopyData` replaces what Copy puts on the clipboard: its function gets
the parts, each a `ui.SelectedText` (the paragraph's `Element`, its
`Text`, and the `Start` and `End` runes selected), and returns
`transfer.Data`, as a document copies paragraphs with blank lines
between them, and as HTML too. `SelectedTexts` returns the parts, and
`Selecting` whether the pointer is still selecting; both track the
selection in a binding or an effect, as an app shows actions beside the
selection once the button goes up:

```go
var doc ui.Element
doc = ui.Column().Selectable().CopyData(copyParagraphs).Children(paragraphs)
ui.Show(func() bool { return len(doc.SelectedTexts()) > 0 && !doc.Selecting() }, func() {
	ui.Button("Quote").OnClick(quote)
})
```

A part's `Element.ID()` tells which text it is in, as the key of what the
app noted of its texts. A context menu given to the container before
`Selectable` stays its menu (`m.EditItems()` adds Copy and Select All to
it), and keys the selection does not take go to the function `OnKey`
gave it before, as a document's Copy as Markdown:

```go
doc.OnKey(copyMarkdownKey).ContextMenu(func(m *ui.Menu) {
	m.EditItems()
	m.Item("Copy as Markdown").OnClick(copyMarkdown)
}).Selectable()
```

## Rich text

`ui.RichText` makes one paragraph of the elements made inside it, as
HTML's inline elements make one. A `ui.Text`, `ui.Textf` or `ui.Link`
inside it is a run of its words: its `Style` goes over the paragraph's,
and it follows its own signals, as anywhere. The words of all the runs
wrap together as one paragraph, or several at newlines:

```go
ui.RichText(func() {
	ui.Text("Read ")
	ui.Link("the guide", "https://example.com/guide")
	ui.Text(", then run ")
	ui.Text("go test").Style(s.Font("monospace"), s.Background(s.Palette.Surface))
	ui.Textf(". %d drafts left.", drafts).Style(s.FontWeight(s.Bold))
})
```

The paragraph's own `Style` is the text's, which its runs inherit, as
for `ui.Text`. `ui.Show`, `ui.For` and `ui.Dynamic` inside it add and
take away runs in their place, and `Hidden` takes a run out of the words.
A `Text` alone has no elements inside it: `Children` on it panics.

What a run's `Style` sets wins over the paragraph's and its ancestors',
`false` and `0` too, as for any text: `s.Italic(false)` sets a book's
title or a term upright inside an italic quotation, and emphasis inside
emphasis, as CSS's `font-style: normal` inside `em`. `s.Underline(false)`
takes away the paragraph's underline, `s.WavyUnderline(false)` its wave
(the line drawn straight), and `s.LetterSpacing(0)` its spacing.

```go
ui.RichText(func() {
	ui.Text("“We read ")
	ui.Text("Middlemarch").Style(s.Italic(false))
	ui.Text(" every winter.”")
}).Style(s.Italic(true))
```

A run with `OnClick`, as a `ui.Link` or `ui.Text(…).OnClick(fn)`, is a
link. It defaults to `s.Palette.Accent` and underlines on hover unless
its `Style` says otherwise (`s.Hover` included). Tab and Shift+Tab
stop at each link in turn, with the focus ring around its words on each
line they take, and Enter or Space activates it; assistive technology
reads each link as a link inside the text, a `ui.Link`'s URL as its
value, and can focus or press it.

A run's own `Tooltip`, `ui.TooltipBase` and `ContextMenu` show by its
words. A run whose menu builds no items, and the words beside the runs
with menus, keep the menu around the text, as its `Selectable`
container's:

```go
ui.RichText(func() {
	ui.Text("Saved to ")
	ui.Link(path, "").OnClick(func() { reveal(path) }).
		Tooltip("Reveal in Finder").
		ContextMenu(func(m *ui.Menu) {
			m.Item("Copy Path").OnClick(func() { ui.Current().WriteClipboard(path) })
		})
})
```

A run's `Style` also takes what only a run of words has:

- `Padding` pads its `Background`, which then hugs its glyphs, as a key
  cap or a mention chip: the left and the right take room in the line,
  the larger of the two at the run's start, and the top and the bottom
  only paint, over the lines around. `Radius` rounds the background.
- `Margin`'s left and right keep room outside that, between the run and
  the words beside it on its line, as code within a sentence: none at
  the start or end of a line, as CJK typesetting drops the spacing
  between scripts there. `MarginStart` and `MarginEnd` follow the
  paragraph's direction.
- `BaselineShift` raises it above the baseline, or lowers it when
  negative, for superscripts and subscripts with a smaller `FontSize`.
  The line makes room for it, and its underline goes with it.
- `TextBackground` fills behind its words on each line they wrap to, a
  marker pen's highlight, as a `Text` alone fills its lines; it goes
  under the run's `Background`.
- `WavyUnderline`, `DottedUnderline`, `DecorationColor`, `TextShadow`,
  `TextStroke` and the other text properties of [Style](#style), on the
  run alone.

```go
keyCap := s.Of(s.Background(s.Palette.Surface), s.Radius(4), s.Padding(2, 6))

ui.RichText(func() {
	ui.Text("recieve").Style(s.WavyUnderline(true), s.DecorationColor(s.Palette.Danger))
	ui.Text(" · press ")
	ui.Text("⌘S").Style(keyCap)
	ui.Text(" · E = mc")
	ui.Text("2").Style(s.FontSize(9), s.BaselineShift(6))
	ui.Text(" · ")
	ui.Text("Sale").Style(ui.TextShadow(0, 2, 3, s.Palette.Accent))
})
```

A run moves, fades and blurs on its own, as an element does, without
moving the words around it: its `Pose` shows its words where it puts
them, about the box around them, and takes clicks there, turning them
in 3D as it turns an element (`RotateX`, `RotateY`, `Z`, `Perspective`,
or `ui.Transforms`; see [Transforms](transforms.md)), with
`s.BackfaceHidden` hiding them while their back is turned; its `Opacity`
fades them and `Invisible` hides them, keeping their place; and
`Element.Blur` blurs them, where they are or where the pose shows them,
the words beside them crisp. Each letter a run of its own, a title
comes in letter by letter:

```go
ui.RichText(func() {
	for i, r := range "Welcome" {
		// in(i) goes from 0 to 1 as letter i comes in.
		ui.Text(string(r)).
			Style(s.Dynamic(func() s.Attr {
				return s.Of(s.Translate(0, 12*(1-in(i))), s.Opacity(in(i)))
			})).
			Blur(func() float64 { return 8 * float64(1-in(i)) })
	}
}).Style(s.FontSize(40))
```

Or each letter flips up into place about its horizontal axis, seen in
perspective, and the letters of a word roll by on a drum, those turned
past its edge hidden:

```go
ui.RichText(func() {
	for i, r := range "Welcome" {
		ui.Text(string(r)).Style(s.Pose(func() s.Transform {
			return s.Transform{RotateX: -90 * (1 - in(i)), Perspective: 200}
		}))
	}
})
ui.RichText(func() {
	// roll turns the drum, in degrees.
	for i, r := range "Rolling" {
		ui.Text(string(r)).Style(s.BackfaceHidden(true), s.Pose(func() s.Transform {
			return s.Transform{RotateY: roll.Get() + float32(i)*30, Perspective: 120}
		}))
	}
})
```

`ui.Spans` gives runs as data, `[]ui.Span`, or a function, signal, memo
or `Async` of them, which it follows: the tokens of a highlighter, the
words of a search result with the matches marked. Each `ui.Span` has its
`Text` and a `Style` of its own. Inside a `RichText`, the runs continue
its paragraph, each span's `Style` over the `Spans` element's; alone,
they make a paragraph of their own:

```go
ui.RichText(func() {
	ui.Text("Run ")
	ui.Spans(func() []ui.Span { return highlight(code.Get()) }).Style(s.Font("monospace"))
})

ui.Spans([]ui.Span{
	{Text: "3 matches in "},
	{Text: "main.go", Style: s.FontWeight(s.Bold)},
})
```

Spans side by side with the same nonzero `Box` are one inline box, as
the runs of one HTML element are: its `Padding` and rounded corners go
only at the two ends of the group, not between the spans nor where a
line breaks inside it (CSS's `box-decoration-break: slice`), so that a
word made bold in a code span keeps one background:

```go
code := s.Of(s.Font("monospace"), s.Background(s.Palette.Surface), s.Radius(4), s.PaddingX(4))
ui.Spans([]ui.Span{
	{Text: "go test ", Style: code, Box: 1},
	{Text: "-run", Style: s.Of(code, s.FontWeight(s.Bold)), Box: 1},
})
```

A `ui.Span` is not comparable with `==`.

A `RichText` inside a `RichText` continues its paragraph too, as HTML's
`span` does: the runs inside it are the paragraph's, its `Style` under
theirs, so that one style reaches a few runs at once:

```go
ui.RichText(func() {
	ui.Text("Signed in as ")
	ui.RichText(func() {
		ui.Text(name)
		ui.Text(" (admin)").Style(s.FontWeight(s.Bold))
	}).Style(s.TextColor(s.Palette.Accent))
})
```

## Elements in a sentence

Any other element made inside a `RichText`, as a button, a badge, an
avatar or an image, stands among the words as one box, as CSS's
`inline-block`, and wraps with them:

```go
badge := s.Of(s.Background(s.Palette.Surface), s.Padding(2, 6), s.Radius(8), s.FontSize(12))

ui.RichText(func() {
	ui.Text("Press ")
	ui.Button("Save").OnClick(save)
	ui.Text(" to save. Assigned to ")
	ui.Box().Style(badge).Children(func() { ui.Text(assignee.Name) })
	ui.Text(".")
})
```

Each element is as wide as it measures within the text's width, and
stands on the line's baseline by its own first baseline (its text's, for
a button or a badge), or by its bottom when it has none; its margins go
around it, and it inherits the text's text properties as any element
inside another does. Its `BaselineShift` moves it off the baseline, as
CSS's `vertical-align` does: a formula reaching 4 DIPs below the
baseline,

```go
ui.Box().Style(s.Width(w), s.Height(h+4), s.BaselineShift(-4)).
	Draw(func(p *ui.Painter, r ui.Rect) { formula.Draw(p, r) })
```

The elements take clicks, the focus, hovering and tooltips as anywhere.
One the text's lines cut, as `MaxLines` does, is hidden until it fits,
and `Truncated` tells the cut. Assistive technology reads the text with
each element's name in its place, and finds the controls among them
inside the text's node. Selecting and copying the text copies the words
each element shows in its place.

Words that wrap inside a link or a style of their own are runs, not
elements: a `Box` around a `Text` makes one box that does not break.

## Fonts and shaping

Text is laid out and drawn by the system's text engine (Core Text on
macOS, DirectWrite on Windows, Pango on Linux) in the system interface
font, falling back to system fonts for other scripts and emoji.
`s.Font("monospace")` selects the system's monospaced font, and
`ui.RegisterFont` registers embedded TrueType or OpenType fonts:

```go
//go:embed Inter.ttf
var inter []byte

func init() {
	if err := ui.RegisterFont(inter, "Inter"); err != nil {
		log.Fatal(err)
	}
}
```

Pass `""` as the family to keep the font's own family name, or a custom
name to group specific faces under `s.Font("Inter")` or
`Theme.Font`.

`ui.FontFamilies()` lists the font families text can use, as a font
setting offers them: the app's registered ones first, then the
system's, each sorted without regard to case, with whether it is
`Monospaced` and whether it was `Registered`. The first call asks the
system, which takes a while with many fonts installed; later calls reuse
the list until `RegisterFont`. In browsers the list holds the registered
families alone.

For custom drawing inside `Element.Draw`:

- `ui.ShapeText(text, style, width)` (or `c.ShapeText` / `p.ShapeText`)
  shapes a wrapped paragraph for `Painter.Text`, `Painter.TextColored`
  and `Painter.Decorate`.
- `ui.Shape(text, ui.Font{...})` shapes a single line into `[]ui.Glyph`
  for `Painter.Glyphs` (with `ui.Font` supporting `Family`, `Size`,
  `Weight`, `Italic`, `Features` for OpenType tags such as `"liga=0"`,
  `Lang`, `Thicken`, `Antialiased`, and `Metrics()`).
