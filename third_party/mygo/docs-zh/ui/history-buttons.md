# 后退和前进按钮

<!-- preview history-buttons 240 -->

`ui.BackButton` 和 `ui.ForwardButton` 创建在[路由器](navigation.md)的历史记录中后退和前进的按钮，类似 Finder 或浏览器工具栏中的按钮。它们显示一个折线箭头，并跟随 `Router.CanGoBack` 和 `Router.CanGoForward`，到达历史记录的相应一端时禁用：

```go
ui.Toolbar(func() {
	ui.BackButton(router)
	ui.ForwardButton(router)
	ui.Text(router.Title).Style(s.FontWeight(s.Bold))
})
```

在[工具栏](toolbar.md)中，两个按钮平时不显示背景和边框，悬停时才显示。

这些按钮是对 `Router.View` 自动注册的导航快捷键的补充：macOS 上是 Cmd+[ 和 Cmd+]，其他平台上是 Alt+Left 和 Alt+Right，还有鼠标或键盘上的后退和前进键；从右到左时，Alt+Right 后退。

右键单击任一按钮（在手机上则是长按）会打开一个菜单，列出可以前往的页面，最近的在前，最多 15 个，每项以页面标题（`r.Title`）或路径命名，与浏览器的历史按钮一样。

## 辅助功能

辅助技术看到名为 `"Back"` 和 `"Forward"` 的按钮，它们在历史记录的两端处于禁用状态。
