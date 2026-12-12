# Pages and navigation

A `ui.Router` keeps the history of the pages of a window, or of a part of
one, as a browser does for a tab. A page is a path such as `/notes/42`,
and `Router.View` matches it against patterns whose `{name}` captures one
segment and `{name...}` captures the rest.

Make the router once in your app's state and mount it in your view. The
function passed to `Router.View` runs **once** for each page when it first
shows, creating its retained elements:

```go
type notesApp struct {
	router *ui.Router
}

func main() {
	app := &notesApp{router: ui.NewRouter("/notes")}
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{Title: "Notes", Content: ui.View(app.view)})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func (app *notesApp) view() {
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
		app.sidebar()
		app.router.View(func(r *ui.Route) {
			switch {
			case r.Match("/notes"):
				r.Title("Notes")
				app.notes()
			case r.Match("/notes/{id}"):
				r.Title("Note")
				app.note(r.Param("id"))
			case r.Match("/files/{path...}"):
				app.files(r.Param("path"))
			default:
				ui.Text("Not found")
			}
		})
	})
}
```

`r.Title` takes a string, signal, memo or function giving one. `r.Page()`
returns the page's column element if you want to style it.

## Going to pages

- `Push(target)` navigates to a new page after the current entry
  (discarding forward history). Relative paths resolve like web links
  (`Push("?tab=info")`, `Push("edit")`, `Push("../")`).
- `Replace(target)` replaces the current history entry without adding a
  new one.
- `Back()`, `Forward()` and `Go(n)` move through the history.
- A [`ui.Link`](link.md) whose target is a path navigates within its
  enclosing router: `ui.Link("Open note", "/notes/42")`.

The router's read methods — `Path()`, `Location()`, `Query(name)`,
`Title()`, `CanGoBack()` and `CanGoForward()` — track as signals when
read inside bindings or effects. Sync a [`ui.Sidebar`](sidebar.md) with
the router using a signal and two effects:

```go
func (app *notesApp) sidebar() {
	page := ui.NewSignal(ui.Untrack(app.router.Path))
	ui.Effect(func() { page.Set(app.router.Path()) })
	ui.Effect(func() {
		if p := page.Get(); p != "" && p != ui.Untrack(app.router.Path) {
			app.router.Push(p)
		}
	})
	ui.Sidebar(page, func() {
		ui.SidebarItem("/notes", nil, "Notes")
		ui.SidebarItem("/files", nil, "Files")
	}).Style(s.Width(220))
}
```

Change a router on the main thread; from another goroutine (such as a deep
link), call `c.Post` or `win.Update`.

## Back and forward

Users move back and forward with:

- `Cmd+[` and `Cmd+]` on macOS, `Alt+Left` and `Alt+Right` on Linux and
  Windows.
- Mouse back and forward buttons and keyboard navigation keys
  (`ui.KeyBack`, `ui.KeyForward`).
- `ui.BackButton(app.router)` and `ui.ForwardButton(app.router)`, which
  disable themselves automatically when `CanGoBack` or `CanGoForward` is
  false, and whose right-click menu lists the pages to go back or
  forward to (see [History buttons](history-buttons.md)).

In a [right-to-left](right-to-left.md) interface, `Alt+Right` goes back
and `Alt+Left` forward.

## Page transitions

`Router.Transition` chooses how pages replace each other:

- `ui.PageAuto` (the default) slides a page in from the right going
  deeper, as from `/notes` to `/notes/42`, and out to the right going
  back, the page below moving a little the other way; pages across, as
  from `/notes` to `/settings`, fade in. In a right-to-left interface the
  slides mirror.
- `ui.PageFade` fades pages in.
- `ui.PageNone` shows pages at once.
- `ui.PageMatch` fades the page going out as the page coming fades in,
  while the elements with a `Transition.Match` in the page coming move
  from where those with the same key showed in the page going out (see
  [Transitions](transitions.md#shared-elements-match)).

`Router.Animation`, if set, is how pages move: by default they ease out
over 250 ms as they slide, 150 ms as they fade, and 300 ms as they fade
into each other. Where the desktop asks for less motion, pages fade, and
`c.DisableAnimations()` shows the next page at once. While a page goes
away, it takes no clicks or focus. In tests, advance the clock past the
transition (`tt.Advance(time.Second)`) or use `PageNone` before clicking
in the new page.

## Browser history

In a browser (`mygo dev -web`, `mygo build -platform web`), the first
router a window mounts follows the tab's history in the URL's fragment
(`#/notes/42`): its pages are entries of the tab's history, so the
browser's back and forward buttons and reloads go to them, and a link to
a fragment opens its page.

## Layouts

Anything built outside `Router.View` (such as a sidebar or toolbar) stays
mounted as pages change. For a layout shared by a subtree of routes — such
as a settings page with a section list beside the active section — match
with a trailing `{name...}` wildcard and call `r.View`:

```go
case r.Match("/settings/{section...}"):
	ui.Row().Style(s.Grow(1), s.Align(s.Stretch)).Children(func() {
		app.sectionList() // pushes "/settings/general", "/settings/fonts"
		r.View(func(r *ui.Route) {
			switch {
			case r.Match("/general"):
				r.Title("General")
				app.general()
			case r.Match("/fonts"):
				r.Title("Fonts")
				app.fonts()
			}
		})
	})
```

The layout stays mounted while inner pages swap, and inner pages can read
outer wildcards with `r.Param`. A second `ui.Router` inside a page keeps
an independent history of its own.

## Pages keep their state

A router keeps the 10 pages nearest the current entry mounted (hidden),
counting both sides of the history, so going back restores scroll
positions, local signals, typed text and focus without rebuilding the
page. A hidden page's bindings keep running; its layout waits until it
shows again.

Navigating to the same path with a different query string keeps the same
mounted page in a new history entry. Read query parameters reactively with
`r.Query("tab")` inside bindings or effects so the page updates in place.

## Focus

Navigating to a page moves keyboard focus into it — restoring the element
that had focus there before, or focusing the page itself. When focus is
outside the router (for example, in a sidebar choosing pages), focus
stays where it is, and screen readers announce the new page's title
(`r.Title`).

## Phones

On a phone a finger takes the page back. On iOS, a swipe from the left
edge of the screen (the right one, right to left) moves the page shown
off the page before it, which shows beneath: let go past half the way,
or quickly, it goes back, and otherwise it slides back. Android's
predictive back moves the page part of the way as the gesture goes, and
going back slides it on from there. Pages that slide (`ui.PageAuto`,
where less motion is not asked for) follow the finger; others go back as
it lifts. The router whose page moves is the one the back key goes back
in: a router inside a page before the router around it, and nothing
while something open, as a sheet or a menu, takes the system's back.

Your own gestures take the page back the same way, as a drag from the
window's edge on a touchscreen laptop or with the mouse, or a swipe on
Android with three-button navigation: `r.BeginBack()` shows the page
before beneath the page shown, `Update(progress)` moves the page from 0 to
1 of the way off it, `Finish()` goes back one entry, sliding on from
there, and `Cancel()` slides it back. Where the pages do not slide
(another `Transition`, less motion, a system stack), `Update` moves nothing
and `Finish` goes back all the same; with no page before, it returns
`nil`, whose methods do nothing:

```go
var back *ui.BackGesture
var from float32
edge.OnPointer(func(p ui.PointerEvent) {
	switch p.Kind {
	case ui.PointerPress:
		back, from = router.BeginBack(), p.Window.X
	case ui.PointerMove:
		back.Update((p.Window.X - from) / width)
	case ui.PointerRelease:
		if p.Window.X-from > width/2 {
			back.Finish()
		} else {
			back.Cancel()
		}
	}
})
```

With `SystemStack` set, phones show the router's pages as the system's
own stack of screens, under its navigation bar with each page's title and
a back button: UIKit moves the pages on iOS, with its own swipe from the
edge, and Android shows Material's toolbar over the pages, which the
router slides. Set it before the router's `View`, of the window's first
router, whose view fills the window, and show no bar of your own while
`InSystemStack` reports it. On desktops and in browsers it changes
nothing:

```go
app.router.SystemStack = true
ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
	if !app.router.InSystemStack() {
		ui.Row().Children(func() {
			ui.BackButton(app.router)
			ui.Text(app.router.Title)
		})
	}
	app.router.View(func(r *ui.Route) {
		switch {
		case r.Match("/"):
			r.Title("Notes")
			app.list()
		case r.Match("/notes/{id}"):
			r.Title("Note")
			r.HideTabs(app.fullScreen)
			app.note(r.Param("id"))
		}
	})
})
```

`r.HideTabs` hides the bar of tabs while the page shows, as UIKit's
`hidesBottomBarWhenPushed`, for a page that wants the whole height: it
takes a bool, or a signal, memo or function giving one, read as the page
goes onto the stack. The router's first page shows in the window itself,
which the bar belongs to, and never hides it (see
[Interfaces on phones](../mobile/interface.md#tabs-and-stacks)).
