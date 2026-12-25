# List

<!-- preview list 290 -->

`ui.List` shows rows of a collection of any length: it makes only the rows in
view, and a couple beyond each edge, so a list of millions of rows costs as
much as one of a hundred.

```go
chosen := ui.NewSignal(0)

ui.List(files, func(f File) int { return f.ID }, func(f File, r ui.ListRow) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(4, 8)).Children(func() {
		ui.Text(f.Name).Style(s.NoWrap(true), s.Grow(1))
		ui.Text(f.Size).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
}).Select(chosen).RowLabel(func(f File) string { return f.Name }).
	OnActivate(openFile).Label("Files").Style(s.Grow(1))
```

`items` is a slice, or a `*ui.Signal[[]T]`, `*ui.Memo[[]T]`, or `func() []T`
that the list follows. `key` returns a unique comparable key for each item,
and `row` makes the content of a row once while it shows. When the items
change, rows for keys that stay are kept; a row whose item changed under its
key is made anew (as [`ui.For`](views.md#structure-that-changes) does). Keep
fields of an item that change independently in signals of their own.

Each row receives a `ui.ListRow` with:

- `r.Index()` — the item's current index (a binding reading it follows it as
  items come and go above it);
- `r.Selected()` — whether the row is chosen (a binding reading it follows
  only that row);
- `r.Focused()` — whether the keys are on the row while the list has the
  keyboard focus, for a row that draws its own focus ring: the row the arrow
  keys move from, which is the chosen row with `Select` and any row with
  `SelectMany`; a list choosing no rows has none (a binding reading it
  follows it);
- `r.Element()` — the row's element, to attach handlers such as `ContextMenu`
  or a `Label`.

## Sizing and layout

A list is as high as its rows, and scrolls vertically where its parent has
less room: give it `s.Grow(1)` to fill the room its parent leaves, or
`s.Height`. Give it a parent that bounds its height, not a `ScrollView`, where
it would expand to all its rows up to 4,096.

- `RowHeight(h)` gives every row a fixed height `h` in DIPs, skipping
  measurement — the cheapest option for lists of millions of rows.
- `EstimatedRowHeight(h)` hints the height of unmeasured variable-height rows
  until some are measured.
- `Overscan(n)` sets how many rows to keep built beyond each edge of the view
  (`2` by default).
- `MadeWhileShown(fn)` builds the rows of the items for which `fn` reports
  true only while they show inside the scroll containers and clips around the
  list, or are within a screen of it: costly rows of a list as tall as its
  rows in a page that scrolls as a whole, as the blocks of a rich text editor
  as tall as its text. Out of view such a row keeps the height it had when
  last built (or that of those built).
- `RowStyle(attr)` merges an attribute (several with `s.Of`) over the list's
  default row style. As before 1.0, a row is a plain box as wide as the
  list, stacking what the row function makes, without padding, and the list
  has none: lay a row's parts out in a `ui.Row()` of their own, or style all
  rows here, as `.RowStyle(s.Of(s.Direction(s.Horizontal), s.Padding(4, 8)))`.
  Set it before the list shows; chosen rows merge the selection style over
  it.

To show an empty state when there are no items, switch with `ui.Show`:

```go
ui.Show(func() bool { return len(results.Get()) == 0 }, func() {
	ui.Text("No results").Style(s.TextColor(s.Palette.TextMuted), s.Padding(12))
}, func() {
	ui.List(results, func(r Result) int { return r.ID }, func(r Result, _ ui.ListRow) {
		ui.Text(r.Title)
	})
})
```

Or give it to the list with `Children`, as before 1.0: what the list holds
besides its rows shows, in its flow, only while it has no items. An
absolute child (`s.Position(s.Absolute)`) lies over the rows, as in any
box.

```go
ui.List(results, key, row).Children(func() {
	ui.Text("No results").Style(s.TextColor(s.Palette.TextMuted))
})
```

## Selection and keyboard

A list choosing rows (`Select`, `SelectMany`) is one stop of Tab, with a focus
ring; a list choosing none takes no focus.

Its rows take presses only when the list does something with them: chooses
rows (`Select`, `SelectMany`), activates them (`OnActivate`), or drags them
(`Reorder`, `DragSelect`, `DragRows`). Otherwise a press on a row goes to
what is around it, as the list's own `OnPointer`, as before 1.0.

- `Select(sel)` lets a click, or Up, Down, Home, and End (plus Page Up and
  Page Down off macOS, where they scroll) while focused, choose a row. `sel`
  is a `*ui.Signal[K]` holding the chosen key; setting a key that no item has
  chooses none.
- `SelectMany(set)` lets the user choose several rows, stored by key in a
  `*ui.Set[K]` (made with `ui.NewSet`). A click chooses one, Cmd-click
  (Ctrl-click on Linux and Windows) toggles a row, Shift-click or Shift with
  the arrows extends the selection, and Cmd+A chooses all. On Linux and
  Windows, Ctrl with the arrows moves without choosing and Ctrl+Space toggles
  the row there. With `Select` set too, `sel` holds the anchor/lead key.
  `list.ExtendTo(i)` chooses the rows from the one Shift extends from to
  row `i`, as a Shift-click on it does, for keys of the app's own.
- `OnActivate(fn)` runs `fn(item)` on a double click or when Enter is pressed
  on the chosen row.
- `RowLabel(fn)` names items for assistive technology and enables type-ahead
  selection while the list has the focus. A row's name follows the signals
  `fn` reads; a row the row function names with `Label` keeps that name,
  and `fn` still serves type-ahead.
- `DragSelect()` lets a drag over the rows choose them, with `SelectMany`:
  those from the row pressed to the one under the pointer, besides the rows
  chosen when Cmd (Ctrl on Linux and Windows) was held as it began. Held
  near the list's top or bottom, or past them, the drag scrolls the list.
  `list.DragSelecting()` reports whether one goes on, to put off work that
  follows the choice until it ends.
- A right-click opening a row's context menu (`r.Element().ContextMenu`)
  chooses the row, alone, when several may be chosen and it is not among
  them, for the menu to act on the rows chosen; `MenuKeepsSelection()`
  leaves them as they are. Choosing one row (`Select` alone), a right-click
  chooses nothing.
- `Toggles()`, with `SelectMany`, makes a click on a row take it into the
  choice or out of it, as a Cmd-click does, with no key held: rows with
  check boxes. `ToggleAt(fn)` does so only where `fn(item, at)` reports
  true, `at` being where the click is in the row's box: on a check box at
  the row's start, while a click past it chooses the row alone. Shift-clicks
  still extend.
- A row made a group (`r.Element().Group()`) shows its cells'
  `s.GroupPressed` looks while it is pressed, and the press still goes to
  the row, which chooses it.

Files chosen by ID and deleted:

```go
files := ui.NewSignalFunc(initialFiles, nil)
chosen := ui.NewSet[int]()

ui.List(files, func(f File) int { return f.ID }, func(f File, _ ui.ListRow) {
	ui.Text(f.Name).Style(s.NoWrap(true))
}).SelectMany(chosen).RowLabel(func(f File) string { return f.Name }).Label("Files")

ui.Button(func() string { return fmt.Sprintf("Delete %d", chosen.Len()) }).
	Disabled(func() bool { return chosen.Len() == 0 }).
	OnClick(func() {
		files.Set(slices.DeleteFunc(slices.Clone(files.Peek()), func(f File) bool {
			return chosen.PeekHas(f.ID)
		}))
		chosen.Clear()
	})
```

Chosen rows show in `s.Palette.Accent` with `s.Palette.AccentText` while the
list has the keyboard focus, and in `s.Palette.SurfacePressed` otherwise.

## Scrolling

`ui.List` returns `*ui.ListElement[T, K]`. Keep it in a variable to scroll or
inspect what is in view:

- `list.ScrollTo(i, align)` scrolls to show row `i` at `s.Start` (top),
  `s.Center` (middle), `s.End` (bottom), or `0` (as little as shows it whole).
  Given an `Animation`, as `list.ScrollTo(i, align, ui.Smooth)`, it glides
  there, and lands on the item that was at row `i` even as rows come or go
  on the way; the wheel, or the app scrolling at once (`ScrollTo` without
  one, `ScrollBy`, `ScrollToEnd`, `Reveal`), stops it.
- `list.Reveal(i, y, h)` scrolls as little as shows the band `[y, y+h]` inside
  row `i` (such as a caret in a tall row).
- `list.ScrollBy(dy)` scrolls by `dy` DIPs (positive down) and reports whether
  the list moved.
- `list.Visible()` returns `(first, last)`, the half-open range `[first, last)`
  of rows shown in the last frame.
- `list.ContentHeight()` returns the height of all rows with their gaps, as
  the last layout found it (rows not yet shown estimated), to size the list
  to its rows.
- `list.Keep(rows)` makes and keeps the rows of the indexes `rows` returns
  whether they are in view or not, as a row playing a video keeps its
  state while the list scrolls away. It is asked at each layout, so keep
  the indexes rather than searching the items each time.

As its items change, a list keeps the item at its top where it is, so
that rows added or removed above it, as older messages loading, leave the
rows in view in place. `KeepOffset(v)` keeps it at its offset instead
while `v` (a bool, or a function, signal or memo of one) is true: for rows
sorted again as they change, as a process monitor's, or for a list of the
newest first, kept at its top as new items come above it while it shows
its top. The rows' state, the choice and the row Shift chooses from still
follow their items. `Table` and `OutlineTable` have it too.

```go
atTop := ui.NewSignal(true) // set from list.Visible() as the user scrolls
ui.List(entries, func(e Entry) int { return e.ID }, entryRow).KeepOffset(atTop)
```

## Following the end

`FollowEnd()` starts the list at its end and keeps the end in view as rows
come or grow while it shows it, as a chat or a log does. Scrolling away
from the end stops following it, and scrolling back to it follows again.
`FollowAnimation(a)` glides to the end as rows come or grow in view
instead of jumping there, as `a` says (`ui.Smooth`, a spring or a curve):
a glide on its way goes on from where it is as more comes, the user
scrolling stops it, and rows loading above (older messages), or growing
above the view, neither move the rows in view nor start one. Where the
desktop asks for less motion the end shows at once.

- `list.AtEnd()` reports whether the list showed its end in its last
  frame; a binding reading it follows it.
- `list.ScrollToEnd()` scrolls to the end as the rows are next placed, rows
  added after the call (in the same handler) included; a list with
  `FollowEnd` follows it again.
- `list.HoldPlace()` keeps the list where it is in its next layout rather
  than following the end, as a fold opening in the last message does, for
  the line clicked to stay under the pointer; it follows again once it
  shows the end.

```go
var list *ui.ListElement[Message, int]
list = ui.List(messages, func(m Message) int { return m.ID }, messageRow).
	FollowEnd().FollowAnimation(ui.Smooth)

ui.Button("Jump to latest").Disabled(list.AtEnd).OnClick(list.ScrollToEnd)
```

## Section headers

`Header(fn)` says which items head sections: the header of the section at
the top of the list stays there while the rows of its section scroll under
it, until the next header pushes it away, as the days of a chat or the
letters of contacts. Give header rows a background, as they paint over
the rows under them. Headers are not chosen: clicks pass them, and the
keys move over them.

```go
ui.List(items, Item.Key, itemRow).
	Header(func(it Item) bool { return it.IsDay })
```

## Moving rows

`MoveAnimation(a)` makes the rows in view glide to their places as the items
change, rather than jump there: a row whose place changed, as rows came, went
or moved above it, shows where it showed and goes on from there. Scrolling is
not animated.

`Reorder(move)` lets the user drag rows to another place: the rows chosen
when the row dragged is one of them, else that row. A line shows where they
would go, a badge counts several, and the list scrolls while the pointer is
near its top or bottom. `move` gets the rows' indexes, in order, and the index
of the row they go before (the number of items for the end); `ui.MoveItems`
moves the items so. With `SelectMany`, a press on a row chosen among several
chooses it alone as it is released, so that dragging them keeps them:

```go
ui.List(tasks, Task.Key, taskRow).
	SelectMany(chosen).
	MoveAnimation(ui.Snappy).
	Reorder(func(rows []int, to int) {
		tasks.Set(ui.MoveItems(tasks.Peek(), rows, to))
	})
```

## Rows wider than the list

`RowWidth(w)` makes the rows at least `w` DIPs wide (a number, or a
signal or function of one), as the columns of a table ask: where they are
wider than the list, it scrolls sideways too (the wheel sideways, or with
Shift), and where they are not, they grow to its width. A header above the
rows goes with them through `ScrollWith(el)`: give it `s.Overflow(s.Clip)`,
so that what scrolls out of it does not show. `ScrollX()` says how far the
rows scrolled. `ui.Table` does this for its columns.

```go
head := ui.Row().Style(s.Overflow(s.Clip)).Children(titles)
ui.List(files, File.Key, fileRow).RowWidth(columnsWidth).ScrollWith(head)
```

## Loading more

A list paging in a long collection, from a database or the network, loads
the next page in `EndReached(fn)`: the list calls it once the user's
scrolling (the wheel, a touchpad, the scroll bar, the keys, a drag) brought
the rows in view within `NearEnd(n)` rows of the end (0, the default, for
the last row alone). Start the load off the UI thread: the rows loaded
show as they come.

```go
ui.List(chats, Chat.Key, chatRow).NearEnd(20).EndReached(func(last int) {
	if more.Peek() && !loading.Peek() {
		loading.Set(true)
		go loadPage(len(chats.Peek())) // sets chats with the page added
	}
})
```

It is called as the rows in view come near the end, not again while they
stay there. Once they left it, or the rows changed in number, as when a
page was added, the user's next scroll near the end calls it again: a page
arriving does not call it by itself, so a list never loads page after page
on its own. `ScrollTo`, `ScrollBy`, `ScrollToEnd`, the list showing first,
being resized and rows sorted again do not call it. A list whose first
page does not fill it cannot be scrolled, so load a first page taller than
the list.

## Selection colors

`SelectionColor(c)` fills the rows chosen with `c` in place of the accent,
as a quiet gray in a file tree beside an editor: with or without the focus,
and in a window not drawn as active. Their text keeps the theme's `Text`,
unless `SelectionTextColor(c)` says otherwise; alone, `SelectionTextColor`
colors the text of the rows chosen on the accent.

```go
ui.List(files, File.Key, fileRow).Select(chosen).
	SelectionColor(s.Palette.SurfacePressed)
```

Without the focus, chosen rows show in gray, so that of two lists the one
the keys move stands out. `KeepAccent()` keeps them in the accent, for a
list whose keys another control takes, as the results under a launcher's
search field.

`KeepFocus()` goes further: the list chooses its rows without ever taking
the focus, as the options under a combo box's or a command palette's
field. A press on a row chooses it and leaves the field typing, as does a
press between the rows; Tab passes the list; and neither it nor its rows
are focusable to assistive technology. The field moves the choice with
its own keys, through the list's `Select` signal, and points assistive
technology at the row chosen (`ActiveDescendant`):

```go
ui.List(matches, Cmd.Key, cmdRow).Select(chosen).KeepFocus()
```

## Dragging rows out

`DragRows(fn)` lets the user drag rows out of the list, to drop them
elsewhere: the rows chosen, when the row dragged is one of them, else that
row, drag the value `fn` returns, which `OnDrop` and `OnDragOver` take as
they take any value dragged. The list itself takes nothing and shows no
line between its rows, so a target inside it, as a folder in a list of
files, or one around it, gets the value wherever the pointer is. Return nil
for rows that do not drag. A list cannot both `Reorder` and `DragRows`.

```go
ui.List(files, File.Key, func(f File, r ui.ListRow) {
	ui.Text(f.Name)
	if f.Dir {
		r.Element().OnDrop(func(paths []string, _ ui.Point) { move(paths, f) })
	}
}).SelectMany(chosen).DragRows(func(rows []int) any {
	return pathsOf(rows) // []string
})
```

A copy of the row follows the pointer, and covers the row it is over. With
`DragLabel(fn)`, a label naming what is dragged follows below and to the
right of the pointer instead, leaving the row it would drop on readable, as
in a tree of folders. Several rows dragged show their number on its
corner. Return "" for rows that keep the copy. The label shows while the
rows are dragged within the window; a drag leaving it with data shows the
system's drag image. See [drag and drop](drag-and-drop.md).

## Accessibility

Assistive technology sees a list (`RoleList`), named by `Label`, of list items
(`RoleListItem`) named by `RowLabel` or their text, each reporting its
position and the total count (`posInSet`, `setSize`) even though only the
visible rows are built. With `SelectMany`, the list reports multiselectable
state.

For rows in columns, see [Table](table.md); for a tree, [Tree](tree.md).
