# 徽标

<!-- preview badge 180 -->

`ui.Badge` 在胶囊形背景中显示一段短文本，例如[侧边栏](sidebar.md)条目旁的未读消息数。它的文本是一个字符串，或者一个返回字符串的信号、memo 或函数，徽标会跟随它：

```go
unread := ui.NewSignal(3)
ui.SidebarItem("inbox", inboxIcon, "Inbox").Children(func() {
	ui.Show(func() bool { return unread.Get() > 0 }, func() {
		ui.Badge(func() string { return fmt.Sprint(unread.Get()) })
	})
})
```

它返回自己的元素：用 `Style` 为它着色，例如为需要注意的内容使用强调色徽标：

```go
ui.Badge("New").Style(
	s.Background(s.Palette.Accent),
	s.TextColor(s.Palette.AccentText),
)
```

## 辅助功能

辅助技术会把它的文本与所在的条目一起读出。
