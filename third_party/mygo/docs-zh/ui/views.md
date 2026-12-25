# 视图

视图是一个创建元素的 Go 函数。它在窗口打开时**只运行一次**，创建的元素与窗口同在。之后的变化都绑定到信号上：信号变化时，读取它的属性重新运行并设置各自的元素，MyGo 只布局和绘制它们改变的部分。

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

用 `ui.View` 把视图交给窗口：

```go
mygo.NewWindow(mygo.WindowOptions{Title: "To-dos", Content: ui.View(todos)})
```

一个 `Content` 可以服务多个窗口；视图为每个窗口各运行一次，因此每个窗口有自己的元素，视图创建信号时也有自己的信号。在视图之外创建的信号，如应用模型的字段，由读取它们的所有窗口共享。

这些指南中的示例都是 `todos` 这类组件的一部分。示例调用了未声明的函数时，如 `save()`，它属于你的应用。

## 元素

`ui.Box`、`ui.Column`、`ui.Row`、`ui.Text` 和每个控件都会创建一个元素，并把它放进当前的父元素：正在运行其 `Children` 函数的元素，或视图开始时窗口的根元素。`Children` 立即运行它的函数，且只运行一次，并把创建的元素加在元素已有的内容之后：调用两次时，第二次的元素跟在第一次的后面；在自带内容的控件上（如 `ui.Button("Save")`），它们跟在标签之后（要完全自己创建按钮的内容，就给它一个空标签）：

```go
ui.Row().Style(s.Gap(8)).Children(func() {
	ui.Text("Name")
	ui.TextInput(name)
})
```

组件就是任何创建元素的函数，在元素应该出现的位置调用。它通过参数接收所需的东西，不需要上下文：

```go
func field(label string, value *ui.Signal[string]) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.TextInput(value).Label(label)
	})
}
```

在视图之外创建元素，如在 goroutine 或事件处理器中，会 panic 并说明应该怎么做：元素由视图、`Children`、`Show`、`For` 和 `Dynamic` 创建。

构造函数返回的 `ui.Element` 与元素同在。把它保存在变量中，或用 `Ref` 保存，就可以在处理器中访问该元素：

```go
var input ui.Element
ui.TextInput(query).Ref(&input)
ui.Button("Search").OnClick(func() { input.Focus() })
```

元素消失后，它的方法不再起作用。

## 状态

状态就是信号。`ui.NewSignal` 创建一个持有值的信号；`Get` 读取它，`Set` 和 `Update` 更改它，`Peek` 读取它但不跟随：

```go
count := ui.NewSignal(0)
count.Set(5)
count.Update(func(n int) int { return n + 1 })
```

按 `==` 比较不改变值的 `Set` 不会唤醒任何东西。切片、map 以及包含它们的结构体不能用 `==` 比较：用 `ui.NewSignalFunc` 创建它们的信号，它接受比较两个值的函数，传入 nil 则每次 `Set` 都唤醒读取者：

```go
tags := ui.NewSignalFunc([]string{"go"}, slices.Equal)
```

组件创建的信号与组件同在。比组件存在更久、或由多个组件共享的状态，放在应用模型的信号中，只创建一次，再传给显示它们的组件：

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

普通 Go 值形式的状态，例如结构体、记录的切片，或整个替换的服务器回复，放在 **store** 中。`Update` 把值当作草稿（draft）来编辑，之后 store 只唤醒变化部分的读取者；`Select` 像 memo 一样从中派生一个值：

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

store 如何判断什么变化了，以及 `ui.ForStore` 如何在 store 上保留它的行，见 [Store](data.md#store)。

`ui.NewMemo` 从信号派生一个值，并保留到这些信号变化为止。它在第一次读取时计算，memo 的读取者只在它的值变化时才被唤醒：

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

写入会一起生效：事件处理器的写入唤醒的内容在处理器返回时运行一次；如果处理器后面的代码需要它们已经生效，`ui.Flush()` 会提前应用。信号在处理器和 `Watch` 的 apply 中写入，而不是在创建视图时或 `Effect` 中（见[数据](data.md#副作用以及信号在哪里写入)）。

## 绑定

属性接受一个值，或给出值的信号、memo 或函数。值只设置一次属性；其他几种会创建一个**绑定**（binding），它读取它们、设置属性，并在读取的内容变化时重新运行：

```go
ui.Text("Inbox")                     // set once
ui.Text(title)                       // follows the signal title
ui.Text(func() string {              // follows count
	return fmt.Sprintf("%d unread", count.Get())
})
ui.Textf("%d unread", count)         // the same, without a closure
ui.Button("Send").Disabled(func() bool { return draft.Get() == "" })
```

绑定只跟随它上次运行时读取过的信号，因此根据 `c` 读取 `a` 或 `b` 的函数，跟随它实际读取的那一个。其中某个信号变化时，绑定重新运行，并把新值与上次的值比较：值不变就什么都不改；值变了则只标记它影响的部分，如重新塑形一段文本或重新绘制一个元素。

样式也以同样的方式绑定：属性接受一个值或给出它的函数，每个一个绑定，因此颜色变化只会重绘；`s.Dynamic` 由再次运行的 Go 给出属性：

```go
ui.Box().Style(s.Dynamic(func() s.Attr {
	if online.Get() {
		return s.Of(dot, s.Background(s.Palette.Success))
	}
	return dot
}))
```

## 读取一次，还是跟随

视图自身的代码只运行一次，因此在视图主体中、属性的函数之外读取的信号只会被读取**一次**：

```go
ui.Text(fmt.Sprintf("%d items", count.Get())) // wrong: never changes
ui.Textf("%d items", count)                   // follows count
```

开发构建会记录这类读取及其发生的位置，[检查器](inspector.md)把它们列为问题，[`Tester.Untracked`](testing.md) 返回它们，从而让测试因此失败。`Peek` 有意地只读取一次信号，不会被报告，如处理器读取它要操作的状态时那样。

`Get` 只让正在运行的订阅者订阅：绑定、记忆值或 effect，或 `Watch` 的 compute。在其他地方（处理器、`Watch` 的 apply、goroutine 的 `Post`、测试），它读取当下的值，也不会被报告。因此应用模型的访问器只用 `Get` 读取一次，供所有调用者使用，而不必写成一对孪生函数，一个跟随、一个 peek：

```go
// statusOf is machine name's status: followed where a memo or binding
// calls it, read once in a handler, a Watch's apply or a test.
func (a *App) statusOf(name string) string { return a.machines.Get()[name].Status }

label := ui.NewMemo(func() string { return name + ": " + a.statusOf(name) }) // follows
ui.Button("Check").OnClick(func() { check(name, a.statusOf(name)) })         // reads now
```

在组件主体中调用它时，它只读取一次并被报告，这正是报告的用途：改为绑定它（`ui.Text(func() string { return a.statusOf(name) })`），或在那个位置用 `Peek` 或 `ui.Untrack` 表明只读取一次。MyGo 不导出当前是否在追踪：一个在无人追踪时改用 peek 的访问器，会在主体中只读取一次而不被报告。

## 会变化的结构

视图中普通的 `if` 或 `for` 只运行一次。随信号变化的结构由 `ui.Show`、`ui.For` 和 `ui.Dynamic` 创建，它们把元素放在调用它们的位置，并让元素保持最新。

`ui.Show` 在条件成立时创建一个分支，不成立时创建另一个分支（如果给出）。分支的元素在分支显示时创建，隐藏时移除：

```go
ui.Show(loggedIn, func() {
	ui.Textf("Signed in as %s", user)
}, func() {
	ui.Button("Sign in").OnClick(signIn)
})
```

`ui.For` 为每个条目创建一行元素，以条目的一个函数作为键。条目变化时，保留下来的键对应的行会被保留并移动，消失的键对应的行会被移除，只为新键创建行：

```go
ui.For(files, func(f File) string { return f.Path }, func(f File) {
	ui.Row().Style(fileRow).Children(func() {
		ui.Icon(f.Icon)
		ui.Text(f.Name)
	})
})
```

行接受的是条目的值，因此键不变而条目变了的行会重新创建：非指针类型有 `Equal` 方法时（`func (T) Equal(T) bool`，也可以定义在 `*T` 上，与 [store](data.md#store) 相同）按 `Equal` 判断是否变化，否则按 `==`，`==` 不能比较的条目（如包含切片的结构体）用 `reflect.DeepEqual`，因此与之前相等的条目保留它的行。**`ui.ForStore`** 则保留行：它的行接受条目的 **store**，就像 Solid 2 中带键函数的 `For` 把条目作为访问器（accessor）传入一样，只要键不变就跟随各自的条目。只运行读取了变化部分的绑定，行内的焦点、光标或滚动位置也保持不变。`Select` 读取条目的一部分：

```go
ui.ForStore(todos, func(t Todo) int { return t.ID }, func(t *ui.Store[Todo]) {
	ui.Row().Children(func() {
		ui.Text(t.Select(func(t *Todo) string { return t.Title }))
		ui.TextInput(ui.NewSignal("")).Label("Note") // keeps what was typed
	})
})
```

在切片的 [store](data.md#store) 上，行的 store 就是 store 中的元素，它的 `Update` 把条目写回那里。`For` 的条目中的信号也可用：把会变的部分（如待办事项的 `Done`）放在单独的信号中，再让行绑定它：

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

对于长集合，[列表](list.md)、[表格](table.md)、[树](tree.md)和[网格视图](grid-view.md)只创建视口中的行。

`ui.Dynamic` 运行普通的 Go 代码，并在它读取的内容变化时重新创建其元素，用于用 `if`、`switch` 和 `for` 比用 `Show` 和 `For` 更容易写的视图部分：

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

让 `Dynamic` 保持精简：每次变化时，它创建的一切都会被移除并重新创建。它的函数读取的*每个*信号都算作变化，包括只为创建内部元素而读取的信号：为 `Enter` 姿态读取窗口大小，会在每次调整窗口大小时重建整个部分，而原先显示的内容会在新副本旁播放它的 `Exit`。在绑定中读取这类值（`s.Width(func() s.Length {...})`、`ui.Text(sig)`），或者使用 `ui.DynamicOn`，它只跟随一个键，并在键变化时重新创建其元素：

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

它的函数像视图主体一样运行：在开发构建中，它用 `Get` 读取的信号会被报告为未跟踪的读取，因为这种读取永远不会重新创建元素。用 `Peek` 读取它，或者绑定它。

## 事件和处理器

处理器执行用户所做的操作：`OnClick`、`OnKey`、`OnHover`、`OnFocus`、文本输入的 `OnSubmit`，以及用于窗口内任意位置按键的 `ui.Shortcut`：

```go
ui.Button("Delete").OnClick(func() { remove(selected.Peek()) })
ui.Shortcut(ui.Cmd, ui.KeyBackspace, func() { remove(selected.Peek()) })
```

处理器在帧与帧之间于主线程上运行。它的更改是批量的，被唤醒的内容在下一帧之前运行一次。处理器不跟随它读取的内容，因此用 `Get` 或 `Peek` 读取都一样。

编辑值的控件接受值的信号，并把用户的编辑写入其中：`ui.TextInput(draft)`、`ui.Checkbox(done, "Done")`、`ui.Slider(volume, 0, 1)`。要在值变化时执行操作，用绑定或 `Watch` 跟随信号，而不是在控件的处理器中。

## Effect 和清理

`ui.Watch` 跟随一个值，并在它变化时执行操作，持续到创建它的组件消失为止：`compute` 以跟踪方式读取，`apply` 以不跟踪的方式行动，接收新值和之前的值。它用于界面对外部所做的事，如保存或记录日志，以及根据一个信号设置另一个信号（`apply` 可以这样做）；元素显示什么则应该用绑定：

```go
ui.Watch(draft.Get, func(text, _ string) {
	saveDraft(text)
})
```

`ui.Effect` 在一步之中读取并行动，跟随它读取的一切，用于边读边做的工作。它不写入信号。

`ui.OnCleanup` 在正在创建的组件、`Show` 分支或 `For` 行消失时运行一个函数：这里适合停止它启动的工作。`ui.Untrack` 在绑定或 effect 中读取信号，但不跟随它们：

```go
ui.Effect(func() {
	q := query.Get()                                // followed
	limit := ui.Untrack(func() int { return max.Get() }) // read, not followed
	cancel := search(q, limit, results)
	ui.OnCleanup(cancel) // as the effect runs again, or the component goes
})
```

## 选择

当许多行都在询问自己是否被选中时，选择的变化会唤醒所有行。`ui.NewSelector` 只唤醒答案发生变化的两行：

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

`ui.NewSet` 为多个键做同样的事，如列表中选中的行或树中展开的条目：`Has(k)` 只跟随 `k` 是否在集合中。

## 窗口的服务

窗口的主题、时钟、剪贴板和 toast 是其 `*ui.Context` 的方法；在创建视图期间，以及窗口的处理器、effect 和定时器运行期间，`ui.Current()` 返回这个上下文：

```go
c := ui.Current()
ui.Button("Copy").OnClick(func() {
	c.WriteClipboard(link.Peek())
	c.Toast("Copied")
})
```

`c.After` 按窗口的时钟像处理器一样运行一个函数，并返回取消它的函数；[Tester](testing.md) 在其时钟走过该时间时运行它：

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

## 从其他 goroutine 更改状态

信号属于主线程。goroutine 在启动前取得窗口的上下文，并通过 `Post` 更改信号；`Post` 像处理器一样在主线程上运行一个函数：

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

在视图之外，mygo 包的 `Window.Update` 为窗口做同样的事。流式产生许多值的 goroutine 逐个投递它们；投递所做的更改在下一帧之前运行，因此一连串投递只绘制一次。

## 开发

`mygo dev` 在文件变化时重新构建并重启应用，同时保留窗口的位置、滚动位置、路由器的页面（包括布局的 `Route.View` 中的页面），以及视图创建的信号的值：同一个函数在同一个元素中创建的信号会恢复原来的值，前提是它的类型没有变；超过 64 KB 的值（例如数千个样本）则从创建时的值开始。`mygo.KeepState` 保留应用自己的状态。[检查器](inspector.md)显示元素树、元素的样式、每帧所做的工作，以及只读取了一次的信号。一次变化的开销见[性能](performance.md)。
