# Select

<!-- preview select 300 -->

`ui.Select` makes a drop-down choosing one of a list of strings into a
`*ui.Signal[string]`: a click on it, or Enter, Space, Up or Down while it
has the keyboard focus, opens its options below it. In the open list, the
arrows, Home, End and typing the first letters of an option move among
them, and Enter, Space or a click chooses one. Escape closes the list, and
a press outside closes it and goes no further.

```go
plan := ui.NewSignal("Pro")

ui.Select(plan, []string{"Free", "Pro", "Team"}).Label("Plan")
```

`options` is a `[]string`, or a function, `*ui.Signal[[]string]` or
`*ui.Memo[[]string]` giving one, read as the options open:

```go
plans := ui.NewSignalFunc([]string{"Free", "Pro", "Team"}, slices.Equal)
ui.Select(plan, plans).Label("Plan")
```

The popup shows above the select where there is no room below it, scrolls
when there are more options than the window has room for, and gives the
focus back to the select as it closes. Long option lists (more than 50
options) virtualize their rows automatically, making only the options in
view. To react to a change, read the signal in a binding, `ui.Watch` or
`ui.Effect`.

For a long list that typing filters, use a [combobox](combobox.md); for a
few options shown at once, a [segmented control](segmented.md).

## Values with names

`ui.SelectNamed` shows each option by a name of its own, `name(value)`,
and chooses the value: values that stay the same, as a setting's, shown
in the app's language. A name a catalog's function says is said again in
place as the language changes, and the select keeps its value:

```go
unit := ui.NewSignal("km")

ui.SelectNamed(unit, []string{"km", "mi"}, func(v string) string {
	if v == "mi" {
		return locales.Miles()
	}
	return locales.Kilometers()
}).Label(locales.Unit())
```

Showing localized names through `Select` would put them in its signal,
which holds them as they were said: a view showing one is made anew as
the language changes, and the value changes with it.

## Several choices

`ui.MultiSelect` chooses several of the options into a
`*ui.Signal[[]string]`, as the tags, statuses or people a list is filtered
by. It opens as `Select` does; Enter, Space or a click on an option adds it
to the choice, or takes it out, and the options stay open, a check mark
beside each one chosen. Escape, Tab or a press outside close them, and
they open on the first option chosen.

```go
labels := ui.NewSignalFunc([]string{"Bug"}, slices.Equal[[]string])

ui.MultiSelect(labels, []string{"Bug", "Docs", "Feature"}).
	Label("Labels").Placeholder("Any label")
```

The slice holds the choices in the order of the options, whatever order
they were chosen in; values the app put in it that are not among the
options stay, after them. The select shows the choices joined as the
app's language lists them ("Bug, Docs" in English, "Bug、Docs" in Chinese
and Japanese), cut short with "…" where they don't fit, and
`Placeholder` while there are none. It grows with them up to 280 DIPs
wide; give it a `Width` to keep it still.

For a list of tags the user types, rather than chosen from a fixed list,
use a [token field](token-field.md).

## Style

`Style` merges over the select's own button style, and `Disabled` takes a
bool, signal, memo or function giving one.

## Headless

`ui.SelectBase(selected)` is a select without a look, of any comparable
type: its `Trigger` opens the options that `Popup` makes with
`Item(value)`, each styled and filled by the app. The option with the
focus is the highlighted one (`Focused` style), the chosen one `Checked`:

```go
sel := ui.SelectBase(size)
sel.Trigger.Label("Size").Style(triggerStyle).Children(func() { ui.Text(size) })
sel.Popup(func(panel ui.Element) {
	panel.Style(panelStyle)
	for _, v := range []string{"S", "M", "L"} {
		sel.Item(v).Label(v).Style(optionStyle).Children(func() { ui.Text(v) })
	}
})
```

Pressing the select, moving to an option and releasing chooses it, as the
system's pop-up buttons do.

For long option lists, use `sel.Items(options, row)` inside `Popup`
instead of looping `sel.Item`: only the options in view (and a couple
beyond each edge) are made, laid out, shaped and exposed to assistive
technology, while keyboard navigation, `Home`/`End`, `PageUp`/`PageDown`,
type-ahead and opening on the chosen option still work over all options.
Leave `s.Overflow(s.Scroll)` off the panel when using `Items`, as the
option list scrolls itself and shrinks to the window's room or the
panel's `MaxHeight`:

```go
sel.Popup(func(panel ui.Element) {
	panel.Style(panelStyle, s.MaxHeight(280))
	sel.Items(options, func(v string, item ui.Element) {
		item.Style(optionStyle).Children(func() { ui.Text(v) })
	}).RowHeight(28)
})
```

The returned `*ui.OptionListElement[T]` offers `RowHeight`,
`EstimatedRowHeight`, `Overscan`, `ItemLabel` (for type-ahead and
accessible names on non-string or localized values) and `ItemDisabled`
(to skip disabled options without mounting them).

`ui.SelectBaseMultiple(selected)` is the same select choosing several
values into a `*ui.Signal[[]T]`: choosing an option adds its value or
takes it out, and the options stay open. Each option chosen is `Checked`,
and the trigger shows the choice however the app likes:

```go
sel := ui.SelectBaseMultiple(days)
sel.Trigger.Label("Days").Style(triggerStyle).Children(func() {
	ui.Text(func() string { return fmt.Sprintf("%d days", len(days.Get())) })
})
sel.Popup(func(panel ui.Element) {
	panel.Style(panelStyle)
	for i, d := range []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"} {
		sel.Item(i).Label(d).Style(optionStyle).Children(func() { ui.Text(d) })
	}
})
```

## Accessibility

Assistive technology sees a pop-up button (`ui.RolePopUpButton`) whose
value is the choice, named by its `Label`, expanding while open. While
open, the options appear as a list (`ui.RoleList`) of list items
(`ui.RoleListItem`), with the current choice marked selected and checked.

A `MultiSelect`'s value is what it shows: the choices joined, or the
placeholder. Its list, and `SelectBaseMultiple`'s, chooses several
(multiselectable, as ARIA's `aria-multiselectable`), and each option chosen
is selected, while moving the focus among them selects nothing.
