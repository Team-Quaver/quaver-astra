# 页面与导航

`ui.Router` 保存一个窗口（或窗口一部分）的页面历史记录，就像浏览器为标签页所做的那样。页面是 `/notes/42` 这样的路径，`Router.View` 用模式匹配它：模式中的 `{name}` 捕获一个路径段，`{name...}` 捕获其余部分。

在应用的状态中创建一次路由器，并在视图中挂载它。传给 `Router.View` 的函数在每个页面首次显示时**只运行一次**，创建该页面保留的元素：

```go
type notesApp struct {
	router *ui.Router
}

func main() {
	app := &notesApp{router: ui.NewRouter("/notes")}
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{Title: "Notes", Content: ui.View(app.view)})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func (app *notesApp) view() {
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
		app.sidebar()
		app.router.View(func(r *ui.Route) {
			switch {
			case r.Match("/notes"):
				r.Title("Notes")
				app.notes()
			case r.Match("/notes/{id}"):
				r.Title("Note")
				app.note(r.Param("id"))
			case r.Match("/files/{path...}"):
				app.files(r.Param("path"))
			default:
				ui.Text("Not found")
			}
		})
	})
}
```

`r.Title` 接收字符串，或给出字符串的信号、记忆值或函数。想为页面设置样式时，`r.Page()` 返回页面的列元素。

## 前往页面

- `Push(target)` 在当前条目之后导航到新页面（丢弃前进的历史记录）。相对路径的解析方式与网页链接相同（`Push("?tab=info")`、`Push("edit")`、`Push("../")`）。
- `Replace(target)` 替换当前历史条目，不添加新条目。
- `Back()`、`Forward()` 和 `Go(n)` 在历史记录中移动。
- 目标为路径的 [`ui.Link`](link.md) 在其外围的路由器中导航：`ui.Link("Open note", "/notes/42")`。

路由器的读取方法 `Path()`、`Location()`、`Query(name)`、`Title()`、`CanGoBack()` 和 `CanGoForward()` 在绑定或副作用中读取时会像信号一样被跟踪。用一个信号和两个副作用让 [`ui.Sidebar`](sidebar.md) 与路由器同步：

```go
func (app *notesApp) sidebar() {
	page := ui.NewSignal(ui.Untrack(app.router.Path))
	ui.Effect(func() { page.Set(app.router.Path()) })
	ui.Effect(func() {
		if p := page.Get(); p != "" && p != ui.Untrack(app.router.Path) {
			app.router.Push(p)
		}
	})
	ui.Sidebar(page, func() {
		ui.SidebarItem("/notes", nil, "Notes")
		ui.SidebarItem("/files", nil, "Files")
	}).Style(s.Width(220))
}
```

在主线程上修改路由器；在其他 goroutine 中（例如处理深度链接时），调用 `c.Post` 或 `win.Update`。

## 后退与前进

用户可以这样后退和前进：

- macOS 上的 `Cmd+[` 和 `Cmd+]`，Linux 和 Windows 上的 `Alt+Left` 和 `Alt+Right`。
- 鼠标的后退和前进键，以及键盘的导航键（`ui.KeyBack`、`ui.KeyForward`）。
- `ui.BackButton(app.router)` 和 `ui.ForwardButton(app.router)`，它们在 `CanGoBack` 或 `CanGoForward` 为 false 时自动禁用，右键菜单列出可以后退或前进到的页面（见[后退和前进按钮](history-buttons.md)）。

在[从右到左](right-to-left.md)的界面中，`Alt+Right` 后退，`Alt+Left` 前进。

## 页面过渡

`Router.Transition` 选择页面如何相互替换：

- `ui.PageAuto`（默认值）在深入时让页面从右侧滑入，例如从 `/notes` 到 `/notes/42`，后退时向右侧滑出，下方的页面朝相反方向稍稍移动；平级的页面，例如从 `/notes` 到 `/settings`，则淡入。在从右到左的界面中，滑动方向镜像。
- `ui.PageFade` 让页面淡入。
- `ui.PageNone` 立即显示页面。
- `ui.PageMatch` 让离开的页面淡出，同时进入的页面淡入，进入页面中带 `Transition.Match` 的元素从离开页面中带相同键的元素所在处移过来（见[过渡](transitions.md#共享元素match)）。

设置了 `Router.Animation` 时，它决定页面如何移动：默认情况下，滑动时在 250 ms 内缓出，淡入时为 150 ms，相互淡化时为 300 ms。桌面要求减少动效时，页面只淡入淡出；`c.DisableAnimations()` 让下一个页面立即显示。页面离开期间，它不接收单击和焦点。在测试中，在新页面中单击之前，先把时钟推进到过渡之后（`tt.Advance(time.Second)`），或者使用 `PageNone`。

## 浏览器历史记录

在浏览器中（`mygo dev -web`、`mygo build -platform web`），窗口挂载的第一个路由器会在 URL 的片段（`#/notes/42`）中跟随标签页的历史记录：它的页面是标签页历史记录的条目，因此浏览器的后退和前进按钮以及重新加载都会前往这些页面，指向某个片段的链接会打开对应的页面。

## 布局

在 `Router.View` 之外构建的任何东西（例如侧边栏或工具栏）在页面变化时保持挂载。对于一组路由共享的布局，例如设置页面中当前分区旁边的分区列表，用末尾的 `{name...}` 通配符匹配，并调用 `r.View`：

```go
case r.Match("/settings/{section...}"):
	ui.Row().Style(s.Grow(1), s.Align(s.Stretch)).Children(func() {
		app.sectionList() // pushes "/settings/general", "/settings/fonts"
		r.View(func(r *ui.Route) {
			switch {
			case r.Match("/general"):
				r.Title("General")
				app.general()
			case r.Match("/fonts"):
				r.Title("Fonts")
				app.fonts()
			}
		})
	})
```

内部页面切换时，布局保持挂载，内部页面可以用 `r.Param` 读取外层的通配符。页面中的第二个 `ui.Router` 保存它自己独立的历史记录。

## 页面保留其状态

路由器会让离当前条目最近的 10 个页面保持挂载（隐藏），历史的前后两侧合计计算，因此后退时无需重建页面，就能恢复滚动位置、局部信号、键入的文本和焦点。隐藏页面的绑定照常运行，它的布局则等到再次显示时才进行。

导航到同一路径、但查询字符串不同时，会在新的历史条目中保留同一个已挂载的页面。在绑定或副作用中用 `r.Query("tab")` 以响应式方式读取查询参数，让页面就地更新。

## 焦点

导航到某个页面会把键盘焦点移入其中：恢复之前在那里拥有焦点的元素，或者聚焦页面本身。焦点在路由器之外时（例如在选择页面的侧边栏中），焦点保持原位，屏幕阅读器会播报新页面的标题（`r.Title`）。

## 手机

在手机上，手指可以让页面返回。在 iOS 上，从屏幕左边缘（从右到左的界面中是右边缘）滑动，当前页面会从前一页上移开，前一页显示在它下面：滑过一半或滑得快时松手就返回，否则页面滑回原处。Android 的预测性返回会随着手势把页面移动一部分，返回时页面从那里继续滑走。会滑动的页面（`ui.PageAuto`，且系统没有要求减少动态效果）跟随手指；其他页面在手指抬起时返回。移动的是返回键所返回的那个路由器的页面：页面里的路由器先于它外面的路由器；当打开的东西（例如面板或菜单）接收系统的返回时，页面不动。

你自己的手势也能以同样的方式让页面返回，例如在触屏笔记本上或用鼠标从窗口边缘拖动，或在使用三键导航的 Android 上滑动：`r.BeginBack()` 把前一页显示在当前页面下方，`Update(progress)` 把页面从 0 到 1 地移离前一页，`Finish()` 后退一个条目，页面从那里继续滑走，`Cancel()` 让页面滑回原处。页面不滑动时（其他 `Transition`、要求减少动态效果、系统栈），`Update` 不移动任何东西，`Finish` 照样返回；没有前一页时它返回 `nil`，其方法什么也不做：

```go
var back *ui.BackGesture
var from float32
edge.OnPointer(func(p ui.PointerEvent) {
	switch p.Kind {
	case ui.PointerPress:
		back, from = router.BeginBack(), p.Window.X
	case ui.PointerMove:
		back.Update((p.Window.X - from) / width)
	case ui.PointerRelease:
		if p.Window.X-from > width/2 {
			back.Finish()
		} else {
			back.Cancel()
		}
	}
})
```

设置 `SystemStack` 后，手机会把路由器的页面显示为系统自己的屏幕栈，位于系统导航栏之下，导航栏显示每页的标题和返回按钮：在 iOS 上由 UIKit 移动页面，并带有它自己的边缘滑动；在 Android 上，Material 的工具栏显示在页面之上，由路由器滑动页面。请在路由器的 `View` 之前设置它，并只用于窗口的第一个路由器，其视图占满窗口；当 `InSystemStack` 报告为真时不要显示自己的栏。在桌面和浏览器中它不改变任何东西：

```go
app.router.SystemStack = true
ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
	if !app.router.InSystemStack() {
		ui.Row().Children(func() {
			ui.BackButton(app.router)
			ui.Text(app.router.Title)
		})
	}
	app.router.View(func(r *ui.Route) {
		switch {
		case r.Match("/"):
			r.Title("Notes")
			app.list()
		case r.Match("/notes/{id}"):
			r.Title("Note")
			r.HideTabs(app.fullScreen)
			app.note(r.Param("id"))
		}
	})
})
```

`r.HideTabs` 在页面显示时隐藏标签栏，就像 UIKit 的 `hidesBottomBarWhenPushed`，用于想要整个屏幕高度的页面：它接受一个 bool，或给出 bool 的信号、memo 或函数，在页面进入栈时读取。路由器的第一页显示在窗口本身中，标签栏属于窗口，因此第一页从不隐藏它（参见[手机上的界面](../mobile/interface.md#标签页和栈)）。
