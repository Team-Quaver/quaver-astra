# 使用原生 UI 的窗口

带 `Content` 的窗口接受任何窗口的[窗口选项](../windows.md#选项)，如大小、`StateKey`、`Frameless`、`Parent`，也支持菜单、对话框和其他[桌面 API](../native.md)。它没有页面：`Page()` 为 nil，`URL` 和 `WindowOptions.Page` 会被忽略。它的 Go 代码不需要 IPC 绑定，`CapturePage` 返回它所显示内容的 PNG。

```go
mygo.NewWindow(mygo.WindowOptions{
	Title:    "Notes",
	Width:    900,
	Height:   600,
	StateKey: "main",
	Content:  ui.View(app.view),
})
```

视图在 `NewWindow` 返回后于主线程上运行一次，因此可以安全地引用从 `NewWindow` 保存下来的 `*mygo.Window`。

## 标题栏

使用 `TitleBarStyle: mygo.TitleBarHidden`（macOS 上也可以用 `mygo.TitleBarHiddenInset`）时，视图在系统的窗口控件下方绘制标题栏。`c.TitleBar()` 返回一个 `ui.Reader[ui.TitleBar]` 信号，给出控件占用的空间（`Height`、`Left`、`Right`、`Bottom`，以 DIP 为单位，全屏时全为零），因此窗口进入或退出全屏时样式会自动更新。`Element.DragWindow()` 让元素可以拖动窗口，双击它会像系统标题栏一样缩放或最大化窗口：

```go
c := ui.Current()
bar := c.TitleBar()

ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
	b := bar.Get()
	return s.Of(
		s.Height(max(b.Height, 32)),
		s.Padding(0, b.Right+12, 0, b.Left+12),
		s.Align(s.Center),
	)
})).Children(func() {
	ui.Text("Inbox").Style(s.FontWeight(s.Bold))
})
```

`b.Bottom` 是控件结束的位置，从顶边算起：在 macOS 上是红绿灯按钮的底部（`TrafficLightPosition` 可以移动它们），在 Linux 和 Windows 上是 `b.Height`。一直延伸到顶边的侧边栏，其内容从 `b.Bottom` 下方开始：

```go
ui.Column().DragWindow().Style(s.Dynamic(func() s.Attr {
	return s.Of(s.Width(220), s.Padding(bar.Get().Bottom+8, 8, 8, 8))
})).Children(func() {
	ui.Text("Inbox")
})
```

`b.ControlsLeft` 是左侧控件从左边缘开始的距离（macOS 上红绿灯按钮中关闭按钮的位置），`b.ControlsRight` 是右侧控件结束处到右边缘的距离（Windows 上为 0，控件紧贴右边缘）。在 macOS 上，`b.Left` 止于缩放按钮，红绿灯按钮下方宽为 `b.Left + b.ControlsLeft` 的侧边栏在按钮后面留出与前面同样多的空间。

在 `Frameless` 窗口中，`DragWindow` 移动窗口，双击则使窗口最大化。要在保留拖动窗口的同时自己处理双击，如双击侧边栏空白处新建条目，添加 `OnWindowDoubleClick`：

```go
ui.ScrollView().DragWindow().OnWindowDoubleClick(func() {
	app.newItem()
}).Children(sidebarItems)
```

在 Windows 上，触摸屏上的手指会从 `DragWindow` 手柄处拖动窗口，除非它位于一个能够滚动的可滚动容器中。

要连窗口控件也自己绘制，在隐藏标题栏的基础上设置 `HideWindowButtons: true`：`c.TitleBar()` 为零，窗口保留可调整大小的边缘，你的按钮调用 `win.Minimize()`、`win.Maximize()`、`win.Unmaximize()` 和 `win.Close()`。用 `Element.MaximizeButton()` 标记自定义的最大化按钮，这样 Windows 11 在指针悬停于其上时会显示贴靠布局。

## 活力效果

窗口的 `Vibrancy` 显示在原生 UI 没有绘制背景的地方，支持 macOS，以及（创建时指定了材质的）Windows 11 22H2 及以上版本。`c.Vibrancy()` 返回一个 `ui.Reader[bool]` 信号，跟踪材质是否生效（跟随 `win.SetVibrancy`）。根元素默认绘制主题的背景；有活力效果时让 `c.Root()` 透明，并给不应显示材质的窗格设置不透明的背景：

```go
c := ui.Current()
vibrant := c.Vibrancy()

c.Root().Style(s.Dynamic(func() s.Attr {
	if vibrant.Get() {
		return s.Background(s.Transparent)
	}
	return s.Attr{}
}))

ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
	ui.Column().Style(s.Dynamic(func() s.Attr {
		st := s.Width(240)
		if !vibrant.Get() {
			st = s.Of(st, s.Background(s.Palette.Surface))
		}
		return st
	})).Children(sidebar) // over the material
	ui.Column().Style(s.Grow(1), s.Background(s.Palette.Background)).Children(content)
})
```

不透明窗格上的文本保留亚像素抗锯齿；材质上的文本以灰度抗锯齿渲染。实时切换材质的完整示例见 [examples/vibrancy](../../examples/vibrancy)。

### 位于其他应用之上的 Liquid Glass

`mygo.VibrancyGlass` 和 `mygo.VibrancyGlassClear` 用 macOS 26 的 Liquid Glass 填充窗口，显示窗口后面的内容（其他应用、桌面）。与 `Frameless: true`、`Transparent: true` 和 `CornerRadius` 结合，窗口就成了一块浮动的玻璃面板：

```go
hud := mygo.NewWindow(mygo.WindowOptions{
	Frameless:    true,
	Transparent:  true,
	AlwaysOnTop:  true,
	Vibrancy:     mygo.VibrancyGlassClear, // Acrylic on Windows 11
	CornerRadius: 18,
	Width:        360,
	Height:       64,
	Content:      ui.View(view), // root transparent when c.Vibrancy().Get()
})
hud.SetActiveAppearance(true) // stays clear over the app in front (macOS)
```

`VibrancyTint`（或 `hud.SetVibrancyTint(...)`）按其 alpha 为这种玻璃着色（`"light-dark(rgba(0, 122, 255, 0.2), rgba(255, 159, 10, 0.2))"`），其他材质和平台会忽略它。macOS 26 之前，它们回退为浮层/HUD 的活力效果；在 Windows 11 上回退为 Acrylic；Linux 上没有材质（`c.Vibrancy().Get()` 为 false）。要在所有平台上于你自己窗口的内容之上使用 Liquid Glass，见 [glass 插件](../plugins/glass.md)。

注意，`SetActiveAppearance(true)` 使用了 AppKit 的私有 API，Mac App Store 构建中可能不被允许。

## 活动、隐藏和区域

窗口是接收键盘输入的那个窗口时，`c.WindowActive()` 这个 `ui.Reader[bool]` 信号为 true。原生 UI 像系统那样绘制非活动窗口：主题的强调色、它的悬停和按下色调以及选择都变为灰色的 `Theme.InactiveAccent`，因此位于其他窗口后面的窗口中，选中的行显示为灰色，焦点环和光标也不再显示。要使用自己的外观，读取这个信号：

```go
active := c.WindowActive()
ui.Text("Inbox").Style(s.Dynamic(func() s.Attr {
	if active.Get() {
		return s.Attr{}
	}
	return s.TextColor(s.Palette.TextMuted)
}))
```

窗口不可见时，`c.WindowHidden()` 为 true：最小化、位于另一个空间或桌面、在平台能告知的情况下被完全遮住，或尚未显示。视图可以停止无人看见的工作，如时钟或轮询的信息流：

```go
hidden := c.WindowHidden()
ui.Effect(func() {
	if !hidden.Get() {
		app.poll()
	}
})
```

`c.Region()` 是用户区域格式的区域（`i18n.Region`：区域设置、一周的第一天、小时制、度量衡），会随系统设置的变化而更新。

## 适应其内容的浮出窗口

以 `FitContent: true` 创建的浮出窗口会测量其原生 UI 的最大内容宽度（限制在 `MinWidth`/`MaxWidth` 和工作区内），以及该宽度下的高度，并在内容变化时自动调整大小（见[让浮出窗口适应其内容](../windows.md#让浮出窗口适应其内容)）。

## 缩放

`c.SetZoom(z)` 像浏览器缩放网页一样缩放窗口的内容：视图在 `1/z` 大小的窗口中布局，并放大 `z` 倍显示，以屏幕分辨率的 `z` 倍绘制，因此文本、图标和图像保持清晰。`c.Zoom()` 返回它，没有缩放时为 1；它被限制在 0.25 到 5 之间。视图看到的（`c.Size()`、`c.TitleBar()`、`c.SafeArea()`、`Bounds`）以内容的 DIP 为单位；指针、文本输入、辅助功能、上下文菜单、拖放和 Web 视图都跟随缩放，窗口自身的尺寸仍以它的 DIP 为单位。

```go
c := ui.Current()
ui.Shortcut(ui.Cmd, ui.KeyEqual, func() { c.SetZoom(c.Zoom() * 1.25) })
ui.Shortcut(ui.Cmd, ui.KeyMinus, func() { c.SetZoom(c.Zoom() / 1.25) })
ui.Shortcut(ui.Cmd, ui.Key0, func() { c.SetZoom(1) })
```

`c.Size()` 是内容的尺寸，像信号一样读取，随窗口调整大小或缩放而变化：

```go
size := c.Size()
ui.Show(func() bool { return size.Get().Width >= 700 }, sidebar)
```

`c.Scale()` 返回一个 `ui.Reader[float32]`，表示窗口的每个 DIP 对应多少设备像素。窗口移到缩放比例不同的显示器时，它会更新。`c.SetZoom` 不改变这个值。为 24 DIP 的图标选择位图时，在绑定里乘上内容缩放比例，就能同时跟随这两种变化。

```go
scale := c.Scale()
ui.Image(func() ui.ImageSource {
	return iconForPixels(24 * scale.Get() * c.Zoom())
}).Style(style.Width(24), style.Height(24))
```

## 关闭

处理器可以直接关闭自己的窗口。由于应用会在最后一个窗口关闭时[退出](../app.md)，要先打开替代的窗口：

```go
ui.Button("Done").OnClick(func() {
	app.showMain()
	win.Close()
})
```

窗口关闭时，它的视图、effect 和 `ui.OnCleanup` 回调会被销毁，节点和 GPU 资源会被释放。

## 不使用 webview

所有窗口都使用原生 UI 的应用不需要 webview：在 Linux 上只需要 GTK 4（不需要 WebKitGTK），在 Windows 上不需要 WebView2 Runtime。

在 Windows 上，构建标签 `mygo_nowebview` 会从二进制文件中省去 WebView2 加载器的代码和字符串（约小 500 KB）：

```sh
GOFLAGS=-tags=mygo_nowebview go tool mygo build -platform windows/amd64
GOOS=windows go build -tags mygo_nowebview .
```

使用 `mygo_nowebview` 时，为 webview 窗口（没有 `Content`）调用 `NewWindow` 会 panic，`Window.NewWebView` 返回错误，`WebViewAvailable` 返回 false，cookie 调用会失败。其他平台忽略这个标签。
