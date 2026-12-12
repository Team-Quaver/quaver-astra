# Autocomplete

<!-- preview autocomplete 260 -->

`ui.Autocomplete` makes a text input editing a `*ui.Signal[string]` that
suggests, below it, those of a list of strings containing what was typed,
those starting with it first: Up and Down move among them and Enter takes
one, as does a click, while Enter on none is the input's `OnSubmit`, and
Escape closes them. The list is a slice, or a function, signal or memo
giving one, which the suggestions follow as it changes.

```go
city := ui.NewSignal("")
ui.Autocomplete(city, cities).Label("City")
```

Unlike a [combobox](combobox.md), whose value is one of its options, an
autocomplete keeps what the user typed. It returns the
`*ui.TextInputElement` of its text, for `Placeholder`, `OnSubmit` and the
rest of a [text input's](text-input.md) methods.

## Accessibility

Assistive technology sees a combo box named by its `Label`, editable as a
text field, whose suggestions complete what was typed
(`aria-autocomplete="list"`), expanded while they show. As the focus
stays in the field, the suggestion highlighted is its active descendant,
read as the arrows move. Autocomplete is
[`ComboboxBase`](combobox.md#headless) with the theme's look.
