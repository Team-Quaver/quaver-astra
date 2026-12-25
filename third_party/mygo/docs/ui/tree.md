# Tree

<!-- preview tree 280 -->

`ui.Tree` shows a hierarchy of items that expand and collapse. It is backed by
a virtualized [list](list.md), so only the rows in view are made — trees of a
million items are as fast as small ones.

```go
type Node struct {
	Path string
	Kids []*Node
}

chosen := ui.NewSignal("src/main.go")
open := ui.NewSet("src")

ui.Tree(roots,
	func(n *Node) string { return n.Path },
	func(n *Node) []*Node { return n.Kids },
	func(n *Node, r ui.TreeRow) {
		ui.Text(path.Base(n.Path)).Style(s.NoWrap(true))
	},
).Select(chosen).Expanded(open).
	RowLabel(func(n *Node) string { return path.Base(n.Path) }).
	Label("Files")
```

- `roots` is a slice, or a signal, memo, or function returning the top-level
  items.
- `key` returns a unique comparable key for each item.
- `children` returns an item's children, or `nil` for a leaf.
- `row` makes the content of each item's row after its indentation and
  disclosure arrow. It receives the item and a `ui.TreeRow`.

## TreeRow

`ui.TreeRow` embeds `ui.ListRow` (`Index()`, `Selected()`, `Focused()`, `Element()`) and
adds:

- `r.Depth()` — nesting depth, `0` for root items;
- `r.Expanded()` — whether the item currently shows its children (a binding
  reading it follows that item);
- `r.HasChildren()` — whether the item has children;
- `r.Toggle()` — expands or collapses the item;
- `r.Arrow()` — in a `Prefix`, makes the box that expands and collapses the
  item ([rows of your own](outline.md#rows-of-your-own)).

## Expansion, selection, and scrolling

- `Expanded(set)` binds the open items to a `*ui.Set[K]` (made with
  `ui.NewSet`), so the app can read or change which branches are open. Without
  it, the tree keeps an internal set of its own.
- `Select(sel)` chooses one item by key (`*ui.Signal[K]`).
- `SelectMany(set)` chooses several items by key (`*ui.Set[K]`).
- `OnActivate(fn)` runs `fn(item)` on a double click or Enter.
- `RowLabel(fn)` names items for type-ahead selection and assistive technology.
- `RowHeight(h)` sets a fixed row height in DIPs, skipping per-row
  measurement.
- `MoveAnimation(a)` makes the rows below an item glide as it opens and
  closes; `RowStyle(s)` styles the rows over the tree's own look (with
  `Prefix`, set in either order), with `s.Enter` and `s.Exit` in it for
  the rows that come and go. `EstimatedRowHeight(h)` and `Overscan(n)` are a
  [list](list.md)'s. All of these return the tree, so a chain goes on.
- Because `*ui.TreeElement[T, K]` embeds `*ui.ListElement`, `ScrollTo`,
  `ScrollBy`, and `Visible` work directly on it; other list methods do
  too, but return the list, so call them last in a chain.

## Keyboard

A tree choosing items (`Select`, `SelectMany`) is one stop of Tab. While
focused:

- **Up** and **Down** move the selection; **Home** and **End** jump to the
  first and last visible items (plus **Page Up** and **Page Down** off macOS).
- **Right** expands the chosen branch, or moves to its first child if already
  open.
- **Left** collapses the chosen branch if open, or moves to its parent;
  collapsing a branch with the item chosen inside it chooses the branch.
- With **Option** on macOS, **Shift** elsewhere, **Right** and **Left**
  expand and collapse all inside the chosen branch.
- **Enter** activates the chosen item (`OnActivate`).
- Typing letters jumps to the matching item when `RowLabel` is set.

## Outlines

Option-click (Alt-click) on an arrow, and Right and Left with Option on
macOS and Shift elsewhere, open and close all inside an item; `Indent` and
`Prefix` change the start of the rows, and `ui.OutlineTable` shows a tree in a
table's columns: see [Outline](outline.md).

## Headless

`ui.TreeBase` takes the same arguments as `Tree` and has its keys, choice
and roles, without the look, the indentation or the arrow: `row` makes
the whole row, from the `TreeRow`'s `Depth`, `HasChildren`, `Expanded`
and `Toggle`.

## Accessibility

Assistive technology sees a tree (`RoleTree`) of tree items (`RoleTreeItem`),
each reporting its level (`Depth + 1`), position among siblings, sibling count,
and expandable/expanded state.
