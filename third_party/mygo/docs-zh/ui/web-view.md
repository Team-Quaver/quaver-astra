# Web 视图

`ui.WebView` 在原生 UI 窗口中显示网页：Web 引擎在原生控件旁渲染的文稿、每个标签页一个页面，或应用生成的 HTML 的预览。页面是系统的 webview（macOS 上的 WKWebView，Windows 上的 WebView2，Linux 上的 WebKitGTK），由 `Window.NewWebView` 创建，用法与窗口的页面相同：它加载应用的前端，用类型安全的客户端调用绑定的 Go 方法，并接收事件。视图在 Web 视图之后绘制的内容显示在页面之上：菜单、选择器、对话框及其变暗的背景遮罩、工具提示、toast 或徽标。

```go
type browser struct {
	win  *mygo.Window
	docs *ui.Signal[*mygo.WebView]
	menu *ui.Signal[bool]
}

func (app *browser) view() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
		ui.Row().Style(s.Padding(8), s.Gap(8)).Children(func() {
			btn := ui.Button("Menu ▾").OnClick(func() {
				app.menu.Set(!app.menu.Peek())
			})
			// The popover shows over the page.
			ui.Popover(btn, app.menu, func(ui.Element) {
				ui.Text("Over the page")
			})
		})
		ui.Dynamic(func() {
			if v := app.docs.Get(); v != nil {
				ui.WebView(v).Style(s.Grow(1), s.Radius(8))
			}
		})
	})
}

func main() {
	app := &browser{
		docs: ui.NewSignal[*mygo.WebView](nil),
		menu: ui.NewSignal(false),
	}
	mygo.App.WhenReady(func() {
		app.win = mygo.NewWindow(mygo.WindowOptions{Title: "Docs", Content: ui.View(app.view)})
		v, _ := app.win.NewWebView(mygo.WebViewOptions{URL: "/docs"})
		app.docs.Set(v)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
```

带有工具栏控件、对话框、toast 和 Go 绑定的完整多标签页浏览器，见 [embed-webview 示例](../../examples/embed-webview)。

## 创建 Web 视图

`Window.NewWebView` 为显示 `Content` 的窗口创建一个 Web 视图，它随窗口一起关闭。它的 `mygo.WebViewOptions` 包括：

- `URL`：初始加载的 URL（`"/"` 和其他不带协议的路径从应用的前端加载）。
- `Page`：一个 `mygo.PageOptions`，与窗口上的相同。
- `BackgroundColor`：页面绘制之前显示的颜色（`light-dark(...)` 跟随浅色和深色外观）。
- `Transparent`：让窗口的背景或材质透过页面的透明部分显示出来。
- `ScrollToContainer`：把页面上的滚轮和触控板滚动转交给它周围的原生 UI（[见下文](#滚动它周围的原生-ui)）。

`WebView.Page()` 返回它的 `*mygo.Page`（`LoadURL`、`LoadHTML`、`Eval`、`GoBack`、`OnDidNavigate`、`OnWillNavigate` 等）。`WebView.Focus()` 让它接收键盘输入，`SetBackgroundColor` 更改它的填充色，`CapturePage` 截取页面，`Destroy` 关闭它。

Web 视图像窗口一样信任应用自己的页面；第三方或用户提供的 HTML 应显示在[不受信任的页面](../frontend.md#不受信任的页面)中（`PageOptions.Untrusted`）。

页面需要比显示它的元素存在更久时，把 Web 视图保存在应用状态中。元素被移除（如由 `ui.Show`）或隐藏（`Element.Hidden`）时，Web 视图会隐藏并保留页面状态，因此切换标签页后会回到用户离开时的位置：

```go
ui.For(tabs, func(t *Tab) string { return t.ID }, func(t *Tab) {
	ui.WebView(t.View).Style(s.Grow(1)).Hidden(func() bool {
		return activeTab.Get() != t.ID
	})
})
```

要让 Web 视图的生命周期与某个组件或 `ui.Show` 分支绑定，在那里创建它，并在 `ui.OnCleanup` 中销毁它：

```go
v, err := win.NewWebView(mygo.WebViewOptions{URL: "/preview"})
if err == nil {
	ui.OnCleanup(func() { v.Destroy() })
	ui.WebView(v).Style(s.Grow(1))
}
```

## 它的方框

Web 视图没有固有尺寸。`ui.WebView` 设置了 `s.AlignSelf(s.Stretch)` 的基础样式，因此要给它 `s.Grow(1)`，或明确的 `s.Width` 和 `s.Height`。页面显示在元素的内容盒中（边框和内边距之内，它们绘制在页面周围），并被裁剪到元素的 `Radius` 以及外层的滚动容器或裁剪区域。滚出视口的 Web 视图会隐藏。`s.Opacity` 让页面随元素一起淡化。在用 `s.Pose` 摆放或缩放的面板中（例如正在弹出的浮层），页面按自己的尺寸布局，再随面板一起缩放显示。

```go
ui.WebView(preview).Style(
	s.Height(320),
	s.Radius(12),
	s.BorderWidth(1),
	s.BorderColor(s.Palette.Border),
)
```

元素用 `Draw` 绘制它的洞；在 `ui.WebView` 元素上设置你自己的 `Draw` 会替换它。只有在方框发生移动的帧上，位置才会更新。

## 显示在它上面的内容

系统 webview 位于原生 UI 绘制表面之下，`ui.WebView` 在页面显示的位置挖出一个洞。在它之后绘制的任何内容都渲染在页面之上：它的子元素、绝对定位的元素，以及浮层（浮层、菜单、选择器、组合框、对话框、工具提示和 toast），阴影和半透明效果会与页面混合：

```go
ui.WebView(page).Style(s.Grow(1)).Children(func() {
	ui.Text("Draft").Style(
		s.Position(s.Absolute),
		s.Top(8),
		s.Right(8),
		s.Padding(2, 8),
		s.Radius(8),
		s.Background(s.Palette.Accent),
		s.TextColor(s.Palette.AccentText),
	)
})
```

在页面显示、且上方没有绘制内容接管指针（如对话框的背景遮罩或浮层面板）的地方，指针输入都会到达页面。单击页面会关闭页面之外已打开的浮层，并让 Web 视图的元素获得焦点；单击原生 UI 则把键盘交还给它。

在焦点顺序中，Tab 会停在 Web 视图上：Tab 移入页面的元素（从末尾按 Shift+Tab 也可以），离开页面后继续移到下一个原生控件。辅助技术（VoiceOver、Orca）能在 Web 视图的元素中找到页面。

## 页面不处理的按键

网页不处理的按键会冒泡回原生 UI，就像 Web 视图的元素拥有焦点一样，因此在用户阅读或选择页面内容时，外层元素上的 `OnKey` 处理器、窗口的 `ui.Shortcut`、滚动容器以及 Escape（关闭对话框或浮出窗口）都照常工作：

```go
func (app *mail) view() {
	ui.Shortcut(ui.Cmd, ui.KeyK, func() { app.palette.Set(true) })
	ui.Row().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).
		OnKey(func(ev ui.KeyEvent) bool {
			switch ev.Key {
			case ui.KeyJ:
				app.next()
				return true
			case ui.KeyK:
				app.previous()
				return true
			}
			return false
		}).
		Children(func() {
			app.list()
			ui.WebView(app.message).Style(s.Grow(1))
		})
}
```

页面调用 `preventDefault()`、在可编辑字段中键入或组合输入、激活获得焦点的链接/按钮/控件、自己滚动，或单独按下 Tab 或修饰键时，会保留该按键。不受信任的页面和 iframe 也会转交未处理的按键（在 Windows 上，进程外的跨源 iframe 保留它们的按键；浏览器中没有 Web 视图）。

## 滚动它周围的原生 UI

Web 视图在原生 `ui.ScrollView` 中显示全高的文稿时，设置 `WebViewOptions.ScrollToContainer: true`，让页面上的鼠标滚轮和触控板滚动改为滚动原生滚动容器（单击、选择、键盘和触控板捏合仍交给页面）：

```go
article, _ := win.NewWebView(mygo.WebViewOptions{URL: "/article", ScrollToContainer: true})

ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
	header()
	ui.WebView(article).Style(s.Dynamic(func() s.Attr {
		return s.Height(articleHeight.Get())
	}))
	comments()
})
```

在 Windows 上，WebView2 一个视图最多只画约 16k 像素，所以高于 8192 物理像素的页面只按这个高度排版，并滚到屏幕上显示的那一段。用 `document.documentElement.scrollHeight` 量页面的高度，或给元素的 `getBoundingClientRect()` 加上 `scrollY`。

## 它的页面和类型安全的客户端

Web 视图的页面和窗口的页面一样工作（见[绑定](../bindings.md)）。`mygo.CallerPage(ctx)` 返回发起调用的 `*mygo.Page`，`Page.WebView` 返回它的 `*mygo.WebView`，`mygo.CallerWindow(ctx)` 则返回宿主窗口。`Event.Emit` 到达该窗口中的所有 Web 视图，`Event.EmitPage` 针对一个页面，`Broadcast` 到达每个页面。Web 视图中的 `window.close()` 不会关闭宿主窗口。内容规则通过 `WebViewOptions.Page.ContentRules` 或 `Page.SetContentRules` 生效。

要在嵌入的 Web 视图中使用生成的 TypeScript 客户端（`mygo generate`），在 `mygo.json` 中配置前端字段（[配置](../configuration.md#开发与前端)），并在 Web 视图中加载 `"/"`。绑定的 Go 方法在主线程上运行，因此可以直接更新信号：

```go
type Notes struct{ likes *ui.Signal[int] }

var Liked = mygo.NewEvent[int]("liked")

func (n *Notes) Like() int {
	likes := n.likes.Peek() + 1
	n.likes.Set(likes)
	Liked.Broadcast(likes)
	return likes
}
```

```ts
import { Notes, events } from "./mygo";

likeButton.onclick = async () => {
  count.textContent = String(await Notes.like());
};
events.liked.on((likes) => (count.textContent = String(likes)));
```

没有前端构建的页面（如通过 `LoadHTML` 加载的 HTML）可以直接调用 `mygo.call("Notes.Like")` 和 `mygo.on("liked", …)`。外部源不能调用 Go 方法。

## 限制

由于页面由操作系统合成，而不是由 MyGo 绘制：

- 背景效果（如 `ui/shader` 读取背景，或非原生的玻璃模糊）看不到 Web 视图的像素。在 macOS 26 及以上版本，glass 插件的 `Native: true` 玻璃位于页面之上，并在页面上显示真正的 Liquid Glass。
- `Window.CapturePage` 在 Web 视图所在的位置显示一个洞；要截取页面本身，用 `WebView.CapturePage`。
- 在 Windows 上，WebView2 把页面的辅助功能元素放在它自己的窗口中，而不是嵌套在原生 UI 树内。
- 浏览器（`GOOS=js`）中没有嵌入的 Web 视图。

在测试中，`tt.WebViewAt(p)` 返回按上一帧的显示在 `p` 处接收指针的 Web 视图，有东西绘制在它上方的地方返回 nil：

```go
tt := ui.NewTester(view, 400, 300)
if tt.WebViewAt(ui.Point{X: 200, Y: 200}) != page {
	t.Error("the menu's panel covers the page")
}
```
