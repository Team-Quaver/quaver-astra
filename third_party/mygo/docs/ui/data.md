# Data, effects, and errors

<!-- preview data 220 -->

Views read signals on the main thread, where work must stay fast so the
window stays responsive. When data comes from a network request, a database
or a file, an **async value** (`ui.NewAsync`) runs the work on a goroutine,
cancels it when its inputs change or the component goes, and delivers the
result back to the main thread, where it is read like a memo.

What reads an async value before it has one waits: it shows nothing of it,
and **`ui.Loading`** shows a placeholder in its place on the first load.
When the fetch fails, what reads it fails, and **`ui.Errored`** shows the
error. Both are boundaries around a part of a view, like Solid 2's
`<Loading>` and `<Errored>`.

This page also covers **stores** of plain Go values and reconciling
fresh data into them, **effects** (`ui.Watch` first, `ui.Effect`), where
signals may be written, **`ui.Flush`**, and **writable memos**.

## Async values

`ui.NewAsync` takes two functions:

- `source` runs **tracked on the main thread** to read the inputs the fetch
  depends on, and returns them as a key.
- `fetch` runs **on its own goroutine** with a `context.Context` and the
  key.

When `source`'s value changes (`==`), or when the component goes, MyGo
cancels the fetch in flight and drops any result it still posts. A fetch
that panics fails with a `*ui.PanicError` holding the stack.

```go
func userProfile(userID *ui.Signal[string]) {
	ui.Errored(func(err error, reset func()) {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(err.Error()).Style(s.TextColor(s.Palette.Danger))
			ui.Button("Retry").OnClick(reset)
		})
	}, func() {
		ui.Loading(func() {
			ui.Text("Loading…").Style(s.TextColor(s.Palette.TextMuted))
		}, func() {
			user := ui.NewAsync(userID.Get, func(ctx context.Context, id string) (User, error) {
				return fetchUser(ctx, id)
			})
			ui.Text(func() string { return user.Get().Name }).Style(s.FontWeight(s.Bold))
			ui.Text("Updating…").Hidden(func() bool { return !ui.IsPending(func() { user.Get() }) })
		})
	})
}
```

A `*ui.Async[T]` is read like a memo:

- `Get() T` reads the value and subscribes the binding, memo or effect
  running. Read there **before the first value lands**, it stops what reads
  it: a memo reading it is not ready either, and a binding, `Watch`,
  `Effect`, or the condition of `Show`, `For` or `Dynamic` *holds*. It
  applies nothing, keeps what it showed, and runs again when the value
  lands. **After a failed fetch**, `Get` fails what reads it as a panic
  would, memos included, until it fetches again (a new key, `Refresh`, or
  an `Errored`'s `reset`): what reads it then waits for the answer, as for
  a first value.
- `Peek() T` reads the value as it stands without subscribing: the zero
  value before the first, the last one while a fetch failed.
- `Err() error` reads, tracked, the error the last fetch failed with, nil
  when none. It never fails what reads it, so a banner outside the
  `Errored` can show it.

Read outside any binding, as in an event handler, `Get` gives what `Peek`
does.

A view reads the value as if it were there, and the boundaries around it
show what to show while it is not.

### New keys and refreshing

Once a value landed, a fetch for a **new key** keeps serving the value
before until the next lands (stale-while-revalidate), so the view does not
flash back to a placeholder when the user picks another item. `ui.IsPending`
tells that a newer answer is on its way:

```go
ui.Text("Updating…").Hidden(func() bool {
	return !ui.IsPending(func() { user.Get() })
})
```

`IsPending(fn)` runs `fn`, tracked as the code around it is, and reports
whether an async value it read, directly or through memos, is fetching for
a new key. It is false on the first load (that is `Loading`'s) and after a
`Refresh`.

`ui.Refresh(a)` asks again for the same key: a quiet question, which keeps
the value and does not make `IsPending` true. It belongs in event handlers,
as a Reload button's:

```go
ui.Button("Reload").OnClick(func() { ui.Refresh(user) })
```

`Refresh` cancels the fetch in flight. For requests that come in bursts,
as a file watcher's, `ui.RefreshCoalesced(a)` lets the fetch in flight land
and then fetches once more, however many requests came meanwhile: with
`Refresh`, requests coming faster than a slow fetch would never let one
land. A watcher's goroutine posts it, as any change of the state, with
`c.Post(func() { ui.RefreshCoalesced(listing) })`.

### Non-comparable keys and one-shot fetches

If the key is a slice, map or struct `==` cannot compare, use
`ui.NewAsyncFunc` with an equality function (or `nil` to fetch again on
every change to what `source` reads):

```go
results := ui.NewAsyncFunc(tags.Get, searchByTags, slices.Equal)
```

A fetch with no inputs passes `nil` as `source`: it runs once as the
component is made, and on `Refresh`.

```go
config := ui.NewAsync[struct{}, Config](nil, func(ctx context.Context, _ struct{}) (Config, error) {
	return loadConfig(ctx)
})
```

An async value is made in a view, a `Show` branch, a `For` row or a
`Dynamic`, as signals are; made outside a window, `NewAsync` panics.

### Values from a cache or subscription

When a cache already manages the work, `ui.NewAsyncSource` gives you an
async value to read and a source to update it. Resolve a cache hit before
the first read and `Loading` shows the content on the first frame.

```go
name, source := ui.NewAsyncSource[string]()
if v, ok := cache.Lookup(id); ok {
	source.Resolve(v)
}
source.OnRetry(func() { cache.Refresh(id) })
ui.OnCleanup(cache.Subscribe(id, source.Resolve, source.Reject))
ui.Loading(func() { ui.Text("Loading…") }, func() { ui.Text(name) })
```

Here `Subscribe` delivers updates on the main thread and returns a function
to unsubscribe. From another goroutine, use `Context.Post`. The cache is
responsible for discarding superseded results.

`source.SetPending()` keeps the last value visible and makes `IsPending`
true until `Resolve` or `Reject`. Before the first value or after an error,
readers wait instead. `ui.Refresh(name)` and `Errored`'s reset both call
the function set with `OnRetry`.

`source.Stale(err)` reports a failure while readers keep the value they
have, as a list that stays on screen while a refresh fails: no `Errored`
shows, and `Err` returns `err` until a value lands. Before a first value
there is nothing to keep, and `Stale` is `Reject`.

```go
ui.OnCleanup(cache.Subscribe(id, source.Resolve, source.Stale))
ui.Text(func() string {
	if err := name.Err(); err != nil {
		return "Couldn't refresh: " + err.Error()
	}
	return ""
})
```

## Loading

`ui.Loading(fallback, content)` makes `content`, and shows `fallback` in its
place until content is ready: until every binding, watch, effect and
condition made in it that read an async value before its first has its
value. Content is made once and stays alive behind the fallback, hidden; it
shows as the last value it waits for lands.

Once content showed, `Loading` never shows the fallback again. A fetch for a
new key keeps the value before (`IsPending` tells), and a part made later
that reads an async value not ready keeps what it showed until it is. For a
placeholder of its own, put a `Loading` around that part.

What reads an async value not ready with no `Loading` around it waits as
well, showing nothing of it.

## Errors

`ui.Errored(fallback, content)` makes `content`, and shows `fallback` in its
place while something in it fails:

- making content's elements panicked,
- a binding, memo, effect or watch made in it panicked, however deep inside
  (in a `Show` branch, a `For` row, a child component),
- one of them read an async value whose fetch failed.

`fallback` gets the error (a `*ui.PanicError` for a panic, holding the
recovered `Value` and `Stack` and unwrapping `Value` when it is an `error`;
the fetch's own error for an async value) and a `reset` function.

Content stays behind the fallback, hidden and alive, and **shows again by
itself** when what failed runs again without failing: the signal a binding
panicked on changes, or the async value fetches again (its key changes, or
`Refresh`). A failed async value asked again is waited for as a first value
is: the fallback goes and the content shows, behind its `Loading` until the
answer lands, and the fallback comes back if that fetch fails too. `reset`,
for a "Try again" button, retries by hand: what failed runs again, and an
async value it read fetches again. When making content's
elements panicked, which nothing runs again by itself, `reset` makes them
anew. Elements outside the boundary keep running untouched.

Boundaries nest: the innermost takes a failure, and a panic of a fallback
itself goes to the boundary around. A failure that no boundary takes goes on
as a panic.

### What `Errored` does not catch

`Errored` takes failures of the reactive graph (making a view, memos,
effects, watches and bindings), which MyGo runs on its own schedule. It does
**not** take panics in:

- event handlers (`OnClick`, `OnKey`, `OnPointer`, `OnSubmit`, …),
- `Draw` and `Measure` functions,
- what `Context.After` and `Context.Post` run.

Those run when your code asked for them, and can recover themselves.

## Stores

Data from a server, a file or a database is plain Go values: a struct, a
slice of records. A **store** holds such a value and lets views follow
it part by part, as Solid 2's stores do. Its `Update` edits the value
in place, as a draft, and then **diffs the data**: the parts that views
read are compared with what they last showed, and only those that
changed wake their readers. Views are never diffed; they still run once.

```go
type Todo struct {
	ID    int
	Title string
	Done  bool
}

type Model struct {
	Filter string
	Todos  []Todo
}

func todoID(t Todo) int { return t.ID }

st := ui.NewStore(Model{})

func todosView(st *ui.Store[Model]) {
	todos := st.Field(func(m *Model) *[]Todo { return &m.Todos })
	left := st.Select(func(m *Model) int {
		n := 0
		for _, t := range m.Todos {
			if !t.Done {
				n++
			}
		}
		return n
	})
	ui.Textf("%d left", left)
	ui.ForStore(todos, todoID, func(t *ui.Store[Todo]) {
		ui.Row().Children(func() {
			ui.Text(t.Select(func(t *Todo) string { return t.Title }))
			ui.Button("Done").
				Disabled(t.Select(func(t *Todo) bool { return t.Done })).
				OnClick(func() { t.Update(func(t *Todo) { t.Done = true }) })
		})
	})
}
```

- **`Update(fn)`** gives `fn` the value to edit, and wakes what changed
  once, as a handler's writes. `Set(v)` replaces the value. Write a
  store where you write signals: in handlers and a `Watch`'s apply.
- **`Field(fn)`** returns the store of a part of the value: a field, an
  element, or what a pointer points to. Its readers follow that part
  alone, and its `Update` writes the part in the store. A component
  given a part of the model takes its `Field`.
- **`Select(fn)`** returns a memo of what `fn` derives from the value,
  which wakes its readers only when it changes (`SelectFunc` for values
  `==` can't compare). `Get` reads the whole value, followed; `Peek`
  reads it once.
- **`ui.ForStore` over a store of a slice** keeps each row while its key
  stays, giving it the item's store. When an `Update` changes an item,
  its row's store wakes the bindings reading what changed, and nothing
  else of the row runs. The row's own `Update` writes its item. (`ui.For`
  over `st.Get` shows the items as values, and makes a row anew when its
  item changes.)

### Zero values

A zero `ui.Store` and a zero `ui.Signal` are ready to use, holding the
zero value, as a `sync.Mutex` is. A model the app keeps by pointer can
hold them as fields, and a test's struct literal (`&App{}`) gives a
working model with no constructor and no accessor that makes them on
first use:

```go
type App struct {
	todos ui.Store[[]Todo]
	hover ui.Signal[bool]
}

a := &App{}
ui.ForStore(&a.todos, todoID, todoRow)
a.todos.Update(func(l *[]Todo) { *l = append(*l, t) })
a.hover.Set(true)
```

Every `Set` of a zero `Signal` wakes its readers, as with
`NewSignalFunc(v, nil)`, an equal one too: a signal whose `Set` of an
equal value wakes nothing is `NewSignal`'s, which compares with `==`
(comparing in every signal's `Set` would grow every app). A zero
`Store` compares its parts as `NewStore`'s do. Reads of a zero store
write nothing to it; its first `Update` or `Field`, on the UI's
goroutine as every write is, finds how its type compares. Readers and
parts link to the address of a store or signal, so neither must be
copied once used (`go vet` reports a copy of a store, as of a mutex).
Keep the struct holding them by pointer.

### Filtered, limited and sorted rows

`ui.ForStore` over a function of a store's slice (`func() []Todo` that
filters it) gives each row a read-only copy of its item, which the list
changes, so a handler has to find the item by key and write it through
the store. `ui.Pick` keeps the rows writable: it takes the store of a
slice and a function returning the indices of the items to show, in the
order to show them, and each row's store is the item's own in the store:

```go
open := ui.Pick(todos, func(l []Todo) []int {
	var ix []int
	for i, t := range l {
		if !t.Done && (filter.Get() == "" || strings.Contains(t.Title, filter.Get())) {
			ix = append(ix, i)
		}
	}
	return ix[max(0, len(ix)-50):] // the newest 50
})
ui.ForStore(open, todoID, func(t *ui.Store[Todo]) {
	ui.Text(t.Select(func(t *Todo) string { return t.Title }))
	ui.Button("Done").OnClick(func() { t.Update(func(t *Todo) { t.Done = true }) })
})
```

The function runs again as the store changes and as the signals and
memos it reads do (`filter` above), as a `Watch`'s compute follows them,
and only reads. When the keys it picks stay in their order, each row's
store diffs its item, waking only what changed; otherwise the rows are
placed again, as a `ForStore`'s, keeping those whose keys stay. A row's
own `Update` that takes its item out of the picked ones (`Done` above)
removes its row. An `Update` that changes an item runs the function
over the whole slice, so a row's `Update` costs O(items) here rather
than O(1) as over the store itself. Indices out of range are left out,
and of items of the same key the first picked wins.

How a part tells that it changed depends on its type. A type holding no
pointer, slice, map, interface, channel or func, as `Todo` above, is
compared with `==` (a pointer to one, by what it points to), so that
reading it costs nothing until it changes. Other parts, as the model
itself, may have changed on every `Update` that reaches them: their
readers run, and their `Select`s wake only if their values changed. Read
rows through `Select`s of the row's store, not of the whole model, so
that a change to one row runs only that row's bindings.

A type that holds a func, a slice or a map (a toast whose buttons run
funcs) can say itself when it changed with an `Equal` method, as
`time.Time` does. A store's part of that type, and each row of a
`ForStore` over a list of it, is then compared with `Equal` instead of
counting as changed on every `Update`, so an `Update` that changes one
item runs that row's bindings alone:

```go
type Toast struct {
	ID      int
	Text    string
	Buttons []Button // each with a Title and a Run func
}

// Equal compares what a toast shows, not the funcs its buttons run.
func (t Toast) Equal(o Toast) bool {
	return t.ID == o.ID && t.Text == o.Text &&
		slices.EqualFunc(t.Buttons, o.Buttons, func(a, b Button) bool { return a.Title == b.Title })
}
```

The method is `func (T) Equal(T) bool` (or on `*T`), for a `T` that is not
a pointer: a store of a pointer compares as before. `For`, `List`,
`Table`, `Tree` and `GridView` use the same method to tell whether an
item changed under its key. What `Equal` ignores
still reaches the store: a row's store gives the item as it is now, its
new funcs included, but wakes nothing for them. `Equal` compares the value
with a shallow copy of the value last told, which shares its slices and
maps, so an `Update` changes a slice that `Equal` reads by replacing it
(`t.Buttons = append(t.Buttons[:len(t.Buttons):len(t.Buttons)], b)`),
not by writing its elements in place, which `Equal` would see in both.

### Reconciling fresh data

When the server sends the whole list again, put it in the store with
`ui.Reconcile`, keyed as `reconcile(value, key)` is in Solid 2: entries
whose keys stay keep their identity and take the new values only where
they differ, so rows of unchanged entries wake for nothing, new keys
make rows, and keys that went remove theirs:

```go
st.Update(func(m *Model) { ui.Reconcile(&m.Todos, fresh, todoID) })
```

Entries that are pointers stay the pointers they were, with the new
values copied in, which keeps the rows of a `ForStore` keyed by the pointer
itself. `ui.ReconcileByIndex` matches entries by their position instead,
as `reconcile(value, null)`: for data of a fixed shape that changes in
place, as a dashboard's.

### Reads and writes that go wrong

`Get` and `Select`s read in a component's body read once, and are
reported as signals read there are (see [Views](views.md#read-once-or-followed)).
Go has no proxies to refuse a write, so a slice that `Get` or `Peek`
handed out can be written outside `Update`, and nothing is told.
Development builds and `Tester` check, as each `Update` starts, that the
parts views read are as they last showed them: a part changed outside
`Update` is logged with where that `Update` was, listed by the
[inspector](inspector.md), and returned by `Tester.StoreWrites`. An
`Update` of a row whose item went does nothing.

## Effects, and where signals are written

`ui.Watch(compute, apply)` is the effect to reach for first. It runs in two
steps:

1. `compute` runs **tracked** and returns a value; it only reads.
2. `apply(v, prev)` runs **untracked** now (with the zero value as `prev`)
   and whenever `compute`'s value changes (`==`). It may write signals, as a
   handler does.

```go
ui.Watch(selectedID.Get, func(id, prev string) {
	// Untracked: reading other signals here does not run the watch again.
	status.Set("Selected " + id)
})
```

While `compute` reads an async value not ready, `apply` does not run: it
runs once the value lands. What `apply` makes (`ui.OnCleanup`, memos,
effects) belongs to the watch: it goes before `apply` runs again and with
the component, and stays when `compute` returns an equal value. Both run
with the window's `ui.Current()`. For values `==` cannot compare, use
`ui.WatchFunc(compute, apply, equal)`; with a `nil` `equal`, `apply` runs
every time `compute` does.

**Following several values at once.** When `apply` only needs to know
that one of several values changed (start a clock again when the list,
the hover or the window's focus changes), read them all in `compute`
and return `struct{}` with a `nil` `equal`, rather than naming a
comparable struct of their values:

```go
ui.WatchFunc(func() struct{} {
	keys.Get()   // a Select of the store
	hover.Get()  // a signal
	active.Get() // c.WindowActive()
	return struct{}{}
}, func(struct{}, struct{}) { restartClock() }, nil)
```

`compute` runs again only when something it read changed: signals wake
nothing for an equal `Set`, and memos and `Select`s nothing when they
compute the same value, so `apply` runs as often as with the struct,
once per batch of changes. Read `Select`s or memos of a store there,
not its `Get`: a store whose type `==` can't compare wakes on every
`Update`. When `apply` needs the values, return them (a struct, or one
value) from `compute` and use `ui.Watch`.

`ui.Effect(fn)` reads and acts in one step, every signal it reads
subscribing it: for work that reads as it goes, as drawing a value to
something outside the window. It may not write signals; when it reads an
async value not ready it stops there, part done, and runs again as the
value lands.

**A computation follows what its last run read, and nothing else.** A
`Watch`'s compute, an `Effect`, a memo or a binding runs again only when a
signal or memo its last run read changes. A plain Go value it reads is not
followed, so a compute that returns on one before it reads any signal can
end up depending on nothing:

```go
dragging := false // a plain value, set by a pointer handler
ui.Watch(func() ui.Point {
	if !dragging {
		return ui.Point{} // the first run returns here: it read no signal
	}
	return pos.Get()
}, func(p, _ ui.Point) { fling(p) }) // runs once, and never again
```

Its first run read nothing, so nothing will ever run it again, not even
once `dragging` is true and `pos` moves. Read the signals it follows first
(`p := pos.Get()`, then the test), or keep the plain value in a signal
(`dragging := ui.NewSignal(false)`), which the compute then follows. Before
1.0 the view ran every frame and read such values again; in 1.0 nothing
does. A `Watch` or `Effect` whose first run reads no signal is reported in
development: the log and the inspector's **Issues** say where it was made,
a `ui.Tester`'s `StaticEffects()` returns those places, and `mygo vet`
flags the plain shape above (an `if` on a captured variable the code
assigns, returning before any read). Bindings of element properties are
not reported: a style of a value fixed as the element is made
(`if header { … }`) is a function of constants, and fine. A memo that
reads nothing is a constant, and not reported either.

**Signals are written in event handlers and in a `Watch`'s apply.** A write
in a component's body, an `Effect`, a memo or a binding is a mistake the
graph reports in development: the inspector lists it (once per place), a
`ui.Tester`'s `OwnedWrites()` returns where each happened, and `mygo vet`
finds the ones it can see in the code. `ui.Untrack` does not make such a
write fine. Instead:

- give the signal its value as it is made (`ui.NewSignal(v)`),
- derive the value with `ui.NewMemo`,
- or write it in a handler or a `Watch`'s apply.

A signal that internal machinery keeps in step with state of its own, as a
widget mirroring its model, may opt in: `ui.NewSignal(v).OwnedWrite()`
returns the signal, whose writes are then never reported.

### `ui.Flush`

An event handler's writes apply together as it returns: the effects,
watches and bindings they woke run once. When what follows in the handler
needs them applied, as focusing an element a write just had a `Show` make,
call `ui.Flush()`:

```go
ui.Button("Rename").OnClick(func() {
	editing.Set(true)
	ui.Flush() // the Show below makes the field now
	field.Focus()
})
```

## Writable memos

A `ui.Memo` derives a value from signals and recomputes when what it read
changes. Calling `Set` on a memo gives it a local override until one of its
sources changes again, when it recomputes from them.

This fits state that is seeded from upstream data but can be edited by the
user, such as a draft title that resets when you switch documents, or a
selection that resets when a new list arrives:

```go
docTitle := ui.NewSignal("Untitled")
draft := ui.NewMemo(func() string { return docTitle.Get() })

// The user edits the draft:
draft.Set("Quarterly Report")

// Switching documents resets draft to the new document's title:
docTitle.Set("Roadmap")
```

## Testing async values

An async value posts its result through `ui.Current().Post`, which
`Tester.Frame` runs. Drive a fake `fetch` with channels, so tests never wait
on wall-clock time:

```go
replies := make(chan chan string, 1)
tt := ui.NewTester(func() {
	ui.Loading(func() { ui.Text("loading") }, func() {
		name := ui.NewAsync[struct{}, string](nil, func(ctx context.Context, _ struct{}) (string, error) {
			reply := make(chan string, 1)
			replies <- reply
			return <-reply, nil
		})
		ui.Text(name.Get)
	})
}, 200, 100)

(<-replies) <- "Ada"
// Wait until the goroutine posted its result, then run the frame.
for !tt.FrameRequested() {
	runtime.Gosched()
}
tt.Frame()
```

## Solid 2 mapping

MyGo's reactive core follows SolidJS 2's design. What maps where:

| Solid 2 | MyGo |
| --- | --- |
| `createSignal` | `ui.NewSignal`, `ui.NewSignalFunc` |
| `createMemo` (sync) | `ui.NewMemo`, `ui.NewMemoFunc`; `Set` is Solid 2's writable memo |
| `createMemo` returning a promise | `ui.NewAsync(source, fetch)`: the key and the fetch are two functions, as Go has no promises to track through |
| `NotReadyError` propagation | reading an `Async` before its first value: memos are not ready, effects and bindings hold |
| `<Loading>` | `ui.Loading` (first load only, as Solid 2's) |
| `<Errored>` | `ui.Errored`: heals by itself, `reset` retries |
| `isPending(fn)` | `ui.IsPending(fn)` |
| `refresh(x)` | `ui.Refresh(a)` |
| `createEffect(compute, apply)` | `ui.Watch`, `ui.WatchFunc` |
| `createTrackedEffect` | `ui.Effect` |
| `flush()` (writes are batched) | `ui.Flush()` |
| writes in owned scope reported, `ownedWrite` | reported in development; `Signal.OwnedWrite()` |
| `createStore`, its draft-first setter | `ui.NewStore`, `Store.Update` (`Set` replaces) |
| reading `store.a.b` | `Store.Select`, `Store.Field` (a part's own store), `Get` |
| `reconcile(value, key)`, `reconcile(value, null)` | `ui.Reconcile`, `ui.ReconcileByIndex` |
| `<For keyed={fn}>` giving the item as an accessor | `ui.ForStore`, whose row takes `*ui.Store[T]` |
| `STORE_WRITE_OUTSIDE_SETTER` | reported in development as the next `Update` starts; `Tester.StoreWrites` |
| `onCleanup`, `untrack` | `ui.OnCleanup`, `ui.Untrack` |
