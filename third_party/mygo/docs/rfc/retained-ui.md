# RFC: a retained `ui` with signals for MyGo 1.0

Status: accepted direction, in progress on branch
`t3/retained-mode-rewrite-1-0` (2026-12-03).

## Why

Today `ui` builds every window's whole tree again whenever anything
changes, the way Dear ImGui does. Some fast paths avoid it: hover read only
while painting repaints the last frame (#1590), and a `List` builds only the
rows in view. But a change to any state builds every element, whatever
changed. Measured on `ui/framecost_bench_test.go` on an Apple M5, with rows
that each hold a label and a button and are not virtualized:

| Change | 1,000 rows | 3,000 rows |
|---|---|---|
| One label changes | 1.6 ms | 7.0 ms |
| Nothing changes, a frame is built | | 6.3 ms |
| One character typed (2 builds) | | 8.0 ms |
| Hover only (repaint, no build) | | 0.27 ms |

A frame at 120 Hz has 8.3 ms. Each element also keeps a `node` of 2,240
bytes and a `state` of 2,232 bytes.

zortax's benchmark (blog.zortax.de/posts/benchmarking-gui-frameworks)
measured the same thing across nine frameworks, from input to GPU fence:

- Immediate mode costs time in proportion to the whole tree on every
  update. egui adds 0.72 ms per 1,000 elements, whatever changed. At 33k
  elements, a hover costs as much as sorting the table.
- Retained frameworks with fine-grained signals (zgui, Freya, Solid in
  Tauri) stay almost flat. Hover costs 1.7 ms at 33k elements in zgui, a
  slope of 0.03 ms per 1,000. zgui is the only framework within budget on
  hover, typing, scrolling and animation at 33k elements, and sorts 33k
  elements fastest (16 ms).
- Signals alone are not enough. Floem and Vizia track dependencies
  precisely but walk the whole tree in other passes, and lose to egui.
  Floem uses 376 KB per row.
- Retained frameworks pay when a tree is created or torn down. zgui takes
  24 ms to switch to a page of 3.5k elements, and 239 ms to restore 33k
  elements. Elements, styles, layout nodes and subscriptions are made for
  every row.

So the goal of 1.0 is that **the cost of a frame follows what changed, not
how big the window is**, while creating a tree stays cheap.

## What changes, and what does not

The rewrite replaces the toolkit's engine and widgets (`ui` and its
subpackages). It is the only engine in 1.0: nothing of today's engine
stays beside it. These layers stay as they are, with their tests:

- `internal/scene` and its damage diff (`scene.Differ`).
- The renderers: `internal/gpu` (Metal, D3D11, GL/WebGL) and
  `internal/raster`, with partial redraws on all of them.
- `internal/text` (Core Text, DirectWrite, Pango, canvas), its shaping, and
  the glyph and mask atlases.
- `internal/surface`, `internal/platform`, and every backend's surface,
  input, IME and accessibility bridge.
- `mygo` itself: the app, windows, menus, IPC, and the web view side.
  Web pages gain nothing from a retained toolkit.

Much of today's `ui` beyond the engine is behavior worth keeping: text
editing, IME, selection, scroll physics, accessibility roles, menus, the
editor's buffer and rich text's document model. Its code on `main` is the
reference that widgets are ported from, with their tests.

## What the other frameworks teach

**zgui** (Rust, about 625k lines): signals from Leptos's `reactive_graph`
over a browser-like pipeline (document, Stylo CSS, incremental layout,
retained paint, persistent GPU target). Components run once. Every
property is its own binding, and a binding compares the new value with the
old one before it writes. "Cost is proportional to change… no per-frame
full traversal anywhere", checked in CI by counts with zero tolerance.

- Each node has one dirty word: its own bits in the low half, the union of
  its subtree's bits in the high half. Marking costs one operation per
  ancestor, a clean subtree is skipped by reading one word, and each stage
  clears only its own bits. The bits are restyle, relayout, reshape,
  rebreak, reposition, repaint, children, a11y, rehit, scroll, restack and
  animating.
- Text shaping is cached separately from line breaking, which is about 28
  times cheaper. A resize reshapes nothing.
- Paint is replayed per fragment: an unchanged fragment copies its range of
  last frame's ops, translated if it only moved.
- Computed styles are shared, and lowering a style to paint is memoised by
  its identity: a thousand identical buttons lower a handful of styles.
- Damage is at most 6 rectangles drawn into a persistent target. Scrolling
  shifts the existing pixels and draws only the band that comes into view.
- The hit test is an R-tree that layout keeps up to date, moved rather than
  rebuilt on scroll.
- Removal is put off to the end of the frame, so every pass can still read
  a node removed mid-frame.

**rune** (Rust, by Anomaly, the reference app is OpenCode Desktop): a
retained tree that is *not* driven by signals. The view runs again and is
diffed by key path, as in Elm. Its own research says that cost dominates
real apps: "rebuilding too much, not Taffy or Parley". So they added
`memo`, then `Tracked<T>` regions (per-subtree tracking of reads), and
remounts of only the rows entering a virtual window. They rejected
run-once signals for two reasons. Hot reload re-creates the signals
captured in closures. And reads outside a tracking scope are silently
stale; their debug builds re-run every reused region to catch these.
Worth copying:

- Animation lives below the view. The view states targets, and springs
  move between them without running the view.
- `Live` values are bound to one property and applied at paint, with no
  commit or layout. MyGo's are `Element.Pose` and `Element.Opacity`
  given an animated value (ui/live.go): measured, a style binding of a
  moving pose spent two thirds of each frame building, merging,
  interning and comparing a whole `Style`; bound at paint, 1,000 moving
  boxes run no binding and took a third of the time. Since styles are
  interned by their bytes (see Styling), the style binding takes 261 µs
  a frame for those 1,000 boxes, and paint 218 µs.
- A removed keyed node stays mounted while it animates out.
- Accessibility is built only while a client listens, and sent per node by
  fingerprint.

**Iced**: its widgets handle hover and scroll inside themselves, without a
message, so `view` does not run for them. That kept Iced flat on hover
despite being an Elm-style rebuild.

## The model: fine-grained signals, components run once

There are three ways a retained toolkit can react to state:

1. **Run once, fine-grained** (Solid, Leptos, zgui). A component runs once
   and makes its nodes. What changes is bound: a binding reads signals and
   writes one property of one node when they change. Structure that
   changes is a node of its own (`Show`, `For`, `Switch`, `Dynamic`).
2. **Restart scopes** (Jetpack Compose, Vue per component, Dioxus). A
   closure that read a changed signal runs again, and its output is
   matched with the nodes it made before.
3. **The view runs again and is diffed** (Elm, rune, Iced).

**1.0 uses the first**, chosen on what it costs and how it fails, not on
what is closest to today's API:

- **Updates do the least work.** A change runs exactly the bindings that
  read it and writes exactly the properties that changed. Restart scopes
  run the smallest closure around the read and compare everything it
  makes. A rerun view compares everything unless memos are added by hand,
  which is where rune ended up.
- **Go cannot skip unchanged children of a rerun.** Compose skips a child
  whose arguments are unchanged, using stability its compiler infers. Go
  cannot compare closures, and props holding slices, maps or funcs are not
  comparable, so a scope that runs again in Go runs every scope inside it.
  A coarse read degrades a restart-scope toolkit toward what we have today.
- **Updates allocate nothing.** A binding computes a value and compares it.
  A rerun scope allocates its children's closures and handlers again each
  time, garbage that Go's collector has to find.
- **Its pitfall can be caught exactly.** Reading a signal in a component's
  body, outside any binding, reads it once. The runtime knows when that
  happens (a read with an owner but no observer) and development builds
  and `Tester` report it with the caller's position. A plain Go field read
  in a restart scope is silently stale, and no runtime can tell.
- **The evidence.** The fastest framework zortax measured is of this kind.
  Frameworks of the second kind (Dioxus, Freya) were good on hover but
  slower on sorting and mounting.

What it costs, and how the API pays it back:

- **Structure that changes needs nodes**: `ui.Show(cond, then)`,
  `ui.For(items, key, row)`, `ui.Switch`. A plain `if` or `for` in a
  component runs once. `ui.Dynamic(func() { … })` runs plain Go again
  when what it read changes, and matches its children by key, as a restart
  scope does, for the rare view that is easier written that way.
- **Closures for derived values.** Properties take a value, a signal or a
  function, checked by the compiler. Go 1.27's generic methods with
  constraints such as `~bool | func() bool | *ui.Signal[bool] |
  *ui.Memo[bool]` let `Disabled(true)`, `Disabled(isEmpty)` and
  `Disabled(func() bool { return n.Get() == 0 })` all compile, and a
  constant makes no binding at all. `ui.Textf("%d items", count)`
  tracks the signals among its arguments, with no closure.
- **Mounting.** A row makes its nodes and one binding per dynamic property.
  Constants and shared styles make none, nodes and bindings come from
  slabs without an allocation each, and their records hold no Go pointers
  where they can avoid it (see "The engine").
- **Hot reload** runs a patched component again and adopts the signals it
  makes, by their order, from its last run, as React Fast Refresh keeps
  hooks. Signals in the app's model are untouched.

### State

```go
count := ui.NewSignal(0)    // lasts as long as you keep it
count.Get()                 // reads it, and subscribes the binding that runs
count.Set(5)                // from any goroutine: off the main thread it is posted
count.Update(func(n int) int { return n + 1 })
count.Peek()                // reads it without subscribing

total := ui.NewMemo(func() int { return price.Get() * qty.Get() }) // cached, lazy
ui.Effect(func() { save(doc.Get()) })                             // owned by the component
```

- Writes in one handler are batched and applied before the next frame, in
  one pass ordered by depth, so nothing runs twice or sees half an update.
- A write that does not change the value (`==` for comparable types, an
  `Equal` method otherwise) wakes nothing.
- Every binding, memo and effect has an owner: the component, `Show`
  branch or `For` row that made it. Disposing the owner disposes them, and
  runs `ui.OnCleanup` functions.

What Solid 2 has that MyGo leaves out, and why:

- **`latest(fn)`**: a read in MyGo is never held back by a pending fetch for
  a new key; it gives the value it has, which is what `latest` reads in
  Solid 2.
- **Actions and optimistic updates** (`action`, `createOptimistic`): an
  event handler is plain Go that can write a signal before and after its
  work, posting back with `Context.Post`; there are no transitions to
  entangle.
- **`<Reveal>`**: the order in which sibling boundaries reveal; nothing in
  MyGo needed it yet.
- **Projections, shallow stores, `snapshot` and `deep`**: a store's
  `Peek` is its plain value already, `Select` derives from a part, and
  Go has no proxies whose tracking a shallow store would spare.

### Stores

Apps often hold state as plain Go values: a struct, a slice of records,
a server's reply replaced wholesale. Signals give two ways to hold them,
and neither is good. A signal per field is verbose, and a reply has to
be taken apart into them. One signal of the whole value wakes every
reader on every change, and a `For` over it can only make a row anew
when its item changed. Solid 2's answer is to **diff the data, never the
views**: stores, setters that edit a draft, and `reconcile(value, key)`.
Unchanged entries keep their identity, only the parts that changed
notify, and views stay run-once. A primitive that reconciles views, as
React does, was considered and rejected: state leaks between rows by
position, and it is not Solid's model. `Dynamic` and `DynamicOn` are
unchanged.

```go
st := ui.NewStore(Model{})
st.Update(func(m *Model) { m.Todos = append(m.Todos, t) })                // a draft; batched
st.Update(func(m *Model) { ui.Reconcile(&m.Todos, fresh, todoID) })       // keyed
ui.Textf("%d left", st.Select(func(m *Model) int { return left(m.Todos) }))
todos := st.Field(func(m *Model) *[]Todo { return &m.Todos })
ui.ForStore(todos, todoID, func(t *ui.Store[Todo]) {                            // kept rows
	ui.Text(t.Select(func(t *Todo) string { return t.Title }))
	ui.Button("Done").OnClick(func() { t.Update(func(t *Todo) { t.Done = true }) })
})
```

Go has no proxies, so the question is how a read says which part it
follows. Three designs were weighed:

1. **Selectors over the whole store**, a memo per read with an equality
   cutoff. Simple, but every `Update` computes every selector: O(readers),
   not O(change). 3,000 rows each selecting a label compute 3,000 times
   to change one.
2. **A tree of nodes, one per part a reader names**, each with a
   version: the store's root, its `Field`s (a lens, `func(*T) *E`, to a
   field, an element, or what a pointer points to) and the rows `ForStore`
   keeps over a slice. Reads subscribe to the node they touch, and
   `Select` derives a value from a node with a memo whose equality cuts
   off the rest.
3. **Code generation** of typed accessors and setters per field. Exact,
   but every model type needs a generated twin and a `go generate` step,
   and writes stop being plain Go.

**MyGo uses the second.** A store's `Update` gives `fn` the value
itself as the draft, so writes are plain Go. Go cannot see which writes
`fn` made, so the store then diffs the nodes that exist, and only those:
a node compares its part with the copy it kept (`==`, cheap and
allocation-free) and wakes its readers only if it differs. A part
nothing reads has no node and costs nothing. A row's own `Update`
diffs that row, the parts that may overlap it, and its ancestors, so
editing one row costs O(1), not O(rows). How a node tells that its part
changed depends on its type, found once with `reflect` (never
`Type.Method`):

- **Flat** types, which hold no pointer, slice, map, interface, channel
  or func (`struct{ ID int; Title string; Done bool }`), compare with
  `==`. A draft's edit in place is seen, since the copy kept shares
  nothing with the live value.
- **Pointers to flat types** compare the pointer and what it points to,
  through a comparer built from the type's layout: `[]*Todo` edited in
  place through the pointer is seen too.
- Anything else, as the model itself, **may have changed** on every
  `Update` that reaches it: its readers run, and its `Select`s cut off
  by their values. Its `Field`s and rows are diffed below it.

Kept rows are `ui.ForStore`, which is `For` whose row is given its item's
store, as Solid 2's `For keyed={fn}` gives an accessor. It is a function
of its own rather than a second form of `For`'s row because Go compiles
every case of a type switch into each instantiation: a `For` taking
either row would link the store into every `For`, about 26 KB per
instantiation, in apps that never use a store. `ForStore` over a store of a
slice (a `Field` of one) registers a view on it.
After an `Update`, the view recomputes the keys: when they and their
order stayed, each row's store compares its element (O(rows) `==`, no
view work); when they changed, the rows are placed again with the plan
above, rows of keys that stay keeping their stores. `Reconcile` is what
`reconcile` is in Solid 2: it puts a fresh reply into the draft, keeping
the entries of keys that stay, pointers included, and writing only
values that differ, so that `ForStore` keyed by pointer identity keeps its
rows. `ReconcileByIndex` matches by position, as `reconcile(v, null)`.

Mistakes are caught as Solid 2's diagnostics catch them. `Get` and
`Select`s read in a component's body read once and are reported as any
untracked read (`STRICT_READ_UNTRACKED`). An `Update` in an owned scope
is reported as a signal's write there. A write outside `Update`, through
a slice that `Peek` handed out, cannot be refused without proxies;
development builds and `Tester` instead check, as an `Update` starts,
that the parts views read are as last told, and report a stray write
(`STORE_WRITE_OUTSIDE_SETTER`; `Tester.StoreWrites`). An `Update` of a
row whose row went does nothing, as a write through a disposed draft in
Solid 2.

Left out: projections (`createProjection`), shallow stores, `snapshot`
and `deep` (a store's `Peek` is the plain value already), optimistic
stores and actions.

On the frame-cost fixture of 3,000 rows backed by a store, on an M5
(`ui/framecost_bench_test.go`, medians of 5), changing one label runs
one binding either way. The reactive work alone, and a whole frame:

| Step | Reactive work | With the frame |
|---|---|---|
| A signal per row (`For`) | 34 ns | 0.23 ms |
| The row's own `Update` (`ForStore`) | 116 ns, no allocation | 0.26 ms |
| The store's `Update`, diffing 3,000 rows | 20 µs, no allocation | 0.30 ms |
| A fresh copy reconciled | | 0.39 ms |
| Mounting the rows, first frame | | 13.4 ms with signals, 14.8 ms with a store (+0.65 KB, +7 allocations a row) |

The frame, not the store, is most of the cost; a store's `Update`
costs about 6.5 ns per row of a `ForStore` over it, and a row's own
`Update` does not depend on the number of rows.

### Views

```go
var (
	page   = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(16))
	big    = s.Of(s.FontSize(56), s.FontWeight(s.Bold))
	square = s.Width(44)
	muted  = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
)

func counter() {
	n := ui.NewSignal(0)
	ui.Shortcut(0, ui.KeyUp, func() { n.Update(inc) })
	ui.Shortcut(0, ui.KeyDown, func() { n.Update(dec) })
	ui.Column().Style(page).Children(func() {
		ui.Textf("%d", n).Style(big) // the only node that changes
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button("−").Label("Decrement").Style(square).OnClick(func() { n.Update(dec) })
			ui.Button("Reset").Disabled(func() bool { return n.Get() == 0 }).OnClick(func() { n.Set(0) })
			ui.PrimaryButton("+").Label("Increment").Style(square).OnClick(func() { n.Update(inc) })
		})
		ui.Text("↑ and ↓ count too").Style(muted)
	})
}

func todos(app *model) {
	ui.Column().Style(list).Children(func() {
		ui.For(app.todos, func(t *Todo) int { return t.ID }, func(t *Todo) {
			ui.Checkbox(t.Done).Text(t.Title) // t.Done and t.Title are signals
		})
		ui.Show(func() bool { return len(app.todos.Get()) == 0 }, func() {
			ui.Text("Nothing to do").Style(muted)
		})
	})
}
```

- Components are plain functions. The elements they make go into the
  current parent, which mounting, `Children`, `Show`, `For` and
  `Dynamic` set; children closures run once, as their parent mounts.
  The window's services are methods of the `*ui.Context` that
  `ui.Current()` returns.
- Events are handlers (`OnClick`, `OnChange`, `OnSubmit`, `ui.Shortcut`)
  that run between frames, in a batch. Nothing is answered during a build
  any more: `Clicked()` and bound `*string`s go, and inputs bind signals
  (`ui.TextInput(draft)` with a `*ui.Signal[string]`).
- `For` matches rows by key with zgui's plan (keep, move, create, from the
  end, so a suffix already in place never moves). A row is made once per
  key and disposed when its key goes, after its exit animation, as in rune.
  A row of `For` is given its item as a value (`func(t Todo)`), and is
  made anew when the item changes under the same key. A row of `ui.ForStore`
  is given the item's store (`func(t *ui.Store[Todo])`), as Solid 2's
  `For keyed={fn}` gives an accessor: it is kept, its store changes, and
  only the bindings that read what changed run (see "Stores"). `ui.Selector` lets each row ask "am I
  selected" so that a selection change runs two bindings, not one per
  row.
- Virtual lists make only the rows in view and, on scroll, only the rows
  that come into it.

### Widgets keep their own state

Hover, press, focus, caret, selection, scroll positions, open menus and
animations live on retained nodes and change them directly. They never run
the app's bindings unless one asked for them: `ui.Hovered(ref)` is a signal
like any other. Styles name these states (`Hover`, `Pressed`, `Focused`,
`Disabled`, `Selected`), and the engine resolves them as it paints, as
zgui's pseudo-classes do.

**States of an ancestor** (done). "Show a row's actions while the row is
hovered" and "light a field's label while its input has the focus" are
among the commonest patterns: CSS writes them `.row:hover .actions` and
`:focus-within`, Tailwind `group` with `group-hover:`. Written with
`OnHover`, a signal and a style function on each descendant, every hover
change runs a binding and builds a whole `Style`. So they are state
styles too, resolved by the engine:

- `Element.Group()` makes an element a group; descendants' styles name
  `GroupHover`, `GroupPressed` and `GroupFocusWithin`, which apply while
  the **nearest** group around them is hovered (the pointer over it or
  anything inside), pressed (it or anything inside it, by the pointer or
  by Space, as CSS's `:active`) or holds the focus inside it. `FocusWithin`
  is the element's own `:focus-within`.
- **A method, not a `Style` field.** Being a group is structure and
  behavior, as `Key` and `OnClick` are, not a look to merge, inherit or
  change on hover; a style field would let a restyle turn a group on and
  off and move every descendant's group. And the method is the opt-in that
  links the code: the engine reaches the group tracker through an
  interface the first `Group()` sets, so an app without groups links none
  of it (only `FocusWithin`'s walk of the focus's ancestors, in every app,
  under a kilobyte).
- **Nearest group, no names.** Tailwind's unnamed `group-hover:` matches
  any hovered ancestor group (`.group:hover .x`), and needs named groups
  (`group/item`) to tell nested ones apart. Following the nearest group
  makes nesting work without names, at the cost of not reaching past an
  inner group. Base UI has no groups: its parts expose state as data
  attributes that styles select on; the engine's group bits play that
  role. Named groups can come later if apps need to reach further out.
- **Order.** The group's states merge first and the element's own over
  them: `GroupFocusWithin`, `GroupHover`, `GroupPressed`, `FocusWithin`,
  `Hover`, `Pressed`, `Focused`, `FocusVisible`, `Disabled`, `Checked`,
  `Invalid`. Within each, the more deliberate state wins, as Tailwind
  orders `focus-within`, `hover`, `active`.
- **Cost proportional to change.** Each group keeps the list of its
  dependents: the nodes whose style has group styles and whose nearest
  group it is. They join as they are styled or moved in, leave as they are
  restyled without group styles, moved out or removed; a group made around
  elements already made adopts them once. A change of the group's state
  sets the group bits of its dependents (a spare byte of the hot node
  record) and restyles them alone, with no walk of the tree, no binding,
  and transitions as for any state. Group styles do not make an element
  follow the pointer; the group does, over its whole box. On 3,000 rows,
  moving the pointer from row to row runs 0 bindings and restyles 2 nodes
  (`TestGroupHoverBudget`, `BenchmarkRows3000GroupHover`).

## Styling: typed style attributes

Today an element has 370 fluent methods (`Width`, `Padding`,
`Background`, `Radius`, …), generated with a facade that checks the
handle on every call. Each call costs about 3.5 ns on an M5: 8 calls add
about 28 ns, about a tenth of a plain box's build. In a retained toolkit
that cost is paid once, at mount, so speed alone does not decide it.
What decides it is what a style becomes when it is a value.

A first step made it one struct, `ui.Style`, whose zero fields meant
"not set". That shared and compared well, but a zero could not be said
(a button's padding could not be taken to 0, nor italics turned off
inside italics), a style that changed was one binding rebuilding all of
it, and its 752 bytes were compared and hashed on every use. 1.0 makes
a style a list of **typed attributes**, after elm-ui:

```go
var card = s.Of(s.Padding(18), s.Gap(12), s.Radius(10), s.Background(s.Palette.Surface),
	s.Hover(s.Background(s.Palette.SurfaceHover)))

ui.Column().Style(card, s.Width(w), s.When(selected, picked))
```

- **One type.** `s.Attr` is the only style type: properties, states,
  `s.When`, `s.Dynamic` and bundles (`s.Of`) are all attributes, and
  `Element.Style(attrs ...s.Attr)` takes a list. A function that took a
  `ui.Style` (theme component styles, widgets' base styles, `Span`'s,
  `SetTooltipStyle`) takes attributes; `With` and the merge helpers are
  gone, as `s.Of(a, b)` is the merge.
- **Later wins, zero means zero.** Attributes apply in order, a bundle
  in its place. Every attribute sets its property, to zero too: the
  resolved style keeps a mask of the properties set, and merging copies
  what is set. Untyped constants convert (`s.Width(240)`,
  `s.Width(s.Fill)`); `s.Fill`, `s.Auto` and `s.Percent` stay lengths.
- **Constants cost nothing.** An attribute is four words, an op and its
  value; a constant allocates nothing (the constructors tell constants
  apart by a nil `*V`, which boxes nothing), and the list does not
  escape. `s.Of` decodes a bundle once, into the resolved style's layout;
  the window's style table interns it by its bytes and caches its id on
  the bundle, so giving an element a bundle costs about what giving it a
  `ui.Style` did.
- **One binding per property.** An attribute given a function, signal
  or memo (`s.Width(func() s.Length {…})`) makes one binding writing that
  property alone; `s.When(cond, attrs...)` one binding of its condition,
  switching a layer decoded once; `s.Dynamic` one binding giving
  attributes anew. An animated value moves a pose or an opacity at paint
  time with no binding (`ui.LivePose`, `ui.LiveOpacity`), which replace
  `Element.Pose` and `Element.Opacity`.
- **States are attributes holding attributes:** `s.Hover`, `s.Pressed`,
  `s.Focused`, `s.FocusVisible`, `s.Disabled`, `s.Checked`, `s.Invalid`,
  `s.FocusWithin`, `s.GroupHover`, `s.GroupPressed`,
  `s.GroupFocusWithin`, `s.Enter` and `s.Exit`; `ui.Animate` gives the
  transition. Their attributes are constants: a state in a state, or a
  value that changes in a state or in `s.When`, panics where the
  attribute is made, and `mygo vet` reports it before it runs.
- **Reading a style** is `s.Resolve(attrs...)`, a value with a method per
  property, for code that lays out text of its own (the rich text
  editor); widgets read their resolved style through the engine.

Apps pay only for what they use: an op's code is linked when an app
calls its constructor, and an attribute's reactive code only when it is
given a function, signal or memo. The engine's bindings of reactive
attributes, `s.When` and `s.Dynamic` are reached through their ops
alone (`Op.Bind`, calling a method of the window's `styleattr.Host`),
so that an app giving only constants links none of them. A constructor
is a thin generic shell: the constants of a kind of value (a length, a
color) are read and encoded by one function of the kind, and the
values held in an attribute's words (numbers, flags, colors) decode
through one function, `styleattr.PutWords`, driven by the unit's size.

### Names that collided

Attributes take the natural names, the property's; the types and
constants they met were renamed, once:

| Was | Is | Why |
| --- | --- | --- |
| `s.Shadow{…}`, `&s.Shadows{…}` | `s.BoxShadow{…}`; `s.Shadow(first, more...)` | the attribute is `s.Shadow` |
| `s.Pose{…}` | `s.Transform{…}`; `s.Pose(t)` and its parts `s.X`, `s.Scale`, … | the attribute is `s.Pose` |
| `s.Align` (type) | `s.Alignment` | the attribute `s.Align` |
| `s.Direction` (type) | `s.Axis` | the attribute `s.Direction` |
| `s.Position` (type) | `s.PositionMode` | the attribute `s.Position` |
| `s.Overflow` (type) | `s.OverflowMode` | the attribute `s.Overflow` |
| `s.Cursor` (type) | `s.CursorShape` | the attribute `s.Cursor` |
| `s.BorderStyle` (type) | `s.LineStyle` | the attribute `s.BorderStyle` |
| field `Start`, `End` | `s.InsetStart`, `s.InsetEnd` | the alignments `s.Start`, `s.End` |
| field `Corners` | `s.Radius(tl, tr, br, bl)` | the type `s.Corners` |
| field `Borders` | `s.BorderWidth(t, r, b, l)` | one property, as `s.Padding`'s sides |
| field `Gradient` | `ui.GradientFill` | the interface `ui.Gradient` |
| field `Transition` | `ui.Animate(&ui.Transition{…})` | the type `ui.Transition` |
| `ui.NewTextStroke`, `ui.NewTextShadow` | `ui.TextStroke`, `ui.TextShadow` | the attributes; their types are unexported |
| `ui.LivePose{…}`, `Element.Pose`, `Element.Opacity` | `ui.AnimatedPose{…}`, `ui.LivePose`, `ui.LiveOpacity` | attributes, on the paint path |

`mygo migrate-ui` rewrites an app's `ui.Style` values, literals,
fields read and set, and the renamed names (internal/uimigrate).

Stylesheets with selectors (zgui's Stylo) are not proposed: a cascade
engine costs binary size and a matching pass, and Go values share styles
already.

## The engine: cost proportional to change

- **Node store.** Nodes live in chunked slabs whose addresses never move,
  reached by 8-byte generational handles. The hot record is at most 128
  bytes and holds no Go pointers: links are indices, the style is an id,
  text and closures sit in side tables per slot. Go's collector then does
  not scan the tree, which matters once tens of thousands of nodes live for
  the whole session. Today a node and its state take 4.4 KB. Removed nodes
  are recycled after the frame.
- **Dirty bits** as zgui's: the node's own bits and its subtree's union in
  one word. Stages skip clean subtrees and clear only their own bits.
- **Layout.** Today's semantics (flex, grid, absolute; docs/ui/layout.md)
  on a retained cache per node. Invalidation climbs to the root and stops
  at an ancestor whose answers did not change. When nothing is dirty and
  the size is the same, layout does not run. Text keeps its shaping and
  only breaks lines again when its width changes.
- **Paint.** Every node keeps its range of ops in the scene and replays it
  when it is clean, translated if it only moved. The existing
  `scene.Differ` and partial redraws of every renderer draw only what
  changed. Scrolling shifts pixels where the content allows it.
- **Hit testing** from retained boxes, kept up to date as layout changes
  them, instead of being rebuilt every frame.
- **Accessibility** built only while a client listens, and sent per node
  that changed.
- **Animation below the view.** Motion and transitions animate retained
  properties between targets. A running animation paints, and may lay out,
  but never runs a binding. An animated value bound to an element's pose
  or opacity (`Element.Pose`, `Element.Opacity`) writes into what the
  element paints as it moves, as a transition's tracks do.
- **Threading as today.** Everything above runs on the main thread.

## Budgets, checked by counts

Tests never time anything ("Waiting in tests"), so the budgets are counts,
as zgui's CI gates are: bindings run, nodes made, nodes relaid out, glyph
runs shaped, ops emitted and hit entries rebuilt per step. On the
frame-cost fixture of 3,000 rows:

| Step | Today | Budget |
|---|---|---|
| One label changes | every element built | 1 binding, 1 reshape, relayout of one row's ancestors |
| Hover across rows | 0 builds | 0 bindings, repaint of 2 rows |
| A key typed in the input | 2 builds | the input's own node |
| Idle | 0 frames | 0 frames |
| Mounting the rows | — | a budget per element, in nodes, bindings and allocations |

The benchmarks (`scripts/bench.ts`, `/benchmarks`) keep wall-clock numbers,
and gain zortax's dashboard scene so MyGo can be compared with the
frameworks it measured.

## How we get there

The rewrite happens on its own branch, `t3/retained-mode-rewrite-1-0`.
It does not follow `main`: when it is done, what `main` gained in the
meantime that the new engine needs is ported onto it, and then it lands.

0. **The reactive core** (`internal/reactive`, done): signals, memos,
   effects, bindings, selectors, owners and cleanup, batching, push-pull
   with links reused in order. On an M5, with 3,000 rows each binding its
   own label: changing one runs one binding in about 30 ns with no
   allocation; mounting and disposing the rows costs about 110 ns and 5
   allocations a row; moving a selection through a `Selector` runs two
   rows' bindings in about 240 ns.
1. **The engine** (done): the node store, styles, `Show`/`For`/`Dynamic`,
   layout cache, paint that copies unchanged subtrees, hit testing, input
   routing, focus and accessibility, drawing to today's surfaces and
   renderers, with `Tester`. Today's `ui` left the branch here, along with
   what imports it, and each package comes back as it is ported
   (docs/rfc/porting.md). On the frame-cost fixture, 3,000 rows of a label
   and a button under a text input, on an M5:

   | Step | Today | 1.0 |
   |---|---|---|
   | One label changes | 7.0 ms, every element built | 0.11 ms: 1 binding, 3 nodes painted |
   | A key typed in the input | 8.0 ms, 2 builds | 6 µs: 1 binding, 0 measured |
   | The pointer crosses rows | 0.27 ms | 0.10 ms: 0 bindings, 7 nodes painted |
   | Mounting the rows, first frame | — | 9.3 ms, 7.5 KB a row |
2. **Widgets, in tiers**, each with its tests: text, button, input, layout
   and scroll; then lists, tables and virtualization; then overlays, menus
   and tooltips; then `editor`, `richtext`, `markdown`, `chart` and
   `mobile`.
3. **Examples, plugins and benchmarks** come back. `counter-native` is
   measured against today's.
4. **Landing.** Port what `main` gained, write the migration guide and
   what `mygo migrate-ui` can rewrite, release 1.0.
