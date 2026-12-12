# 警告对话框

<!-- preview alert-dialog 240 -->

`*ui.Signal[bool]` 为 true 时，`ui.AlertDialog` 在变暗的窗口上方就某件重要的事提问：一个标题、一段可选的消息，以及 `ui.AlertButton` 按钮。最后一个不是 `Destructive` 的按钮是默认按钮，使用强调色并获得焦点，因此按 Enter 会单击它。单击按钮会关闭警告框并运行它的 `OnClick`。按 Escape 会关闭警告框而不选择任何按钮；在警告框外按下则没有任何作用。

```go
asking := ui.NewSignal(false)

ui.Button("Move to Trash").OnClick(func() { asking.Set(true) })
ui.AlertDialog(asking, "Move “Notes” to the Trash?", "You can put it back from the Trash.",
	ui.AlertButton{Label: "Cancel"},
	ui.AlertButton{Label: "Move to Trash", OnClick: trash},
)
```

要显示包含自己内容的对话框，请使用[对话框](dialog.md)；对于用户可以撤销的选择，直接执行操作，并在 [toast](toast.md) 中提供“撤销”。

## 破坏性操作

对删除数据或无法撤销的操作，在 `AlertButton` 上设置 `Destructive: true`。破坏性按钮的标签以 `s.Palette.Danger` 显示，并且永远不会成为默认按钮：最后一个非破坏性按钮（例如“取消”）采用强调色外观并获得初始焦点，这样按 Enter 会保留数据。仅靠颜色无法向辅助技术传达任何信息：按按钮的作用为它命名，例如用 `"Delete"` 而不是 `"OK"`。

```go
ui.AlertDialog(asking, "Delete “Notes”?", "You can't undo this.",
	ui.AlertButton{Label: "Cancel"},
	ui.AlertButton{Label: "Delete", Destructive: true, OnClick: deleteNote},
)
```

## 辅助功能

辅助技术将其识别为警告对话框，以标题命名，以消息描述；它显示期间，辅助技术看不到它后面的任何内容。
