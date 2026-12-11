# Toolbar

<!-- preview toolbar 190 -->

`ui.Toolbar` makes a horizontal row of controls, as along the top of a
window: buttons, [back and forward buttons](history-buttons.md),
[toggles and toggle groups](toggle.md), [segmented controls](segmented.md),
[menu buttons](menu-button.md) and [split buttons](split-button.md).
Plain buttons (`ui.Button`, `ui.BackButton`, `ui.ForwardButton`, menu
buttons) and split buttons drop their resting background and border
until hovered unless you style them yourself. `ui.Spacer` pushes the
controls after it to the end.

```go
bold := ui.NewSignal(false)
italic := ui.NewSignal(false)
toggled := s.Checked(s.Background(s.Palette.Accent.Alpha(0.18)))

ui.Toolbar(func() {
	ui.BackButton(router)
	ui.ForwardButton(router)
	ui.Button("Bold").Style(toggled).Checked(bold).OnClick(func() { bold.Set(!bold.Peek()) })
	ui.Button("Italic").Style(toggled).Checked(italic).OnClick(func() { italic.Set(!italic.Peek()) })
	ui.Spacer()
	ui.Button("Share").OnClick(share)
}).Label("Format")
```

## Keyboard

A toolbar is one stop of Tab: Left and Right move focus among its
enabled controls, Home and End jump to the first and last, and Tab moves
past the toolbar.

## Overflow

Controls that do not fit go, from the last, into a menu at the toolbar's
end, behind a » button named "More" in the app's language, which shows
only then. Choosing an item clicks its control: a toggle's item is
checked while it is on, a menu button's opens its menu as a submenu, a
`MenuBase`'s opens below the overflow button, and a split button has two,
its action and its menu. A group of controls, as a `ToggleGroup`, is set
apart by separators. Controls the app hides with `Hidden` are in neither
the toolbar nor the menu. As the toolbar grows they come back; it lays
out alone, without running the view again.

```go
ui.Toolbar(func() {
	ui.ToggleGroup(func() {
		ui.Toggle(bold, "Bold")
		ui.Toggle(italic, "Italic")
	}).Label("Style")
	save := ui.SplitButton("Save")
	save.Button.OnClick(app.save)
	save.Arrow.Menu(func(m *ui.Menu) { m.Item("Save As…").OnClick(app.saveAs) })
	ui.Button("Share").OnClick(app.share)
}).Label("Format").Style(s.Width(s.Fill))
```

Commands that belong in the menu rather than on the bar, as a toolbar's
secondary ones, go there with `ui.ToolbarOverflow`, made inside the
toolbar: its rows come after the controls that did not fit, set apart by
a separator, and their `OnClick` runs as they are chosen. The overflow
button then shows even where every control fits.

```go
ui.Toolbar(func() {
	ui.Button("Bold").OnClick(app.bold)
	ui.ToolbarOverflow(func(m *ui.Menu) {
		m.Item("Reset layout").OnClick(app.resetLayout)
	})
})
```

## Accessibility

Assistive technology sees a toolbar (`RoleToolbar`), named by `Label`,
holding its controls.
