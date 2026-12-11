# 链接

<!-- preview link 160 -->

`ui.Link` 创建一个文本，单击它，或在它获得键盘焦点时按 Enter 或 Space，会在浏览器或为该 URL 协议注册的应用中打开 URL。它使用主题的强调色，指针悬停时显示下划线；系统要求更高对比度时（`Preferences.HighContrast`）始终显示下划线，使链接不只靠颜色区分：

```go
ui.Link("Privacy policy", "https://example.com/privacy")
```

标签可以是字符串，也可以是给出字符串的信号、记忆值（memo）或函数，链接会跟随它。

## 路由器中的路径

在[路由器](navigation.md)的页面中，不带协议的路径，如 `/notes/42` 或 `edit`，会让该路由器相对当前页面导航：

```go
ui.Link("Next note", strconv.Itoa(id+1))
```

## 句子内

段落中随文字换行的链接，在 [`ui.RichText`](text.md#富文本) 内部创建它，它会延续段落的文字：

```go
ui.RichText(func() {
	ui.Text("Read ")
	ui.Link("the guide", "https://example.com/guide")
	ui.Text(" to get started.")
})
```

其中任何带 `OnClick` 的 `ui.Text` 也是链接，它在应用中运行一个函数。Tab 依次到达段落中的每个链接，链接自己的 `Tooltip` 和 `ContextMenu` 在它的文字旁显示。

## 其他操作

若链接在应用中执行操作而不打开 URL，给它一个空 URL 和 `OnClick`（或者使用[按钮](button.md)）：

```go
details := ui.NewSignal(false)
ui.Link(func() string {
	if details.Get() {
		return "Hide details"
	}
	return "Show details"
}, "").OnClick(func() { details.Set(!details.Peek()) })
```

## 辅助功能

辅助技术看到一个由文本命名的链接，跟随它的方式与单击一样。
