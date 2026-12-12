# Search field

<!-- preview search-field 200 -->

`ui.SearchField` makes a field for searching, editing a `*ui.Signal[string]`:
a magnifying glass, the text, and a button clearing it while it holds any,
as Escape does then; Escape in the empty field goes on to what holds it, as
a dialog it closes. It shows "Search", in the app's language, while empty,
or what `Placeholder` sets to say what it searches. It returns the
`*ui.TextInputElement` of its text, whose `OnSubmit` runs on Enter.

```go
query := ui.NewSignal("")
ui.SearchField(query).Label("Search mail")

ui.SearchField(pageQuery).Placeholder("Search pages, or #tag to filter")
```

To search as the user types, follow the signal in a memo or `ui.Watch`;
for searches that take time, search on `OnSubmit`, or once typing pauses
(`Context.After`). The clear button is no stop of Tab and leaves the focus
in the field, as AppKit's.

## Accessibility

Assistive technology sees a search field (`AXSearchField` on macOS, an
entry with `xml-roles:searchbox` on Linux, an Edit "search box" on
Windows), named by its `Label`. A text input of your own, drawn with its
own icon and clear button, asks to be one with `Search`, as ARIA's
`searchbox`:

```go
ui.TextInput(query).Search().Placeholder("Search").Label("Search mail")
```
