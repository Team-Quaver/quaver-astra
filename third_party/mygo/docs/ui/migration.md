# Migrating to 1.0 `ui`

MyGo 1.0 replaces the immediate-mode `ui` engine with a retained,
signal-based engine. Before 1.0, your view function (`func(c *ui.Context)`)
ran on every frame and rebuilt the whole tree whenever anything changed.
In 1.0, a view (`func()`) **runs once** when the window opens; elements
last as long as they stay mounted, and only the properties bound to
changed signals update, lay out and paint.

## What changed at a glance

| Pre-1.0 (immediate mode) | 1.0 (retained, signal-based) |
|---|---|
| `func(c *ui.Context)` runs every frame | `func()` runs once; window services via `c := ui.Current()` |
| `ui.Column(c)`, `ui.Button(c, "Save")` | `ui.Column()`, `ui.Button("Save")` (implicit parent stack) |
| Plain struct fields or `ui.Local(el, key, init)` | `ui.NewSignal(v)`, `ui.NewSignalFunc(v, eq)`, `ui.NewMemo(fn)` |
| `if ui.Button(c, "Save").Clicked() { ... }` | `ui.Button("Save").OnClick(func() { ... })` |
| Bound pointers (`ui.TextInput(c, &draft)` + `.Submitted()`) | Signals (`ui.TextInput(draft).OnSubmit(...)`, `ui.Checkbox(done, "Done")`, `ui.Slider(vol, 0, 1)`) |
| Plain `if` and `for` in the view body | `ui.Show`, `ui.For`, `ui.Dynamic` |
| Fluent style methods (`.Padding(16).Gap(8).Bold()`) | style attributes, `.Style(s.Padding(16), s.Gap(8), s.FontWeight(s.Bold))` with `s "github.com/egoist/mygo/style"`, bundled with `s.Of` |
| `ui.Grid(c).ColumnTracks(ui.FitContent(), ui.Fr(1)).ColumnSpan(2)`, `.Wrap()`, `.GapX(8)` | `s.Columns(s.Tracks(s.FitContent(), s.Fr(1)))`, `s.ColumnSpan(2)`, `s.Wrap(true)`, `s.GapX(8)` in the child's or container's style |
| `if row.Hovered() { row.Background(t.SurfaceHover) }` | `s.Hover(s.Background(s.Palette.SurfaceHover))` (also `s.Pressed`, `s.Focused`, `s.FocusVisible`, `s.Disabled`, `s.Checked`, `s.Invalid`) |
| `t := c.Theme(); ...Background(t.Surface)` | `s.Palette.Surface`, `s.LightDark(light, dark)`, and `t.Resolve(color)` |
| `ui.Handle` + `.Bind(&h)` for identity across frames | `ui.Element` lasts as long as the element (`.Ref(&el)`, `el.Focus()`, `el.Bounds()`, `el.Valid()`) |
| `ui.Local` + `io.Closer` / `OnUnmount` | `ui.Effect` and `ui.OnCleanup` |
| `c.Services()` / `win.Update(...)` from goroutines | Capture `c := ui.Current()` before starting the goroutine, then `c.Post(func() { ... })` (or `win.Update`) |
| `ui.Text(c, fmt.Sprintf("%d items", app.n))` | `ui.Textf("%d items", count)` or `ui.Text(func() string { ... })` |
| `Draw` ran on every frame rebuild | `Draw` does not track signals; read with `Peek` and call `el.Repaint()` from an `Effect` or handler |

## Silent changes

Most of 1.0's changes stop the build, and the compiler points at them.
These do not, or the compiler's error points the wrong way: a name that
stayed with another meaning, or a call that keeps its signature and does
something else. Check each one your app uses.

### Names that mean something else

These names of the old `ui` are still there, for something else, so the
error you get names the new thing:

| Pre-1.0 | 1.0 |
|---|---|
| `ui.Effect`, a shader effect (`el.Effect(fx)`) | `ui.ElementEffect`; `ui.Effect(fn)` runs a function again when the signals it read change |
| `ui.Current`, an aria-current kind (`ui.CurrentPage`…) | `ui.AccessCurrent`; `ui.Current()` returns the window's `*ui.Context` |
| `ui.Placement`, where a timeline's tween starts (`ui.AtTime`…) | `ui.TweenPlacement`; `ui.Placement{Side, Align, Offset}` places popovers and menus |
| `ui.Transition`, how a router's pages replace each other (`ui.TransitionFade`…) | `ui.PageTransition` (`ui.PageAuto`, `ui.PageFade`, `ui.PageMatch`, `ui.PageNone`); `ui.Transition` animates an element's style (see [Animation](#animation)) |
| `ui.Selector`, what `ListState.Selection` took | `*ui.Set[K]` for a selection of several; `ui.Selector[K]` (`ui.NewSelector`) tells many readers whether a signal equals their key |
| `ui.Transform`, a 2D or 3D transform | `ui.Matrix`; `p.Transform(m, fn)` is a method of the painter |

```go
// Pre-1.0
var fx ui.Effect = wave.Effect(opts)
var place ui.Placement = ui.AtTime(500 * time.Millisecond)
router.Transition = ui.TransitionFade

// 1.0
var fx ui.ElementEffect = wave.Effect(opts)
var place ui.TweenPlacement = ui.AtTime(500 * time.Millisecond)
router.Transition = ui.PageFade
```

### Same call, new behavior

These compile as they are, or nearly, and do something else:

- **The zero `ui.Matrix` collapses the plane.** The zero `ui.Transform`
  changed nothing; a `ui.Matrix` left unset draws nothing through
  `p.Transform`. Start from `ui.Identity`, or from `ui.Translation`,
  `ui.Rotation`, `ui.Scaling` or `ui.Skewing`.
- **`style.Color{R, G, B, A}` literals are ignored by style attributes.**
  `style.Color` carries an unexported `set` flag so style attributes can
  tell an unset zero color from a set one. Struct literals leave `set`
  false (`IsSet() == false`), so `s.Background(s.Color{R: 255, A: 255})`
  compiles and draws nothing. Construct colors with `s.RGB`, `s.RGBA`,
  `s.Hex`, `s.Oklch`, `s.P3` or `s.Transparent`.
- **`s.Palette.X.Mix(…)` and `.Over(…)` blend as black.** Palette tokens
  are symbolic placeholders with zero RGB channels resolved at paint time:
  only `.Alpha(…)` keeps the token. Calling `.Mix`, `.MixOklab` or
  `.Over` on a `s.Palette` color blends against black. Blend concrete
  colors from `c.Theme()` (for example `t.Surface.Mix(t.Accent, 0.2)`),
  resolve a token first with `c.Theme().Resolve(s.Palette.X)`, or use
  `s.LightDark(light, dark)`.
- **`ui.Auto` (auto margins) is `s.AutoMargin`, not `s.Auto`.** `s.Auto`
  is a `style.Length` (`s.Width(s.Auto)`); automatic margins take
  `s.AutoMargin` (`s.Margin(0, 0, 0, s.AutoMargin)`).
- **`p.Stroke(r, color, radius, width)` is `p.Border(r, color, width,
  radius)`.** Radius and width swap places, both `float32`: rename the
  call and the border is as wide as its corners were round.
- **`Tab()` and `Segment()` take no index.** `TabsParts.Tab(i)` and
  `SegmentedParts.Segment(i)` are `Tab()` and `Segment()`: the first call
  makes tab 0, the next tab 1. Make them in the order of the indexes.
- **`el.Focus()` gives the focus once.** Called in every frame, it kept
  the focus on the element; it now gives it once, as the call runs, and
  returns nothing. In a view, use `el.AutoFocus()`, which focuses the
  element as it first shows; call `Focus()` from handlers.
- **`TimelineOptions.Paused` only starts a timeline paused.** It held the
  playhead while it was set; now the timeline holds until `Play()`. Pause
  and play it with `tl.Pause()` and `tl.Play()` from handlers.
- **A `ui.Transition` animates fewer properties by default.** The old
  `ElementTransition` with no property named animated them all, position
  and size included; a `ui.Transition` with none named animates what
  paints (colors, opacity, radius, shadows, clip, pose), and position and
  size only when named (`Position: true`, `Size: true`). Its zero
  `Animation` is `ui.Smooth`'s spring, not 200 ms easing out. `mygo
  migrate-ui` keeps what an `ElementTransition` literal did: it names
  `Position`, `Size`, `Colors` and `Shadow` where the literal named
  nothing, and writes the 200 ms easing out where it set no `Duration`.
- **`ui.DecodeBitmap` reads PNG, JPEG and GIF.** WebP and BMP return an
  error (so do `DecodeImage` and `DecodeBitmapScaled`): markdown images
  in those formats show their alternative text, and network images their
  placeholder.
- **`ui.TouchStationary` is gone**, so `TouchEnded` is 2 and
  `TouchCanceled` 3: phases stored as numbers change meaning.
- **`ScrollIntoViewOptions` has one `Align`** for both axes, in place of
  `Block` and `Inline`; zero scrolls as little as shows the element.
- **Window values are read like signals.** `c.Theme()`,
  `c.Preferences()`, `c.Zoom()`, `c.Modifiers()` and `c.Direction()` keep
  their signatures: read in a binding, a memo or an effect, they are
  followed; read in a view's body, which runs once, they are what they
  were as the view was made, and `Tester.Untracked` and `mygo vet` report
  the read as they report a signal's (`ui.Untrack` reads once on
  purpose). `c.Size()`, `c.SafeArea()`, `c.WindowActive()`
  and the others that change return a `ui.Reader` (see [The window's
  context](#the-windows-context)).
- **A language change can make a view anew.** A message the body shows
  as it said it (`ui.Text(locales.Title())`, a button's or a check box's
  label) follows the language in place, as every message did when the
  view ran each frame. A body that made other text of the language (a
  message joined with other text, `fmt.Sprintf`, a date formatted with
  `c.Locale()`) is made again as the language changes: the app's signals
  and the state it gives widgets stay, but the signals the body made
  itself and an open menu start again. Make such text in a binding to
  keep them (see [When the language
  changes](../i18n.md#when-the-language-changes)).
- **What the layout tells is empty in a view's body.** `el.Bounds()`,
  `el.Shown()`, `el.InView(…)` and `el.Truncated()` describe the last
  frame; a view runs before the first one. Read them in handlers,
  bindings or effects. `el.Bounds()` is read once, followed by nothing:
  a binding following an element's size reads `el.Size()`, a
  `ui.Reader[ui.Size]`.
- **A row function runs once per row.** `ListRow.Index()` and
  `Selected()` are followed in bindings; read in the row function's body
  they are what they were as the row was made.
- **`Recorder.Frame(at, fn)` no longer builds the view.** The view runs
  once; `fn` changes state before the frame, and a frame that changes
  nothing returns the scene of the frame before.
- **A watch that returns on a plain value before reading a signal never
  runs again.** The old view ran every frame, so
  `if !dragging { return }` read `dragging` again in the next one. A
  `ui.Watch`'s compute, an `Effect` or a memo follows only the signals
  its last run read: one whose first run returns on a plain Go value
  has read none, depends on nothing, and never runs again, even once
  `dragging` is true. Read the signals first, or keep the value in a
  signal (see [Effects](data.md#effects-and-where-signals-are-written)).
  Development builds log such a `Watch` or `Effect` with where it was
  made, `Tester.StaticEffects()` returns those places, and `mygo vet`
  flags the plain shape.
- **Tests in parallel take turns.** Every view of the process shares
  one graph of signals, so a test that calls `t.Parallel` and uses a
  `Tester`, a `Recorder` or signals calls `ui.TakeTurn(t)` first; it
  then waits for the tests that took a turn before it to end (see
  [Testing](testing.md#tests-in-parallel)).
- **The `Tester`'s clock starts at a fixed time**, `time.Unix(1_000_000,
  0)`, not the current time: what reads the time (`c.Now`,
  `Painter.Now`) does the same on every run. `TesterOptions.Now` starts
  it elsewhere. Every step that sends input ends with a frame that moves
  it on by 16 ms, and `Advance(d)` moves it by `d` and that frame.

In the packages beyond `ui` (see [Packages beyond
`ui`](#packages-beyond-ui)):

- **`ui/editor`: set a field, then call `Refresh`.** The editor reads its
  `State`'s and `DiffState`'s fields as it is made; a field changed
  later shows once you call `st.Refresh()` (`d.Refresh()`). The methods
  refresh by themselves.
- **`ui/command`: make the state with `command.NewState()`.** `Open` and
  `Query` are signals, and a zero `command.State` panics.
- **`ui/markdown` reads its options as each block shows**, and runs
  `CodeBlock` and `Code` once per block. Without `OnLink`, a link to a
  path no longer goes through the surrounding `ui.Router`.
- **`ui/richtext`'s `Document` is for the main thread.** It had a mutex;
  post edits from goroutines with `c.Post`.
- **`ui/mobile`: `Zoom.Rotation` is in degrees**, not radians.
- **`ui/netimage.Image(url)` loads the URL it was made with.** It no longer
  follows a URL that changes: key the element by the URL.
- **`plugins/glass`: `Group.Merge` 0 means 24**, the default blend; a
  negative `Merge` keeps panes apart, as 0 did.
- **`plugins/render`: a composition's view runs once**, not on every
  frame: what moves with the frame goes in bindings, and a volume that
  changes is a `VolumeFunc`.
- **`plugins/terminal` gets keys before the window's shortcuts**:
  `Options.OnKey` sees them first, then the terminal's keybinds and the
  program, and only keys they leave reach `ui.Shortcut` (Command keys on
  macOS still go to the app's shortcuts).
- **`plugins/updater`'s `Plugin` and `New` show the native UI window** of
  the former `updater/native`, which is gone, as is the window drawn by a
  web page: an app of web views using the updater now links native UI.

## Migrating with `mygo migrate-ui`

`mygo migrate-ui [dir]` rewrites the Go files under the directory (the
current one by default) from the old API toward 1.0. By default it only
lists the files it would change and the TODOs it would leave; run it
again with `-write` to apply them, then review the diff. It skips what
`go build ./...` leaves out (directories starting with `.` or `_`,
`testdata`, and other modules, as worktrees kept under the app), and
`vendor`, `node_modules` and `build`; a second run changes nothing.

It rewrites what is mechanical:

- `c *ui.Context` parameters go, and so do the `c` arguments of `ui`
  calls and of your own functions that took the context (`ui.Box(c)`
  becomes `ui.Box()`). A view that still uses `c` starts with
  `c := ui.Current()`.
- Chains of style methods on an element become one `Style` call of
  attributes: `.Padding(16).Gap(8).Bold()` becomes
  `.Style(s.Padding(16), s.Gap(8), s.FontWeight(s.Bold))`, importing
  package `style` as `s` (or by its name when `s` is taken in the file).
  `.Radius(0)` is `s.Radius(0)`, and a transparent color
  `s.Transparent`.
- Names that moved follow: `ui.Hex`, `ui.RGBA`, the alignments and the
  other values of package `style` (`ui.Auto` becomes `s.AutoMargin`,
  `ui.ScrollAlign` `s.Alignment`), whose colors keep their methods
  (`Alpha`, `Mix`, `Over`); the theme's colors (`t.Surface`,
  `c.Theme().Accent`) become `s.Palette`'s except inside `.Mix`,
  `.MixOklab` or `.Over` (where palette tokens would blend as black).
  Renamed elements take their new names (`ui.Scroll` is `ui.ScrollView`,
  `ui.Progress` is `ui.ProgressBar`).
- A plain `if el.Clicked() { … }` (no init, no `else`, no `return` or
  `break` out of it) becomes `el.OnClick(func() { … })`, `Submitted()`
  `OnSubmit`, and `c.Shortcut(mods, key)` `ui.Shortcut(mods, key,
  func() { … })`. `c.Key(k)` becomes `.Key(k)` on the element.
- `ui.Text(fmt.Sprintf(…))` becomes `ui.Textf(…)`.
- Grids become boxes with `s.Columns` (`ui.Grid(c).Columns(3)` is a
  `ui.Box` with `s.Columns(s.Repeat(3, s.Fr(1)))`, `ColumnTracks` and
  `RowTracks` `s.Tracks(…)`), and a grid's children keep their
  `s.ColumnStart`, `s.ColumnSpan`, `s.RowStart` and `s.RowSpan`.
  `.Wrap()` on a row is `s.Wrap(true)`; `.Gradient(from, to, angle)` is
  `ui.GradientFill(ui.LinearGradient{…})`.
- Methods that became style attributes of text inputs follow them:
  `.PlaceholderColor(c)`, `.CaretWidth(w)`, `.CaretColor(c)`. The
  `.Style(…)` goes after the methods of the element's own type, such as
  a text input's `.Placeholder(…)` (see [Methods of one kind of element
  come first](#methods-of-one-kind-of-element-come-first)).
- `ui.ScrollHorizontal(c)` and `ui.ScrollBoth(c)` become a
  `ui.ScrollView()` with `s.Direction(s.Horizontal), s.Overflow(s.ScrollX)`,
  or `s.Overflow(s.ScrollBoth)`.
- Names that 1.0 gave to other things take their new names
  (`ui.ElementEffect`, `ui.AccessCurrent`, `ui.AccessRole`,
  `ui.PageTransition` and `ui.PageFade`…, `ui.Matrix`, with
  `ui.Transform{}` becoming `ui.Identity`), and so do others renamed
  (`ui.KeyboardKind`…).
- `p.Stroke(r, c, radius, width)` becomes `p.Border(r, c, width, radius)`,
  and `p.Transform(t, ox, oy, fn)` `p.Transform(t.Around(ox, oy), fn)`.
- `TabsBase` and `SegmentedBase` lose their count, and `Tab(i)` and
  `Segment(i)` their index.
- `.Shrink(0)` becomes `s.NoShrink(true)`, and another factor
  `s.Shrink(f)`: `s.Shrink(1)` too, which lets a widget that keeps its
  size, as a check box or a tab, shrink, as `.Shrink(1)` did.
- `.Transition(ui.ElementTransition{…})` becomes
  `ui.Animate(&ui.Transition{…})` animating what it did (see [Silent
  changes](#same-call-new-behavior)); one with an `Enter` or an `Exit`
  gets a TODO, as they are the attributes `s.Enter` and `s.Exit`.
- `plugins/updater/native`'s `Plugin` and `New` become
  `plugins/updater`'s, which show its window.
- In other packages: `doc.SetAlign(ui.Center)` becomes
  `doc.SetAlign(richtext.AlignCenter)`, `richtext.DefaultTheme(t)`
  `richtext.DefaultTheme()`, `glass.NewGroup(c)`
  `glass.NewGroup(glass.Group{})`, and optional colors given as pointers
  (`&t.Surface`) become values.
- `ui.RichText(c, spans…)` of `ui.Span` literals becomes a
  `ui.RichText(func() { … })` of `ui.Text` runs, and its `.Children(fn)`
  goes inside it; spans given otherwise become `ui.Spans(…)`. The look
  of every `ui.Span` literal moves into its `Style` (see
  [Rich text](#rich-text)).

What needs a decision gets a `// TODO(mygo 1.0): …` comment above it,
and the command lists each with its file and line:

- state a handler changes, which the view now reads only once: keep it
  in a signal and give the elements showing it the signal or a
  function;
- pointers given to inputs (`ui.TextInput(&draft)`), which take signals;
- `if`, `for` and `switch` statements that make elements and go by
  state (a field of your app, a pointer, a variable of the package, a
  query of `ui`, or a local made of those), which now run once:
  `ui.Show`, `ui.For` or `ui.Dynamic`. Those going by a plain parameter,
  a constant or a literal are left as they are;
- polls and APIs that are gone (`Hovered()`, `DoubleClicked()`,
  `ui.Local`, `ui.Handle`…), with what replaces them (see
  [What 1.0 leaves out](#what-10-leaves-out));
- style methods called on an element after it is made;
- style methods given values that change, such as a field of your app
  or a frame's `Interpolate`: the attribute they become is made once, so
  give it a function instead (`s.Width(func() s.Length { … })`);
- the [silent changes](#silent-changes) it can find: `Tab()` and
  `Segment()` called in the order of their old index, `Focus()`,
  `AlertDialog`'s result, `Switch`'s label, `TooltipBase`'s text,
  `ui.Placement`, `ui.Selector`, `ui.Pose`'s `Fade`, the readers that
  `c.Size()`, `c.WindowActive()`, `el.InView()` and `el.Truncated()`
  return, and `c.After(d)`;
- what rich text has in other ways in 1.0: `DrawObjects`, and a span's
  `Lang` or `NoLetterSpacing`.

A file that imports `ui` with a dot is left as it is. Once the TODOs are
done, run `mygo vet`.

## Checking with `mygo vet`

`mygo vet [dir]` runs Go vet, then checks native UI for the mistakes the
1.0 model makes possible (see [the CLI](../cli.md#mygo-vet)). Each
finding has a file and a line:

- **Reads outside a binding.** A signal's `Get` (a memo's, a
  `Selector`'s `Is`, an `Async`'s or a router's reads) in a view's or
  component's body runs once, as the element is made, and never updates:
  pass the signal or a function to the property, read it in `Show`,
  `For`, `Dynamic`, `Watch` or `Effect`, or `Peek` it when once is
  meant. The same goes for formatting a `*ui.Signal` with `fmt`, and for
  the window's values read like signals (`c.Theme()`, `c.Preferences()`,
  `c.Zoom()`, `c.Modifiers()`, `c.Direction()`): read them in a binding,
  or in `ui.Untrack` when once is meant. This is the static twin of
  `Tester.Untracked`.
- **Elements made outside a view.** Making an element in a handler, a
  goroutine, `init` or a package variable panics; in a binding's
  function (a property's, `Effect`'s) it is made again on every change.
  Change a signal and let `Show`, `For` or `Dynamic` make it.
- **`Draw` reading signals.** `Draw` does not track: `Peek`, and call
  `el.Repaint()` from an `Effect`.
- **`ui.Current()` in a goroutine or `init`.** It panics outside the
  window's thread: take it in the view, before starting the goroutine,
  and `Post` back.
- **Writes outside handlers.** Setting a signal while a binding runs
  loops or glitches; in a view's body or an `Effect` it is reported as
  the app runs (`Tester.OwnedWrites`); from a goroutine it races. Write
  in handlers or a `Watch`'s apply, give the signal its value as it is
  made, or `Post` the write. `ui.Refresh` in a body or an effect is
  reported too.
- **Reads in a goroutine.** `Get` there races as a write does, and the
  app panics later, elsewhere: take the value before the goroutine
  starts, or read it in the `Post`.
- **Signals made in a binding.** `ui.NewSignal` in a property's function
  makes a new signal on every change.
- **Watches returning before they read a signal.** A `ui.Watch`'s
  compute or a `ui.Effect` that starts with an `if` on a captured
  variable the code assigns elsewhere, and returns, before reading any
  signal: when its first run returns there it depends on nothing and
  never runs again. Only that plain shape is flagged (a condition that
  calls a function may read a signal); the static twin of
  `Tester.StaticEffects`.
- **Unstable `For` keys.** A constant key, or the address of the item
  the function was given, makes every row the same or a new one each
  time.
- **Attributes that panic.** A state inside a state (`s.Hover(s.Pressed(…))`),
  `s.Enter` or `s.Exit` inside a state, an attribute that changes (given
  a function, signal or memo, `s.When`, `s.Dynamic`, `ui.LiveOpacity`,
  `ui.LivePose`) inside a state or `s.When`, and a function, signal or
  memo given with more values (`s.Padding(fn, 8)`).

The checks follow which function runs where: a function literal passed
to `OnClick` is a handler, to a `Text` property a binding, to `go` a
goroutine; a named function is checked as what its callers make it, and
not at all when that is unknown, so a finding is rarely wrong. Tests
(`_test.go` files) are not checked.

## Before and after

A small counter and filterable list before 1.0:

```go
// Pre-1.0
type App struct {
	count int
	draft string
	items []string
}

func (a *App) view(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Padding(16).Gap(8).Children(func() {
		ui.Text(c, fmt.Sprintf("%d", a.count)).FontSize(32).Bold()
		if ui.PrimaryButton(c, "+").Clicked() {
			a.count++
		}
		if ui.TextInput(c, &a.draft).Placeholder("Add item").Submitted() && a.draft != "" {
			a.items = append(a.items, a.draft)
			a.draft = ""
		}
		if len(a.items) == 0 {
			ui.Text(c, "Empty").TextColor(t.TextMuted)
		} else {
			for i, it := range a.items {
				ui.Text(c.Key(i), it)
			}
		}
	})
}
```

The same view in 1.0:

```go
// 1.0
import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	page  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(8))
	big   = s.Of(s.FontSize(32), s.FontWeight(s.Bold))
	muted = s.TextColor(s.Palette.TextMuted)
)

type Item struct {
	ID   int
	Name string
}

func appView() {
	count := ui.NewSignal(0)
	draft := ui.NewSignal("")
	items := ui.NewSignalFunc([]Item(nil), nil)
	add := func() {
		if text := draft.Peek(); text != "" {
			items.Update(func(xs []Item) []Item { return append(xs, Item{ID: len(xs), Name: text}) })
			draft.Set("")
		}
	}

	ui.Column().Style(page).Children(func() {
		ui.Textf("%d", count).Style(big)
		ui.PrimaryButton("+").OnClick(func() { count.Update(func(n int) int { return n + 1 }) })
		ui.TextInput(draft).Placeholder("Add item").OnSubmit(add)
		ui.Show(func() bool { return len(items.Get()) == 0 }, func() {
			ui.Text("Empty").Style(muted)
		}, func() {
			ui.For(items, func(it Item) int { return it.ID }, func(it Item) {
				ui.Text(it.Name)
			})
		})
	})
}
```

## What 1.0 leaves out

These pre-1.0 APIs have no twin of the same name in 1.0, on purpose:

| Pre-1.0 | 1.0 |
|---|---|
| `el.Hovered()`, `el.Pressed()`, `el.Clicked()`, `Changed()`, `Submitted()` | `Hover`/`Pressed` styles, `.OnHover`, `.OnPress`, `.OnClick`, a signal's `Effect` or `Watch`, `.OnSubmit` |
| `el.DoubleClicked()` | `.OnPointer(func(ev ui.PointerEvent) { … })` with `ev.Kind == ui.PointerPress && ev.Clicks == 2` |
| `el.RightClicked()` | `.ContextMenu(func(m *ui.Menu) { … })`, or `.OnPointer` with `ev.Button == 1` |
| `ui.Local`, `ui.Handle`, `OnUnmount` | `ui.NewSignal` in the component, `ui.Element` with `.Ref(&el)`, `ui.OnCleanup` |
| `ui.ToastBase(c, t)` | `ui.ToastViewportBase(viewport, toast)`: `toast` gets each toast's `ToastParts`; add toasts with `c.AddToast` |
| `p.MeasureText(width, spans…)`, `c.MeasureText` | `ui.ShapeText(s, style, width)` (`p.ShapeText` in a `Draw`) and the layout's `Width` and `Height` |
| `p.TextLine(l, x, y, colorAt)` | `p.TextColored(l, x, y, color, colorAt)` |
| `ui.Grid`, `ui.Fr`, `ui.GridState` | a `ui.Box` with `s.Columns` (`s.Tracks`, `s.Fr`); `ui.GridView` for a long virtualized grid |

These stay, in 1.0's shapes:
`TruncateMiddle`, `TruncateStart` and `PreserveSpaces` are methods of
`ui.Element`; `MaxLength` and `OnPaste` of text inputs and areas, with
`Keyboard`, `ReturnKey` and `Autofill` on areas too; `TextRanges` of
text inputs and areas takes a list, `.TextRanges([]ui.TextRange{r1,
r2})`, or a function, signal or memo giving it, which it follows as the
text changes; a text area's `TrackLines()` returns a
`ui.Reader[ui.TextLines]`, with the same `Count`, `Top`, `Height`, `At`
and `Rows` and the area's `Origin` and `ScrollY`: read it in a `Draw`
and repaint as it changes (`ui.Effect(func() { lines.Get();
gutter.Repaint() })`); `PlaceholderColor`
and `CaretWidth` are style attributes; `CheckboxState`,
`SelectBaseOpen` (with a `*ui.Signal[bool]`), `el.Selected(v)` (the
accent look, which also follows a function, signal or memo),
`TextInputBufferBase`,
`TextAreaBufferBase`, `ui.ImageSize`, `ui.SafeToOpen`, `SVG.WithDark`,
and `Painter.StrokePathConicGradient` keep their names.

## Changes by area

The rest of what changed, by what your app does. Where the compiler
stops, look up the name here.

### The window's context

`c := ui.Current()` gives the window's services. What changes while the
window is open is read as a signal: `c.Size()`, `c.SafeArea()`,
`c.TitleBar()`, `c.WindowActive()`, `c.WindowHidden()`, `c.Vibrancy()`
and `c.Region()` return a `ui.Reader`, whose `Get` in a binding follows
it.

```go
// Pre-1.0
w, _ := c.Size()
if w < 600 {
	ui.Text(c, "narrow")
}
if !c.WindowActive() {
	title.TextColor(t.TextMuted)
}

// 1.0
size := c.Size()
ui.Text(func() string {
	if size.Get().Width < 600 {
		return "narrow"
	}
	return "wide"
})
active := c.WindowActive()
ui.Text("Inbox").Style(s.Dynamic(func() s.Attr {
	if active.Get() {
		return s.Attr{}
	}
	return s.TextColor(s.Palette.TextMuted)
}))
```

`c.Theme()`, `c.Locale()`, `c.Preferences()`, `c.Zoom()`,
`c.Modifiers()` and `c.Direction()` keep their signatures and are read like signals:
followed in bindings, memos and effects, and what they are now when read
in a view's body, which runs once (but the language: a body that reads it
is made anew as it changes, see [Silent
changes](#same-call-new-behavior)). Style with `s.Palette` rather than
the theme's colors, which follows the theme without a binding.

| Pre-1.0 | 1.0 |
|---|---|
| `c.After(d)`, asking for a frame later | `c.After(d, fn)` runs `fn` then, and returns a function cancelling it |
| `c.AnimationFrame()`, `c.Invalidate()` | change a signal; an animated value (`ui.NewAnimated`, `ui.Spring`) or `ui.OnFrame` asks for frames while it moves; `p.RepaintNext()` in a `Draw` |
| `win.Invalidate()` (`*mygo.Window`) to show state a goroutine changed | keep the state in signals and set them in `c.Post` or `win.Update`: `Invalidate` still compiles, but only repaints, and runs no view again (`migrate-ui` leaves a TODO at each call) |
| `c.Services()`'s `ReadClipboard()`, `ClipboardFormats()`, `ReadClipboardData(formats…)` and `WriteClipboardData(data)` | `c.Clipboard().Text()`, `.Formats()`, `.Data(formats…)` and `.SetData(data)`; its `WriteClipboard` and `OpenURL` are the context's |
| `c.OnShortcut(mods, key, fn)`, `c.OnWindowShortcut(…)` | `ui.Shortcut(mods, key, fn)`, which lasts as long as the component making it |
| `c.Focused(h)`, `c.FocusWithin(h)`, `c.Resolve(h)` | `el.Focused()`, `el.FocusWithin()` and `el.FocusVisible()` in a binding, which they run again as the focus moves, or `el.OnFocus(fn)`, on the `ui.Element` itself; the attributes `s.Focused` and `s.FocusVisible` to style it |
| `c.Router()` | the `*ui.Router` you made, or the `*ui.Route` a page's function gets |
| `c.MenuPresentation()`, `c.Valid()` | gone (`SetMenuPresentation` and `TextSystem` stay) |

```go
// Pre-1.0
if ui.Button(c, "Copy").Clicked() {
	c.WriteClipboard(text)
	app.copied = true
	c.After(2 * time.Second) // and check the time on the next build
}

// 1.0
ui.Button("Copy").OnClick(func() {
	c.Clipboard().SetText(text)
	copied.Set(true)
	c.After(2*time.Second, func() { copied.Set(false) })
})
```

### Lists, tables, trees and grids

`ui.List`, `ui.Table`, `ui.OutlineTable`, `ui.Tree` and `ui.GridView`
take the items themselves (a slice, or a function, signal or memo of
one) and a key function, as `ui.For` does, in place of a `ListState` and
a row count. The row function gets the item. What `ListState` held is a
method of the element the list returns: `.Select(sig)` and
`.SelectMany(set)` (a `*ui.Signal[K]` and a `*ui.Set[K]` of keys, in
place of `ListState.Selection` and `ui.Selection[K]`), `.FollowEnd()`,
`.FollowAnimation(a)`, `.MoveAnimation(a)`, `.KeepOffset(v)`, `.RowHeight(h)`,
`.Reorder(fn)` and `.EndReached(fn)`. `el.ItemKey(fn)` is the key
function, `el.Selection(sel)` is `.Select` or `.SelectMany`, and
`RowWidth` and `ScrollWith` are methods of the list, and
`ListState.Choose(row)` is a `Set` of the signal given to `.Select`.

```go
// Pre-1.0
app.list.Key = func(i int) any { return app.files[i].Path }
app.list.Selection = &app.chosen // ui.Selection[string]
ui.List(c, &app.list, len(app.files), func(i int) {
	ui.Text(c, app.files[i].Name)
})

// 1.0
chosen := ui.NewSet[string]()
ui.List(files, func(f File) string { return f.Path }, func(f File, r ui.ListRow) {
	ui.Text(f.Name)
}).SelectMany(chosen)
```

`ListRow` has `Index()`, `Selected()`, `Focused()` and `Element()`; read
`Index()`, `Selected()` and `Focused()` in a binding. Its `Hovered`, `Pressed`, `Emphasized`,
`ListFocused` and `PointerPosition` are gone: style rows with the list's
`.RowStyle(s.Hover(…))`. Chosen rows get the accent,
or gray while the list lacks the focus (`.SelectionColor` changes it;
`ListState.KeepAccent` is `.KeepAccent()`).
`RowClicked` and `RowDoubleClicked` are `.OnActivate(func(item T))`, for
Enter and a double click, or a handler on the row's element.

`ui.Table(c, &state, cols, n, func(row, col int))` is
`ui.Table(items, key, cols, func(item T, col int))`. `ui.OutlineTable`
and `ui.Tree` take `children func(T) []T` after the key. The tree built
of elements (`ui.Tree(c, fn)` with `ui.TreeItem(c, label, &open, fn)`)
and `ui.Outline` with an `OutlineState` are both a data-driven
`ui.Tree`; which items are open is a `*ui.Set[K]` of keys
(`.Expanded(set)`), the tree's own by default. `ui.TreeBase` takes the
same arguments as `ui.Tree`, without its look.

```go
// 1.0
ui.Tree(roots, func(n *Node) string { return n.Path }, func(n *Node) []*Node { return n.Kids },
	func(n *Node, r ui.TreeRow) { ui.Text(n.Name) }).Select(current)
```

`ui.GridView(c, &state, n, cellW, cellH, func(i int))` is
`ui.GridView(items, key, func(item T, r ui.ListRow)).CellSize(cellW, cellH)`.
`Breadcrumbs`, `Select`, `Combobox`, `Autocomplete` and `TokenField` take a
function, signal or memo of their items as well as a slice.

### Alerts, popovers and dialogs

`ui.AlertDialog` no longer returns the index of the button clicked: each
button is a `ui.AlertButton` with what it does. `AlertDialogWith` is
`ui.AlertButton{Destructive: true}`, and `AlertDismissed` is gone
(Escape closes the alert, running nothing).

```go
// Pre-1.0
switch ui.AlertDialog(c, &app.asking, "Save changes?", "Your changes are lost if you don't save them.", "Don't Save", "Save") {
case 0:
	app.discard()
case 1:
	app.save()
}

// 1.0
ui.AlertDialog(asking, "Save changes?", "Your changes are lost if you don't save them.",
	ui.AlertButton{Label: "Don't Save", OnClick: app.discard},
	ui.AlertButton{Label: "Save", OnClick: app.save})
```

`ui.Popover`'s function gets the panel, and an optional `ui.Placement`
says where it goes. `ui.Modal(c, &open, fn)` is
`ui.Dialog(open, func(panel ui.Element))`. `Popover`, `PopoverBase`,
`Dialog`, `DialogBase` and `AlertDialog` return nothing: they show while
their signal is true. `el.Dismissed()` is gone: read the signal.

```go
// Pre-1.0
more := ui.Button(c, "More")
if more.Clicked() {
	app.open = !app.open
}
ui.Popover(c, more, &app.open, func() { ui.Button(c, "Rename") })

// 1.0
more := ui.Button("More").OnClick(func() { open.Set(!open.Peek()) })
ui.Popover(more, open, func(panel ui.Element) {
	ui.Button("Rename")
}, ui.Placement{Side: ui.SideRight})
```

`el.Attach(at, self)` is the attribute `s.Attach(at, self)`, and
`el.AttachTo(target, at, self)` is `ui.AttachTo(target, ui.Placement{…},
func(panel ui.Element) { … })`, inside a `Show` for as long as it shows.
`AttachEdgeMargin` is `Placement.EdgeMargin`; `AttachedAnchors` and
`AttachedOrigin` are `el.AttachedPlacement()`.
`el.PressedOutside()`, `PressedInside()` and `FocusLeft()` are
`.OnPressOutside(fn)`, `.OnPressInside(fn)` and `.OnFocusLeave(fn)`;
`el.OverlayShortcut(mods, key)` takes the function to run.

`ToastParts.Left()` and `Toast.Data` are gone; a toast's parts
(`Title`, `Description`, `Type`, `Action`, `Timeout`…) are fields.

### Menus and the headless bases

The bases return pointers, take signals, and their `Popup` takes the
panel's function and an optional `ui.Placement`, returning nothing:

- `MenuParts.CheckItem(checked bool)` is `CheckItem(*ui.Signal[bool])`,
  and `RadioItem(selected bool)` is `RadioItem(sig, value)`: the menu
  checks and sets them. `Submenu(item, fn)` and `SubmenuItem()` are
  `Submenu()`, which returns the submenu's own `*MenuParts`. `Group(fn)`
  gives its function the row as a `ui.Element`. `Open()` is gone (read
  your signal); `Close()` and `Separator()` are new. An item's
  `KeepOpen()` keeps it.
- `MenuItem.Chosen()` and `Highlighted()` are `OnClick(fn)` and
  `OnHighlight(fn)`. `MenuItemContent.Highlighted` is a `Reader[bool]`;
  its `Context`, `Muted` and `Text` are gone.
- `el.PopoverMenu(build, opts)` takes no options: style the menu with
  `m.Style(…)`. `PopoverMenuButtonOptions.Panel` and `Item` are
  attributes, `Open` a `*ui.Signal[bool]`, and `At` and `Self`
  are a `Placement`.
- `SelectParts.Highlight` and `SetOpen` are gone (`Close()`, and
  `SelectBaseOpen` for an open signal of your own).
  `ComboboxParts.Chosen()` is `Highlighted()`, its `Input` a
  `*ui.TextInputElement`, with `Filter()` and `Empty(fn)` new.
- `CollapsibleParts.Panel(fn func())` is `Panel(func(panel ui.Element))`,
  and `Progress()` is gone: animate the panel with a `Transition`.
  `AccordionParts.Item(*bool)` is `Item(*ui.Signal[bool])`.
- `TabsBase` and `SegmentedBase` take no count, and `Tab()` and
  `Segment()` no index (see [Silent changes](#same-call-new-behavior)).
  `SegmentedParts.Track` is `Group`.
- `TooltipBase(anchor, fn)` takes the tip's text too, which also names
  the anchor for assistive technology.
- `ui.NativeGlassMaterial` and `ui.MaterialBuilder` are
  `el.NativeGlass(spec)` and `el.MaterialFunc(fn)`.

```go
// Pre-1.0
t := ui.TabsBase(c, &app.tab, len(names))
t.List.Children(func() {
	for i, name := range names {
		t.Tab(i).Children(func() { ui.Text(c, name) })
	}
})

// 1.0
t := ui.TabsBase(selected)
t.List.Children(func() {
	for _, name := range names {
		t.Tab().Children(func() { ui.Text(name) })
	}
})
```

### Widgets with new parameters

| Pre-1.0 | 1.0 |
|---|---|
| `ui.Switch(c, &on)` | `ui.Switch(on, "Sync")`: a label, as `Checkbox` has |
| `ui.Breadcrumbs(c, path, &chosen)` + `.Changed()` | `ui.Breadcrumbs(path, func(i int) { … })` |
| `ui.FindBar(c, &open, &query, matches, &current)` | `ui.FindBar(open, query, func() int { … }, current)`, returning nothing |
| `ui.Image(c, src)` with `src ui.ImageSource` | `ui.Image(func() ui.ImageSource { return src })`: `Image` takes a `*ui.Bitmap`, `*ui.SVG` or texture, or a function, signal or memo of an `ImageSource`, not an interface value |
| `ui.Video(c, player)` | `ui.Video(player)`, an `*ui.ImageElement` |
| `el.Draggable(&offset, opts)`, `Axis: ui.Horizontal` | `el.Draggable(offset, opts)` with a `*ui.Signal[ui.Point]`, `Axis: s.Horizontal`; `Shown` follows where it shows as it glides, `OnSettle` tells it came to rest |
| `ui.SliderBase(c, &v, lo, hi).Step(st).Vertical()` | `ui.SliderBase(v, lo, hi, ui.SliderOptions{Step: st, Orientation: ui.Vertical})`; `lo` and `hi` may be signals or functions |
| `el.PullToRefresh(&state)` returning true | `el.PullToRefresh(refreshing, fn)` |
| `el.FocusBind(&field, value)`, `ui.FocusedValue(c, &field)` | `el.FocusBind(sig, value)`; read the signal |
| `el.Ref(&ref)` with a `ui.Ref` | `el.Ref(&el2)` with a `ui.Element` |
| `el.Query(&q)` on a token field | `Query(sig)`, a method of `*ui.TokenFieldElement` |
| `el.Browse()` on a calendar | a method of `*ui.CalendarElement` |
| `el.Mixed()` | `el.AccessMixed(v)`, or `ui.CheckboxState(sig, label)` with `ui.CheckMixed` |
| `el.IsDisabled()` | `p.Disabled()` in a `Draw`, which counts the elements it is inside |
| `el.PassThrough()` | `el.PassThrough(true)`, or a function, signal or memo it follows, as `IgnoreInput` |
| `el.Password()`, `el.Grayscale()` | `.Password(true)` on `*ui.TextInputElement`, `.Grayscale(true)` on `*ui.ImageElement` (or a `BoolValue`: function, signal or memo), called before `Style` |
| `el.ReplaceText(start, end, s)` | the same, a method of `*ui.TextInputElement` and `*ui.TextAreaElement`: call it on what `ui.TextInput` returns, kept with `.Ref` or in a variable |
| `el.Composing()` | the same, a method of `*ui.TextInputElement` and `*ui.TextAreaElement`, which a binding follows |
| `ui.KeyboardType`, `ui.ReturnKeyType`, `ui.Capitalization` | `ui.KeyboardKind`, `ui.ReturnKeyKind`, `ui.CapitalizeKind` |
| `ui.Align`, `ui.Cursor`, `ui.BorderStyle`, `ui.Pose` | `style.Alignment`, `style.CursorShape`, `style.LineStyle` (`s.Solid`, `s.Dashed`), `style.Transform` (their old names in `style` are attribute functions) |
| `TextRange.Weight` (`int`) | `style.Weight` |
| `SelectedText.ID` | `SelectedText.Element` |

Properties take a value or something to follow. A text takes a string, or
a function, signal or memo of one; a number (`Meter`, `Blur`, `Range`…)
an `int`, `float32` or `float64`, or a `func() float64` or a
`*ui.Signal[float64]`, but not a `func() float32` or a
`*ui.Signal[float32]`: convert in a function. `ui.Icon` and `ui.Themed`
take an SVG and a theme the same way.

### Methods of one kind of element come first

The methods of text inputs and areas (`Placeholder`, `OnSubmit`,
`OnTextKey`, `OnPaste`, `Password`, `MaxLength`, `ReadOnly`, `Keyboard`, `ReturnKey`,
`Autofill`, `AutoComplete`, `Autocorrect`, `Capitalize`, `Search`,
`TextSelection`, `SetTextSelection`), of images (`Fit`, `Grayscale`),
of choices (`FillEqually`, `Choice`) and of splits (`Gap`, `Limits`,
`Reset` and `Second`, which were `SplitGap`, `SplitLimits`,
`SplitReset` and `SplitSecond`) belong to the element's own type, such
as `*ui.TextInputElement`. A method of `ui.Element`, such as `Style`,
`OnClick` or `Label`, returns a plain `ui.Element`: call the type's own
methods before it. Lists, tables, trees and grids have a `Style` of
their own, which keeps their type.

```go
// Pre-1.0
ui.TextInput(c, &app.query).Padding(4).Placeholder("Search").Submitted()

// 1.0
ui.TextInput(query).Placeholder("Search").OnSubmit(search).Style(field)
```

An image's `ObjectPosition` is also a method of the `*ui.ImageElement`
`ui.Image` returns: call it before `Style`.

### Events the polls left

Besides the polls in [What 1.0 leaves out](#what-10-leaves-out):

| Pre-1.0 | 1.0 |
|---|---|
| `el.Shortcut(mods, key)` (keys while the focus is inside the element) | `el.OnShortcut(mods, key, fn)`, or `el.OnKey(func(ev ui.KeyEvent) bool { … })`, returning whether it took the key |
| `el.ClickModifiers()` | `ui.Current().Modifiers()` in the element's `OnClick`: the keys held as the click's press went down, none for the keyboard |
| `el.Clicks()`, `PressedButton()`, `PressedPointer()`, `PressCanceled()` | `el.OnPointer(func(ev ui.PointerEvent))`: `ev.Clicks`, `ev.Mods`, `ev.Button`, `ev.Pointer`, `ev.Pressure`, `ev.Kind == ui.PointerCancel` |
| `el.PointerPosition()` | `el.OnPointerMove(func(x, y float32))`, `el.OnHover(func(in bool))` |
| `el.LongPressed()`, `el.Touches()` | `el.OnLongPress(fn)`, `el.OnTouch(func(ui.Touch))` |
| `el.Dragged()` | `el.OnPointer(fn)`: a press captures the pointer, whose moves come as `ui.PointerMove` events in the element's box |
| `DragOffset()`, `DragVelocity()`, `Dragging()`, `DragEnded()`, `DragMissed()` | `el.Draggable(offset, ui.DraggableOptions{Dragging: …, OnDragEnd: …})`, `el.OnDragging(fn)`, `el.OnDragMissed(fn)` |
| `ui.Drop[T](el)`, `ui.DragOver[T](el)` | `el.OnDrop(func(v T, at ui.Point))`, `el.OnDragOver(func(v T, over bool))` |
| `ui.DropData(el, opts)`, `ui.DataDragOver(el, opts)`, `el.DroppedFiles()`, `el.FileDragOver()` | `el.OnDataDrop(opts, fn)`, `el.OnDataDragOver(fn)`, `el.OnFileDrop(fn)`, `el.OnFileDragOver(fn)` |
| `el.WindowDoubleClicked()` | `el.OnWindowDoubleClick(fn)` |
| `el.OnChange(fn)`, `el.SetChanged()` | the same, the user's edits alone; `ui.Watch` or `ui.Effect` on the signal follow the app's writes too |
| `el.Highlighted()` | `MenuItem.OnHighlight(fn)`, `ComboboxParts.Highlighted()` |
| `el.HandleInput(fn)`, `HandleTextInput(client)`, `TextCaret(r)`, `TextAnchorCaret` | `OnPointer`, `OnKey`, `OnScroll`, `OnPinch`, `OnTouch`; `el.TextInputClient(client)`, `el.TextClient(tc)` |
| `el.InputMethod(on)` | `TextInput(v).InputMethod(on)`, `TextArea(v).InputMethod(on)`; an editor of its own: `ui.TextInputOptions`' `NoInputMethod()` on its `TextInputClient` |
| `InputEvent`'s `DX`, `DY`, `Momentum`, `Precise`, `Scale`, `Rotation`, `PhysicalKey`, `Start`, `End`, `Time`; `InputPointerMove`, `InputScroll`, `InputSelect`, `InputZoom` | `ui.ScrollEvent` (`OnScroll`), `ui.Pinch` (`OnPinch`), `KeyEvent.Physical` and `InputEvent.Physical` (use `OnPointer`, `OnScroll`, `OnPinch` instead of the removed `InputKind` constants) |

```go
// Pre-1.0
if row.Clicks() == 2 && row.ClickModifiers()&ui.Shift != 0 {
	app.open(f)
}
if v, ok := ui.Drop[File](folder); ok {
	app.move(v)
}

// 1.0
row.OnPointer(func(ev ui.PointerEvent) {
	if ev.Kind == ui.PointerPress && ev.Clicks == 2 && ev.Mods&ui.Shift != 0 {
		app.open(f)
	}
})
folder.OnDrop(func(v File, at ui.Point) { app.move(v) })
```

### Animation

Animations were kept by an element under a key, and returned this
frame's value. In 1.0 an animated value is made once, in the component,
and read with `Get` in a binding, which follows it frame by frame.

| Pre-1.0 | 1.0 |
|---|---|
| `el.AnimateTo(key, target, a)`, `el.Animate(key, target, d)`, `el.AnimateWith(…)` | `ui.AnimateTo(func() float32 { … }, a)`, or `x := ui.NewAnimated(v, a)` and `x.Set(target)` |
| `el.Spring(key, target, opts…)` | `ui.Spring(func() float32 { … }, opts…)` |
| `el.AnimateColor(key, c, a)` | `ui.AnimateColorTo(func() style.Color { … }, a)`, `ui.NewAnimatedColor` |
| `el.Keyframes(key, frames, opts)` with `KeyframeOptions.Run` | `ui.Keyframes(frames, opts…)`; play again with `.Play(frames)` |
| `el.Loop(key, period, ease)` | `ui.Loop(period, ease)` |
| `el.Jump`, `Velocity`, `Settled`, `Arrived` | `(*ui.Animated).Jump`, `.Velocity()`, `.Settled()` |
| `el.Timeline(key, ui.TimelineOptions{Run, Reverse, Seek, Progress})` | `tl := ui.NewTimeline(opts)`, and `tl.Restart()`, `tl.Reverse()`, `tl.Seek(d)`, `tl.SeekProgress(p)` from handlers |
| `tl.Tween(tw, at…)` returning a `float32`; `tl.Arrived()` | a `*ui.Memo[float32]`, with `ui.TweenPlacement` positions; `tl.Playing()`, `tl.Settled()` |
| `el.Translate`, `TranslatePercent`, `TranslateZ`, `Rotate`, `RotateX`, `RotateY`, `Scale`, `Skew`, `Perspective`, `TransformOrigin`, `Transform(t)`, `AnimatePose(pose, a)` | the attributes `s.Translate`, `s.TranslatePercent`, `s.TranslateZ`, `s.Rotate`, `s.RotateX`, `s.RotateY`, `s.Scale`, `s.Skew`, `s.Perspective`, `s.Origin`, or `s.Pose(s.Transform{…})`, animated by `ui.Animate`; `ui.LivePose` moves it at paint time. A pose always translates, then rotates, skews and scales: for transforms in the order they were called, give them in that order to `ui.Transforms([]s.Transform{{…}, {…}})` |
| `el.BackfaceHidden()` | `s.BackfaceHidden(true)` |
| `ui.Pose{Fade: f}` | `s.Opacity(1 - f)`: `s.Transform` has no `Fade` |
| `el.Transition(ui.ElementTransition{Duration, Ease, …})` | `ui.Animate(&ui.Transition{Animation: …, Colors: true, Position: true, …})`, which `mygo migrate-ui` writes of a literal without `Enter` or `Exit`, naming what it animated (see [Silent changes](#same-call-new-behavior) for what a `Transition` animates by default) |
| `ui.Motion{…}` (`Enter`, `Exit`) | `s.Enter(…)` and `s.Exit(…)`; `ChildExit` takes attributes; `Motion.Flip` is `Transition.Flip` |
| `ContentTransition{Numeric: true, Down: true}` | `ContentTransition{Numeric: true}` rolls up or down as the number grows or shrinks; `Animation` is a value, not a pointer |
| `CollapsibleParts.Progress()` | gone |
| `el.Transitioning()` returning a `bool` | a `Reader[bool]` |

```go
// Pre-1.0
x := panel.Spring("x", target(app.open))
panel.Translate(x, 0)

// 1.0
x := ui.Spring(func() float32 {
	if open.Get() {
		return 0
	}
	return -200
})
ui.Box().Style(s.Dynamic(func() s.Attr { return s.X(x.Get()) }))
```

A card that rises on hover and fades in as it appears:

```go
// 1.0
card := s.Of(
	s.Background(s.Palette.Surface),
	s.Hover(s.Y(-2)),
	s.Enter(s.Opacity(0), s.Y(8)),
	ui.Animate(&ui.Transition{Pose: true, Opacity: true, Colors: true}),
)
```

### Scrolling and what shows

| Pre-1.0 | 1.0 |
|---|---|
| `ui.ScrollHorizontal(c)`, a row, and `ui.ScrollBoth(c)` | `ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX))`, and `s.Overflow(s.ScrollBoth)` |
| `var st ui.ScrollState`, with fields `X`, `Y`, `MaxX`, `MaxY` | `st := ui.NewScrollState()`, with methods `X()`, `Y()`, `MaxX()`, `MaxY()` read in bindings; `.TrackScroll(st)` binds it to a container. Its `Handle` is gone. |
| `st.ScrollTo(x, y, a)` | `st.ScrollTo(x, y)`, the animation optional |
| `el.ScrollIntoView()`, `el.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollCenter, Inline: …})` | `el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})`: the options are required, and returns nothing |
| `ui.ScrollStart`, `ScrollCenter`, `ScrollEnd`, `ScrollNearest`, `ui.ScrollAlign` | `s.Start`, `s.Center`, `s.End`, and zero for nearest, of type `style.Alignment` |
| `el.ScrollSnap(ui.SnapMandatory)`, `ui.SnapNone` | `el.ScrollSnap(s.SnapMandatory)`; leave it unset for none |
| `el.ScrollbarInsets(top, right, bottom, left)` | `el.ScrollbarInsets(s.Edges{…})` |
| `el.InView()`, with `InViewAmount` and `InViewMargin` | `el.InView(ui.InViewOptions{Amount, Margin})`, a `Reader[bool]` |
| `el.Truncated()` returning a `bool` | a `Reader[bool]` |
| `el.Focus()` in every frame to keep the focus, and chained | `el.AutoFocus()` in a view; `el.Focus()` in a handler gives it once and returns nothing |

### Style methods without an attribute of their name

Most style methods are an attribute of the same name, and `mygo
migrate-ui` moves them. These are not:

| Pre-1.0 | 1.0 |
|---|---|
| `el.WidthPercent(p)`, `BasisPercent`, `LeftPercent` and the other `…Percent` | `s.Width(s.Percent(p))`, `s.Basis(s.Percent(p))`… |
| `el.Fill()`, `FillWidth()`, `FillHeight()` | `s.Width(s.Fill)`, `s.Height(s.Fill)` |
| `el.Size(w, h)` | `s.Width(w), s.Height(h)` (`el.Size()` reads the element's size) |
| `el.AlignItems(a)`, `el.Center()` | `s.Align(a)`; `s.Align(s.Center), s.Justify(s.Center)` |
| `el.Bold()` | `s.FontWeight(s.Bold)` |
| `el.Clip()`, `Absolute()`, `Sticky()` | `s.Overflow(s.Clip)`, `s.Position(s.Absolute)`, `s.Position(s.Sticky)` |
| `el.Border(w, c)` | `s.BorderWidth(w), s.BorderColor(c)` |
| `el.Row()`, `el.Column()` | `s.Direction(s.Horizontal)`, `s.Direction(s.Vertical)` |
| `el.Start(v)`, `el.End(v)` | `s.InsetStart(v)`, `s.InsetEnd(v)` (`s.Start` and `s.End` are alignments) |
| `ui.Auto` (auto margin) | `s.AutoMargin` (`s.Auto` is a `style.Length`) |
| `el.GridRows(n)` | `s.Rows(s.Repeat(n, s.Fr(1)))` |
| `el.Shrink(0)` | `s.NoShrink(true)` |
| `el.ClipInset(…)`, `ClipInsetPercent(…)` | `s.ClipInset(s.Inset{…})` |
| `el.ClipX()`, `el.ClipY()` | `s.Overflow(s.ClipX)`, `s.Overflow(s.ClipY)` |
| `el.InsetShadow(…)` | `s.Shadow` with an inset shadow (`Inset: true`) |
| `el.NoShadow()` | `s.Shadow(s.BoxShadow{})` |
| `el.BorderStartWidth(w)`, `BorderEndWidth(w)` | `s.BorderWidth(s.Pad(top, end, bottom, start).Logical())` |
| `el.LinearGradient(…)`, `RadialGradient(…)`, `ConicGradient(…)` | `ui.GradientFill(ui.LinearGradient{…})` (and `RadialGradient`, `ConicGradient`) |
| `el.BorderLinearGradient(…)`, `BorderConicGradient(…)` | `ui.BorderGradient` |
| `el.Stripes(color, width, gap, angle)` | `ui.GradientFill(ui.Stripes{Color, Width, Gap, Angle})` |
| `el.Masks(layers…)`, `MaskLinearGradient(…)`, `MaskRadialGradient(…)`, `MaskConicGradient(…)`; `ui.MaskImage` | `el.Mask(layers…)`, with `Mask.Image` a gradient: `ui.LinearGradient{…}`, `ui.RadialGradient{…}`, `ui.ConicGradient{…}` |
| `el.TextShadow(x, y, blur, c)`, `TextStroke(w, c)`; `ui.NewTextShadow`, `ui.NewTextStroke` | the attributes `ui.TextShadow(x, y, blur, c)` and `ui.TextStroke(w, c)` |
| `el.Dividers(width, color)` | `el.Dividers(s.Rule{Width, Color})` |
| `el.Lines(min, max)` on a text area | `ui.TextArea(draft).Lines(min, max)`, before `Style` |
| `el.FocusRingColor(c)` | the same, with a `style.Color` |

### Painting

| Pre-1.0 | 1.0 |
|---|---|
| `p.Text(x, y, str, size, color)` | `l := p.ShapeText(str, s.FontSize(size), width)`, then `p.Text(l, x, y, color)` |
| `ui.ShapeText(s, font, w)`, `ui.ShapeRichText(spans, font, w)`, `ui.ShapeRichTextWith(spans, font, shape)`, `Font.LineHeight` | `ui.ShapeText(str, st, w)`, `ui.ShapeRichText(spans, st, w)` and `ui.ShapeRichTextWith(spans, st, shape)`, taking an attribute, or a bundle of them (`s.Of(s.Font(…), s.FontSize(…), s.LineHeight(…))`), which `mygo migrate-ui` makes of a `ui.Font{…}`; they return a `*ui.TextLayout` |
| `p.TextLayout(…)`, `ui.TextLayout` | `ShapeText`, and `p.Text` or `p.TextColored`; a `*ui.TextLayout` exposes `Width`, `Height` and `Lines` as fields (not methods), `Caret(i)` and `CaretAt(p)` return `(x, y, h float32)` instead of `ui.Rect`, `IndexAt(x, y)` and `PositionAt(x, y)` take `(float32, float32)` instead of `ui.Point`, and `MoveCaret`, `SelectionRanges`, `PreviousBoundary`, `NextBoundary` and `Selection(start, end)` (for `SelectionRects`) count runes, not UTF-16 units (a `TextBuffer`'s `UTF16Offset` and `RuneOffset` convert) |
| `TextShape.Direction` | `TextShape.RTL` |
| `p.Stroke(r, c, radius, width)` | `p.Border(r, c, width, radius)`: **the last two swap** |
| `p.FocusRing(r, [4]float32{…})` | `p.FocusRing(r, radius)`, one radius |
| `p.Transform(t, ox, oy, fn)` with a `ui.Transform` | `p.Transform(m.Around(ox, oy), fn)` with a `ui.Matrix` |
| `ui.RotationX`, `RotationY`, `Translation3D`, `TranslationZ`, `Perspective` | 3D is an element's `s.Pose`, or its `ui.Transforms` for 3D transforms composed with `Then` in an order of their own |
| `p.After(d)` | `p.RepaintAfter(d)`, which `mygo migrate-ui` writes; `p.RepaintNext()` while it animates |
| `p.ImageRegion(b, src, dst, opts)` | the options are optional |
| `r.Contains(x, y)` | `r.Contains(ui.Point{X: x, Y: y})` |
| `el.Effect(fx)` with a `ui.Effect` | the same with a `ui.ElementEffect` |

```go
// 1.0
ui.Box().Draw(func(p *ui.Painter, r ui.Rect) {
	p.Border(r, s.Palette.Border, 1, 6) // width, then radius
	p.Transform(ui.Rotation(45).Around(r.X+r.W/2, r.Y+r.H/2), func() {
		p.Fill(r, s.Palette.Accent, 4)
	})
	l := p.ShapeText("Hi", s.FontSize(13), r.W)
	p.Text(l, r.X, r.Y, s.Palette.Text)
})
```

### Accessibility

`ui.Role` is `ui.AccessRole`, and `ui.Current` (aria-current) is
`ui.AccessCurrent`; the `ui.Role…` and `ui.Current…` constants keep
their names. `ui.RoleAuto` is gone: set no role. The `Access…`
properties (`AccessDisabled`, `AccessHidden`, `Label`, `Description`,
`Busy`…) take a plain value as before, or a function or signal to
follow, and `el.Range(min, max, value)` takes any number type.

### Router

`Route.HideTabs()` takes whether to hide them: `r.HideTabs(true)`, or a
function or signal. `Route.Title` takes a string, or a function, signal
or memo of one. `Router.Transition` is a `ui.PageTransition`
(`ui.PageFade`…). `Router.Handle` and `c.Router()` are gone;
`router.InSystemStack(c)` takes no context.

### Tests and recordings

`ui.Tester`'s pointer methods take a `ui.Point`, and its keys follow
the window's:

| Pre-1.0 | 1.0 |
|---|---|
| `ui.NewTester(view, 400, 300)`, sizes in `int` | `ui.NewTester(view, 400, 300)`, sizes in `float32`, `view` a `func()` |
| `tt.Access("Save")` | `tt.AccessNamed("Save")`; `AccessAll()` is the whole tree |
| `tt.ClickAt(x, y)`, `RightClickAt`, `Release`, `FingerDown`, `FingerMove`, `FingerUp`, `WebViewAt`, `DragFiles`, `DropFiles` | the same with `ui.Point{X: x, Y: y}` |
| `tt.Press(x, y)`, `PressButton(b, x, y)`, `ReleaseButton(b, x, y)` | `tt.Press(p, mods)`, `PressButton(p, button, clicks)`, `ReleaseButton(p, button)` |
| `tt.Move(x, y)` | `tt.MoveTo(p)`, or `tt.Hover("text")` |
| `tt.Scroll(x, y, dx, dy)`, `tt.Wheel(x, y, dx, dy)`, `tt.Pinch(x, y, s)` | `tt.Scroll(p, dx, dy)`, `tt.Wheel(p, dx, dy, precise, mods)`, `tt.Pinch(p, s)` |
| `tt.KeyDown(k)`, `tt.KeyUp(k)`, `KeyAt`, `TypeKey(mods, k, text)` | `tt.KeyPress(mods, k)`, `tt.KeyUp(mods, k)` or `tt.KeyRelease(mods, k)`, `tt.Key(mods, k)`, `tt.Type(text)` |
| `tt.TouchDown`, `TouchMove`, `TouchUp(id, x, y)`, `TouchCancel(id)` | `tt.Touch(id, phase, p)`, `tt.FingerCancel()` |
| `tt.ClickWith(mods, s)`, `ClickAtWith` | `tt.Press(p, mods)` and `tt.Release(p)` (`CancelPress` stays) |
| `tt.SetSize(w, h)`, `tt.Now()`, `tt.FramePending()` | `tt.Resize(w, h)`, `tt.Advance(d)` (the clock, starting at `time.Unix(1_000_000, 0)`), `tt.FrameRequested()` (timers waiting are not frames asked for: `tt.Timers()`, `tt.NextTimer()`) |
| `tt.CodeDown`, `CodeUp`, `Command` | the same, returning whether the window took it |
| `ui.NewRecorder(view, opts)`; `rec.Frame(at)` built the view | the view runs once; `rec.Frame(at, fn)` runs `fn` to change state first |

### Packages beyond `ui`

`mygo migrate-ui` drops the `c` argument of calls across packages and
moves `ui.Color` and the alignments to package `style`. When the directory
you migrate includes both the caller and the component in the same Go
module, it also recognizes exported functions returning `ui.Element`.
For example, `widgets.Muted(c, msg).FontSize(12)` becomes
`widgets.Muted(msg).Style(s.FontSize(12))`.

Check style chains on elements from other modules (`editor.View(st).Fill()`),
pointers given to their widgets and polls such as `.Changed()` by hand.

#### Markdown (`ui/markdown`)

`View` and `Stream` return a `*markdown.ViewElement`, and follow a
signal, memo or function of the source. `Stream` takes a `done` value
and serves for the reply's whole life: no more switching to `View` once
it is complete. `markdown.Revealed(el)` is the element's `Revealed()`
reader.

```go
// Pre-1.0
if msg.done {
	md = markdown.View(c, msg.text, &app.md)
} else {
	md = markdown.Stream(c, msg.text, &app.md)
}
if msg.done && markdown.Revealed(md) {
	ui.Text(c, msg.time)
}

// 1.0
md := markdown.Stream(msg.Text, msg.Done, &app.md)
ui.Show(func() bool { return msg.Done.Get() && md.Revealed().Get() }, func() {
	ui.Text(msg.Time)
})
```

`Options.Anchor` is a function the view follows (`app.md.Anchor =
anchor.Get`). `AnchorVersion` is gone: call `v.ScrollToAnchor("install")`
to scroll again.

A view reads its `Options` as it shows each block: set them before the
view is made. `CodeBlock` and `Code` run once per block, so read
`b.Code` and `b.Open()` (now a method) in bindings to follow a block
being written; `CodeBlockView.Index` is gone. `Block`, `Math`, `HTML`
and `Preview` take no context.

```go
// 1.0
app.md.Code = map[string]func(b *markdown.CodeBlockView){
	"mermaid": func(b *markdown.CodeBlockView) {
		ui.Show(b.Open, func() { markdown.DefaultCodeBlock(b) }, func() { ui.Text(b.Code) })
	},
}
```

`Options.OnLink` changed from `func(url string)` to `func(url string) bool`.
Return `true` on every path to keep the old behavior, including when
ignoring a link. Return `false` to let the view handle it as it does
without `OnLink`. The view opens http, https and mailto links in the
browser, scrolls to `#anchor` links and ignores other links. Handle paths
in `OnLink` since they no longer go through the surrounding `ui.Router`.

`Resolve`, `LinkColor` and `CodeLink` are asked when a paragraph shows
or changes, not on every frame. `Theme.CodeColors` is a
`*markdown.CodeColors` (`markdown.DefaultCodeColors()`, GitHub's
colors), no longer an `*editor.Theme`. Weights are `style.Weight`.
Images decode as PNG, JPEG, GIF and SVG.

#### Code editor (`ui/editor`)

The editor is retained: it reads `State`'s and `DiffState`'s fields as
it is made. After changing a field, call `Refresh`; the methods refresh
by themselves.

```go
// Pre-1.0
st.ReadOnly = true // showed on the next frame

// 1.0
st.ReadOnly = true
st.Refresh()
```

The find bar's values are signals: `f.Query()`, `Replacement()`,
`CaseSensitive()`, `WholeWord()`, `Regexp()`, `InSelection()`,
`Replacing()` and `Status()`, and `GoToLineBar.Text()`.
`SetReplacing(on)` is `f.Replacing().Set(on)`. `QueryInput`,
`ReplacementInput` and `GoToLineBar.Input` take the
`*ui.TextInputElement` that `ui.TextInput(f.Query())` returns.
`CompletionMenu.Selected()` is a `*ui.Signal[int]`. `ShowPopup` and
`ShowHover` build their panel once, as it opens.

The languages live in the new package `ui/syntax`; `editor.Language`,
`Token`, `TokenKind` and `Tokenizer` are aliases of it, so code naming
them compiles. `Language.Highlighter` is gone: set the highlighter as
the tokenizer.

```go
// Pre-1.0
lang := &editor.Language{Name: "Go", Highlighter: newParser}

// 1.0
lang := &editor.Language{Name: "Go", Tokenizer: editor.HighlighterFunc(newParser)}
```

The editor has its own `editor.Font`, `editor.ScrollbarStyle` and
`editor.InputEvent` (with `editor.InputKeyDown`, `editor.InputText`…)
in place of `ui`'s; `editor.Font` has no `Lang`, `LineHeight`,
`Thicken` or `Antialiased`. `OnInput` no longer sees key releases, what
input methods compose, or physical keys.

#### Rich text editor (`ui/richtext`)

`Editor(…).Changed()` is `EditorOptions.OnChange`. `EditorOptions.TagStyle`
changed from `func(tag string, s *ui.Span)` to `func(tag string) style.Attr`.
`Font` is a family, with `FontSize` and `LineHeight` beside it. `HideMarker`
takes the paragraph's style alone, and `SpansVersion` is a function the editor
follows, such as a signal's `Get`:

```go
// 1.0
richtext.Editor(doc, richtext.EditorOptions{
	Font: "Georgia", FontSize: 15,
	OnChange:     func() { app.save(doc.Text()) },
	SpansVersion: spell.Get,
}).Style(s.Grow(1))
```

Alignment is `richtext.Alignment`: `doc.SetAlign(richtext.AlignCenter)`
(`AlignStart`, `AlignEnd`), and `ParagraphStyle.Align` the same, saved as
before. `ScrollToParagraph` takes a `style.Alignment` (0 scrolls as little
as needed). `DefaultTheme()` takes no theme.

A `Document` is used on the main thread now, as signals are: post edits
from other goroutines with `c.Post`. `CaretRect` and
`VisibleParagraphs` report the last frame's layout, so after `ScrollBy`
they change only after the next frame. An `Attachment`'s `Element` is
made once, with the width it has then.

#### Phone widgets (`ui/mobile`)

Every widget that took a pointer takes a signal: `Sheet`, `ActionSheet`
and `Drawer` a `*ui.Signal[bool]`; `BottomBar`, `Wheel`, `PageView` and
`PageDots` a `*ui.Signal[int]`; `DatePicker` and `TimePicker` a
`*ui.Signal[time.Time]`; `Zoomable` a `*ui.Signal[mobile.Zoom]`.
`PageState` and `ZoomState` are gone, and `Switch` takes a label.

```go
// Pre-1.0
mobile.PageView(c, &app.pages, 3, func(i int) { pages[i](c) })
mobile.PageDots(c, app.pages.Page, 3)
mobile.Switch(c, &app.wifi)
app.zoom.Reset()

// 1.0
page := ui.NewSignal(0)
mobile.PageView(page, 3, func(i int) { pages[i]() })
mobile.PageDots(page, 3)
mobile.Switch(wifi, "Wi-Fi")
zoom.Set(mobile.Zoom{})
```

`Zoom.Rotation` is in degrees (it was radians). The optional colors
(`SheetOptions.Background`, `TopBarOptions.Background`,
`SwipeAction.Color`) are `style.Color` values whose zero means the
default, not pointers. `ListRow(…).Clicked()` is `.OnClick(fn)`, and
the `Changed()` of `BottomBar` and `Wheel` is a `ui.Watch` on the
signal. On Material, `DatePicker` shows
wheels, not a calendar.

#### Command palette, charts, network images

```go
// Pre-1.0
if id, ok := command.Palette(c, &app.pal, app.commands); ok {
	app.run(id)
}

// 1.0
pal := command.NewState()
command.Palette(pal, app.commands, func(id string) { app.run(id) })
```

Make the state with `command.NewState()`: `Open` and `Query` are
signals, and a zero `command.State` panics. `command.Palette` accepts a
slice, function, signal or memo of items (`ui.ListValue[Item]`), and
`command.Shortcut` is an alias for `ui.KeyShortcut`.

`chart.Select` takes a `chart.Selection` and returns the area;
`chart.Anchor` takes `style.Alignment` values, and the plot's label gap
is `Axes.Gap`:

```go
// 1.0
sel := ui.NewSignal(-1)
chart.Plot(chart.Axes{Left: y.Ticks(4), Gap: 6}, func(area ui.Element) {
	chart.Select(area, chart.Selection{Index: sel, Xs: func() []float32 { return xs }, Describe: describe})
}).Style(s.Height(200))
```

Marks are made once: for data that changes, give `Style` a function
returning `chart.RectStyle(…)`, or scale with `chart.AnimateLinear`.

`netimage.Image(url)` loads the URL it was made with: key the element by
URL (`ui.For`, `ui.Dynamic`) when it changes. `netimage.Load(url)`
returns a reader of the image and no error:
`ui.Image(netimage.Load(url).Get)`. `Options.Placeholder` is a
`style.Color`, the theme's border color by default. In `ui/shader`,
`Values.Color` and `Options.Uniforms` take `style.Color`.

#### Videos (`plugins/render`)

A composition's view runs once, so what changes with the frame goes in
bindings. `Frame.Index` is a method, `Shift` returns a frame whose
`Shows()` says whether it plays, and a volume that changes is a
`VolumeFunc`. `Sequence` and `Layer` take no context; a sequence's view
runs as it starts.

```go
// Pre-1.0
View:
func(c *ui.Context, f render.Frame) {
	ui.Text(c, "Hello").Opacity(float32(f.Interpolate([]float64{0, 20}, []float64{0, 1})))
	f.Audio(music, render.AudioOptions{Volume: f.Interpolate([]float64{0, 30}, []float64{0, 1})})
}

// 1.0
View:
func(f render.Frame) {
	ui.Text("Hello").Style(s.Dynamic(func() s.Attr {
		return s.Opacity(float32(f.Interpolate([]float64{0, 20}, []float64{0, 1})))
	}))
	f.Audio(music, render.AudioOptions{VolumeFunc: func() float64 {
		return f.Interpolate([]float64{0, 30}, []float64{0, 1})
	}})
}
```

#### Other plugins

- **glass**: `glass.NewGroup(glass.Group{Radius: 22})` returns the row;
  its `Pane` puts elements on the glass. `Merge` 0 now means the default
  24: to keep panes apart, use a negative `Merge`. `BuildMaterial`,
  `NativeGlass` and `Group.PaintMaterial` are `Glass.AttachMaterial(el)`.
- **loading**: the indicators take no context, and `Options.Paused` is a
  function (`Paused: idle.Get`).
- **terminal**: `View(t)` gets keys before the window's shortcuts (see
  [Silent changes](#same-call-new-behavior)).
- **game**: `View(g)`; `Camera.Transform` returns a `ui.Matrix`:
  `p.Transform(cam.Transform(r), draw)`.
- **sfsymbols**: `Symbol(name)` takes no context and colors are
  `style.Color`; call `.Size` before `.Style`, and pass
  `sfsymbols.Image`'s result to `ui.Image` in a function
  (`ui.Image(func() ui.ImageSource { return src })`).
- **updater**: `plugins/updater/native` is gone. `updater.Plugin` and
  `updater.New(opts)` show its native UI window, and the window drawn by
  a web page is gone.

## Rich text

Before 1.0, `ui.RichText(c, spans...)` took `ui.Span`s, each with its
look in fields of its own, and the text elements in its `Children`
continued its words. In 1.0 a `RichText` is made of the elements made
inside it, as HTML's inline elements make one: a `ui.Text`, `ui.Textf`
or `ui.Link` inside it is a run of its words, its `Style` over the
paragraph's, following its own signals.

```go
// Before 1.0
ui.RichText(c,
	ui.Span{Text: "Saved "},
	ui.Span{Text: name, Weight: 600},
	ui.Span{Text: " to "},
	ui.Span{Text: "Documents", Color: t.Accent, Underline: true},
)
ui.RichText(c).Children(func() {
	ui.Text(c, "Read ")
	ui.Link(c, "the guide", url)
	ui.Text(c, " to get started.")
})

// 1.0
ui.RichText(func() {
	ui.Text("Saved ")
	ui.Text(name).Style(s.FontWeight(s.Semibold))
	ui.Text(" to ")
	ui.Text("Documents").Style(s.TextColor(s.Palette.Accent), s.Underline(true))
})
ui.RichText(func() {
	ui.Text("Read ")
	ui.Link("the guide", url)
	ui.Text(" to get started.")
})
```

Runs made from data, as a highlighter's tokens, are `ui.Spans`: a
`[]ui.Span`, or a function, signal, memo or `Async` of them, which it
follows. Inside a `RichText` they continue its words; alone they are a
paragraph of their own, as the old `RichText(c, spans...)` was:

```go
// Before 1.0
ui.RichText(c, tokens...)

// 1.0
ui.Spans(tokens)
```

A 1.0 `ui.Span` is `Text`, a `Style` of attributes, and the inline
objects of a layout an app shapes itself (`ObjectWidth`, `ObjectHeight`,
`ObjectDescent`, for `ui.ShapeRichText`). Its other fields became
attributes in its `Style`, or moved to the run that replaces it:

| Pre-1.0 `ui.Span` | 1.0 |
|---|---|
| `Font`, `Size`, `Weight`, `Italic`, `Color` | `s.Font`, `s.FontSize`, `s.FontWeight`, `s.Italic`, `s.TextColor` |
| `Underline`, `WavyUnderline`, `DottedUnderline`, `Strikethrough`, `DecorationColor`, `DecorationThickness`, `UnderlineOffset` | the attributes of the same names (`s.Underline`, …) |
| `Background`, `Radius`, `LetterSpacing`, `BaselineShift` | the attributes of the same names (`s.Background`, …) |
| `Features` | `s.FontFeatures` |
| `Shadow`, `Stroke` | `ui.TextShadow`, `ui.TextStroke` |
| `PaddingX`, `PaddingY`, `PaddingStart` | `s.Padding`: left and right take room in the line, the larger of the two at the start; top and bottom only paint (`s.Pad(y, x)`) |
| `Lang` | `Lang` on the `RichText`, which its runs take |
| `NoLetterSpacing` | `s.LetterSpacing(0)` |

The methods for what a text held, and the objects drawn in it, went too:

| Pre-1.0 | 1.0 |
|---|---|
| `RichText(c).Children(fn)` | `ui.RichText(fn)` |
| `ui.Span{Text: "\uFFFC", ObjectWidth: w, …}` with `.DrawObjects(fn)` | an element inside the `RichText`, where it stands among the words: `ui.Box().Style(s.Width(w), s.Height(h)).Draw(fn)`, `s.BaselineShift` moving it below the baseline |
| `ui.TextObject`, `TextLayout.Objects()` | the glyphs of a layout marked `Object` |
| a link's own menu or tooltip | `.ContextMenu(…)`, `.Tooltip(…)` or `ui.TooltipBase(run, …)` on the `Text` or `Link` inside the `RichText` |

A `Text` holds no elements: `Children` on it panics, saying to use a
`RichText`. A `ui.Span` is not comparable with `==`. See
[Text](text.md#rich-text) for runs, links and elements in a sentence.

## Key steps

### 1. Move mutable view state into signals

Replace struct fields read by the view with `*ui.Signal[T]` (via
`ui.NewSignal` for comparable types, or `ui.NewSignalFunc` for slices,
maps and structs containing them). Derived values become `*ui.Memo[T]`
(`ui.NewMemo` / `ui.NewMemoFunc`). State local to a component is created
inside that component function; state shared across components or windows
lives on your app struct and is passed in.

### 2. Replace polling with handlers and signal bindings

Remove `.Clicked()`, `.Changed()`, `.Submitted()`, `.Hovered()` and
`.Pressed()` checks:

- Actions become callbacks: `.OnClick`, `.OnSubmit`, `.OnHover`,
  `.OnPointer`, `.OnKey`, `.OnFocus` and `ui.Shortcut(mods, key, fn)`.
- Editing controls take a signal directly (`ui.TextInput(draft)`,
  `ui.Checkbox(done, "Done")`, `ui.Switch(on, "Sync")`,
  `ui.Slider(vol, 0, 1)`). React to changes with a binding, a memo,
  `ui.Effect` or `ui.Watch`.
- Interactive looks become states of attributes (`s.Hover`, `s.Pressed`,
  `s.Focused`, `s.Disabled`, `s.Checked`), which update without running
  any binding.

### 3. Replace conditional and loop control flow with `Show`, `For` and `Dynamic`

Plain `if` and `for` inside a component run once at mount. Replace
state-dependent branches and loops with:

- `ui.Show(cond, then, otherwise...)` for conditional subtrees.
- `ui.For(items, key, row)` for keyed collections (rows with unchanged
  keys stay mounted and move in place; put mutable per-row fields in
  signals of their own so edits update only the affected property).
- `ui.Dynamic(func() { ... })` when plain Go `if`/`switch`/`for` is
  clearer; keep it small, because its whole subtree remounts on change,
  and every signal it reads is a change, even one read only to build a
  child (a window's size for an `Enter` pose). Use
  `ui.DynamicOn(key, func(k K) { ... })` to remount only when `key`
  changes.
- `ui.List`, `ui.Table`, `ui.Tree` and `ui.GridView` for long virtualized
  collections.

### 4. Convert fluent styles to style attributes

Import `s "github.com/egoist/mygo/style"` alongside `"github.com/egoist/mygo/ui"`.
Define reusable bundles with `s.Of(...)` at package level and compose
them the same way, `s.Of(card, s.BorderColor(…))`, later attributes
winning. Replace `c.Theme().X` inside styles with `s.Palette.X` tokens
(and `s.LightDark(light, dark)` for custom light/dark pairs), which
follow theme changes without bindings. As chained methods did,
`.Style(…)` calls add up: a component can return an element it styled,
and its caller's `.Style(s.Width(340))` merges over that.

### 5. Drop `c *ui.Context` from component signatures

Remove the `c *ui.Context` parameter from components and element
constructors. Where a component needs window services (`Theme`,
`SetTheme`, `Post`, `After`, `Clipboard`, `Toast`, `OpenURL`,
`Preferences`), call `c := ui.Current()` at the top of the function or
inside a handler/effect. Capture `c` before launching a goroutine.

### 6. Replace `ui.Handle` and `ui.Local`

- `ui.Element` no longer expires after one frame: store it directly or
  capture it with `.Ref(&el)` to call `el.Focus()` or `el.Bounds()` from
  handlers. A handle's `Focus` and `RequestFocus` are `el.Focus()`,
  `FocusWith(opts)` is `el.Focus(opts)`, and `SelectAll()` is
  `el.Focus()` with `SetTextSelection(0, math.MaxInt)` on the text
  input; `CancelFocus` is gone, as a focus is given at once.
- Replace `ui.Local` with local `ui.NewSignal` values inside the
  component, and replace `io.Closer` / `OnUnmount` with `ui.OnCleanup`.

## Common pitfalls

- **Reading a signal once in a view body.** Because a component runs once,
  writing `ui.Text(fmt.Sprintf("%d", count.Get()))` reads `count` once
  and never updates. Pass the signal to `ui.Textf("%d", count)` (note:
  `ui.Textf` takes signals or memos as arguments, not `func()`), or pass
  a closure to `ui.Text(func() string { ... })`. Development builds log
  untracked reads with file and line, the [inspector](inspector.md) lists
  them under **Issues**, and `Tester.Untracked()` returns them so tests
  catch them automatically:

  ```go
  if u := tt.Untracked(); len(u) > 0 {
  	t.Fatalf("untracked signal reads: %v", u)
  }
  ```

  When reading a signal once on purpose (for example, initializing local
  state), use `sig.Peek()` or `ui.Untrack(...)`.
- **Returning on a plain value before reading a signal.** A
  `ui.Watch` whose compute begins `if !dragging { return }`, with
  `dragging` a plain Go variable, reads no signal when `dragging` is
  false, so it depends on nothing and never runs again. Read the signals
  first, or make `dragging` a signal. `Tester.StaticEffects()` returns
  where such a `Watch` or `Effect` was made.
- **Attributes set zeros.** `s.Padding(0)`, `s.Radius(0)` and
  `s.Italic(false)` set their property, over a widget's and an
  ancestor's; leave an attribute out to keep the widget's.
- **Creating elements outside a view.** Calling `ui.Text(...)` or
  `ui.Button(...)` inside an `OnClick` handler or a goroutine panics.
  Change a signal instead and let `Show`, `For` or `Dynamic` update the
  tree.
- **Slices and maps in signals.** `ui.NewSignal` requires a comparable
  type. Use `ui.NewSignalFunc(init, equal)` (or `nil` to notify on every
  `Set`), and clone before mutating when using an equality function so
  `Set` sees a distinct value.

## Verification

Run your test suite on `ui.Tester`, assert `len(tt.Untracked()) == 0`
(and `tt.StaticEffects()`, `tt.OwnedWrites()` empty) at the end of every
UI test, and check `tt.Stats()` on hot paths (see
[Performance](performance.md#count-budgets)), and run `mygo vet` (above)
in CI.
