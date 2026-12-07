# 日期输入

<!-- preview date-input 320 -->

`ui.DateInput` 返回一个日期输入框，按用户所在地区的数字日期格式显示 `*Signal[time.Time]`，例如美国的 1/5/2026、英国的 05/01/2026 或中国的 2026/1/5，下方的[日历](calendar.md)可以修改它。单击或按 Enter、Space、Down 打开日历，键盘焦点位于当前日期；在日历中单击，或用方向键配合 Enter 选择日期；Page Up、Page Down 或日历上的按钮按月切换，Escape 关闭日历。选中日期后，值的时分秒与时区保持不变。

```go
birthday := ui.NewSignal(time.Date(1990, 4, 12, 0, 0, 0, 0, time.Local))
ui.Field("Birthday", func() {
	ui.DateInput(birthday)
})
```

在它旁边放一个[时间输入](time-input.md)，两者编辑同一个 `time.Time`：

```go
ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8)).Children(func() {
	ui.DateInput(meeting).Label("Date")
	ui.TimeInput(meeting).Label("Time")
})
```

要选择从某一天到另一天的日期范围，请使用[日期范围输入](date-range.md#在字段中)。

## 辅助功能

辅助技术看到一个弹出按钮，其值是日期，由它的 `Label` 或它所在的[字段](form.md)命名，日历打开时处于展开状态；还会看到日历本身。
