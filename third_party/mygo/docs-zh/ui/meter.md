# 量度计

<!-- preview meter 200 -->

`ui.Meter` 创建一个条形指示器，显示两个界限之间的数值，如同 AppKit 的电平指示器和 Web 的 `meter`：使用主题的 `Success` 颜色，或根据给定的阈值改用 `Warning` 和 `Danger`，传 `nil` 表示不设阈值。值是 `float64`，也可以是给出它的信号、记忆值（memo）或函数；指示器跟随它，变化时只重绘自身。

```go
const size = 500
used := ui.NewSignal(430.0)
ui.Meter(used, 0, size, &ui.MeterLevels{
	Warning:  0.8 * size,
	Critical: 0.95 * size,
}).Label("Disk")
```

`MeterLevels` 是表示值变差的阈值：从 `Warning` 起用警告色，从 `Critical` 起用危险色。`Critical` 低于 `Warning` 时，低值才是坏的，例如电池电量：

```go
ui.Meter(battery, 0, 100, &ui.MeterLevels{Warning: 20, Critical: 10}).Label("Battery")
```

## 颜色

`NormalColor`、`WarningColor` 和 `CriticalColor` 用你自己的颜色填充指示条，替代主题的 `Success`、`Warning` 和 `Danger`；保持零值的沿用主题颜色。下面的存储用量条在接近满容量之前显示为中性灰色，随后变为琥珀色，最后使用主题的 `Danger`：

```go
ui.Meter(used, 0, size, &ui.MeterLevels{
	Warning:      0.8 * size,
	Critical:     0.95 * size,
	NormalColor:  s.RGB(142, 142, 147),
	WarningColor: s.RGB(255, 159, 10),
}).Label("Storage")
```

没有 `Warning` 和 `Critical` 的阈值会全程用 `NormalColor` 填充，例如产品自有配色的配额条。`Style` 为轨道着色（默认为 `s.Palette.Border`）：

```go
ui.Meter(used, 0, quota, &ui.MeterLevels{NormalColor: brand}).
	Style(s.Background(brandTrack)).
	Label("Backup quota")
```

对于进行中的工作，用[进度条](progress.md)。

## 辅助功能

辅助技术看到一个表示该值的电平指示器，由 `Label` 命名。
