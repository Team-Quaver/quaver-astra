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

A tab's index is its place among the tabs in `List`, so tabs made with
`ui.For` keep their numbers right as the items come, go and move.

### Closing and reordering

Tabs of documents close, and move with a drag. `Reorder` lets the user
drag a tab to another place in the list, which shows where it would go:
move its item there. The tab dragged is chosen as it drops, as the
systems' tab bars choose a tab as it is pressed. `OnClose` closes tabs:
Delete, or Backspace, on the tab with the focus closes it, and so does a
click on its `CloseButton()`, a button without a look, made in the tab,
that takes no stop of Tab and does not choose the tab. When the tab chosen
closes, the one after it is chosen, or the one before it for the last,
and takes the focus the closed one had. Either way the index follows the
tab chosen, and the list's `OnChange` tells of another tab chosen. Make
the tabs with `ui.For`, so that each moves with its item and the others
stay as one goes:

```go
tabs := ui.TabsBase(app.tab)
tabs.Reorder(func(from, to int) {
	app.files.Set(ui.MoveItems(app.files.Peek(), []int{from}, to))
})
tabs.OnClose(func(i int) {
	app.files.Set(slices.Delete(slices.Clone(app.files.Peek()), i, i+1))
})
tabs.List.Style(s.Direction(s.Horizontal), s.Gap(4)).Children(func() {
	ui.For(app.files, File.Path, func(f File) {
		tabs.Tab().Label(f.Name).Style(tabStyle).Children(func() {
			ui.Text(f.Name)
			tabs.CloseButton().Style(closeStyle).Children(func() { ui.Text("×") })
		})
	})
})
```

Only the list's own tabs drop on it. A tab let go elsewhere, as past the
window's edge to open it in a window of its own, tells where with
`OnDragMissed` on its `Tab()`; `OnDragging` on it dims it while it is
dragged. A disabled tab stays where it is, as it takes no clicks.

### More tabs than fit

`s.Overflow(s.ScrollX)` on the list scrolls tabs that do not fit, and a
tab dragged near its edge scrolls it. Its scroll bar shows over the tabs
while the pointer is over the list, and takes the presses on its track,
the bottom 12 DIPs by default: a press there scrolls a page, and a drag
moves the bar, where the user meant the tab. Give the list a thin bar, as
code editors' tab bars have, or none with `Scrollbars(false)`, which the
touchpad and Shift with the wheel still scroll:

```go
tabs.List.Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX)).
	ScrollbarStyle(ui.ScrollbarStyle{TrackWidth: 3, ThumbWidth: 3})
```

## Accessibility

Assistive technology sees a tab list (`RoleTabList`) of tabs (`RoleTab`)
named by their labels, with the chosen tab checked and disabled ones
disabled, and `TabPanels` as a tab panel (`RoleTabPanel`). It reads a tab
as one element, named by its label or else the texts inside it, so close
buttons are hidden from it: Delete closes the tab with the focus, as in
WAI-ARIA's tabs.
