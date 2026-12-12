# 开关

<!-- preview switch 130 -->

`ui.Switch` 创建一个开关，用于打开和关闭 `*ui.Signal[bool]`，适合立即生效的设置。单击会切换它，获得键盘焦点时按 Space 和 Enter 也一样：

```go
sync := ui.NewSignal(true)
ui.Switch(sync, "Sync across devices")
```

要把标签单独放置，如放在设置行的左侧，给 `Switch` 传入空标签，并用 `Label` 为辅助技术命名：

```go
wifi := ui.NewSignal(true)
ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
	ui.Text("Wi-Fi").Style(s.Grow(1))
	ui.Switch(wifi, "").Label("Wi-Fi")
})
```

要在开关变化时执行副作用，在 `ui.Effect` 中读取信号。若某个选择要在表单保存时才生效，用[复选框](checkbox.md)。要按自己的设计绘制开关，用 `ui.SwitchBase(on)`（见[自定义控件](custom-widgets.md#无外观的基础)）。

## 辅助功能

辅助技术看到一个开关，打开时处于选中状态，由标签参数或 `Label` 命名。
