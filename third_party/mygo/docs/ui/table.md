# Table

<!-- preview table 310 -->

`ui.Table` puts a [list](list.md)'s virtualized rows in columns under a header
of `ui.TableColumn`s. Only the rows in view are made; the user resizes and
moves the columns by their headers, and sorts the rows by clicking them.

```go
cols := []ui.TableColumn{
	{Title: "Name", Sortable: true, MinWidth: 140},
	{Title: "Kind", Width: 140, Sortable: true},
	{Title: "Size", Width: 90, Align: s.End, Sortable: true},
}

order := ui.NewSignal(ui.SortOrder{Column: "Name"})
chosen := ui.NewSignal(0)
sorted := ui.NewMemoFunc(func() []File {
	return sortFiles(files.Get(), order.Get())
}, nil)

ui.Table(sorted, func(f File) int { return f.ID }, cols, func(f File, col int) {
	switch col {
	case 0:
		ui.Text(f.Name).Style(s.NoWrap(true))
	case 1:
		ui.Text(f.Kind).Style(s.NoWrap(true))
	case 2:
		ui.Text(f.Size)
	}
}).Sort(order).Select(chosen).RowLabel(func(f File) string { return f.Name }).
	OnActivate(openFile).Label("Files")
```

`items` is a slice, or a signal, memo, or function returning one. `key` returns
a unique comparable key for each item, and `cell(item, col)` builds the content
of column `col` for that row.

## Columns

Each `ui.TableColumn` sets:

- `Title` — the header text;
- `ID` — the identifier written to `ui.SortOrder.Column` (`Title` when empty);
- `Width` — fixed width in DIPs, or `0` to share the remaining width with
  other zero-width columns (each at least `60` DIPs, or its `MinWidth`);
- `MinWidth`, `MaxWidth` — the least and the most the user resizes it to
  (`MaxWidth` 0 for no limit; resized columns stay at least `16` DIPs wide);
- `Align` — cell and header alignment: `s.Start` (default), `s.Center`, or
  `s.End`;
- `Sortable` — allows clicking the header to sort by this column;
- `Fixed` — keeps the column where it is and as wide as it is;
- `Frozen` — pins it at the start while the others scroll sideways (below);
- `RowHeader` — a column of row headers, as a spreadsheet's row numbers
  (below).

## Arranging columns

The user arranges the columns, as in Finder:

- **Resizing.** Dragging the end edge of a column's header (the right edge,
  the left one right to left) resizes the column, between its `MinWidth`
  and `MaxWidth`, and a double click there fits it to its cells. The
  columns before it that share the room left keep their widths, for the
  edge to follow the pointer.
- **Moving.** Dragging a header moves its column among the others; it
  takes a neighbour's place once past its middle, and is drawn above the
  headers it goes over.
- **Scrolling sideways.** Columns wider than the table scroll sideways
  (the wheel sideways, or with Shift), the header with them.
- **Fixed columns.** A `Fixed` column stays where it is, as wide as it is.
- **Frozen columns.** A `Frozen` column stays at the start of the table (on
  the right, right to left) while the others scroll sideways beside it. It
  is not `Fixed`: the user still moves and resizes it. Only the columns
  from the first in a run are pinned, each with a `Width` (or one the user
  gave it), and the pinned ones follow the order of the columns. Give them
  room: the columns that scroll show only in what they leave.

`Columns(layout)` keeps the order and the widths in a
`*ui.Signal[ui.TableLayout]`, by the columns' `ID`s (their titles by
default): set it from saved settings to restore them, and save it as it
changes. It changes once per gesture, as the user lets go of a header or an
edge with the order or a width new, or a double click fits a column.
Columns it does not name keep their place and width.

```go
saved := ui.NewSignalFunc(prefs.Columns, ui.TableLayout.Equal)
ui.Effect(func() { prefs.SaveColumns(saved.Get()) })
ui.Table(files, File.Key, cols, fileCell).Columns(saved)
```

`VirtualColumns()` makes each row build only the cells of the columns in
view, and half the table's width of them on both sides, as the table builds
only the rows in view; the others are blocks as wide as they are, so that
it scrolls as with all of them. It needs a `Width` for every column, else
the table builds them all. The headers are built whole, and the cell
builder is not called for a column out of view.

## Sorting

Pass a `*ui.Signal[ui.SortOrder]` to `Sort(order)`. Clicking a `Sortable`
column header sets `order` to that column's `ID` ascending (`Descending:
false`); clicking it again flips `Descending`. The header shows an arrow
pointing up or down and reports the sort state to assistive technology.
Sortable headers are reached with Tab too, Enter or Space sorting by them.

The table renders items in the order given: derive the sorted slice in a
`ui.NewMemoFunc` that reads `order`, as shown above. Because rows are keyed,
selection follows items as their order changes.

To sort by several columns, pass a `*ui.Signal[[]ui.SortOrder]` to
`SortBy(by)`, the first column first. A click sorts by a column alone, or
reverses it; a Cmd-click (Finder's way) or a Shift-click (web grids') adds
the column after the others, ascending, then reverses it, then takes it
out. The headers number their arrows when several columns sort. With
`Sort` set too, it holds the first of them.

```go
by := ui.NewSignalFunc([]ui.SortOrder{{Column: "Kind"}, {Column: "Name"}}, nil)
sorted := ui.NewMemoFunc(func() []File {
	out := slices.Clone(files.Get())
	slices.SortStableFunc(out, func(a, b File) int {
		for _, o := range by.Get() {
			if d := compareBy(a, b, o.Column); d != 0 {
				if o.Descending {
					return -d
				}
				return d
			}
		}
		return 0
	})
	return out
}, nil)

ui.Table(sorted, File.Key, cols, fileCell).SortBy(by)
```

For a table of your own, `Element.Sort(dir)` tells assistive technology
how a column header's column sorts the rows: `ui.SortAscending`,
`ui.SortDescending`, `ui.SortOther` or `ui.SortNone`.

## Header cells

`HeaderCell(fn)` adds to each column's header, after its title and its sort
arrow, with `fn(cell, col)`: a filter button or a badge. It may give the
cell a tooltip of its own.

```go
ui.Table(files, File.Key, cols, fileCell).HeaderCell(func(cell ui.Element, col int) {
	cell.Tooltip(columnTypes[col])
})
```

## Menus

`HeaderMenu(fill)` gives the headers a context menu, which `fill(m, col)`
fills as it opens; `CellMenu(fill)` gives the cells one, filled by
`fill(m, item, col)`. A right-click on a row that is not chosen chooses it,
alone, in a table choosing several rows (`SelectMany`), for the menu to act
on the rows chosen, as Finder does; `MenuKeepsSelection()` leaves the rows
chosen as they are. Choosing one row (`Select`), a right-click chooses
nothing.

```go
ui.Table(files, File.Key, cols, fileCell).SelectMany(chosen).
	HeaderMenu(func(m *ui.Menu, col int) {
		m.Item("Hide " + cols[col].Title).OnClick(func() { hide(col) })
	}).
	CellMenu(func(m *ui.Menu, f File, col int) {
		m.Item("Move to Trash").OnClick(func() { trash(chosen.PeekKeys()) })
	})
```

## Rows, selection, and scrolling

Rows are as high as the header by default: 8 units of the theme's
`Spacing`, `32` DIPs at the default 4, so a compact theme of 3 makes
both `24`. `RowHeight(h)` sets another fixed height, with each cell's
content in the middle, as a denser table of a log; `0` measures each row
to its tallest cell, at least the header's height.

Chosen and hovered rows are square from edge to edge, as in Finder's list
view; `RoundRows()` rounds their corners, for a table in a sidebar or a
card. `Header(fn)` says which items head sections, as a list's: their rows
span every column, built as column 0, and the header of the section at the
top stays there while its rows scroll under it.

- `Select(sel)` chooses one row by key (`*ui.Signal[K]`).
- `SelectMany(set)` chooses several rows by key (`*ui.Set[K]`).
- `OnActivate(fn)` runs `fn(item)` on a double click or Enter.
- `RowLabel(fn)` names rows for type-ahead selection and assistive technology.
- `DragSelect()`, `Reorder(move)`, `DragRows(fn)` and `DragLabel(fn)` drag
  over, move and drag out rows as a [list](list.md)'s do.
- `table.Rows` is the underlying `*ui.ListElement[T, K]`, for `ScrollTo`,
  `ScrollBy`, and `Visible`.

## Choosing cells

With `SelectMany`, `CellSelect(cells)` makes the table choose a block of
cells, as a spreadsheet does: the rows chosen, times the columns from
`Anchor` to `Cursor` of the `*ui.Signal[ui.ColumnRange]` in the order shown
(`All` for every column). It is one block: separate ranges of cells are not
chosen.

- **Clicks.** A click on a cell chooses its row and its column; a
  Shift-click extends the rows and the columns to it; a Cmd-click
  (Ctrl-click on Linux and Windows) adds its row or takes it out and keeps
  the columns.
- **Dragging** over cells chooses those it goes over, and scrolls the table
  near its top and bottom, and sideways near the sides of the columns that
  scroll.
- **Keys.** Left and Right move `Cursor`, Shift with them extends the
  columns; the keys that move the rows leave one column unless with Shift;
  Cmd+A chooses every row and every column. Right to left, Left goes to the
  column on the left of the screen.
- **Right-click.** On a cell outside the block, it chooses that cell before
  the context menu opens; inside, the block stays.
- **Row headers.** A `RowHeader` column chooses whole rows: a click or a
  drag on its cells chooses rows with every column, and a click on its
  header every row. It does not sort.

The cells of the block show as a chosen row does, in the accent with the
accent's text color while the table has the focus and in gray otherwise,
and the cell at `Cursor` has a border while the table has the focus. A cell
holding the focus, as an editor in it, shows as it is.
`CellSelected(key, col)` tells whether a cell is chosen, for a binding
styling what it holds; `SelectedColumns()` returns the block's column IDs
in the order shown, and `SelectColumns(from, to)` chooses every row and a
range of columns, for the app's own commands.

`CellsStyle(st)` paints the block in colors of its own rather than the
accent: `Cell` fills the block's cells, `CellText` colors their text, `Row`
fills the rest of the rows chosen, and `Stripe` every other row. A zero
color paints none.

```go
cols := []ui.TableColumn{
	{Title: "#", RowHeader: true, Width: 48, Fixed: true, Frozen: true},
	{Title: "Name", Width: 200}, {Title: "Size", Width: 90},
}
rows, cells := ui.NewSet[int](), ui.NewSignal(ui.ColumnRange{})
ui.Table(sheet, Line.Key, cols, lineCell).SelectMany(rows).CellSelect(cells).
	CellsStyle(ui.CellsStyle{
		Cell:     s.Palette.Accent,
		CellText: s.Palette.AccentText,
		Row:      s.Palette.Accent.Alpha(0.12),
		Stripe:   s.Palette.Text.Alpha(0.04),
	})
```

### Editing cells

Cells holding an [EditableText](editable-text.md) edit in place: F2, and
Return on macOS, edit the text of the cell at `Cursor`, keeping it.
`TypeToEdit()` has text typed while the table has the focus edit that cell
too, as a spreadsheet does: the first character replaces the cell's text,
and editing goes on in the cell, with input methods composing there. Letters
then no longer choose a row by its first letters (`RowLabel`).
`EditChosen()` starts editing the cell from the app's own gestures, as a
double click:

```go
var grid *ui.TableElement[int, int]
grid = ui.Table(sheet, Line.Key, cols, func(i, col int) {
	ui.EditableText(sheet[i].Cells[col])
}).SelectMany(rows).CellSelect(cells).TypeToEdit().
	OnActivate(func(int) { grid.EditChosen() })
```

## Accessibility

Assistive technology sees a table (`RoleTable`) named by `Label`, with column
headers (`RoleColumnHeader`) reporting ascending or descending sort state,
rows (`RoleRow`) named by `RowLabel` or their text with position and count,
and cells (`RoleCell`, or `RoleRowHeader` in a `RowHeader` column), each
with its place among all the columns, made or not. With `CellSelect`, the
cells of the block say they are chosen. Outlines in columns are an
[`OutlineTable`](outline.md).
