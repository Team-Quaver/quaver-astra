# 面包屑导航

<!-- preview breadcrumbs 180 -->

`ui.Breadcrumbs` 创建一条由 V 形箭头分隔的条目路径，如 Finder 的路径栏和 AppKit 的路径控件。它的条目是一个 `[]string`，或者一个返回它的信号、memo 或函数，路径会跟随它。除最后一项外，每一项都是链接；单击，或在它获得键盘焦点时按 Enter 或 Space，会以它的索引调用处理器。空间不足时，长条目会以省略号缩短。

```go
path := ui.NewSignalFunc([]string{"Macintosh HD", "Users", "ada", "Documents"}, slices.Equal)
ui.Breadcrumbs(path, func(i int) {
	path.Set(slices.Clone(path.Peek()[:i+1]))
}).Label("Path")
```

最后一项是用户当前所在的位置，以中等字重显示，不是链接。

## 辅助功能

辅助技术将其识别为导航地标中的链接，地标由 `Label` 命名，屏幕阅读器可以在窗口的各个地标之间跳转到它；最后一项被识别为当前页面。
