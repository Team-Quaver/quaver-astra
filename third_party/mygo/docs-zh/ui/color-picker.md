# 颜色选择器

<!-- preview color-picker 430 -->

`ui.ColorWell` 返回一个 `*Signal[style.Color]` 的色块，可在下方打开颜色选择器，类似 AppKit 的颜色控件：单击或按 Enter、Space 打开，按 Escape 或单击外部关闭。

```go
tint := ui.NewSignal(s.Hex("#e11d48"))
ui.Field("Tint", func() {
	ui.ColorWell(tint)
})
```

`ui.ColorPicker` 是选择器本身，可放在自己的面板中，类似 AppKit 的颜色面板：方形区域横向选择饱和度、纵向选择亮度，色相由下方的滑块选择；另有不透明度滑块、可编辑的十六进制颜色值，以及常见颜色的色块。方形区域获得焦点后，方向键在其中移动：Up 和 Down 改变亮度，Left 和 Right 改变饱和度。灰色和黑色用红、绿、蓝表示时会丢失色相，选择器则保留它，直到应用设置别的颜色；十六进制文本框保留键入的内容，直到失去焦点。

```go
ui.ColorPicker(background)
```

## 辅助功能

辅助技术看到一个颜色控件，其值是十六进制颜色，由它的 `Label` 或它所在的[字段](form.md)命名。在选择器中，它看到饱和度和亮度的滑块、色相和不透明度的滑块、名为“Hex”的文本框，以及以各色块颜色命名的按钮，当前颜色的按钮处于选中状态；名称都用窗口的语言（[MyGo 自己的字符串](../i18n.md#mygo-自己的字符串)）。
