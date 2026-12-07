# Tabs

<!-- preview tabs 160 -->

`ui.Tabs` makes a row of tabs showing labels, with a `*ui.Signal[int]`
holding the index of the chosen tab. Pair it with `ui.TabPanels` to show
the chosen tab's content: when the selection changes, the previous
panel's elements go and the chosen panel's are made.

```go
tab := ui.NewSignal(0)

ui.Tabs(tab, "General", "Appearance", "Advanced")
ui.TabPanels(tab, generalPane, appearancePane, advancedPane)
```

A click chooses a tab, as do the arrow keys, Home and End while a tab
has the keyboard focus, wrapping around and skipping disabled tabs, with
focus following the choice.

For pages with back/forward history, use a [router](navigation.md); for
a compact view switcher in a toolbar, use a
[segmented control](segmented.md).

## Disabling and styling tabs

`ui.Tabs` returns a `*ui.ChoiceElement` (embedding `ui.Element`). Its
`Choice(i)` returns tab `i`'s element to disable or style it:

```go
tabs := ui.Tabs(tab, "General", "Appearance", "Advanced")
tabs.Choice(2).Disabled(locked)
```

For tabs of your own design, `ui.TabsBase(selected)` gives tabs without a
look: `List` is their row, in which `Tab()` makes each tab, with the keys
and the roles of `Tabs`; the chosen tab is `Checked` for its style:

```go
tabs := ui.TabsBase(tab)
tabs.List.Style(s.Direction(s.Horizontal), s.Gap(2)).Children(func() {
	for _, name := range []string{"Code", "Issues"} {
		tabs.Tab().Label(name).Style(tabStyle).Children(func() { ui.Text(name) })
	}
})
```

## Accessibility

Assistive technology sees a tab list (`RoleTabList`) of tabs (`RoleTab`)
named by their labels, with the chosen tab checked and disabled ones
disabled, and `TabPanels` as a tab panel (`RoleTabPanel`).
