# 手风琴

<!-- preview accordion 300 -->

`ui.Accordion` 在带边框的容器中上下排列多个分区，每个分区由 `ui.AccordionItem` 创建：标题栏在箭头旁显示标题，单击它，或按 Enter、Space，可以展开或折叠分区；`*ui.Signal[bool]` 为 true 时，标题栏下方显示其函数创建的内容。分区的元素在它展开时创建，在它折叠时移除。

```go
general := ui.NewSignal(true)
privacy := ui.NewSignal(false)
advanced := ui.NewSignal(false)

ui.Accordion(func() {
	ui.AccordionItem("General", general, generalSettings)
	ui.AccordionItem("Privacy", privacy, privacySettings)
	ui.AccordionItem("Advanced", advanced, advancedSettings)
})
```

各分区独立开合。若一次只展开一个分区，就在一个 `Effect` 中，于某个分区展开时折叠其余分区：

```go
sections := []struct {
	title string
	open  *ui.Signal[bool]
	build func()
}{
	{"General", ui.NewSignal(true), generalSettings},
	{"Privacy", ui.NewSignal(false), privacySettings},
	{"Advanced", ui.NewSignal(false), advancedSettings},
}
for i, sec := range sections {
	ui.Effect(func() {
		if sec.open.Get() {
			for j, other := range sections {
				if j != i {
					other.open.Set(false)
				}
			}
		}
	})
}
ui.Accordion(func() {
	for _, sec := range sections {
		ui.AccordionItem(sec.title, sec.open, sec.build)
	}
})
```

## 键盘与状态

Up 和 Down 在分区标题之间移动焦点，Home 和 End 也一样，会跳过禁用的分区。分区展开时，按 Tab 可将焦点从标题移入该分区的内容。

`AccordionItem` 上的 `Disabled` 会让分区变暗，并禁用它的标题：

```go
ui.AccordionItem("Advanced", advanced, advancedSettings).Disabled(locked)
```

`Accordion` 返回它的元素，其 `Style` 合并到带边框的容器之上。要做自己设计的手风琴，`ui.AccordionBase()` 提供一个列（`Root`），它的 `Item(open)` 为每个分区创建无外观的 `Trigger` 和 `Panel`，按键可在各个 `Trigger` 之间移动：

```go
acc := ui.AccordionBase()
acc.Root.Children(func() {
	sec := acc.Item(general)
	sec.Trigger.Style(headerStyle).Children(func() { ui.Text("General") })
	sec.Panel(func(panel ui.Element) { generalSettings() })
})
```

## 辅助功能

辅助技术将每个标题识别为展开控件（disclosure），状态为展开或折叠，顺序位于对应分区的内容之前。
