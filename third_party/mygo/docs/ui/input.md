# Input

Elements handle user input through event callbacks attached when the
element is made: `OnClick`, `OnHover`, `OnPointer`, `OnPointerMove`,
`OnKey`, `OnKeyUp`, `OnScroll`, `OnFocus`, `OnTouch`, `OnPinch`,
`OnLongPress` and `ui.Shortcut`.

Handlers run on the main thread between frames, batched and untracked:
multiple signal writes inside one handler flush together before the next
frame, and reading signals with `Get` or `Peek` inside a handler does not
create subscriptions.

A `ui.Element` lasts as long as the element stays in the window. Save it
in a variable or with `Ref` to reach it from handlers (`Focus`, `Bounds`,
`Focused`, `FocusWithin`, `Valid`); its methods do nothing once the
element is removed.

```go
var cardStyle = s.Of(
	s.Padding(12),
	s.Radius(8),
	s.Hover(s.Background(s.Palette.SurfaceHover)),
)

ui.Column().Style(cardStyle).Focusable().OnPointer(func(ev ui.PointerEvent) {
	if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 {
		open(item)
	}
})
```

## The pointer

- **`OnClick(func())`** runs on a primary-button release inside the
  element, on Enter or Space while focused (for non-text elements:
  Enter as it goes down, Space as it goes up, having held the element
  pressed), or when activated by assistive technology.
- **`OnHover(func(in bool))`** runs with `true` when the pointer enters
  the element and `false` when it leaves. For visual hover changes alone,
  prefer `s.Hover(…)` in its style, which needs no handler or
  binding. While the pointer presses an element, the elements it was over
  as the press began, as the row around a button, hover while it is over
  them, as in CSS, and no other: dragging over other elements does not
  light them up.
- **`OnPointer(func(ui.PointerEvent))`** runs on presses, moves and
  releases (`PointerPress`, `PointerMove`, `PointerRelease`,
  `PointerCancel`). Pressing an element captures the pointer until
  release or cancel. `PointerEvent` carries `X` and `Y` in the element's
  box, `Window` (`ui.Point`), `Button` (0 primary, 1 secondary, 2 middle;
  the moves of a press tell the button pressing),
  `Clicks` (1 single, 2 double, …) and `Mods`. A canceled press
  (`PointerCancel`, for example when the system or a menu steals the
  pointer, or the element is disabled) does not trigger `OnClick`.
  `Pointer` tells the device
  (`ui.PointerMouse`, `ui.PointerPen`, `ui.PointerTouch`) and `Pressure`
  how hard it presses, from 0 to 1: a pen's own pressure, 0.5 for a
  device that cannot tell, and 0 once released, as the web's
  `PointerEvent.pressure`. `Time` is when the sample was taken,
  in milliseconds, with fractions, of the platform's monotonic clock:
  compare it with the pointer's other samples, not with the time of day.
  `TiltX` and `TiltY` say how a pen leans, from −90° to 90°, positive
  toward the window's right and bottom, and `Twist` how far it is turned
  clockwise around its axis, from 0° to 359°, as the web's `tiltX`,
  `tiltY` and `twist`; each is 0 where the device does not tell it. The
  points a system merges into one move between frames come as moves of
  their own, oldest first, on Windows (a pen's), iOS, Android and in
  browsers, so a stroke drawn through each of them stays smooth. A
  `PointerCancel` has no time, pressure or angles.
  Given to a widget that handles the pointer
  itself (a slider, a `Draggable`, a base), it runs before the widget's
  own handler, which still runs, as Base UI merges an app's handlers with
  its components': a slider given an `OnPointer` still drags. Of two
  `OnPointer` on one element, the last given runs first. On a touch
  screen, a finger that goes on to swipe along an axis the element does
  not claim (see [Touchscreens](#touchscreens)) scrolls what scrolls
  around it, whatever the element's shape; with nothing scrolling around
  it, the drag is the element's, as a mouse's is.
- **`OnPointerMove(func(x, y float32))`** runs as the unpressed pointer
  moves over the element or its children (and again if modifier keys
  change while resting), with `(x, y)` in the element's box.
- **`c.Modifiers()`** returns the modifier keys held as of the last input
  event (`ui.Shift`, `ui.Ctrl`, `ui.Alt`, `ui.Super`, `ui.Cmd`). While an
  `OnClick` runs, it returns those its click was made with: held as the
  pointer went down, none for a click by the keyboard or assistive
  technology, so a click with Shift or Cmd can extend a choice:
  `if ui.Current().Modifiers()&ui.Shift != 0 { … }`.
- **`OnPressOutside(func())`** runs as the pointer goes down outside the
  element, its children and the overlays attached to them (and, for an
  element of an overlay, the element it is attached to); the press goes
  on to what is under the pointer. **`OnPressInside(func())`** runs on a
  press inside, without taking it from what is pressed. Both run once the
  press went to what is under the pointer: the focus has moved to what it
  pressed.
- **`ObserveInput(func(ui.InputEvent))`** sees the keys, text, edit
  commands and presses that come to the element or to one inside it,
  before they get there and without taking them, as an ancestor
  listening in the capture phase: a demo that stops at the first key
  pressed in it, a panel that hides a hint once one of its fields is
  typed in.

Elements deliver pointer events to the innermost target under the pointer:
a button inside a clickable row takes its own clicks. Secondary clicks (or
Control-click on macOS) open the innermost `ContextMenu` or `PopoverMenu`.

`PassThrough(true)` lets the pointer through an element to what is under it
while its children take it as they would, as a floating layer of controls
over a canvas does; `IgnoreInput(true)` lets it through the children too.
Both also take a function, signal or memo, which they follow, as a layer
that lets the pointer through while it closes:
`PassThrough(func() bool { return !open.Get() })`.
`HitTest(func(x, y float32, r ui.Rect) bool)` makes the element take the
pointer only where `fn` says, as SVG's `pointer-events: visiblePainted`,
so that a ring, a pie's slice or a map's region takes presses, hover and
the cursor only where it paints:

```go
ring := func(r ui.Rect) *ui.Path {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	return new(ui.Path).Circle(cx, cy, r.W/2).Circle(cx, cy, r.W/2-12).FillRule(ui.EvenOdd)
}
ui.Box().Style(s.Width(120), s.Height(120)).
	Draw(func(p *ui.Painter, r ui.Rect) { p.FillPath(ring(r), accent) }).
	HitTest(func(x, y float32, r ui.Rect) bool { return ring(r).Contains(x, y) }).
	OnClick(choose)
```

`s.HitSlop(v)` goes the other way: the element takes the pointer past its
box too, as far as `v` says in DIPs, so that a small control, as an icon in
a dense toolbar, is easy to hit while it lays out and paints at its size.
It takes one to four values as `s.Padding` does, and `s.HitSlopX`,
`s.HitSlopTop`, `s.HitSlopStart` and the rest set its sides:

```go
ui.ButtonBase().Label("Close").Style(s.Size(18), s.HitSlop(6)).OnClick(dismiss).
	Children(func() { ui.Icon(xmark) })
```

Hover, the cursor, presses, the release that clicks and long presses all
follow the larger box. A neighbour still takes the pointer in its own box,
and between two slops the nearer element takes it; over a clickable row the
element is in, the slop is the element's. An ancestor that clips
(`s.Overflow`) cuts it, and with `HitTest`, `fn` decides in the slop as well.

```go
var last ui.Point
panning := false
ui.Box().Style(s.Grow(1)).OnPointer(func(ev ui.PointerEvent) {
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button == 2 {
			panning, last = true, ui.Point{X: ev.X, Y: ev.Y}
		}
	case ui.PointerMove:
		if panning {
			pan.Update(func(p ui.Point) ui.Point {
				return ui.Point{X: p.X + ev.X - last.X, Y: p.Y + ev.Y - last.Y}
			})
			last = ui.Point{X: ev.X, Y: ev.Y}
		}
	case ui.PointerRelease, ui.PointerCancel:
		panning = false
	}
})
```

## Keyboard focus

`Focusable()` lets an element take focus on click and puts it in the Tab /
Shift+Tab order. Moving focus with the keyboard draws the focus ring and
scrolls enclosing scroll containers just enough to reveal the element.

- `el.Focus()` moves keyboard focus to `el`. Its focus ring shows as the
  last input left it, as with the web's `focus()`: after Tab or a key that
  pressed a button, but not after a click.
- `el.Focused()` reports whether `el` currently has focus; `el.FocusWithin()`
  reports whether `el` or a descendant has focus, and `el.FocusVisible()`
  whether `el` has it from the keyboard. Read in a binding, a memo or an
  effect, they track the focus: it runs again as the focus comes or goes.
  To only style the focus, use the attributes `s.Focused` and `s.FocusVisible`.
- `el.OnFocus(func(in bool))` runs when `el` gains or loses focus.
- `el.Disabled(v)` removes the element from focus and input while `v` is
  true.
- An Escape that nothing handles (no overlay closes, no shortcut or
  `OnKey` takes it) leaves the focus where it is, as in a browser, and
  the next Tab goes on from it. To let go of the focus on Escape, as an
  empty search field may, take Escape in its `OnKey` and set its
  `FocusBind` signal to the zero value.
- `el.Focus(ui.FocusOptions{PreventScroll: true})` moves the focus without
  scrolling, as the web's `focus({preventScroll: true})`, and
  `ui.FocusOptions{FocusVisible: true}` shows its ring even after a click,
  as `focus({focusVisible: true})` does. Use it for focus that a gamepad or
  a remote moved. The next click that moves the focus hides the ring.
  `ui.FocusOptions{NoRing: true}` gives focus with no ring and no tooltip,
  even when the last input was a key, as `focus({focusVisible: false})` does.
  Use it when a pointer chooses where the keyboard continues from without
  moving the focus itself: as it enters a row, or presses one with
  `KeepFocus`. The next Tab shows the ring again.
- `el.AutoFocus()` gives the element the focus once it shows, as HTML's
  `autofocus`: the first field of a form, the button of a dialog.
- `el.TabStop(false)` takes the focus from a click or `Focus` while Tab
  passes over it, as HTML's `tabindex="-1"`.
- `el.OnFocusLeave(func())` runs as the focus leaves the element and what
  it holds, overlays attached to them included, or the window loses the
  keyboard: a combo box closes its list, an inline editor commits.
- `el.KeepFocus()` leaves the focus where it is while the element, or
  what is inside it, is pressed: a field's toolbar whose buttons act on
  its text, the completions of an editor. Only the primary button moves
  the focus; a press of another leaves it.
- A finger moves the focus out of a text input as it lifts in a tap, not
  as it goes down, as a phone's browser does after touchend and before
  click: the software keyboard hides as the finger lifts, never under it,
  and what the input does as it loses the focus, as committing what an
  input method composed, runs before what the tap clicks, as a mouse's
  click has it. A finger that pans or that the system takes leaves the
  focus in the input. To keep the keyboard up as a button is tapped, as a
  chat's Send, give the button `KeepFocus`.
- `c.Blur()` clears keyboard focus and dismisses the software keyboard.
- `c.FocusTakesText()` reports whether the focused element takes typed
  text (a text field, an editor not read only). Shortcuts already leave
  it the keys that type; it guards an `OnKey` taking letters, as a list's
  type-ahead around a filter field.
- `c.FocusInOverlay()` reports whether the focus is in an open overlay (a
  menu, a popover or a dialog), and `c.FocusSelectsText()` whether it is on
  text the user can select but not edit (a selectable text, a read-only
  field or editor). An app that moves the focus after a click, as to the
  control nearest to it, leaves it where either is true.

```go
var search ui.Element
ui.TextInput(query).Ref(&search).Placeholder("Search")
ui.Shortcut(ui.Cmd, ui.KeyK, func() { search.Focus() })
```

`FocusGroup(o)` makes the focusable elements inside an element one Tab
stop, as a toolbar's, a radio group's or a tab list's: Tab enters at the
one focused last, else at the radio button or tab chosen (never at a
check box or a toggle that is on), else at the first; in a radio group or
a tab list at the one checked first, and in a toolbar never at the one
chosen. The arrows of `o` (`ui.Horizontal`, `ui.Vertical`, or both) move
among them, Home and End to the ends. Elements that take the arrows
themselves, as a text input or a slider, keep them:

```go
ui.Row().Role(ui.RoleToolbar).Label("Format").FocusGroup(ui.Horizontal).Children(func() {
	ui.Button("Bold").OnClick(bold)
	ui.Button("Italic").OnClick(italic)
})
```

`FocusBind(sig, value)` ties the focus to a signal, as SwiftUI's
`@FocusState`: setting the signal to an element's value focuses it (once
it shows), the zero value takes the focus away, and the signal follows
the user's focus, the zero value when it is on none of them:

```go
type field int
const (
	none field = iota
	name
	email
)
focus := ui.NewSignal(name)
ui.TextInput(nameText).Label("Name").FocusBind(focus, name)
ui.TextInput(emailText).OnSubmit(func() { focus.Set(none) }).Label("Email").FocusBind(focus, email)
```

A TV's remote, or a game pad, has arrows and OK but no pointer and no
Tab. `ui.Current().SetSpatialFocus(true)` has the arrows move the focus
by where the elements are, as Android TV does: to the nearest element
that way that takes the focus or clicks (`OnClick`), in the dialog on
top while one shows, and OK (Enter) clicks it. An arrow an element takes
itself stays its own, as a slider's along it, those across it moving on;
one with nothing that way scrolls, and the focus goes on to what comes
into view. The focus shows, and stays on something: at the top start
(left, or right in a window read right to left) as the window shows, and
on the nearest element when the one with it goes away. A card that
clicks gives way to the buttons in it, and moving into a `FocusGroup`
lands where Tab would. A text input is one more stop: OK opens it for
typing, with the on-screen keyboard, and Back (Escape) closes it. Back
elsewhere keeps the focus where it is: it closes the dialog on top, or
goes on to the system.

```go
if tv {
	ui.Current().SetSpatialFocus(true)
}
```

## Shortcuts

`ui.Shortcut(mods, key, fn)` binds a window-wide shortcut for as long as
the component, `Show` branch, `For` row or overlay that called it stays
mounted:

```go
ui.Shortcut(ui.Cmd, ui.KeyS, save)
```

- `ui.Cmd` is Command on macOS and iOS, and Control elsewhere.
- `ui.KeyBack` and `ui.KeyForward` match mouse back/forward buttons and
  browser keys (handled automatically by [`ui.Router`](navigation.md)).
- Focus comes first: if the focused element or an ancestor handles the key
  in `OnKey`, the shortcut does not run.
- A field taking text takes the keys that type: `ui.Shortcut(0, ui.KeyJ, …)`
  and `ui.Shortcut(ui.Shift, ui.KeyJ, …)` step aside while one has the
  focus, as `Element.OnShortcut` of its ancestors does, so J types there.
  Shortcuts with Cmd or Ctrl still run, and Alt ones too but on macOS and
  in browsers on a Mac, where Option types.
- Modal overlays (`ui.Dialog`, `ui.AlertDialog`) hold shortcuts registered
  outside them while open.
- Shortcuts inside an element wait while it ignores input (`IgnoreInput`)
  and is hidden from screen readers (`AccessHidden`), for example while
  an overlay fades out. Either setting alone leaves its shortcuts active.
- `ui.ShortcutText(mods, key)` formats a shortcut as the platform's menus
  do (`⌘K`, `⇧⌘Z` on macOS; `Ctrl+K`, `Ctrl+Shift+Z` elsewhere).
- `c.ShortcutRepeated()`, in a shortcut's handler, reports whether the key
  is held down and repeating, for a shortcut that should not repeat.

## Keys on an element

`Element.OnKey(func(ui.KeyEvent) bool)` receives key presses while the
element or a descendant has focus, bubbling from the focused element up to
its ancestors. Return `true` to consume the key, or `false` to let it
bubble to parents, shortcuts and Tab navigation. Given to a widget that
takes keys itself, as a slider, it runs first, and the keys it returns
`false` for go on to the widget's own handler: returning `true` keeps a
key from the widget.

`Element.OnShortcut(mods, key, fn)` runs `fn` for one key with exactly
those modifiers while the focus is on the element or inside it, unless
what has the focus takes the key first: a shortcut of a panel or an
editor rather than the window's (`ui.Shortcut`). It is an `OnKey` taking
that key.

`Element.OnKeyUp(func(ui.KeyEvent) bool)` receives key releases the same
way (for example, games tracking held keys).

`c.KeyDown(key)` reports whether a key is held, and `c.KeysDown()` the
keys held in the order pressed, wherever the focus is; both are
reactive, so a binding reading them follows the keys. The window knows
the keys pressed from the first call on, and lets them all go as it loses
the keyboard.

`ui.KeyEvent` carries:

- `Key` (`ui.Key`): the logical key according to the active keyboard
  layout (`ui.KeyA`, `ui.KeyEnter`, `ui.KeyLeft`, …).
- `Physical` (`ui.Key`): the key by its physical position on a US layout
  (such as WASD regardless of layout), or `ui.KeyUnknown` where
  unavailable.
- `Code` (`ui.KeyCode`): USB HID physical key code distinguishing left and
  right modifiers (`ui.CodeShiftLeft`, `ui.CodeSuperRight`,
  `ui.CodeNumpad5`, …).
- `Mods` (`ui.Modifiers`) and `Repeat` (`bool`).

```go
ui.Box().Style(s.Grow(1)).Focusable().
	OnKey(func(ev ui.KeyEvent) bool {
		if ev.Physical == ui.KeyW && !ev.Repeat {
			moveForward(true)
			return true
		}
		return false
	}).
	OnKeyUp(func(ev ui.KeyEvent) bool {
		if ev.Physical == ui.KeyW {
			moveForward(false)
			return true
		}
		return false
	})
```

## Scrolling and pinching

Scroll containers (`ScrollView`, `List`, `Table`, `Tree`, `GridView`)
handle wheel and touchpad scrolling automatically; holding Shift turns a
vertical wheel scroll sideways for scroll containers.

For custom scrollable or zoomable views (such as a chart or terminal):

- `Element.OnScroll(func(ui.ScrollEvent) bool)` runs before enclosing
  scroll containers. `ScrollEvent` has `X`, `Y`, `DX`, `DY`, `Precise`
  (true for touchpads and fingers, false for mouse wheel notches), `Momentum`, `Phase`,
  `Mods`, and `Distance() (dx, dy float32)` (scaling non-precise notches
  by 40 DIPs). Return `false` to let enclosing scroll containers scroll.
  `Phase` follows the fingers on a touchpad (see below).
- `Element.OnPinch(func(ui.Pinch))` runs on touchpad or two-finger
  touchscreen pinches (`X`, `Y`, `Scale`, `Rotation`).

```go
ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).
	OnPinch(func(pn ui.Pinch) { zoomAt(pn.X, pn.Y, pn.Scale) }).
	OnScroll(func(ev ui.ScrollEvent) bool {
		dx, dy := ev.Distance()
		panBy(dx, dy)
		return true
	})
```

## Touchscreens

On touchscreens (Windows, Linux, browsers, iOS and Android):

- `Element.OnTouch(func(ui.Touch))` receives individual fingers landing on
  the element or its children, with `ID`, `X`, `Y`, `StartX`, `StartY`,
  `Phase` (`TouchBegan`, `TouchMoved`, `TouchEnded`, `TouchCanceled`),
  `Pressure` and contact `Width`/`Height` (where reported).
- `Element.OnLongPress(func())` runs when a finger holds still on the
  element.
- `Element.DragAxis(axes...)` lets an `OnPointer` element claim touch
  drags along `s.Horizontal`, `s.Vertical`, or both (calling it with no
  axis or with both claims both, as an XY pad or a dedicated scrubber
  does). An element with `OnPointer` that does not call `DragAxis` (or
  `DragWhere`) yields both axes to what scrolls around it, whatever its
  shape; drags starting outside the control still scroll it. A mouse
  drags it too from an element inside it that takes clicks, which then
  hears none.
- `Element.DragWhere(func(x, y float32) bool)` says where in an `OnPointer`
  element a finger drags it: landing at a point of its box, as
  `PointerEvent`'s `X` and `Y`, where the function returns `true`, the
  finger is the element's at once, whichever way it goes. Elsewhere it
  scrolls what is there, the element itself with `OnScroll` or what is
  around it, but along the axes `DragAxis` claims. A widget that draws all
  of itself lets a finger scroll its content so, and still drag the thumb
  of its scroll bar. A mouse drags all of the element.
- `Element.PullToRefresh(refreshing, fn)` adds pull-to-refresh to a scroll
  container, calling `fn` when pulled past the threshold while
  `refreshing` (`*ui.Signal[bool]`) tracks completion.
- `Element.KeyboardDismiss()` clears focus and dismisses the software
  keyboard when a finger begins panning inside the element.

## Dropped files

`Element.OnFileDrop(func(files []string))` accepts files dragged from
Finder, Explorer or a file manager, and `Element.OnFileDragOver(func(over
bool))` notifies while files hover over the target:

```go
over := ui.NewSignal(false)
ui.Column().
	Style(s.Dynamic(func() s.Attr {
		if over.Get() {
			return s.Of(dropStyle, s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
		}
		return dropStyle
	})).
	OnFileDragOver(over.Set).
	OnFileDrop(func(files []string) { loadFiles(files) })
```

`Element.OnFileDragMove(func(at ui.Point))` tells where, in the window,
the files are as they come over the element and as they move over it, for
a target that takes them at a place of its own, as a timeline inserting
clips between others shows where they would go:

```go
ui.Box().
	OnFileDragMove(func(at ui.Point) {
		x, _, _ := timeline.WindowToLocal(at.X, at.Y)
		insertAt.Set(slotAt(x))
	}).
	OnFileDragOver(func(over bool) {
		if !over {
			insertAt.Set(-1)
		}
	}).
	OnFileDrop(func(files []string) { insert(files, insertAt.Peek()) })
```

`Element.OnFileDragHover(func(over bool))` passively observes a native drag
that advertises files without accepting it, negotiating copy or move, or
reading file data. The topmost element under the drag and its ancestors
receive `true` while hovered and `false` when the drag leaves, the element
is disabled or covered, or after a drop is delivered; hover also follows
layout, clipping, disabled and content zoom changes under a stationary
pointer. Drop acceptance, copy or move negotiation and file reads stay
with `OnFileDrop` or `OnDataDrop`.

A collapsed sidebar can observe one container covering both its edge and
its expanded drawer; hover holds while the drop is delivered so the
revealed drop target receives the files before the drawer closes:

```go
open := ui.NewSignal(false)
ui.Column().
	Style(s.Height(160), s.Dynamic(func() s.Attr {
		if open.Get() {
			return s.Width(260)
		}
		return s.Width(12)
	})).
	OnFileDragHover(open.Set).
	Children(func() {
		ui.Show(open, func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).
				OnFileDrop(func(files []string) { loadFiles(files) })
		})
	})
```

For dragging Go values or typed `transfer.Data` within or between windows
and apps, see [Drag and drop](drag-and-drop.md).

## Input methods, clipboard and URLs

`TextInput` and `TextArea` connect to the system's input methods (IME)
automatically. Custom editors connect with `Element.TextClient` or
`Element.TextInputClient` (see [Custom widgets](custom-widgets.md#custom-text-editors)).

From `c := ui.Current()`:

- `c.WriteClipboard(text)` writes text to the clipboard.
- `c.Clipboard()` returns a `ui.Clipboard` with `Text()`, `SetText(s)`,
  `Formats()`, `Data(formats...)` and `SetData(data)` for multi-format
  transfers.
- `c.OpenURL(url)` opens a URL in the system browser.
- `c.OpenURLThen(url, func(err error))` and
  `c.WriteClipboardThen(text, func(err error))` do the same and tell what
  came of it on the main thread: an error when no app opened the URL, or
  the text did not reach the clipboard (as a browser refuses a write the
  user did not act for).

```go
ui.Button("Copy").OnClick(func() {
	ui.Current().WriteClipboardThen(link, func(err error) { copied.Set(err == nil) })
})
```
