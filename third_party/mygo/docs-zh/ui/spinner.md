# 旋转指示器

<!-- preview spinner 120 -->

`ui.Spinner` 创建表示未知时长任务的指示器，类似 AppKit 的旋转进度指示器：旋转的辐条使用主题的次要文字颜色，高度略大于主题字号。

```go
loading := ui.NewSignal(true)

ui.Show(loading, func() {
	ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Spinner().Label("Loading")
		ui.Text("Loading messages…")
	})
})
```

`Style` 设置它的尺寸，如在空视图中用 `s.Width(32), s.Height(32)`，并用 `TextColor` 设置颜色。即使桌面要求减少动效，它仍会继续转动，如同系统的旋转指示器：它表明有事情正在进行。

显示期间，它的开销仅来自绘制：辐条每转一圈移动十二次，每次都由窗口时钟上的定时器只重绘它自己，不运行绑定，也不重新布局。从视图中移除后，它不再请求帧。

## 辅助功能

辅助技术会将其识别为未知时长的进度指示器，名称由 `Label` 指定。
