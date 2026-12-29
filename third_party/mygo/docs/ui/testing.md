# Testing

`ui.NewTester` runs a view without a window, as fast as a unit test: it
mounts the view once, lays out and paints frames in memory, finds
elements by their text or `Label`, and clicks, types, scrolls and presses
keys.

```go
func TestCounter(t *testing.T) {
	count := ui.NewSignal(0)
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			ui.Textf("%d", count)
			ui.Button("Increment").OnClick(func() {
				count.Update(func(n int) int { return n + 1 })
			})
		})
	}, 320, 240)
	if err := tt.Click("Increment"); err != nil {
		t.Fatal(err)
	}
	if count.Peek() != 1 || !tt.HasText("1") {
		t.Errorf("count %d, texts %q", count.Peek(), tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}
```

Elements are found by their `Label`, or by their text for text elements:
`tt.Click("Close")`, `tt.Find("Volume")`, `tt.Focused("Name")`. Lookups
search layers on top (dialogs, popovers, menus, toasts) before the main
view, skipping hidden and exiting elements. `Find(s)` returns the box the
element **shows** in, as `Element.Bounds` does: moved, scaled and turned by
the poses of it and its ancestors, a `Draggable`'s offset, and an `Enter`
or a transition on its way. So a test of something dragged or posed needs
no `Ref` to find it; for where the layout put it, settle the motion first
(`tt.Advance(time.Second)`).

`Click`, `Hover`, `Focus` and `RightClick` target the center of that box
and return an error if no matching element exists. When several elements
show `s`, `Click` clicks the one a user means: the first, in `Find`'s
order, that takes clicks (a button, a row with `OnClick`, a field, or
what is inside one, as a button's text) and that a click at its center
reaches, nothing covering it; else the first that takes no clicks and
that nothing taking clicks covers. A button labeled "Save" is clicked
rather than a toast saying "Save" above the view. When every match is
covered (by a dialog's backdrop, a popup), `Click` returns an error and
sends nothing; `ClickAt`, `RightClickAt`, `MoveTo`, `Press` and `Release`
send input at explicit `ui.Point` coordinates, whatever is there.

## What a tester does

- **Pointer.** `tt.Click`, `tt.ClickAt(p)`, `tt.ClickCount(p, clicks)` (2
  for a double click, 3 for a triple click), `tt.RightClick`,
  `tt.RightClickAt(p)`, `tt.Hover`, `tt.MoveTo(p)`, `tt.Press(p, mods)`
  and `tt.Release(p)`, `tt.PressButton(p, button, clicks)` and
  `tt.ReleaseButton(p, button)` (button 0 primary, 1 secondary),
  `tt.HoldModifiers(mods)` for modifier keys held during pointer events,
  `tt.UsePointer(pointer, pressure)` for the device the presses come from
  (a pen at a pressure, for `PointerEvent.Pointer` and `Pressure`),
  `tt.Drag(from, to)`, `tt.Scroll(p, dx, dy)` (precise touchpad scroll),
  `tt.Wheel(p, dx, dy, precise, mods)` (precise DIPs or mouse wheel lines
  of 40 DIPs each), `tt.SendScroll(p, ev)` (a `ScrollEvent` as the
  platform sends it, its `Phase` and `Momentum` too, to play a touchpad's
  gesture from `ScrollBegan` to `ScrollEnded`), and `tt.Pinch(p, scale)`.
- **Touch.** `tt.FingerDown(p)`, `tt.FingerMove(p)`, `tt.FingerUp(p)`,
  `tt.FingerCancel()` (panning, flinging and overscroll, as on phones),
  `tt.FingersMoving()` (whether a fling or bounce is still running),
  `tt.EditMenu()` and `tt.Magnifier()` (the system's edit menu over a
  text a finger edits, and its magnifier as a finger drags a handle), and
  `tt.Touch(id, phase, p)` for multi-touch `OnTouch` handlers.
- **Drag and drop.** `tt.DragFiles(p)`, `tt.DragFilesOut()`,
  `tt.DropFiles(p, paths...)`, `tt.DragData(p, data, ops)`,
  `tt.DragDataOut()`, `tt.DropData(p, data, ops)`, `tt.DataDrag()` and
  `tt.FinishDataDrag(result)`.
- **Keyboard and text.** `tt.Key(mods, key)`, `tt.KeyUp(mods, key)`,
  `tt.KeyPress(mods, key)` and `tt.KeyRelease(mods, key)` (setting
  `KeyEvent.Physical`), `tt.KeyRepeat(mods, key)` (the auto-repeat of a
  key held down, for `KeyEvent.Repeat` and `c.ShortcutRepeated()`),
  `tt.Type(s)` (commits text into the focused
  element), `tt.Compose(s, caret)` (IME preedit composition),
  `tt.Command(name)` (Edit/Format menu commands such as `"copy"` or
  `"bold"`), `tt.Focus(s)`, `tt.Focused(s)`, `tt.TextInputActive()` (whether the
  focused element takes text, and whether it turned input methods off),
  `tt.TextCaret()` (where input methods compose), `tt.TextInputState()`,
  `tt.Clipboard()`, `tt.SetClipboard(s)`, `tt.ClipboardData()`,
  `tt.SetClipboardData(d)`, and `tt.FailClipboard(err)` and
  `tt.FailOpenURL(err)`, which make writes of the clipboard and opened
  URLs fail with `err` (for `WriteClipboardThen` and `OpenURLThen`).
- **Menus.** `tt.RightClick` opens a context menu; `tt.Menu()` lists the
  labels of the showing system menu (`"-"` for separators),
  `tt.SystemMenu()` returns it, `tt.ChooseMenuItem("Move to", "Archive")`
  activates an item, and `tt.CloseMenu()` dismisses it.
  `tt.SetSystemMenus(false)` switches to menus drawn in the window, as in
  browsers.
- **The window.** `tt.Resize(w, h)`, `tt.SetScale(s)`, `tt.SetDark(dark)`,
  `tt.SetPreferences(pr)`, `tt.SetReduceMotion(on)`, `tt.SetLocale(tag)`,
  `tt.SetFocused(on)` (window gaining or losing keyboard focus),
  `tt.SetTitleBar(bar)`, `tt.SetVibrancy(on)`, `tt.SetNativeGlass(on)`,
  `tt.SetInsets(top, right, bottom, left)`, `tt.WindowDrags()`,
  `tt.TitleBarDoubleClicks()`, `tt.MaximizeButton()` and
  `tt.DragRegionAt(p)`.
- **What it shows.** `tt.Texts()` (the texts shown and the elements'
  labels, with what text inputs and text areas hold, typed or set, a
  password's as its bullets, but not placeholders), `tt.HasText(s)` (a text or a label with `s`
  in it: "3 items" of "Deleted 3 items"), `tt.HasExactText(s)` (one that
  is `s`, whole, which a test that "page /a" went while "page /a/b"
  shows needs), `tt.Find(s)`,
  `tt.Checked(s)`, `tt.Cursor()`, `tt.OpenedURLs()`, `tt.WebViewAt(p)`
  (the [web view](web-view.md) taking the pointer at `p`, nil for none;
  a test shows a `*ui.TestWebView` where the app shows a window's),
  `tt.AccessAll()` (what assistive technology reads), `tt.Image()` (renders the last frame to an
  `*image.RGBA` on the CPU, over the `Page` of each `TestWebView` it shows), and `ui.Render(view, w, h, scale)` (renders
  a single frame without keeping a tester).
- **Frames and time.** `tt.Frame()` drains posted callbacks (`c.Post`),
  moves the clock on by 16 ms, runs due timers (`c.After`), and lays out
  and paints a frame. A tester has a virtual clock that starts at a fixed
  time, `time.Unix(1_000_000, 0)`, not the current time (so a run on any
  day does the same; `TesterOptions.Now` starts it elsewhere; `tt.Now()`
  reads it), and stands still until a step moves it: never sleep in tests, advance the clock
  instead. `tt.Advance(d)` moves it by `d`, running the frames due on the
  way at their times, as a window draws them: one each 16 ms while
  something moves or asks for a frame (an animation, a glide, a frame
  loop), and one as a timer comes due. It then runs a frame, so it moves
  the clock by `d` + 16 ms in all, and **every step that sends input or changes the window
  (`Click`, `MoveTo`, `Press`, `Release`, `Key`, `Type`, `Resize`…) ends
  with a frame, moving the clock on by 16 ms**: a drag of five moves
  takes 80 ms, which a velocity measured from it (a throw, a fling)
  reflects. `tt.Animating()` reports whether transitions are moving and
  `tt.FrameRequested()` whether the last frame asked for another (or
  callbacks were posted):

  ```go
  tt := ui.NewTester(panelView, 320, 240)
  tt.Click("More")
  tt.Advance(100 * time.Millisecond) // mid-transition
  tt.Advance(time.Second)            // settled
  if tt.Animating() || tt.FrameRequested() {
  	t.Error("the panel keeps asking for frames")
  }
  ```

**Code under test reads one clock: the tester's.** `c.Now()` in the
view, its handlers and what `c.After` runs gives the tester's clock,
which `tt.Now()` returns, and never `time.Now()`. A test that calls
the app's logic itself hands it `tt.Now()` too. Mixing the two clocks
is a mistake no tester can catch, since `time.Now()` is the system's,
but the default start (January 1970) makes it loud: a duration between
a time of one clock and a time of the other is about 56 years, or minus
that, never a few milliseconds that pass unnoticed. Code that keeps a
time between calls (a toast's clock measuring how long it was shown)
and goes negative or decades ahead in a test was given both:

```go
// Wrong: the view's Watch ticks at c.Now(), the test at time.Now().
a.tick(time.Now())
// Right: one clock.
a.tick(tt.Now())
tt.Advance(time.Second)
a.tick(tt.Now())
```

Code that must read the time outside a view, with no `ui.Context` at
hand, takes a clock (a `func() time.Time` field, `time.Now` by default)
that the test sets to `tt.Now`.

Each tool answers its own question:

| Question | Tool |
|---|---|
| Is anything moving? | `tt.Animating()`: transitions, frame loops (`OnFrame`), animated values, timelines |
| Will the window draw again on its own, now? | `tt.FrameRequested()`: the last frame asked for another, or callbacks are posted. A timer waiting (`c.After`, a tooltip's delay, a toast's time) asks for no frame until it is due, so a window waiting only for one is at rest and this is false |
| Is something scheduled for later? | `tt.Timers()` counts the timers set, and `tt.NextTimer()` says how long until the first is due: what to `Advance` by |
| How many frames did work? | `tt.Stats().Frames`, compared before and after: it counts the frames that laid out or painted something, not the frames a tester ran (`tt.Frame()` with nothing to do counts none). Count a frame budget this way, and the other `Stats` counts for the work in them |

## Work budgets and untracked reads

Because 1.0 views are retained and driven by signals, tests can assert
both correctness and frame cost by counts rather than wall-clock time.

`tt.Stats()` returns a `ui.Stats` with cumulative counts for the tester:
`Frames`, `Made` (nodes created), `Measured`, `Arranged`, `Shaped` (texts
shaped), `Painted`, `Reused` (subtrees copied from the last frame),
`Moved` (subtrees copied translated), and `Bindings` (bindings and
effects run). Snapshot `tt.Stats()` before and after an action to check
that a change only touches what it should:

```go
before := tt.Stats()
count.Set(2)
tt.Frame()
after := tt.Stats()
if after.Made != before.Made {
	t.Errorf("updating text made %d nodes", after.Made-before.Made)
}
```

`tt.Untracked()` returns file and line locations where a signal, or a
value of the window read like one (`c.Theme()`, `c.Preferences()`,
`c.Zoom()`, `c.Modifiers()`, `c.Direction()`), was read
in a view body outside any binding or effect since the tester was
created — reads that run once and never update. Checking `tt.Untracked()`
at the end of a test catches forgotten closures or missing `Peek()` calls.
`tt.OwnedWrites()` returns where signals were written in a body, an
`Effect`, a memo or a binding, and `tt.StaticEffects()` where a
`ui.Watch` or `ui.Effect` was made whose first run read no signal, so
that it never runs again: a compute that returns on a plain Go value
before reading any signal ([data](data.md#effects-and-where-signals-are-written)).
`tt.StoreWrites()` returns where a store's `Update` found a part that a
view reads changed outside `Update` ([data](data.md#reads-and-writes-that-go-wrong)).
`tt.DisposedMemos()` returns the memos used after the component that
made them went, each once: a `Get` or `Peek` of one, with where it was
read and where the memo was made, and a binding, effect or memo still
depending on one once the teardown that disposed it ended. Such a memo
keeps its last value for good ([views](views.md#state)). The reports are
disabled in builds with `mygo_noinspector`.

`tt.Remakes()` returns what the view's `Dynamic`s and `DynamicOn`s made,
in order: a `ui.Remake` for each that ran, each frame, with where it was
called (`At`), why (`Cause`: `RemakeMount` for its first run,
`RemakeRead`, `RemakeKey`, or `RemakeSameKey` for a key that changed but
prints the same, equal by identity alone; for a pointer key, a new
pointer printing as the last three changes in a row, the copy a memo
makes, as things that look alike may be told apart on purpose), and the
nodes it made
(with the rows a list under it mounts as the frame lays it out),
retired, and left playing their `Exit`. A boundary made by another's run
of the same frame says so (`Inside`), whose `Made` counts its nodes. A
remake throws away what showed, with its sizes and state, so a settle
that changed nothing should make none:

```go
n := len(tt.Remakes())
ver.Set(ver.Peek() + 1) // a settle that changes nothing shown
tt.Frame()
for _, r := range tt.Remakes()[n:] {
	if r.Remade() {
		t.Errorf("%s made %d nodes anew (%s)", r.At, r.Made, r.Cause)
	}
}
```

## Accessibility

`tt.AccessByRole(role, name)` finds an element by its role and accessible
name, as Testing Library's `getByRole` ("" for any name),
`tt.AccessNamed(name)` by its name alone, and `tt.AccessAll()` lists every
element in reading order, each a `ui.AccessInfo` with its `ID` (the same
from frame to frame) and `ParentID` (0 for a root), role, name,
value, states (`Checked`, `Selected`, `Disabled`, `Expanded`, etc.),
properties and, for a text field, its selection, formats and lines
([accessibility](accessibility.md#testing)).
Its `Bounds` is what shows of the element, cut by the scroll containers
and clips around it (W and H 0 where none shows, `Offscreen`), and its
`UnclippedBounds` the whole box, also of a row past a scroll's fold: to
check the size of every element of a view without scrolling to each.
Reading them does not run a frame.

```go
if a, ok := tt.AccessByRole(ui.RoleButton, "More"); !ok || !a.Expanded {
	t.Errorf("More: %+v", a)
}
```

`tt.UseScreenReader()` has the window read as by a screen reader, after
which `tt.Announcements()` returns the texts the view announced since it
was last called, from `c.Announce`, toasts and live regions (what is
added to a `RoleLog` and a `RoleStatus`'s new text); `tt.Alerts()`
returns what a `RoleAlert` read out at once:

```go
tt.UseScreenReader()
tt.Click("Export")
if got := tt.Announcements(); !slices.Equal(got, []string{"Exported 12 photos"}) {
	t.Errorf("announced %q", got)
}
```

## Starting settings

`ui.NewTesterWith(view, w, h, opts)` makes a tester as `NewTester` does,
with the settings of `ui.TesterOptions` from the first frame, which the
view's first run sees: `Dark`, `ReduceMotion`, `Preferences`,
`FontRendering` (on Linux, to test a desktop's Pango font rendering such
as hinted metrics or subpixel antialiasing instead of GTK 4's automatic
default), and `Now`,
the time the virtual clock starts at, so that a drawing that reads the
time draws the same pixels in every run:

```go
tt := ui.NewTesterWith(view, 400, 300, ui.TesterOptions{
	Dark: true,
	Now:  time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC),
})
```

Fonts are read from the process's environment the first time text draws.
A test that changes `XDG_CONFIG_HOME`, `FONTCONFIG_FILE` or another font
setting calls `golden.ResetTextFonts` after the change, before its first
Tester, so that its images do not depend on the tests before it;
`apptest.ResetTextFonts` does the same for an app's windows.

## Closing a tester

A tester the test no longer reaches goes with it. `tt.Close()` closes
its window as an app's closes, disposing of what its view made: a view
reading something that outlives the test, as a signal of the app's or a
message in the app's language, keeps its tester until it closes.

```go
tt := ui.NewTester(view, 320, 240)
t.Cleanup(tt.Close)
```

## Tests in parallel

Every view in a process shares one graph of signals, which runs on one
goroutine at a time, so tests that run in parallel (`t.Parallel`) and use
testers, `Recorder`s or signals take turns: each calls `ui.TakeTurn(t)`
first, and then has the graph alone until it ends.

```go
func TestCounter(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	tt := ui.NewTester(counter, 320, 240)
	// …
}
```

Tests that use the graph run one at a time this way, while the package's
other parallel tests run beside them. A subtest takes a turn while its
test holds one, and keeps it from the test's other subtests; a test whose
subtests run in parallel takes no turn itself, as they could not start
until it ended. Tests that do not call `t.Parallel` run one at a time and
need no turn. Testers of two tests making frames at once panic, saying to
take turns, rather than corrupt the graph they share.

## The window and the system

`tt.SetWindowActive(false)` draws the window as one behind others,
`tt.SetWindowHidden(true)` hides it, `tt.SetRegion(r)` changes the
user's formats, and `tt.SetPreferences(p)` the desktop's settings, each
as the system would, for the signals of `c.WindowActive()`,
`c.WindowHidden()`, `c.Region()` and `c.Preferences()`.
`tt.SetScale(s)` simulates a change of display scale and updates
`c.Scale()` without changing the window's size in DIPs.
`tt.SetZoom(z)` zooms the content as `c.SetZoom` does; the tester's
coordinates stay the window's: `Find`, `ClickAt`, `MoveTo`, `Scroll`,
`Access` and `TextInputState` are in its DIPs, `z` times the view's.

## Testing the app's wiring

A tester runs a view, not what the app asks of the desktop around it: the
dialogs, notifications, badge and windows of the code that wires the app
up. Package `apptest` runs that code in the app's own tests, on a fake
desktop, answering its dialogs and recording the rest ([Desktop
APIs](../native.md#testing)).

## Testing the built app

A tester runs a view inside `go test`. To test the app as built, with its
real windows, from another process, as an end-to-end test runner or an
agent does, import the [automation plugin](../plugins/automation.md) into
a test build: it reads the elements of every window by their labels or
their `Element.Key`, acts on them, and drives the app over its socket.
