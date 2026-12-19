# Meter

<!-- preview meter 200 -->

`ui.Meter` makes a bar showing a value between two bounds, as AppKit's
level indicator and the web's `meter`: in the theme's `Success` color, or
`Warning` and `Danger` from the levels given, `nil` for none. The value is
a `float64`, or a signal, a memo or a function giving one, which the bar
follows, repainting only itself as it changes.

```go
const size = 500
used := ui.NewSignal(430.0)
ui.Meter(used, 0, size, &ui.MeterLevels{
	Warning:  0.8 * size,
	Critical: 0.95 * size,
}).Label("Disk")
```

`MeterLevels` are the thresholds from which the value shows it is worse:
`Warning` for the warning color, `Critical` for the danger color. A
`Critical` below `Warning` makes low values the bad ones, as a battery's:

```go
ui.Meter(battery, 0, 100, &ui.MeterLevels{Warning: 20, Critical: 10}).Label("Battery")
```

## Colors

`NormalColor`, `WarningColor` and `CriticalColor` fill the bar in colors
of your own in place of the theme's `Success`, `Warning` and `Danger`;
those left zero keep the theme's. A storage bar in neutral gray until it
is almost full, then amber, and the theme's `Danger` at the end:

```go
ui.Meter(used, 0, size, &ui.MeterLevels{
	Warning:      0.8 * size,
	Critical:     0.95 * size,
	NormalColor:  s.RGB(142, 142, 147),
	WarningColor: s.RGB(255, 159, 10),
}).Label("Storage")
```

Levels without `Warning` and `Critical` fill it in `NormalColor`
throughout, as a quota bar in a product's own color. `Style` colors the
track (`s.Palette.Border` by default):

```go
ui.Meter(used, 0, quota, &ui.MeterLevels{NormalColor: brand}).
	Style(s.Background(brandTrack)).
	Label("Backup quota")
```

For work going on, use a [progress bar](progress.md).

## Accessibility

Assistive technology sees a level indicator of the value, named by its
`Label`.
