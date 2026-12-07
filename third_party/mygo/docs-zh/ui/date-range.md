# 日期范围

<!-- preview date-range 360 -->

`ui.RangeCalendar` 返回一个用于选择日期范围（从某一天到另一天）的日历，`ui.DateRangeInput` 返回一个显示该范围的字段，它会在下方打开这样一个日历：例如从某一天到另一天的订单筛选、一次住宿、一个季度的报表。两者都修改一个 `*Signal[ui.DateRange]`，它用一个值保存范围的第一天和最后一天，日历会让二者保持先后顺序。

```go
stay := ui.NewSignal(ui.DateRange{})
ui.RangeCalendar(stay).Label("Stay")

orders := ui.NewSignal(ui.DateRange{Start: monday, End: sunday})
ui.Field("Orders from", func() {
	ui.DateRangeInput(orders)
})
```

单击某一天开始一个范围，指针下的日期显示范围将在哪里结束，再次单击结束范围；如果第二次选的日期早于第一次，范围会自动调换先后。日历获得键盘焦点时，按键也一样：方向键在日期之间移动，Enter 或 Space 开始范围，方向键显示范围将在哪里结束，Enter 或 Space 结束范围。Escape 放弃已开始的范围。Page Up 和 Page Down（或日历上的按钮）按月移动，按住 Shift 则按年移动；Home 和 End 跳到当月的第一天和最后一天。

`DateRange.Start` 和 `End` 是范围的第一天和最后一天，两天都包含在内；零值 `DateRange` 表示没有范围。`Contains` 报告某个时间是否落在范围内的某一天，无论它是一天中的哪个时刻：

```go
visible := func(o Order) bool {
	r := orders.Get()
	return r.IsZero() || r.Contains(o.Placed)
}
```

选中的日期保留原范围的时刻和时区，与日历选中的日期一样；新选的范围从第一天的午夜到最后一天的午夜，使用本地时间。

这个日历的外观与[日历](calendar.md)相同，每周从用户区域格式中一周的第一天开始，名称使用窗口的语言；每一天只显示一次，出现在它所属的月份中：范围是一条在两端以及每周和每月的首尾处圆角的色带，第一天和最后一天填充强调色，从右到左时镜像显示。

## 并排的月份

`Months` 并排显示两个或三个月份，便于选择跨月末的范围；按钮以及 Page Up 和 Page Down 一次翻过同样多的月份。按键离开当前页时会翻页：移到所显示的月份之前时，该日期所在的月份成为显示的最后一个月；移到之后时，成为第一个月。

```go
ui.RangeCalendar(stay).Months(2).Label("Stay")
```

## 在字段中

`DateRangeInput` 按用户区域格式以数字书写两个日期来显示范围，美国是“10/3/2026 – 10/10/2026”，英国是“03/10/2026 – 10/10/2026”；没有范围时显示“选择日期”。单击、Enter、Space 或 Down 打开一个两个月的日历，键盘焦点位于范围的第一天；选中第二天后设置范围并关闭日历。Escape 先放弃已开始的范围，再关闭日历。

`OnChoose` 在选定范围时运行，应用自己的[浮层](popover.md)中的日历需要这样：

```go
ui.Popover(chip, open, func(ui.Element) {
	ui.RangeCalendar(stay).Months(2).OnChoose(func(ui.DateRange) { open.Set(false) })
})
```

## 辅助功能

辅助技术将其识别为一个分组，以它的 `Label` 或所显示的月份命名，其中每个月份是一个以月份命名的表格，表格中的日期是以日期命名的按钮，范围内的日期处于选中状态。方向键移动时，它读出方向键所在的日期（分组的活动后代），在开始范围之前描述为“选择范围的第一天”，开始之后描述为“选择范围的最后一天”；选定范围时读出“已选范围：”及该范围。

`DateRangeInput` 是一个弹出按钮，它的值是该范围，以它的 `Label` 或所在的[字段](form.md)命名，日历打开时处于展开状态。
