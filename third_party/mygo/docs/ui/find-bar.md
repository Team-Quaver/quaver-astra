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
