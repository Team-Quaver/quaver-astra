# 标签页

<!-- preview tabs 160 -->

`ui.Tabs` 创建一行显示标签的标签页，用 `*ui.Signal[int]` 保存选中标签页的索引。与 `ui.TabPanels` 搭配可显示选中标签页的内容：选择变化时，前一个面板的元素移除，选中面板的元素被创建。

```go
tab := ui.NewSignal(0)

ui.Tabs(tab, "General", "Appearance", "Advanced")
ui.TabPanels(tab, generalPane, appearancePane, advancedPane)
```

单击选择标签页；某个标签页获得键盘焦点时，方向键、Home 和 End 也可选择，到头会绕回，并跳过禁用的标签页，焦点跟随选择移动。

要使用带后退和前进历史的页面，用[路由器](navigation.md)；要在工具栏中放一个紧凑的视图切换器，用[分段控件](segmented.md)。

## 禁用标签页和设置样式

`ui.Tabs` 返回 `*ui.ChoiceElement`（内嵌 `ui.Element`）。它的 `Choice(i)` 返回标签页 `i` 的元素，用来禁用它或设置它的样式：

```go
tabs := ui.Tabs(tab, "General", "Appearance", "Advanced")
tabs.Choice(2).Disabled(locked)
```

要按自己的设计绘制标签页，`ui.TabsBase(selected)` 提供无外观的标签页：`List` 是它们所在的行，其中的 `Tab()` 创建每个标签页，具有 `Tabs` 的按键和角色；选中的标签页为 `Checked`，供样式使用：

```go
tabs := ui.TabsBase(tab)
tabs.List.Style(s.Direction(s.Horizontal), s.Gap(2)).Children(func() {
	for _, name := range []string{"Code", "Issues"} {
		tabs.Tab().Label(name).Style(tabStyle).Children(func() { ui.Text(name) })
	}
})
```

## 辅助功能

辅助技术看到一个标签页列表（`RoleTabList`），其中的标签页（`RoleTab`）由各自的标签命名，选中的标签页处于选中状态，禁用的处于禁用状态；`TabPanels` 则是一个标签页面板（`RoleTabPanel`）。
