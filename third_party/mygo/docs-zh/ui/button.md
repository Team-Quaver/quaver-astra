# 按钮

<!-- preview button 140 -->

`ui.Button` 创建一个显示标签的按钮，`ui.PrimaryButton` 创建一个使用强调色的按钮，用于窗口或对话框的主要操作。单击按钮，或在按钮获得键盘焦点时按 Enter 或 Space，会运行 `OnClick`：

```go
editing := ui.NewSignal(true)
ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
	ui.Button("Cancel").OnClick(func() { editing.Set(false) })
	ui.PrimaryButton("Save").OnClick(save)
})
```

标签是一个字符串，或者一个返回字符串的信号、memo 或函数，按钮会跟随它：

```go
playing := ui.NewSignal(false)
ui.Button(func() string {
	if playing.Get() {
		return "Pause"
	}
	return "Play"
}).OnClick(func() { playing.Set(!playing.Peek()) })
```

## 内容

按钮把子元素排成一行，并把自己的文本颜色赋给它们。要放入其他内容，例如标签前的图标，使用 `Children` 并把标签留空：

```go
ui.PrimaryButton("").Label("Save").Children(func() {
	ui.Icon(saveIcon)
	ui.Text("Save").Style(s.NoWrap(true))
})
```

只显示图标的按钮需要一个 `Label`，为辅助技术命名它，还需要一个 `Tooltip`：

```go
ui.Button("").Label("Delete").Tooltip("Delete").OnClick(remove).Children(func() {
	ui.Icon(trashIcon)
})
```

## 状态

`Disabled` 让按钮变灰：它既不接收单击，也不接收焦点。它接受一个 bool，或者一个返回 bool 的信号、memo 或函数，并跟随它：

```go
ui.Button("Reset").Disabled(func() bool { return count.Get() == 0 }).OnClick(func() { count.Set(0) })
```

在[工具栏](toolbar.md)中，按钮在指针悬停之前不显示自己的外观。无论焦点在哪里，按 Enter 都会按下的默认按钮，还要用一个[快捷键](input.md#快捷键)接收这个键：

```go
ui.PrimaryButton("Sign in").OnClick(signIn)
ui.Shortcut(0, ui.KeyEnter, signIn)
```

获得焦点的按钮会把 Enter 和 Space 留给自己，因此只有焦点在别处时，快捷键才会运行。获得焦点的单行文本输入也会接收 Enter：同时给它设置 `OnSubmit`，用于在表单字段中按 Enter。

## 样式

按钮返回它的元素，其 `Style` 合并到按钮自身的外观之上：`ui.Button("Save").Style(s.Padding(10, 20), s.Radius(999))`。它的各个状态也是样式，在生效期间合并到它之上：

```go
var pill = s.Of(
	s.Radius(999),
	s.Padding(6, 14),
	s.Hover(s.Background(s.Palette.AccentHover), s.TextColor(s.Palette.AccentText)),
)

ui.Button("Follow").Style(pill).OnClick(follow)
```

自己设计的按钮是一个 `ui.ButtonBase()`，即一个无外观、能接收焦点和单击的按钮，由你设置样式并填充内容：见[自定义控件](custom-widgets.md#无外观的基础)。

## 辅助功能

辅助技术将其识别为以文本或 `Label` 命名的按钮，并像单击一样按下它。
