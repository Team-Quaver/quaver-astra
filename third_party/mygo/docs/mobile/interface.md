# Interfaces on phones

## Tabs and stacks

Phones move through an app with the system's bar of tabs at the bottom
and stacks of screens, each with a bar at the top holding its title and a
back button. `mygo.NewTabs` shows a bar of tabs (UIKit's on iOS, Material's
bottom navigation on Android), and `Window.Push` shows a window over
another, on its tab's stack:

```go
mygo.App.WhenReady(func() {
	list := mygo.NewWindow(mygo.WindowOptions{Title: "Fruits", Content: ui.View(app.list), Hidden: true})
	web := mygo.NewWindow(mygo.WindowOptions{Title: "Web", URL: "/", Hidden: true})
	tabs, _ := mygo.NewTabs(
		mygo.TabItem{Title: "Fruits", Symbol: "leaf", Icon: leafPNG, Window: list},
		mygo.TabItem{Title: "Web", Symbol: "globe", Icon: globePNG, Window: web},
	)
	tabs.SetBadge(1, "3")
	app.open = func(fruit string) {
		list.Push(mygo.NewWindow(mygo.WindowOptions{Title: fruit, Content: ui.View(app.detail(fruit)), Hidden: true}))
	}
})
```

A tab names an SF Symbol for iOS and gives a PNG for Android (and for iOS
without a symbol), drawn as a template in the bar's colors. The back
button, iOS's swipe from the left edge and Android's back pop a pushed
window, which closes it; `Window.Pop` does too. A window pushed with
`WindowOptions.HideTabsWhenPushed` hides the bar of tabs until it is
popped, for a screen that wants the whole height (an editor, a
terminal, a chat), as UIKit's `hidesBottomBarWhenPushed`. On iOS the bars float
over native UI, whose lists scroll on beneath the tab bar's glass; on
Android the bars take the color of the window's background. `Tabs.SetTitle`
changes a tab's title after the fact, for an app whose language changes
without restarting (`App.SetLocale`); on desktops it does nothing. On
desktops the windows are windows: `Tabs.Select` shows one, and a pushed
window shows as one. `examples/tabs` shows both, with a page in one of its
tabs.

A `ui.Router` can show its pages as the system's stack instead, in one
window: with `SystemStack` set, the history up to the page shown is the
stack, under the system's navigation bar with the title each page gives
`Route.Title` and a back button. On iOS UIKit's navigation controller moves
the pages, with its swipe from the left edge; on Android the bar is
Material's toolbar, with its back arrow, and the router slides the pages as
Android's apps do. Show no bar of your own while `InSystemStack` reports it:

```go
func (app *notes) view() {
	app.router.SystemStack = true // on desktops and in browsers, nothing changes
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		if !app.router.InSystemStack() {
			ui.Row().Children(func() {
				ui.BackButton(app.router)
				ui.Text(app.router.Title).Style(s.FontWeight(s.Bold))
			})
		}
		app.router.View(func(r *ui.Route) {
			switch {
			case r.Match("/"):
				r.Title("Notes")
				app.list()
			case r.Match("/notes/{id}"):
				r.Title("Note")
				r.HideTabs(true)
				app.note(r.Param("id"))
			}
		})
	})
}
```

The router's View fills the window. A page that wants the whole height
asks for it with `Route.HideTabs`, as `WindowOptions.HideTabsWhenPushed`
does for a pushed window: the bar of tabs hides while the page shows, and
comes back when the router goes back to a page that does not hide it. It
takes a bool, or a signal, memo or function giving one; as with UIKit, the
page asks as it goes onto the stack. On iOS the window
keeps one surface, which goes with the page shown: the screens beneath
hold a snapshot of their page as it last showed, which a finger going
back uncovers, and the page shows live again once back.
`examples/tabs` shows its settings' pages so.

On iPad a window can be a window of the system's own, beside the app's others, with
`"ios": {"multipleWindows": true}` in `mygo.json`:

```go
mygo.NewWindow(mygo.WindowOptions{Title: "Draft", OwnScene: true, Content: ui.View(draft)}).Show()
```

Elsewhere it's a window as any: on a phone, over the one before. Android's tablets
split the screen with other apps by themselves.

## Native sheets

`mygo.PresentSheet` presents a window modally as the system's bottom sheet:
`UISheetPresentationController` on iOS and Material's `BottomSheetDialog` on
Android. The sheet can hold native UI or a web page, and can push deeper screens
of its own with `Window.Push` or a `ui.Router` with `SystemStack`:

```go
win := mygo.NewWindow(mygo.WindowOptions{Title: "Filters", Hidden: true, Content: ui.View(app.filters)})
sheet := mygo.PresentSheet(parent, win, mygo.SheetOptions{Detents: []float64{0.5, 1}})
sheet.OnDetent(func(i int) { detent.Set(i) })
```

`Detents` gives the resting heights as fractions of the available height in
`(0, 1]`, opening at the first (default `{1}`); `Sheet.SetDetent` animates to
another detent, `Sheet.Detent` returns the current index, and `Sheet.OnDetent`
reports when the user drags to one. `NoGrabber` hides the drag handle,
`NoDismiss` keeps the user from dismissing by dragging, tapping outside or
pressing back, `CornerRadius` overrides the top corner radius, and
`UndimmedUpTo` leaves the content behind the sheet interactive up to that detent
on iOS (`largestUndimmedDetentIdentifier`). Dismissing the sheet (or calling
`Sheet.Dismiss`) closes the window. Scrollable content inside native UI
(`ui.ScrollView`) coordinates with the sheet: dragging up expands the sheet
first, then scrolls the list, and dragging down at the top of the list collapses
or dismisses the sheet. On desktops, `PresentSheet` shows the child as a window
(or a macOS window sheet when made with `Parent` and `Modal: true`).
`examples/tabs` demonstrates it alongside tabs and stacks.

For an overlay sheet drawn inside a single native UI view (works identically on
desktops, browsers and in `ui.Tester`), use `mobile.Sheet` from `ui/mobile`.

## Fingers

Native UI takes fingers as the systems' own toolkits do:

- A tap is a click. A finger reaches what it nearly touches, by 14 DIPs: a
  slider's thumb is narrower than a fingertip.
- A finger that moves locks to the way it went, and to the innermost container
  that scrolls that way: a row of photos in a list down the screen takes what
  goes across, and leaves what goes down to the list. It flings the content on
  as it lifts, and stops a fling as it lands, tapping nothing.
- Past the content's ends, the content follows less and less far and springs
  back, a long way on iOS and less on Android. A scroll indicator shows as the
  content moves.
- What drags along a way takes what goes that way: a sideways `Draggable` in a
  list, even with buttons inside it, leaves what goes down to the list.
- Held still for half a second, a finger long-presses: `Element.OnLongPress`,
  a context menu, a word of text, or what drags a value, as a list's rows that
  `Reorder` moves. The device gives a tick.
- Two fingers pinch and turn (`Element.OnPinch`, a `ui.Pinch` with `Scale` and
  `Rotation`).
- From the left edge on iOS, a finger takes a `ui.Router`'s page back, following
  it, as UIKit's stacks do. A tap on iOS's status bar sends what scrolls back to
  its top.

`Element.PullToRefresh` lets a finger pull a scroll container past its top:

```go
ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).PullToRefresh(app.refreshing, func() {
	go func() {
		items := fetch()
		win.Update(func() { app.items.Set(items); app.refreshing.Set(false) })
	}()
})
```

## Text

The keyboard edits text through its input's `TextInputClient`, with the system's
suggestions and input methods. Elements say what they hold, which chooses the
keyboard:

```go
ui.TextInput(app.email).
	Keyboard(ui.KeyboardEmail).ReturnKey(ui.ReturnNext).
	Capitalize(ui.CapitalizeNone).Autocorrect(false).Autofill(ui.AutofillEmail)
```

`ReturnNext` moves the focus on; `Password` is a secure entry. As the keyboard
comes up it shows the input in use. Holding a word chooses it, with the system's
menu of what to do with it (`UIEditMenuInteraction` and Android's floating
toolbar); the handles at its ends drag them, with the system's magnifier, drawn
as each system's. Tapping the caret shows the menu too.

## Widgets of phones

Package `ui/mobile` is what phones' interfaces are made of and desktops' aren't,
looking as each system's, on `ui`'s public API. Apps that don't import it don't
pay for it.

| | |
|---|---|
| `Sheet`, `ActionSheet` | Panels coming up from the bottom, with detents, which a finger drags away |
| `Drawer` | A panel sliding in from the side |
| `PageView`, `PageDots` | Pages a finger swipes between, built as they come near |
| `SwipeRow` | A row a finger swipes aside to reveal actions, each with an optional `Icon` over its label, as rounded tiles with `SwipeOptions.Rounded` |
| `Wheel`, `DatePicker`, `TimePicker` | Wheels that spin, with a tick as the choice changes; times of 12 hours or 24 as the user's region writes them |
| `TopBar`, `BottomBar`, `FloatingButton` | Bars drawn by the app, for one window that routes within it |
| `ListRow`, `Section` | Rows and groups of them, with a press's look |
| `Ink` | Material's ripple |
| `Switch` | The system's switch |
| `Zoomable` | Content that fingers pinch, turn and drag, as a photo |

The window keeps native UI inside what covers its edges (the status
bar, the cutout, the home indicator, the keyboard), and the scroll
containers that end at its bottom go on under the home indicator, their
content scrolling under it and out from under it, as UIKit's and
Android's do. `Context.SafeArea` reads those insets as a signal, for what
draws above the view or along an edge: `Sheet` and `Drawer` pad their
content for them, and `BottomBar` draws its background down under the
home indicator, hiding while the keyboard shows.

`Context.Reserved` reads, as a signal too, what else the system keeps of
the window, on iOS 27.1 and later: the iPhone Duo's fold while it is
half-open (`Divisions`), which a dialog or a bar should keep to one side
of, the camera in its inner screen (`Occlusions`), for what draws along
the edge the insets leave out for it, and the edge its bars stand on in a
column (`VerticalBar`, `ui.SideLeft` or `ui.SideRight`), on its outer
screen and its inner screen on its side, where a bar of tabs the app draws
stands too. Other systems and devices report none.

`mobile.SetLook` chooses a design whatever the system. `examples/mobile` shows
them all.

Pictures from the network take `ui/netimage`, in place of `ui.Image`:

```go
netimage.Image(user.AvatarURL, netimage.Options{MaxSide: 240}).Style(s.Width(80), s.Height(80), s.Radius(40))
```

A placeholder holds their place, and they fade in once they come. They stay in
memory while there is room and on disk across runs, as their servers' caching
headers say, and show offline. What's on screen downloads before what a fling
left behind, which doesn't download at all if it's gone by its turn. Desktops
and browsers take it too.

## Testing

Unit tests run views with a `ui.Tester`, whose clock they advance, with
`FingerDown`, `FingerMove`, `FingerUp` and `SetInsets`. Package `ui/golden` compares
what it draws with images beside the tests:

```go
func TestCard(t *testing.T) {
	golden.Match(t, ui.NewTester(card, 320, 200), "testdata/card.png")
}
```

Run with `MYGO_UPDATE_GOLDEN=1` to write them, on the platform that runs the
tests: text differs from one to another.

`MYGO_FRAME_STATS=1` logs frames slower than 8 ms, with what took the time, also
on phones: `SIMCTL_CHILD_MYGO_FRAME_STATS=1` for a simulator, and on Android
`adb shell am start ... --es mygo.env MYGO_FRAME_STATS=1`.

End-to-end tests drive the running app from another process, on simulators and
devices alike, with [the automation plugin](../plugins/automation.md#on-phones): they
read the elements on screen, act on them, send fingers and text, capture the
screen and wait for it to settle.

Tap with four fingers to open the inspector of native UI in a development build:
along the bottom of a phone, with the elements, their styles, frame times and
issues, as F12 opens it on a desktop.
