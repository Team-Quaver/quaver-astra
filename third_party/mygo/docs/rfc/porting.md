# Porting to the 1.0 `ui`

The retained engine (docs/rfc/retained-ui.md) replaced `ui` on the branch
`t3/retained-mode-rewrite-1-0`. What imported the old `ui` was taken off
the branch, and comes back as it is ported. The old code is the reference:
read it at the branch's base, `53e31139c`, with
`git show 53e31139c:ui/<file>` (not `main`, which is older on this
machine).

## The new API, in short

- A view is a function `func()` that runs **once** and makes elements:
  `ui.Box()`, `ui.Column()`, `ui.Row()`, `ui.Text(v)`, `ui.Textf`,
  widgets. `Element.Children(fn)` runs fn once, now, making the children.
  Elements go into the current parent, which mounting, `Children`,
  `Show`, `For`, `Dynamic`, layers and virtual rows set; one made
  elsewhere panics ("ui.Button made outside a view: …"). The window's
  services are methods of the `*ui.Context` that `ui.Current()` returns
  while a view is made and while the window's handlers, effects, timers
  and frames run; a goroutine takes it before it starts.
- State is signals: `ui.NewSignal`, `ui.NewSignalFunc` (types `==`
  doesn't compare), `ui.NewMemo` (writable via `Set`), `ui.Watch`,
  `ui.WatchFunc`, `ui.Effect`, `ui.NewAsync`, `ui.NewAsyncFunc`,
  `ui.Loading`, `ui.Errored`, `ui.IsPending`, `ui.Refresh`,
  `ui.NewSelector`, `ui.Flush`, `ui.Untrack`, `ui.OnCleanup`, after
  SolidJS 2 (docs/ui/data.md). Signals are written in handlers and in a
  `Watch`'s apply; a write in a body, an effect or a binding is reported
  in development (`Signal.OwnedWrite` opts a signal out). Properties take a value, or a function, signal or memo
  giving one (`StringValue`, `BoolValue`, `FloatValue`, `StyleValue`),
  which they then follow. A plain value makes no binding.
- Structure that changes: `ui.Show`, `ui.For` (keyed rows, kept and
  moved), `ui.Dynamic` (plain Go, made again when what it read changes).
- Collections: `ui.List`, `ui.Table`, `ui.Tree`, `ui.GridView` take
  items (a slice, or a function, signal or memo of one), a key and a
  row function, and make only the rows in view, keyed. Selection is a
  `*ui.Signal[K]` (`Select`) or a `*ui.Set[K]` (`SelectMany`, made with
  `ui.NewSet`), whose readers follow only their own keys. A widget of
  its own lays out its children with a virtual container (`virtual.go`,
  `flagVirtual`): see the comment at the top of that file.
- Looks are style attributes of package `style` (`s.Width(s.Fill)`,
  `s.Hover(…)`, bundles made with `s.Of`), given to `Element.Style`; a
  later attribute wins and a zero sets a zero (this replaced one
  `ui.Style` value with zero fields unset, see "Styling: typed style
  attributes" in [retained-ui.md](retained-ui.md)). Their values are in
  package `style`, imported as `s` (`s.Fill`, `s.Center`, `s.Pad(8)`,
  `s.Hex`); colors of the theme are `s.Palette.X` tokens, resolved at
  paint (`Theme.Resolve`). A widget gives its element a
  base style with `baseStyle`, which the app's `Style` merges over.
  States: `Hover`, `Pressed`, `Focused`, `Disabled`, `Checked` styles.
- Behavior is methods: `OnClick`, `OnHover`, `OnPointer`, `OnPress`
  (the old `Dragged()`'s held flag, as a scrubber reads it), `OnKey`,
  `OnFocus`, `Focusable`, `Disabled`, `Hidden`, `Checked`, `Label`,
  `Role`, `Draw` (custom painting with `*ui.Painter`), `Repaint`,
  `Bounds`, `Focus`, `Ref`. `ui.Shortcut(mods, key, fn)`.
- Handlers run between frames, batched and untracked. No `Clicked()`
  answered during a build, no bound `*string`: widgets take signals.
  `Context.After` runs one later (a Tester runs it as `Advance` passes
  its time), `Context.Post` from another goroutine.
- A component outside package ui that makes an element its caller styles
  gives it a base style with `Element.BaseStyle`, which the caller's
  `Style` merges over (a chart's plot and its area).
- Colors that differ by appearance but are not the theme's are
  `s.LightDark(light, dark)`, resolved at paint as `Palette`'s are: a
  theme change repaints and makes nothing (markdown's code and alerts).
- Drawing: `Painter.FillPath`, `StrokePath` (`ui.Path` with caps, joins,
  dashes, trim and fill rules) and `StrokePolyline`, as masks in the
  glyph atlas; a `Draw` function reads no signal, so what it draws
  repaints with `Element.Repaint`, as from an `Effect`.

## How a port is done

1. Read the old widget and its tests at `53e31139c`.
2. Write it on the new engine: an element with a base style and
   `Palette` colors, behavior through handlers, state in signals or in
   the node's side record (`e.x(id)`), painting through `Draw` where the
   engine's boxes and texts are not enough.
3. Port its tests to `Tester`: `Click`, `Key`, `Type`, `Focus`, `Hover`,
   `Scroll`, `Drag`, `Texts`, `HasText`, `Checked`, `Find`, `Stats`,
   `Untracked`. Add a count budget where the widget is meant to be cheap
   (what a change runs, measures, shapes and paints: `Tester.Stats`).
4. Keep it out of apps that do not use it ("Apps pay only for what they
   use" in AGENTS.md).
5. `go vet` on darwin, linux, windows and js/wasm; `go test ./ui/...`.

## ui/richtext

Ported (`ui/richtext`, with `examples/notes`): the `Text` value and its
paragraphs, runs and attributes, `Document` (selection, typing
attributes, undo with formats, `Edit`, `IdentifyParagraphs`, the
commands of toolbars: `ToggleBold`, `SetHeading`, `ToggleList`,
`SetLink`…), `Formatting`, the HTML, RTF, Markdown and JSON codecs (with
`ui/markdown/parser`, brought back as it was), tables (cells, columns
worked out once per table and width, Tab, Enter, cells kept by edits
and pastes), quotations, lists, tasks, blocks of code, links (a hand
over them, only http, https and mailto opened unless `OnLink`),
attachments inside lines and as elements of the app's (`Element`,
focused by Enter, left by Escape), the Markdown shortcuts, the keys of
word processors, input methods composing at the caret, rich copy and
paste, the context menu and the menu bar's Edit and Format commands,
themes in `Palette` colors, and `Document.CaretRect`,
`VisibleParagraphs` and `ScrollToParagraph`.

How it is built: the editor is a `ui.List` whose rows are paragraphs,
keyed by their ids. A row sizes itself (`Element.Measure`) and paints
itself (`Draw`) from the paragraph's layout, which it keeps until what
the layout was made of changes: its runs, style, composition, width,
the look, and what its neighbors make of it (spacing, first-line
indent, list numbers, its table's columns). The `Document` is followed
through a signal: an edit lays out anew the rows whose paragraphs
changed (`Relayout`), and a move of the caret or the selection paints
the rows it touches (`Repaint`). Budgets (budget_test.go), on 10,000
paragraphs: a key typed lays out and paints 1 paragraph, measures 1
node and paints 4 (the row and its ancestors); the caret moving in a
paragraph paints 1, into the next 2; a document of 100,000 paragraphs
lays out 14 and makes 17 nodes in a view of 400 DIPs; a scroll of 60
DIPs lays out the 2 paragraphs coming into view.

Engine additions for it (ui/hooks.go, beside the List's): for widgets
made outside the package, `Element.Measure`, `Relayout`, `BaseStyle`,
`TextClient` (with `TextClient`, `TextInputState`, an optional
`PointerCursor` found among the hovered node's ancestors, and an
optional `Command` taking the menus' `SurfaceCommand`s), `Focused`,
`FocusWithin`, `Context.Clipboard` (formats beside text),
`Context.OpenURL`, `Painter.TextColored`, `Painter.Decorate`,
`Painter.Scale`, `ui.ShapeText`, `ListElement.Reveal` (a part of a
row, as a caret in a paragraph taller than the view), and on `Tester`
`Press`, `Release`, `Cursor`, `Command`, `ClipboardData` and
`SetClipboardData`.

Changed from the old API: `EditorOptions.Font` is `Font`, `FontSize`
and `LineHeight`; an editor's edits are told by `OnChange`, not
`Changed()`; `ParagraphStyle.Align` and `Document.SetAlign` take an
`Alignment` (`AlignStart`, `AlignCenter`, `AlignEnd`, the old values,
so saved JSON reads as before); `TagStyle` returns style attributes;
`HideMarker` takes the style alone; `DefaultTheme()` takes no window
theme; `Attachment.KeepBuilt` keeps a block's element made out of view
(by `ListElement.Keep`, see "The last of markdown and the rich text
editor"); others are made while their paragraph is in view or near it.
`EditorOptions.SpansVersion` is a function the editor follows, not a
number. A `Document` is used on the main thread.

Long paragraphs, the caret's blink, assistive technology, `Spans`,
`Space`, `NoScrollbar`, `ScrollBy`, `ContentHeight` and scrolling while
a drag selects came later (see "The last of markdown and the rich text
editor"), and then the input method client of the whole text, a right
click moving the caret, the caret's line held still and a block's
first width (see "Input methods of the rich text editor").

## ui/editor

Ported (`ui/editor`, with `examples/code-editor`): the code editor
(`View`, `State`) and the diff viewer (`DiffView`, `DiffState`) as they
were: the buffer on internal/rope with its history, remote edits and
line endings; highlighting by `ui/syntax`'s languages (the editor's
`Language`, `Token` and tokenizers are its, no second copy of the
lexers; a language highlights with a parser's `Highlighter` through a
`HighlighterFunc` set as its `Tokenizer`), incremental and in the
background; the gutter, folding, several carets, find and replace, go to
line, brackets, indentation, snippets, completions, hovers and
diagnostics (the LSP hooks), inlays, replacements and blocks of the
app's elements, line styles and backgrounds, soft wraps, keymaps and
chords, the context menu, input methods (the full client of
`TextInputClient`: ranges, marked text, bounds), assistive technology
(the text, the selection, the lines' boxes, a diff's lines read as
insertions and deletions); the diff's model off the main thread, split
and unified layouts, words changed, collapsed unchanged lines,
annotations, review comments and line selection, hunk actions, patches
and git's diffs parsed and written, a minimap's hook (`OnView`), and
editors and diffs as high as their lines in a scroll view
(`FitContent`). Its tests are ported to `Tester`, the scroll bar's
width from the window's theme too.

How it is built: the editor is an element placing its children itself
(`Placer`): the row of each line in view, made as it comes into view
and removed as it leaves it, each painting its gutter and text
(`Draw`), repainted when a hash of what it shows changes (its text,
tokens, selections, matches, marks); the carets and scroll bars paint
in an overlay of their own, the find bar, popups and the app's elements
are retained children. The State is read as it is made and as its
methods run; `Refresh` shows fields set since. A binding reading
`State.Version`, `CursorPos`, `Selections` or a diff's `Hunks` and
`Stats` follows them (a status bar), through signals made only once
one reads them. Budgets (budget_test.go, by counts): a key typed lays
out and shapes its line alone, paints its row and the carets, and
tokenizes the lines whose states it changed (a comment opened: as far
as the view); a step of scrolling makes and paints the rows coming into
view and replays the others translated (pixel-identical to a frame
painted anew); a file of 100,000 lines opens laying out the lines in
view, and a step far down costs what one at the top does, the editor
keeping a view's worth of rows and layouts.

Engine additions for it: `Placer`, `Element.Placer`, `Place`,
`MeasureWithin`, `Remove`, `Shown` (what the window shows of an element
as high as its content, placed again as a container around it scrolls,
linked only by apps calling it), `Reveal` (part of an element's box),
`OnScroll`, `Access` and `AccessChildren`, `Context.Modifiers`,
`TextInputClient` (with an optional `PointerCursor`), `RoleInsertion`
and `RoleDeletion`; `Relayout` of a Placer places its children alone;
nodes that move by whole device pixels replay what they painted
translated (`Painter.copyMoved`, `Stats.Moved`: Lists' rows too), and
`Painter.Visible` marks what read it to paint anew; a text input taking
the focus reveals its caret, not its whole box; Shift turns the wheel
sideways in scroll containers; the modifier keys reach the pointer's
tracking as they change. On `Tester`: `PressButton`, `ReleaseButton`,
`HoldModifiers`, `SetFocused`; `Scroll` moves the pointer first;
`Compose` does nothing while input methods are off; `SetLocale` shapes
text in the language; `FrameRequested` counts what was posted. Apps
without the editor grow by under 4 KB of code (counter-native: the
translated replay, the caret's reveal, the wheel).

Changed from the old API: `View(st)` and `DiffView(d)` return an
element styled with `Style`; fields of a `State` or a `DiffState` set
after it shows take `Refresh`; `Language` is `syntax.Language`, its
`Highlighter` field a `HighlighterFunc` set as its `Tokenizer`; a
popup's keys go through the panel's `OnKey`; the find bar is a group
labeled Find.

Left of it: internal/e2e's code editor tests (with their harness). The docs'
code and diff demos and examples/text-buffer came back on it (see
"The examples, the benchmarks' app and the docs' demos").

## The examples, the benchmarks' app and the docs' demos

Ported, each with tests on `Tester` that end checking `Untracked`:
`examples/gallery`, `blackhole`, `chat-glow`, `clipboard`, `confetti`,
`documents`, `effort-slider`, `flyout`, `launcher`, `mayoi`,
`menubar-flyout`, `menubar-native`, `piano`, `rust-native` (with its
crate, `adder`), `tabs`, `text-buffer`, `text-input`, `timeline`,
`vibrancy`, `wind`;
`benchmarks/mygo`, `internal/inputlatency` and `website/docs-demo`.

How they are built:

- **benchmarks/mygo** keeps its scenes and the recorder's protocol
  (`ready`, `start`, `done {…}` on standard output, `BENCH_WARMUP`,
  `BENCH_FRAMES`), so benchmarks/run drives it as before, written as a
  1.0 app is: a recorder element paints nothing, counts the frames it is
  painted in, asks for the next (`Painter.AnimationFrame`) and has the
  scene take its step before it (`Context.Post`). The scenes change
  signals their elements follow: the grid's 600 cells their text and
  color (a memo, the text and the style each: 1,200 bindings a frame,
  no node made), the document's column its width (one binding; its 40
  paragraphs break their lines anew), and the list scrolls 8 DIPs a
  frame (`ListElement.ScrollBy`), its rows replaying what they painted,
  moved. Its test runs every scene headlessly through a whole run and
  counts what a step costs.
- **internal/inputlatency**'s view is in a file of its own (view.go),
  which a test runs in every mode; measure_darwin.go is as it was.
- **website/docs-demo**: every page's preview comes back, the demos'
  state in signals made per window. A page whose widgets are not in 1.0
  yet keeps its demo as a note naming them (`notYet`), so that the
  pages and the demos still match one to one (TestPagesAndDemos).
- **gallery**: the router, the sidebar following the history, the
  toolbar with its path, the command palette, and the pages; a page's
  own state is made by the page, which the router keeps while near.
  Where a widget is missing, the card says what it waits for.
- **timeline** plays its intro on a `ui.Timeline`, the tweens' values
  read by the moving elements' styles; its controls are the timeline's
  methods (`Play`, `Pause`, `Reverse`, `Seek`) and its scrubber follows
  `Progress`.
- **blackhole**, **wind**, **chat-glow** and **confetti** draw as they
  did, on the frame clock and canvases (below): blackhole's camera and
  chat-glow's ring and edges move in an `OnFrame` loop that repaints
  their drawings alone and stops as they come to rest; wind wakes its
  texture with `Context.After` as before; confetti's pieces fly in one
  overlay drawing that a loop repaints while any is in the air, each
  piece's turn and tilt a `Matrix`. Blackhole shows a note in place of
  its shaders where `Painter.Accelerated` says the frame draws on the
  CPU. chat-glow's edges, conic gradients blurred by the element's
  `Blur` in the old ui, are a shader of their own (edge.kage), as 1.0
  has no element blur.
- **piano** and the docs' and gallery's Markdown streams play on the
  window's clock (`Context.After`), not goroutines sleeping, so their
  tests advance a `Tester`'s; the piano strikes its keys through a
  function the tests replace, so they press keys without sounding.
- **text-buffer** edits its 100,000 lines with `ui/editor`, in place of
  the old `TextAreaBuffer`.

Engine additions for them: `Context.Vibrancy` (a `Reader[bool]`, which
follows `mygo.Window.SetVibrancy` once read) and `Tester.SetVibrancy`;
`Context.Root` (the root's element, to style, as transparent over a
material); `LinearGradient`, `Painter.FillPathGradient` and
`StrokePathGradient`; `Render` (a view drawn without a window, on the
CPU); `ImageOptions` for `Painter.ImageRegion` (flipped, tinted:
sprites facing left, fading, silhouettes); `ListElement.ScrollBy`;
a `TextInputClient` with a `Command(name, run)` method takes the Edit
menu's commands, as a `TextClient`'s does. counter-native's release
build grew by 112 bytes with them (8,683,458 to 8,683,570: the drawing
of paths checking for a linear gradient); examples/hello did not
change.

Simplified, waiting for what is not in 1.0 yet (the gallery's notes of
what was not, `notYet`, went on 2026-12-04, its pages showing them all:
progress bars of unknown progress, the bases, borders of each side and
dashed ones, gradients and stripes as backgrounds, wavy and dotted
underlines, `Loop`, keyframes and timelines, a container's shared
selection, right to left and the Glass page):

- **The window**: `Context.Size` (the gallery has no compact layout of
  a phone's width; effort-slider centers a stage of the demo's size),
  zoom (`SetZoom`, the gallery's Cmd+= and Cmd+-), the Languages page's
  formats in the language chosen (the window's language stays the
  system's), `Context.Locale` followed as it changes by apps' own
  bindings, and the router's system stack
  and `HideTabs` (the tabs example's settings show a back button of
  their own on every platform).

## Decisions

- The updater plugin draws its window in native UI only (2026-12-03,
  done): `updater.Plugin` shows the native window `updater/native` drew
  (now `nativewindow.go` and `notes.go` in package updater), and the web
  page window (`window.go`, `page.html`, its service) and the `native`
  package went. The bridge between the updater and its window,
  `internal/frontend`, stays.

## The plugins of native UI

Ported, with their examples and tests: `plugins/terminal`
(`examples/terminal`), `plugins/loading` (`examples/loading`),
`plugins/sfsymbols` (`examples/sf-symbols`), `plugins/updater/native`,
`plugins/game` with `plugins/game/gamepad` (`examples/farm`).

How they are built:

- **terminal**: the view is an element per row of the grid (a `For` over
  the rows' indices, each covering the view and painting its band), an
  overlay (the composition, the scroll bar) and the root (background,
  padding). The reader goroutine posts a refresh (`Context.Post`), which
  reads the render state on the main thread as the old paint did and
  repaints the rows that changed: made anew or moved, the cursor's old
  and new rows, the selection's (in the rows' keys), the search's matches
  and the hovered link's; images repaint every row. The blink, a
  synchronized update's second, the autoscroll and the search's steps
  wait on the window's clock (`Context.After`). Input: `TextClient` for
  text, compositions, key releases (Kitty's), the Edit menu's commands
  and the pointer's shape; `OnKey`, `OnPointer`, `OnPointerMove`,
  `OnScroll`, `ContextMenu` (empty, doing `RightClick`'s action or
  reporting the press to a program that takes the mouse), `OnFileDrop`;
  the clipboard's prompt is an `AlertDialog` in a `Dynamic`. Budgets
  (budget_test.go): a row written makes and paints that row alone, lays
  out nothing and runs no binding; a blink paints the cursor's row; a
  line scrolling in makes one row; idle does nothing. All of the old tests
  run on `ui.Tester` through an adapter (helpers_test.go).
- **loading**: each indicator is an element whose `Draw` paints it at the
  frame's time and calls `Painter.AnimationFrame` while it moves: a frame
  paints the indicator and its ancestors, runs no binding and lays out
  nothing (a budget for all 29). Flip's turn in perspective is a
  projective `ui.Matrix`; Comet and Radar fill with conic gradients.
  `Options.Paused` is a `func() bool`, read in an effect.
- **sfsymbols**: `Symbol` is an element whose `Draw` tints the system's
  symbol in its color as the theme shows it (`Color.In`).
- **updater/native**: the session's view is a signal its goroutine sets;
  the parts are made again per prompt (`Dynamic`) and the progress bar
  follows a signal of its own (a budget: progress makes nothing). The
  window fits the parts from its `Draw`, after layout. Its look is a pair
  of themes the window follows the appearance with (`SetThemes`).
- **game**: `View` is an element whose `Draw` runs the steps due and
  draws, painting again each frame; keys by `OnKey`/`OnKeyUp` and
  `KeyEvent.Physical`; the camera's transform is a `ui.Matrix`.

Engine additions for them: `Element.OnScroll` (`ScrollEvent`, the
platform's deltas, precise and momentum, and the modifiers),
`Element.OnKeyUp`, `KeyEvent.Physical`, key releases and an optional
`KeyReleased` on a `TextClient`, `Context.Modifiers` (and pointer
trackers told again as the modifiers change), `Context.SetThemes`,
`Clipboard.Formats`, `Color.In`; for drawing, `Font`, `Shape`, `Glyph`
and `Painter.Glyphs` (glyphs placed one by one), `Painter.ImageRegion`,
`Painter.AnimationFrame`, `Now`, `ReduceMotion`, `Painter.Transform`
with `Matrix` (paths now follow a painter's transform too),
`GradientStop`, `ConicGradient` and `Painter.FillPathConicGradient`; on
`Tester`: `Wheel`, `KeyUp`, `KeyPress`, `KeyRelease`, `HoldModifiers`,
`SetDark`. counter-native's release build grew by 448 bytes with them
(8,666,354 to 8,666,802): 112 for the scroll event kept for OnScroll and
pointer trackers told of the modifiers, 160 for the frame's check of
drawings asking to paint again and paths' transforms and paint, 48 for
the themes a window follows, 128 for KeyEvent.Physical; examples/hello
did not change.

Left of them: the terminal's pointer shape following a program's OSC 22
change or Command pressed while the pointer rests and nothing else
changes until it moves (the modifiers re-track it, a program's shape
waits for a move); the window losing the keyboard does not end a
selection drag (a canceled press does); a right press reported to a
program that takes the mouse goes with its release at once, from the
context menu's request; an input method's dead key after Option as Alt
cannot be refused, only ignored; scrolling still paints every row that
moved rather than replaying their ops translated. The loading
indicators' reduced motion is read as they paint: one at rest does not
start moving when the preference changes until it paints again. The
updater window lays out left to right in right-to-left languages (rows
have no reverse direction yet), its notes' links are not reached
by Tab, and its notes' code blocks clip rather than scroll sideways. The
farm's sprites take no tint (images have none in the scene): the night
is a shade over the world. `Input.Focused` turns false when another
element takes the keyboard, not when the window loses it.

- The values of a style's fields move to package `style`
  (`github.com/egoist/mygo/style`, imported as `s` in examples and docs),
  and `ui.Style` stays (2026-12-03, user): `ui.Style{Width: s.Fill,
  Align: s.Center, Justify: s.Center, Padding: s.Pad(16)}` (superseded by typed style attributes, see "Styling: typed style attributes" in [retained-ui.md](retained-ui.md)). In `style`:
  lengths (`Length`, `Fill`, `Auto`, `Px`, `Percent`), `Edges`/`Pad`,
  `Frac`, `Shadow`, `Pose`, `Horizontal` and `Vertical`, positions,
  overflows, weights, cursors, colors (`Color`, `RGB`, `RGBA`, `Hex`,
  `LightDark`, `Transparent`) and the theme's color tokens
  (`s.Palette.Text`). One alignment type serves `Align`, `Justify`,
  `AlignSelf` and `TextAlign`: `Start`, `Center`, `End`, `Stretch`,
  `SpaceBetween`, `SpaceAround`, `SpaceEvenly`, a value that means
  nothing for a field acting as `Start`. `Style`, `Transition` and
  `Theme` stay in `ui`, which does not alias what moved. Done
  (2026-12-03), by one rewrite of everything with a go/types tool:
  ui reads the values' unexported bits through small methods
  (`Color.Token`, `Color.Pair`, `Length.Resolve`, `Length.Percent`,
  `Edges.IsSet`, `Fraction.Value`), `Color.In(t)` became
  `Theme.Resolve(c)` (the theme stays in ui), and `style.ParseHex` and
  `style.Colors` (Palette's type) are new. counter-native's release
  build went from 8,684,466 to 8,684,418 bytes.

- Components do not take the window's context (2026-12-03, decided on
  the user's question): where new elements go is a stack of current
  parents, as the current owner already is, which mounting, `Children`,
  `Show`, `For` and `Dynamic` push and pop on the main thread.
  `ui.View(func() {...})`, `ui.Column().Style(...).Children(func() {...})`,
  `ui.Text(v)`, `ui.Button("+")`, `ui.For(items, key, func(item T)
  {...})`, `ui.Shortcut(mods, key, fn)`. An element made outside a view
  panics with what to do ("ui.Button made outside a view: make elements
  in a view, Show, For or Dynamic"). The window's services (`Theme`,
  `SetTheme`, `Post`, `Now`, toasts, `ShapeText`) are on the
  `*ui.Context` that `ui.Current()` returns, valid while a view is made
  and while the window's handlers run; goroutines capture it, as they
  capture a context today. Done (2026-12-03), in the same rewrite: the
  current contexts are a stack (`current`, its top in `top`) that
  `Context.in` pushes as it sets the parent, and that the engine's
  handlers (`engine.handle`), events, frames, timers, what
  `Context.Post` runs and `ui.Effect`'s runs push too; a panic pops what
  it left. Bodies that still use the window's services start with
  `c := ui.Current()`; internal helpers keep a context parameter only
  where they use it. Constructors whose first step makes an element read
  the context with one load (`here`), so they still inline:
  counter-native stayed at 8,684,450 bytes (32 more than before the
  stack, for the stack itself).

## Form controls

Ported, with their tests on `Tester` (count budgets from `Tester.Stats`),
their docs pages and demos, and their places in the gallery: `Toggle`,
`ToggleGroup` and `ToggleBase`; `Radio`, `RadioGroup` and `RadioBase`;
`CheckboxGroup`; `Spinner`; `SplitButton` and `PrimarySplitButton`
(`SplitButtonParts`); `StepSlider` and `RangeSlider`; `SearchField`;
`Autocomplete`; `TokenField` with `Query`; `EditableText`; password
fields (`TextInputElement.Password`), `TextInputElement.AutoComplete`
(Combobox tells `AutoCompleteList`) and `TextInputElement.Search`.

Engine additions:

- A roving tab stop: a group's members (`nodeExt.rove`) are one stop of
  Tab, the group's `stop` the one it stops at, resolved when Tab needs
  it among the members enabled and shown (`skipsTab`, `tabStop`), so
  that a member disabled later gives the stop on. focusOrder and
  tabOrder reach it through `engine.skipTab`, which the first group sets
  (`roveIn`). ToggleGroup, RadioGroup and SplitButton use it; the arrows
  of a group inside a `Toolbar` go on to the toolbar's controls past its
  ends.
- A disabled element disables what it holds: presses, Space and Enter,
  Tab and assistive technology's actions pass over its descendants,
  which assistive technology sees disabled, and disabling it takes the
  focus from inside it.
- `nodeExt.keepFocus`: a press on the element leaves the focus where it
  is (a token's remove button beside the field's input).
- The text editor: `password` (bullets, no copy or cut, words over the
  whole text, a double click selecting all, nothing told to input
  methods or assistive technology, `TextTraits.Secure`), `complete` and
  `search` told to assistive technology by its `describe`, which tells
  the placeholder too; `keys`, a hook taking keys before the editor (the
  suggestions' arrows and Enter, Escape); `replaceAll`, an undoable edit
  of the whole text with the caret at its end.
- `RoleToggleButton`; `Checkbox` keeps its signal as its widget, for
  `CheckboxGroup`; sliders' Home and End, their knob's middle mapped
  over the track less a knob, and the step told to assistive technology
  (`sliderStep`).

API changes from before 1.0: values are signals (`*Signal[T]`,
`*Signal[[]string]` for tokens) in place of pointers, and `OnClick`,
`OnSubmit` and the signals replace `Clicked`, `Changed`, `Submitted` and
`Chosen`; `Spinner()` takes no context; `SplitButtonParts`' fields are
`Element`s; `Password` takes a `BoolValue`; `SearchField` and
`Autocomplete` return the `*TextInputElement` of their text, and
`TokenField` a `*TokenFieldElement` whose `Label`, `Placeholder` and
`Focus` reach its input and whose `Query` binds a signal (the app debounces
with `Context.After` rather than asking `Changed` every frame);
`RadioGroup` is laid out as a row with `Style` (no `Row()`); the Spinner
keeps turning while the desktop asks for less motion, as before and as
the system's.

`EditableText` in a `List`'s, `Table`'s or `Tree`'s rows and its passing
a click on to a card around it, and a token field's chips wrapping onto
more lines, came later (see "Layout, collections and the inspector's
rest" below).

Ported since (with the overlays): `ToggleGroup` returns a
`*ChoiceElement` for `FillEqually`; a split button in a toolbar shows no
face of its own until hovered, and both its items go into the toolbar's
overflow menu.

Sizes, release builds: counter-native 8,700,994 → 8,701,058 bytes (+64:
the disabled-ancestor checks in pointerDown, activate, accessAction,
accessTree, focusOrder and the `Disabled` binding, about 350 bytes of
code, the rest alignment); examples/hello 9,902,786, unchanged.

## Forms, dates, colors, outlines and the find bar

Ported, with their tests on `Tester` (budgets of `Stats` included), docs
pages and demos, and the gallery's cards: `Form`, `Field` (`Description`,
`Error`, `Invalid`, `DescribedBy`, `ErrorMessage`, `Control`) and
`Fieldset`; `Calendar` (`Browse`, `OnChoose`), `DateInput`, `TimeInput`;
`ColorPicker`, `ColorWell`; `FindBar`; `OutlineTable`, and on `Tree`
`Indent`, `Prefix` with `TreeRow.Arrow`, Option-click and Option+Right
and Left (Shift elsewhere) opening and closing all inside an item, and
collapsing an item choosing it from a row inside.

The engine gained: `Style.Invalid`, the state of an invalid element
(and the inspector's `:invalid`); on every element `LabelledBy`,
`Description`, `Invalid`, `DescribedBy` and `ErrorMessage`, kept in a
side record (`accessRel`, form.go) that the access tree reads; an active
descendant, the child assistive technology has the focus on while its
element has the keyboard's (a calendar's day under the keys); what is
inside a disabled element takes no presses and Tab passes it;
`Context.Region` and `Tester.SetRegion`, and the controls' formats and
MyGo's own strings following the language and the formats as they
change, by a hook the first of them sets (formats.go); `RoleColorWell`;
assistive technology's expand and collapse of a tree's row open the
item asked for without choosing it. `DecimalInput` now tells its fault
to assistive technology (invalid, its message) and shows it under its
control in a `Field`.

API changes against the old: values are signals (`*Signal[time.Time]`,
`*Signal[style.Color]`, `*Signal[bool]` for the find bar's open), and
`Changed` is gone: watch the signal, or `OnChoose` for a calendar's day
picked. `FindBar(open, query, matches func() int, current)` follows a
function counting the matches and shows nothing while closed.
`OutlineTable(roots, key, children, columns, cell)` takes a key like
`Tree` and keeps its open items in `Expanded`'s `Set`; `OutlineState`
and `OutlineRow` are `Tree`'s `Set` and `TreeRow` (`Depth`,
`HasChildren`, `Expanded`, `Arrow`). A time input types on a touch
screen's keyboard since (the hours and minutes segments are the input
method's, `digitsEditor`, with the digits' keyboard, as a finger taps
them: the engine's `byFinger`). Left out: `Generation` (the items are walked again as
the signals the roots and `children` read change), the find bar's
`Radius` (style the element around it). (The platforms' action flags,
`AccessNode.Actions`, which this port left unset, came back with the
Linux GUI tests' fixes below.) The widgets' looks are made as the first of them is (`lazy`),
not by ui's init: counter-native's release build grew by 432 bytes with
all of it (8,700,994 to 8,701,426: the `Invalid` field of every `Style`
and its merging, the access tree's relations and active descendant, the
disabled ancestors' check of presses and Tab, the locale hook); hello
did not change (9,902,786).

## Canvases, the frame clock and animated values

Ported: `Canvas` (`NewCanvas`, `Draw`, `Bitmap`, `Size`), a frame clock
(`OnFrame`, `FrameLoop`, `Frame`), animated values (`NewAnimated`,
`AnimateTo`, `Spring`, `Keyframes` with `Keyframe` and
`KeyframeOptions`, `Loop`, and an `Animated`'s `Jump`, `Velocity`,
`Settled`, `Target`, `Stop`, `Play`), `Project` and `Rubberband`,
timelines (`NewTimeline`, `TimelineOptions`, `Tween`, `AfterPrevious`,
`WithPrevious`, `AtTime`, `AtLabel`, `Label`), and the examples
blackhole, wind, chat-glow and confetti (above). Their tests are on
`Tester`, with budgets of what a frame costs and checks that nothing asks
for frames once at rest.

Engine additions: frame loops run in one batch before the motion engine
steps, through a hook (`engine.loops`) that apps without one leave nil;
`Tester.Animating`, `FrameRequested` and the `Recorder`'s frames count
and run them, at the video's times in a recording. An `Animated` and a
`Timeline` are frame loops whose value is a signal, so bindings and
`Draw` functions read them as they move. `Painter.Accelerated` tells a
drawing whether the frame draws on a GPU, and paints again if that
changed as the frame presented. `Animation.NonMotion` keeps a value
moving under Reduce Motion; `SpringOptions.Velocity` sets a spring off
at a speed (a fling's). Fixed on the way: a style's `Cursor` changing
under the pointer shows at once, and a row that shrinks its children,
or a box whose `MaxWidth` bounds it, measures their heights as arranging
lays them out (wrapped text in a shrunk child measured too short).

Changed from the old API: values keyed on an element and read in a
frame (`e.AnimateTo(key, target, a)`, `e.Spring`, `e.Jump`,
`e.Velocity`, `e.Settled`, `e.Keyframes(key, …)`, `e.Timeline(key, o)`)
are values made once in a component, which follow a target function
(`AnimateTo(func() float32, a)`) or are set (`Set`, `Animate`, `Jump`,
`Play`); `Arrived` is a `Watch` of `Settled`; `KeyframeOptions.Run` and
`TimelineOptions`'s `Run`, `Reverse`, `Seek` and `Progress` are methods
(`Play`, `Restart`, `Reverse`, `Pause`, `Seek`, `SeekProgress`); a
timeline's `Tween` returns a `*Memo[float32]` rather than the value in
this frame; `Placement` is `TweenPlacement`; custom frame-by-frame
motion is a `FrameLoop`, not `Painter.AnimationFrame` with the painter's
time. A Canvas draws whole: the old regions drawn at a scale of their
own, and canvases cached by a drawing, are left out, as no port needed
them. `AnimateColor` is an animated value, `NewAnimatedColor` and
`AnimateColorTo`. Also left: the list's `FollowEnd` (chat-glow scrolls to its last message with
`ScrollTo`). counter-native's release build grew by 96 bytes (8,700,994
to 8,701,090: the frame's check of the nil loop hook, 48; the spring's
`Velocity` checked with its options, 16; the window's fields for
`Accelerated`, 32); examples/hello did not change.

## Drawing, element effects and masks

Ported: gradients of elements (`Style.Gradient` and
`Style.BorderGradient`: `*LinearGradient` with stops and Oklab,
`*RadialGradient`, `*ConicGradient`, `*Stripes` over the background),
`Painter.FillGradient` with stops and Oklab, `FillRadialGradient`,
`FillConicGradient`, `FillPathRadialGradient`; `Painter.ClipPath`;
per-corner radii (`Style.Corners`, `style.Round`); inset and several
shadows (`style.Shadow.Inset`, `Style.Shadows`, `Painter.InsetShadow`);
`Style.ClipInset` (hiding from the pointer too); masks (`Element.Mask`
with `Mask`, `MaskBox`, `MaskComposite`); `Element.Cache`, `Element.Blur`
and layers for `Element.Effect`; `glass.Group` (`glass.NewGroup`,
`GroupElement.Pane`); wide-gamut colors (`style.Oklch`, `style.P3`,
`Color.MixOklab`, `Color.SRGB`, `Color.Wide`) in fills, borders,
shadows, stripes, gradients, glyphs and `EffectColor` (so ui/shader's
uniforms), with the window host switching Metal to a wide gamut
(`useWide`); `YUVImage`, `YUVFormat`, `YUVMatrix`, `Bitmap.UpdateYUV`;
`Bitmap.ReleasePixels`, `DecodeImage`, `DecodeBitmapScaled`, and EXIF
orientation in `DecodeBitmap`. Their tests are back as Tester and render
tests (drawing_test.go, mask_test.go, cache_test.go, effect_test.go,
widecolor_test.go, bitmap_test.go, yuv_test.go, style/widecolor_test.go,
ui/shader's TestWideColors, glass's TestGroupMergesNearPanes), with
`Tester.Stats` budgets for layers and blur.

Engine additions: `Stats.Layers` (layers rendered); an element's layer
(`effectState` on `nodeExt.fx`) renders its subtree untransformed at the
layer's corner with a painter of its own, and is kept while its look
(its resolved style but for the pose and opacity, which the layer op
takes), focus ring, theme, scale, size, place within a pixel and subtree
paint the same; a pose or opacity change of an element in a layer marks
the element alone, not its subtree; an element leaving its layer has its
subtree paint anew (`forgetPaint`), as their ranges are the layer's;
`clipSelf` (ClipInset and masks) runs before the layer, which it clips;
`engine.paints` counts paints, by which masks of layers and path clips
are kept (`keptMask`) a paint after their last use; `Painter.copy` carries
the scene's wide colors along with ops and glyphs.

Changed from the old API: gradients, shadows, masks and clips are style
fields or element methods, not element methods per kind
(`LinearGradient`, `RadialGradient`, `ConicGradient`, `Stripes`,
`BorderConicGradient`, `InsetShadow`, `ClipInset(...)`,
`MaskLinearGradient`, `Masks`): `ui.GradientFill(g)`,
`s.Shadow(s.BoxShadow{…, Inset: true})`, `s.ClipInset(…)`,
`Element.Mask(...)`. Gradients and the list of shadows are held by
pointer, so that styles compare; make them once, as package variables. `Oklch` and `P3` moved to package `style`.
`Element.Blur` takes a value or a signal (`FloatValue`). A cached
element's Draw is part of what it holds: a Repaint of the element
alone draws the layer as it is. `Corners` with 2 or 3 values follows
CSS's border-radius.

Size: the port grew counter-native's release build (macOS) from
8,735,202 to 8,786,098 bytes; with what it adds behind hooks it is
8,752,290 (+17,088, of which 16,384 is one more page of `__TEXT`; Windows
8,821,760 → 8,839,680; examples/hello unchanged). Painting gradients
(`gradientBox`, the gradients' paint) is reached only through a method of
the `Gradient` interface, so only apps that make a gradient link it.
Mixing and painting wide colors, copying them with ops, and the window
host's wide-gamut switch (`useWide`, Metal's `SetWide`, the surface's
`WideGamut`) hang off `internal/widecolor`: the first wide color made
(`fromWide`) calls ui's registered hook, whose `EnableWide` is only
reachable from there. Layers' type is reached only once a layer is made
(`layerDrawn`), and masks' through the `masker` interface. What remains,
about 4 KB of code and as much of type data, is what every style has:
the new fields of `Style` and the wider `style.Color` in its comparison,
hashing, `With` and `styleDiff`, per-corner radii, shadows and inset
shadows, `ClipInset` in painting and hit testing (plain fields, with no
constructor to hang them off), and the new methods' names in `Painter`'s
and `Element`'s descriptors. A `Color` without its wide components
measured no smaller, so it keeps them inline.

`Blur` in transitions came with motion (`Style.Blur` in an `Enter` or
`Exit`), and its layer took its pose and opacity only later (see "Fixes
from the Linux GUI tests").

A cached subtree and a group's layer render at the scale their pose
shows them at, and text under a pose or `Painter.Transform` that scales
it rasterizes at that scale, in steps (`scaleBucket`) while it animates,
as before 1.0 (rasterscale.go, rasterscale_test.go). An element in a
layer whose pose or opacity alone animates paints the layer as it is,
not what it holds, in each frame (`engine.tick`).

Left: WebP and BMP in `DecodeBitmap` (they would grow every app that decodes:
an app imports their decoders, as docs/ui/image.md says); wide colors drawn only inside a
layer switch no window to a wide gamut. Effect layers in steps of 64
pixels came later (see "The last of markdown and the rich text
editor").

## What is left

Ported: the engine, `Button`, `PrimaryButton`, `Checkbox`, `Switch`,
`Slider`, `ProgressBar`, `TextInput` and `TextArea` (one editor,
textedit.go, a paragraph at a time; see "Text and input" below),
`RichText` (since composed of its elements: "Rich text composed of its
elements"), `Element.Selectable`, `Link`, `NumberInput`,
`DecimalInput`, `ScrollView`, `Divider`, `Spacer`; `Image`, `Icon`,
`Bitmap`, `SVG`; navigation and
structure: `Router` (history, params, layouts with `Route.View`, pages
kept hidden near the one shown, focus, Links to paths), `BackButton`,
`ForwardButton`, `Tabs` with `TabPanels`, `Segmented`, `Sidebar` with
`SidebarSection`, `SidebarItem` and `Badge`, `Split` (and its vertical
and percent kinds, `Reset`, `Second`, `Gap`, `Limits`), `Toolbar`,
`Collapsible`, `Accordion`, `Breadcrumbs`, `Stepper`, `Meter`, `Rating`,
`Avatar`; `examples/counter-native`;
`native/internal/roundtrip/app`. Overlays: the engine's layers
(`ui/layer.go`: anchored and window-filling roots above the view, modal
ones holding the pointer, the focus, the shortcuts and assistive
technology, dismissed by a press outside or Escape, the focus given back
as they close), `Overlay`, `Popover`, `Dialog`, `AlertDialog`,
`Element.Tooltip`, menus (`Element.ContextMenu`, `Element.Menu`,
`MenuButton`, the system's through `surface.Conn.PopupMenu`, and drawn in
the window: `PopoverMenu`, `PopoverMenuButton`, `SetMenuPresentation`),
`Select`, `Combobox`, toasts (`Context.Toast`, `ToastAction`,
`AddToast`, `CloseToast`). The collections: `List` (virtual, fixed or
measured rows, keyboard, single and multiple selection, type to
choose), `Table` (headers, widths the user drags, sort order), `Tree`
(expand and collapse, by keys too), `GridView`. Motion (`ui/motion.go`, `ui/transition.go`,
`ui/content.go`), below the view: `Style.Transition` (a `*Transition`:
an `Animation`, springs `Smooth`, `Snappy`, `Bouncy` or curves with
`Linear`, `EaseIn`, `EaseOut`, `EaseInOut`, `Bounce`, `CubicBezier`, and
a `Delay`) animates what a change of the resolved style changes, by a
binding, a state or the theme: colors, opacity, radius, shadow, `Pose`,
and with `Position` and `Size` the layout's box, on tracks retained on the
node that the frames step; `Style.Pose` (translate, percent of the box,
scale, rotate, origin) moves paint and the pointer, not layout;
`Style.Enter` and `Style.Exit` for presence in `Show`, `For`, `Dynamic`
and layers (a closed overlay's root stays as a layer that takes no input
until its elements left; a dialog's backdrop fades with its panel);
`Element.ContentTransition` (crossfade, `Numeric` roll, `Morph`, and
icons and images that change; see "Content transitions" below); reduced motion
from `Preferences.ReduceMotion` (`Tester.SetReduceMotion`); the frame
asks for the next only while something moves (`Tester.Animating`,
`Tester.FrameRequested`). Apps without a `*Transition` or a
`ContentTransition` do not link the code that animates
(`TransitionValue`, `motionEngine`).

What connects native UI to the window and the platform (ui/platform.go
explains how each feature reaches the engine, by hooks its constructor
sets, so that apps without it link none of it): `WebView` and
`NativeView` (`PlatformView`) placed under the surface where their
elements lay out, with a hole, covers of what takes the pointer over
them, the press, Tab in and out and the keys their pages leave
(`WebViewPress`, `WebViewTabOut`, `WebViewKey`), the page in the
accessibility tree, and placements made again only in frames that moved
boxes; `NativeGlass` with `Context.NativeGlassSupported` and
`Painter.Hole` (the system's glass, `Surface.PlaceGlass`); title bars
drawn by the view: `Context.TitleBar` (a signal), `Element.DragWindow`,
`OnWindowDoubleClick`, `MaximizeButton`, `DragRegionAt`, and frames cut to
`surface.Conn.ContentCorners`; drops: `OnFileDrop`, `OnFileDragOver`,
`OnDataDrop`, `OnDataDragOver`, typed `OnDrop[T]` and `OnDragOver[T]`,
the drop formats told to the surface; drags: `Drag`, `DragFrom`,
`DragData`, `DragDataFrom`, `OnDragMissed`, `OnDragging`, a copy of the
element following the pointer, Escape giving up; `OnTouch` (fingers,
`Touch`); flyouts fitting their content (`surface.Conn.ContentSize`,
`Fit`) and the window's Escape (`surface.Conn.Escape`); plugins/automation's
hook (`surface.Automate`, gated by `mygo_noinspector`). The view now runs
once NewWindow returned (#1053). Tester: `SetTitleBar`, `WindowDrags`,
`TitleBarDoubleClicks`, `MaximizeButton`, `DragRegionAt`, `DragFiles`,
`DropFiles`, `DragData`, `DropData`, `DataDrag`, `FinishDataDrag`,
`Touch`, `SetNativeGlass`. Examples back: `embed-webview`, `drag-drop`,
`native-module`'s app (its motion module's GPU texture came back with
"Images, charts and the rest" below).

Ported since, accessibility, menus and the bases without a look. Engine
additions: `Element.IgnoreInput` (the pointer and the keys pass a
subtree), `AccessHidden` and `AccessDisabled` (inherited down the access
tree), `Lang` (the text stack's language and the tree's), `Controls`,
`AccessSelected` and `PositionInSet`; the children of leaf roles
(buttons, check boxes, sliders, tabs, menu items…) presentational and
naming them, as ARIA; keys given twice under one parent logged with
where the second was given; `RoleListBox` and `RoleOption` (a list and
its selectable items to the platforms); `Context.Announce` and toasts
read out (`AccessTree.Announcements`, `Tester.UseScreenReader`,
`Tester.Announcements`). `Context.WindowActive`, `WindowHidden` and
`Region` are signals (`Tester.SetWindowActive`, `SetWindowHidden`,
`SetRegion`), a window not active drawing its accent in
`Theme.InactiveAccent`; `Preferences` has `Accent`, `TextScale`,
`Pointer`, `AnyPointer`, `NoHover` and `NoAnyHover`, which the default
themes follow (`Theme.WithAccent`, `Theme.WithPreferences`). Menus:
items' `Icon` (`MenuIcon`, an interface `*mygo.MenuIcon` meets, drawn
menus decoding it once per icon only when an app sets one), `IconColor`,
`Content` (`MenuItemContent.Highlighted`, a signal), `ID` (the highlight
kept as the menu is built anew), `OnHighlight`, `Menu.EditItems` (a
`TextClient`'s or `TextInputClient`'s `Command`), choosing by press,
drag and release (`engine.menuRelease`, on the pointer's release after
the press that opened the menu) and the pointer's aim toward an open
submenu (a triangle and a grace of 300 ms). The bases: `ButtonBase`,
`CheckboxBase`, `CheckboxStateBase` (`CheckState`), `SwitchBase`,
`SliderBase`, `TextInputBase`, `TextAreaBase`, `TabsBase`,
`SegmentedBase`, `CollapsibleBase`, `AccordionBase`, `TreeBase`,
`MenuBase`, `ContextMenuBase`, `SelectBase[T]`, `PopoverBase`,
`DialogBase`, `TooltipBase`, `ToastViewportBase`, and `AttachTo`; the
built-in widgets are those bases with the theme's look (`Select` is
`SelectBase`'s popup, a list box whose options take the focus, no longer
a drawn menu).

API changes from the old: a base of several parts returns them in a
`…Parts` struct (`MenuParts.Trigger`, `SelectParts.Popup`, `TabsParts.List`)
in place of the old option structs and render callbacks; menu and select
items run `OnClick` as they are chosen (the old `Chosen`/`Clicked`
callbacks), and the highlighted item is the one with the focus, for the
`Focused` style (the old `Highlighted` state of an item's look);
`WindowActive`, `WindowHidden` and `Region` return signals in place of
values read in each frame; `MenuItem.Icon` takes a `MenuIcon` interface,
so that package ui does not import package mygo; `AttachTo` returns
nothing and lasts as long as its component; its old anchors are
`Placement.EdgeMargin` (`AttachEdgeMargin`), `Element.AttachedPlacement`
(`AttachedAnchors`, a signal of the side the panel went to) and the
origin a posed panel grows from by default (`AttachedOrigin`).

Ported since, the overlays left: live regions (access_live.go: what a
`RoleLog` gains, a `RoleStatus`'s text as it changes and a
`RoleAlert`'s at once, `AccessTree.Alerts`, `Tester.Alerts`);
`ComboboxBase` (`Input`, `Popup` with `Item` and `Empty`, `Open`,
`SetOpen`, `Close`, `Filtering`, `Filter`, `Highlighted`), the field
keeping the focus and the option highlighted its active descendant,
with `Combobox`, `Autocomplete` and `TokenField` made of it in place of
drawn menus; submenus in `MenuBase` (`MenuParts.Submenu`: `Trigger` and
`Popup`, Right, Left and Escape, the pointer's aim, press-drag-release);
`AttachTo`'s anchors (above); the theme's popovers, dialogs, alerts,
selects' and comboboxes' options, drawn menus and tooltips coming and
going with motion (150 ms, a fade from 96% grown from their anchor, a
fade alone for less motion; later taken out, since pre-1.0 overlays
showed at once and 1.0 keeps behavior: they show at once again), with
`Menu.Style` and
`Context.SetTooltipStyle` styling the panels the app does not make; a
toolbar's overflow menu (controls go from the last into the menu of a
More button: toggles checked, menu buttons' menus as submenus, split
buttons' two items, groups set apart). Engine additions:
`Element.ActiveDescendant`, `nodeExt.choose` run by a click before
`OnClick`, `attachedOrigin`, a `contentFitter` hook in arrange (a widget
that fits its children to the room it got, without running the view)
and `flagOver` (what it hid, apart from the app's `Hidden`). API changes:
`ToggleGroup` returns a `*ChoiceElement`; a base of several parts gains
`ComboboxParts`; `MenuParts.Submenu`. Sizes, release builds: counter-native 8,735,202 →
8,752,594 bytes, its sections 20 KB more (live regions, about 4.5 KB:
the roles that make them are values, so every tree sent to assistive
technology is looked through, as the old ui did; the attached
placement's signal and origin; `SafeArea`'s signal and
`extendUnderBottom`; the toolbar's hook in arrange), the file growing
by a 16 KB page; a `[]*VideoPlayer` field of the engine had linked the
players' methods, as the engine's type goes in interfaces, and is an
`any` now. examples/hello 9,902,786, unchanged.

Rows a list drags
out and drags scrolling the containers they near came with the
collections' rest (below). internal/e2e's tests and its
harness are back (docs/rfc/removed-tests.md lists what they skip).

## Text and input

Ported (ui/textselect.go, richtext_links.go, spanpaint.go, textbuffer.go,
textedit_client.go, caret.go, menu_edit.go): `Element.Selectable` on a
container selects across its texts as one (by pointer, double and triple
press, Shift with the arrows, Home, End and their Cmd and Ctrl kinds,
Cmd+A and Cmd+C, the Edit menu and a context menu), skipping controls,
nested scopes and `Unselectable` texts, and drops what a text changed
other than by growing; `SelectedTexts`, `Selecting` and `CopyData`. A
`RichText`'s links take Tab and Shift+Tab one by one, open with Enter or
Space, ring their words, and are links to assistive technology (press
and focus). The rest of the old `Span`: `WavyUnderline`,
`DottedUnderline`, `DecorationColor`, `DecorationThickness`,
`UnderlineOffset`, `PaddingX`, `PaddingY`, `PaddingStart`,
`BaselineShift`, `Shadow` (`NewTextShadow`), `Stroke`
(`NewTextStroke`), `ObjectWidth`, `ObjectHeight`, `ObjectDescent` with
`Element.DrawObjects` and `TextObjects` (since a run's `Style`, and
elements in its place: "Rich text composed of its elements"). `TextBuffer` (persistent
chunks, snapshots, UTF-16 conversions) with `TextInputBuffer` and
`TextAreaBuffer`; a text area given a height lays out the paragraphs in
view and the caret's; the input method client (`TextInputClient`, its
UTF-16 ranges, bounds and selection setter); the Edit menu's commands
and the text inputs' context menu (`Menu.EditItems`); the caret
blinking on the window's clock while the window has the keyboard;
`OnTextKey`, `TextSelection` and `SetTextSelection`.

Engine additions: the window's key state (`SurfaceFocus` and
`SurfaceBlur` keep `inactive`, which `watchActive` has widgets hear,
and `Tester.SetFocused` sends), commands that widgets register
(`takeCommands`, the Edit menu asking the focused one), `afterFrame`
checks, `ringOwner` for widgets painting their own focus ring, and
access node IDs for a text's links (`linkNodeID`). Shadows, strokes and
links are reached through functions their constructors set
(`linkTextShadows`, `linkTextStrokes`, `spanLinkAction`).

API changes from the old ui: `SelectedText` names its `Element`, not an
ID; `SelectedTexts` and `Selecting` are reactive; a `Span`'s background
hugs its words with `Style.Radius` and the padding; a text input is
focused with `Focus` or `AutoFocus`, both methods of `Element`; `OnTextKey`, `TextSelection` and
`SetTextSelection` are methods of the text elements;
`TextInputBuffer` and `TextAreaBuffer` take a `*TextBuffer`.

Ported since: the old text styles as `Style` fields (`FixedLineHeight`,
the decorations, `TextBackground`, `TextStroke`, `TextShadow`,
`FontFeatures`, `TabSize`, `Balance`, `Pretty`, `Ellipsis`,
`SelectionColor`, `CaretColor`), `Element.Truncated`, `FontFamilies`,
scrolling while a drag selects near a container's edges, and
`ShapeRichText`/`ShapeRichTextWith`/`TextShape` returning the
`*text.Layout` `ShapeText` does (offsets in runes, its caret types named
`TextCaretPosition`, `TextAffinity` and `RuneRange`; no `TextLayout`
wrapper counting UTF-16), and the selection shown under a drawn menu
opened from it. Elements inline in a text came later ("Elements in a
text").

## Motion, gestures, navigation and right to left

Ported. **Motion**: `Pose` gains `ScaleX`, `ScaleY`, `SkewX`, `SkewY`,
`RotateX`, `RotateY`, `Z` and `Perspective` (4×4 matrices in the
renderers and the pointer's unposing), and `Style` gains
`BackfaceHidden`, `Collapse` (a track of the room taken along the
parent's direction, its content clipped) and `Blur` (an effect painted
through `motionEngine.blur`, so only apps with a `Transition` link
it); `Transition` gains `ExitDuration`, `ExitEase`, `ExitDelay`,
`AfterExits` (the node held unseen while siblings leave), `Match`,
`Fly` and `ScaleContent` (the engine keeps the boxes and looks of the
last frame's matched nodes, keyed); `Animation.Oklab`;
`Context.DisableAnimations` (`engine.instant`, also `Context.Instant`);
`Element.ChildExit`; a `For` row whose key comes back while it leaves
revives where it shows (`motionEngine.revive`). Poses move `Bounds`
(`LayoutBounds` is the layout's box), overlays' anchors, context menus
and the focus's reveal; web views in a posed or scaled panel are laid
out at their size and placed scaled (`WebViewPlacement` keeps the
layout size). **Gestures**: `Element.Draggable(offset, DraggableOptions)`
moves an element by a drag offset added to its matrix (a `propDrag`
spring track, one binding per move, nothing laid out), with `Nearest`,
`Project` and `Rubberband`; `OnDragEnd` replaces `DragEnded`, and
`Dragging` the old `Dragging()`. `Element.InView` returns a
`Reader[bool]`, told after frames that moved boxes;
`Element.ScrollTo(x, y, anim)` scrolls on a `propScroll` track, and
`Element.ScrollIntoView(ScrollIntoViewOptions)` aligns and animates.
**Lists**: `ListElement.Reorder(move)` on the window's drag and drop
(a `dragShower` value draws the line and the badge and scrolls near the
list's edges), `ListElement.MoveAnimation` (rows glide from their last
view position when the items' generation changes,
`motionEngine.slide`), and `MoveItems`. **Navigation**:
`Router.Transition` is a `PageTransition` (`PageAuto`, `PageFade`,
`PageNone`, `PageMatch`) with `Router.Animation`: pages sit in frames
of a stage the router poses and clips while they move; the page going
away is inert (`engine.inertRoots`: no hits, focus or Tab); a page's title is
announced as it shows (`engine.said` into the access tree's
`Announcements`); the first router in a browser follows the tab's
history in the URL's fragment (router_js.go); the history buttons'
context menu of pages; a sidebar item is chosen as assistive technology
focuses it (`accessFocuser`); collapsibles and accordions open and close
with `Collapse`; a stepper repeats while held. **Right to left**:
`Direction` (`LeftToRight`, `RightToLeft`), `Element.Direction`,
`Context.Direction` and `Tester.SetDirection`; the window takes the
app's direction (or `MYGO_DIRECTION`) from package mygo; flex children
mirror, `Start` is the right for alignment and text (shaped with
`text.Params.RTL`), sideways scrolling starts at the right, the
vertical scroll bar goes left, `lineKey` swaps Left and Right for the
widgets moving along the line, chevrons, sliders, progress bars and
switches mirror, pages slide from the left, menus and popovers open at
the start, and the inspector and the gallery have an RTL toggle.
`dirs` counts the elements given a direction, so that apps without one
pay a comparison per text and layout. Apps without a `Transition`,
`Draggable` or `MoveAnimation` link none of the motion code; routers
link it.

Size: the port grew counter-native's release build by 34 KB (8,752,290
→ 8,786,450), though it uses none of it. Since then (measured on the
rewrite at e9e65206a: 8,838,546 → 8,821,282 bytes, `__text` −13,168,
`__gopclntab` −3,496, `__go_type` −2,960; gallery −33 KB, hello
unchanged): `motionState`, `matchRec` and `matchState` are not
comparable, so no equality function compares their styles field by
field; `motionState` holds its Match as `any` and its Draggable's
offset alone, so `dragState`, `matchState` and `Transition` are not in
every app's types; what moves an element beyond its Pose (a Draggable,
Position and Size tracks) is reached through `motionEngine.matrix`; 3D
poses are a 3×3 product in place of 4×4 ones (bit for bit the same
maps); backface and collapse clips share `visiblePart`; the style table
finds styles by a hash of their commoner fields (`Style.hash`) rather
than Go's hash of all of them; states merge through `Style.merge`, by
pointer, and `With` is not inlined; `Cursor` and `TextAlign` moved to
fill padding (520 bytes a style, from 536). What remains is what every
app reaches: the Pose's new fields and the 3D and skew math, static
`Collapse` and `BackfaceHidden`, right to left (any app's language may
read so), and the larger `Style`.

## Plugins and tools: glass, render, automation, devstate

Ported: `plugins/glass` (`Glass`, `Blur`, `ScrollEdge`; their shaders,
CPU twins and the Metal parity tests as they were) with
`examples/liquid-glass`; `plugins/render` (compositions, `Frames`,
`Images`, `Still`, `Video` with the system's encoders and ffmpeg, sound,
motion blur, workers, held frames) with `examples/render`;
plugins/automation and `mygo-automation` on the engine's tree, with
`Element.Key` and assistive technology's actions; keeping what windows
show across `mygo dev` restarts (devstate.go); `examples/permissionflow`.

Engine additions for them: `Element.Material` and `MaterialFunc` (a
`Material` painted in place of the background, under the border; one
with `AttachMaterial(Element)` keeps state for each element), and on
`Painter`: `Effect` (a `scene.Effect` over a rounded rectangle, reading
the backdrop: what painted under it in the frame), `EffectColor`,
`FillRadii`, `FillGradient` with `LinearGradient` (From, To, Angle,
Start, End), `Hovered` and `Pressed` (of the element painted, which then
paints again as they change), `Now` and `RepaintNext` (a drawing
animating by the frame's clock), `Preferences` and
`NativeGlassSupported`; `Preferences` (reduce motion, reduce
transparency, high contrast) from the surface, with
`Context.Preferences`, `Tester.SetPreferences` and `Tester.SetDark`.
Effects are copied with the subtrees that painted them. `ui.Recorder`
(`NewRecorder`, `Frame(at, fn)`, `Do`, `Now`, `Size`, `Animating`,
`Stats`, `Close`): the view runs once, each frame lays out and paints
what changed at its time, which transitions, `After` and `Painter.Now`
follow; Recorders on several goroutines take turns under one lock, as
the signals' graph is the process's, and tests that run in parallel
take turns for their whole run (`ui.TakeTurn(t)`), Testers of two tests
making frames at once panicking with what to do. `Element.Key`; assistive
technology's actions focus, scroll into view, step, expand and collapse,
and select, set and type text (`accessEditor`, which apps without a text
input do not link). A fix: groups (Show, For, Dynamic) kept stale layout
marks that stopped the next change's from reaching the root.
counter-native grows by 288 bytes (8,682,994 to 8,683,282), examples/hello not at all.

Changed from the old API: a material's interactivity reads the
painter's states, so an interactive glass grows while it or what is in
it is pressed, which takes an element that takes presses (`OnClick`); a
`Native` glass asks for `Element.NativeGlass`, which paints the element
with `Draw`. A composition's `View` runs once per worker and follows the
frame as a signal: `Frame.Index()` and the rest are methods, `Shift`
returns the sequence's frame and `Shows` whether it plays, `FrameAt`
makes one by hand, `Audio` plays from where it is called while what made
it lasts (`AudioOptions.VolumeFunc` for fades). `Context.Key` went:
`Element.Key`, or a row's key, names an element for automation. Devstate
knows elements by their place in the tree (indexes, and routers' pages
by location), not by the old call-site ids, and brings back scrolls and
routers; in place of `Local`s, which the new API has not, the signals
views make (see "Images, charts and the rest").

Left of them (`glass.Group`, element layers, masks, gradients and
wide-gamut colors of effects came with "Drawing, element effects and
masks" above; `render.NewPlayer`, the example's `-preview`, Recorders
while windows show, devstate's signals in place of `Local`s and nested
`Route.View`s came with "Images, charts and the rest" below): an
end-to-end test of automation through a window.

## mygo vet and mygo migrate-ui

Ported: `mygo vet`'s checks of native UI for the 1.0 model
(`internal/uivet`, on go/types, with `-json` as before): signal reads
in a body outside any binding, elements made outside a view, `Draw`
reading signals, `ui.Current()` in a goroutine or `init`, writes while a
binding runs or from a goroutine, signals made in a binding, unstable
`For` keys and style attributes nested where they panic (zeros in
`ui.Style` literals before the attributes). A function's role (build,
binding, handler, draw, goroutine…) comes from where it is passed or
called; an unknown role reports nothing. It runs clean on every example,
the docs' demos and the benchmarks' app, after fixing what it found
there (code-editor's table cells, `Width(0)` lost in the port; the
updater's window setting signals from a goroutine and writing one in
its `Dynamic`; zeros that set nothing in the gallery and the
benchmarks' app). `mygo migrate-ui` (`internal/uimigrate`, syntax only)
rewrites old code's mechanical part and leaves `// TODO(mygo 1.0)`
comments for the rest; old counter-native migrates to code that builds.

What is left: vet does not check tests (`_test.go`);
`internal/uimigrate/uiapi.go` needs `go test ./internal/uimigrate
-update` as ui's API changes.

## The inspector

Ported (DevTools for native UI, docs/ui/inspector.md): the panel docked
at the window's right, which the view and its layers lay out beside; its
keys and the Toggle Developer Tools item; picking, with the element under
the pointer outlined (content, padding, border, its size); the tree of
elements as markup, following each frame of the view, in a virtual
`List`; the Styles tab showing the element's style attributes, its state
styles and which apply, the text styles it inherits and from where, its
box and properties; forcing states; editing fields live (typed as Go,
stepped with Up and Down, turned off, added), kept over what the view's
bindings set; Copy as Go (style attributes, and the properties to remove);
layout overlays (padding, children's boxes, the room between them);
Performance as the retained engine's counts per frame of the view
(bindings run, nodes made, measured, arranged, shaped, painted, reused,
moved), the inspector's own work left out; Issues: signals read outside
any binding (`reactive.UntrackedRead`, which windows with developer tools
now report and log once) and keys given twice. Its tests are ported to
`Tester` (inspector_test.go), with one that a closed inspector costs a
change nothing.

How it is built: the panel and the overlay are layers of the window's own
engine; the engine reaches the inspector through an interface,
`engine.insp`, at a few points (events before and after the engine,
frames as they start, once laid out and once presented, styles as they
are set and resolved), behind the constant `inspectorBuilt`, false under
`mygo_noinspector`. The values of `Style`'s fields are written and read
in one file, `inspector_values.go`: the move of the values to package
`style` changes `valuePkg` there (the parser takes `ui.`, `style.` and
`s.` already).

Engine additions for it: `engine.insp` (`devTools`) and `engine.dock`,
`layerWindow` (a layer laid out in the whole window), `layerUncounted`
(a layer whose layout and paint `Stats` leave out), `layerWidth`,
`layerFlags` grown to 16 bits; untracked reads in package ui's own tests
are told at the test (`untrackedAt`). counter-native with
`mygo_noinspector` links none of it (8,684,210 to 8,684,306 bytes: 16
bytes of code, the rest alignment); without the tag the inspector adds
580 KB (8,736,738 to 9,316,514), the panel's widgets (`List`, `Tabs`,
`TextInput`) included, which counter-native does not use otherwise.

Changed from the old inspector: the Styles tab shows and edits Go, the
style's properties, not CSS declarations; the Computed and Properties
tabs are one section below the style; Performance counts work instead of
timing it; the panel follows the view a frame later.

The element's source, finding, Left and Right in the tree, the copies,
editing a `Shadow`, `Pose` or `Transition`, grids' tracks and the panel
along a phone's bottom came later (see "Layout, collections and the
inspector's rest" below); its RTL toggle came with right to left.

The subpackages, first wave: `ui/markdown` and its parser (blocks keyed
by where they start, so a streamed token changes the last block alone,
checked by a count budget; reveal and fade; tables, code blocks
highlighted by `ui/syntax` with copy, tasks, alerts, footnotes, images,
mentions and references, the hooks), `ui/syntax` (the code editor's
languages and tokenizers, without ui, for markdown and the editor), `ui/chart` (scales, ticks, curves, stacking, pies,
downsampling, the min-max index, `Plot` with axes in rows and columns,
marks, `Select`), `ui/command` (the palette in a dialog over a virtual
list), `ui/netimage`, `ui/golden`; `examples/markdown-chat`,
`examples/chart-streaming`. The drawing they needed: paths and
polylines (above).

Nothing is left of them (copying, `ShareSelection`, inline objects, link menus,
anchors, front matter and Reduce Motion for the fade came later: see
"The last of markdown and the rich text editor"; links' tips with
`Preview`, code's tab size and images' aspect ratio, "Input methods of
the rich text editor"; a chart's scales moving between values, its axes
as a grid and announcing the point chosen, the palette's active
descendant, the combobox's states for assistive technology and
netimage's EXIF orientation, "Images, charts and the rest"; the CPU
layers the atlas spills paths into, as before 1.0, came back with the
pre-1.0 tests, path_spill.go: what draws into one paints anew in every
frame, as the layer is reused).

Left of the collections: dragging rows out, reordering a `Table` or a
`GridView` by dragging, a Table's cells chosen as a block (`CellSelect`),
its columns moved by dragging, frozen and virtual columns, and
horizontal scrolling (see "Layout, collections and the inspector's
rest" for what came since). Rows that scroll by
whole device pixels replay what they painted, translated; a posed
subtree, or one moved by a fraction of a pixel, paints anew.

## Layout, collections and the inspector's rest

Ported, with their tests on `Tester` (count budgets), their docs pages
and the gallery's cards:

- **Grids and wrapping** (docs/ui/grid.md, docs/ui/layout.md): a grid is `Style`'s
  `Columns` and `Rows`, tracks made with `style.Tracks` and
  `style.Repeat` (`Fixed`, `Fr`, `FitContent`, with `Min` and `MinContent`), its
  children placed by `ColumnStart`, `RowStart`, `ColumnSpan` and
  `RowSpan`, aligned by `JustifyItems`, `JustifySelf`, `Align` and
  `AlignSelf`, its tracks by `Justify` and `AlignContent`. `Wrap` breaks
  a flex container's children onto lines, `GapX` and `GapY` set the room
  each way over `Gap`, `AlignContent` places the lines. A token field's
  chips wrap. The gallery's grid cards and the docs' demo are back.
- **Following the end** (docs/ui/list.md): `ListElement.FollowEnd`,
  `FollowAnimation` (the view glides to the end with an `Animation` as
  rows come or grow below its top, not above), `AtEnd`, `ScrollToEnd`;
  sticky section headers (`Header`), which the keys pass over. The
  gallery's chat uses them, its "Jump to latest" disabled at the end.
- **Choosing**: `DragSelect` on `List`, `Table` and `Tree` (a drag over
  the rows chooses from the row pressed, Cmd adding; near the edges it
  scrolls; `DragSelecting` tells a drag is on); a right-click that opens
  a row's context menu chooses the row alone unless it is chosen
  (`MenuKeepsSelection` keeps the rows chosen), in lists, tables, trees
  and grid views.
- **Tables**: `HeaderMenu`, `CellMenu`, `SortBy` (several columns,
  added by Cmd- or Shift-clicking a header, numbered in the header);
  `Element.Sort` with `SortDirection` tells assistive technology a
  header's order.
- **Editable text in rows** (docs/ui/editable-text.md): in a `List`'s,
  `Table`'s or `Tree`'s rows `EditableText` takes no focus; F2, and
  Return on macOS, edit the row chosen, a click on the text of a row
  already chosen edits it after half a second unless a double click
  comes. Outside rows a click on it goes on to a card around it. The
  gallery's and the docs' tables rename their files in place again.
- **Assistive technology**: `ListElement.Role` shows a list as a grid,
  a table or a tree grid, its rows `RoleRow` (TestAccessGrid on Linux
  reads them again).
- **The inspector** (docs/ui/inspector.md): where each element was made
  (`runtime.Callers` as it is made, in windows with developer tools only,
  about half a microsecond an element, read only for the element chosen),
  shown in the Styles tab and opened in `MYGO_EDITOR`, `VISUAL` or
  `EDITOR` at its line, or the system's application; Cmd+F finds elements
  by tag, text, label or key; Left and Right close and open the element
  chosen or move out and in; Cmd+C and the rows' menu copy an element as
  markup and its styles as Go; Performance and Issues copy as text;
  `Shadow`, `Pose` and `Transition` edit as Go literals (durations as
  `200 * time.Millisecond`); a grid's tracks in the layout overlay; the
  panel along the bottom of a phone held upright, which leaves the view
  the top 45%.

Tests back: TestAccessGrid, TestAutomation and TestAutomationOutOfSight
(internal/e2e, pressing the counter by its `Element.Key` again),
TestContentInspector (package mygo, on the fake backend) and
TestContentWindowInspector (internal/e2e).

Engine additions:

- `gridState`, reached through a function `style.Tracks`' constructors
  set, and `internal/gridlayout`, the algorithm: apps without grids link
  neither. What children ask of tracks fitting their content is kept
  while they do not change. Wrapping lines in `arrangeFlex`.
- The virtual container: following the end (a glide marks the
  container's window dirty after its layout cleared it, and asks the next
  frame through `engine.again`), the stuck header linked last, the row
  pressed kept made like the row focused (`holdsFocus`), and its widget
  holding the rows' editors (`rowEditHost`).
- `nodeExt.menuPress`, run from the deepest element up before a context
  menu opens from the pointer; `choice.menuPress` and `keepOnMenu`.
- `devTools.made` (sources) and `devTools.gridTracks` (the overlay);
  `engine.dockH` and `layerHeight` beside `engine.dock` and
  `layerWidth`, for the panel along a phone's bottom.
- `Tester.FailOpenURL`, to test what fails to open.

API changes from before 1.0: the old `ListState` fields (`FollowEnd`,
`FollowAnimation`, `AtEnd`, `DragSelect`, `Header`, …) are methods of
the collections, and their values signals; `TableState.SortBy` is
`Table.SortBy(*Signal[[]SortOrder])`, `HeaderMenu` and `CellMenu` take a
function filling a `*Menu`; `Grid`, `ColumnTracks` and `Fr` are fields
of `Style` and values of package `style`; `EditableText` takes a
`*Signal[string]` and tells no `Changed`.

Left, and why: dragging rows out (`DragRows`) and reordering a `Table`
or a `GridView` (a `List` reorders, with the motion port's
`MoveAnimation`); a Table's horizontal scrolling, frozen and virtual
columns, cells chosen as a block (`CellSelect`, `ColumnRange`) and
columns moved by dragging are a second virtual axis of the table,
larger than this port, and came after it (below). Merged with the
motion port: a list that reorders takes a drag from its rows, so
`DragSelect` chooses rows by dragging only in lists that do not
reorder; wrapped lines collapse and mirror right to left as one line
does.

Sizes, release builds with `mygo_noinspector`: counter-native 8,718,162
→ 8,719,826 bytes (+1,664: wrapping lines in `arrangeFlex` and the new
fields of `Style` resolved for every element, +1,648; the
`menuPress` walk before context menus, +16); examples/hello 9,902,786,
unchanged. Development builds of counter-native, with the inspector:
9,537,250 → 9,874,882 (+330 KB: the find bar, the source opener, the
values of `Shadow`, `Pose` and `Transition` and the motion they link,
grids' overlay with `internal/gridlayout` and paths, and the `List`
features its tree links).

## Focus and input, the rest

Ported: `AutoFocus` and `FocusOptions{PreventScroll}`, `TabStop(false)`,
`FocusGroup` (Tab enters at the member focused last, or checked; the
arrows of its `Orientation`, Home and End move inside it), `FocusBind`,
`FocusTakesText`, `PassThrough`, `HitTest`, `ObserveInput`,
`Context.KeyDown`/`KeysDown`, `ShortcutRepeated`, `OpenURLThen`,
`WriteClipboardThen`, `OverlayShortcut`, `Element.Modal`, the device and
pressure of `PointerEvent`, and the Tester's `NewTesterWith`,
`UsePointer`, `FailClipboard` and `WebViewAt` (ui/focus.go,
ui/inputmore.go, ui/tester_more.go). Each reaches the engine through a
hook set on first use (`engine.watchers`, `focusMoved`, `beforeLayout`,
`groupKeys`, `overlayKeys`, `nodeExt.in`), so apps without them link
none of it.

Changed shape: the polls became handlers, as the rest of 1.0's input:
`FocusLeft` is `OnFocusLeave(fn)`, `PressedOutside` and `PressedInside`
are `OnPressOutside(fn)` and `OnPressInside(fn)`, `OverlayShortcut(mods,
key)` takes its `fn` (migrate-ui rewrites all four). `PressedPointer` is
`PointerEvent.Pointer` and `Pressure` of `OnPointer`. `FocusBind` takes a
`*Signal[T]` rather than a pointer to a field read by reflection, and the
signal follows the focus, so `FocusedValue` is not needed. `KeysDown` is
reactive, and the window knows the keys pressed from its first call on.

## The collections' rest

Ported (ui/list_side.go, list_dragout.go, gridview_reorder.go,
table.go, table_layout.go, cellselect.go), with their tests on `Tester`
and the docs' pages:

- **Lists** (docs/ui/list.md): `RowWidth` and `ScrollWith` (rows wider
  than the list scroll sideways, by the virtual container's own offset,
  a header going with them; `ScrollX`), `EndReached` and `NearEnd`
  (only the user's scrolling calls it, once per approach), and
  `SelectionColor` and `SelectionTextColor`.
- **Dragging** (docs/ui/drag-and-drop.md): `DragRows` and `DragLabel`
  on lists and tables, the rows' value taken by `OnDrop` and
  `OnDragOver`, their number and label beside the pointer; a value
  dragged in the window scrolls the scroll container or virtual
  container it nears an edge of, a step a frame, sideways too.
- **Grid views** (docs/ui/grid-view.md): `Reorder`, the items chosen
  dragged together, a line beside the cell they go before; grids'
  columns and grid views' items mirror right to left, Left and Right
  following.
- **Tables** (docs/ui/table.md): columns moved by dragging their
  headers and resized between `MinWidth` and `MaxWidth`, a double click
  fitting them; `Fixed`, `Frozen` (the columns pinned in the strip, the
  others in a clipped box beside them); `Columns` keeping a
  `TableLayout` signal, changed once per gesture; scrolling sideways
  with the header; `VirtualColumns` (cells of the columns in view and
  half the table's width about them, each with its own reactive owner
  disposed as it goes, `ColIndex` and `ColCount` read for all);
  `HeaderCell`, `RoundRows`, `Header` sections; `CellSelect` with
  `ColumnRange`, `CellsStyle`, `RowHeader`, `CellSelected`,
  `SelectedColumns` and `SelectColumns`; `DragSelect`, `Reorder` and
  `DragRows` passed to the rows. Sortable headers take the focus by Tab
  and sort with Enter or Space. The look is the old ui's: rows 32 high,
  a header without a background with separators between its columns,
  sort arrows and trees' disclosures drawn as chevrons, which turn as a
  tree's rows open, and the tree's choice in the accent.

Engine additions: the virtual container's `sideScroll` (the rows'
offset sideways, the elements going with them, and a horizontal bar in
`virtualBar`), its `endReach`, and `laidRow` and `dropped` hooks for
tables; `engine.revealRect` scrolling a virtual container sideways;
the dragger's `autoScroll` and `edgeScroll`; `ListElement.ownLook`,
for tables styling their own chosen cells.

API changes from before 1.0: `ListState.Columns` is
`Table.Columns(*Signal[TableLayout])`, which no `Changed` reports;
`CellSelect` takes the `*Signal[ColumnRange]` the old `Cells` was, and
needs `SelectMany`; `CellSelected` takes the row's key; `HeaderCell`,
`VirtualColumns`, `RoundRows`, `EndReached`, `NearEnd`, `DragRows` and
`DragLabel` are methods.

Left: drags choosing cells scroll the table down and up, not sideways;
a header dragged is drawn in its order among the others, not above
them (both ported since, below); `Emphasized` and `KeepAccent` (a cell's binding reads
`CellSelected`, and the block shows in gray without the focus); drags
from other apps do not scroll containers (ported since, below).

Sizes, release builds with `mygo_noinspector`: counter-native 8,821,410
→ 8,821,538 bytes (+128; its text +608: `virtualBar`'s horizontal bar
and `revealRect`'s sideways reveal, which every scroll container
reaches); examples/hello 9,902,786, unchanged.

## Layout, styling and scrolling, the rest

Ported, with their tests on `Tester` and pixel checks, and the docs'
pages (docs/ui/layout.md, styling.md, motion.md, scroll.md,
right-to-left.md, with their docs-zh twins):

- **Layout** (ui/layout.go, zorder.go): `Margin`, its sides
  and `s.AutoMargin` (auto margins take the room left, as CSS's);
  `Reverse` and `WrapReverse`; `s.Baseline` in `Align` and `AlignSelf`
  (the first line of text, nested); `AspectRatio`; `Position:
  s.Sticky` with `Top`, `Bottom`, `Left` and `Right` (inside the nearest
  scroll container, sideways too, and in a virtual list); `Attach`
  (an absolute element placed by an anchor of its parent's box and one
  of its own, with `Start` and `End` anchors); `ZIndex` among siblings,
  groups flattened; `Invisible`; logical edges, mirrored right to
  left: `Padding`, `Margin` and `Borders` made with `Edges.Logical`, and
  `Style.Start` and `End` for absolute positions. `Element.Dividers` and `Element.Debug` draw lines between the
  children and the layout's boxes, through `ruleDrawer`, which the first
  element given either sets.
- **Styling**: `Borders`, the border's width on each side (`s.Pad`'s
  shape), and `BorderStyle: s.Dashed`, clipping and inset shadows inside
  each side;
  transitions of `Corners`, `Shadows` and `ClipInset`; the theme's
  `Spacing` with `Theme.Space` and `Theme.Rem`, and `Palette.Inverse`
  and `InverseText` (tooltips use them).
- **Scrolling** (ui/scrollbar.go, scrollstate.go, snap.go): scroll bars
  as before 1.0, shown while the pointer is over the container or drags
  a thumb, a press on the track paging, styled by `ScrollbarStyle` (in
  the theme, `Element.ScrollbarStyle`) with `ScrollbarInsets`,
  `Scrollbars(false)`, `ScrollbarAxes` and `KeepScrollbars`; bars take no
  clicks from what is under them (the engine keeps the container under
  the pointer apart from the element hit, `engine.under`);
  `ui.Scrollbar` and `Painter.Scrollbar` for views that scroll
  themselves, which plugins/terminal's bar uses. `ScrollState` with
  `Element.TrackScroll` (signals of the place, `ScrollTo` with an
  `Animation`, a place kept across a page shown again, right to left
  from the right); `ListElement.ScrollTo` and `GridElement.ScrollTo`
  glide with an `Animation`, the wheel taking over. `Element.ScrollSnap`
  with `SnapAlign`, `SnapAlignX` and `SnapAlignY` (mandatory and
  proximity, a touchpad's and a finger's fling, a wheel's notch going on
  to the next place, the track's pages, lists, both axes, an element
  longer than the view resting anywhere in it), as pre-1.0's tests check.
- **Right to left**: `RangeSlider` and `Split` mirror their pointer and
  keys (a split view's first pane on the right).

Engine additions: `kid.margins` and baseline in `arrangeFlex`;
`stickyShift` in painting and hit testing; `zKids` ordering the children
painted and hit; `engine.tracks` (a `scrollSyncer`), `engine.snap` (a
`snapEngine`) and `engine.rules` (a `ruleDrawer`), nil until
`TrackScroll`, `ScrollSnap`, `Dividers` or `Debug`; `engine.scrollStep`
and `scrollOffset`, through which a `ScrollTo` moves a virtual list
(`virtual.scrollFor`, which does not count as the user's scrolling for
`EndReached`); `toucher.holds`, for snapping to wait for a finger.

API changes from before 1.0: the element methods of layout and borders
are `Style` fields (`Margin`, `Reverse`, `ZIndex`, `Position:
s.Sticky`, `Attach`, `Invisible`, `Borders`, `BorderStyle`,
`AspectRatio`, `SnapAlign`), as `mygo migrate-ui` rewrites; `ScrollSnap`,
`TrackScroll`, `Dividers` (a `style.Rule`), `Debug` and the scroll bars'
methods stay element methods; `ScrollState` is made by
`NewScrollState` and read through signals.

Left, and why: the arrow keys, Page Up, Page Down, Home and End do not
scroll a container in 1.0 (only the collections' keys move), so
snapping cannot follow them; snapping does not line up an element
scrolled into view (`Reveal`, the focus), which before 1.0 did through
the keys' reveal; margins and baselines of a grid's children
(`internal/gridlayout` places cells without them): the three ported
since (below); masks of images
other than gradients, which pre-1.0 did not have either (`Mask.Image`
was a gradient). `Theme.Spacing` scales the built-in widgets' base
styles (composeStyle), as before 1.0: the window's theme's, or a
`Themed`'s inside it, with a table's rows (8 units, as its header) and
hairlines kept at 1 DIP.

Sizes, release builds with `mygo_noinspector`: counter-native 8,891,026
→ 8,958,658 bytes (+67,632, in steps of the 16 KB pages of Mach-O's
segments: `__text` +22,480, `__gopclntab` +18,952, `__go_type` +8,064,
`__data` +1,472). Every app of native UI lays out and paints with the
new fields of `Style` (margins, baselines, sticky elements, z-order,
borders of each side, logical edges: about 13 KB of code), and its
scroll containers show the new bars (about 6 KB, in place of
`virtualBar`); `Style` itself grew, its equality function and every
style variable with it. `ScrollState`, snapping, dividers and Debug's
outlines are linked only by apps that use them. examples/hello
9,902,786, unchanged.

## Scrolling keys, grids' children and the tables' rest

Ported, with pre-1.0's tests on `Tester` (TestKeyboardScrolling,
TestLinkTakesEnterAlone, TestSnapRevealLinesUp, TestBaselineGrid as
TestGridBaseline, TestAccessGrid, TestMenuButtonHasPopup) and new ones,
and the docs' pages (scroll.md, grid.md, layout.md, table.md,
drag-and-drop.md, accessibility.md, with their docs-zh twins):

- **Scrolling keys** (ui/scrollkeys.go): what nothing took of the arrow
  keys (a line, 40 DIPs), Page Up, Page Down, Space and Shift+Space (a
  page less a line), Home and End, Cmd+Home and Cmd+End (Cmd+Up and
  Cmd+Down on macOS) scrolls the innermost container around the focus
  that can go that way, or, when none holds the focus, the one under the
  pointer, as before 1.0: an element whose `Overflow` scrolls, at once,
  or a virtual list by its wheel. The focus taking text keeps them, and a
  focused link takes Enter alone, Space scrolling, as in a web page. A
  container that snaps goes on to its next place, as a wheel's notch.
- **Snapping what comes into view**: `ScrollIntoView` and the focus's
  reveal line the element up at its place in a container that snaps, or
  the place of the element around it that marks one (`snapEngine.reveal`),
  where pre-1.0 lined it up only without an animation; given one, it
  glides there. The focus's reveal (`revealRect`) scrolls plain
  containers sideways too, as pre-1.0's did, which 1.0's did only down.
- **Grids' children** (ui/grid.go, internal/gridlayout): `Margin` keeps a
  child clear of its cell's edges and counts in the tracks fitting their
  content (the host gives the algorithm margin boxes); automatic margins
  take the room left in the cell, as the item's alignment; `s.Baseline`
  lines up the first baselines of a row's children that span one row,
  the row as high as that takes (`Host.GridBaseline`).
- **Tables**: a drag choosing cells near a side of the columns that
  scroll, or past it, scrolls them sideways a step a frame, choosing the
  columns coming (`ListElement.across`); a header being moved is drawn
  above the headers it goes over (its pressed style has `ZIndex: 1`).
- **Drags from other apps**: files and data dragged in near an edge of a
  scroll container, or past it, scroll it as a value dragged in the
  window does (`drops.edge`, the dragger's `edgeScroll` and `edgeStep`),
  the target under them following; leaving or dropping stops it.
- **Assistive technology**: a table, grid or tree grid whose rows or
  cells say they are chosen (`AccessSelected`) is selectable, and the
  tree gives the word for a chosen cell (`AccessTree.Selected`), as
  pre-1.0's grid held its cells' selection; menu buttons tell
  `PopupMenu` unless `HasPopup` says otherwise (#1434). Found on the
  way: the backends read the choice among rows, items, tabs and cells as
  `AccessChecked` (on Selectable nodes), and 1.0 says it with
  `AccessSelected`, which none of them read, so that lists', tables',
  options' and tabs' choices had not reached screen readers; the window
  now gives them `AccessChecked` (`platformChoice`, in
  `windowHost.updateAccessibility`), while `Tester` reads the tree as
  the engine makes it.

Engine additions: `engine.scrollKey` at the end of `key`, after the
shortcuts; `snapEngine.reveal`; `gridState`'s margins and
`GridBaseline`; `ListElement.across` (`dragAcross`); `drops.inAt`,
`filesIn` and `scrolling`; `engine.gridChoice` and `platformChoice`.

API changes: none; `ScrollSnap`'s and `ScrollIntoView`'s docs say how a
container that snaps lines up what comes into view.

Left, and why: rows or cells chosen with
`Checked` rather than `AccessSelected` (1.0's `Checked` does not tell
false from unset, so a row cannot say it is not chosen with it); a
virtual list that snaps does not line up a row revealed (the list's own
`reveal` moves it); internal/e2e's tests of these states were not run
here (no GUI tests on this Mac): the Linux backend's own reads of
`AccessChecked` are unchanged.

Sizes, release builds with `mygo_noinspector`: counter-native 8,958,658
→ 8,958,946 bytes (+288; `__text` +5,184, `__gopclntab` +4,616,
`__go_type` +1,480): the scrolling keys in `key` and the sideways and
snapping reveal reach every app of native UI, as does the accessibility
tree's pass for grids' choice and menu buttons; the grid's margins and
baselines are in `internal/gridlayout`, which counter-native does not
link. examples/hello 9,902,786, unchanged.

## Elements in a text

Replaced since by a `RichText` made of the elements inside it ("Rich
text composed of its elements"), which keeps the layout below.

Ported, as `Element.Inline(fn)` (ui/inline.go): the elements made in a
`Text` or a `RichText` stand in its lines as CSS's inline-blocks, each
at an object replacement character of the text (U+FFFC) in the order
made, groups giving theirs in their place, the rest after the text's
end. The text measures each within its width, lays out the child's box
as an inline object (`text.Span.ObjectWidth`, the runs the text already
had split around it), standing on the baseline by the child's first
baseline (`baselineOf`), and places the child where its object went;
a child its lines cut (`MaxLines`) is hidden as a toolbar's overflow is
(`nodeExt.over`), and shown again once it fits. They paint, take the
pointer, the focus (in tree order, after the text's links) and
tooltips as any element; assistive technology reads the text with each
child's name in its place (`readText`), and the controls among them as
nodes inside the text's, plain texts inside it reading only in it.
Selecting a text holding elements clamps to its own runes
(`ownRune`), and copying gives what each child shows in its place
(`inliner.plain`). `RichText`'s own objects stay the app's
(`DrawObjects`, `TextObjects`). Tests: ui/inline_test.go (layout and
baselines, pixels of a badge, clicks, Tab, Space, the access tree,
cutting and showing again, selection and copying alone and in a
`Selectable` container, a RichText's own objects beside a child, right
to left, and the work a hover and a child's change do).

Changed from before 1.0, where a text's `Children` were text elements
continuing its words, styled over them: elements in a text are boxes
that do not break, of any kind, and go in with `Inline`; `Children` on
a text panics, saying so. Words that wrap with a link, a click or a
style of their own are `Span`s (`Link`, `OnClick`, `Style`, the
padding and radius of a chip), which migrate-ui does not rewrite.

Fixed on the way: a text of one line laid out at a width narrower than
it was shaped at kept the wider layout, whose line a centered or
right-to-left alignment had put away from its left, so it painted
outside its box, as a centered `Text` in a column aligned at its start,
or any `Text` in a right-to-left row (`atLeft`,
`TestTextAlignedNarrowerThanShaped`).

Sizes, release builds with `mygo_noinspector`: counter-native 8,958,658
→ 8,959,106 bytes (+448: the nil checks of `engine.inline` in shaping,
arranging and the access tree, `atLeft`, and `Context.add`'s panic for
`Children` on a text). The layout is reached only through `Inline`,
which sets `engine.inline`. examples/hello 9,902,786, unchanged.

## Content transitions: Morph, icons and images

Ported, with pre-1.0's tests of morphing on `Tester` (ui/content.go,
morph.go, image.go; docs/ui/transitions.md and motion.md, with their
docs-zh twins; the gallery's Magic Move titles and its "Morphing text
and icons" card):

- **Morph** (`ContentTransition{Morph: true}`): the characters the old
  and the new text share move from where they were to where they are,
  paired by the longest common subsequence of their clusters and then
  the nearest left over, growing or shrinking to their size and going to
  their color; the others fade. A change mid-morph goes on from the
  glyphs as they show; a `RichText` morphs too, its runs' colors
  followed and its lines, highlights, shadows and strokes cross-fading.
  A text with a `Match` appearing where another text with a Morph and
  the same Match showed morphs from that one's glyphs as its box comes
  from that one's (`matchRec.text`, a shot taken after each frame of the
  texts that morph).
- **Icons and images that change**: `Icon` and `Image` take a function,
  a signal or a memo of their source (`SVGValue`, `ImageValue`) and
  follow it; with a `ContentTransition` the old icon shrinks away and
  fades as the new one grows in, as SwiftUI's replace symbol effect, and
  an image cross-fades. With less motion, both only fade.

Engine changes: `nodeExt.content` is a `contentNode` interface, whose
only implementation, `*contentMotion`, apps without a
`ContentTransition` do not link; `motionEngine` lost `content` and
`paint` (a text's painter asks the node's `contentNode`, an Icon's or
Image's draw function the hooks its `ContentTransition` set on the
widget, `contentSource`); `RichText`'s spans tell a morphing
`contentNode` of their text before they change; `Painter.Icon` honors
the pose's transform (`p.xf`), which before 1.0's port of poses it
ignored.

API changes from before 1.0: `ContentTransition.Animation` is an
`Animation`, not a `*Animation`; `Down` is gone, a `Numeric` roll going
down as the number shrinks by itself; `Image[V ImageValue]` and
`Icon[V SVGValue]` take a `*Bitmap` or an `*SVG` as before, or a
function, signal or memo of one, but no longer a value typed
`ImageSource` (`func() ImageSource { return src }` gives one); an Image
following a source takes its picture's size, as it changes, unless its
style sizes it; a Match's morph does not fade the text in with `Fly`;
there is no `linkMorph` (1.0 keeps no global table of texts to race on,
so pre-1.0's TestMorphLinksAcrossTesters has nothing to test).

Left, and why: a text's shadows and strokes (`TextShadow`,
`TextStroke`) cross-fade, the old text's and the new's, rather than
moving with each glyph as before 1.0: 1.0 paints them a layout at a
time (`glyphEffects`), and moving them with the glyphs would need that
painter to take each glyph's transform, for texts that morph with
shadows, which no example has; the lines and highlights of a rich text
going are painted from its spans as they were when the morph began
(cloned), not followed if they change again mid-morph; `ScaleContent`
with a Match's morph is not treated apart, the morphing glyphs scaled
with the box, as before 1.0.

Sizes, release builds with `mygo_noinspector`: counter-native 8,958,658
→ 8,958,578 bytes (−80: `motionEngine` lost two methods); examples/hello
9,902,786, unchanged. An app showing only icons and images of its own,
as examples/launcher, links the path that follows a changing source,
since a generic constructor's shape cannot drop its other cases
(10,094,562 → 10,094,786, +224); it is bound with `reactive.NewEffect`
rather than `bindValue`, whose instances of reactive's generic types for
`ImageSource` and `*SVG` cost 18 KB. The gallery, which morphs and
changes icons, grew 67,904 bytes.

## Phones, ui/mobile, ui/video and ui/shader

Ported. **Phones** (ui/touch.go, linked only on ios, android and js by
touch_mobile.go, or by a Tester's FingerDown): a finger presses what it
touches until it moves past the slop, then pans the innermost container
scrolling that way, locked to its axis (scroll views and virtual
containers alike), the press held back pressDelay on what scrolls;
lifted it flings with UIKit's deceleration; past the ends it
rubber-bands and springs back (iOS) or yields over a quarter of the
view (Android), shown as an offset of what the container holds
(`nodeExt.overX`/`overY`, which paint, hit testing and `Bounds` follow);
scroll indicators show only while it moves. `Element.OnLongPress`, a
long press choosing a text input's word or opening a context menu;
`Element.PullToRefresh(refreshing, fn)`; a finger reaching what it
nearly touches; `Element.DragAxis` (which way an `OnPointer` element
takes a finger from what it holds and from what scrolls around it);
`Element.OnPinch` (`PointerZoom`). The window lays out inside the
surface's insets (`InsetSurface`), the input with the focus scrolled
into view as the keyboard comes up; iOS's swipe from the left edge and
its status bar's tap (`SurfaceScrollToTop`) go back and to the top;
the surface is told whether the content takes Android's back
(`SetBackAvailable`), and on a touch screen an Escape that only blurs
goes on to the Back key; `SurfaceLowMemory` lets go of shaped text.
`TextInput`'s and `TextArea`'s keyboard traits (`Keyboard`, `ReturnKey`,
`Capitalize`, `Autocorrect`, `Autofill`). Tester: `FingerDown`,
`FingerMove`, `FingerUp`, `FingerCancel`, `SetInsets`, `FingersMoving`,
`Pinch`.

**ui/mobile**, on ui's public API: `Sheet` and `ActionSheet`, `Drawer`,
`PageView` and `PageDots`, `SwipeRow` (`SwipeState`), `Wheel`,
`TimePicker`, `DatePicker` (wheels on both looks), `Zoomable` (a
`*Signal[Zoom]`), `TopBar`, `BottomBar`, `FloatingButton`, `ListRow`,
`Section`, `Switch`, `Ink(el)`. State is signals; what a finger
drags follows it through a `Pose` and springs to where it rests with a
`Transition`, so a drag runs one binding and lays out nothing
(TestPageView's budget). `examples/mobile` is back, its tabs made as
they first show.

**ui/video** and `ui.VideoPlayer`: decoders' frames (`NewVideoPlayer`,
`NewGIFDecoder`, `NewAPNGDecoder`) and the system's media frameworks'
(`NewEngineVideoPlayer`), shown by `Video` as an Image of the player's
bitmap; a frame coming due (a timer of the window's clock, or the
engine's wake) paints the elements showing it and nothing else
(TestVideoPlays: 0 bindings, 0 laid out). What a player reports are
signals (`IsPlaying`, `Ended`, `Ready`, `Buffering`, `Size`, `Err`,
`Duration`, `Position` by quarter seconds). `Bitmap.Update` paints the
Images showing a bitmap. `examples/video` is back.

**ui/shader**: `Draw`, `DrawInstances`, `Fill`, `FillPath`,
`StrokePath`, `Text`, `Effect`, `Values`, on Painter's hooks
(ui/effect.go). `Element.Effect(ElementEffect)` renders the element
with its children into a layer the effect reads, posed as the element
is; the content renders again only as its style, children or place
change, so a uniform set through `Values` with `Repaint` paints the
effect alone (TestEffectUniformBudget). A subtree copied from the last
frame carries its effects and their words.

Ported since: text selection handles (iOS's bars and knobs, Android's
teardrops and caret handle), the system's edit menu and magnifier
(touch_text.go, the fingers', with `Tester.EditMenu` and
`Tester.Magnifier`); Android's stretch drawn as a stretch
(`fingers.stretch`, a transform of what the container holds, scaled
from its far end) and its pull to refresh's indicator over unmoving
content; a scroll container at its start handing a finger moving toward
it to what drags that way around it (`dragAlong`: a sheet's list at its
top drags the sheet); `Context.SafeArea` (a `Reader[Insets]`), scroll
containers ending at the bottom of the insets going on under the inset
(`extendUnderBottom`, `nodeExt.under`), ui/mobile's `Sheet`, `Drawer`
and `BottomBar` clear of the home indicator; videos holding still while
no window showing them is in sight, a system's muted one also for less
motion (`engine.reduceChanged`), each player moved on by any window in
sight showing it; `mygo.KeepState` of signals (internal/keepstate reads
and writes what a `Signal` holds), `examples/mobile`'s again; the
TimePicker's 12-hour clock of the user's region.

The wide gamut and `Bitmap.ReleasePixels` came with "Drawing, element
effects and masks" above. The router's system stack and its gestures
going back are ported (see "Phones' navigation" below).

To port, in waves:

1. **Text and input**: ported (the sections above: text and input, form
   controls, forms, dates, colors and outlines).
   **Overlays**: ported (the section on accessibility, menus and the
   bases).
2. **Motion, what is left**: a posed subtree paints anew in each frame it moves rather than
   copying its ops with another transform. **Navigation**: ported
   (phones' system stack and swipe back, below). **Drawing**, what is left:
   transitions of `Blur` (see "Drawing, element effects and masks").
3. What the tests of package `mygo` and `internal/e2e` skip
   (docs/rfc/removed-tests.md), and the Chinese docs (`docs-zh`, which
   still need regenerating after the English docs rewrite).

## Fixes from the Linux GUI tests

The whole of internal/e2e, run on Linux (Xvfb in Docker), found what
the ports' unit tests could not:

- **Assistive technology's actions**: the engine set no
  `AccessNode.Actions`, which every backend gates them on, so VoiceOver
  pressed no button, UIA offered no Invoke, Value, RangeValue or
  ExpandCollapse pattern and ATK no action or focus. `accessActions`
  gives them as pre-1.0 did: focus where it takes the focus, press what
  takes clicks (`OnClick`, `OnPress`, `OnPointer`) and a `RichText`'s
  links, step sliders and steppers, expand what is expandable, set what
  an editor edits, scroll into view in a scroll container; an
  unavailable element (`AccessDisabled`) only focused and scrolled to, a
  disabled one nothing, a read-only one no new value
  (TestAccessActions).
- **Choosing**: a list box, a List or GridView choosing (`Select`,
  `SelectMany`) and a table, list or tree choosing several say they are
  selectable, as pre-1.0's did, for ATK's selection and list box role.
- **Names**: rows, list and tree items, headers, headings, links and
  statuses without a `Label` are named by their content, as before 1.0;
  an element of the text role reads alone, so a breadcrumb's current
  page is not read twice.
- **Closing in a frame**: a window closed from its own frame (a `Draw`
  closing it, at once on GTK) dropped the nodes the frame was painting;
  the engine now closes as the frame ends (TestCloseInFrame).
- TestNativeGTKDataDrag's port changed a variable its view no longer
  reads again; its destination follows a signal.
- **Rows pressed**: a List's rows and a GridView's items take clicks
  with `OnPointer`, so assistive technology's press did nothing on
  them; one that takes clicks only as pointer events is clicked in its
  middle, as platforms press a control of their own.
- **Keys after a drawn menu**: the window learned of the focus going to
  a text input only as the next frame ended, so keys typed as a drawn
  menu gave it back reached no input method on GTK; an event moving the
  focus tells it at once (`engine.focusInput`).
- **Input before the first frame**: a click on a window as it shows,
  before its first frame, found nothing laid out; the host lays out and
  paints first (TestContentWindowTransforms, TestContentWindowPerspective).

Sizes after this wave's merges (scrolling keys, inline elements, Morph,
the editor's and markdown's rest, phones' navigation) and these fixes:
counter-native 8,958,658 → 8,976,002 bytes, of which `__text` +8,192,
`__gopclntab` +7,328 and `__go_type` +4,640, all on paths every app of
native UI takes: the scrolling keys (`scrollKeyIn`, `scrollKey`,
`keyScroller`, `scrollLimits`, about 3.2 KB), the reveal snapping and
going sideways (0.7 KB), the access tree's actions, choice and names
(about 1.7 KB), `Themed` dimming while inactive (0.8 KB); hello is
unchanged (9,902,786).

Then the rest of the Linux GUI tests:

- **Group opacity** (TestContentWindowGroupOpacity, on the CPU renderer
  as on the GPU's): 1.0 faded each thing an element paints on its own,
  so children overlapping one another or its background showed through
  each other (63 where two boxes at half opacity overlapped, 127
  elsewhere). Pre-1.0's group.go is back on 1.0's layers: a faded
  element with children paints into a layer (`nodeExt.fading`, an
  `effectState` with `group`) drawn at its opacity, and flat when
  nothing it paints overlaps (`overlapping`, as pre-1.0's). It tries
  the layer first, as most faded containers overlap, and marks itself
  `apart` to paint flat from the next frame when nothing did; painting
  flat, it checks what it painted and swaps it for the layer at once
  when some of it overlaps (`checkGroup`), so a subtree paints twice in
  a frame only as it comes to overlap, which keeps the router's and
  popovers' paint budgets. A hole (a web view) or a backdrop inside
  paints flat. An opacity change of an element in its group layer marks
  the element alone, as an Effect's; one that stops fading, or takes a
  layer of another kind, lets go of the layer and has its subtree paint
  anew (`dropGroup`). Tests: group_test.go.
- **Blur's layer** (TestContentWindowTransitionBlur): `Style.Blur`
  painted its layer before the element's pose, clip and opacity were
  applied, so an `Enter` through a blur showed where `XPercent` did not
  move it, and an `Exit` through a blur and a fade stayed opaque. It now
  paints where an Effect's layer does (TestBlurInAnEnter,
  TestBlurFadesInAnExit).
- **Keys of no name** (TestKeysByPositionGTK): the platforms send a
  modifier pressed alone, a lock key or a key of no name as
  `RawKeyPressed` and `RawKeyReleased`, by `Code`, which 1.0 dropped.
  They go to the `OnKey` and `OnKeyUp` of the focus and those around it,
  and to `ObserveInput`, and nowhere else; taking one tells the
  platform, which keeps it from the system (`engine.rawKey`).
  `Tester.CodeDown` and `CodeUp` press them (rawkeys_test.go).
- Two ports raced what 1.0 does sooner: TestContentWindowWebView clicked
  on a popover whose signal its click had set before the frame that
  places it over the page (it waits for the panel to paint), and
  TestTitleBarRoomFollowsButtons read the title bar's room, which the
  view now hears as the window is made, before GTK allocated the buttons
  (it waits for their sizes).
- Ports that leaned on a view running again, or changed signals off the
  main thread: 22 `Signal.Set` calls from the test goroutine (most a
  web view's slot) ran the effects they woke there, making and removing
  elements and native web views off the main thread; they go through
  `mygo.RunOnMain`. Waits for "a frame showing the web view" counted the
  frames of a parent painted before the web view was in it: the counter
  starts again as the web view goes in, in the same step on the main
  thread, as before 1.0 (TestConsumeActivationClick,
  TestConsumeActivationClickInactiveInput, the web view's unhandled keys
  tests, TestContentWindowWebViewRoundedScaled). TestWindowHiddenBuildsAsItHides
  waits for the view to have seen the window shown, not for a flag false
  from the start, and TestOccludedWindowGivesBackDrawables paints again
  as the window shows (`WindowHidden`), as its view ran again then.

Sizes, release builds: counter-native on macOS 8,959,490 → 8,992,914
bytes, on Windows 9,045,504 → 9,068,544, on Linux 8,323,335, unchanged
(it fits the padding); examples/hello unchanged but on Windows (+512).
Group opacity is most of it, about 14 KB of code before stripping:
every app paints `Style.Opacity`, a plain field, so the layer it needs
(`paintLayer`, `inkMargin`, the overlap check, and the equality of the
`Style` a layer's look compares) is linked where only Cache, Effect and
Blur linked it before. Keys of no name add about 400 bytes.

## Phones' navigation

Ported. **The system's stack** (ui/router_stack.go): `Router.SystemStack`,
read as the router's `View` is made, has the window's first such router
show its history as a `platform.StackSurface`'s stack of screens where
the window can (`CanStack`); `Router.InSystemStack()` (no Context: the
window is the one whose view is being made, or the router's own once
shown) tells the view to draw no bar of its own. An effect following the
router and its pages' titles sends the stack (`SetStack`, waited for) as
the router moves, while the surface still shows the page going, and the
frame after tells the surface it shows the page coming (`StackShown`,
from `afterFrame`); `SurfaceStackPopped` takes the router back. Where
the system moves the screens (`StackMoves`, iOS) the router shows its
pages at once, at every level, and leaves the edge swipe to UIKit;
elsewhere (Android) it slides them under the system's toolbar. Each
entry takes its key as it first goes onto the stack, and then asks
whether it hides the bar of tabs: `Route.HideTabs(v)` takes a
`BoolValue`, as the page is made once in 1.0, and the stack reads it
then, as UIKit's `hidesBottomBarWhenPushed`. The router going away takes
the stack away (`SetStack(nil)`). The hosts (`internal/mobile/ios`,
`internal/mobile/android`) and `internal/mobile/wire` were unchanged by
the rewrite and needed nothing.

**Gestures going back** (ui/router_swipe.go): the Router the Back key
goes back in (its back shortcut carries it, `shortcut.router`), unless
an open layer or an Escape shortcut takes the system's back first, finds
the shallowest of its views whose page the entry before shows another of
(`Router.views`, so a layout's inner pages slide while it stays), and
shows that page beneath the page shown (`routeView.peek`, inert), both
posed with `Pose.XPercent` as the 1.0 slide poses them, so following a
finger paints and lays out nothing (TestRouterSwipeBack's count). iOS's
edge swipe (`fingers.startEdgeSwipe`, the right edge right to left) and
Android's predictive back (`SurfaceBackGesture`, the page going
`predictiveReach` of the gesture's progress) drive it; let go past half
the way or quickly, or Android's Back coming, the router goes back and
`routeView.transition` slides on from where the gesture left the pages;
given up or canceled, they slide back and the page beneath hides. Only
fingers start one, so desktops link none of it: `Router.View` reaches
the stack and the gestures through the `toucher` interface (`router`,
`canStack`). The hook and the shortcut's router are `any`, not
`*Router`: an interface's method or a struct used in one that names
`*Router` keeps all the Router's methods in every app (counter-native
grew 152 KB until they did not; it is now 16 bytes larger, the text
client's zoom).

**Content zoom on phones**: the system's edit menu and magnifier show
at the window's DIPs (`windowPoint`), and the platform's text client
(`clientEditor.BoundsForRange` and `IndexForPoint`, which the hosts'
text interaction and macOS's input methods ask) answers in them too;
the handles keep the content's (`contentClient`). TestTouchTextZoom.

Tests: router_stack_test.go and router_swipe_test.go (the pre-1.0
TestRouterSystemStack*, TestTouchEdgeSwipeBack/Nowhere,
TestTouchCancelStaysOnPage and TestBackGestureCommits, on `ui.Tester`'s
fingers, with a phone's Tester that has fingers before its view is
made). Checked live on the iOS simulator: `examples/tabs` (the stack,
UIKit's swipe and back button, `HideTabs` both ways) and a router of
its own following a finger and going back or not. Android's emulator
was not checked live.

## The last of markdown and the rich text editor

Ported, the last of the pre-1.0 lists of `docs/ui`:

- **Themed** (ui/themed.go, windowstate.go): a `Themed`'s accent fades
  to its theme's `InactiveAccent` in a window not drawn active, as the
  window's own theme does: copies of the scoped themes, made once each
  while the window is inactive (`engine.drawnScoped`).
- **PopoverMenuButtonOptions** (ui/menu.go): a menu button's drawn
  menu placed by the button as a Popover's panel (`Placement`), opened
  and closed through a signal (`Open`), its panel and rows styled over
  the theme's look (`Panel`, `Item`); a window shows one drawn menu at a
  time, another opening closing it.
- **Layers in steps of size**: an effect's, `Cache`'s or `Blur`'s layer
  is a canvas made in steps of 64 pixels, the content drawn into its top
  left part (`scene.Scene.Drawn`), resized in place only as the content
  outgrows it or it is two steps too large, so a layer animating its
  size no longer makes a texture a frame. The old canvas cache is not
  ported: the engine's dirty bits say when a subtree paints anew.
- **ui/markdown**: `LinkMenu` (on a new `Element.LinkMenu` of
  RichText's links, since a run's own `ContextMenu`), `LinkIcon` and `InlineMath` (inline objects of
  the paragraph's text), `Anchor` as a function of a heading and
  `AnchorBlock`/`ScrollToAnchor`, which land a heading at the top of the
  view (`ScrollIntoViewOptions{Align: style.Start}`; `ScrollIntoView`
  of an element not laid out yet waits for the frame that lays it out,
  so a link to a heading streamed in the same frame lands); `Block`, a
  hook making a block's element; `EnableFrontmatter`, a collapsible
  block of highlighted code under a header (a disclosure for assistive
  technology), or the app's through `Block`; `CodeBlockView.SourceLine`;
  the reveal's fade off while the desktop asks for less motion. Tests:
  anchor_test, frontmatter_test (with the chevron's pixels),
  inline_objects_test, ui's richtext_linkmenu_test.
- **ui/richtext**: `EditorOptions.Spans` (the runs as `ui.Span`s, given
  back restyled, their text the same) with `SpansVersion`, a function
  followed as a signal, not a number; `Space`, room above a paragraph
  (a margin outside a block of code, a negative one taking from the
  space above), whose signals an effect over the rows made follows;
  `NoScrollbar`; `Document.ScrollBy` and `ContentHeight`;
  `Attachment.KeepBuilt`, on a new `ListElement.Keep` that makes and
  places rows out of view; the caret's blink, a timer of the window's
  clock that repaints the caret's row alone and stops while the editor
  is blurred, read-only or in a window not active (caret.go); a drag
  selecting past the top or bottom scrolling, by velocity and the time
  since its last step, so a slow frame does not slow it; assistive
  technology reading the value, the selection and the formats of runs
  (`TextRuns`, alike neighbors merged). Paragraphs of more than 2048
  runes are laid out in chunks that start lines (chunk.go): a chunk is
  laid out from its first rune and ends at its last line's start, so
  lines break as one layout's do; an edit lays the chunks out again
  from the one it touched until a line starts where a kept chunk did,
  and keeps the rest. Typing in a paragraph of 240,000 runes takes 5 ms
  in place of 157. Tests: options_test and chunk_test, the chunked
  paragraph's frame checked against one layout's pixels.

Engine additions: `Element.LinkMenu`, `ListElement.Keep`,
`ListElement.ContentHeight`, `ScrollIntoView` deferred to the next
layout.

Sizes, release builds: counter-native 8,958,658 → 8,958,802 bytes,
the Themed's copies of themes, which the theme lookup every app reaches
calls (`drawnScoped` and its map's type). PopoverMenuButtonOptions had
put an engine field of type `*menuTrigger`, which linked the trigger's
types into every app (832 bytes): it is an `any`. examples/hello
9,902,786, unchanged.

## Input methods of the rich text editor

Ported, the last of ui/richtext's and ui/markdown's lists above:

- **ui/richtext's input methods** (ime.go): the editor is a
  `ui.TextInputClient` of the whole text, as before 1.0, in place of
  the paragraph bridge (`ui.TextClient`, which a terminal still uses):
  input methods read any range, in UTF-16 units of the text with the
  composition, a virtual insertion at the caret; mark and replace
  ranges across paragraphs; select as an on-screen keyboard's cursor
  does (`TextInputSelectionSetter`); and place their candidates by the
  boxes of ranges (`BoundsForRange`, `IndexForPoint`). An input
  method's edit, from the selection its first marked text replaces to
  its commit, is one step of undo (`Document.join`). The focus leaving
  commits the composition, as the engine's bridge does for every field
  (pre-1.0's editor dropped it).
- **ui/richtext**: a right click outside the selection moves the caret
  there before the menu opens (`Element.OnMenuPress`); while the editor
  has the keyboard, the caret's line stays still as paragraphs or
  blocks above it change height, as browsers keep the focused editable
  element in place (`ListElement.HoldRow`; without the keyboard, at the
  top, or after a scroll of the user's, the list keeps its anchor
  paragraph as before); a block's element is given the text's width
  from the list's first layout (`ListElement.OnWidth`).
- **ui/markdown**: links' tips, their title or their address where
  their text is not it, and `Options.Preview`, the app's tip of a link
  (on a new `Element.LinkTooltip` of RichText's links, which also
  describes the link to assistive technology; since a run's own
  `Tooltip` or `TooltipBase`); code blocks' tabs of 4
  columns; images keeping their aspect ratio as they shrink.
- **TextInput, TextArea and their buffers**: composing across the whole
  text checked in the four of them, and a composition given up (Esc in
  IMM32's Japanese IME) leaves no step of undo: the step opens with the
  first change of the composition, not its start (`textEdit.txStep`).

Tests: ime_test (pre-1.0's, on `ui.Tester`, with selections and marked
ranges across paragraphs), anchor_test, editor_test's right click,
block_test's first width, ui's list_hold_test, richtext_tips_test and
textinput_ime_test, markdown's preview_test, codetab_test and the
images' aspect ratio. Not ported: pre-1.0's tests of a move across the
top of the view and of chunk-by-chunk scrolling, which read the old
list's anchor; `TextArea`'s `BoundsForRange` covers the first character
of a range, as before 1.0.

Engine additions: `Element.OnMenuPress`, `Element.LinkTooltip`,
`ListElement.HoldRow`, `ListElement.OnWidth`.

Sizes, release builds: counter-native 8,976,002 → 8,976,082 bytes,
no new function linked: the fields the list's hold, a text's tips and
a field's undo step add to types every app has. examples/hello
9,902,786, unchanged.

## Images, charts and the rest

Ported, what the sections above left of images, plugins/render,
ui/chart, accessibility and devstate:

- **Images** (ui/image.go, bitmap.go, texture.go): `ui.Image` shows a
  `*native.Texture`, a native module's GPU texture, painting the Images
  showing it again as it draws a new frame and nothing else
  (`textureWatch`, posted to the window), its size its own; the
  docs' "Textures" sample builds again and `examples/native-module`'s
  motion module shows its texture. A `Bitmap` drawn at half its size
  or less draws from smaller levels it halves on the CPU as first
  needed, smooth where `Pixelated` is not; `ReleasePixels` keeps the
  levels made, which a released bitmap's `Restore` makes again; a
  `VideoPlayer`'s pictures keep theirs fresh. `netimage` decodes with
  `DecodeBitmapScaled`, so photos stand upright by their EXIF
  orientation. Wide gamut windows and `Bitmap.ReleasePixels` were
  already ported ("Drawing, element effects and masks"); WebP and BMP
  stay out of `DecodeBitmap`, and docs/ui/image.md says how an app
  imports their decoders. Tests: texture_test (pixels, and that a new
  frame paints three nodes and runs nothing), bitmap_levels_test,
  netimage's TestTurnsPhotosUpright.
- **plugins/render** (player.go): `render.NewPlayer` plays a
  composition in a `ui.VideoPlayer`, its frames built by a Recorder as
  the player decodes ahead, seeking to frame starts; `examples/render
  -preview` plays it in a window with Play, a slider and the frame
  shown. Recorders run while windows of package `ui` show (recorder.go:
  the graph's work goes to the main thread, `surface.Conn.PostMain`,
  and a Recorder waiting on a player hands its work to the main thread
  that waits on it, `handOff`), checked under -race by package mygo's
  recorder_window_test. A fix: videos with a decoder never played in a
  window, which reports itself out of sight before it first shows
  (`engine.out` reads `WindowHidden`).
- **ui/chart**: `Plot` is a grid of three columns and three rows, the
  area in the middle and each axis as wide or high as its labels, the
  gap their padding; `Axes.Ticks` gives the ticks in a binding, making
  again only the axes whose ticks changed while the area and its marks
  stay; `AnimateLinear` moves a linear scale between domains as a
  `ui.Animation` says (at once with less motion), its `Ticks` the
  target's placed on the scale as it is, so grid lines, labels and
  marks slide. The gallery's sales chart and the docs' demo use them
  rather than making the plot again as the scale changes. `Select`
  already announced the point chosen. Tests: animate_test (positions
  and grid lines' pixels as the clock advances, a new domain on the
  way, less motion, and the axes made again only as theirs change).
- **Accessibility**: the command palette's active descendant and the
  combobox's states were already ported; what was missing was the
  place of the option the arrows are on ("2 of 5"). The access tree
  counts the options of a list box, the items of a menu and the tabs of
  a tab list among their siblings of the kind where the app gave no
  `PositionInSet`, as browsers do (`setPositions`).
  TestComboboxAccessibility is back, with TestPositionsInSets.
- **Devstate**: in place of `Local`s, the signals views make
  (`ui.NewSignal`, `NewSignalFunc`) come back under `mygo dev`, known by
  the element they are made in, the function making them and how many
  it made there before; `keepstate.EncodeSignal` and `DecodeSignal`
  keep their values, a changed type starting as made, values over 64 KB
  not written; the framework's own signals are left out. A router
  keeps each entry's pages and its layouts again, so going back within
  a layout (`Route.View`) after a restart keeps the layout and its
  scroll. Tests: TestDevStateSignals, TestDevStateNestedViews.
- **Automation through a window**: internal/e2e's TestAutomation and
  TestAutomationCLI were already back; they pass on Linux under Xvfb
  (TestAutomationOutOfSight is macOS's).

Engine additions: `ImageSource`, `surface.Conn.PostMain` and
`IsMainThread`, the `imagesrc` and `texture` hooks (ui registers
them; a texture's first use turns them on), `devSignal`.

Sizes, release builds: counter-native 8,976,002 → 8,976,418 bytes:
ui's init registering the texture hook (112), the windows taking the
graph to the main thread for Recorders and `engine.out`'s signal
(176), the access tree's positions and `NewSignal`'s check of the dev
hook (128). examples/hello 9,902,786 → 9,902,834, the window's
connection setting `PostMain` and `IsMainThread` (48).

Left, and why: a scale of `NewLog`, `NewSymLog` or `NewTime` does not
animate (`AnimateLinear` moves a domain linearly in its values; the
others' would need moving in their own spaces); ticks that come or go
show or leave at once rather than fading; a signal comes back by its
place, so a signal a change of the code adds before others in the same
function takes the value of the one that was there if their types
agree, as React's Fast Refresh keeps state by the order of hooks (and,
since, as its element comes: one made later, as in a branch opened
after the first frame, comes back too, and so does a scroll container
there, `TestDevStateLater`); wide colors drawn
only inside a layer still switch no window to a wide gamut, as before
1.0.

## Fixes from the macOS GUI tests

`internal/e2e` in a macOS 27 VM gives what main (6c848a1d2) gives there:
252 results, 42 skipped, and on both TestContentWindowResizeFromFirstFrame
failing (its `grow` and `latest_request` cases). What the port broke,
each with a `ui.Tester` test that fails without its fix:

- **Keys of a TextClient**: a typing key that an `OnKey` of an element
  taking text itself (a terminal) took never reached the input method,
  so it never typed. Such a key is no longer reported handled to the
  backend: its text comes to the element, which may drop it
  (`textclient_keys_test.go`).
- **Value text**: sliders, steppers, meters and ratings put their number
  in `AccessNode.Value`, which every backend reads as the value's text,
  over the number itself (`access_valuetext_test.go`).
- **The language**: texts shaped before the locale changed kept the old
  language's glyphs (Japanese's 直 for Chinese's); `engine.setLanguage`
  drops the shaping cache too (`locale_glyphs_test.go`).
- **A release with no moves**: macOS's drag of a text can send a press
  and a release with nothing between; the release's point was ignored,
  and now moves the press there first (`release_moves_test.go`).
- **Draggable**: a card caught on its spring stayed where it was caught
  while its offset said where it would rest, and a spring at its end
  left the card at 199.99887, not 200. A caught card now holds where it
  is, its offset with it, and goes to rest from there once let go
  unthrown; a spring ended puts it exactly (`draggable_catch_test.go`).

Tests ported wrong: signals set from the test's goroutine (the effects
then ran off the main thread and broke the context stack), routers made
off it, a modal dialog clicked from the goroutine that waits on it
(OnClick runs inside the click in 1.0), a click on a popover before a
frame drew it over a page, and a click on Draggable's card while its
spring still overshot 200 (it waits for `Transitioning` again, as
main's test did). The accessibility tests that failed did so only while
the VM's display slept and no frames ran (`caffeinate -u`).

Sizes, release builds: counter-native +176 bytes, the check of typing
keys on the key path every native UI app reaches; examples/hello
unchanged.

## Fixes from the Windows GUI tests

`internal/e2e` on Windows 11 Arm (the VM, desktop session) fails only
where main (6c848a1d2) fails too: the unified clipboard's foreign
owner, a flyout fitting its content, the SQLite plugin (no build of
sqlitecore for windows-arm64) and recent documents; the cookies',
browsing data's and sessions' tests hang on both. What the port broke:

- **Keys taken**: the engine set a key's `Handled` but told the
  backend nothing, so Windows ran Edit › Paste's shortcut after a field
  pasted (twice), and Android's back closed the app a Router went back
  in. `event` reports a key the content took again
  (`TestKeyTakenReachesSurface`).
- **Text in a new language**: lines broken anew at another width reused
  the old shaping (`text.LayoutFrom`), in the old language. A layout
  knows the generation of the text system it was made in, and one of an
  earlier generation is shaped anew
  (`TestLayoutFromShapesAnewInAnotherLanguage`, `TestLocaleShapesTextAnew`).
- **Scrolls taken**: as with keys, the engine told the backends of no
  scroll it took, so on macOS a two-finger swipe sideways went back or
  forward even as a list scrolled under it, and in a browser the page
  scrolled on with the content. `event` reports a scroll a handler or a
  scroll container took (`TestScrollTakenReachesSurface`).

Tests ported wrong: signals set from the test's goroutine (`setOnMain`),
a click before the window showed (a frame built for an early event
draws while the window is still cloaked: `shownOnScreen`), and the
inspector's test with the pointer resting over the inspector's tree,
whose hovered row is highlighted over the content (`pointerOnContent`).

Sizes, release builds: unchanged.

## Rich text composed of its elements

`ui.RichText(content func())` is a paragraph made of the elements made
inside it, as HTML's inline elements make one, in place of
`RichText(spans)` with `Element.Inline` (ui/richtext.go,
richtext_compose.go). A `Text`, `Textf`, `Link` or `Spans` made there is
a run (`kindRun`): a hidden node keeping its text, its style and its
handlers, following its signals as any element, which the paragraph
makes its spans from as it lays out after one changed, came or went
(`compose`, `runChanged`, and `inliner.moved` from `insert` and
`unlink`). A run with `OnClick` is a link (Tab, Enter and Space, its
focus ring, a link to assistive technology, a `Link`'s URL as its
value); its `Tooltip`, `TooltipBase` and `ContextMenu` are its own, by
its words, a menu that builds no items leaving the one around the text.
Any other element stands in the lines as before ("Elements in a text"),
in its place among the words rather than at a U+FFFC of the text, and
`Style.BaselineShift` moves it off the baseline, as CSS's
`vertical-align: <length>`. `Spans(v)` gives runs as data (`[]Span`, a
function, signal, memo or `Async` of them), in a RichText or as a
paragraph of its own. `Tester`'s `Find`, `Click`, `Hover` and `Focused`
reach a run by its label or its words, its box around them.

API changes: `Span` is `{Text, Style, ObjectWidth, ObjectHeight,
ObjectDescent}`, not comparable; its `Link` and `OnClick` are runs with
`OnClick`, its decorations, `Shadow` and `Stroke` the run's `Style`
(`TextShadow`, `TextStroke`), its `PaddingX`, `PaddingY` and
`PaddingStart` the run's `Style.Padding` (left and right take room in
the line, the larger at the start; top and bottom only paint), and its
`BaselineShift` `Style.BaselineShift`; its objects only matter to
`ShapeRichText`. Gone: the type `Spans` (now the function), `Element.Inline`,
`DrawObjects`, `TextObjects`, `LinkMenu`, `LinkTooltip` and `TextObject`;
`Children` on a `Text` panics, saying to use a `RichText`. migrate-ui
rewrites pre-1.0's `RichText(c, spans...)` of span literals and its
`Children` to the composition, moves the look of `Span` literals into
their `Style`, and leaves TODOs at the rest; uivet runs `RichText`'s
content as a build function. The gallery's text page and the docs'
link demo compose their sentences.

