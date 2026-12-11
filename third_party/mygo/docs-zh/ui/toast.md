# Toast

<!-- preview toast 300 -->

`c.Toast` 在窗口底部附近显示一条简短消息，作为用户刚才操作的结果。用 `ui.Current()` 获取窗口的 `*ui.Context`：

```go
c := ui.Current()

ui.Button("Save").OnClick(func() {
	save()
	c.Toast("Saved")
})
```

`c.ToastAction` 显示一条带操作按钮的消息，显示时间是前者的两倍（8 秒），如删除后的“撤销”。单击按钮会关闭 toast，并在主线程上执行操作：

```go
ui.Button("Delete").OnClick(func() {
	trash(note)
	c.ToastAction("Note deleted", "Undo", func() { restore(note) })
})
```

添加一个与正在显示的 toast ID 相同的 toast，会替换它并重新开始计时。同时最多显示三个 toast（最新的三个），较早的隐藏等待，计时照常进行。指针停在 toast 上，或焦点在某个 toast 的操作按钮上时，所有 toast 的计时都会暂停；焦点在 toast 的按钮上时按 Escape，会关闭该 toast。toast 周围的区域让指针穿过，传到后方的视图。

toast 使用窗口的时钟，因此在测试中 `tt.Advance` 会推进它们的计时。

## 添加和关闭 toast

`c.AddToast` 显示一个 `ui.Toast` 并返回它的 ID（`c.Toast` 和 `c.ToastAction` 是它的简写）：

```go
id := c.AddToast(ui.Toast{
	Title:       "Uploading",
	Description: "report.pdf",
	Timeout:     -1, // stay until closed
})
// Later, when done:
c.CloseToast(id)
```

| 字段 | 作用 |
|---|---|
| `ID` | 为 toast 命名；添加一个与已打开 toast ID 相同的 toast，会替换它并重新开始计时。为空时自动生成。 |
| `Title`、`Description` | 主文字和可选的次要文字。 |
| `Type` | toast 的类型；`"error"` 以 `s.Palette.Danger` 和 `s.Palette.AccentText` 显示。 |
| `Timeout` | 显示多久：为零时 4 秒，为负时一直显示到关闭。 |
| `Action`、`OnAction` | 可选的按钮，单击后关闭 toast 并执行 `OnAction`。 |
| `OnClose` | toast 关闭时执行（超时、操作、Escape 或 `CloseToast`）。 |

`c.CloseToast("")` 关闭所有 toast。

## 放置 toast

`ui.ToastViewport` 保留主题的 toast 外观，把容纳它们的列放到你想要的位置，而不是靠近底部：`viewport` 拿到这一列，它位于窗口上方的一层中。在视图中、toast 显示之前调用它：

```go
ui.ToastViewport(func(v ui.Element) {
	v.Style(s.Margin(s.AutoMargin)) // 在窗口中间
})
```

## 自定义 toast

`ui.ToastViewportBase` 以你自己的外观显示 `c.AddToast` 的 toast：`viewport` 设置容纳它们的列的样式和位置，`toast` 根据每个 toast 的字段，用它的 `ActionButton`、`CloseButton` 和 `Dismiss` 填充内容。在视图中、toast 显示之前调用它：

```go
ui.ToastViewportBase(func(v ui.Element) {
	v.Style(s.Position(s.Absolute), s.Top(12), s.Right(12), s.Gap(8))
}, func(t ui.ToastParts) {
	t.Root.Style(s.Padding(10), s.Radius(10), s.Background(s.Palette.Surface))
	ui.Text(t.Title)
	if t.Action != "" {
		t.ActionButton().Children(func() { ui.Text(t.Action) })
	}
})
```

## 辅助功能

辅助技术把每个 toast 识别为一个由标题命名的状态（`RoleStatus`），其中包含它的操作按钮（如果有）；toast 显示时，屏幕阅读器会读出它的标题和描述。
