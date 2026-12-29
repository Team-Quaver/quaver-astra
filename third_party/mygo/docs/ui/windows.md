# Windows with native UI

A window with `Content` takes the [window options](../windows.md#options)
of any window — size, `StateKey`, `Frameless`, `Parent` — as well as
menus, dialogs and the other [desktop APIs](../native.md). It has no
page: `Page()` is nil, and it ignores `URL` and `WindowOptions.Page`.
Its Go code needs no IPC bindings, and `CapturePage` returns a PNG of
what it shows.

```go
mygo.NewWindow(mygo.WindowOptions{
	Title:    "Notes",
	Width:    900,
	Height:   600,
	StateKey: "main",
	Content:  ui.View(app.view),
})
```

The view runs once, on the main thread, after `NewWindow` returns, so it
can safely reference the `*mygo.Window` saved from `NewWindow`.

## Title bars

With `TitleBarStyle: mygo.TitleBarHidden` (or `mygo.TitleBarHiddenInset`
on macOS), the view draws the title bar under the system's window
controls. `c.TitleBar()` returns a `ui.Reader[ui.TitleBar]` signal with
the room the controls take (`Height`, `Left`, `Right`, `Bottom` in DIPs —
all zero in full screen), so styling updates automatically as the window
enters or leaves full screen. `Element.DragWindow()` makes an element
drag the window, and double-clicking it zooms or maximizes as a system
title bar does:

```go
c := ui.Current()
bar := c.TitleBar()

ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
	b := bar.Get()
	return s.Of(
		s.Height(max(b.Height, 32)),
		s.Padding(0, b.Right+12, 0, b.Left+12),
		s.Align(s.Center),
	)
})).Children(func() {
	ui.Text("Inbox").Style(s.FontWeight(s.Bold))
})
```

`b.Bottom` is where the controls end from the top edge: the bottom of the
traffic lights on macOS (which `TitleBarHeight` centers and `TrafficLightPosition` moves), and
`b.Height` on Linux and Windows. A sidebar running to the top edge starts
its content below `b.Bottom`:

```go
ui.Column().DragWindow().Style(s.Dynamic(func() s.Attr {
	return s.Of(s.Width(220), s.Padding(bar.Get().Bottom+8, 8, 8, 8))
})).Children(func() {
	ui.Text("Inbox")
})
```

`b.ControlsLeft` is how far from the left edge the controls on the left
start (the close button of the traffic lights on macOS), and
`b.ControlsRight` how far from the right edge those on the right end (0 on
Windows, where they reach it). On macOS, where `b.Left` ends at the zoom
button, a sidebar under the traffic lights `b.Left + b.ControlsLeft` wide
leaves as much room after them as before.

In a `Frameless` window, `DragWindow` moves the window and double-clicking
maximizes it. To handle double-clicks yourself while keeping window
dragging — for example, creating a new item when double-clicking empty
sidebar space — add `OnWindowDoubleClick`:

```go
ui.ScrollView().DragWindow().OnWindowDoubleClick(func() {
	app.newItem()
}).Children(sidebarItems)
```

On Windows, a finger on a touchscreen drags from a `DragWindow` handle
unless it sits inside a scrollable container that can scroll.

To draw custom window controls too, set `HideWindowButtons: true` with a
hidden title bar: `c.TitleBar()` is zero, the window keeps resizable
edges, and your buttons call `win.Minimize()`, `win.Maximize()`,
`win.Unmaximize()` and `win.Close()`. Mark your custom maximize button
with `Element.MaximizeButton()` so Windows 11 shows snap layouts when
hovering over it.

## Vibrancy

A window's `Vibrancy` shows wherever native UI draws no background, on
macOS and (when created with one) on Windows 11 22H2+. `c.Vibrancy()`
returns a `ui.Reader[bool]` signal that tracks whether the material is
active (following `win.SetVibrancy`). The root element draws the theme's
background by default; make `c.Root()` transparent when vibrant, and give
opaque backgrounds to panes that should not show the material:

```go
c := ui.Current()
vibrant := c.Vibrancy()

c.Root().Style(s.Dynamic(func() s.Attr {
	if vibrant.Get() {
		return s.Background(s.Transparent)
	}
	return s.Attr{}
}))

ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
	ui.Column().Style(s.Dynamic(func() s.Attr {
		st := s.Width(240)
		if !vibrant.Get() {
			st = s.Of(st, s.Background(s.Palette.Surface))
		}
		return st
	})).Children(sidebar) // over the material
	ui.Column().Style(s.Grow(1), s.Background(s.Palette.Background)).Children(content)
})
```

Text over an opaque pane keeps subpixel antialiasing; over the material
it renders with grayscale antialiasing. See
[examples/vibrancy](../../examples/vibrancy) for a full example switching
materials live.

### Liquid Glass over other apps

`mygo.VibrancyGlass` and `mygo.VibrancyGlassClear` fill the window with
macOS 26's Liquid Glass, showing what lies behind the window (other apps,
the desktop). Combined with `Frameless: true`, `Transparent: true` and
`CornerRadius`, the window becomes a floating glass panel:

```go
hud := mygo.NewWindow(mygo.WindowOptions{
	Frameless:    true,
	Transparent:  true,
	AlwaysOnTop:  true,
	Vibrancy:     mygo.VibrancyGlassClear, // Acrylic on Windows 11
	CornerRadius: 18,
	Width:        360,
	Height:       64,
	Content:      ui.View(view), // root transparent when c.Vibrancy().Get()
})
hud.SetActiveAppearance(true) // stays clear over the app in front (macOS)
```

`VibrancyTint` (or `hud.SetVibrancyTint(...)`) tints that glass by its
alpha (`"light-dark(rgba(0, 122, 255, 0.2), rgba(255, 159, 10, 0.2))"`),
ignored by other materials and platforms. Before macOS 26 these fall back
to popover/HUD vibrancy; on Windows 11 to Acrylic; on Linux there is no
material (`c.Vibrancy().Get()` is false). For Liquid Glass over your own
window's content on every platform, see the
[glass plugin](../plugins/glass.md).

Note that `SetActiveAppearance(true)` uses a private AppKit API that may
not be permitted in Mac App Store builds.

## Active, hidden and region

`c.WindowActive()` is a `ui.Reader[bool]` signal true while the window is
the one taking the keyboard. Native UI draws an inactive window as the
system does: the theme's accent, its hover and pressed shades, and the
selection turn to `Theme.InactiveAccent`, gray, so a selected row of a
window behind others shows gray, and focus rings and carets go. Read the
signal for a look of your own:

```go
active := c.WindowActive()
ui.Text("Inbox").Style(s.Dynamic(func() s.Attr {
	if active.Get() {
		return s.Attr{}
	}
	return s.TextColor(s.Palette.TextMuted)
}))
```

`c.WindowHidden()` is true while the window is out of sight: minimized,
on another space or desktop, fully covered where the platform tells it,
or not shown yet. A view can stop work no one sees, as a clock or a feed
polling:

```go
hidden := c.WindowHidden()
ui.Effect(func() {
	if !hidden.Get() {
		app.poll()
	}
})
```

`c.Region()` is the region of the user's formats (`i18n.Region`: its
locale, first day of the week, hour cycle, measurement system), which
follows the system's settings as they change.

## Flyouts that fit their content

A flyout created with `FitContent: true` measures its native UI's
max-content width (clamped to `MinWidth`/`MaxWidth` and the work area)
and its height at that width, resizing automatically as content changes
(see [Size a flyout to its content](../windows.md#size-a-flyout-to-its-content)).

## Zoom

`c.SetZoom(z)` zooms the window's content as a browser zooms a page: the
view lays out in a window `1/z` its size and shows `z` times larger,
drawn at the screen's resolution times `z`, so that text, icons and
images stay sharp. `c.Zoom()` returns it, 1 for none; it is clamped to
between 0.25 and 5. What the view sees (`c.Size()`, `c.TitleBar()`,
`c.SafeArea()`, `Bounds`) is in the content's DIPs; the pointer, text
input, accessibility, context menus, drags and web views follow the zoom,
and the window's own sizes stay in its DIPs.

```go
c := ui.Current()
ui.Shortcut(ui.Cmd, ui.KeyEqual, func() { c.SetZoom(c.Zoom() * 1.25) })
ui.Shortcut(ui.Cmd, ui.KeyMinus, func() { c.SetZoom(c.Zoom() / 1.25) })
ui.Shortcut(ui.Cmd, ui.Key0, func() { c.SetZoom(1) })
```

`c.Size()` is the size of the content, read as a signal is, which
changes as the window resizes or zooms:

```go
size := c.Size()
ui.Show(func() bool { return size.Get().Width >= 700 }, sidebar)
```

`c.Scale()` returns a `ui.Reader[float32]` for the number of device pixels
per window DIP. Moving to a display with a different scale updates it.
`c.SetZoom` leaves it unchanged. To pick a bitmap for a 24 DIP icon,
include the content zoom in the binding so it follows both changes:

```go
scale := c.Scale()
ui.Image(func() ui.ImageSource {
	return iconForPixels(24 * scale.Get() * c.Zoom())
}).Style(style.Width(24), style.Height(24))
```

## Closing

A handler can close its own window directly. Because an app
[quits](../app.md) when its last window closes, open any replacement
window first:

```go
ui.Button("Done").OnClick(func() {
	app.showMain()
	win.Close()
})
```

When the window closes, its view, effects and `ui.OnCleanup` callbacks
are disposed and its nodes and GPU resources are released.

## No webview

An app whose windows all use native UI needs no webview: MyGo opens the
web engine only when the first page or web view needs it, so on macOS
MyGo never opens WebKit, on Linux the app needs only GTK 4 (not
WebKitGTK), and on Windows no WebView2 Runtime.

The build tag `mygo_nowebview` says so in the binary, on macOS, Linux
and Windows: the code that loads the web engine is left out (on Windows,
WebView2's loader code and strings, ~500 KB smaller):

```sh
GOFLAGS=-tags=mygo_nowebview go tool mygo build
GOOS=windows go build -tags mygo_nowebview .
```

With `mygo_nowebview`, `NewWindow` panics for webview windows (without
`Content`), `Window.NewWebView` returns an error, `WebViewAvailable`
returns false, and cookie and browsing-data calls fail.
