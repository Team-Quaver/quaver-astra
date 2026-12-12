# Color picker

<!-- preview color-picker 430 -->

`ui.ColorWell` returns a swatch of a `*Signal[style.Color]` that opens a
color picker below it, as AppKit's color well: a click, Enter or Space
opens it, and Escape or a click outside closes it.

```go
tint := ui.NewSignal(s.Hex("#e11d48"))
ui.Field("Tint", func() {
	ui.ColorWell(tint)
})
```

`ui.ColorPicker` is the picker itself, to show in a panel of your own, as
AppKit's color panel: a square choosing the saturation, across, and the
brightness, up, of the hue its slider chooses below it, a slider of
opacity, the color in hex, which the user edits, and swatches of common
colors. The arrows move across the square while it has the focus, Up and
Down changing the brightness and Left and Right the saturation. The picker
keeps the hue of the grays and of black, which a color of red, green and
blue loses, until the app sets another color; the hex keeps what is typed
until the field loses the focus.

```go
ui.ColorPicker(background)
```

## Accessibility

Assistive technology sees a color well whose value is the color in hex,
named by its `Label` or its [field](form.md). In the picker, it sees a
slider of the saturation and brightness, sliders of the hue and the
opacity, a text field named "Hex", and buttons named by the swatches'
colors, the one of the color checked, in the window's language
([MyGo's own strings](../i18n.md#mygos-own-strings)).
