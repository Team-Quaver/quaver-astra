# Find bar

<!-- preview find-bar 200 -->

`ui.FindBar` shows a bar for finding text while a `*Signal[bool]` is true,
as Safari's and Xcode's: a field of the query, which takes the focus as the
bar opens with the last query selected, how many matches there are,
previous and next buttons choosing the current match, and Done.

```go
finding, query, match := ui.NewSignal(false), ui.NewSignal(""), ui.NewSignal(0)
found := ui.NewMemoFunc(func() []int { return find(doc.Get(), query.Get()) }, nil)

ui.Shortcut(ui.Cmd, ui.KeyF, func() { finding.Set(true) })
ui.FindBar(finding, query, func() int { return len(found.Get()) }, match)
```

The app finds: the function counts the matches of the query, and the bar
follows it, keeping the current match, from 0, below the count; the app
shows the current match, following its signal.

## Finding in texts

`ui.TextHighlight` finds and marks for you in the texts an element shows,
as a browser's find in page does: texts, rich texts, a
[Markdown view](markdown.md#finding-in-a-view), a `Selectable` document.
It marks every match of its terms, case-insensitively, the current one in
another color, scrolls the current match into view as it changes, and
counts the matches for the bar:

```go
finding, query, match := ui.NewSignal(false), ui.NewSignal(""), ui.NewSignal(0)
found := &ui.TextHighlight{
	Terms:   func() []string { return []string{query.Get()} },
	Current: func() int { return match.Get() },
}
ui.FindBar(finding, query, found.Count, match)
ui.Column().Children(func() {
	for _, p := range paragraphs {
		ui.Text(p)
	}
}).HighlightText(found)
```

The marks are painted under the glyphs, over the texts as they are laid
out: the texts, their runs and what Copy copies stay as they are, and the
marks follow the texts as they change. Hidden and `Unselectable` texts,
the labels of controls and the texts of text inputs are left out (text
inputs style ranges with `TextRanges`). Several terms mark a search's
keywords at once; without `Current`, no match is the current one. `Color`
and `CurrentColor` set the marks' colors, a light yellow and an orange by
default.

## Keyboard

Enter in the field goes to the next match, Shift+Enter to the previous, as
do Cmd+G and Shift+Cmd+G on macOS, F3 and Shift+F3 elsewhere, round the
ends; Escape and Done close the bar.

While closed, it shows nothing. The [code editor](code-editor.md) has a
find bar of its own, which also replaces.

## Accessibility

Assistive technology sees a toolbar named "Find", holding a text field,
and hears the count of matches as it changes, a status. Its names, its
count ("3 of 12", "No matches") and Done are in the window's language
([MyGo's own strings](../i18n.md#mygos-own-strings)).
