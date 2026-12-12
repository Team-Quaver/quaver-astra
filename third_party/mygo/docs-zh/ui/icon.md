# 图标

<!-- preview icon 180 -->

`ui.Icon` 把 `*ui.SVG` 显示为图标：不论 SVG 本身是什么颜色，都使用文本颜色，并像文本一样从祖先继承；高度等于周围的字体大小，并保持 SVG 的宽高比。Lucide、Heroicons、Tabler 或 Material Symbols 等图标集可直接使用：

```go
//go:embed icons/save.svg
var saveSVG []byte

var save = ui.MustParseSVG(saveSVG)

ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
	ui.Icon(save)
	ui.Text("Save")
})
ui.Icon(save).Style(s.Width(24), s.Height(24), s.TextColor(s.Palette.Danger))
```

SVG 只需在视图之外解析一次。要用别的尺寸，给它 `s.Width` 和 `s.Height`；要用别的颜色，给它 `s.TextColor`。图标在父元素的交叉轴上居中，不会拉伸。

## 按钮中

[按钮](button.md)会把子元素横向排列，并把自己的文本颜色传给它们；在按钮中，把图标放在标签之前：

```go
ui.PrimaryButton("").Label("Save").Children(func() {
	ui.Icon(save)
	ui.Text("Save").Style(s.NoWrap(true))
})
```

`s.Pose` 可以旋转图标，例如展开时转动的箭头：

```go
ui.Icon(chevron).Style(s.Dynamic(func() s.Attr {
	if open.Get() {
		return s.Rotate(90)
	}
	return s.Attr{}
}))
```

MyGo 如何绘制 SVG、会绘制其中的哪些内容，见[图像](image.md#svg)页面。在 `Draw` 回调中，`Painter.Icon` 绘制图标。

## 辅助功能

图标是辅助技术看不到的装饰，除非用 `Label` 为它们命名：只显示图标的按钮应改为给按钮命名。
