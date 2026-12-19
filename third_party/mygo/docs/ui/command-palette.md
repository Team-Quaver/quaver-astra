# Command palette

Package `ui/command` shows a searchable list of app commands over the
window. It uses native UI, including in browsers, and needs no registry,
background worker or extra dependency.

```go
import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
)

pal := command.NewState()
pal.Label = "Commands"

commands := ui.NewMemoFunc(func() []command.Item {
	return []command.Item{
		{ID: "open", Title: "Open File", Keywords: "read browse", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyO}},
		{ID: "settings", Title: "Preferences", Detail: "Appearance and editor", Keywords: "settings"},
		{ID: "save", Title: "Save", Disabled: !modified.Get()},
	}
}, nil)

ui.Shortcut(ui.Cmd, ui.KeyK, func() { pal.Open.Set(true) })
command.Palette(pal, commands, func(id string) {
	switch id {
	case "open":
		openFile()
	case "settings":
		showSettings()
	case "save":
		save()
	}
})
```

Call `command.Palette` once in your view. It takes a `*command.State`
made with `command.NewState()`, the items (a `[]command.Item`, or a
function, signal or memo giving one), and a callback called with the
chosen item's ID after the palette closes.

The app owns the actions and their key bindings: `command.Shortcut` only
draws the shortcut beside the item, as a menu draws one. Item IDs must be
nonempty and unique, even when titles repeat; empty or duplicate IDs
panic when the items change.

## Search and keyboard

Search matches case-insensitive subsequences of each item's `Title` and
`Keywords`; spaces separate terms, all of which must match. Exact and
prefix matches rank ahead of loose matches, and contiguous letters and
word starts (including camel case) rank higher. Equal scores keep the
input order. Unicode case equivalents and CJK text work without
transliteration or accent removal.

Up and Down move through enabled results (stopping at the ends), Page Up
and Page Down move eight at a time, and Enter chooses the highlighted
item. Clicking a row chooses it too. Disabled items stay visible but
cannot be chosen. Escape or a click outside closes the palette, and the
dialog restores the focus it took.

Closing clears `pal.Query`, so an app can prefill `pal.Query` before
setting `pal.Open.Set(true)`. When the items change while the palette is
open, the keyboard choice stays on the same ID unless it disappears or
becomes disabled; changing `pal.Query` selects the first enabled result.

## Options

`State.Label`, `State.Placeholder` and `State.EmptyText` override the
accessible name, search prompt and empty message; when empty they use
MyGo's localized Search and No results. `State.Width` (560 DIPs by
default) and `State.Height` (320 DIPs, for the results list) are capped
by the window. Rows have a uniform height that scales with the theme's
font size and render in a virtual [list](list.md), so only visible rows
are made.

## Accessibility

Assistive technology sees a modal dialog holding a combo box input (which
keeps the text focus), a list of options, and a status message when no
commands match.

The [gallery](../../examples/gallery) opens its page launcher with Cmd+K
(Ctrl+K elsewhere) or Go to page… in the toolbar.
