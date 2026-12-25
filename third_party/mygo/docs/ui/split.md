# Split view

<!-- preview split 270 -->

`ui.Split` lays out two panes side by side, with a divider between them
that the user drags to resize or moves with the arrow keys once it has
the keyboard focus. Its `*ui.Signal[float32]` holds the width of the
first pane in DIPs, which the divider keeps at least 40 DIPs from either
edge. When the container shrinks past that, the first pane gives way so
the second keeps its 40 DIPs, and the first takes its saved width back
when there is room again.

```go
sidebarWidth := ui.NewSignal[float32](220)

ui.Split(sidebarWidth, filesPane, editorPane).Style(s.Width(s.Fill), s.Height(s.Fill))
```

`ui.SplitVertical` puts the first pane above the second, with the signal
holding the first pane's height:

```go
editorHeight := ui.NewSignal[float32](300)

ui.SplitVertical(editorHeight, editorPane, consolePane).Style(s.Grow(1))
```

`ui.SplitPercent` and `ui.SplitVerticalPercent` take the percentage of
the room the first pane takes instead, from 0 to 100, so both panes grow
and shrink in proportion with the window:

```go
editorPercent := ui.NewSignal[float32](70)

ui.SplitVerticalPercent(editorPercent, editorPane, resultsPane).Style(s.Grow(1))
```

## Options

All four constructors return a `*ui.SplitElement` (which embeds
`ui.Element`, so `Style` and other element methods apply directly) with
methods to configure how the panes share space:

- `Second()` makes the signal measure the second pane instead of the
  first, for a panel at the end of a window (such as a members list on
  the right or a terminal below an editor) that keeps its size while the
  first pane takes the rest. For percent splits, the percentage is the
  second pane's, and `Reset` resets the second pane.

  ```go
  ui.Split(membersWidth, chatPane, membersPane).Second().Style(s.Width(s.Fill), s.Height(s.Fill))
  ui.SplitVertical(terminalHeight, editorPane, terminalPane).Second().Style(s.Grow(1))
  ```

- `Reset(v)` makes a double click on the divider set the measured pane
  back to `v`, in the split's own unit (DIPs, or a percentage for
  percent splits). Without `Reset`, double-clicking leaves the size
  alone.

  ```go
  ui.Split(sidebarWidth, filesPane, editorPane).Reset(220).Style(s.Width(s.Fill), s.Height(s.Fill))
  ```

- `Gap(v)` spaces the two panes apart by `v` DIPs without drawing the
  resting 1 DIP divider line (a centered line shows only while hovered
  or dragged). `Gap(0)` puts the panes flush with no line.

  ```go
  ui.Split(sidebarWidth, filesPane, editorPane).Gap(8).Style(s.Width(s.Fill), s.Height(s.Fill))
  ```

- `Collapsed(v)` hides the measured pane (the first, or the second with
  `Second()`) and the divider while `v` is true, for a sidebar or an
  inspector the user toggles: the other pane takes all the room, and
  the size signal keeps its value for when the pane shows again. `v` is
  a `bool` or a signal, function or memo giving one. The hidden pane is
  not remade: its scroll positions and state stay, and the focus inside
  it moves out.

  ```go
  sidebarHidden := ui.NewSignal(false)

  ui.Split(sidebarWidth, filesPane, editorPane).Collapsed(sidebarHidden).Style(s.Width(s.Fill), s.Height(s.Fill))
  ```

- `Handle(v)` makes the band the divider is dragged by `v` DIPs thick,
  centered on it (6 by default, or the gap when that is thicker), as an
  app whose users find a thin divider hard to catch wants. The panes keep
  their room.

  ```go
  ui.Split(sidebarWidth, filesPane, editorPane).Handle(12)
  ```

- `Label(v)` names the divider for assistive technology and `ui.Tester`
  lookups, in place of the default `"Divider"` (localized in the
  window's language). `v` is a `string`, or a function, signal or memo
  giving one.

  ```go
  ui.Split(sidebarWidth, filesPane, editorPane).Label("Sidebar width").Style(s.Width(s.Fill), s.Height(s.Fill))
  ```

Keep the size signal in your app's state and save it to restore the
layout on the next launch. The pointer shows a resize cursor over the
divider, and Left/Right (or Up/Down) move it in 10 DIP steps while it
has the focus.

## Limits

`Limits` takes a `ui.SplitLimits` giving each pane a minimum and maximum
size in DIPs, for all four split kinds. Zero fields set no limit, and a
minimum below the built-in 40 DIP minimum changes nothing. Limits always
name the panes by position (`FirstMin`/`FirstMax`,
`SecondMin`/`SecondMax`), even with `Second()`.

```go
ui.Split(listWidth, listPane, func() {
	ui.Split(chatWidth, chatPane, panelPane).Limits(ui.SplitLimits{
		FirstMin: 360, SecondMin: 280, SecondMax: 480,
	}).Style(s.Width(s.Fill), s.Height(s.Fill))
}).Limits(ui.SplitLimits{SecondMin: 360 + 1 + 280}).Style(s.Width(s.Fill), s.Height(s.Fill))
```

The outer split's second pane holds the inner split, so its minimum is
the sum of the inner minimums plus its 1 DIP divider. Where limits
conflict, a pane's minimum wins over its maximum; when the container is
smaller than both minimums together, give the window a minimum size
(`WindowOptions.MinWidth`) that holds them.

`LimitsFunc` takes a function of the room instead, for limits that depend
on it, such as a sidebar that takes a fifth of the window at most. It gets
the DIPs the panes and the divider share along the split, as the split is
laid out, so the limits hold from the first frame and as the window is
resized:

```go
ui.Split(sidebarWidth, filesPane, editorPane).LimitsFunc(func(room float32) ui.SplitLimits {
	return ui.SplitLimits{FirstMin: 160, FirstMax: room / 5}
}).Style(s.Width(s.Fill), s.Height(s.Fill))
```

The function runs whenever the split is laid out or its divider moves, so
keep it a computation. It does not follow signals: for limits that depend
on the app's state too, call `Limits` or `LimitsFunc` again in a
`ui.Effect` that reads it, and the last call decides:

```go
split := ui.Split(sidebarWidth, filesPane, gridPane)
ui.Effect(func() {
	n := float32(columns.Get())
	split.LimitsFunc(func(room float32) ui.SplitLimits {
		return ui.SplitLimits{FirstMax: room / 5, SecondMin: n * 240}
	})
})
```

## Accessibility

Assistive technology sees the divider as a splitter (`RoleSplitter`)
named `"Divider"` in the window's language, or the name given to
`Label`, which takes focus and moves with the arrow keys. Its value is
its position from the start of the split, even with `Second()`, so
increasing it moves it toward the end.
