# 拆分按钮

<!-- preview split-button 120 -->

`ui.SplitButton` 创建一个按钮，旁边连着一个箭头，用来打开相关操作的菜单，如“存储”旁的“另存为…”、“运行”旁的“运行方式…”，或“新建”旁的“从模板新建…”。它是一个控件，绘制方式与[按钮](button.md)相同：两个分段共用一个表面和一圈边框，中间有一条分隔线，指针悬停和按下时各自单独高亮。`ui.PrimarySplitButton` 使用强调色，与 `ui.PrimaryButton` 一样。

它返回自己的组成部分，即包含三个元素的 `ui.SplitButtonParts`：前面的分段 `Button` 显示标签，单击它，或在它获得键盘焦点时按 Enter 或 Space，会执行其 `OnClick` 给出的操作；后面的分段 `Arrow` 打开其 `Menu` 给出的菜单，和菜单按钮一样显示在它下方：默认是[系统菜单](menu-button.md)，也可以是[在窗口中绘制](#在窗口中绘制)的菜单，或应用[自行构建](#由应用构建)的菜单：

```go
save := ui.SplitButton("Save")
save.Button.OnClick(app.save)
save.Arrow.Menu(func(m *ui.Menu) {
	m.Item("Save As…").OnClick(app.saveAs)
	m.Item("Save a Copy…").OnClick(app.saveCopy)
})
```

菜单接受[上下文菜单](context-menu.md)的菜单项，每次打开时重新构建。

## 在窗口中绘制

`Arrow.PopoverMenuButton` 为它提供一个由 MyGo 按主题外观在窗口中绘制的菜单，与 [`PopoverMenuButton`](menu-button.md) 相同，函数和按键也一样：

```go
run := ui.PrimarySplitButton("Run")
run.Button.OnClick(func() { app.run(app.target.Peek()) })
run.Arrow.PopoverMenuButton(func(m *ui.Menu) {
	for _, target := range app.targets {
		m.Item("Run " + target).OnClick(func() { app.run(target) })
	}
})
```

## 由应用构建

`Arrow.MenuBase(open)` 把一个 [`MenuBase`](menu-button.md#无外观) 菜单挂到箭头上。箭头保留自己的外观，分组保留表面、分隔线、悬停和焦点，以及按键；菜单的面板和行由应用构建：

```go
open := ui.NewSignal(false)
save := ui.SplitButton("Save")
m := save.Arrow.MenuBase(open)
m.Popup(func(panel ui.Element) {
	panel.Style(s.Padding(4), s.Radius(8), s.Background(s.Palette.Background))
	m.Item().Style(itemStyle).OnClick(app.saveAs).Children(func() {
		ui.Text("Save As…")
	})
})
```

`Element.MenuBase` 可以把菜单挂到应用构建的任何元素上，并保留它的外观，正如 `ui.MenuBase` 为它创建的按钮所做的那样。在工具栏的溢出菜单中，箭头的那一项会在溢出按钮下方打开这个菜单，而不是作为子菜单。

## 内容和状态

用 `Button.Children` 为按钮提供其他内容，如标签前的图标，并用 `Button.Label` 为它命名。容纳两个分段的 `Group` 在兄弟元素之间像按钮一样布局：尺寸或对齐写在它的 `Style` 中。

`Group.Disabled` 禁用整个控件：两个分段都不接受单击和焦点，并都显示为灰色。`Button.Disabled` 只禁用操作，箭头仍可打开菜单，如没有新内容可存储时的“存储”，而“另存为…”仍然可用。两者都接受布尔值，或给出它的函数、信号或 memo：

```go
save := ui.SplitButton("Save")
save.Group.Disabled(app.saving)
save.Button.Disabled(func() bool { return !app.dirty.Get() })
```

在[工具栏](toolbar.md)中，它和工具栏的按钮一样，在指针移上去之前不显示自己的表面：之后表面显示出来，指针下的分段颜色再深一级。工具栏放不下它时，溢出菜单会列出它的两个分段：选择按钮的那项执行操作，选择箭头的那项（“More options”或它的 `Label`）打开它的菜单：`Menu` 和 `PopoverMenuButton` 的菜单作为子菜单打开，`MenuBase` 的菜单则在溢出按钮下方打开。

## 键盘

拆分按钮是 Tab 的一个停留点，Tab 会跳到上次获得焦点的分段，起初是按钮，按钮禁用时则是箭头。Left 和 Right 在两个分段之间移动焦点，Home 和 End 也一样；在工具栏中，它们会继续移到工具栏的其他控件。按钮获得焦点时，Enter 和 Space 单击按钮；箭头获得焦点时，它们打开菜单，Up 和 Down 也一样；在按钮上按 Alt+Down 也会打开菜单。

## 辅助功能

辅助技术看到一个包含按钮和菜单按钮的组，这是拆分按钮的常见模型：按钮由其文字或 `Label` 命名；菜单按钮以应用的语言命名为“More options”，直到 `Arrow.Label` 为它命名，菜单显示时处于展开状态。`Group.Label` 为组命名。

## 在测试中

分段按名称查找：`tt.Click("Save")` 单击按钮，`tt.Click("More options")` 或箭头自己的 `Label` 打开菜单；系统菜单由 `tt.Menu` 列出，由 `tt.ChooseMenuItem` 从中选择（`tt.SetSystemMenus(true)`），在窗口中绘制的菜单则由 `tt.Click` 选择其中的菜单项。见[测试](testing.md)。
