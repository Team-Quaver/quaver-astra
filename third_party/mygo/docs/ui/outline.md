# Outline

<!-- preview outline 320 -->

In MyGo 1.0, [`ui.Tree`](tree.md) is the outline: items at the top, and below
each item expanded its children, indented, with an arrow that opens and closes
it, as AppKit's outline view and Finder's list view. It is a virtualized
[list](list.md), making only the rows in view, so trees of thousands of items
open stay fast. `ui.OutlineTable` is the same tree in a [table](table.md)'s
columns.

```go
type Entry struct {
	Path string
	Kids []*Entry
}

chosen := ui.NewSignal("")
open := ui.NewSet("src")

ui.Tree(roots,
	func(e *Entry) string { return e.Path },
	func(e *Entry) []*Entry { return e.Kids },
	func(e *Entry, r ui.TreeRow) {
		ui.Text(path.Base(e.Path)).Style(s.NoWrap(true))
	},
).RowHeight(26).Select(chosen).Expanded(open).
	RowLabel(func(e *Entry) string { return path.Base(e.Path) }).
	Label("Outline")
```

Set `RowHeight` when every row shares a height to avoid measuring rows as the
user scrolls. Which branches are open is the `*ui.Set[K]` passed to `Expanded`
(`open.Add`, `open.Delete`, `open.Toggle`, `open.Replace`); the items are
walked again as it, the roots or a signal `children` reads change.

## Opening and closing

- A click on an item's arrow opens or closes it; Option-click (Alt-click)
  opens or closes all inside it too.
- While the outline has the focus, Right opens the item chosen or goes to its
  first child, and Left closes it or goes to its parent; with Option on macOS
  and Shift elsewhere, as in GTK, they open and close all inside.
- Closing an item whose child was chosen chooses the item.

`Indent` sets how far each level is indented, 16 DIPs by default.

## Rows of your own

`Prefix` makes the start of each row in place of the indentation and the
arrow, for rows of a look of your own, as a JSON viewer's or a file tree's
with lines along its levels: its `TreeRow` says how deep the row's item is
(`Depth`), whether it has children (`HasChildren`) and whether they show
(`Expanded`), and `Arrow` makes the box that opens and closes it, as the
tree's arrow does, which you size and draw. The rows then have neither a gap
nor padding at their start, and center what they hold; the keys, the choice
and assistive technology are the tree's.

```go
tree.Prefix(func(r ui.TreeRow) {
	ui.Box().Style(s.Width(16*float32(r.Depth())), s.NoShrink(true))
	r.Arrow().Style(s.Width(20), s.Height(28), s.NoShrink(true)).Children(func() {
		if r.HasChildren() {
			ui.Text(func() string {
				if r.Expanded() {
					return "−"
				}
				return "+"
			})
		}
	})
})
```

## In columns

`ui.OutlineTable` is the same in a [table](table.md)'s columns, the first of
which shows the arrows, indented as the items are deep, before what the cell
function makes: the columns are a table's, which the user resizes and, with
`Sort`, sorts (sort the roots and the children as the order says).

```go
cols := []ui.TableColumn{{Title: "Name", Sortable: true}, {Title: "Size", Width: 90, Align: s.End}}
ui.OutlineTable(roots, key, children, cols, func(e *Entry, col int) {
	switch col {
	case 0:
		ui.Text(path.Base(e.Path))
	case 1:
		ui.Text(e.Size())
	}
}).Select(chosen).Expanded(open).Sort(order)
```

## Accessibility

Assistive technology sees a tree, or a table, whose rows are tree items that
say their level, their place among their siblings, whether they open and
whether they are open; it opens and closes them as the arrows do, without
choosing them.
