# 日历

<!-- preview calendar 340 -->

`ui.Calendar` 返回一个月份日历，用于选择 `*Signal[time.Time]` 的日期，如 SwiftUI 的图形日期选择器：单击选择某一天，日历获得键盘焦点时方向键也能选择；Page Up 和 Page Down（或日历上的按钮）按月移动，按住 Shift 则按年移动，Home 和 End 跳到当月的第一天和最后一天。选中的日期保留原值的时刻和时区。

```go
due := ui.NewSignal(time.Now())
ui.Calendar(due).Label("Due date")
```

它从用户区域格式（`Context.Region`：美国是星期日，欧洲大部分地区是星期一）中一周的第一天开始显示六周，前后月份的日期显示为灰色，并标出今天。它的标题（“January 2026”“2026年1月”）、星期的名称以及为辅助技术提供的日期名称都使用窗口语言的 CLDR 数据，日期使用该语言的数字；按钮的名称是 [MyGo 自己的字符串](../i18n.md#mygo-自己的字符串)。语言和格式变化时，它们也随之变化。

要在紧凑的字段中输入日期，请使用[日期输入](date-input.md)，它会在下方打开这个日历；要选择从某一天到另一天的日期范围，请使用[范围日历](date-range.md)。

## 浏览而不选择

`Browse` 让用户在日历中四处查看而不选择日期：它的按钮以及 Page Up 和 Page Down 只显示其他月份，方向键、Home 和 End 只在日期之间移动，直到单击、Enter 或 Space 选中一天。`OnChoose` 以选中的日期运行，即使它本来就是已选中的日期；[浮层](popover.md)中选好日期就关闭的日历需要这样：

```go
more := ui.Button(func() string { return due.Get().Format("Jan 2") }).
	OnClick(func() { open.Set(!open.Peek()) })
ui.Popover(more, open, func(ui.Element) {
	ui.Calendar(due).Browse().OnChoose(func(time.Time) { open.Set(false) })
})
```

应用设置另一个日期时，日历会回到该值所在的月份。

## 辅助功能

辅助技术将其识别为以月份命名的表格，其中的日期是以日期命名的按钮，选中的日期处于选中状态；方向键移动时，会读出选中的日期（表格的活动后代）；使用 `Browse` 时，读出方向键所在的日期。
