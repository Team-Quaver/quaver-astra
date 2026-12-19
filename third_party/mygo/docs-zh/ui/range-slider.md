# 范围滑块

<!-- preview range-slider 120 -->

`ui.RangeSlider` 创建一个带两个旋钮的滑块，在两个边界之间设置低值和高值两个 `*ui.Signal[float64]`，如价格范围：每个旋钮都可获得键盘焦点，Tab 在两者之间切换；旋钮获得焦点时，方向键、Home 和 End 可移动它。按下轨道会移动离按下点最近的旋钮，拖动则移动按下的那个。两个旋钮不会互相越过。

```go
minPrice, maxPrice := ui.NewSignal(200.0), ui.NewSignal(800.0)

ui.RangeSlider(minPrice, maxPrice, 0, 1000, 10).Label("Price")
ui.Text(func() string { return fmt.Sprintf("$%.0f – $%.0f", minPrice.Get(), maxPrice.Get()) })
```

步长大于 0 时，值会吸附到下界及其加上步长整数倍的位置；刻度少到能分辨时还会显示刻度线。步长为 0 时值可自由调整，方向键每次移动范围的百分之一。要设置单个值，用[滑块](slider.md)，或用 `ui.StepSlider` 设置分级的值。

## 辅助功能

辅助技术看到一组两个滑块，名称由范围滑块的 `Label` 加上“minimum”和“maximum”组成，步长为按键移动的幅度。
