# Combobox

<!-- preview combobox 280 -->

`ui.Combobox` makes a text field choosing a `*ui.Signal[string]` among
options: the field shows the current choice, and typing filters the options
below it, those starting with what was typed first and those containing it
after. A click on the field, or Up or Down while closed, shows all options.
Up and Down move among them, Enter or a click chooses one, Escape closes
the list, and the field shows the choice again when it loses the focus.

```go
font := ui.NewSignal("Georgia")
fonts := []string{"Arial", "Courier New", "Georgia", "Helvetica", "Times New Roman"}

ui.Combobox(font, fonts).Label("Font").Style(s.Width(240))
```

`options` is a `[]string`, or a function, `*ui.Signal[[]string]` or
`*ui.Memo[[]string]` giving one, read as the options open or filter.
Long option lists (more than 50 options) virtualize their popup rows
automatically, making only the options in view. The field keeps the
keyboard focus while the user types and chooses, and updates if the app
sets `selected` to another value.

`ui.Combobox` returns a `*ui.TextInputElement`, so `Placeholder`,
`ReadOnly`, `OnSubmit`, `Disabled`, `Label` and `Style` work on it as on a
[text input](text-input.md):

```go
ui.Combobox(font, fonts).Placeholder("Choose a font").Label("Font")
```

To react to a new choice, read the signal in a binding, `ui.Watch` or
`ui.Effect`.

For a short list without typing, use a [select](select.md).

## Accessibility

Assistive technology sees a combo box (`ui.RoleComboBox`) named by its
`Label` (or `Placeholder`), editable as a text field, whose options
complete what is typed (`AutoCompleteList`), expanded while they show and
controlling them. The options are a list box (`ui.RoleListBox`) of
options (`ui.RoleOption`). As the focus stays in the field, the option
highlighted is the field's active descendant: screen readers read it as
the arrows move, as on the web's combobox pattern.

## Headless

`ui.ComboboxBase(text)` is the combobox without a look, which
`Combobox`, [`Autocomplete`](autocomplete.md) and
[`TokenField`](token-field.md) are made of: a text input (`Input`, a
`*ui.TextInputElement` to style and name) editing `text`, and a popup of
options that `Popup` makes with `Item`. The options show as the user
types, clicks the input or presses Down; `Filter` returns what they
should match (what was typed, or `""` while they show for a click or
Down, which shows them all). The input keeps the focus: typing
highlights the first option and Up and Down another, which is `Checked`
for its `Checked` style, and Enter or a click chooses it, which sets `text` to its value and then runs
its `OnClick`. An option that completes only part of the text, as a
query's key whose values follow, calls `Suggest` in its `OnClick`: the
options for the text it set show, filtered as if it were typed, the first
highlighted. While the options are closed, the input's `OnTextKey` hears
Up and Down before they show them, as a search field going through its
history; the keys it leaves show the options. `Empty` makes what the popup shows while it has no
options, which screen readers read out as it shows.

```go
query := ui.NewSignal("")
cb := ui.ComboboxBase(query)
cb.Input.Label("Font").Style(fieldStyle)
cb.Popup(func(panel ui.Element) {
	panel.Style(s.Padding(4), s.Radius(8), s.Background(s.Palette.Background))
	matches := func() []string { return match(fonts, cb.Filter()) }
	ui.For(matches, func(f string) string { return f }, func(f string) {
		cb.Item(f).Label(f).Style(optionStyle).OnClick(func() { app.font.Set(f) }).
			Children(func() { ui.Text(f) })
	})
	cb.Empty(func() { ui.Text("No fonts match") })
})
```

`Open`, `SetOpen`, `Close`, `Filtering` and `Highlighted` read and
change its state. For long option lists, use `cb.Items(options, row)` in
`Popup` or `Inline` instead of `ui.For` + `cb.Item`: only the options in
view are made, while keyboard navigation, `Empty`, `Highlighted` and
`ActiveDescendant` work across all options. Leave `s.Overflow(s.Scroll)`
off the panel when using `Items`, as the option list scrolls itself:

```go
cb.Popup(func(panel ui.Element) {
	panel.Style(panelStyle, s.MaxHeight(280))
	matches := func() []string { return match(fonts, cb.Filter()) }
	cb.Items(matches, func(f string, item ui.Element) {
		item.Style(optionStyle).OnClick(func() { app.font.Set(f) }).
			Children(func() { ui.Text(f) })
	}).RowHeight(28)
	cb.Empty(func() { ui.Text("No fonts match") })
})
```

Other widgets that keep the focus in a field while
the user moves among options, as a command palette, tell assistive
technology the option highlighted with `Element.ActiveDescendant`.

### Inline options

Use `cb.Inline` in place of `cb.Popup` to keep the options in the layout,
for example below a search field in a dialog. Use the same `Item`, `Filter`
and `Empty` calls as above. The panel stays in the layout even when
there are no matches. Give it a height and let it scroll to keep the
dialog steady.

```go
cb.Inline(func(panel ui.Element) {
	panel.Style(s.Height(240), s.Overflow(s.Scroll))
	ui.For(func() []string { return match(fonts, cb.Filter()) },
		func(f string) string { return f }, func(f string) {
			cb.Item(f).Label(f).Style(optionStyle).Children(func() { ui.Text(f) })
		})
	cb.Empty(func() { ui.Text("No fonts match") })
})
```

The first available option is highlighted initially and after typing.
Choosing an option ends filtering. The panel stays open after a choice,
when the input loses focus and on `Close`. Escape reaches the enclosing
dialog even while the input has focus.
