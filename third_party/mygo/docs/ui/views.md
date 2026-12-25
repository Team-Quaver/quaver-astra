# Views

A view is a Go function that makes elements. It **runs once**, as the
window opens, and what it makes lasts as long as the window. What changes
afterwards is bound to signals: when a signal changes, the properties that
read it run again and set their elements, and MyGo lays out and paints
only what they changed.

```go
var list = s.Of(s.Width(s.Fill), s.Padding(16), s.Gap(8))

// todos is a component: a plain function making elements.
func todos() {
	items := ui.NewSignalFunc([]Todo{}, nil)
	draft := ui.NewSignal("")
	add := func() {
		if t := draft.Peek(); t != "" {
			items.Update(func(ts []Todo) []Todo { return append(ts, Todo{ID: len(ts), Title: t}) })
			draft.Set("")
		}
	}
	count := ui.NewMemo(func() int { return len(items.Get()) })
	ui.Column().Style(list).Children(func() {
		ui.For(items, func(t Todo) int { return t.ID }, func(t Todo) {
			ui.Text(t.Title)
		})
		ui.TextInput(draft).Placeholder("New to-do").OnSubmit(add)
		ui.Textf("%d to do", count)
	})
}
```

Give the view to the window with `ui.View`:

```go
mygo.NewWindow(mygo.WindowOptions{Title: "To-dos", Content: ui.View(todos)})
```

A `Content` can serve several windows; the view runs once for each, so
each window has its own elements, and its own signals when the view makes
them. Signals made outside the view, as fields of the app's model, are
shared by every window that reads them.

The examples in these guides are parts of a component such as `todos`.
Where they call a function they do not declare, as `save()`, it is one of
your app's.

## Elements

`ui.Box`, `ui.Column`, `ui.Row`, `ui.Text` and every widget make an
element and put it in the current parent: the element whose `Children`
function is running, or the window's root as the view starts. `Children`
runs its function once, at once, and adds what it makes after what the
element holds already: called twice, the second call's elements follow
the first's, and on a widget with content of its own, as
`ui.Button("Save")`, they follow its label (give the button an empty
label to make all of its content):

```go
ui.Row().Style(s.Gap(8)).Children(func() {
	ui.Text("Name")
	ui.TextInput(name)
})
```

A component is any function that makes elements, called where they should
go. It takes what it needs as arguments, and no context:

```go
func field(label string, value *ui.Signal[string]) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.TextInput(value).Label(label)
	})
}
```

Making an element outside a view, as in a goroutine or an event handler,
panics with what to do instead: elements are made by views, `Children`,
`Show`, `For` and `Dynamic`.

The `ui.Element` a constructor returns lasts as long as the element. Keep
it in a variable, or with `Ref`, to reach the element from a handler:

```go
var input ui.Element
ui.TextInput(query).Ref(&input)
ui.Button("Search").OnClick(func() { input.Focus() })
```

Its methods do nothing once the element is gone.

## State

State is signals. `ui.NewSignal` makes one holding a value; `Get` reads
it, `Set` and `Update` change it, and `Peek` reads it without following
it:

```go
count := ui.NewSignal(0)
count.Set(5)
count.Update(func(n int) int { return n + 1 })
```

A `Set` that does not change the value, as `==` compares it, wakes
nothing. A slice, a map or a struct holding them cannot be compared with
`==`: make its signal with `ui.NewSignalFunc`, which takes the function
that compares two values, or nil to wake readers on every `Set`:

```go
tags := ui.NewSignalFunc([]string{"go"}, slices.Equal)
```

A signal belongs to no one: it lasts as long as something holds it,
whether a component made it or the app's model did. State that outlives a
component, or that several share, goes in signals of the app's model,
made once and passed to the components that show it:

```go
type Settings struct {
	Name *ui.Signal[string]
	Sync *ui.Signal[bool]
}

func settingsPane(st *Settings) {
	ui.TextInput(st.Name).Label("Name")
	ui.Switch(st.Sync, "Sync")
}
```

State that is a plain Go value, a struct or a slice of records, or a
server's reply replaced wholesale, goes in a **store**. `Update` edits
the value as a draft, and the store then wakes only the readers of the
parts that changed; `Select` derives a value from it, as a memo:

```go
type Todo struct {
	ID    int
	Title string
	Done  bool
}

type Model struct{ Todos []Todo }

st := ui.NewStore(Model{})
st.Update(func(m *Model) { m.Todos = append(m.Todos, Todo{ID: 1, Title: "Milk"}) })
ui.Textf("%d to do", st.Select(func(m *Model) int { return len(m.Todos) }))
```

See [Stores](data.md#stores) for how a store tells what changed, and
how `ui.ForStore` keeps its rows over one.

`ui.NewMemo` derives a value from signals and keeps it until they change.
It is computed when first read, and readers of a memo wake only when its
value changes:

```go
items := ui.NewSignalFunc([]string{"Pears", "Apples"}, nil)
query := ui.NewSignal("")
shown := ui.NewMemoFunc(func() []string {
	var out []string
	for _, it := range items.Get() {
		if strings.Contains(strings.ToLower(it), strings.ToLower(query.Get())) {
			out = append(out, it)
		}
	}
	return out
}, slices.Equal)
```

A memo, unlike a signal, belongs to the component that made it, as its
effects and bindings do, and goes with it: from then on it keeps its last
value, and nothing that reads it hears of a change again. So a memo made
in a view is not kept past it, on the model or on an object that several
views share. A view made again (a `Show` turned on again, a `Dynamic`, a
pane made anew as its focus changes) would read the memo of the view that
went, and show its last value for good. Share the signals, and derive in
each view that shows the value:

```go
type Thread struct {
	Rows *ui.Signal[[]Row] // the model's, shared by every view of the thread
}

func transcript(th *Thread) {
	// The view's own: each view of the thread makes one, which goes with it.
	shown := ui.NewMemoFunc(func() []Row { return visible(th.Rows.Get()) }, slices.Equal)
	ui.For(shown, func(r Row) string { return r.ID }, row)
}
```

A derived value the model needs itself, apart from any view, is a memo
made with the model, outside any component (not lazily by the first view
that shows it): it belongs to no one, and lasts as long as the model
holds it.

Development builds report a memo used after the component that made it
went: a read of it, by `Get` or `Peek`, with where it was read and where
the memo was made, and a binding, effect or memo still depending on it
once the teardown that disposed it ends, which no read would show, as its
reader may have read it last before it went. The log and the inspector's
**Issues** say where, and a `ui.Tester`'s `DisposedMemos()` returns them.
A teardown that takes the memo with all its readers, a cleanup reading
it, and the bindings of an element playing its Exit are not reported.
If an exiting row comes back, a dependency it still has on the
disposed memo is reported even without another read.

Writes apply together: what an event handler's writes woke runs once, as
the handler returns, and `ui.Flush()` applies it sooner when the rest of
the handler needs it. Signals are written in handlers and in a `Watch`'s
apply, not while a view is made or in an `Effect` (see
[Data](data.md#effects-and-where-signals-are-written)).

## Bindings

A property takes a value, or a signal, a memo or a function giving one.
A value sets the property once; the others make a **binding**, which
reads them, sets the property, and runs again when what it read changes:

```go
ui.Text("Inbox")                     // set once
ui.Text(title)                       // follows the signal title
ui.Text(func() string {              // follows count
	return fmt.Sprintf("%d unread", count.Get())
})
ui.Textf("%d unread", count)         // the same, without a closure
ui.Button("Send").Disabled(func() bool { return draft.Get() == "" })
```

A binding follows exactly the signals it read the last time it ran, so a
function that reads `a` or `b` depending on `c` follows the one it read.
When one of them changes, the binding runs again and compares its new
value with the last: an unchanged value changes nothing; a changed one
marks only what it affects, as a text shaped again or an element painted
again.

Styles bind the same way: an attribute takes a value or a function giving
one, one binding each, so that a change of color only paints; `s.Dynamic`
gives attributes from Go that runs again:

```go
ui.Box().Style(s.Dynamic(func() s.Attr {
	if online.Get() {
		return s.Of(dot, s.Background(s.Palette.Success))
	}
	return dot
}))
```

## Read once, or followed

The view's own code runs once, so a signal read in its body, outside a
property's function, is read **once**:

```go
ui.Text(fmt.Sprintf("%d items", count.Get())) // wrong: never changes
ui.Textf("%d items", count)                   // follows count
```

Development builds log such reads with where they happened, the
[inspector](inspector.md) lists them as issues, and
[`Tester.Untracked`](testing.md) returns them, so a test fails on them.
`Peek` reads a signal deliberately once, without being reported, as a
handler reading the state it acts on does. The window's values read like
signals (`c.Theme()`, `c.Preferences()`, `c.Zoom()`, `c.Modifiers()`,
`c.Direction()`) are reported the same; `ui.Untrack(c.Theme)` reads one
once on purpose.

`Get` subscribes only what is running to subscribe: a binding, memo or
effect, or a `Watch`'s compute. Anywhere else (a handler, a `Watch`'s
apply, a goroutine's `Post`, a test) it reads the value now and is
reported nowhere. So an accessor of the app's model reads with `Get`
once, for every caller, rather than in a pair of a following and a
peeking twin:

```go
// statusOf is machine name's status: followed where a memo or binding
// calls it, read once in a handler, a Watch's apply or a test.
func (a *App) statusOf(name string) string { return a.machines.Get()[name].Status }

label := ui.NewMemo(func() string { return name + ": " + a.statusOf(name) }) // follows
ui.Button("Check").OnClick(func() { check(name, a.statusOf(name)) })         // reads now
```

Called in a component's body, it reads once and is reported, which is
what the report is for: bind it instead (`ui.Text(func() string { return
a.statusOf(name) })`), or say the read is once with `Peek` or
`ui.Untrack` at that place. MyGo does not export whether something is
being tracked: an accessor that peeked when nothing tracks would read
once in a body without the report.

## Structure that changes

A plain `if` or `for` in a view runs once. Structure that changes as
signals do is made by `ui.Show`, `ui.For` and `ui.Dynamic`, which put
elements where they are called and keep them up to date.

`ui.Show` makes one branch while its condition holds and the other, if
given, while it does not. A branch's elements are made as it shows and go
as it hides:

```go
ui.Show(loggedIn, func() {
	ui.Textf("Signed in as %s", user)
}, func() {
	ui.Button("Sign in").OnClick(signIn)
})
```

`ui.For` makes a row of elements for each item, keyed by a function of
the item. When the items change, rows of keys that stay are kept and
moved, rows of keys that went go, and rows are made for new keys only:

```go
ui.For(files, func(f File) string { return f.Path }, func(f File) {
	ui.Row().Style(fileRow).Children(func() {
		ui.Icon(f.Icon)
		ui.Text(f.Name)
	})
})
```

A row is given its item as a value, so a row whose item changed under
the same key is made anew: changed as its `Equal` method says
(`func (T) Equal(T) bool`, or on `*T`, for a non-pointer `T`, as
[stores](data.md#stores) use), otherwise `==`, or `reflect.DeepEqual`
for items `==` can't compare, as a struct holding a slice, so an item
equal to the one before keeps its row. **`ui.ForStore`** keeps the row
instead: its rows are given the item's **store**, as Solid 2's `For`
with a key function gives the item as an accessor, and follow their
items while their keys stay. Only the bindings reading what changed
run, and the focus, a caret or a scroll position inside the row stay.
`Select` reads one part of the item:

```go
ui.ForStore(todos, func(t Todo) int { return t.ID }, func(t *ui.Store[Todo]) {
	ui.Row().Children(func() {
		ui.Text(t.Select(func(t *Todo) string { return t.Title }))
		ui.TextInput(ui.NewSignal("")).Label("Note") // keeps what was typed
	})
})
```

Over a [store](data.md#stores) of a slice, the row's store is the
store's element, and its `Update` writes the item there. Signals in the
items of a `For` work too: keep the part that changes, as a to-do's
`Done`, in a signal of its own, and let the row bind it:

```go
type Todo struct {
	ID    int
	Title string
	Done  *ui.Signal[bool]
}

ui.For(todos, func(t *Todo) int { return t.ID }, func(t *Todo) {
	ui.Checkbox(t.Done, t.Title)
})
```

For long collections, [List](list.md), [Table](table.md),
[Tree](tree.md) and [Grid view](grid-view.md) make only the rows in view.

`ui.Dynamic` runs plain Go and makes its elements anew whenever what it
read changes, for a part of a view easier written with `if`, `switch` and
`for` than with `Show` and `For`:

```go
ui.Dynamic(func() {
	switch status.Get() {
	case "loading":
		ui.Text("Loading…")
	case "error":
		ui.Text("Could not load").Style(s.TextColor(s.Palette.Danger))
	default:
		ui.Text("Ready")
	}
})
```

Keep a `Dynamic` small: everything it made goes and is made again on
each change. *Every* signal its function reads is such a change, the
ones read only to make the elements inside too: a window's size read for
an `Enter` pose remakes the whole part on each resize, and what showed
plays its `Exit` beside the new copy. Read such values in bindings
(`s.Width(func() s.Length {...})`, `ui.Text(sig)`), or use
`ui.DynamicOn`, which follows only a key and makes its elements anew when
that changes:

```go
ui.DynamicOn(page.Get, func(p Page) {
	size := ui.Current().Size().Peek() // read once, remakes nothing
	switch p {
	case Home:
		homeView(size)
	case Settings:
		settingsView(size)
	}
})
```

Its function runs as a view's body does: a signal it reads with `Get`
is reported as read untracked in development, as it never makes the
elements anew. Read it with `Peek`, or bind it.

A key is the same as `==` tells. For a key `==` does not compare, as the
ids of the rows chosen, `ui.DynamicOnFunc` takes how to compare it:
`ui.DynamicOnFunc(selected.Get, detailsView, slices.Equal)`. A pointer is
the same only as itself:
a memo returning a new pointer to the same contents (a copy of the
model) keys a `DynamicOn` that makes everything it shows anew on each
update, though nothing changed, and its sizes, scroll offsets and `Enter`
poses start over with it. Key it by a value (an id, a page), or return
the same pointer while nothing changed. Development builds count each
remake where its `Dynamic` or `DynamicOn` was called: the inspector's
**Issues** list one that makes more than 100 nodes anew time after time,
and one whose key changed but prints the same, which a window with
developer tools logs once; a `ui.Tester`'s `Remakes()` returns them all,
for a test to budget ([testing](testing.md#work-budgets-and-untracked-reads)).

A pointer key may follow identity on purpose, as a pane's header keyed
by the pane's node beside another node that looks the same. Moving to a
node that looks like the last, once or back and forth among a few, is a
remake for a new key; only a key that goes to a new pointer printing as
the last three times in a row, as a memo's copy does on each update, is
reported as one that prints the same.

### Moving an element

`ReparentTo` moves an element, with what is inside it, to the end of
another parent, and `ReparentBefore` before one of that parent's
children. Nothing is made again: a text input keeps what was typed and
its selection, a scroll view its offset, a focused control the focus,
unless it moves into what is disabled or hidden.
The next frame lays it out and paints it where it now is:

```go
var left, right, logs ui.Element
ui.Row().Children(func() {
	left = ui.Column().Children(func() {
		logs = logPanel() // a filter field and a scrolled list
	})
	right = ui.Column()
})

ui.Button("Move to the right").OnClick(func() { logs.ReparentTo(right) })
```

Both report whether the element moved. A move stays in one window and
one layer, and within the part of the view that comes and goes as one:
an element can move inside a `For` row or a branch of a reactive `Show`
or `Dynamic`, but not out of it nor into another, as that part would
take it along when it goes. Make what moves outside them, and move it
between parents made outside them too. Containers that place their own
children, as a [Table](table.md), a [Form](form.md) or a
[List](list.md), keep them; such a container moves as a whole. A
[Toolbar](toolbar.md) takes controls in, before its overflow button,
and gives its look to what comes in and takes it off what leaves.

## Events and handlers

Handlers run what the user does: `OnClick`, `OnKey`, `OnHover`,
`OnFocus`, a text input's `OnSubmit`, and `ui.Shortcut` for keys anywhere
in the window:

```go
ui.Button("Delete").OnClick(func() { remove(selected.Peek()) })
ui.Shortcut(ui.Cmd, ui.KeyBackspace, func() { remove(selected.Peek()) })
```

A handler runs between frames, on the main thread. Its changes are
batched, and what they woke runs once before the next frame. A handler
does not follow what it reads, so it reads with `Get` or `Peek` alike.

Widgets that edit a value take its signal and write the user's edits to
it: `ui.TextInput(draft)`, `ui.Checkbox(done, "Done")`,
`ui.Slider(volume, 0, 1)`. To act as the value changes, follow the signal
with a binding or a `Watch`, not in a handler of the widget.

## Effects and cleanup

`ui.Watch` follows a value and acts when it changes, for as long as the
component that made it lasts: `compute` reads, tracked, and `apply` acts,
untracked, with the value and the one before. It is for what the interface
does outside itself, as saving or logging, and for setting a signal from
another, which `apply` may do; what an element shows is a binding instead:

```go
ui.Watch(draft.Get, func(text, _ string) {
	saveDraft(text)
})
```

`ui.Effect` reads and acts in one step, following everything it reads, for
work that reads as it goes. It does not write signals.

`ui.OnCleanup` runs a function when the component, the `Show` branch or
the `For` row being made goes: the place to stop what it started.
`ui.Untrack` reads signals inside a binding or an effect without following
them:

```go
ui.Effect(func() {
	q := query.Get()                                // followed
	limit := ui.Untrack(func() int { return max.Get() }) // read, not followed
	cancel := search(q, limit, results)
	ui.OnCleanup(cancel) // as the effect runs again, or the component goes
})
```

## Selection

When many rows each ask whether they are the one selected, a change of
selection would wake them all. `ui.NewSelector` wakes only the two rows
whose answer changed:

```go
selected := ui.NewSignal(0)
isSelected := ui.NewSelector(selected)
ui.For(rows, func(r Row) int { return r.ID }, func(r Row) {
	ui.Text(r.Name).Style(s.Dynamic(func() s.Attr {
		if isSelected.Is(r.ID) {
			return selectedRow
		}
		return plainRow
	})).OnClick(func() { selected.Set(r.ID) })
})
```

`ui.NewSet` does the same for several keys, as the rows chosen in a list
or the items open in a tree: `Has(k)` follows only whether `k` is in it.

## The window's services

The window's theme, clock, clipboard and toasts are methods of its
`*ui.Context`, which `ui.Current()` returns while the view is made and
while the window's handlers, effects and timers run:

```go
c := ui.Current()
ui.Button("Copy").OnClick(func() {
	c.WriteClipboard(link.Peek())
	c.Toast("Copied")
})
```

`c.After` runs a function on the window's clock, as a handler, and
returns its cancel; a [Tester](testing.md) runs it as its clock passes the
time:

```go
copied := ui.NewSignal(false)
ui.Button(func() string {
	if copied.Get() {
		return "Copied"
	}
	return "Copy"
}).OnClick(func() {
	copied.Set(true)
	c.After(2*time.Second, func() { copied.Set(false) })
})
```

## Change the state from other goroutines

Signals belong to the main thread. A goroutine takes the window's context
before it starts and changes signals through `Post`, which runs a function
on the main thread, as a handler:

```go
c := ui.Current()
items := ui.NewSignalFunc([]Item(nil), nil)
go func() {
	got, err := fetchItems()
	c.Post(func() {
		if err == nil {
			items.Set(got)
		}
	})
}()
```

Outside a view, `Window.Update` of package mygo does the same for a
window. A goroutine that streams many values posts each; what the posts
change runs before the next frame, so a burst of them paints once.

Reading is no safer than writing: `Get` in a goroutine makes what the main
thread runs at that moment follow the signal, and the app panics later, in
code that did nothing wrong. Take the value before the goroutine starts, or
read it in the `Post`:

```go
q := query.Get() // in the handler that starts it
go func() {
	got := search(q)
	c.Post(func() { results.Set(got) })
}()
```

Development builds log the line of a goroutine that reads or writes a
signal, and the [inspector](inspector.md)'s Issues list it; `mygo vet`
finds the ones it can see in the code.

## Development

`mygo dev` rebuilds and restarts the app as its files change, keeping the
windows' places; views start again as made. `mygo.KeepState` keeps the
app's own state across restarts. The
[inspector](inspector.md) shows the tree of elements, their styles, the
work each frame does, and signals read once. See
[Performance](performance.md) for what a change costs.
