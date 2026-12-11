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

标签页的索引是它在 `List` 的标签页中的位置，所以用 `ui.For` 创建的标签页在数据项增加、移除和移动时编号始终正确。

### 关闭和重新排序

文档的标签页可以关闭，也可以拖动来移动。`Reorder` 让用户把标签页拖到列表中的另一个位置，拖动时列表会显示它将落在哪里：请把对应的数据项移到那里。被拖动的标签页在放下时被选中，就像系统的标签栏在按下标签页时选中它一样。`OnClose` 用于关闭标签页：在拥有焦点的标签页上按 Delete 或 Backspace 会关闭它，单击它的 `CloseButton()` 也会关闭它。`CloseButton()` 是在标签页内创建的无外观按钮，不占用 Tab 键的停靠位，也不会选中该标签页。选中的标签页被关闭时，它后面的标签页被选中；如果它是最后一个，则选中它前面的那个，并接过被关闭标签页原有的焦点。两种情况下，索引都会跟随选中的标签页，列表的 `OnChange` 会报告选中了另一个标签页。请用 `ui.For` 创建标签页，这样每个标签页随它的数据项移动，一个标签页移除时其他的保持不变：

```go
tabs := ui.TabsBase(app.tab)
tabs.Reorder(func(from, to int) {
	app.files.Set(ui.MoveItems(app.files.Peek(), []int{from}, to))
})
tabs.OnClose(func(i int) {
	app.files.Set(slices.Delete(slices.Clone(app.files.Peek()), i, i+1))
})
tabs.List.Style(s.Direction(s.Horizontal), s.Gap(4)).Children(func() {
	ui.For(app.files, File.Path, func(f File) {
		tabs.Tab().Label(f.Name).Style(tabStyle).Children(func() {
			ui.Text(f.Name)
			tabs.CloseButton().Style(closeStyle).Children(func() { ui.Text("×") })
		})
	})
})
```

只有列表自己的标签页才能放到它上面。标签页在别处松开时（例如拖出窗口边缘，以便在独立窗口中打开），它的 `Tab()` 上的 `OnDragMissed` 会报告松开的位置；它上面的 `OnDragging` 可在拖动期间让它变暗。禁用的标签页留在原处，因为它不接受单击。

### 标签页放不下时

在列表上设置 `s.Overflow(s.ScrollX)` 可滚动放不下的标签页，标签页被拖到列表边缘附近时列表也会滚动。指针位于列表上方时，滚动条显示在标签页之上，并接收落在其轨道上的按下操作，默认是底部 12 DIP：在那里按下会滚动一页，拖动会移动滚动条，而用户本意是操作标签页。请给列表设置细滚动条，就像代码编辑器的标签栏那样，或用 `Scrollbars(false)` 不显示滚动条，此时触控板以及按住 Shift 滚动滚轮仍可滚动：

```go
tabs.List.Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX)).
	ScrollbarStyle(ui.ScrollbarStyle{TrackWidth: 3, ThumbWidth: 3})
```

## 辅助功能

辅助技术看到一个标签页列表（`RoleTabList`），其中的标签页（`RoleTab`）由各自的标签命名，选中的标签页处于选中状态，禁用的处于禁用状态；`TabPanels` 则是一个标签页面板（`RoleTabPanel`）。辅助技术把一个标签页读作一个元素，由它的标签命名，没有标签时由其中的文本命名，所以关闭按钮对它隐藏：按 Delete 可关闭拥有焦点的标签页，与 WAI-ARIA 的标签页一致。
