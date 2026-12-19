# Editable text

<!-- preview editable-text 120 -->

`ui.EditableText` shows a `*ui.Signal[string]` as a text that the user
edits in place, as a file's name in Finder: a double click on it, or Enter
while it has the focus, shows a text input of the same size in its place,
with the text before its extension selected. Enter keeps what was typed, as
moving the focus away does, and Escape goes back; the signal changes only
as editing ends.

```go
title := ui.NewSignal("Quarterly report.pdf")

ui.EditableText(title)
ui.Watch(title.Get, func(name, prev string) {
	if prev != "" {
		app.rename(name)
	}
})
```

It takes the focus, from Tab and a click, for Enter to edit it, and gives
it back to the text after Enter and Escape. A click on it goes on to a
card around it that takes clicks, which then chooses what the text names.

## In rows

In the rows of a [list](list.md), a [table](table.md) or a
[tree](tree.md), the list keeps the focus and the text takes none, as
Finder renames files: F2, and Return on macOS, edit the text of the row
chosen, while a double click and Enter elsewhere activate the row
(`OnActivate`); a click on the text of a row already chosen edits it half
a second later, unless a second click makes it a double click. Ending the
edit gives the focus back to the list.

```go
ui.List(files, func(f *File) int { return f.ID }, func(f *File, _ ui.ListRow) {
	ui.Row().Style(s.Gap(8), s.Padding(4, 8)).Children(func() {
		ui.EditableText(f.Name)
		ui.Text(f.Kind).Style(s.TextColor(s.Palette.TextMuted))
	})
}).Select(chosen)
```

## Accessibility

Assistive technology reads the text, and the text field while it is
edited.
