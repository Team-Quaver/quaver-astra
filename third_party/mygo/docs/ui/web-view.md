# Web view

`ui.WebView` shows a web page in a window of native UI: a document the web
engine renders beside native controls, a page per tab, or a preview of
HTML the app generates. The page is the system's web view (WKWebView on
macOS, WebView2 on Windows, WebKitGTK on Linux), made with
`Window.NewWebView`, and works as a window's page does: it loads the
app's frontend, calls bound Go methods with the typed client and hears
events. What the view paints after the web view shows over the page:
menus, selects, dialogs and their dimmed backdrops, tooltips, toasts, or
badges.

```go
type browser struct {
	win  *mygo.Window
	docs *ui.Signal[*mygo.WebView]
	menu *ui.Signal[bool]
}

func (app *browser) view() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
		ui.Row().Style(s.Padding(8), s.Gap(8)).Children(func() {
			btn := ui.Button("Menu ▾").OnClick(func() {
				app.menu.Set(!app.menu.Peek())
			})
			// The popover shows over the page.
			ui.Popover(btn, app.menu, func(ui.Element) {
				ui.Text("Over the page")
			})
		})
		ui.Dynamic(func() {
			if v := app.docs.Get(); v != nil {
				ui.WebView(v).Style(s.Grow(1), s.Radius(8))
			}
		})
	})
}

func main() {
	app := &browser{
		docs: ui.NewSignal[*mygo.WebView](nil),
		menu: ui.NewSignal(false),
	}
	mygo.App.WhenReady(func() {
		app.win = mygo.NewWindow(mygo.WindowOptions{Title: "Docs", Content: ui.View(app.view)})
		v, _ := app.win.NewWebView(mygo.WebViewOptions{URL: "/docs"})
		app.docs.Set(v)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
```

See the [embed-webview example](../../examples/embed-webview) for a full
tabbed browser with toolbar controls, dialogs, toasts and Go bindings.

## Making web views

`Window.NewWebView` creates a web view for a window showing `Content`,
which closes with the window. Its `mygo.WebViewOptions` include:

- `URL`: initial URL to load (`"/"` and other paths without a scheme load
  from the app's frontend).
- `Page`: a `mygo.PageOptions`, as on a window.
- `BackgroundColor`: color shown until the page paints (`light-dark(...)`
  follows light and dark appearance).
- `Transparent`: lets the window's background or material show through
  transparent parts of the page.
- `ScrollToContainer`: forwards wheel and touchpad scrolling over the
  page to the native UI around it ([below](#scrolling-the-native-ui-around-it)).

`WebView.Page()` returns its `*mygo.Page` (`LoadURL`, `LoadHTML`, `Eval`,
`GoBack`, `OnDidNavigate`, `OnWillNavigate`, etc.). `WebView.Focus()`
gives it the keyboard, `SetBackgroundColor` changes its fill color,
`CapturePage` takes a screenshot of the page, and `Destroy` closes it.

A web view trusts the app's own pages as a window does; show third-party
or user-supplied HTML in an [untrusted page](../frontend.md#untrusted-pages)
(`PageOptions.Untrusted`).

Keep a web view in app state when its page should outlive the element
showing it. When the element is removed (for example by `ui.Show`) or
hidden (`Element.Hidden`), the web view hides and keeps its page state so
switching tabs returns where the user left off:

```go
ui.For(tabs, func(t *Tab) string { return t.ID }, func(t *Tab) {
	ui.WebView(t.View).Style(s.Grow(1)).Hidden(func() bool {
		return activeTab.Get() != t.ID
	})
})
```

To tie a web view's lifetime to a component or `ui.Show` branch, create
it there and destroy it in `ui.OnCleanup`:

```go
v, err := win.NewWebView(mygo.WebViewOptions{URL: "/preview"})
if err == nil {
	ui.OnCleanup(func() { v.Destroy() })
	ui.WebView(v).Style(s.Grow(1))
}
```

## Its box

A web view has no intrinsic size. `ui.WebView` sets a base style of
`s.AlignSelf(s.Stretch)`, so give it `s.Grow(1)` or an explicit `s.Width` and
`s.Height`. The page displays inside the element's content box (inside its
border and padding, which paint around it), clipped to the element's
`Radius` and to any ancestor scroll containers or clips. A web view
scrolled out of view hides. `s.Opacity` fades the page with the
element. In a panel posed or scaled with `s.Pose`, as a popover
growing in, the page is laid out at its size and shown scaled with the
panel.

```go
ui.WebView(preview).Style(
	s.Height(320),
	s.Radius(12),
	s.BorderWidth(1),
	s.BorderColor(s.Palette.Border),
)
```

The element paints its hole with `Draw`; setting your own `Draw` on a
`ui.WebView` element replaces it. Placements update only on frames that
moved boxes.

## What shows over it

The system web view sits underneath the native UI surface, and
`ui.WebView` cuts a hole where the page shows. Anything painted after it
renders on top of the page: its children, absolutely positioned elements,
and overlays (popovers, menus, selects, comboboxes, dialogs, tooltips and
toasts), with shadows and translucency blending over the page:

```go
ui.WebView(page).Style(s.Grow(1)).Children(func() {
	ui.Text("Draft").Style(
		s.Position(s.Absolute),
		s.Top(8),
		s.Right(8),
		s.Padding(2, 8),
		s.Radius(8),
		s.Background(s.Palette.Accent),
		s.TextColor(s.Palette.AccentText),
	)
})
```

Pointer input reaches the page wherever it shows and nothing painted
above it takes the pointer (such as a dialog backdrop or a popover
panel). Clicking the page closes open popovers outside it and focuses the
web view's element; clicking native UI gives the keyboard back.

Tab stops at the web view in focus order: Tab moves into the page's
elements (Shift+Tab from the end) and continues to the next native
control once Tab leaves the page. Assistive technology (VoiceOver, Orca)
finds the page inside the web view's element.

## Keys the page leaves

Keys that the web page does not handle bubble back to native UI as if the
web view's element had focus, so `OnKey` handlers on ancestor elements,
window `ui.Shortcut`s, scroll containers and Escape (closing dialogs or
flyouts) keep working while the user reads or selects in the page:

```go
func (app *mail) view() {
	ui.Shortcut(ui.Cmd, ui.KeyK, func() { app.palette.Set(true) })
	ui.Row().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).
		OnKey(func(ev ui.KeyEvent) bool {
			switch ev.Key {
			case ui.KeyJ:
				app.next()
				return true
			case ui.KeyK:
				app.previous()
				return true
			}
			return false
		}).
		Children(func() {
			app.list()
			ui.WebView(app.message).Style(s.Grow(1))
		})
}
```

The page keeps a key when it calls `preventDefault()`, types or composes
in an editable field, activates a focused link/button/control, scrolls
itself, or presses Tab or a modifier key alone. Untrusted pages and
iframes forward unhandled keys too (on Windows, out-of-process
cross-origin iframes keep their keys; browsers have no web views).

## Scrolling the native UI around it

When a web view displays a full-height document inside a native
`ui.ScrollView`, set `WebViewOptions.ScrollToContainer: true` so mouse
wheel, touchpad and single-finger vertical touch scrolling over the page
scrolls the native scroll container instead (clicks, taps, selection,
horizontal scrolls, keyboard and pinch zoom still go to the page):

```go
article, _ := win.NewWebView(mygo.WebViewOptions{URL: "/article", ScrollToContainer: true})

ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
	header()
	ui.WebView(article).Style(s.Dynamic(func() s.Attr {
		return s.Height(articleHeight.Get())
	}))
	comments()
})
```

On Windows, WebView2 draws no more than about 16k pixels of a view, so a
page taller than 8192 physical pixels lays out that tall and scrolls to
the part on screen. Measure the page's height with
`document.documentElement.scrollHeight`, or add `scrollY` to an
element's `getBoundingClientRect()`.

## Its page and typed client

The page of a web view works like a window's page (see
[Bindings](../bindings.md)). `mygo.CallerPage(ctx)` returns the calling
`*mygo.Page` and `Page.WebView` its `*mygo.WebView`, while
`mygo.CallerWindow(ctx)` returns the host window. `Event.Emit` reaches
all web views in that window, `Event.EmitPage` targets one page, and
`Broadcast` reaches every page. `window.close()` inside a web view leaves
the host window open. Content rules apply through
`WebViewOptions.Page.ContentRules` or `Page.SetContentRules`.

To use the generated TypeScript client (`mygo generate`) from embedded
web views, configure your frontend fields in `mygo.json`
([configuration](../configuration.md#development-and-the-frontend)) and
load `"/"` in the web view. Bound Go methods run on the main thread, so
they can update signals directly:

```go
type Notes struct{ likes *ui.Signal[int] }

var Liked = mygo.NewEvent[int]("liked")

func (n *Notes) Like() int {
	likes := n.likes.Peek() + 1
	n.likes.Set(likes)
	Liked.Broadcast(likes)
	return likes
}
```

```ts
import { Notes, events } from "./mygo";

likeButton.onclick = async () => {
  count.textContent = String(await Notes.like());
};
events.liked.on((likes) => (count.textContent = String(likes)));
```

Pages without a frontend build (such as HTML loaded via `LoadHTML`) can
call `mygo.call("Notes.Like")` and `mygo.on("liked", …)` directly.
External origins cannot call Go methods.

## Limits

Because the page is composited by the OS rather than painted by MyGo:

- Backdrop effects (such as `ui/shader` backdrop reads or non-native
  glass blur) do not see the web view's pixels. On macOS 26+, the glass
  plugin's `Native: true` glass sits above the page and shows real Liquid
  Glass over it.
- `Window.CapturePage` shows a hole where the web view sits; use
  `WebView.CapturePage` to capture the page itself.
- On Windows, WebView2 hosts the page's accessibility elements in its own
  window rather than nested inside the native UI tree.
- Browsers (`GOOS=js`) have no embedded web views.

## In tests

A `ui.Tester` has no window to make a web view with, so tests show a
`*ui.TestWebView` where the app shows its window's: the element lays out,
paints its hole and takes the pointer and Tab as with a real one. Its
`Page`, an `image.Image`, is what `tt.Image()` draws in the hole,
stretched over it, cut to its corners and to the scroll containers around
it, under what paints over it, so a picture of the page takes part in
comparisons of images. It runs no page; nil leaves the hole empty.

```go
var page ui.NativeWebView = &ui.TestWebView{Page: snapshot} // win.NewWebView(...) in the app
tt := ui.NewTester(func() { ui.WebView(page).Style(s.Width(400), s.Height(225)) }, 400, 300)
img := tt.Image() // the snapshot where the page shows
```

`tt.WebViewAt(p)` returns the web view that takes the pointer at `p` as
the last frame showed it, nil where something paints over it:

```go
if tt.WebViewAt(ui.Point{X: 200, Y: 200}) != page {
	t.Error("the menu's panel covers the page")
}
```
