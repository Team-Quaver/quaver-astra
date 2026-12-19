# 头像

<!-- preview avatar 150 -->

`ui.Avatar` 创建一个人或一件事物的图片：把它的 `*ui.Bitmap` 裁剪为圆形；图片为 `nil` 时，在一个根据名称选出的颜色上显示名称的首字母，这样每个人都保持自己的颜色。默认情况下，它的高度略大于主题字体大小的两倍。

```go
ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
	ui.Avatar(user.Name, user.Photo) // a *ui.Bitmap, or nil
	ui.Text(user.Name)
})
```

`Avatar` 接受普通的 `string` 和 `*ui.Bitmap`。要跟随信号，例如正在编辑的名称或用 `ui/netimage` 加载的照片，把它放进 `ui.Dynamic`：

```go
ui.Dynamic(func() {
	ui.Avatar(name.Get(), nil)
})
```

## 辅助功能

辅助技术将其识别为以该名称命名的图像。
