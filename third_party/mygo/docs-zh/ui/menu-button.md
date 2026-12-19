# 菜单按钮

<!-- preview menu-button 120 -->

`ui.MenuButton` 创建一个显示标签和向下箭头的按钮，单击它，或在它具有焦点时按 Enter、Space、Down 或 Up，会在下方打开一个菜单。构建函数在每次菜单打开时运行，读取应用的当前状态（信号用 `Peek`：系统菜单在显示期间不会变化，而绘制的菜单会[跟随](context-menu.md#跟随应用的状态)它用 `Get` 读取的内容）；每个菜单项的 `OnClick` 在菜单关闭后运行：

```go
sortBy := ui.NewSignal("Name")

ui.MenuButton("Sort by", func(m *ui.Menu) {
	for _, by := range []string{"Name", "Date", "Size"} {
		m.Item(by).Checked(sortBy.Peek() == by).OnClick(func() { sortBy.Set(by) })
	}
})
```

## 菜单项

菜单按钮接收与[上下文菜单](context-menu.md#菜单项)相同的 `*ui.Menu` 菜单项：`Item`、`OnClick`、`Checked`、`Radio`、`Disabled`、`Shortcut`、`Subtitle`、`Tooltip`、`Separator`、`Submenu`，以及（用于绘制的菜单）`Danger`、`Trailing` 和 `MaxWidth`。

## 任意按钮

`Element.Menu` 可以把同样的菜单附加到任何按钮上，例如只显示图标的按钮：

```go
ui.Button("").Label("More").Tooltip("More").Children(func() {
	ui.Icon(dotsIcon)
}).Menu(func(m *ui.Menu) {
	m.Item("Duplicate").OnClick(duplicate)
	m.Item("Delete").OnClick(deleteItem)
})
```

## 在窗口中绘制

`ui.PopoverMenuButton` 和 `Element.PopoverMenuButton` 接收同样的构建函数，并始终按主题外观在窗口中绘制菜单，与 [`PopoverMenu`](context-menu.md#在窗口中绘制) 一致。同一个菜单函数可以同时用于行的右键菜单和它的 ⋯ 按钮：

```go
menu := func(m *ui.Menu) {
	m.Item("Rename").Shortcut(0, ui.KeyF2).OnClick(func() { rename(note) })
	m.Item("Pinned").Checked(note.Pinned.Peek()).OnClick(func() {
		note.Pinned.Set(!note.Pinned.Peek())
	})
	m.Separator()
	m.Item("Delete").Danger().Disabled(note.Locked.Peek()).OnClick(func() { deleteNote(note) })
}

ui.Row().PopoverMenu(menu).Children(func() {
	ui.Text(note.Title).Style(s.Grow(1))
	ui.Button("").Label("More").Children(func() {
		ui.Icon(dotsIcon)
	}).PopoverMenuButton(menu)
})
```

要在窗口中绘制该窗口的每个 `Menu` 和 `ContextMenu`，而不逐个修改调用处，调用 `c.SetMenuPresentation(ui.PopoverMenus)`（见[窗口的每个菜单](context-menu.md#窗口的每个菜单)）。

`c.PopoverMenuOpen()` 报告窗口中是否显示着绘制的菜单，无论它属于哪个元素：在指针下的行上显示控件的应用，可以让这些控件一直显示到从该行打开的菜单关闭。读取它的绑定、memo 或 effect 在它改变时重新运行。系统显示的菜单不计算在内。只需知道某一个按钮的菜单时，给它 `Open`（见[下文](#位置打开和样式)）。

绘制的菜单在按钮下方打开（窗口空间不足时在上方），再次单击按钮时关闭，键盘导航与 `PopoverMenu` 相同：Up、Down、Home、End、Page Up、Page Down 和键入字符在菜单项之间移动；Right 和 Left 打开和关闭子菜单；Enter 和 Space 选择；Escape、Tab 和在外部按下会关闭菜单，并把焦点还给按钮。

按下按钮、移到某个菜单项再松开，可以一个手势选择该项，与系统的菜单按钮一样。

### 位置、打开和样式

`ui.PopoverMenuButtonOptions` 放在构建函数之后，可以把菜单放到别处、让应用打开和关闭菜单，以及设置菜单的样式。`Placement` 像放置[弹出框](popover.md#位置与样式)的面板一样放置菜单：`s.Align(s.End)` 让菜单与按钮的末端对齐，适合窗口末端的 ⋯ 按钮；`Side: ui.SideTop` 把菜单放在按钮上方，`Side: ui.SideRight` 放在按钮之后。窗口空间不够时，菜单仍会换到另一侧。`Open` 是 `*ui.Signal[bool]`，表示菜单是否显示：用户打开和关闭菜单时，按钮会设置它；应用设置它来打开菜单，或者关闭菜单，例如菜单作用的对象在后台消失时。应用打开的菜单会获得焦点，不高亮任何菜单项，关闭时把焦点交还；禁用的按钮不打开菜单，并把 `Open` 设回 false。一个窗口同一时间只显示一个绘制的菜单：另一个菜单打开时会关闭它。

`Panel` 在主题外观之上设置菜单面板及每个子菜单面板的样式，与 `Menu.Style` 相同，用于让菜单采用应用自己的表面；`Item` 设置每个菜单项行的样式，位于高亮样式之下，与 `Menu.ItemStyle` 相同；`Separator` 设置每条分隔线的样式，与 `Menu.SeparatorStyle` 相同。菜单自己的样式位于这些选项之上：

```go
moreOpen := ui.NewSignal(false)

ui.Button("").Label("More").Children(func() {
	ui.Icon(dotsIcon)
}).PopoverMenuButton(menu, ui.PopoverMenuButtonOptions{
	Placement: ui.Placement{Align: s.End},
	Open:      moreOpen,
	Panel:     s.Of(s.Background(s.Hex("#1f2937")), s.Radius(12)),
	Item:      s.Of(s.Padding(2, 8), s.Radius(6)),
	Separator: s.Margin(4, 8),
})

// Later, on an event from elsewhere:
moreOpen.Set(false)
```

### 无外观

`ui.MenuBase(open)` 是无外观的菜单按钮：它的 `Trigger` 打开由 `Popup` 构建的菜单，其中的 `Item`、`CheckItem`、`RadioItem` 和 `Separator` 都由应用设置样式和填充内容。具有焦点的菜单项就是高亮项，应用其 `Focused` 样式：

```go
m := ui.MenuBase(open)
m.Trigger.Label("More").Children(func() { ui.Icon(dots) })
m.Popup(func(panel ui.Element) {
	panel.Style(s.Padding(4), s.Radius(8), s.Background(s.Palette.Background))
	m.Item().Style(itemStyle).OnClick(app.duplicate).Children(func() { ui.Text("Duplicate") })
	m.Separator().Style(s.Height(1), s.Background(s.Palette.Border))
	m.CheckItem(wrap).Style(itemStyle).Children(func() { ui.Text("Wrap Lines") })
	share := m.Submenu()
	share.Trigger.Style(itemStyle).Children(func() { ui.Text("Share") })
	share.Popup(func(panel ui.Element) {
		panel.Style(s.Padding(4), s.Radius(8), s.Background(s.Palette.Background))
		share.Item().Style(itemStyle).OnClick(app.mail).Children(func() { ui.Text("Mail") })
	})
})
```

`Element.MenuBase(open)` 可以把同一个菜单挂到应用构建的元素上，并保留它的外观：例如[拆分按钮](split-button.md#由应用构建)的箭头，或任何其他打开应用构建菜单的元素。

`Submenu` 在菜单的 `Popup` 中创建，返回子菜单的各个部分：它的 `Trigger` 是菜单中的一项，指针移到它上面或单击它时，会在旁边打开子菜单；按 Right、Enter 或 Space 时也会打开，焦点位于子菜单的第一项。Left 和 Escape 关闭子菜单，焦点回到它的菜单项；选择其中一项会关闭所有菜单。指针朝子菜单移动时经过菜单的其他项，子菜单保持打开，与 macOS 的菜单一样。

## 测试

在测试中，`tt.Click` 打开按钮的菜单。对于系统菜单，`tt.Menu`、`tt.ChooseMenuItem` 和 `tt.CloseMenu` 检查和选择菜单项；对于绘制的菜单（`PopoverMenuButton`、`PopoverMenus` 或 `tt.SetSystemMenus(false)`），菜单项是用 `tt.HasText` 找到、用 `tt.Click` 选择的元素。

## 辅助功能

辅助技术看到一个菜单按钮（`RoleMenuButton`），菜单显示时处于展开状态；还会看到菜单及其中的菜单项、复选菜单项和单选菜单项。
