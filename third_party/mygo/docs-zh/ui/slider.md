# 滑块

<!-- preview slider 180 -->

`ui.Slider` 创建一个滑块，在低值和高值之间设置 `*ui.Signal[float64]`：拖动旋钮或在轨道上按下即可设置；滑块获得键盘焦点时，方向键每次移动范围的二十分之一，Home 和 End 跳到两端。

```go
volume := ui.NewSignal(35.0)

ui.Slider(volume, 0, 100).Label("Volume").Style(s.Width(280))
ui.Textf("Volume: %.0f", volume)
```

用户拖动或步进时，滑块直接更新信号。要响应变化，在绑定、`ui.Watch` 或 `ui.Effect` 中读取信号。

## 步进

`ui.StepSlider` 把值设为低值或从低值起算的步长整数倍，刻度少到能分辨时在每个位置画一条刻度线，如同 AppKit 带刻度线的滑块：拖动时吸附到刻度，方向键按步长移动，Home 和 End 跳到两端。

```go
quality := ui.NewSignal(75.0)
ui.StepSlider(quality, 0, 100, 25).Label("Quality").Style(s.Width(280))
```

要设置低值和高值两个值，用[范围滑块](range-slider.md)。要输入精确的数值，用[数字输入](number-input.md)或[步进器](stepper.md)。

## 样式

滑块默认高 20 DIP（有刻度线时为 28），宽至少 80 DIP；`Style` 合并到这一外观之上（`Width`、`Grow`），`Disabled` 接受布尔值，或给出它的信号、memo 或函数。要按自己的设计绘制滑块，`ui.SliderBase(value, lo, hi)` 具有指针操作、按键和滑块的角色，但什么都不绘制：根据 `value` 自行绘制（见[自定义控件](custom-widgets.md#无外观的基础)）。它的 `lo` 和 `hi` 接受数字，或给出数字的信号、memo 或函数，并跟随其变化，例如进度条的总时长。`ui.SliderOptions` 与 Base UI 滑块的属性对应，可以让它竖直向上（`Orientation: ui.Vertical`，`lo` 在底部，Up 和 Right 增大它），也可以让它按步长取值（`Step`，按下或拖动时吸附到步长，方向键每次移动一步；`LargeStep` 用于 Page Up 和 Page Down）：

```go
ui.SliderBase(app.gain, -12, 12, ui.SliderOptions{Orientation: ui.Vertical, Step: 0.5}).
	Label("Gain").Style(s.Width(24), s.Height(160)).
	Draw(func(p *ui.Painter, r ui.Rect) { app.drawFader(p, r, app.gain.Peek()) })
```

只有主按钮能移动滑块。传给它的 `OnPointer` 或 `OnKey` 在它自己的处理器之前运行；它自己的处理器仍然会拖动滑块，并接收应用的处理器没有处理的按键（见[输入](input.md#指针)）。

默认情况下，沿滑块垂直方向进行的触摸拖动仍会滚动外围容器。对于希望手指偏离主轴时也继续拖动的专用调节条，可在滑块上调用 `DragAxis()`。

## 辅助功能

辅助技术看到一个表示其范围和值的滑块（`ui.RoleSlider`），由 `Label` 命名，可像方向键那样递增和递减。
