# Breadcrumbs

<!-- preview breadcrumbs 180 -->

`ui.Breadcrumbs` makes a path of items, as Finder's path bar and AppKit's
path control, separated by chevrons. Its items are a `[]string`, or a
signal, a memo or a function giving one, which the path follows. Every item
but the last is a link; a click, or Enter or Space while it has the
keyboard focus, calls the handler with its index. Long items shorten with
an ellipsis when room runs short.

```go
path := ui.NewSignalFunc([]string{"Macintosh HD", "Users", "ada", "Documents"}, slices.Equal)
ui.Breadcrumbs(path, func(i int) {
	path.Set(slices.Clone(path.Peek()[:i+1]))
}).Label("Path")
```

The last item is where the user is, shown in a medium weight and not a
link.

## Accessibility

Assistive technology sees links in a navigation landmark, which `Label`
names and screen readers jump to among the window's landmarks, and the last
item as the current page.
