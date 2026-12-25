# 数据、副作用和错误

<!-- preview data 220 -->

视图在主线程上读取信号，那里的工作必须保持快速，窗口才能及时响应。数据来自网络请求、数据库或文件时，**异步值**（`ui.NewAsync`）在 goroutine 上运行这项工作，在输入变化或组件移除时取消它，并把结果送回主线程，在那里像记忆值（memo）一样读取。

在异步值有值之前读取它的内容会等待：它不显示这个值的任何部分，首次加载时 **`ui.Loading`** 在原处显示占位内容。获取失败时，读取它的内容也随之失败，**`ui.Errored`** 显示这个错误。两者都是包住视图一部分的边界，就像 Solid 2 的 `<Loading>` 和 `<Errored>`。

本页还介绍普通 Go 值的 **store** 以及把新数据协调（reconcile）进去、**副作用**（首选 `ui.Watch`，以及 `ui.Effect`）、信号应在哪里写入、**`ui.Flush`**，以及**可写的记忆值**。

## 异步值

`ui.NewAsync` 接收两个函数：

- `source` **在主线程上以跟踪方式**运行，读取获取数据所依赖的输入，并把它们作为键返回。
- `fetch` **在它自己的 goroutine 上**运行，接收一个 `context.Context` 和这个键。

`source` 的值变化（`==`）或组件移除时，MyGo 会取消正在进行的获取，并丢弃它之后仍投递的结果。`fetch` panic 时，以一个保存调用栈的 `*ui.PanicError` 失败。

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

`*ui.Async[T]` 像记忆值一样读取：

- `Get() T` 读取值，并让正在运行的绑定、记忆值或副作用订阅它。**在第一个值到来之前**在那里读取，它会让读取者停下：读取它的记忆值也未就绪，绑定、`Watch`、`Effect`，或 `Show`、`For`、`Dynamic` 的条件会*保持*：什么也不应用，保留已显示的内容，值到来时再次运行。**获取失败之后**，`Get` 像 panic 一样让读取者失败（包括记忆值），直到它再次获取（键变化、`Refresh`，或 `Errored` 的 `reset`）：此时读取者像等待第一个值一样等待结果。
- `Peek() T` 读取当前的值而不订阅：第一个值之前是零值，获取失败期间是上一个值。

在任何绑定之外读取（例如在事件处理器中），`Get` 给出与 `Peek` 相同的值。

视图把值当作已经存在来读取，由外围的边界决定值未到时显示什么。

### 新的键和刷新

有了值之后，为**新键**进行的获取会一直提供之前的值，直到新值到来（stale-while-revalidate），这样用户选择另一项时，视图不会闪回占位内容。`ui.IsPending` 告诉你更新的答案正在路上：

```go
ui.Text("Updating…").Hidden(func() bool {
	return !ui.IsPending(func() { user.Get() })
})
```

`IsPending(fn)` 运行 `fn`（与周围代码一样被跟踪），报告它直接或通过记忆值读取的异步值是否正在为新键获取。首次加载时它为 false（那是 `Loading` 的事），`Refresh` 之后也为 false。

`ui.Refresh(a)` 用同一个键再问一次：这是一个安静的问题，保留当前值，也不会让 `IsPending` 变为 true。它属于事件处理器，例如“重新加载”按钮：

```go
ui.Button("Reload").OnClick(func() { ui.Refresh(user) })
```

### 不可比较的键和一次性获取

如果键是 `==` 无法比较的切片、映射或结构体，用 `ui.NewAsyncFunc` 并传入一个相等函数（或者传 `nil`，让 `source` 读取的内容每次变化都重新获取）：

```go
results := ui.NewAsyncFunc(tags.Get, searchByTags, slices.Equal)
```

不需要输入的获取把 `nil` 作为 `source` 传入：它在组件创建时运行一次，以及每次 `Refresh` 时运行。

```go
config := ui.NewAsync[struct{}, Config](nil, func(ctx context.Context, _ struct{}) (Config, error) {
	return loadConfig(ctx)
})
```

异步值与信号一样，在视图、`Show` 分支、`For` 行或 `Dynamic` 中创建；在窗口之外创建时，`NewAsync` 会 panic。

### 来自缓存或订阅的值

当缓存已经负责获取数据时，`ui.NewAsyncSource` 返回一个供读取的异步值和一个用来更新它的数据源。命中缓存时，在首次读取前调用 `Resolve`，`Loading` 就会在第一帧显示内容。

```go
name, source := ui.NewAsyncSource[string]()
if v, ok := cache.Lookup(id); ok {
	source.Resolve(v)
}
source.OnRetry(func() { cache.Refresh(id) })
ui.OnCleanup(cache.Subscribe(id, source.Resolve, source.Reject))
ui.Loading(func() { ui.Text("Loading…") }, func() { ui.Text(name) })
```

这里的 `Subscribe` 在主线程上送来更新，并返回一个取消订阅的函数。从其他 goroutine 更新时，请使用 `Context.Post`。缓存负责丢弃已被新请求取代的结果。

`source.SetPending()` 保留上一个值，并让 `IsPending` 返回 true，直到调用 `Resolve` 或 `Reject`。首次获得值之前或出错后，读取者会等待结果。`ui.Refresh(name)` 和 `Errored` 的 `reset` 都会调用 `OnRetry` 设置的函数。

## Loading

`ui.Loading(fallback, content)` 创建 `content`，在内容就绪之前在原处显示 `fallback`：直到其中每个在异步值的第一个值之前读取了它的绑定、监视、副作用和条件都有了值。内容只创建一次，并在后备内容后面保持存活、隐藏；它等待的最后一个值到来时显示出来。

内容显示过一次之后，`Loading` 不会再显示后备内容。为新键进行的获取保留之前的值（由 `IsPending` 告知）；之后创建的、读取未就绪异步值的部分，在值就绪之前保留它已显示的内容。若要让那部分有自己的占位内容，就在它外面再套一个 `Loading`。

外面没有 `Loading` 时，读取未就绪异步值的内容同样会等待，不显示这个值的任何部分。

## 错误

`ui.Errored(fallback, content)` 创建 `content`，并在其中有内容失败时在原处显示 `fallback`：

- 创建内容的元素时 panic，
- 其中创建的绑定、记忆值、副作用或监视 panic，无论嵌套多深（`Show` 分支、`For` 行、子组件中），
- 它们读取了一个获取失败的异步值。

`fallback` 接收这个错误（panic 时是一个 `*ui.PanicError`，保存恢复得到的 `Value` 和 `Stack`；如果 `Value` 是 `error`，可以解包得到它；异步值则是获取返回的错误）和一个 `reset` 函数。

内容在后备内容后面保持隐藏和存活，当失败的部分再次运行且不再失败时**自行重新显示**：绑定 panic 时依赖的信号发生了变化，或者异步值再次获取（键变化，或 `Refresh`）。失败的异步值再次获取时，会像第一个值一样被等待：后备内容消失，内容重新显示，在结果到来之前由它的 `Loading` 显示加载状态；如果这次获取也失败，后备内容会再次出现。`reset`（用于“重试”按钮）手动重试：失败的部分再次运行，它读取的异步值重新获取。创建内容的元素时 panic 的情况没有任何东西会自动重新运行，此时 `reset` 会重新创建它们。边界之外的元素照常运行，不受影响。

边界可以嵌套：最内层的边界接住失败，后备内容自身的 panic 会交给外围的边界。没有边界接住的失败照常作为 panic 继续传播。

### `Errored` 不捕获什么

`Errored` 接住响应式图（创建视图、记忆值、副作用、监视和绑定）的失败，这些由 MyGo 按自己的时机运行。它**不**接住以下位置的 panic：

- 事件处理器（`OnClick`、`OnKey`、`OnPointer`、`OnSubmit`……），
- `Draw` 和 `Measure` 函数，
- `Context.After` 和 `Context.Post` 运行的函数。

这些在你的代码要求时运行，可以自己恢复。

## Store

来自服务器、文件或数据库的数据是普通的 Go 值：一个结构体，一个记录的切片。**store** 持有这样的值，让视图逐部分地跟随它，就像 Solid 2 的 store 一样。它的 `Update` 把值当作草稿原地编辑，之后**比较数据**：视图读取的部分与它们上次显示的内容比较，只有变化了的部分才唤醒它们的读取者。视图从不比较；它们仍然只运行一次。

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

- **`Update(fn)`** 把值交给 `fn` 编辑，并像处理器的写入一样，一次性唤醒变化的内容。`Set(v)` 替换整个值。在写信号的地方写 store：处理器和 `Watch` 的 apply 中。
- **`Field(fn)`** 返回值的一部分的 store：一个字段、一个元素，或指针指向的值。它的读取者只跟随这一部分，它的 `Update` 把这一部分写回 store。接收模型一部分的组件，接收它的 `Field`。
- **`Select(fn)`** 返回 `fn` 从值派生出的内容的记忆值，只有它变化时才唤醒读取者（`==` 不能比较的值用 `SelectFunc`）。`Get` 读取整个值并跟随；`Peek` 读取一次。
- **在切片的 store 上用 `ui.ForStore`**，只要键不变就保留每一行，并把条目的 store 交给它。`Update` 改变一个条目时，它所在行的 store 唤醒读取了变化部分的绑定，行的其他部分都不运行。行自己的 `Update` 写入它的条目。（在 `st.Get` 上用 `ui.For` 把条目作为值显示，条目变化时重新创建它的行。）

### 零值

零值的 `ui.Store` 和零值的 `ui.Signal` 可以直接使用，持有零值，就像 `sync.Mutex` 一样。应用通过指针持有的模型可以把它们作为字段，测试中的结构体字面量（`&App{}`）就是一个可用的模型，既不需要构造函数，也不需要在首次使用时创建它们的访问器：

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

零值 `Signal` 的每次 `Set` 都会唤醒它的读取者，与 `NewSignalFunc(v, nil)` 相同，值相等也一样：`Set` 相等的值时什么也不唤醒的，是 `NewSignal` 创建的信号，它用 `==` 比较（在每个信号的 `Set` 中比较会让每个应用都变大）。零值 `Store` 比较各部分的方式与 `NewStore` 创建的 store 相同。读取零值 store 不会向它写入任何东西；它的第一次 `Update` 或 `Field` 确定它的类型如何比较，与所有写入一样在 UI 的 goroutine 上进行。读取者和部分链接到 store 或信号的地址，所以两者在使用后都不能复制（`go vet` 会报告对 store 的复制，就像对 mutex 的复制）。通过指针持有包含它们的结构体。

### 筛选、限制数量和排序的行

在 store 切片的函数（筛选它的 `func() []Todo`）上用 `ui.ForStore`，每一行得到的是条目的只读副本，副本随列表变化，所以处理器必须按键找到条目，再通过 store 写入。`ui.Pick` 让行保持可写：它接受一个切片的 store，以及一个按显示顺序返回要显示的条目索引的函数，每一行的 store 就是该条目在 store 中自己的 store：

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

store 变化时，这个函数再次运行；它读取的信号和记忆值（上面的 `filter`）变化时也是如此，就像 `Watch` 的 compute 跟随它们一样。它只读取。选出的键保持原有顺序时，每一行的 store 比较它的条目，只唤醒变化的内容；否则像 `ForStore` 的行一样重新放置各行，保留键仍在的行。行自己的 `Update` 把它的条目移出选出的范围时（上面的 `Done`），会移除这一行。改变条目的 `Update` 会在整个切片上运行这个函数，所以这里一行的 `Update` 代价是 O(条目数)，而不是直接用在 store 上时的 O(1)。超出范围的索引被略去；键相同的条目，最先选出的那个生效。

一部分如何判断自己变化了，取决于它的类型。不包含指针、切片、map、接口、通道或函数的类型（如上面的 `Todo`）用 `==` 比较（指向这种类型的指针按它指向的值比较），因此读取它在变化之前不花任何代价。其他部分（如模型本身）在每次到达它们的 `Update` 时都可能已经变化：它们的读取者会运行，而它们的 `Select` 只在值变化时才唤醒。通过行的 store 的 `Select` 读取行，而不是通过整个模型的，这样一行的变化只运行这一行的绑定。

包含函数、切片或 map 的类型（例如提示条，它的按钮运行函数）可以用 `Equal` 方法自己说明何时变化，就像 `time.Time` 那样。store 中这种类型的部分，以及在它的列表上用 `ForStore` 得到的每一行，于是都用 `Equal` 比较，不再在每次 `Update` 时都算作已变化，因此改变一个条目的 `Update` 只运行那一行的绑定：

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

方法是 `func (T) Equal(T) bool`（也可以定义在 `*T` 上），`T` 不能是指针：指针的 store 仍按原来的方式比较。`For`、`List`、`Table`、`Tree` 和 `GridView` 也用同一个方法判断同一键下的条目是否变化。`Equal` 忽略的内容仍会到达 store：行的 store 给出条目当前的样子，包括它的新函数，但不会为这些函数唤醒任何东西。`Equal` 把值与上次通知的值的浅拷贝比较，浅拷贝与它共享切片和 map，所以 `Update` 改变 `Equal` 读取的切片时，要替换这个切片（`t.Buttons = append(t.Buttons[:len(t.Buttons):len(t.Buttons)], b)`），而不是原地写入它的元素：那样的写入 `Equal` 在两边都会看到。

### 协调新数据

服务器再次发来整个列表时，用 `ui.Reconcile` 把它放进 store，按键协调，就像 Solid 2 中的 `reconcile(value, key)`：键仍在的条目保留它们的身份，只在不同处取新值，因此未变条目的行不会被唤醒，新键创建行，消失的键移除它们的行：

```go
st.Update(func(m *Model) { ui.Reconcile(&m.Todos, fresh, todoID) })
```

指针条目仍是原来的指针，新值复制进去，这样以指针本身为键的 `ForStore` 也能保留它的行。`ui.ReconcileByIndex` 改为按位置匹配条目，就像 `reconcile(value, null)`：用于形状固定、原地变化的数据，如仪表盘的数据。

### 出错的读取和写入

在组件主体中读取的 `Get` 和 `Select` 只读取一次，会像在那里读取的信号一样被报告（见[视图](views.md#读取一次还是跟随)）。Go 没有能拒绝写入的代理，因此 `Get` 或 `Peek` 交出的切片可能在 `Update` 之外被写入，而且不会通知任何东西。开发构建和 `Tester` 在每次 `Update` 开始时检查视图读取的部分是否与它们上次显示的一致：在 `Update` 之外变化的部分会连同那次 `Update` 的位置一起记录，[检查器](inspector.md)把它列出，`Tester.StoreWrites` 返回它。条目已经移除的行的 `Update` 什么也不做。

## 副作用，以及信号在哪里写入

`ui.Watch(compute, apply)` 是首选的副作用。它分两步运行：

1. `compute` **以跟踪方式**运行并返回一个值；它只读取。
2. `apply(v, prev)` **以不跟踪的方式**立即运行（`prev` 为零值），之后每当 `compute` 的值变化（`==`）时运行。它可以像事件处理器一样写入信号。

```go
ui.Watch(selectedID.Get, func(id, prev string) {
	// Untracked: reading other signals here does not run the watch again.
	status.Set("Selected " + id)
})
```

`compute` 读取未就绪的异步值时，`apply` 不运行：值到来后它才运行。`apply` 中创建的内容（`ui.OnCleanup`、记忆值、副作用）属于这次监视：在 `apply` 再次运行之前以及组件移除时销毁，`compute` 返回相等的值时保留。两者运行时窗口的 `ui.Current()` 都处于活动状态。对于 `==` 无法比较的值，用 `ui.WatchFunc(compute, apply, equal)`；`equal` 为 `nil` 时，每次 `compute` 运行都会运行 `apply`。

**同时跟随多个值。** 如果 `apply` 只需要知道几个值中有一个变了（列表、悬停状态或窗口焦点变化后重新启动计时器），就在 `compute` 中读取全部这些值，返回 `struct{}` 并让 `equal` 为 `nil`，不必为它们的值定义一个可比较的结构体：

```go
ui.WatchFunc(func() struct{} {
	keys.Get()   // a Select of the store
	hover.Get()  // a signal
	active.Get() // c.WindowActive()
	return struct{}{}
}, func(struct{}, struct{}) { restartClock() }, nil)
```

`compute` 只在它读取的内容变化后再次运行：信号在 `Set` 相等的值时不唤醒任何东西，记忆值和 `Select` 算出相同的值也不唤醒，所以 `apply` 运行的次数与使用结构体时相同，每批变化一次。在那里读取 store 的 `Select` 或记忆值，而不是它的 `Get`：类型无法用 `==` 比较的 store 每次 `Update` 都会唤醒。`apply` 需要这些值时，从 `compute` 返回它们（一个结构体，或一个值），并使用 `ui.Watch`。

`ui.Effect(fn)` 在一步之中读取并行动，它读取的每个信号都会让它订阅：用于边读边做的工作，例如把一个值画到窗口之外的某处。它不可以写入信号；读取未就绪的异步值时，它在那里停下（只完成了一部分），值到来时再次运行。

**计算只跟随它上一次运行读取的内容。** `Watch` 的 compute、`Effect`、记忆值或绑定，只有在上一次运行读取过的信号或记忆值变化时才会再次运行。它读取的普通 Go 值不会被跟随，所以在读取任何信号之前因这样的值而返回的 compute，可能最终什么也不依赖：

```go
dragging := false // a plain value, set by a pointer handler
ui.Watch(func() ui.Point {
	if !dragging {
		return ui.Point{} // the first run returns here: it read no signal
	}
	return pos.Get()
}, func(p, _ ui.Point) { fling(p) }) // runs once, and never again
```

它的第一次运行什么也没读，所以之后再也没有东西会让它运行，即使 `dragging` 变为 true、`pos` 在变化也不会。先读取它要跟随的信号（先 `p := pos.Get()`，再做判断），或者把这个普通值放进信号（`dragging := ui.NewSignal(false)`），compute 就会跟随它。1.0 之前，视图每帧都运行，会再次读取这样的值；1.0 中没有东西会这样做。第一次运行没有读取任何信号的 `Watch` 或 `Effect` 会在开发时报告：日志和检查器的 **Issues** 给出它的创建位置，`ui.Tester` 的 `StaticEffects()` 返回这些位置，`mygo vet` 会标出上面这种简单形式（在任何读取之前，对一个代码中会被赋值的捕获变量做 `if` 判断并返回）。元素属性的绑定不会报告：取决于元素创建时就固定下来的值的样式（`if header { … }`）是常量的函数，没有问题。什么也不读的记忆值是一个常量，也不会报告。

**信号在事件处理器和 `Watch` 的 apply 中写入。** 在组件主体、`Effect`、记忆值或绑定中写入是一个错误，开发时由响应式图报告：检查器会列出它（每个位置一次），`ui.Tester` 的 `OwnedWrites()` 返回每次发生的位置，`mygo vet` 会找出它在代码中能看到的那些。`ui.Untrack` 并不能让这样的写入变得合理。应该：

- 在创建信号时就给它值（`ui.NewSignal(v)`），
- 用 `ui.NewMemo` 派生这个值，
- 或者在事件处理器或 `Watch` 的 apply 中写入。

由内部机制与其自身状态保持同步的信号（例如映射自身模型的部件）可以选择加入：`ui.NewSignal(v).OwnedWrite()` 返回这个信号，之后对它的写入不再报告。

### `ui.Flush`

事件处理器的写入在它返回时一起生效：被它们唤醒的副作用、监视和绑定只运行一次。如果处理器中接下来的代码需要它们已经生效，例如聚焦一个刚因写入而由 `Show` 创建的元素，调用 `ui.Flush()`：

```go
ui.Button("Rename").OnClick(func() {
	editing.Set(true)
	ui.Flush() // the Show below makes the field now
	field.Focus()
})
```

## 可写的记忆值

`ui.Memo` 从信号派生出一个值，它读取的内容变化时重新计算。在记忆值上调用 `Set` 会给它一个本地覆盖值，直到它的某个来源再次变化，这时它又从来源重新计算。

这适合由上游数据初始化、但用户可以编辑的状态，例如切换文稿时重置的标题草稿，或新列表到来时重置的选择：

```go
docTitle := ui.NewSignal("Untitled")
draft := ui.NewMemo(func() string { return docTitle.Get() })

// The user edits the draft:
draft.Set("Quarterly Report")

// Switching documents resets draft to the new document's title:
docTitle.Set("Roadmap")
```

## 测试异步值

异步值通过 `ui.Current().Post` 投递结果，由 `Tester.Frame` 运行。用通道驱动一个假的 `fetch`，测试就不必按挂钟时间等待：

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

## 与 Solid 2 的对应

MyGo 的响应式核心遵循 SolidJS 2 的设计。对应关系如下：

| Solid 2 | MyGo |
| --- | --- |
| `createSignal` | `ui.NewSignal`、`ui.NewSignalFunc` |
| `createMemo`（同步） | `ui.NewMemo`、`ui.NewMemoFunc`；`Set` 即 Solid 2 的可写记忆值 |
| 返回 promise 的 `createMemo` | `ui.NewAsync(source, fetch)`：键和获取是两个函数，因为 Go 没有可以跟踪的 promise |
| `NotReadyError` 的传播 | 在第一个值之前读取 `Async`：记忆值未就绪，副作用和绑定保持 |
| `<Loading>` | `ui.Loading`（与 Solid 2 一样只管首次加载） |
| `<Errored>` | `ui.Errored`：自行恢复，`reset` 重试 |
| `isPending(fn)` | `ui.IsPending(fn)` |
| `refresh(x)` | `ui.Refresh(a)` |
| `createEffect(compute, apply)` | `ui.Watch`、`ui.WatchFunc` |
| `createTrackedEffect` | `ui.Effect` |
| `flush()`（写入是批量的） | `ui.Flush()` |
| 报告在拥有作用域中的写入、`ownedWrite` | 开发时报告；`Signal.OwnedWrite()` |
| `createStore` 及其草稿优先的 setter | `ui.NewStore`、`Store.Update`（`Set` 替换） |
| 读取 `store.a.b` | `Store.Select`、`Store.Field`（一部分自己的 store）、`Get` |
| `reconcile(value, key)`、`reconcile(value, null)` | `ui.Reconcile`、`ui.ReconcileByIndex` |
| 把条目作为访问器传入的 `<For keyed={fn}>` | `ui.ForStore`，它的行接受 `*ui.Store[T]` |
| `STORE_WRITE_OUTSIDE_SETTER` | 开发时在下一次 `Update` 开始时报告；`Tester.StoreWrites` |
| `onCleanup`、`untrack` | `ui.OnCleanup`、`ui.Untrack` |
