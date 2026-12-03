# List

<!-- preview list 290 -->

`ui.List` shows rows of a collection of any length: it builds only the rows
in view, and a few beyond, so a list of millions of rows is as fast as one
of ten. Rows take the height of their content, which may differ from row to
row: the list measures rows as they show and estimates the others from
them.

```go
ui.List(c, nil, len(app.files), func(i int) {
	ui.Text(c, app.files[i].Name).Padding(6, 12)
}).Grow(1)
```

Give a list a size, or grow it in its parent. A list without a size, or
with only a `MaxHeight`, is as high as its rows.

## Layout

`Gap` spaces the rows, `Padding` pads the content and scrolls with it, and
`Justify(ui.End)` puts rows that do not fill the list at its bottom, as a
chat's first messages. What else you build in a list shows while it has no
rows, as a message that it is empty:

```go
ui.List(c, nil, len(results), func(i int) {
	ui.Text(c, results[i].Title).Padding(6, 12)
}).Grow(1).Children(func() {
	if len(results) == 0 {
		ui.Text(c, "No results").TextColor(c.Theme().TextMuted).Padding(12)
	}
})
```

## Rows wider than the list

`RowWidth(w)` makes the rows at least `w` DIPs wide, as the columns of a
table ask: where they are wider than the list, it scrolls sideways too, and
where they are not, they grow to its width. A header above the rows goes
with them through `ScrollWith`; clip it, so that what scrolls out of it
does not show. `ui.Table` does this for its columns.

```go
head := ui.Row(c).Clip().Children(app.titles)
list := ui.List(c, &app.files, len(app.files)).Grow(1).RowWidth(app.columnsWidth())
list.Rows(app.row)
head.ScrollWith(list)
```

## List state

A list keeps its place by a row rather than by an offset, so the rows in
view stay where they are while the rows around them are measured, grow,
come and go, and its offsets count millions of rows to a fraction of a DIP.
Give it a `ui.ListState` in your state, in place of `nil`, to say how it
behaves and to move it:

- `Key` returns an identity for the item of a row, such as its ID: the
  state of a row (focus, text being edited, …) follows its item, and the
  list keeps its place, and its choice, when rows are added or removed
  above them, as when older messages load.
- `KeepOffset` keeps a list with a `Key` at its offset as its rows move,
  rather than with the item at its top, for rows sorted again as they
  change, as a process monitor's: the rows' state and the choice still
  follow their items.
- `FollowEnd` starts the list at its end, and keeps the end in view as rows
  come or grow, until the user scrolls away from it, as a chat or a log
  does; scrolling back to the end follows it again. `FollowAnimation`
  makes it glide there, as a spring (`&ui.Smooth`) or a curve, rather
  than show the end at once: what is added comes up from below, as the
  chat apps scroll, and the user scrolling stops it. Each layout reads
  `FollowEnd` as it is then, and `HoldPlace` keeps the list where it is
  for the next layout alone: call it in the frame a click opens a fold in
  the last message, and the line clicked stays under the pointer rather
  than following the end as the row grows.
- `MoveAnimation`, with a `Key`, makes the rows glide to their places as
  rows come, go or move around them, rather than jump there: the rows
  below a row that went close its gap, those below rows that came open
  theirs, and rows a `ScrollTo` in the same frame brings into view come
  in with them, as new items sliding in at the top of a feed. Scrolling
  moves the rows at once, as does a desktop asking for less motion.
- `Header` names the rows heading sections: the header of the section at
  the top stays pinned there while its rows scroll under it, until the next
  header pushes it away. Give headers a background.
- `Label` returns the text of a row: typing its first letters while the
  list has the focus chooses it, as in Finder or Explorer, and assistive
  technology reads it as the row's name.

Give each list a `ListState` of its own, and set its fields before
building the list.

## Choosing rows

- `Selected` lets a click, or Up, Down, Home and End while the list has the
  keyboard focus (and Page Up and Page Down on Linux and Windows), choose a
  row, which shows in the accent color while the list has the focus and
  in gray otherwise ([below](#the-focus)); the list's `Changed` reports a new
  choice, and `Submitted` a double click or Enter. `-1` is no row chosen.
  With a `Key`, the choice follows its item as rows are added, removed or
  sorted, and becomes `-1` when its item leaves the rows. The list writes
  that as it builds, in the same pass, so what you build after the list
  (a detail panel reading the chosen row) must take `-1` as none. Without
  a `Key`, the choice stays at its index.
- `Selection` lets the user choose several rows, held in a
  `ui.Selection[K]` by the keys of their items (`Key`), or by their indices
  without one: a click chooses one, Cmd-click (Ctrl-click on Linux and
  Windows) adds a row or takes it out, and Shift-click or Shift with the
  keys chooses the rows from the one last chosen; Cmd+A chooses all. On
  Linux and Windows, Ctrl with the keys moves without choosing, and
  Ctrl+Space adds the row there or takes it out. `Selected`, set as well, is
  the row last chosen.

A table and the editor of its chosen row below it:

```go
app.list.Key = func(i int) any { return app.cols[i].Name }
app.list.Selected = &app.colRow
ui.List(c, &app.list, len(app.cols), func(i int) {
	ui.Text(c, app.cols[i].Name).Padding(6, 12)
}).Grow(1)
if app.colRow >= 0 { // -1 once another table's columns replaced the chosen one
	columnEditor(c, &app.cols[app.colRow])
}
```

When the same list shows another set of rows, as another table's, start
its state afresh (`app.list = ui.ListState{}`) so that it forgets the item
chosen before and the place it scrolled to.

Rows chosen show in the accent, with `AccentText` on it. `SelectionColor` fills
them with a color of your own and `SelectionTextColor` colors what they hold, as a
quiet gray in a file tree beside an editor, where the accent would be loud;
an [outline](outline.md)'s arrows take `SelectionTextColor` too. With `SelectionColor`
alone, the rows keep the theme's `Text`. `SelectionColor` stays in a window not
drawn as active, where the accent fades, and while the list does not have
the focus, where the accent goes gray ([below](#the-focus)).

```go
app.list.SelectionColor = ui.Hex("#3a3a3c")
```

Files to choose several of, by their paths:

```go
type fileList struct {
	files  []File
	chosen ui.Selection[string]
	list   ui.ListState
}

func (app *fileList) view(c *ui.Context) {
	app.list.Key = func(i int) any { return app.files[i].Path }
	app.list.Label = func(i int) string { return app.files[i].Name }
	app.list.Selection = &app.chosen
	ui.List(c, &app.list, len(app.files), func(i int) {
		ui.Text(c, app.files[i].Name).Padding(6, 12)
	}).Grow(1)
	if ui.Button(c, fmt.Sprintf("Delete %d", app.chosen.Len())).Clicked() {
		for path := range app.chosen.All() {
			app.delete(path)
		}
		app.chosen.Clear()
	}
}
```

The keys of items gone from the list stay in the selection until you take
them out. `Element.ClickModifiers` gives the modifier keys of any click, for
widgets of your own that do the same.

In a list with `Selection`, a right-click on a row outside the choice
chooses it before its context menu opens, as Finder and Qt do, so the menu
acts on the row it was opened on; on a chosen row it leaves the choice as it
is. `MenuKeepsSelection` turns this off: the menu opens on the row clicked,
whose builder knows its row, and the choice stays. A list with `Selected`
alone never chooses on a right-click.

The menu key and Shift+F10 open the context menu of the row chosen, below
the row, while the list has the focus: the outermost element with a
`ContextMenu` in the row, or the list's own when no row is chosen or the
row has none.

```go
app.files.Selection = &app.chosen
app.files.MenuKeepsSelection = true // the menu acts on the row clicked alone
```

`DragSelect`, with `Selection`, chooses rows as the pointer drags over them
from the row it pressed, as a Shift-click on the row under the pointer
would (with Cmd, or Ctrl on Linux and Windows, held as the press began,
besides the rows chosen), scrolling the list as the pointer nears or passes
its top or bottom. A press on a row not chosen chooses it as the pointer goes
down, as a spreadsheet does, rather than at the release; a press on a row
chosen waits for the release, so a drag of the choice keeps it.
`DragSelecting` reports a drag choosing rows while the pointer holds it, for
work that follows the choice, as a sum of the rows chosen, to wait until it
ends. A list cannot both `DragSelect` and `Reorder` (or `DragRows`).

`ExtendTo(row)` chooses the rows from the one Shift extends from to `row`,
as a Shift-click on it does, for keys of your own, as one that extends the
choice to the last row:

```go
if app.extendToEnd {
	app.list.ExtendTo(len(app.files) - 1) // after the list is built
}
```

What a row holds can tell which part of it a double click landed on without
taking the click from the row, which goes on choosing: `RowDoubleClicked`
reports a double click on the row with the pointer over the element.
`DoubleClicked` on the element would take the click, and the row would not
choose.

```go
ui.List(c, &app.list, len(app.files), func(i int) {
	name := ui.Text(c, app.files[i].Name).Padding(6, 12)
	if name.RowDoubleClicked() {
		app.rename(i)
	}
})
```

`RowClicked` reports a single click the same way, for rows that act on one,
as a file list opening a file or a sidebar its page, with no button inside
the row taking the click: the row takes it, so its `Label` names what takes
the click, for typing its first letters, screen readers and `Tester.Click`
alike. It reports each click of the primary button without modifiers, on the
row already chosen too, where `Changed` reports nothing new. The keys moving
the choice report none, nor does a Shift- or Cmd-click extending it. A double
click reports its first click with `RowClicked` and its second with
`RowDoubleClicked`, as the systems' lists do. Assistive technology pressing
the row reports it to the first element of the row asking, and in a list
that does not choose its rows, asking makes the row take the click. Outside
the rows of a list or a table, no row takes a click for them to report:
they report nothing there, which a `Tester` makes a panic where they were
asked and an app logs once. `Clicked` and `DoubleClicked` are an element's
own clicks there.

```go
ui.List(c, &app.sidebar, len(app.pages), func(i int) {
	if ui.Text(c, app.pages[i].Title).Padding(6, 12).FillWidth().RowClicked() {
		app.show(i)
	}
})
```

Rows that draw their own hover and press, as a chat list's, ask the row
built with `Rows` rather than an element of their own: `ListRow`'s
`Hovered`, `Pressed` and `PointerPosition` report the row's, as the
row's element would. `Pressed` or `Hovered` on an element inside the row
would make that element take the press, and the row would not choose,
nor would `Tester.Click` on the row's `Label` reach it. A press starts a
ripple where the pointer went down:

```go
ui.List(c, &app.chats, len(app.items)).Grow(1).Rows(func(row ui.ListRow) {
	bg := ui.Transparent
	switch {
	case row.Pressed():
		bg = row.Context.Theme().SurfacePressed
		if app.ripple.Row != row.Index {
			x, y, _ := row.PointerPosition()
			app.ripple = Ripple{Row: row.Index, X: x, Y: y, At: time.Now()}
		}
	case row.Hovered():
		bg = row.Context.Theme().SurfaceHover
	}
	ui.Box(row.Context).Background(bg).Padding(8, 12).Children(func() {
		ui.Text(row.Context, app.items[row.Index].Title)
	})
})
```

In a list that chooses no rows, `Pressed` makes the row take the press.

## Scrolling

`ScrollTo(row, align)` shows a row at the `ui.Start`, `ui.Center` or
`ui.End` of the list, `ScrollIntoView(row)` scrolls as little as shows it,
and `ScrollToEnd` scrolls to the end, rows not built yet included: the list
scrolls as the frame is laid out, to where the row is once measured.
`Visible` returns the first and last rows in view in the last frame and
`AtEnd` whether the end showed, for what the view shows, as a button to jump
to the latest message.

A chat:

```go
app.chat.Key = func(i int) any { return app.messages[i].ID }
app.chat.FollowEnd = true
app.chat.FollowAnimation = &ui.Smooth
if first, _ := app.chat.Visible(); first < 5 && app.more {
	app.loadOlder() // above the messages in view, which stay put
}
if !app.chat.AtEnd() && ui.Button(c, "Jump to latest").Clicked() {
	app.chat.ScrollToEnd()
}
ui.List(c, &app.chat, len(app.messages), func(i int) {
	message(c, app.messages[i])
}).Grow(1).Justify(ui.End)
```

## Loading more

A list paging in a long collection, from a database or the network, as the
user nears the end of what was loaded, loads the next page in
`EndReached`, rather than reading `Visible` as it builds: the list calls it
once a frame is laid out in which the user's scrolling (the wheel, a
touchpad, the scroll bar, the keys, a drag) brought the rows in view within
`NearEnd` rows of the end (0 for the last row alone), with the last row in
view. Start the load there, off the UI thread: the frame goes on with the
rows it has, and those loaded show in the frames after.

```go
app.list.Key = func(i int) any { return app.chats[i].ID }
app.list.NearEnd = 20
app.list.EndReached = func(last int) {
	if app.more && !app.loading {
		app.loading = true
		go app.loadPage(len(app.chats)) // appends the page on the UI thread
	}
}
ui.List(c, &app.list, len(app.chats), func(i int) {
	chatRow(c, app.chats[i])
}).Grow(1)
```

It is called as the rows in view come near the end, not in every frame while
they stay there. Once they left it, or the rows changed in number, as when a
page was added, the user's next scroll near the end calls it again: a page
arriving does not call it by itself, so a list never loads page after page
on its own. Only the user's scrolling calls it: `ScrollTo`,
`ScrollIntoView` and `ScrollToEnd` (a notification opening a message far
down, say), the list showing first, being resized or built at another
height, and rows sorted again do not. A list whose first page does not fill
it cannot be scrolled, so load a first page taller than the list.

## Reordering

`Reorder` lets the user drag rows to another place in the list: the rows
chosen, when the row dragged is one of them, else that row, which the list
passes in order, and the row they go before, the number of rows for the
end. Move them there: the list shows where they would go as they are
dragged, and scrolls near its edges.

```go
app.list.Reorder = func(rows []int, to int) {
	app.items = move(app.items, rows, to)
}
```

Rows that are buttons, which open what they show as they are clicked,
reorder too: a press on a row's button drags the row once the pointer
moves, and clicks the button if it does not.

## Dragging rows out

`DragRows` lets the user drag rows out of the list, to drop them elsewhere:
the rows chosen, when the row dragged is one of them, else that row, drag
the value `DragRows` returns, which `ui.Drop` and `ui.DragOver` take as
they take any value dragged. The list itself takes nothing and shows no
line between its rows, so a target inside it, as a folder in a list of
files, or one around it, gets the value wherever the pointer is:

```go
app.files.DragRows = func(rows []int) any {
	return app.pathsOf(rows) // []string
}
// In the row of a folder:
if paths, ok := ui.Drop[[]string](row); ok {
	app.move(paths, folder)
}
```

Return nil for rows that do not drag. A list cannot both `Reorder` and
`DragRows`.

A copy of the row follows the pointer, and covers the row it is over. With
`DragLabel`, a label naming what is dragged follows below and to the right
of the pointer instead, leaving the row it would drop on readable, as in a
tree of folders. Several rows dragged show their number on its corner.
Return "" for rows that keep the copy:

```go
app.files.DragLabel = func(rows []int) string {
	return app.names[rows[0]] // the first of them, with the number on its corner
}
```

The label shows while the rows are dragged within the window; a drag
leaving it with `DragData` shows the system's drag image.

See [drag and drop](drag-and-drop.md).

## The focus

A list keeps its control identity in `ListState.Handle`. Focus queries work
before or after constructing the list, and a focus request waits while the
list is hidden:

```go
app.list.Handle.OnShortcut(c, ui.Cmd, ui.KeyK, app.openCurrentFile)
ui.List(c.Key("files"), &app.list, len(app.files)).Grow(1).
    Rows(func(row ui.ListRow) {
        ui.Column(row.Context).Padding(6, 12).Children(func() {
            ui.Text(row.Context, app.files[row.Index].Name)
            dir := ui.Text(row.Context, app.files[row.Index].Dir).TextColor(c.Theme().TextMuted)
            if row.Emphasized() {
                dir.TextColor(c.Theme().AccentText)
            }
        })
    })
```

Chosen rows show in the accent, with the accent's text color, only while
the list or something in it has the focus, or a menu or popover opened from
it does (a dialog takes the keys, and the list goes gray); in a list
without it they show in the theme's `SurfacePressed`, a gray, with the
text's own color, as AppKit's tables and the [sidebar](sidebar.md) do. With
two lists on screen, as a history and the files of the commit chosen in it,
the one the keys move is the one in the accent. Text given a color of its
own follows `row.Emphasized()`, as above, to show on the accent; a Table's
cells, an Outline's items and rows given to `List` as a function read
`ListState.Emphasized(c)` with what tells them they are chosen.
`KeepAccent` keeps the accent without the focus, for a list whose keys
another control takes, as the results under a launcher's search field; a
list with a `SelectionColor` keeps it.

Call `app.list.Handle.Focus()` on the UI thread to request focus, or
`Focus(c)` to select a window explicitly. `Focused(c)` reports focus on the
list and `FocusWithin(c)` includes its descendants. A handle's shortcut
action runs after construction only if its enabled control is present.

`ListRow` supplies the current Context, row index, selection and list focus,
and the row's hover and press (see [choosing rows](#choosing-rows)).
`ListState.Selected` or `Selection` enables selection. `ItemKey` gives each
item a stable key. Configure them before calling Rows.

For custom row builders using `List(c, state, n, func(i int))`, the
ListState polling helpers resolve this pass's list after construction or
inside its row callback. Persistent focus and command handling use Handle.
A Table shares this identity through its ListState, and an Outline through
its `List` state.

The row holding keyboard focus stays built when it scrolls out of view,
so editing continues and Tab can scroll the next focused row into view.

## Accessibility

Assistive technology sees a list, named by its `Label`, of list items named
by the text inside them or the state's `Label`, each saying which of all
the rows it is, "5 of 10,000", although the list builds only those in view.
A list choosing its rows gives assistive technology the focus on the row
chosen: Up and Down are read as they move the choice, and focusing a row
chooses it. A screen reader moving out of view asks the list to scroll
there, which builds the rows it reaches. A list of rows of cells, as a
spreadsheet's, is a [grid](accessibility.md#grids) with
`Role(ui.RoleGrid)`: its rows are then rows of a table.

For rows in columns, see [Table](table.md); for a tree, [Outline](outline.md).
