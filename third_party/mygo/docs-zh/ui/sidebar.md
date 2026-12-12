# 侧边栏

<!-- preview sidebar 280 -->

`ui.Sidebar` 是一个源列表，如同 Finder 和“邮件”的侧边栏：带图标的条目分组放在各个分区中，分区标题可隐藏和显示它们；选中条目的 ID 写入 `*ui.Signal[string]`。条目放不下时，侧边栏可以滚动。用 `Style` 设置它的宽度：

```go
mailbox := ui.NewSignal("inbox")
mailboxesShown := ui.NewSignal(true)
unread := ui.NewSignal(3)

ui.Sidebar(mailbox, func() {
	ui.SidebarSection("Mailboxes", mailboxesShown, func() {
		ui.SidebarItem("inbox", inboxIcon, "Inbox").Children(func() {
			ui.Show(func() bool { return unread.Get() > 0 }, func() {
				ui.Badge(func() string { return fmt.Sprint(unread.Get()) })
			})
		})
		ui.SidebarItem("sent", sentIcon, "Sent")
	})
	ui.SidebarSection("Tags", nil, func() {
		ui.SidebarItem("work", nil, "Work")
	})
}).Label("Mailboxes").Style(s.Width(220))
```

- `ui.SidebarItem(id, icon, label)` 选择 `id`，在 `icon`（为 `nil` 时没有图标）之后显示 `label`。用 `Children` 添加尾部元素，如[徽标](badge.md)。
- `ui.SidebarSection(title, open, fn)` 在 `open` 为 true 时，于 `title` 之下显示 `fn` 创建的条目。单击标题会切换 `open`，悬停时出现 V 形箭头。`open` 传入 `nil` 时，分区始终展开。

## 选择

单击选择条目。侧边栏获得焦点时，Up、Down、Home、End 以及键入条目的开头字母可在可见条目之间选择；侧边栏是 Tab 的一个停留点，Tab 会离开它。与 AppKit 的源列表一样，侧边栏获得焦点时选中条目以强调色显示，否则以柔和的表面色显示。

使用[路由器](navigation.md)时，让一个信号与路由器的路径保持同步，这样侧边栏会跟随后退和前进，并在选中条目时推入页面：

```go
page := ui.NewSignal(ui.Untrack(router.Path))
ui.Effect(func() { page.Set(router.Path()) })
ui.Effect(func() {
	if p := page.Get(); p != "" && p != ui.Untrack(router.Path) {
		router.Push(p)
	}
})

ui.Sidebar(page, func() {
	ui.SidebarItem("/notes", nil, "Notes")
	ui.SidebarItem("/files", nil, "Files")
}).Label("Pages").Style(s.Width(220))
```

## 辅助功能

辅助技术看到一棵树（`RoleTree`）：分区是可展开的树条目，包含其中的条目，选中的条目标记为已勾选。
