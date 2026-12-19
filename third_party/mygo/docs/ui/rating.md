# Rating

<!-- preview rating 110 -->

`ui.Rating` makes a row of stars, of which a `*ui.Signal[int]` are filled:
a click on a star sets the rating, a click on the star already set clears
it to `0`, and the arrow keys, Home and End change it while the rating has
the keyboard focus.

```go
stars := ui.NewSignal(3)

ui.Rating(stars, 5).Label("Rating")
ui.Textf("Rated %d of 5", stars)
```

The stars take their size from the theme's font size, and preview the
rating a click would set as the pointer rests on them. To act on changes,
read the signal in a binding, `ui.Watch` or `ui.Effect`.

## Accessibility

Assistive technology sees a slider (`ui.RoleSlider`) from `0` to `max`
with the current value, named by its `Label`.
