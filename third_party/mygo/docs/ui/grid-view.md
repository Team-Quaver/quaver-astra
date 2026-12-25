# Grid view

<!-- preview grid-view 310 -->

`ui.GridView` shows items in a grid, as Photos' library and Finder's icon
view: as many columns as fit cells at least as wide as asked, sharing the
width left, in rows made only as they show, so grids of millions of items are
as fast as small ones.

```go
chosen := ui.NewSignal(photos.Peek()[0].ID)

ui.GridView(photos, func(p Photo) int { return p.ID }, func(p Photo, r ui.ListRow) {
	ui.Image(p.Thumb).Fit(ui.Contain).Style(s.Grow(1), s.AlignSelf(s.Stretch))
	ui.Text(p.Name).Style(s.NoWrap(true), s.FontSize(12))
}).CellSize(140, 120).Select(chosen).ItemLabel(func(p Photo) string { return p.Name }).
	Label("Photos").Style(s.Grow(1), s.Gap(8))
```

`items` is a slice, or a signal, memo, or function returning one. `key` returns
a unique comparable key for each item, and `cell` builds each item's content
receiving the item and a `ui.ListRow` (`r.Index()`, `r.Selected()`,
`r.Focused()`, `r.Element()`).

## Sizing and scrolling

- `CellSize(minWidth, height)` sets the minimum cell width and fixed row
  height in DIPs (both default to `120`). Columns refit as the grid resizes,
  keeping the first visible item in view.
- `Style` sets `s.Gap` between cells, `s.Padding`, `s.Grow`, or a fixed `s.Height`.
  Give a grid view a bounded parent (not a `ScrollView`, where it expands to
  its rows up to 4,096).
- `ScrollTo(i, align)` scrolls to show item `i` at `s.Start`, `s.Center`,
  `s.End`, or `0` (as little as shows it whole).

## Selection and keyboard

- `Select(sel)` lets a click or the arrow keys (in all four directions), Home,
  and End (plus Page Up and Page Down off macOS) choose one item, stored by
  key in `*ui.Signal[K]`.
- `SelectMany(set)` lets the user choose several items in a `*ui.Set[K]` (made
  with `ui.NewSet`): Cmd-click (Ctrl-click on Linux and Windows) toggles an
  item, Shift-click and Shift with the arrows extend the selection, and Cmd+A
  selects all.
- `OnActivate(fn)` runs `fn(item)` on a double click or Enter on the chosen
  item.
- `ItemLabel(fn)` names each cell for assistive technology and enables
  type-ahead selection while the grid has the focus.

## Reordering

`Reorder(move)` lets the user drag items to another place in the grid: the
items chosen, when the item dragged is one of them, else that item. `move`
gets their indexes, in order, and the index of the item they go before (the
number of items for the end); `ui.MoveItems` moves the items so. As they are
dragged, a copy of the cell follows the pointer, a badge counts several, a
line beside a cell shows where they would go, and the grid scrolls while the
pointer is near its top or bottom. With `SelectMany`, a press on an item
chosen among several chooses it alone as it is released, so that dragging
them keeps them.

```go
ui.GridView(photos, Photo.Key, photoCell).SelectMany(chosen).
	Reorder(func(items []int, to int) {
		photos.Set(ui.MoveItems(photos.Peek(), items, to))
	})
```

Right to left, the items fill the rows from the right, and Left moves to
the next item.

## Accessibility

Assistive technology sees a list (`RoleList`) of items (`RoleListItem`), each
named by `ItemLabel` (or its text) and reporting its position among all items,
whether built or not.
